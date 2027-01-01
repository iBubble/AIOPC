package handlers_clip_ops

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/srvor"
)

func registerClipOpsRetryHandlers(d *common.Deps) {
	if d == nil || d.Queue == nil {
		return
	}
	d.Queue.RegisterRetryHandler("clip", func(task *queue.Task) error {
		if task.SubMode == "short_ops_render" {
			var opsReq opsRenderVideoReq
			raw, _ := json.Marshal(task.ParamsSnapshot)
			_ = json.Unmarshal(raw, &opsReq)
			if strings.TrimSpace(opsReq.SourceAssetID) == "" {
				return fmt.Errorf("缺少源素材 source_asset_id 快照，请重新选择素材渲染")
			}
			go executeOpsRenderVideo(d, task.WorkspaceID, task.UserID, task.ID, opsReq)
			return nil
		}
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
		if task.SubMode == "white_model" {
			return retryWhiteModelReplicaTask(d, task)
		}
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
	d.Queue.RegisterRetryHandler("analysis", func(task *queue.Task) error {
		return retryAnalysisTask(d, task)
	})
	d.Queue.RegisterRetryHandler("drama", func(task *queue.Task) error {
		return retryDramaTask(d, task)
	})
}

func retryWhiteModelReplicaTask(d *common.Deps, task *queue.Task) error {
	var snap struct {
		CharacterAssetIDs []string         `json:"character_asset_ids"`
		MotionTemplateID  string           `json:"motion_template_id"`
		WhiteModelAssetID string           `json:"white_model_asset_id"`
		AudioAssetID      string           `json:"audio_asset_id"`
		Prompt            string           `json:"prompt"`
		ShortEdge         int              `json:"short_edge"`
		KeepMotionAudio   *bool            `json:"keep_motion_audio"`
		AspectPolicy      string           `json:"aspect_policy"`
		LoRAID            string           `json:"lora_id"`
		LoRAScale         *float64         `json:"lora_scale"`
		LoRA              *srvor.LoRAConfig `json:"lora"`
		AntiLiquify       string           `json:"anti_liquify"`
		Seed              *int64           `json:"seed"`
	}
	raw, _ := json.Marshal(task.ParamsSnapshot)
	_ = json.Unmarshal(raw, &snap)
	parsed := parseReplicaPromptMentions(snap.Prompt)
	if len(snap.CharacterAssetIDs) == 0 && len(parsed.RoleIDs) == 0 {
		return fmt.Errorf("缺少白模复刻角色快照，请复用参数重新提交")
	}
	if snap.MotionTemplateID == "" && snap.WhiteModelAssetID == "" && len(parsed.MotionIDs) == 0 {
		return fmt.Errorf("缺少白模模板或参考视频快照，请复用参数重新提交")
	}
	shortEdge := snap.ShortEdge
	if shortEdge <= 0 {
		shortEdge = 768
	}
	keepAudio := snap.KeepMotionAudio == nil || *snap.KeepMotionAudio
	loraCfg := snap.LoRA
	if loraCfg == nil && snap.LoRAID != "" {
		sc := 1.0
		if snap.LoRAScale != nil && *snap.LoRAScale > 0 {
			sc = *snap.LoRAScale
		}
		loraCfg = srvor.ResolveH3LoRAConfig(snap.LoRAID, sc)
	}
	go executeWhiteModelReplica(d, task.WorkspaceID, task.UserID, task.ID, whiteModelExecParams{
		CharIDs: snap.CharacterAssetIDs, RoleRefs: parsed.RoleIDs, MotionTplID: snap.MotionTemplateID,
		WhiteAssetID: snap.WhiteModelAssetID, AudioAssetID: snap.AudioAssetID, MotionRefs: parsed.MotionIDs,
		CleanPrompt: parsed.CleanPrompt, ShortEdge: shortEdge, KeepAudio: keepAudio,
		AspectPolicy: snap.AspectPolicy, LoRAConfig: loraCfg, AntiLiquify: snap.AntiLiquify, Seed: snap.Seed,
	})
	return nil
}

func retryAnalysisTask(d *common.Deps, task *queue.Task) error {
	if strings.HasPrefix(task.SubMode, "motion_replica_") {
		var snap struct {
			SourceVideoAssetID string   `json:"source_video_asset_id"`
			CharacterAssetIDs  []string `json:"character_asset_ids"`
			EngineMode         string   `json:"engine_mode"`
			Prompt             string   `json:"prompt"`
			ShortEdge          int      `json:"short_edge"`
			DurationSec        int      `json:"duration_sec"`
			AntiLiquify        string   `json:"anti_liquify"`
			LoRAID             string   `json:"lora_id"`
			LoRAScale          *float64 `json:"lora_scale"`
			Seed               *int64   `json:"seed"`
		}
		raw, _ := json.Marshal(task.ParamsSnapshot)
		_ = json.Unmarshal(raw, &snap)
		if snap.SourceVideoAssetID == "" || len(snap.CharacterAssetIDs) == 0 {
			return fmt.Errorf("缺少原片或角色图快照，无法恢复动作复刻")
		}
		if snap.EngineMode == "" {
			snap.EngineMode = strings.TrimPrefix(task.SubMode, "motion_replica_")
		}
		if snap.ShortEdge <= 0 {
			snap.ShortEdge = 768
		}
		sc := 1.0
		if snap.LoRAScale != nil && *snap.LoRAScale > 0 {
			sc = *snap.LoRAScale
		}
		loraCfg := srvor.ResolveH3LoRAConfig(snap.LoRAID, sc)
		go executeMotionReplica(d, task.WorkspaceID, task.UserID, task.ID, snap.SourceVideoAssetID, snap.CharacterAssetIDs, snap.EngineMode, snap.Prompt, snap.ShortEdge, snap.DurationSec, snap.AntiLiquify, loraCfg, snap.Seed)
		return nil
	}

	var snap struct {
		AssetID    string   `json:"asset_id"`
		ExtractTyp string   `json:"extract_type"`
		Dimensions []string `json:"dimensions"`
		Name       string   `json:"name"`
		LongSide   int      `json:"long_side"`
		WindowSec  int      `json:"window_sec"`
		Duration   float64  `json:"duration"`
		KeepAudio  bool     `json:"keep_audio"`
		PreferCPU  bool     `json:"prefer_cpu"`
		Stride     int      `json:"stride"`
	}
	raw, _ := json.Marshal(task.ParamsSnapshot)
	_ = json.Unmarshal(raw, &snap)
	if snap.AssetID == "" {
		return fmt.Errorf("缺少源视频 asset_id 快照，无法恢复结构提取")
	}
	extType := snap.ExtractTyp
	if extType == "" {
		extType = defaultClipStr(task.SubMode, "four_dim")
	}
	if snap.LongSide != 768 {
		snap.LongSide = 512
	}
	if snap.WindowSec != 8 {
		snap.WindowSec = 5
	}
	if snap.Stride <= 0 {
		snap.Stride = 3
	}
	go executeAnalysisExtractWithResume(d, task.WorkspaceID, task.UserID, task.ID, snap.AssetID, extType, snap.Dimensions, defaultClipStr(snap.Name, task.Title), snap.LongSide, snap.WindowSec, snap.Duration, snap.KeepAudio, snap.PreferCPU, snap.Stride, task.RetryMode != queue.RetryModeRestart)
	return nil
}

func retryDramaTask(d *common.Deps, task *queue.Task) error {
	projID := strFromAny(task.ParamsSnapshot["drama_project_id"])
	if projID == "" {
		return fmt.Errorf("缺少短剧项目 drama_project_id 快照，请重新提交拆解")
	}
	inputType := defaultClipStr(strFromAny(task.ParamsSnapshot["input_type"]), task.SubMode)
	srcAssetID := strFromAny(task.ParamsSnapshot["source_asset_id"])
	srcURL := strFromAny(task.ParamsSnapshot["source_url"])
	title := defaultClipStr(strFromAny(task.ParamsSnapshot["title"]), strings.TrimPrefix(task.Title, "短剧拆解: "))
	segSec := intFromAny(task.ParamsSnapshot["target_segment_sec"])
	if segSec < 3 || segSec > 30 {
		segSec = 10
	}
	model := strFromAny(task.ParamsSnapshot["model"])
	useExt, _ := task.ParamsSnapshot["use_external"].(bool)
	if d != nil && d.DB != nil && d.DB.Pool != nil {
		_, _ = d.DB.Pool.Exec(context.Background(), `UPDATE drama_projects SET status='queued', updated_at=NOW() WHERE id=$1 AND workspace_id=$2`, projID, task.WorkspaceID)
	}
	go executeDramaDecompose(d, task.WorkspaceID, task.UserID, projID, task.ID, title, inputType, srcAssetID, srcURL, segSec, model, useExt)
	return nil
}
