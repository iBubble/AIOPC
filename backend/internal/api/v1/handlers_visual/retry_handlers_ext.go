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
	mentionRes := resolvePromptMentionsDetailed(loadCtx, d, task.WorkspaceID, snap.Prompt, nil)
	cleanPrompt, refs := mentionRes.CleanPrompt, mentionRes.Refs
	allParts := make([]srvor.FilePart, 0, len(snap.ReferenceAssetIDs)+len(mentionRes.Images))
	allMetas := make([]imageEditRefMeta, 0, len(snap.ReferenceAssetIDs)+len(mentionRes.Images))
	seenRefIDs := map[string]bool{}
	for _, aid := range snap.ReferenceAssetIDs {
		aid = strings.TrimSpace(aid)
		if aid == "" || seenRefIDs[aid] {
			continue
		}
		seenRefIDs[aid] = true
		if fp, _, err := loadRefAssetOrCharacter(loadCtx, d, task.WorkspaceID, aid); err == nil {
			meta := inspectEditRefMeta(loadCtx, d, task.WorkspaceID, aid)
			meta.SlotIndex = len(allParts) + 1
			allParts = append(allParts, fp)
			allMetas = append(allMetas, meta)
		}
	}
	for _, m := range mentionRes.Images {
		if m.FilePart == nil || len(m.FilePart.Data) == 0 {
			continue
		}
		if m.ID != "" && seenRefIDs[m.ID] {
			continue
		}
		if m.ID != "" {
			seenRefIDs[m.ID] = true
		}
		meta := inspectEditRefMeta(loadCtx, d, task.WorkspaceID, m.ID)
		meta.SlotIndex = len(allParts) + 1
		allParts = append(allParts, *m.FilePart)
		allMetas = append(allMetas, meta)
	}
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
	selectedMetas := allMetas
	if len(selected) > 4 {
		selected = selected[:4]
		selectedMetas = selectedMetas[:4]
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
	resume := task.RetryMode != queue.RetryModeRestart
	var maskBytes []byte
	if snap.MaskAssetID != "" {
		if mp, _, mErr := loadAssetFilePart(loadCtx, d, task.WorkspaceID, snap.MaskAssetID); mErr == nil {
			maskBytes = mp.Data
		}
	}
	featherPX := 6.0
	if snap.FeatherPX != nil {
		featherPX = *snap.FeatherPX
	}
	minMAD := 2.5
	if snap.MinMAD != nil {
		minMAD = *snap.MinMAD
	}
	preserveOutside := true
	if snap.PreserveOutside != nil {
		preserveOutside = *snap.PreserveOutside
	}
	launchTaskRunner(d, task.WorkspaceID, task.ID, 20*time.Minute, func(ctx context.Context) error {
		_, err := executeImageEditWithOptions(ctx, d, task.WorkspaceID, task.UserID, task.ID, snap.Prompt, cleanPrompt, size, channel, snap.N, snap.Seed, snap.NumInferenceSteps, snap.GuidanceScale, snap.NegativePrompt, loraKey, loraCfg, extProv, selected, selectedMetas, len(allParts), refs, maskBytes, featherPX, minMAD, preserveOutside, resume, snap.CraftItemIDs)
		return err
	})
	return nil
}

