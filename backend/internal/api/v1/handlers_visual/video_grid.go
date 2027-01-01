package handlers_visual

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/srvor"
	"github.com/google/uuid"
)

func normalizeTrimPercentRatio(v *float64) (float64, error) {
	if v == nil {
		return 0, nil
	}
	raw := *v
	if raw < 0 || raw > 30 {
		return 0, fmt.Errorf("trim_percent 须在 0–30 之间")
	}
	if raw > 0.30 {
		return raw / 100.0, nil
	}
	return raw, nil
}

func handleGridStoryboardSplit(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		var req struct {
			AssetID           string   `json:"asset_id"`
			GridCount         int      `json:"grid_count"` // 6 | 9 | 18 | 25
			Cols              *int     `json:"cols"`
			Rows              *int     `json:"rows"`
			CropMargin        float64  `json:"crop_margin"`         // 0..0.30
			TrimMargin        bool     `json:"trim_margin"`         // 兼容前端布尔自动裁边开关
			TrimPercent       *float64 `json:"trim_percent"`        // 0..30 (%) 或 0..0.30 (比例)，上下说明条裁边
			TrimTopPercent    *float64 `json:"trim_top_percent"`    // 可选独立上裁边
			TrimBottomPercent *float64 `json:"trim_bottom_percent"` // 可选独立下裁边
			ClearCornerRatio  float64  `json:"clear_corner_ratio"`  // 0..0.35
			RemoveCornerBadge bool     `json:"remove_corner_badge"`
			TimeSec           float64  `json:"time_sec"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		trimRatio, err := normalizeTrimPercentRatio(req.TrimPercent)
		if err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
			return
		}
		trimTop, err := normalizeTrimPercentRatio(req.TrimTopPercent)
		if err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "trim_top_percent 须在 0–30 之间")
			return
		}
		trimBottom, err := normalizeTrimPercentRatio(req.TrimBottomPercent)
		if err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "trim_bottom_percent 须在 0–30 之间")
			return
		}
		if req.CropMargin == 0 && req.TrimMargin && trimRatio == 0 && trimTop == 0 && trimBottom == 0 {
			req.CropMargin = 0.04
		}
		if req.GridCount == 0 {
			req.GridCount = 9
		}
		if req.Cols == nil && req.GridCount != 6 && req.GridCount != 9 && req.GridCount != 18 && req.GridCount != 25 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "grid_count 仅支持 6/9/18/25 宫格（或显式传入 cols/rows）")
			return
		}
		if req.CropMargin < 0 || req.CropMargin > 0.30 || req.ClearCornerRatio < 0 || req.ClearCornerRatio > 0.35 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "crop_margin 范围 0–0.30，clear_corner_ratio 范围 0–0.35")
			return
		}
		srcAbs, _, _, err := resolveAssetRecord(r.Context(), d, claims.WorkspaceID, req.AssetID)
		if err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
			return
		}
		if !common.PrecheckSyncPoints(w, r, d, claims, "video_grid_split", 1) {
			return
		}

		batchID := "grid_" + uuid.NewString()[:10]
		outDir, err := d.Storage.SafePath(filepath.Join("exports", claims.WorkspaceID, batchID))
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		payload := map[string]any{
			"input_path":          srcAbs,
			"output_dir":          outDir,
			"mode":                "grid_split",
			"grid_count":          req.GridCount,
			"crop_margin":         req.CropMargin,
			"trim_percent":        trimRatio,
			"clear_corner_ratio":  req.ClearCornerRatio,
			"remove_corner_badge": req.RemoveCornerBadge,
			"image_format":        "png",
			"time_sec":            req.TimeSec,
		}
		if trimTop > 0 {
			payload["trim_top_percent"] = trimTop
		}
		if trimBottom > 0 {
			payload["trim_bottom_percent"] = trimBottom
		}
		if req.Cols != nil && req.Rows != nil {
			payload["cols"] = *req.Cols
			payload["rows"] = *req.Rows
		}
		var res map[string]any
		if req.RemoveCornerBadge || trimRatio > 0 || trimTop > 0 || trimBottom > 0 {
			res, err = d.Media.GridSplit(r.Context(), payload)
		} else {
			res, err = d.Media.ExtractFrames(r.Context(), payload)
		}
		if err != nil {
			common.Error(w, http.StatusBadGateway, common.CodeUpstream, "宫格分镜拆格失败: "+err.Error())
			return
		}
		rawFrames, _ := res["frames"].([]any)
		cells := make([]map[string]any, 0, len(rawFrames))
		for _, rf := range rawFrames {
			fm, ok := rf.(map[string]any)
			if !ok {
				continue
			}
			p, _ := fm["path"].(string)
			data, rErr := os.ReadFile(p)
			if rErr != nil {
				continue
			}
			idx := toInt(fm["index"])
			saved, sErr := saveAndRegisterAsset(r.Context(), d, claims.WorkspaceID, claims.UserID, "image", "grid_cell",
				fmt.Sprintf("cell_%02d.png", idx), "image/png", batchID, "storyboard", data, map[string]any{
					"grid_batch_id": batchID, "cell_index": idx, "row": toInt(fm["row"]), "col": toInt(fm["col"]),
				})
			if sErr != nil {
				continue
			}
			cells = append(cells, map[string]any{
				"index": idx, "row": toInt(fm["row"]), "col": toInt(fm["col"]),
				"asset_id": saved.ID, "url": saved.SignedURL, "width": toInt(fm["width"]), "height": toInt(fm["height"]),
			})
		}
		recDur := map[int]int{6: 10, 9: 15, 18: 20, 25: 30}[req.GridCount]
		if recDur == 0 {
			recDur = len(cells) * 2
		}
		if len(cells) > 0 {
			_ = common.CommitSyncPoints(r.Context(), d, claims, "video_grid_split", fmt.Sprintf("宫格分镜拆格 %d格", req.GridCount), 1)
		}
		cellRatio, cellW, cellH := inferGridCellsAspectRatio(cells)
		outPayload := map[string]any{
			"batch_id":                 batchID,
			"grid_count":               req.GridCount,
			"cols":                     toInt(res["cols"]),
			"rows":                     toInt(res["rows"]),
			"trim_percent":             trimRatio,
			"remove_corner_badge":      req.RemoveCornerBadge,
			"badges_removed_count":     toInt(res["badges_removed_count"]),
			"recommended_duration_sec": recDur,
			"cells":                    cells,
		}
		if cellRatio != "" {
			outPayload["aspect_ratio"] = cellRatio
			outPayload["cell_width"] = cellW
			outPayload["cell_height"] = cellH
		}
		common.OK(w, outPayload)
	}
}

type gridShotItem struct {
	Index         int    `json:"index"`
	AssetID       string `json:"asset_id"`
	Title         string `json:"title,omitempty"`
	VisualPrompt  string `json:"visual_prompt,omitempty"`
	Prompt        string `json:"prompt"`
	InpaintPrompt string `json:"inpaint_prompt"` // 非空时先调用 Qwen-Image-Edit-2511 局部重绘修复
	DurationSec   int    `json:"duration_sec"`   // 支持 1–10 秒动态节奏（建议 4–6 秒）
	Duration      int    `json:"duration"`       // 兼容别名
	ChainPrev     bool   `json:"chain_prev"`     // true 表示以第 i-1 镜真实尾帧作为本镜首帧实现一镜到底
	Skip          bool   `json:"skip"`           // 兼容旧字段：true 等价于 excluded
	Status        string `json:"status"`         // active | skip_ai(暂不写此镜) | excluded(不使用此镜)
	Mode          string `json:"mode"`           // 兼容别名：active | skip_ai | excluded
}

type gridComposeQualityOptions struct {
	QualityPreset string // cinema_21 | cinema_max | pika_fast | turbo_8
	ShortEdge     int    // 768 | 544 | 512
	AntiLiquify   string // balanced | max | off
	FaceRefine    bool   // 默认 true
	CRF           int    // 默认 16（cinema_max 为 15）
}

func resolveGridQualitySettings(opts gridComposeQualityOptions) (preset, turboMode string, steps int, flowShift float64, samplerMode, antiLiquify string, shortEdge, crf int) {
	preset = strings.ToLower(strings.TrimSpace(opts.QualityPreset))
	shortEdge = opts.ShortEdge
	if shortEdge != 512 && shortEdge != 544 && shortEdge != 768 {
		shortEdge = 768
	}
	al := strings.ToLower(strings.TrimSpace(opts.AntiLiquify))
	crf = opts.CRF
	switch preset {
	case "cinema_max":
		turboMode, steps, flowShift, samplerMode, antiLiquify = "", 25, 12.0, "res_multistep", "max"
		if crf < 12 || crf > 28 {
			crf = 15
		}
	case "pika_fast":
		turboMode, steps, flowShift, samplerMode, antiLiquify = "pika_4step", 5, 6.0, "res_multistep", "max"
		if crf < 12 || crf > 28 {
			crf = 16
		}
	case "turbo_8":
		turboMode, steps, flowShift, samplerMode, antiLiquify = "fl2v_turbo8", 9, 6.0, "euler", "max"
		if crf < 12 || crf > 28 {
			crf = 16
		}
	default:
		preset = "cinema_21"
		turboMode, steps, flowShift, samplerMode = "", 21, 12.0, "res_multistep"
		if al == "max" || al == "off" || al == "balanced" {
			antiLiquify = al
		} else {
			antiLiquify = "balanced"
		}
		if crf < 12 || crf > 28 {
			crf = 16
		}
	}
	return
}

func gridTemplateDuration(gridCount int) int {
	return map[int]int{6: 10, 9: 15, 18: 20, 25: 30}[gridCount]
}

func resolveGridShotStatus(s gridShotItem) (string, error) {
	raw := strings.ToLower(strings.TrimSpace(s.Status))
	if raw == "" {
		raw = strings.ToLower(strings.TrimSpace(s.Mode))
	}
	if s.Skip && raw == "" {
		return "excluded", nil
	}
	switch raw {
	case "", "active":
		if s.Skip {
			return "excluded", nil
		}
		return "active", nil
	case "skip_ai", "skip-ai":
		return "skip_ai", nil
	case "excluded", "skip", "skipped":
		return "excluded", nil
	default:
		return "", fmt.Errorf("第 %d 镜状态 %q 无效，仅支持 active / skip_ai / excluded", s.Index, raw)
	}
}

func handleGridStoryboardCompose(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		var req struct {
			Title               string         `json:"title"`
			SourceAssetID       string         `json:"source_asset_id"`
			Brief               string         `json:"brief"`
			AspectRatio         string         `json:"aspect_ratio"`
			AspectRatioExplicit bool           `json:"aspect_ratio_explicit"`
			FPS                 int            `json:"fps"`
			GridCount           int            `json:"grid_count"`
			TemplateDurationSec int            `json:"template_duration_sec"`
			GenerateScope       string         `json:"generate_scope"` // "all" | "kept"
			ReuseTaskID         string         `json:"reuse_task_id"`  // 局部重跑时指定复用的历史宫格任务 ID
			RerunIndices        []int          `json:"rerun_indices"`  // 需重跑的 1-based 分镜序号，其余保留段直接复用原成片
			AutoSFX             *bool          `json:"auto_sfx"`       // 默认 true
			AutoBGM             *bool          `json:"auto_bgm"`       // 默认 true
			BGMVolume           float64        `json:"bgm_volume"`
			QualityPreset       string         `json:"quality_preset"`
			ShortEdge           int            `json:"short_edge"`
			AntiLiquify         string         `json:"anti_liquify"`
			FaceRefine          *bool          `json:"face_refine"`
			CRF                 int            `json:"crf"`
			Shots               []gridShotItem `json:"shots"`
			Sync                bool           `json:"sync"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		scope := strings.ToLower(strings.TrimSpace(req.GenerateScope))
		if scope != "" && scope != "all" && scope != "kept" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "generate_scope 仅支持 all 或 kept")
			return
		}
		activeShots, totalDur, excludedCount, err := validateAndSelectGridShots(req.Shots, scope, req.GridCount, req.TemplateDurationSec)
		if err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
			return
		}
		if req.FPS <= 0 {
			req.FPS = 24
		}
		autoSFX, autoBGM := true, true
		if req.AutoSFX != nil {
			autoSFX = *req.AutoSFX
		}
		if req.AutoBGM != nil {
			autoBGM = *req.AutoBGM
		}
		faceRefine := true
		if req.FaceRefine != nil {
			faceRefine = *req.FaceRefine
		}
		qualityOpts := gridComposeQualityOptions{
			QualityPreset: req.QualityPreset, ShortEdge: req.ShortEdge, AntiLiquify: req.AntiLiquify,
			FaceRefine: faceRefine, CRF: req.CRF,
		}
		effPreset, _, _, _, _, effAL, effSE, effCRF := resolveGridQualitySettings(qualityOpts)
		audioOpts := gridComposeAudioOptions{
			AutoSFX: autoSFX, AutoBGM: autoBGM, Brief: strings.TrimSpace(req.Brief), BGMVolume: req.BGMVolume,
		}
		effRatio, ratioCorrected, detectedCellRatio := reconcileGridComposeAspectRatio(
			r.Context(), d, claims.WorkspaceID, req.AspectRatio, req.AspectRatioExplicit, activeShots,
		)
		req.AspectRatio = effRatio
		reuseTaskID := strings.TrimSpace(req.ReuseTaskID)
		rerunIndices := req.RerunIndices
		pricingQty := len(activeShots)
		if reuseTaskID != "" {
			reusableMap := loadReusableGridClips(r.Context(), d, claims.WorkspaceID, reuseTaskID)
			if len(reusableMap) == 0 {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "未在当前工作空间找到可复用的历史宫格分段: "+reuseTaskID)
				return
			}
			rerunSet := map[int]bool{}
			for _, idx := range rerunIndices {
				if idx > 0 {
					rerunSet[idx] = true
				}
			}
			needRun := 0
			for i := range activeShots {
				segNum := i + 1
				if (len(rerunSet) == 0 || rerunSet[segNum]) || reusableMap[segNum] == "" {
					needRun++
				}
			}
			if needRun <= 0 {
				needRun = 1
			}
			pricingQty = needRun
		}
		taskTitle := "宫格分镜合成 · " + truncateRunes(req.Title, 32)
		if reuseTaskID != "" {
			taskTitle = "局部重跑重拼 · " + truncateRunes(req.Title, 32)
		}
		task, err := createAsyncTask(r.Context(), d, &queue.Task{
			WorkspaceID:     claims.WorkspaceID,
			UserID:          claims.UserID,
			Module:          "video",
			SubMode:         "grid_storyboard_compose",
			Engine:          "srvor_local",
			PricingKey:      "video_grid_compose",
			PricingQuantity: pricingQty,
			Title:           taskTitle,
			SegTotal:        len(activeShots),
			Stage:           "排队合成宫格分镜",
			ParamsSnapshot: map[string]any{
				"title": req.Title, "source_asset_id": strings.TrimSpace(req.SourceAssetID),
				"brief": audioOpts.Brief, "aspect_ratio": effRatio, "aspect_ratio_explicit": req.AspectRatioExplicit,
				"aspect_ratio_auto_corrected": ratioCorrected, "detected_cell_aspect_ratio": detectedCellRatio,
				"fps": req.FPS, "generate_scope": scope, "grid_count": req.GridCount,
				"reuse_task_id": reuseTaskID, "rerun_indices": rerunIndices,
				"auto_sfx": autoSFX, "auto_bgm": autoBGM, "bgm_volume": req.BGMVolume,
				"quality_preset": effPreset, "short_edge": effSE, "anti_liquify": effAL,
				"face_refine": faceRefine, "crf": effCRF,
				"total_duration_sec": totalDur, "excluded_count": excludedCount, "shots": activeShots,
			},
		})
		if err != nil {
			common.WriteTaskCreateError(w, err)
			return
		}

		runFn := func(ctx context.Context) (*savedAsset, error) {
			return executeGridComposeWithReuse(ctx, d, claims.WorkspaceID, claims.UserID, task.ID, req.AspectRatio, req.FPS, activeShots, false, reuseTaskID, rerunIndices, audioOpts, qualityOpts)
		}
		timeout := scaledMultiSegmentTimeout(pricingQty, 30*time.Minute, 90*time.Minute, 12*time.Hour)
		if req.Sync {
			asset, err := runFn(r.Context())
			if err != nil {
				updateTaskProgress(r.Context(), d, claims.WorkspaceID, task.ID, queue.StatusFailed, 0, 0, len(activeShots), "宫格合成失败", err.Error(), "", nil)
				common.Error(w, http.StatusBadGateway, common.CodeUpstream, err.Error())
				return
			}
			common.OK(w, map[string]any{"task_id": task.ID, "status": queue.StatusCompleted, "total_duration_sec": totalDur, "asset": asset})
			return
		}
		launchTaskRunner(d, claims.WorkspaceID, task.ID, timeout, func(ctx context.Context) error {
			_, err := runFn(ctx)
			return err
		})
		common.OK(w, map[string]any{
			"task_id": task.ID, "status": task.Status, "active_shots": len(activeShots),
			"excluded_count": excludedCount, "total_duration_sec": totalDur, "generate_scope": scope,
		})
	}
}

