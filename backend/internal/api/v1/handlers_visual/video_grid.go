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

func handleGridStoryboardSplit(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		var req struct {
			AssetID          string  `json:"asset_id"`
			GridCount        int     `json:"grid_count"` // 6 | 9 | 18 | 25
			Cols             *int    `json:"cols"`
			Rows             *int    `json:"rows"`
			CropMargin       float64 `json:"crop_margin"`        // 0..0.30
			TrimMargin       bool    `json:"trim_margin"`        // 兼容前端布尔自动裁边开关
			ClearCornerRatio float64 `json:"clear_corner_ratio"` // 0..0.35
			TimeSec          float64 `json:"time_sec"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		if req.CropMargin == 0 && req.TrimMargin {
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

		batchID := "grid_" + uuid.NewString()[:10]
		outDir, err := d.Storage.SafePath(filepath.Join("exports", claims.WorkspaceID, batchID))
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		payload := map[string]any{
			"input_path":         srcAbs,
			"output_dir":         outDir,
			"mode":               "grid_split",
			"grid_count":         req.GridCount,
			"crop_margin":        req.CropMargin,
			"clear_corner_ratio": req.ClearCornerRatio,
			"image_format":       "png",
			"time_sec":           req.TimeSec,
		}
		if req.Cols != nil && req.Rows != nil {
			payload["cols"] = *req.Cols
			payload["rows"] = *req.Rows
		}
		res, err := d.Media.ExtractFrames(r.Context(), payload)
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
		common.OK(w, map[string]any{
			"batch_id":                 batchID,
			"grid_count":               req.GridCount,
			"cols":                     toInt(res["cols"]),
			"rows":                     toInt(res["rows"]),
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
	DurationSec   int    `json:"duration_sec"`   // 建议 1/2/3/5 秒
	Skip          bool   `json:"skip"`           // 标记不使用该镜
}

func handleGridStoryboardCompose(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		var req struct {
			Title       string         `json:"title"`
			AspectRatio string         `json:"aspect_ratio"`
			FPS         int            `json:"fps"`
			Shots       []gridShotItem `json:"shots"`
			Sync        bool           `json:"sync"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		activeShots := make([]gridShotItem, 0, len(req.Shots))
		for _, s := range req.Shots {
			if !s.Skip && strings.TrimSpace(s.AssetID) != "" {
				activeShots = append(activeShots, s)
			}
		}
		if len(activeShots) == 0 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "至少保留 1 个有效分镜镜头参与合成")
			return
		}
		if req.FPS <= 0 {
			req.FPS = 24
		}
		task, err := createAsyncTask(r.Context(), d, &queue.Task{
			WorkspaceID: claims.WorkspaceID,
			UserID:      claims.UserID,
			Module:      "video",
			SubMode:     "grid_storyboard_compose",
			Engine:      "srvor_local",
			Title:       "宫格分镜合成 · " + truncateRunes(req.Title, 32),
			SegTotal:    len(activeShots),
			Stage:       "排队合成宫格分镜",
			ParamsSnapshot: map[string]any{
				"title": req.Title, "aspect_ratio": req.AspectRatio, "fps": req.FPS, "shots": activeShots,
			},
		})
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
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
			common.OK(w, map[string]any{"task_id": task.ID, "status": queue.StatusCompleted, "asset": asset})
			return
		}
		launchTaskRunner(d, claims.WorkspaceID, task.ID, 40*time.Minute, func(ctx context.Context) error {
			_, err := runFn(ctx)
			return err
		})
		common.OK(w, map[string]any{"task_id": task.ID, "status": task.Status, "active_shots": len(activeShots)})
	}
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
