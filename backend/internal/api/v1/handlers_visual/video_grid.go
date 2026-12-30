package handlers_visual

import (
	"bytes"
	"context"
	"fmt"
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
		common.OK(w, map[string]any{
			"batch_id":                 batchID,
			"grid_count":               req.GridCount,
			"cols":                     toInt(res["cols"]),
			"rows":                     toInt(res["rows"]),
			"trim_percent":             trimRatio,
			"remove_corner_badge":      req.RemoveCornerBadge,
			"badges_removed_count":     toInt(res["badges_removed_count"]),
			"recommended_duration_sec": recDur,
			"cells":                    cells,
		})
	}
}

type gridShotItem struct {
	Index         int    `json:"index"`
	AssetID       string `json:"asset_id"`
	Prompt        string `json:"prompt"`
	InpaintPrompt string `json:"inpaint_prompt"` // 非空时先调用 Qwen-Image-Edit-2511 局部重绘修复
	DurationSec   int    `json:"duration_sec"`   // 建议 1 或 2 秒（兼容旧版 1..10）
	Duration      int    `json:"duration"`       // 兼容别名
	Skip          bool   `json:"skip"`           // 兼容旧字段：true 等价于 excluded
	Status        string `json:"status"`         // active | skip_ai(暂不写此镜) | excluded(不使用此镜)
	Mode          string `json:"mode"`           // 兼容别名：active | skip_ai | excluded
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
			AspectRatio         string         `json:"aspect_ratio"`
			FPS                 int            `json:"fps"`
			GridCount           int            `json:"grid_count"`
			TemplateDurationSec int            `json:"template_duration_sec"`
			GenerateScope       string         `json:"generate_scope"` // "all" | "kept"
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
		task, err := createAsyncTask(r.Context(), d, &queue.Task{
			WorkspaceID:     claims.WorkspaceID,
			UserID:          claims.UserID,
			Module:          "video",
			SubMode:         "grid_storyboard_compose",
			Engine:          "srvor_local",
			PricingKey:      "video_grid_compose",
			PricingQuantity: len(activeShots),
			Title:           "宫格分镜合成 · " + truncateRunes(req.Title, 32),
			SegTotal:        len(activeShots),
			Stage:           "排队合成宫格分镜",
			ParamsSnapshot: map[string]any{
				"title": req.Title, "aspect_ratio": req.AspectRatio, "fps": req.FPS,
				"generate_scope": scope, "grid_count": req.GridCount,
				"total_duration_sec": totalDur, "excluded_count": excludedCount, "shots": activeShots,
			},
		})
		if err != nil {
			common.WriteTaskCreateError(w, err)
			return
		}

		runFn := func(ctx context.Context) (*savedAsset, error) {
			return executeGridCompose(ctx, d, claims.WorkspaceID, claims.UserID, task.ID, req.AspectRatio, req.FPS, activeShots)
		}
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
		launchTaskRunner(d, claims.WorkspaceID, task.ID, 40*time.Minute, func(ctx context.Context) error {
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
				return nil, 0, 0, fmt.Errorf("第 %d 镜时长无效（须为 1–2 秒）", s.Index)
			}
			s.DurationSec = 2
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
	expectedDur := templateDur
	if expectedDur <= 0 && gridCount > 0 {
		expectedDur = gridTemplateDuration(gridCount)
	}
	if expectedDur <= 0 && scope != "" {
		expectedDur = gridTemplateDuration(len(shots))
	}
	if scope == "all" {
		if excludedCount > 0 {
			return nil, 0, excludedCount, fmt.Errorf("生成完整成片要求保留全部镜头（当前有 %d 镜被标记为不使用）", excludedCount)
		}
		if gridCount > 0 && len(active) != gridCount {
			return nil, 0, excludedCount, fmt.Errorf("生成完整成片须包含全部 %d 个镜头（当前 %d 个）", gridCount, len(active))
		}
		if expectedDur > 0 && totalDur != expectedDur {
			return nil, 0, excludedCount, fmt.Errorf("保留全部镜头时总时长须等于模板时长 %d 秒（当前 %d 秒）", expectedDur, totalDur)
		}
	} else if expectedDur > 0 {
		allKept := excludedCount == 0 && (gridCount == 0 || len(active) == gridCount)
		if scope == "kept" && allKept && totalDur != expectedDur {
			return nil, 0, excludedCount, fmt.Errorf("保留全部镜头时总时长须等于模板时长 %d 秒（当前 %d 秒）", expectedDur, totalDur)
		}
		if totalDur > expectedDur {
			return nil, 0, excludedCount, fmt.Errorf("删镜后总时长不能超过模板时长 %d 秒（当前 %d 秒）", expectedDur, totalDur)
		}
	}
	return active, totalDur, excludedCount, nil
}

func executeGridCompose(ctx context.Context, d *common.Deps, wsID, userID, taskID, ratio string, fps int, shots []gridShotItem) (*savedAsset, error) {
	clipPaths := make([]string, 0, len(shots))
	trimDurations := make([]float64, 0, len(shots))
	mute := false
	for i, shot := range shots {
		updateTaskProgress(ctx, d, wsID, taskID, queue.StatusSegmented, 10+(i*75)/len(shots), i+1, len(shots),
			fmt.Sprintf("正在处理第 %d/%d 格镜头", i+1, len(shots)), "", "", nil)
		imgPart, _, err := loadAssetFilePart(ctx, d, wsID, shot.AssetID)
		if err != nil {
			return nil, err
		}
		inpaint := strings.TrimSpace(shot.InpaintPrompt)
		prompt := strings.TrimSpace(shot.Prompt)
		// 仅在显式提供独立局部重绘指令（且非与运镜 prompt 重复混填）时触发局部重绘
		if inpaint != "" && inpaint != prompt {
			editResp, err := d.SRVOR.EditQwenImage(ctx, srvor.QwenEditRequest{
				Prompt: inpaint, Images: []srvor.FilePart{imgPart}, Size: "auto", N: 1,
			})
			if err != nil {
				return nil, fmt.Errorf("第 %d 镜局部重绘失败: %w", i+1, err)
			}
			fixed, err := extractFirstImageBytes(ctx, editResp)
			if err != nil {
				return nil, err
			}
			imgPart = srvor.FilePart{Filename: fmt.Sprintf("repaired_%02d.png", i+1), Data: fixed}
		}
		targetDur := shot.DurationSec
		if targetDur <= 0 {
			targetDur = 2
		}
		if targetDur > 10 {
			targetDur = 10
		}
		h3Dur := targetDur
		if h3Dur < 4 {
			h3Dur = 4 // H3 最小生成 4s，拼接阶段按 targetDur 精准裁切
		}
		if prompt == "" {
			prompt = "smooth natural cinematic camera motion preserving exact storyboard frame"
		}
		h3Res, err := d.SRVOR.GenerateH3VideoSync(ctx, srvor.H3VideoRequest{
			Prompt: prompt, Task: "fl2va", Duration: h3Dur, FPS: fps, AspectRatio: ratio,
			TurboMode: "fl2v_turbo4", GenerateSound: &mute, InputImages: []srvor.FilePart{imgPart},
		})
		if err != nil {
			return nil, fmt.Errorf("第 %d 镜生成视频片段失败: %w", i+1, err)
		}
		_, clipAbs, _, _, err := d.Storage.SaveBytes(wsID, "grid_clips", fmt.Sprintf("%s_shot_%02d.mp4", taskID, i+1), bytes.NewReader(h3Res.MP4Bytes))
		if err != nil {
			return nil, err
		}
		clipPaths = append(clipPaths, clipAbs)
		trimDurations = append(trimDurations, float64(targetDur))
	}
	updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, 90, len(shots), len(shots), "正在执行精准裁切与静音硬切拼接", "", "", nil)
	outRel := filepath.Join("assets", sanitizeForRel(wsID), "gen_video", fmt.Sprintf("grid_%s.mp4", taskID))
	outAbs, err := d.Storage.SafePath(outRel)
	if err != nil {
		return nil, err
	}
	if _, err := d.Media.ConcatVideo(ctx, map[string]any{
		"input_paths": clipPaths, "output_path": outAbs, "mode": "concat",
		"target_fps": float64(fps), "mute": true, "trim_durations": trimDurations,
	}); err != nil {
		return nil, fmt.Errorf("宫格分镜静音硬切合成失败: %w", err)
	}
	asset, err := registerExistingFileAsset(ctx, d, wsID, userID, "video", "gen_video", filepath.Base(outAbs), "video/mp4", taskID, "grid_compose", outRel, outAbs, 0, "", map[string]any{
		"task_id": taskID, "shots_count": len(shots), "silent_hard_cut": true,
	})
	if err != nil {
		return nil, err
	}
	updateTaskProgress(ctx, d, wsID, taskID, queue.StatusCompleted, 100, len(shots), len(shots), "宫格分镜合成完成", "", asset.ID, map[string]any{"asset": asset})
	return asset, nil
}

func sanitizeForRel(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "default"
	}
	return strings.NewReplacer("/", "_", "\\", "_", "..", "_", " ", "_").Replace(s)
}
