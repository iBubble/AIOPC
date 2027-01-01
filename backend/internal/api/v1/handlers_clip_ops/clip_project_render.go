package handlers_clip_ops

import (
	"context"
	"encoding/json"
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
	RangeID        string
	AssetID        string
	InputPath      string
	Title          string
	StartSec       float64
	EndSec         float64
	FramingMode    string
	CropMode       string
	FaceTrackMeta  map[string]any
	Volume         float64
	Denoise        bool
	Loudnorm       bool
	Subtitles      []SubtitleCueItem
	ApprovalStatus string
}

func mapFramingToCropMode(framing string) string {
	switch strings.ToLower(strings.TrimSpace(framing)) {
	case "crop_fill", "face_track", "portrait_follow", "dual_split", "fill":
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
		SELECT id, title, start_frame, end_frame, fps, subtitle_cues, framing_mode, audio_config, approval_status,
		       COALESCE(ranges_json, '[]'::jsonb), COALESCE(face_track_meta, '{}'::jsonb)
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
		var subRaw, audRaw, rangesRaw, faceRaw []byte
		if rows.Scan(&id, &title, &startF, &endF, &fps, &subRaw, &framing, &audRaw, &approval, &rangesRaw, &faceRaw) != nil {
			continue
		}
		if fps <= 0 {
			fps = 30.0
		}
		aud := unmarshalJSONOr(audRaw, map[string]any{})
		denoise, _ := aud["denoise"].(bool)
		loudnorm, _ := aud["loudnorm"].(bool)
		faceMeta := unmarshalJSONOr(faceRaw, map[string]any{})
		cues := sanitizeSubtitleCues(unmarshalJSONOr(subRaw, []SubtitleCueItem{}))
		baseVol := extractCandidateVolume(aud)
		appStatus := strings.ToLower(strings.TrimSpace(approval))
		candStartSec, candEndSec := round3(float64(startF)/fps), round3(float64(endF)/fps)
		ranges, _, _, rErr := normalizeCandidateRanges(unmarshalJSONOr(rangesRaw, []CandidateRangeItem{}), fps, framing, "", startF, endF)
		if rErr != nil || len(ranges) == 0 {
			continue
		}
		for _, rg := range ranges {
			rgFraming := defaultClipStr(rg.FramingMode, framing)
			rgVol := rg.Volume
			if rgVol <= 0 {
				rgVol = baseVol
			}
			rgCues := cues
			if len(ranges) > 1 {
				rgCues = sliceCuesForCandidateRange(cues, candStartSec, candEndSec, rg.StartSec, rg.EndSec)
			}
			item := renderCandidateSpec{
				ID: id, RangeID: rg.ID, AssetID: rg.AssetID, Title: title,
				StartSec: rg.StartSec, EndSec: rg.EndSec, FramingMode: rgFraming,
				CropMode: mapFramingToCropMode(rgFraming), FaceTrackMeta: faceMeta,
				Volume: rgVol, Denoise: denoise, Loudnorm: loudnorm,
				Subtitles: rgCues, ApprovalStatus: appStatus,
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
	}
	if len(wantSet) > 0 {
		return all
	}
	if len(approved) > 0 {
		return approved
	}
	return nonRejected
}

func areCuesSourceAbsolute(startSec, endSec float64, cues []SubtitleCueItem) bool {
	segDur := endSec - startSec
	hasBeforeStart := false
	hasOverlap := false
	for _, cue := range cues {
		if cue.EndSec <= cue.StartSec {
			continue
		}
		if cue.EndSec > segDur+0.5 {
			return true
		}
		if startSec > 0.25 && cue.EndSec <= startSec-0.05 {
			hasBeforeStart = true
		}
		if startSec > 0.25 && cue.EndSec > startSec+0.02 && cue.StartSec < endSec-0.02 {
			hasOverlap = true
		}
	}
	if hasBeforeStart {
		return false
	}
	return hasOverlap
}

func normalizeSegmentSubtitles(startSec, endSec, segDur float64, cues []SubtitleCueItem) []SubtitleCueItem {
	if len(cues) == 0 || segDur <= 0.05 {
		return nil
	}
	isAbs := areCuesSourceAbsolute(startSec, endSec, cues)
	out := make([]SubtitleCueItem, 0, len(cues))
	for _, cue := range cues {
		txt := strings.TrimSpace(cue.Text)
		if txt == "" || cue.EndSec <= cue.StartSec {
			continue
		}
		var relStart, relEnd float64
		if isAbs {
			if cue.EndSec <= startSec+0.02 || cue.StartSec >= endSec-0.02 {
				continue
			}
			relStart = math.Max(0, cue.StartSec-startSec)
			relEnd = math.Min(segDur, cue.EndSec-startSec)
		} else {
			relStart = math.Max(0, cue.StartSec)
			relEnd = math.Min(segDur, cue.EndSec)
		}
		if relEnd <= relStart+0.02 {
			continue
		}
		out = append(out, SubtitleCueItem{Index: len(out) + 1, StartSec: round3(relStart), EndSec: round3(relEnd), Text: txt})
	}
	return out
}

func sliceCuesForCandidateRange(cues []SubtitleCueItem, candStartSec, candEndSec, rgStartSec, rgEndSec float64) []SubtitleCueItem {
	if len(cues) == 0 || rgEndSec <= rgStartSec {
		return nil
	}
	isCandAbs := areCuesSourceAbsolute(candStartSec, candEndSec, cues)
	out := make([]SubtitleCueItem, 0, len(cues))
	for _, cue := range cues {
		s, e := cue.StartSec, cue.EndSec
		if !isCandAbs && candStartSec > 0.25 {
			s += candStartSec
			e += candStartSec
		}
		if e <= rgStartSec+0.02 || s >= rgEndSec-0.02 {
			continue
		}
		out = append(out, SubtitleCueItem{
			Index:    len(out) + 1,
			StartSec: round3(math.Max(rgStartSec, s)),
			EndSec:   round3(math.Min(rgEndSec, e)),
			Text:     cue.Text,
		})
	}
	return out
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
		segSubs := make([]map[string]any, 0, len(c.Subtitles))
		for _, cue := range normalizeSegmentSubtitles(c.StartSec, c.EndSec, segDur, c.Subtitles) {
			if includeSubs {
				segSubs = append(segSubs, map[string]any{
					"start_sec": cue.StartSec,
					"end_sec":   cue.EndSec,
					"text":      cue.Text,
				})
			}
			mergedSubs = append(mergedSubs, SubtitleCueItem{
				Index:    len(mergedSubs) + 1,
				StartSec: round3(cursorSec + cue.StartSec),
				EndSec:   round3(cursorSec + cue.EndSec),
				Text:     cue.Text,
			})
		}
		clipPath := defaultClipStr(c.InputPath, srcAbsPath)
		fm := defaultClipStr(c.FramingMode, "keep_full")
		cm := c.CropMode
		if fm == "face_track" || fm == "portrait_follow" || fm == "dual_split" {
			cm = fm
		}
		clipItem := map[string]any{
			"input_path":   clipPath,
			"start_sec":    c.StartSec,
			"end_sec":      c.EndSec,
			"crop_mode":    cm,
			"framing_mode": fm,
			"volume":       c.Volume,
			"subtitles":    segSubs,
		}
		if len(c.FaceTrackMeta) > 0 {
			clipItem["face_track_meta"] = c.FaceTrackMeta
		}
		clips = append(clips, clipItem)
		cursorSec += segDur
	}

	crf := 20
	if req.Config != nil {
		if q := strings.ToLower(strFromAny(req.Config["quality"])); q == "high" || q == "lossless" {
			crf = 17
		} else if q == "draft" {
			crf = 23
		}
		if c := intFromAny(req.Config["crf"]); c >= 10 && c <= 35 {
			crf = c
		}
		if dn, ok := req.Config["denoise"].(bool); ok {
			anyDenoise = dn
		}
		if ln, ok := req.Config["loudnorm"].(bool); ok {
			anyLoudnorm = ln
		}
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
		"crf":          crf,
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
		SET status='completed',
		    render_config = COALESCE(render_config, '{}'::jsonb) || $2::jsonb,
		    started_at = COALESCE(started_at, NOW()),
		    finished_at = NOW(),
		    active_duration_ms = CASE
		        WHEN started_at IS NOT NULL THEN GREATEST(1, FLOOR(EXTRACT(EPOCH FROM (NOW() - started_at)) * 1000))::bigint
		        ELSE active_duration_ms
		    END,
		    updated_at=NOW()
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
	if req.Config != nil {
		if rawRIDs, ok := req.Config["range_ids"].([]any); ok && len(rawRIDs) > 0 {
			wantR := map[string]bool{}
			for _, v := range rawRIDs {
				if s := strFromAny(v); s != "" {
					wantR[s] = true
				}
			}
			filtered := make([]renderCandidateSpec, 0, len(cands))
			for _, c := range cands {
				if wantR[c.RangeID] {
					filtered = append(filtered, c)
				}
			}
			if len(filtered) > 0 {
				cands = filtered
			}
		}
	}
	if len(cands) == 0 {
		fail("工程中没有可渲染的有效候选切片，请先执行分析或在审片中保留至少一条切片")
		return
	}
	srcAssetSet := map[string]bool{srcAsset.ID: true}
	for i := range cands {
		if cands[i].AssetID != "" && cands[i].AssetID != srcAsset.ID {
			if ast, aErr := loadAsset(ctx, d, workspaceID, cands[i].AssetID); aErr == nil && ast.AbsPath != "" {
				cands[i].InputPath = ast.AbsPath
				srcAssetSet[ast.ID] = true
				continue
			}
		}
		cands[i].InputPath = srcAsset.AbsPath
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
		ftPatches := buildCandidateFaceTrackMetaPatches(cands, renderRes["face_track_meta"])
		updatedCands := map[string]bool{}
		for _, c := range cands {
			if c.ID == "" || updatedCands[c.ID] {
				continue
			}
			updatedCands[c.ID] = true
			_, _ = d.DB.Pool.Exec(ctx, `UPDATE clip_candidates SET output_asset_id=$2, clean_asset_id=NULLIF($3,''), updated_at=NOW() WHERE id=$1`, c.ID, outAsset.ID, cleanAssetID)
			if patch, ok := ftPatches[c.ID]; ok && len(patch) > 0 {
				if patchStr := marshalJSON(patch, "{}"); len(patchStr) > 2 {
					_, _ = d.DB.Pool.Exec(ctx, `UPDATE clip_candidates SET face_track_meta = COALESCE(face_track_meta,'{}'::jsonb) || $2::jsonb WHERE id=$1`, c.ID, patchStr)
				}
			}
		}
		persistProjectOutputAssets(ctx, d, req.ProjectID, outAsset.ID, cleanAssetID, srtAssetID)
		for srcID := range srcAssetSet {
			recordAssetLineageEdge(ctx, d, workspaceID, srcID, outAsset.ID, "clip_edit_render", taskID, map[string]any{"clip_project_id": req.ProjectID})
			if cleanAssetID != "" {
				recordAssetLineageEdge(ctx, d, workspaceID, srcID, cleanAssetID, "clip_clean_master", taskID, map[string]any{"clip_project_id": req.ProjectID})
			}
			if srtAssetID != "" {
				recordAssetLineageEdge(ctx, d, workspaceID, srcID, srtAssetID, "clip_subtitle_srt", taskID, map[string]any{"clip_project_id": req.ProjectID})
			}
		}
	}

	outURL := assetDownloadURL(outAsset.ID)
	_ = d.Queue.UpdateProgress(context.Background(), workspaceID, taskID, queue.StatusCompleted, 100, 3, 3, "整工程剪辑成片交付完成", "", outAsset.ID, map[string]any{
		"project_id": req.ProjectID, "output_asset_id": outAsset.ID, "output_url": outURL, "video_url": outURL,
		"clean_asset_id": cleanAssetID, "clean_url": assetDownloadURL(cleanAssetID),
		"srt_asset_id": srtAssetID, "srt_url": assetDownloadURL(srtAssetID),
		"clip_count": len(cands), "subtitle_count": len(mergedSubs), "mode": "edit_render",
	})
}

// buildCandidateFaceTrackMetaPatches 按 clip_index 将侧车返回的 face_track_meta 数组拆分并合并为合法 JSON Object，
// 防止直接将数组通过 jsonb || 写入导致破坏 clip_candidates.face_track_meta 的对象反序列化结构。
func buildCandidateFaceTrackMetaPatches(cands []renderCandidateSpec, rawFaceTrackMeta any) map[string]map[string]any {
	patches := make(map[string]map[string]any)
	if rawFaceTrackMeta == nil || len(cands) == 0 {
		return patches
	}
	clipIdxToCandID := make([]string, 0, len(cands))
	for _, c := range cands {
		if c.EndSec-c.StartSec <= 0.05 {
			continue
		}
		clipIdxToCandID = append(clipIdxToCandID, strings.TrimSpace(c.ID))
	}
	if len(clipIdxToCandID) == 0 {
		return patches
	}

	rawBytes, err := json.Marshal(rawFaceTrackMeta)
	if err != nil || len(rawBytes) == 0 {
		return patches
	}
	trimmed := strings.TrimSpace(string(rawBytes))
	if strings.HasPrefix(trimmed, "{") {
		var obj map[string]any
		if json.Unmarshal(rawBytes, &obj) == nil && len(obj) > 0 {
			for _, cid := range clipIdxToCandID {
				if cid != "" {
					patches[cid] = obj
				}
			}
		}
		return patches
	}
	if !strings.HasPrefix(trimmed, "[") {
		return patches
	}

	var arr []map[string]any
	if json.Unmarshal(rawBytes, &arr) != nil || len(arr) == 0 {
		return patches
	}
	grouped := make(map[string][]map[string]any)
	for i, item := range arr {
		if item == nil {
			continue
		}
		clipIdx := i
		if _, hasIdx := item["clip_index"]; hasIdx {
			clipIdx = intFromAny(item["clip_index"])
		}
		if clipIdx < 0 || clipIdx >= len(clipIdxToCandID) {
			continue
		}
		cid := clipIdxToCandID[clipIdx]
		if cid == "" {
			continue
		}
		grouped[cid] = append(grouped[cid], item)
	}
	for cid, tracks := range grouped {
		if len(tracks) == 0 {
			continue
		}
		obj := make(map[string]any, len(tracks[0])+4)
		if len(tracks) == 1 {
			for k, v := range tracks[0] {
				obj[k] = v
			}
		}
		if mode := strFromAny(tracks[0]["mode"]); mode != "" {
			obj["mode"] = mode
			if strFromAny(obj["strategy"]) == "" {
				obj["strategy"] = mode
			}
		}
		obj["clip_count"] = len(tracks)
		obj["clip_tracks"] = tracks
		patches[cid] = obj
	}
	return patches
}
