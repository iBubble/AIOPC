package handlers_clip_ops

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
)

type renderCandidateSpec struct {
	ID             string
	Title          string
	StartSec       float64
	EndSec         float64
	FramingMode    string
	CropMode       string
	Volume         float64
	Denoise        bool
	Loudnorm       bool
	Subtitles      []SubtitleCueItem
	ApprovalStatus string
}

func mapFramingToCropMode(framing string) string {
	switch strings.ToLower(strings.TrimSpace(framing)) {
	case "crop_fill", "face_track", "dual_split", "fill":
		return "fill"
	default:
		return "fit"
	}
}

func extractCandidateVolume(aud map[string]any) float64 {
	if aud == nil {
		return 1.0
	}
	if v := floatFromAny(aud["volume"]); v > 0 {
		if v > 4.0 {
			v = 4.0
		}
		return v
	}
	if db, ok := aud["gain_db"]; ok {
		g := floatFromAny(db)
		if g != 0 {
			v := math.Pow(10.0, g/20.0)
			if v < 0.1 {
				v = 0.1
			}
			if v > 4.0 {
				v = 4.0
			}
			return round3(v)
		}
	}
	return 1.0
}

func loadProjectCandidatesForRender(ctx context.Context, d *common.Deps, projectID string, explicitIDs []string) []renderCandidateSpec {
	if d == nil || d.DB == nil || d.DB.Pool == nil || projectID == "" {
		return nil
	}
	rows, err := d.DB.Pool.Query(ctx, `
		SELECT id, title, start_frame, end_frame, fps, subtitle_cues, framing_mode, audio_config, approval_status
		FROM clip_candidates
		WHERE project_id=$1
		ORDER BY start_frame ASC, created_at ASC
	`, projectID)
	if err != nil {
		return nil
	}
	defer rows.Close()

	wantSet := map[string]bool{}
	for _, id := range explicitIDs {
		if s := strings.TrimSpace(id); s != "" {
			wantSet[s] = true
		}
	}

	var all, approved, nonRejected []renderCandidateSpec
	for rows.Next() {
		var id, title, framing, approval string
		var startF, endF int
		var fps float64
		var subRaw, audRaw []byte
		if rows.Scan(&id, &title, &startF, &endF, &fps, &subRaw, &framing, &audRaw, &approval) != nil {
			continue
		}
		if fps <= 0 {
			fps = 30.0
		}
		startSec := round3(float64(startF) / fps)
		endSec := round3(float64(endF) / fps)
		if endSec <= startSec {
			continue
		}
		aud := unmarshalJSONOr(audRaw, map[string]any{})
		denoise, _ := aud["denoise"].(bool)
		loudnorm, _ := aud["loudnorm"].(bool)
		item := renderCandidateSpec{
			ID:             id,
			Title:          title,
			StartSec:       startSec,
			EndSec:         endSec,
			FramingMode:    framing,
			CropMode:       mapFramingToCropMode(framing),
			Volume:         extractCandidateVolume(aud),
			Denoise:        denoise,
			Loudnorm:       loudnorm,
			Subtitles:      sanitizeSubtitleCues(unmarshalJSONOr(subRaw, []SubtitleCueItem{})),
			ApprovalStatus: strings.ToLower(strings.TrimSpace(approval)),
		}
		if len(wantSet) > 0 {
			if wantSet[id] {
				all = append(all, item)
			}
			continue
		}
		if item.ApprovalStatus == "approved" {
			approved = append(approved, item)
		}
		if item.ApprovalStatus != "rejected" {
			nonRejected = append(nonRejected, item)
		}
	}
	if len(wantSet) > 0 {
		return all
	}
	if len(approved) > 0 {
		return approved
	}
	return nonRejected
}