func retryGridStoryboardTask(d *common.Deps, task *queue.Task) error {
	var snap gridGenerateRequest
	raw, _ := json.Marshal(task.ParamsSnapshot)
	_ = json.Unmarshal(raw, &snap)
	if _, _, _, _, ok := gridLayoutSpec(snap.GridCount); !ok {
		snap.GridCount = 9
	}
	loadCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	allRefs, resolvedRefIDs := resolveGridRefsForGenerate(loadCtx, d, task.WorkspaceID, snap.StoryPrompt, snap.ReferenceAssetIDs)
	ratio := fallbackStr(snap.AspectRatio, "16:9")
	layoutMode := fallbackStr(snap.LayoutMode, "seamless")
	anchorMode := true
	if snap.ConsistencyAnchor != nil {
		anchorMode = *snap.ConsistencyAnchor
	}
	title := strings.TrimSpace(snap.Title)
	bible := strings.TrimSpace(snap.StyleBible)
	var visualLock gridVisualLock
	if snap.VisualLock != nil {
		visualLock = *snap.VisualLock
	}
	shots := snap.Shots
	if len(shots) != snap.GridCount {
		pTitle, pBible, pLock, pShots, _, _ := planGridShotsInternal(loadCtx, d, task.WorkspaceID, gridPlanRequest{
			Title: title, StoryPrompt: snap.StoryPrompt, GridCount: snap.GridCount, AspectRatio: ratio, StyleNotes: bible, ArtStyle: snap.ArtStyle, ReferenceAssetIDs: resolvedRefIDs, SeedShots: shots,
		})
		if title == "" {
			title = pTitle
		}
		if bible == "" {
			bible = pBible
		}
		if snap.VisualLock == nil {
			visualLock = pLock
		}
		shots = pShots
	}
	visualLock, bible = normalizeVisualLock(visualLock, bible, snap.ArtStyle, snap.StoryPrompt, bible)
	var t2iLora, i2iLora *srvor.LoRAConfig
	if lk := strings.TrimSpace(snap.LoRAID); lk != "" {
		t2iLora, _, _ = resolveLoRAConfig(d, lk, "t2i", snap.LoRAScale)
		i2iLora, _, _ = resolveLoRAConfig(d, lk, "i2i", snap.LoRAScale)
	}
	resume := task.RetryMode != queue.RetryModeRestart
	launchTaskRunner(d, task.WorkspaceID, task.ID, scaledMultiSegmentTimeout(len(shots), 6*time.Minute, 45*time.Minute, 4*time.Hour), func(ctx context.Context) error {
		_, err := executeGridStoryboardGenerateWithResume(ctx, d, task.WorkspaceID, task.UserID, task.ID, title, snap.StoryPrompt, bible, visualLock, snap.GridCount, ratio, layoutMode, anchorMode, allRefs, resolvedRefIDs, t2iLora, i2iLora, shots, resume)
		return err
	})
	return nil
}