func validateAndSelectGridShots(shots []gridShotItem, scope string, gridCount, templateDur int) ([]gridShotItem, int, int, error) {
	active := make([]gridShotItem, 0, len(shots))
	totalDur, excludedCount := 0, 0
	for _, s := range shots {
		st, err := resolveGridShotStatus(s)
		if err != nil {
			return nil, 0, 0, err
		}
		s.Status = st
		if st == "excluded" {
			excludedCount++
			continue
		}
		if strings.TrimSpace(s.AssetID) == "" {
			if scope != "" {
				return nil, 0, 0, fmt.Errorf("第 %d 镜缺少有效首帧 asset_id", s.Index)
			}
			continue
		}
		if s.DurationSec == 0 && s.Duration > 0 {
			s.DurationSec = s.Duration
		}
		if s.DurationSec <= 0 {
			if scope != "" {
				return nil, 0, 0, fmt.Errorf("第 %d 镜时长无效（须为 1–10 秒）", s.Index)
			}
			s.DurationSec = 4
		}
		if s.DurationSec > 10 {
			s.DurationSec = 10
		}
		if scope != "" && strings.TrimSpace(s.Prompt) == "" {
			return nil, 0, 0, fmt.Errorf("第 %d 镜缺少动作提示词（即使标记「暂不写此镜」也需手填动作）", s.Index)
		}
		totalDur += s.DurationSec
		active = append(active, s)
	}
	if len(active) == 0 {
		return nil, 0, excludedCount, fmt.Errorf("至少保留 1 个有效分镜镜头参与合成")
	}
	if scope == "all" {
		if excludedCount > 0 {
			return nil, 0, excludedCount, fmt.Errorf("生成完整成片要求保留全部镜头（当前有 %d 镜被标记为不使用）", excludedCount)
		}
		if gridCount > 0 && len(active) != gridCount {
			return nil, 0, excludedCount, fmt.Errorf("生成完整成片须包含全部 %d 个镜头（当前 %d 个）", gridCount, len(active))
		}
	}
	if totalDur > 250 {
		return nil, 0, excludedCount, fmt.Errorf("成片总时长 %d 秒超出上限（最大 250 秒）", totalDur)
	}
	return active, totalDur, excludedCount, nil
}