// buildEditRenderRequest 构造 media-worker POST /internal/v1/video/edit-render 精确裁切、构图、音量与字幕烧录请求，
// 同时输出对齐拼接时间轴的全局字幕切片供生成标准 SRT 文件。
func buildEditRenderRequest(srcAbsPath, outAbs string, req talkingRenderPayload, cands []renderCandidateSpec, includeSubs bool, bgmAbs string, bgmVol float64) (map[string]any, []SubtitleCueItem) {
	wDim, hDim := resolveCanvasDims(req.AspectRatio, req.Resolution)
	fps := req.FPS
	if fps <= 0 {
		fps = 30.0
	}
	clips := make([]map[string]any, 0, len(cands))
	mergedSubs := make([]SubtitleCueItem, 0)
	cursorSec := 0.0
	anyDenoise := false
	anyLoudnorm := false

	for _, c := range cands {
		segDur := c.EndSec - c.StartSec
		if segDur <= 0.05 {
			continue
		}
		if c.Denoise {
			anyDenoise = true
		}
		if c.Loudnorm {
			anyLoudnorm = true
		}
		// 将候选纠错字幕转换为分段内相对时间（或全局时间），同时累计至全片字幕列表
		segSubs := make([]map[string]any, 0, len(c.Subtitles))
		for _, cue := range c.Subtitles {
			relStart := cue.StartSec
			relEnd := cue.EndSec
			// 若字幕时间为原片绝对时间戳（位于 [c.StartSec, c.EndSec] 区间），自动平移为段内相对时间
			if relStart >= c.StartSec-0.25 && relEnd <= c.EndSec+0.5 {
				relStart = math.Max(0, relStart-c.StartSec)
				relEnd = math.Min(segDur, relEnd-c.StartSec)
			} else {
				relStart = math.Max(0, relStart)
				relEnd = math.Min(segDur, relEnd)
			}
			if relEnd <= relStart+0.02 {
				continue
			}
			if includeSubs {
				segSubs = append(segSubs, map[string]any{
					"start_sec": round3(relStart),
					"end_sec":   round3(relEnd),
					"text":      cue.Text,
				})
			}
			mergedSubs = append(mergedSubs, SubtitleCueItem{
				Index:    len(mergedSubs) + 1,
				StartSec: round3(cursorSec + relStart),
				EndSec:   round3(cursorSec + relEnd),
				Text:     cue.Text,
			})
		}
		clipItem := map[string]any{
			"input_path": srcAbsPath,
			"start_sec":  c.StartSec,
			"end_sec":    c.EndSec,
			"crop_mode":  c.CropMode,
			"volume":     c.Volume,
			"subtitles":  segSubs,
		}
		clips = append(clips, clipItem)
		cursorSec += segDur
	}

	payload := map[string]any{
		"output_path":  outAbs,
		"aspect_ratio": defaultClipStr(req.AspectRatio, "16:9"),
		"width":        wDim,
		"height":       hDim,
		"fps":          fps,
		"volume":       1.0,
		"denoise":      anyDenoise,
		"loudnorm":     anyLoudnorm,
		"clips":        clips,
	}
	if bgmAbs != "" {
		payload["bgm_path"] = bgmAbs
		if bgmVol <= 0 {
			bgmVol = 0.18
		}
		payload["bgm_volume"] = bgmVol
	}
	return payload, mergedSubs
}

func defaultClipStr(v, fb string) string {
	if strings.TrimSpace(v) == "" {
		return fb
	}
	return strings.TrimSpace(v)
}

func persistProjectOutputAssets(ctx context.Context, d *common.Deps, projectID, outAssetID, cleanAssetID, srtAssetID string) {
	if d == nil || d.DB == nil || d.DB.Pool == nil || projectID == "" {
		return
	}
	patch := map[string]any{}
	if outAssetID != "" {
		patch["output_asset_id"] = outAssetID
		patch["output_url"] = assetDownloadURL(outAssetID)
	}
	if cleanAssetID != "" {
		patch["clean_asset_id"] = cleanAssetID
		patch["clean_url"] = assetDownloadURL(cleanAssetID)
	}
	if srtAssetID != "" {
		patch["srt_asset_id"] = srtAssetID
		patch["srt_url"] = assetDownloadURL(srtAssetID)
	}
	_, _ = d.DB.Pool.Exec(ctx, `
		UPDATE clip_projects
		SET status='completed', render_config = COALESCE(render_config, '{}'::jsonb) || $2::jsonb, updated_at=NOW()
		WHERE id=$1
	`, projectID, marshalJSON(patch, "{}"))
}

