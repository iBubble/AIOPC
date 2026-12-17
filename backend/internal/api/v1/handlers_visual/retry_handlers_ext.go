package handlers_visual

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/srvor"
)

func retryImageEditTask(d *common.Deps, task *queue.Task) error {
	var snap imageEditReq
	raw, _ := json.Marshal(task.ParamsSnapshot)
	_ = json.Unmarshal(raw, &snap)
	if strings.TrimSpace(snap.Prompt) == "" {
		return fmt.Errorf("缺少图生图提示词快照，请使用「复用参数」重新提交")
	}
	if snap.N <= 0 {
		snap.N = 1
	}
	loadCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cleanPrompt, refs, mentionParts := resolvePromptMentions(loadCtx, d, task.WorkspaceID, snap.Prompt)
	allParts := make([]srvor.FilePart, 0, len(snap.ReferenceAssetIDs)+len(mentionParts))
	for _, aid := range snap.ReferenceAssetIDs {
		if fp, _, err := loadRefAssetOrCharacter(loadCtx, d, task.WorkspaceID, aid); err == nil {
			allParts = append(allParts, fp)
		}
	}
	allParts = append(allParts, mentionParts...)
	channel := strings.ToLower(strings.TrimSpace(snap.Channel))
	if channel == "" || channel == "qwen_image_edit" || channel == "local" {
		channel = "srvor_local"
	}
	var extProv *srvor.ExternalProvider
	if channel == "image_std" || channel == "image_26" || channel == "image_async" {
		prov, found, err := loadExternalProvider(loadCtx, d, task.WorkspaceID, channel)
		if err != nil || !found {
			return fmt.Errorf("外部图像渠道 %s 未就绪", channel)
		}
		extProv = prov
	}
	if extProv == nil && len(allParts) == 0 {
		return fmt.Errorf("历史图生图任务缺少参考图快照，请使用「复用参数」重新提交")
	}
	selected := allParts
	if len(selected) > 4 {
		selected = selected[:4]
	}
	size := strings.TrimSpace(snap.Size)
	if size == "" {
		size = "auto"
	}
	loraKey := strings.TrimSpace(snap.LoRAID)
	var loraCfg *srvor.LoRAConfig
	if loraKey != "" && extProv == nil {
		loraCfg, _, _ = resolveLoRAConfig(d, loraKey, "i2i", snap.LoRAScale)
	}
	launchTaskRunner(d, task.WorkspaceID, task.ID, 20*time.Minute, func(ctx context.Context) error {
		_, err := executeImageEdit(ctx, d, task.WorkspaceID, task.UserID, task.ID, cleanPrompt, size, channel, snap.N, snap.Seed, snap.NumInferenceSteps, snap.GuidanceScale, snap.NegativePrompt, loraKey, loraCfg, extProv, selected, len(allParts), refs)
		return err
	})
	return nil
}

func retryGridComposeTask(d *common.Deps, task *queue.Task) error {
	var snap struct {
		AspectRatio string         `json:"aspect_ratio"`
		FPS         int            `json:"fps"`
		Shots       []gridShotItem `json:"shots"`
	}
	raw, _ := json.Marshal(task.ParamsSnapshot)
	_ = json.Unmarshal(raw, &snap)
	if len(snap.Shots) == 0 {
		return fmt.Errorf("历史宫格分镜任务缺少镜头快照，请重新拆分提交")
	}
	if snap.FPS <= 0 {
		snap.FPS = 24
	}
	launchTaskRunner(d, task.WorkspaceID, task.ID, 40*time.Minute, func(ctx context.Context) error {
		_, err := executeGridCompose(ctx, d, task.WorkspaceID, task.UserID, task.ID, snap.AspectRatio, snap.FPS, snap.Shots)
		return err
	})
	return nil
}

func retryDirectorTask(d *common.Deps, task *queue.Task) error {
	var snap struct {
		WorkflowID   string                 `json:"workflow_id"`
		CommonParams directorCommonParams   `json:"common_params"`
		Segments     []directorSegmentInput `json:"segments"`
	}
	raw, _ := json.Marshal(task.ParamsSnapshot)
	_ = json.Unmarshal(raw, &snap)
	if len(snap.Segments) == 0 {
		return fmt.Errorf("导演台任务缺少分段快照，请复用参数重新提交")
	}
	wfID := strings.ToUpper(strings.TrimSpace(snap.WorkflowID))
	wfSpec, ok := allowedDirectorWorkflows[wfID]
	if !ok {
		wfID = "DIRECTOR_TESTED8"
		wfSpec = allowedDirectorWorkflows[wfID]
	}
	launchTaskRunner(d, task.WorkspaceID, task.ID, 60*time.Minute, func(ctx context.Context) error {
		_, err := executeDirectorPipeline(ctx, d, task.WorkspaceID, task.UserID, task.ID, wfID, wfSpec.TurboMode, wfSpec.Steps, wfSpec.ShortEdge, snap.CommonParams, snap.Segments)
		return err
	})
	return nil
}

func retryEcommerceTask(d *common.Deps, task *queue.Task) error {
	projID, _ := task.ParamsSnapshot["project_id"].(string)
	if projID == "" {
		projID, _ = task.ResultPayload["project_id"].(string)
	}
	if projID == "" {
		return fmt.Errorf("缺少电商项目 project_id，请在电商套图项目卡片上点击「重试失败项」")
	}
	loadCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	proj, err := loadEcommerceProject(loadCtx, d, task.WorkspaceID, projID)
	if err != nil {
		return fmt.Errorf("加载电商套图项目失败: %w", err)
	}
	masterPart, _, err := loadAssetFilePart(loadCtx, d, task.WorkspaceID, proj.MasterAssetID)
	if err != nil {
		return fmt.Errorf("加载电商商品母图失败: %w", err)
	}
	launchEcommerceSlots(d, task.WorkspaceID, task.UserID, task.ID, proj, masterPart, true)
	return nil
}