func executeGridCompose(ctx context.Context, d *common.Deps, wsID, userID, taskID, ratio string, fps int, shots []gridShotItem) (*savedAsset, error) {
	return executeGridComposeWithResumeAndAudio(ctx, d, wsID, userID, taskID, ratio, fps, shots, false, gridComposeAudioOptions{AutoSFX: true, AutoBGM: true})
}

func loadReusableGridClips(ctx context.Context, d *common.Deps, wsID, taskID string) map[int]string {
	out := map[int]string{}
	if hasDB(d) {
		rows, err := d.DB.Pool.Query(ctx, `
			SELECT seg_index, COALESCE(output_asset_id,'')
			FROM task_segments
			WHERE task_id=$1 AND COALESCE(output_asset_id,'') <> ''
			ORDER BY seg_index ASC
		`, taskID)
		if err == nil {
			defer rows.Close()
			for rows.Next() {
				var idx int
				var aid string
				if rows.Scan(&idx, &aid) == nil && idx > 0 && aid != "" {
					if absPath, _, _, rErr := resolveAssetRecord(ctx, d, wsID, aid); rErr == nil && absPath != "" {
						if fi, sErr := os.Stat(absPath); sErr == nil && fi.Size() > 0 {
							out[idx] = aid
						}
					}
				}
			}
		}
	}
	if payload := loadTaskResultPayload(ctx, d, wsID, taskID); len(payload) > 0 {
		if rawList, ok := payload["completed_segments"].([]any); ok {
			for i, raw := range rawList {
				m, ok := raw.(map[string]any)
				if !ok {
					continue
				}
				aid, _ := m["asset_id"].(string)
				idx := i + 1
				if v, ok := m["seg_index"].(float64); ok && int(v) > 0 {
					idx = int(v)
				}
				if idx <= 0 || aid == "" {
					continue
				}
				if _, exists := out[idx]; exists {
					continue
				}
				if absPath, _, _, rErr := resolveAssetRecord(ctx, d, wsID, aid); rErr == nil && absPath != "" {
					if fi, sErr := os.Stat(absPath); sErr == nil && fi.Size() > 0 {
						out[idx] = aid
					}
				}
			}
		}
	}
	return out
}

