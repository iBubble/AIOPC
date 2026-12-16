package handlers_visual

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/srvor"
)

func executeProduct360(
	ctx context.Context, d *common.Deps, wsID, userID, taskID, productName string,
	squarePNG []byte, steps, durationSec, outputSize int, seed *int64,
) (*savedAsset, *savedAsset, error) {
	frontPart := srvor.FilePart{Filename: "front_square.png", Data: squarePNG}
	updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, 20, 1, 3, "正在用 Qwen-Image-Edit + multi-angles 生成反面/侧面参考视角", "", "", nil)

	multiAnglesLoRA := &srvor.LoRAConfig{
		Name:      "qwen2511-multi-angles",
		LocalPath: srvor.LoRAMultiAnglesPath,
		Scale:     0.9,
	}
	if cfg, _, err := resolveLoRAConfig(d, "qwen2511-multi-angles", "i2i", nil); err == nil && cfg != nil {
		multiAnglesLoRA = cfg
	}
	backPrompt := fmt.Sprintf("Rotate camera 180 degrees to show rear three-quarter angle view of the product %s on pure solid white background, keeping exact shape, color, material and proportions", productName)
	editResp, err := d.SRVOR.EditQwenImage(ctx, srvor.QwenEditRequest{
		Prompt: backPrompt,
		Images: []srvor.FilePart{frontPart},
		Size:   fmt.Sprintf("%dx%d", outputSize, outputSize),
		N:      1,
		Seed:   seed,
		LoRA:   multiAnglesLoRA,
	})
	var backAsset *savedAsset
	inputImages := []srvor.FilePart{frontPart, frontPart} // 默认首尾同图确保 360° 无缝首尾闭环
	if err == nil {
		if backBytes, bErr := extractFirstImageBytes(ctx, editResp); bErr == nil && len(backBytes) > 0 {
			if paddedBack, pErr := padImageToWhiteSquare(backBytes, outputSize); pErr == nil {
				backBytes = paddedBack
			}
			backAsset, _ = saveAndRegisterAsset(ctx, d, wsID, userID, "image", "orbit_360_ref",
				fmt.Sprintf("orbit_back_%s.png", taskID[len(taskID)-6:]), "image/png", taskID, "back_view", backBytes, nil)
		}
	}

	updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, 50, 2, 3,
		fmt.Sprintf("正在调用 MiniMax-H3 (%d步, %d×%d) 生成无声 360° 环绕短片", steps, outputSize, outputSize), "", "", nil)
	mute := false
	h3Req := srvor.H3VideoRequest{
		Prompt:            fmt.Sprintf("bullet-time smooth seamless 360-degree studio turntable orbit rotation around the centered product %s on clean pure white seamless background, constant soft commercial studio lighting, zero distortion, exact logo and structure fidelity, loopable end matching start frame", productName),
		Task:              "fl2va",
		Duration:          durationSec,
		FPS:               24,
		Width:             outputSize,
		Height:            outputSize,
		NumInferenceSteps: steps,
		Seed:              seed,
		GenerateSound:     &mute,
		InputImages:       inputImages,
	}
	if steps == 4 {
		h3Req.TurboMode = "fl2v_turbo4"
	} else {
		bulletLoRA := &srvor.LoRAConfig{Name: "h3-bullet-time", LocalPath: srvor.LoRABulletTimePath, Scale: 0.9}
		if cfg, _, lErr := resolveLoRAConfig(d, "h3-bullet-time", "video", nil); lErr == nil && cfg != nil {
			bulletLoRA = cfg
		}
		h3Req.LoRA = bulletLoRA
	}

	h3Res, err := d.SRVOR.GenerateH3VideoSync(ctx, h3Req)
	if err != nil {
		return nil, backAsset, fmt.Errorf("360° 环绕视频生成失败: %w", err)
	}
	videoAsset, err := saveAndRegisterAsset(ctx, d, wsID, userID, "video", "orbit_360",
		fmt.Sprintf("orbit360_%d_%s.mp4", outputSize, taskID[len(taskID)-6:]), "video/mp4", taskID, "orbit_360", h3Res.MP4Bytes, map[string]any{
			"task_id": taskID, "steps": steps, "output_size": outputSize, "duration_sec": durationSec, "mute": true,
		})
	if err != nil {
		return nil, backAsset, err
	}
	rec := map[string]any{
		"task_id": taskID, "workspace_id": wsID, "product_name": productName,
		"steps": steps, "output_size": outputSize, "duration_sec": durationSec,
		"status": queue.StatusCompleted, "video": videoAsset, "back_view_preview": backAsset, "created_at": time.Now(),
	}
	memOrbitTasks.Lock()
	memOrbitTasks.items = append([]map[string]any{rec}, memOrbitTasks.items...)
	memOrbitTasks.Unlock()

	updateTaskProgress(ctx, d, wsID, taskID, queue.StatusCompleted, 100, 3, 3, "360°商品展示短片生成完成", "", videoAsset.ID, rec)
	return videoAsset, backAsset, nil
}

func handleListProduct360Tasks(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		page, size := common.ParsePagination(r)
		if !hasDB(d) {
			memOrbitTasks.RLock()
			items := make([]map[string]any, 0)
			for _, it := range memOrbitTasks.items {
				if it["workspace_id"] == claims.WorkspaceID {
					items = append(items, it)
				}
			}
			memOrbitTasks.RUnlock()
			common.OK(w, common.PageData{Items: items, Total: int64(len(items)), Page: page, PageSize: size})
			return
		}
		var total int64
		_ = d.DB.Pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM generation_tasks WHERE workspace_id=$1 AND module='orbit_360'`, claims.WorkspaceID).Scan(&total)
		rows, err := d.DB.Pool.Query(r.Context(), `
			SELECT id, title, sub_mode, status, progress, stage, output_asset_id, params_snapshot, result_payload, created_at, updated_at
			FROM generation_tasks
			WHERE workspace_id=$1 AND module='orbit_360'
			ORDER BY created_at DESC LIMIT $2 OFFSET $3
		`, claims.WorkspaceID, size, (page-1)*size)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		defer rows.Close()
		items := make([]map[string]any, 0)
		for rows.Next() {
			var id, title, subMode, status, stage string
			var progress int
			var outAssetPtr *string
			var paramsRaw, resRaw []byte
			var createdAt, updatedAt time.Time
			if err := rows.Scan(&id, &title, &subMode, &status, &progress, &stage, &outAssetPtr, &paramsRaw, &resRaw, &createdAt, &updatedAt); err == nil {
				var params, res map[string]any
				_ = json.Unmarshal(paramsRaw, &params)
				_ = json.Unmarshal(resRaw, &res)
				outID := ""
				if outAssetPtr != nil {
					outID = *outAssetPtr
				}
				items = append(items, map[string]any{
					"id": id, "title": title, "sub_mode": subMode, "status": status, "progress": progress,
					"stage": stage, "output_asset_id": outID, "params_snapshot": params, "result_payload": res,
					"created_at": createdAt, "updated_at": updatedAt,
				})
			}
		}
		common.OK(w, common.PageData{Items: items, Total: total, Page: page, PageSize: size})
	}
}
