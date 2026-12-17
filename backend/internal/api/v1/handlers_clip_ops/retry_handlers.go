package handlers_clip_ops

import (
	"encoding/json"
	"fmt"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
)

func registerClipOpsRetryHandlers(d *common.Deps) {
	if d == nil || d.Queue == nil {
		return
	}
	d.Queue.RegisterRetryHandler("clip", func(task *queue.Task) error {
		var req talkingRenderPayload
		raw, _ := json.Marshal(task.ParamsSnapshot)
		_ = json.Unmarshal(raw, &req)
		if req.FPS <= 0 {
			req.FPS = 30
		}
		if task.SubMode == "project_render" {
			if req.ProjectID == "" || req.VideoAssetID == "" {
				return fmt.Errorf("历史整工程渲染任务缺少工程或源视频快照，请重新点击渲染")
			}
			go executeProjectEditRender(d, task.WorkspaceID, task.UserID, task.ID, req, nil)
			return nil
		}
		if task.SubMode != "talking_render" {
			return fmt.Errorf("该剪辑任务(%s)暂不支持原地重跑，请在剪辑工程中重新渲染", task.SubMode)
		}
		if req.VideoAssetID == "" && req.ImageAssetID == "" {
			return fmt.Errorf("历史任务缺少底源素材快照，请重新上传素材并提交渲染")
		}
		if req.TemplateID == "" {
			req.TemplateID = "glass_star_orbit"
		}
		go executeTalkingTemplateRender(d, task.WorkspaceID, task.UserID, task.ID, req)
		return nil
	})
	d.Queue.RegisterRetryHandler("replica", func(task *queue.Task) error {
		if task.SubMode != "original_replace" {
			return fmt.Errorf("该复刻子模式(%s)请使用复用参数重新提交", task.SubMode)
		}
		srcVidID := strFromAny(task.ParamsSnapshot["source_video_asset_id"])
		charID := strFromAny(task.ParamsSnapshot["character_asset_id"])
		if srcVidID == "" || charID == "" {
			return fmt.Errorf("缺少源视频或角色图快照，无法断点续跑复刻任务")
		}
		prompt := strFromAny(task.ParamsSnapshot["prompt"])
		shortEdge := intFromAny(task.ParamsSnapshot["short_edge"])
		if shortEdge <= 0 {
			shortEdge = 768
		}
		go executeOriginalReplicaSegmented(d, task.WorkspaceID, task.UserID, task.ID, srcVidID, charID, prompt, shortEdge)
		return nil
	})
}