func extractGridClipLastFrame(ctx context.Context, d *common.Deps, clipAbs string, mp4Bytes []byte, segNum int) *srvor.FilePart {
	if d == nil {
		return nil
	}
	raw := mp4Bytes
	if len(raw) == 0 && strings.TrimSpace(clipAbs) != "" {
		if b, err := os.ReadFile(clipAbs); err == nil {
			raw = b
		}
	}
	if d.SRVOR != nil && len(raw) > 0 {
		if lf, err := d.SRVOR.ExtractLastFrame(ctx, srvor.FilePart{
			Filename: fmt.Sprintf("grid_seg_%02d.mp4", segNum),
			Data:     raw,
		}); err == nil && lf != nil && lf.IsBinary && len(lf.BinaryData) > 0 {
			return &srvor.FilePart{Filename: fmt.Sprintf("lastframe_%02d.png", segNum), Data: lf.BinaryData}
		}
	}
	if d.Media != nil && strings.TrimSpace(clipAbs) != "" {
		tmpOut := filepath.Join(os.TempDir(), fmt.Sprintf("opc_grid_lf_%d_%d.png", segNum, time.Now().UnixNano()))
		defer os.Remove(tmpOut)
		if _, err := d.Media.Thumbnail(ctx, clipAbs, tmpOut, 9999.0, 1920); err == nil {
			if data, rErr := os.ReadFile(tmpOut); rErr == nil && len(data) > 0 {
				return &srvor.FilePart{Filename: fmt.Sprintf("lastframe_%02d.png", segNum), Data: data}
			}
		}
	}
	return nil
}

func adaptPromptForContinuousBridge(prompt, nextPrompt string) string {
	p := strings.TrimSpace(prompt)
	replacer := strings.NewReplacer(
		"camera remains still.", "",
		"camera remains still", "",
		"camera stays still.", "",
		"camera stays still", "",
		"completely still", "moving smoothly forward",
		"Static wide shot,", "Smooth continuous tracking shot,",
		"Static hold", "Continuous flowing motion",
		"static hold", "continuous flowing motion",
	)
	p = strings.TrimSpace(strings.Join(strings.Fields(replacer.Replace(p)), " "))
	if p == "" {
		p = "Smooth continuous camera and subject motion"
	}
	np := strings.TrimSpace(nextPrompt)
	if np != "" {
		return fmt.Sprintf("%s, seamlessly transitioning into the next continuous beat (%s)", p, truncateRunes(np, 90))
	}
	return p + ", seamlessly transitioning continuously into the next frame"
}