func retryGridComposeTask(d *common.Deps, task *queue.Task) error {
	var snap struct {
		Brief               string         `json:"brief"`
		AspectRatio         string         `json:"aspect_ratio"`
		AspectRatioExplicit bool           `json:"aspect_ratio_explicit"`
		FPS                 int            `json:"fps"`
		ReuseTaskID   string         `json:"reuse_task_id"`
		RerunIndices  []int          `json:"rerun_indices"`
		AutoSFX       *bool          `json:"auto_sfx"`
		AutoBGM       *bool          `json:"auto_bgm"`
		BGMVolume     float64        `json:"bgm_volume"`
		QualityPreset string         `json:"quality_preset"`
		ShortEdge     int            `json:"short_edge"`
		AntiLiquify   string         `json:"anti_liquify"`
		FaceRefine    *bool          `json:"face_refine"`
		CRF           int            `json:"crf"`
		Shots         []gridShotItem `json:"shots"`
	}
	raw, _ := json.Marshal(task.ParamsSnapshot)
	_ = json.Unmarshal(raw, &snap)
	if len(snap.Shots) == 0 {
		return fmt.Errorf("历史宫格分镜任务缺少镜头快照，请重新拆分提交")
	}
	if snap.FPS <= 0 {
		snap.FPS = 24
	}
	autoSFX, autoBGM, faceRefine := true, true, true
	if snap.AutoSFX != nil {
		autoSFX = *snap.AutoSFX
	}
	if snap.AutoBGM != nil {
		autoBGM = *snap.AutoBGM
	}
	if snap.FaceRefine != nil {
		faceRefine = *snap.FaceRefine
	}
	audioOpts := gridComposeAudioOptions{
		AutoSFX: autoSFX, AutoBGM: autoBGM, Brief: strings.TrimSpace(snap.Brief), BGMVolume: snap.BGMVolume,
	}
	qualityOpts := gridComposeQualityOptions{
		QualityPreset: snap.QualityPreset, ShortEdge: snap.ShortEdge, AntiLiquify: snap.AntiLiquify,
		FaceRefine: faceRefine, CRF: snap.CRF,
	}
	resume := task.RetryMode != queue.RetryModeRestart
	effRatio, _, _ := reconcileGridComposeAspectRatio(context.Background(), d, task.WorkspaceID, snap.AspectRatio, snap.AspectRatioExplicit, snap.Shots)
	launchTaskRunner(d, task.WorkspaceID, task.ID, scaledMultiSegmentTimeout(len(snap.Shots), 30*time.Minute, 90*time.Minute, 12*time.Hour), func(ctx context.Context) error {
		_, err := executeGridComposeWithReuse(ctx, d, task.WorkspaceID, task.UserID, task.ID, effRatio, snap.FPS, snap.Shots, resume, snap.ReuseTaskID, snap.RerunIndices, audioOpts, qualityOpts)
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
	resume := task.RetryMode != queue.RetryModeRestart
	var reused map[int]reusableDirectorSegment
	var runMask map[int]bool
	if resume {
		loadCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		rMap, rErr := loadReusableDirectorSegments(loadCtx, d, task.WorkspaceID, task.ID)
		cancel()
		if rErr == nil && len(rMap) > 0 {
			reused = rMap
			runMask = map[int]bool{-1: true}
			for i, seg := range snap.Segments {
				if _, hit := findReusableSegment(reused, i, seg); !hit {
					runMask[i] = true
				}
			}
		}
	}
	pendingCount := len(snap.Segments) - len(reused)
	launchTaskRunner(d, task.WorkspaceID, task.ID, scaledMultiSegmentTimeout(pendingCount, 20*time.Minute, 90*time.Minute, 12*time.Hour), func(ctx context.Context) error {
		if len(reused) > 0 {
			_, _, err := executeDirectorPipelineWithOptions(ctx, d, task.WorkspaceID, task.UserID, task.ID, wfID, wfSpec.TurboMode, wfSpec.Steps, wfSpec.ShortEdge, snap.CommonParams, snap.Segments, directorExecOptions{
				RunMask:        runMask,
				ReusedSegments: reused,
			})
			return err
		}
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
		return fmt.Errorf("缺少电商项目 project_id，请在电商套图项目卡片上点击「继续生成」")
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
	var targetIndices []int
	if task.RetryMode == queue.RetryModeRestart {
		targetIndices = make([]int, len(proj.Slots))
		for i := range proj.Slots {
			targetIndices[i] = i
			proj.Slots[i].Status = queue.StatusQueued
			proj.Slots[i].AssetID = ""
			proj.Slots[i].AssetURL = ""
			proj.Slots[i].Error = ""
			proj.Slots[i].ErrorCode = ""
			proj.Slots[i].Retryable = nil
			proj.Slots[i].BatchFatal = false
		}
	} else {
		for i, s := range proj.Slots {
			if s.Status == queue.StatusCompleted {
				continue
			}
			if s.Status == queue.StatusFailed && s.Retryable != nil && !*s.Retryable {
				continue
			}
			proj.Slots[i].Status = queue.StatusQueued
			proj.Slots[i].Error = ""
			proj.Slots[i].ErrorCode = ""
			targetIndices = append(targetIndices, i)
		}
	}
	if len(targetIndices) == 0 {
		return fmt.Errorf("当前电商项目已无待生成槽位，如需全套重跑请点击「重新生成全套」")
	}
	proj.Status = queue.StatusQueued
	proj.LastTaskID = task.ID
	_ = saveEcommerceProject(loadCtx, d, task.UserID, proj, false)
	launchEcommerceSlotIndices(d, task.WorkspaceID, task.UserID, task.ID, proj, masterPart, targetIndices)
	return nil
}