// executeProjectEditRender 真实执行整工程多候选精准裁切、构图、音量、纠错字幕烧录与无缝拼接，落库真实 output_asset_id 与 output_url。
func executeProjectEditRender(d *common.Deps, workspaceID, userID, taskID string, req talkingRenderPayload, cands []renderCandidateSpec) {
	markProjFailed := func(fCtx context.Context) {
		if req.ProjectID != "" && d.DB != nil && d.DB.Pool != nil {
			_, _ = d.DB.Pool.Exec(fCtx, `UPDATE clip_projects SET status='failed', updated_at=NOW() WHERE id=$1`, req.ProjectID)
		}
	}
	defer recoverClipOpsPanic(d, workspaceID, taskID, "整工程智能剪辑渲染", markProjFailed)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	if d.Queue != nil {
		d.Queue.RegisterWorkspaceCancel(workspaceID, taskID, cancel)
		defer d.Queue.UnregisterCancel(taskID)
	}
	fail := func(msg string) {
		failTaskSafe(d, workspaceID, taskID, msg)
		fCtx, fCancel := context.WithTimeout(context.Background(), 5*time.Second)
		markProjFailed(fCtx)
		fCancel()
	}

	if d.Media == nil || d.Storage == nil {
		fail("媒体渲染侧车或存储服务未初始化")
		return
	}
	srcAsset, err := loadAsset(ctx, d, workspaceID, req.VideoAssetID)
	if err != nil || srcAsset.AbsPath == "" {
		fail("无法加载工程源视频素材，请确认源素材未被删除")
		return
	}
	if len(cands) == 0 {
		cands = loadProjectCandidatesForRender(ctx, d, req.ProjectID, req.CandidateIDs)
	}
	if len(cands) == 0 {
		fail("工程中没有可渲染的有效候选切片，请先执行分析或在审片中保留至少一条切片")
		return
	}

	bgmAbs := ""
	bgmVol := 0.18
	if req.Config != nil {
		if bgmID := strFromAny(req.Config["bgm_asset_id"]); bgmID != "" {
			if ba, bErr := loadAsset(ctx, d, workspaceID, bgmID); bErr == nil {
				bgmAbs = ba.AbsPath
			}
		}
		if bv := floatFromAny(req.Config["bgm_volume"]); bv > 0 {
			bgmVol = bv
		}
	}

	outRel := filepath.Join("assets", workspaceID, "clip_output", fmt.Sprintf("project_%s.mp4", taskID))
	outAbs, err := d.Storage.SafePath(outRel)
	if err != nil {
		fail("生成输出路径失败: " + err.Error())
		return
	}
	_ = os.MkdirAll(filepath.Dir(outAbs), 0o755)

	_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusRunning, 28, 1, 3, fmt.Sprintf("精准裁切并拼接 %d 段审片切片与纠错字幕", len(cands)), "", "", nil)
	editReq, mergedSubs := buildEditRenderRequest(srcAsset.AbsPath, outAbs, req, cands, true, bgmAbs, bgmVol)
	var renderRes map[string]any
	if err := d.Media.CallJSON(ctx, "/internal/v1/video/edit-render", editReq, &renderRes); err != nil {
		fail("整工程精准剪辑渲染失败: " + err.Error())
		return
	}
	outAsset, err := registerAssetAtPath(ctx, d, workspaceID, userID, "video", "clip_output", filepath.Base(outAbs), "video/mp4", req.ProjectID, outRel, outAbs, 0, "", map[string]any{
		"variant": "packaged", "mode": "edit_render", "clip_count": len(cands), "render_meta": renderRes,
	})
	if err != nil {
		fail(err.Error())
		return
	}

	// 生成无字幕干净母版 MP4 与标准 SRT 字幕文件
	_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusRunning, 72, 2, 3, "生成无字幕干净母版与标准 SRT 字幕", "", outAsset.ID, nil)
	var cleanAssetID, srtAssetID string
	cleanRel := filepath.Join("assets", workspaceID, "clip_output", fmt.Sprintf("project_clean_%s.mp4", taskID))
	if cleanAbs, cErr := d.Storage.SafePath(cleanRel); cErr == nil {
		cleanReq, _ := buildEditRenderRequest(srcAsset.AbsPath, cleanAbs, req, cands, false, bgmAbs, bgmVol)
		var cleanRes map[string]any
		if d.Media.CallJSON(ctx, "/internal/v1/video/edit-render", cleanReq, &cleanRes) == nil {
			if ca, rErr := registerAssetAtPath(ctx, d, workspaceID, userID, "video", "clip_output", filepath.Base(cleanAbs), "video/mp4", req.ProjectID, cleanRel, cleanAbs, 0, "", map[string]any{
				"variant": "clean_master", "mode": "edit_render", "clip_count": len(cands),
			}); rErr == nil {
				cleanAssetID = ca.ID
			}
		}
	}
	if srtText := buildSRT(mergedSubs); srtText != "" {
		if sa, sErr := registerAssetFromBytes(ctx, d, workspaceID, userID, "subtitle", "clip_output", fmt.Sprintf("project_%s.srt", taskID), "application/x-subrip", req.ProjectID, []byte(srtText), map[string]any{
			"cue_count": len(mergedSubs),
		}); sErr == nil {
			srtAssetID = sa.ID
		}
	}

	if d.DB != nil && d.DB.Pool != nil {
		for _, c := range cands {
			if c.ID != "" {
				_, _ = d.DB.Pool.Exec(ctx, `UPDATE clip_candidates SET output_asset_id=$2, clean_asset_id=NULLIF($3,''), updated_at=NOW() WHERE id=$1`, c.ID, outAsset.ID, cleanAssetID)
			}
		}
		persistProjectOutputAssets(ctx, d, req.ProjectID, outAsset.ID, cleanAssetID, srtAssetID)
	}

	outURL := assetDownloadURL(outAsset.ID)
	_ = d.Queue.UpdateProgress(context.Background(), workspaceID, taskID, queue.StatusCompleted, 100, 3, 3, "整工程剪辑成片交付完成", "", outAsset.ID, map[string]any{
		"project_id": req.ProjectID, "output_asset_id": outAsset.ID, "output_url": outURL, "video_url": outURL,
		"clean_asset_id": cleanAssetID, "clean_url": assetDownloadURL(cleanAssetID),
		"srt_asset_id": srtAssetID, "srt_url": assetDownloadURL(srtAssetID),
		"clip_count": len(cands), "subtitle_count": len(mergedSubs), "mode": "edit_render",
	})
}