func executeGridComposeWithResume(ctx context.Context, d *common.Deps, wsID, userID, taskID, ratio string, fps int, shots []gridShotItem, resume bool) (*savedAsset, error) {
	return executeGridComposeFull(ctx, d, wsID, userID, taskID, ratio, fps, shots, resume,
		gridComposeAudioOptions{AutoSFX: true, AutoBGM: true},
		gridComposeQualityOptions{QualityPreset: "cinema_21", ShortEdge: 768, AntiLiquify: "balanced", FaceRefine: true, CRF: 16},
	)
}

func executeGridComposeWithResumeAndAudio(ctx context.Context, d *common.Deps, wsID, userID, taskID, ratio string, fps int, shots []gridShotItem, resume bool, audioOpts gridComposeAudioOptions) (*savedAsset, error) {
	return executeGridComposeFull(ctx, d, wsID, userID, taskID, ratio, fps, shots, resume, audioOpts,
		gridComposeQualityOptions{QualityPreset: "cinema_21", ShortEdge: 768, AntiLiquify: "balanced", FaceRefine: true, CRF: 16},
	)
}

func executeGridComposeFull(ctx context.Context, d *common.Deps, wsID, userID, taskID, ratio string, fps int, shots []gridShotItem, resume bool, audioOpts gridComposeAudioOptions, qualityOpts gridComposeQualityOptions) (*savedAsset, error) {
	return executeGridComposeWithReuse(ctx, d, wsID, userID, taskID, ratio, fps, shots, resume, "", nil, audioOpts, qualityOpts)
}

func executeGridComposeWithReuse(ctx context.Context, d *common.Deps, wsID, userID, taskID, ratio string, fps int, shots []gridShotItem, resume bool, reuseTaskID string, rerunIndices []int, audioOpts gridComposeAudioOptions, qualityOpts gridComposeQualityOptions) (*savedAsset, error) {
	if strings.TrimSpace(ratio) == "" || strings.EqualFold(strings.TrimSpace(ratio), "adaptive") {
		ratio, _, _ = reconcileGridComposeAspectRatio(ctx, d, wsID, ratio, false, shots)
	}
	effPreset, effTurbo, effSteps, effFlowShift, effSampler, effAntiLiq, effShortEdge, effCRF := resolveGridQualitySettings(qualityOpts)
	clipPaths := make([]string, 0, len(shots))
	trimDurations := make([]float64, 0, len(shots))
	trimStartFrames := make([]int, 0, len(shots))
	fitModes := make([]string, 0, len(shots))
	completedSegments := make([]map[string]any, 0, len(shots))
	rerunSet := make(map[int]bool, len(rerunIndices))
	for _, idx := range rerunIndices {
		if idx > 0 {
			rerunSet[idx] = true
		}
	}
	reusable := map[int]string{}
	reuseBase := strings.TrimSpace(reuseTaskID)
	if reuseBase != "" && reuseBase != taskID {
		for idx, aid := range loadReusableGridClips(ctx, d, wsID, reuseBase) {
			if len(rerunSet) > 0 && !rerunSet[idx] {
				reusable[idx] = aid
			}
		}
	}
	if resume {
		for idx, aid := range loadReusableGridClips(ctx, d, wsID, taskID) {
			if aid != "" {
				reusable[idx] = aid
			}
		}
	}
	shortID := taskID
	if len(shortID) > 6 {
		shortID = shortID[len(shortID)-6:]
	}
	totalVideoDur := 0
	for _, s := range shots {
		dur := s.DurationSec
		if dur <= 0 {
			dur = 4
		}
		totalVideoDur += dur
	}

	var audioDesign gridAudioDesign
	if audioOpts.AutoSFX || audioOpts.AutoBGM {
		updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, 6, 0, len(shots), "正在联合策划分镜环境音效与连贯纯器乐 BGM", "", "", nil)
		audioDesign = planGridAudioDesign(ctx, d, audioOpts.Brief, shots)
	}

	var bgmAsset *savedAsset
	var bgmErr error
	// 使用带缓冲的结果通道传递并行 BGM 生成结果，避免主协程超时分支与子协程产生 Data Race
	type gridBGMResult struct {
		asset *savedAsset
		err   error
	}
	var bgmResCh chan gridBGMResult
	bgmCancel := func() {}
	if audioOpts.AutoBGM {
		tryReuseBGMFrom := func(srcTaskID string) {
			if bgmAsset != nil || strings.TrimSpace(srcTaskID) == "" {
				return
			}
			if payload := loadTaskResultPayload(ctx, d, wsID, srcTaskID); len(payload) > 0 {
				if prevBGMID, _ := payload["bgm_asset_id"].(string); strings.TrimSpace(prevBGMID) != "" {
					if absPath, fname, _, rErr := resolveAssetRecord(ctx, d, wsID, prevBGMID); rErr == nil && absPath != "" {
						if fi, sErr := os.Stat(absPath); sErr == nil && fi.Size() > 0 {
							bgmAsset = &savedAsset{ID: prevBGMID, Filename: fname, AbsPath: absPath}
						}
					}
				}
			}
		}
		if resume {
			tryReuseBGMFrom(taskID)
		}
		if bgmAsset == nil && reuseBase != "" && reuseBase != taskID {
			tryReuseBGMFrom(reuseBase)
		}
		if bgmAsset == nil {
			var bgmCtx context.Context
			bgmCtx, bgmCancel = context.WithTimeout(ctx, 10*time.Minute)
			bgmResCh = make(chan gridBGMResult, 1)
			go func() {
				asset, err := generateGridAutoBGM(bgmCtx, d, wsID, userID, taskID, totalVideoDur, audioDesign.BGMStyleEn)
				bgmResCh <- gridBGMResult{asset: asset, err: err}
			}()
		}
	}
	defer bgmCancel()

	var prevLastFrame *srvor.FilePart
	visualPlan := analyzeGridShotsVisualContext(ctx, d, wsID, audioOpts.Brief, shots)
	var gridAssetBible []string
	if visualPlan != nil {
		if lock := strings.TrimSpace(visualPlan.GlobalCharacterLock); lock != "" {
			gridAssetBible = append(gridAssetBible, lock)
		}
		if theme := strings.TrimSpace(visualPlan.GlobalStyleTheme); theme != "" {
			gridAssetBible = append(gridAssetBible, theme)
		}
	}
	prevPrompts := make([]string, 0, len(shots))
	chainedSegments := 0
	genSound := audioOpts.AutoSFX
	for i, shot := range shots {
		segNum := i + 1
		targetDur := shot.DurationSec
		if targetDur <= 0 {
			targetDur = 4
		}
		if targetDur > 10 {
			targetDur = 10
		}
		chainFromPrev := i > 0 && shot.ChainPrev
		chainToNext := i+1 < len(shots) && shots[i+1].ChainPrev
		fitMode := "trim"
		trimDur := float64(targetDur)
		if chainToNext {
			// 连续桥接镜头统一使用 speed 拟合目标时长：既完整保留首尾帧动作衔接，又严格锁定成片秒数
			fitMode = "speed"
		}
		segID := fmt.Sprintf("seg_%s_%02d", shortID, segNum)
		if len(reusable) > 0 {
			if aid := reusable[segNum]; aid != "" {
				if absPath, fname, _, rErr := resolveAssetRecord(ctx, d, wsID, aid); rErr == nil && absPath != "" {
					permURL := fmt.Sprintf("/api/v1/assets/%s/download?inline=1", aid)
					segMeta := map[string]any{
						"url": permURL, "duration_sec": targetDur, "chain_prev": chainFromPrev, "chain_to_next": chainToNext, "reused": true,
					}
					upsertTaskSegmentWithMeta(ctx, d, segID, taskID, segNum, queue.StatusCompleted, 0, float64(targetDur), shot.Prompt, aid, "", segMeta)
					completedSegments = append(completedSegments, map[string]any{
						"seg_index": segNum, "index": segNum, "asset_id": aid, "url": permURL,
						"filename": fname, "duration_sec": targetDur, "media_type": "video",
						"reused": true, "chain_prev": chainFromPrev, "chain_to_next": chainToNext,
					})
					clipPaths = append(clipPaths, absPath)
					trimDurations = append(trimDurations, trimDur)
					fitModes = append(fitModes, fitMode)
					if chainFromPrev {
						trimStartFrames = append(trimStartFrames, 1)
						chainedSegments++
					} else {
						trimStartFrames = append(trimStartFrames, 0)
					}
					if chainToNext {
						prevLastFrame = extractGridClipLastFrame(ctx, d, absPath, nil, segNum)
					} else {
						prevLastFrame = nil
					}
					reuseMsg := fmt.Sprintf("已复用第 %d/%d 格断点成片", segNum, len(shots))
					if reuseBase != "" && !resume {
						reuseMsg = fmt.Sprintf("已复用原任务第 %d/%d 格成片", segNum, len(shots))
					}
					updateTaskProgress(ctx, d, wsID, taskID, queue.StatusSegmented, 10+(segNum*75)/len(shots), segNum, len(shots),
						reuseMsg, "", aid, map[string]any{
							"completed_segments": completedSegments, "quality_preset": effPreset,
						})
					prevPrompts = append(prevPrompts, strings.TrimSpace(shot.Prompt))
					continue
				}
			}
		}

		updateTaskProgress(ctx, d, wsID, taskID, queue.StatusSegmented, 10+(i*75)/len(shots), segNum, len(shots),
			fmt.Sprintf("正在渲染第 %d/%d 格镜头 (%s)", segNum, len(shots), effPreset), "", "", map[string]any{
				"completed_segments": completedSegments, "quality_preset": effPreset,
			})
		var imgPart srvor.FilePart
		usedPrevFrame := false
		if chainFromPrev && prevLastFrame != nil {
			imgPart = *prevLastFrame
			usedPrevFrame = true
		} else {
			loadedPart, _, lErr := loadAssetFilePart(ctx, d, wsID, shot.AssetID)
			if lErr != nil {
				upsertTaskSegmentWithMeta(ctx, d, segID, taskID, segNum, queue.StatusFailed, 0, float64(targetDur), shot.Prompt, "", lErr.Error(), nil)
				return nil, lErr
			}
			imgPart = loadedPart
		}
		inpaint := strings.TrimSpace(shot.InpaintPrompt)
		prompt := strings.TrimSpace(shot.Prompt)
		// 仅在独立首帧且显式提供局部重绘指令（非与运镜 prompt 重复混填）时触发局部重绘
		if !usedPrevFrame && inpaint != "" && inpaint != prompt {
			inpaintCtx := attachVisualInferQueueHook(ctx, d, wsID, taskID, queue.StatusSegmented, 10+(i*75)/len(shots), segNum, len(shots),
				fmt.Sprintf("正在局部重绘第 %d/%d 格镜头", segNum, len(shots)))
			editResp, err := d.SRVOR.EditQwenImage(inpaintCtx, srvor.QwenEditRequest{
				Prompt: inpaint, Images: []srvor.FilePart{imgPart}, Size: "auto", N: 1,
			})
			if err != nil {
				upsertTaskSegmentWithMeta(ctx, d, segID, taskID, segNum, queue.StatusFailed, 0, float64(targetDur), prompt, "", err.Error(), nil)
				return nil, fmt.Errorf("第 %d 镜局部重绘失败: %w", segNum, err)
			}
			fixed, err := extractFirstImageBytes(ctx, editResp)
			if err != nil {
				upsertTaskSegmentWithMeta(ctx, d, segID, taskID, segNum, queue.StatusFailed, 0, float64(targetDur), prompt, "", err.Error(), nil)
				return nil, err
			}
			imgPart = srvor.FilePart{Filename: fmt.Sprintf("repaired_%02d.png", segNum), Data: fixed}
		}
		inputImages := []srvor.FilePart{imgPart}
		if chainToNext {
			if nextPart, _, nErr := loadAssetFilePart(ctx, d, wsID, shots[i+1].AssetID); nErr == nil && len(nextPart.Data) > 0 {
				inputImages = append(inputImages, nextPart)
			}
		}
		h3Dur := targetDur
		if h3Dur < 4 {
			h3Dur = 4 // H3 最小生成 4s；若连续桥接则通过 speed/keep 保留完整首尾运动
		}
		var nextShotPtr *gridShotItem
		if chainToNext && i+1 < len(shots) {
			nextShotPtr = &shots[i+1]
		}
		var extraNeg string
		var shotDiag map[string]any
		rawShotPrompt := strings.TrimSpace(shot.Prompt)
		prompt, extraNeg, shotDiag = buildGuardedGridShotPrompts(
			shot, nextShotPtr, segNum, usedPrevFrame, chainToNext, qualityOpts.FaceRefine, visualPlan,
		)
		continuityApplied := false
		if usedPrevFrame && len(prevPrompts) > 0 {
			prompt = ApplyMultiSegmentContinuityPolicy(prevPrompts, prompt, gridAssetBible)
			continuityApplied = true
		}
		h3Prompt := buildGridShotH3Prompt(prompt, audioDesign.ShotSFX[segNum], audioOpts.AutoSFX)
		negGrid := common.BuildDefaultPerformanceNegativeGuard(ctx, d, "en")
		negGrid = mergeUniquePromptClauses(
			negGrid,
			"sparkling white dots, glittering specks on skin, metallic sweat beads, flickering specular dots, high-frequency pixel shimmer, white dot artifacts",
			extraNeg,
		)
		if audioOpts.AutoSFX {
			negGrid = mergeUniquePromptClauses(negGrid, "gibberish speech, random talking, mumbled voice, phantom dialogue, sudden singing, background music")
		}
		var skipAdapt map[int]bool
		if usedPrevFrame {
			skipAdapt = map[int]bool{0: true}
		}
		inputImages, _ = adaptVideoReferenceImages(ctx, d, "fl2va", videoRefFitAuto, ratio, 0, 0, effShortEdge, inputImages, skipAdapt, nil)
		h3Ctx := attachH3QueueTimingHookWithStatus(ctx, d, wsID, taskID, queue.StatusSegmented, 10+((segNum-1)*75)/len(shots), segNum, len(shots),
			fmt.Sprintf("正在生成第 %d/%d 格视频片段", segNum, len(shots)))
		h3Res, err := d.SRVOR.GenerateH3VideoSync(h3Ctx, srvor.H3VideoRequest{
			Prompt: h3Prompt, Task: "fl2va", Duration: h3Dur, FPS: fps, AspectRatio: ratio,
			ShortEdge: effShortEdge, NumInferenceSteps: effSteps, FlowShift: effFlowShift,
			SamplerMode: effSampler, TurboMode: effTurbo, AntiLiquify: effAntiLiq,
			NegativePrompt: negGrid, GenerateSound: &genSound, InputImages: inputImages,
		})
		if err != nil {
			upsertTaskSegmentWithMeta(ctx, d, segID, taskID, segNum, queue.StatusFailed, 0, float64(targetDur), prompt, "", err.Error(), nil)
			return nil, fmt.Errorf("第 %d 镜生成视频片段失败: %w", segNum, err)
		}
		clipMeta := map[string]any{"task_id": taskID, "seg_index": segNum, "duration_sec": targetDur}
		segAsset, sErr := saveAndRegisterAsset(ctx, d, wsID, userID, "video", "grid_clip_seg",
			fmt.Sprintf("%s_shot_%02d.mp4", taskID, segNum), "video/mp4", taskID, fmt.Sprintf("shot_%02d", segNum), h3Res.MP4Bytes, clipMeta)
		var clipAbs, segIDAsset, segURL, segName string
		if sErr == nil && segAsset != nil {
			clipAbs, segIDAsset, segURL, segName = segAsset.AbsPath, segAsset.ID, segAsset.SignedURL, segAsset.Filename
		} else {
			_, clipAbs, _, _, err = d.Storage.SaveBytes(wsID, "grid_clips", fmt.Sprintf("%s_shot_%02d.mp4", taskID, segNum), bytes.NewReader(h3Res.MP4Bytes))
			if err != nil {
				return nil, err
			}
			segName = fmt.Sprintf("%s_shot_%02d.mp4", taskID, segNum)
		}
		segMeta := map[string]any{
			"url": segURL, "duration_sec": targetDur, "chain_prev": usedPrevFrame, "chain_to_next": chainToNext,
			"subject_type": shotDiag["subject_type"], "face_refine_applied": shotDiag["face_refine_applied"],
			"vlm_anchored": shotDiag["vlm_anchored"], "continuity_policy_applied": continuityApplied,
		}
		upsertTaskSegmentWithMeta(ctx, d, segID, taskID, segNum, queue.StatusCompleted, 0, float64(targetDur), prompt, segIDAsset, "", segMeta)
		prevPrompts = append(prevPrompts, rawShotPrompt)
		completedSegments = append(completedSegments, map[string]any{
			"seg_index": segNum, "index": segNum, "asset_id": segIDAsset, "url": segURL,
			"filename": segName, "duration_sec": targetDur, "media_type": "video",
			"chain_prev": usedPrevFrame, "chain_to_next": chainToNext,
		})
		updateTaskProgress(ctx, d, wsID, taskID, queue.StatusSegmented, 10+(segNum*75)/len(shots), segNum, len(shots),
			fmt.Sprintf("已完成第 %d/%d 格镜头", segNum, len(shots)), "", segIDAsset, map[string]any{
				"completed_segments": completedSegments, "quality_preset": effPreset,
			})
		clipPaths = append(clipPaths, clipAbs)
		trimDurations = append(trimDurations, trimDur)
		fitModes = append(fitModes, fitMode)
		if usedPrevFrame {
			trimStartFrames = append(trimStartFrames, 1)
			chainedSegments++
		} else {
			trimStartFrames = append(trimStartFrames, 0)
		}
		if chainToNext {
			prevLastFrame = extractGridClipLastFrame(ctx, d, clipAbs, h3Res.MP4Bytes, segNum)
		} else {
			prevLastFrame = nil
		}
	}
	bgmWarning := ""
	if bgmResCh != nil {
		bgmTimer := time.NewTimer(4 * time.Minute)
		defer bgmTimer.Stop()
		select {
		case res := <-bgmResCh:
			bgmAsset, bgmErr = res.asset, res.err
		case <-bgmTimer.C:
			bgmErr = fmt.Errorf("YuE2 并行配乐超时，已平滑降级跳过 BGM")
			bgmCancel()
		case <-ctx.Done():
			bgmCancel()
			return nil, ctx.Err()
		}
	}
	if bgmErr != nil {
		bgmWarning = bgmErr.Error()
		slog.Warn("宫格成片自动配乐已降级跳过", "task_id", taskID, "error", bgmWarning)
	}
	stageLabel := "正在执行高清拼接成片"
	if audioOpts.AutoSFX && bgmAsset != nil {
		stageLabel = "正在执行高清无痕拼接、音效去爆音与全片 BGM 混音"
	} else if audioOpts.AutoSFX {
		stageLabel = "正在执行高清拼接与分镜物理音效合成"
	} else if bgmAsset != nil {
		stageLabel = "正在执行高清拼接并铺设全片纯器乐 BGM"
	}
	progressMeta := map[string]any{
		"completed_segments": completedSegments, "auto_sfx": audioOpts.AutoSFX,
		"auto_bgm": audioOpts.AutoBGM, "bgm_mood": audioDesign.BGMMoodZh,
		"quality_preset": effPreset, "short_edge": effShortEdge, "anti_liquify": effAntiLiq,
		"chained_segments": chainedSegments,
	}
	if len(audioDesign.ShotSFX) > 0 {
		progressMeta["shot_sfx_map"] = audioDesign.ShotSFX
	}
	if bgmAsset != nil {
		progressMeta["bgm_asset_id"] = bgmAsset.ID
	}
	updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, 90, len(shots), len(shots), stageLabel, "", "", progressMeta)
	outRel := filepath.Join("assets", sanitizeForRel(wsID), "gen_video", fmt.Sprintf("grid_%s.mp4", taskID))
	outAbs, err := d.Storage.SafePath(outRel)
	if err != nil {
		return nil, err
	}
	concatReq := map[string]any{
		"input_paths": clipPaths, "output_path": outAbs, "mode": "concat",
		"target_fps": float64(fps), "crf": effCRF, "mute": !audioOpts.AutoSFX,
		"audio_declick": audioOpts.AutoSFX, "trim_durations": trimDurations,
		"trim_start_frames": trimStartFrames, "fit_modes": fitModes,
	}
	bgmApplied := false
	if bgmAsset != nil && strings.TrimSpace(bgmAsset.AbsPath) != "" {
		vol := audioOpts.BGMVolume
		if vol <= 0 {
			if audioOpts.AutoSFX {
				vol = 0.30
			} else {
				vol = 0.85
			}
		}
		concatReq["bgm_path"] = bgmAsset.AbsPath
		concatReq["bgm_volume"] = vol
		bgmApplied = true
	}
	concatRes, err := d.Media.ConcatVideo(ctx, concatReq)
	if err != nil {
		return nil, fmt.Errorf("宫格分镜合成拼接失败: %w", err)
	}
	var actualDurSec float64
	if mediaObj, ok := concatRes["media"].(map[string]any); ok {
		if durVal, ok := mediaObj["duration_sec"].(float64); ok && durVal > 0 {
			actualDurSec = durVal
		}
	}
	assetMeta := map[string]any{
		"task_id": taskID, "shots_count": len(shots), "silent_hard_cut": !audioOpts.AutoSFX && !bgmApplied,
		"auto_sfx": audioOpts.AutoSFX, "auto_bgm": audioOpts.AutoBGM, "bgm_applied": bgmApplied, "bgm_mood": audioDesign.BGMMoodZh,
		"quality_preset": effPreset, "short_edge": effShortEdge, "anti_liquify": effAntiLiq, "chained_segments": chainedSegments,
	}
	if actualDurSec > 0 {
		assetMeta["duration_sec"] = actualDurSec
	}
	if bgmAsset != nil {
		assetMeta["bgm_asset_id"] = bgmAsset.ID
	}
	asset, err := registerExistingFileAsset(ctx, d, wsID, userID, "video", "gen_video", filepath.Base(outAbs), "video/mp4", taskID, "grid_compose", outRel, outAbs, 0, "", assetMeta)
	if err != nil {
		return nil, err
	}
	donePayload := map[string]any{
		"asset": asset, "completed_segments": completedSegments,
		"auto_sfx": audioOpts.AutoSFX, "auto_bgm": audioOpts.AutoBGM,
		"bgm_applied": bgmApplied, "bgm_mood": audioDesign.BGMMoodZh,
		"quality_preset": effPreset, "short_edge": effShortEdge, "anti_liquify": effAntiLiq, "chained_segments": chainedSegments,
	}
	if actualDurSec > 0 {
		donePayload["duration_sec"] = actualDurSec
	}
	if bgmAsset != nil {
		donePayload["bgm_asset_id"] = bgmAsset.ID
	}
	if len(audioDesign.ShotSFX) > 0 {
		donePayload["shot_sfx_map"] = audioDesign.ShotSFX
	}
	if bgmWarning != "" {
		donePayload["bgm_warning"] = bgmWarning
	}
	updateTaskProgress(ctx, d, wsID, taskID, queue.StatusCompleted, 100, len(shots), len(shots), "宫格分镜合成完成", "", asset.ID, donePayload)
	return asset, nil
}

func sanitizeForRel(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "default"
	}
	return strings.NewReplacer("/", "_", "\\", "_", "..", "_", " ", "_").Replace(s)
}
