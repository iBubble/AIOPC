package handlers_clip_ops

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/srvor"
)

func handleAnalysisMotionReplica(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		var req struct {
			SourceVideoAssetID string   `json:"source_video_asset_id"`
			SourceAssetID      string   `json:"source_asset_id"` // 兼容视频分析前端字段
			SourceName         string   `json:"source_name"`
			CharacterAssetIDs  []string `json:"character_asset_ids"` // 1-3 张多视图角色图
			ReferenceViews     []struct {
				View     string `json:"view"`
				AssetID  string `json:"asset_id"`
				Filename string `json:"filename"`
			} `json:"reference_views"` // 兼容前端多视图参考数组
			EngineMode  string   `json:"engine_mode"` // SCAIL-2 | Wan-Animate-2
			Algorithm   string   `json:"algorithm"`   // 兼容前端字段
			Prompt      string   `json:"prompt"`
			Quality     string   `json:"quality"` // 512 | 768
			AspectRatio string   `json:"aspect_ratio"`
			Steps       int      `json:"steps"`
			DurationSec int      `json:"duration_sec"`
			LoRAID      string   `json:"lora_id"`
			LoRAScale   *float64 `json:"lora_scale"`
			AntiLiquify string   `json:"anti_liquify"`
			Seed        *int64   `json:"seed"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		if strings.TrimSpace(req.SourceVideoAssetID) == "" {
			req.SourceVideoAssetID = strings.TrimSpace(req.SourceAssetID)
		}
		if len(req.CharacterAssetIDs) == 0 && len(req.ReferenceViews) > 0 {
			for _, rv := range req.ReferenceViews {
				if id := strings.TrimSpace(rv.AssetID); id != "" {
					req.CharacterAssetIDs = append(req.CharacterAssetIDs, id)
				}
			}
		}
		if strings.TrimSpace(req.EngineMode) == "" {
			req.EngineMode = strings.TrimSpace(req.Algorithm)
		}
		if strings.TrimSpace(req.SourceVideoAssetID) == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "必须提供源视频 source_video_asset_id")
			return
		}
		if len(req.CharacterAssetIDs) < 1 || len(req.CharacterAssetIDs) > 3 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "多视图角色参考图数量须为 1-3 张（正面/侧面/背面）")
			return
		}
		engineMode := strings.TrimSpace(req.EngineMode)
		if engineMode == "" {
			engineMode = "SCAIL-2"
		}
		if engineMode != "SCAIL-2" && engineMode != "Wan-Animate-2" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "动作方案 engine_mode 仅支持 SCAIL-2 或 Wan-Animate-2")
			return
		}
		shortEdge := 768
		if req.Quality == "512" {
			shortEdge = 512
		}

		task, err := d.Queue.Create(r.Context(), &queue.Task{
			WorkspaceID: claims.WorkspaceID, UserID: claims.UserID,
			Module: "analysis", SubMode: "motion_replica_" + engineMode, Engine: "srvor_local",
			PricingKey: "analysis_motion_replica", PricingQuantity: 1,
			Title: "原片多视图动作复刻 (" + engineMode + ")", Stage: "分析源视频镜头与人物主体",
			ParamsSnapshot: map[string]any{
				"source_video_asset_id": req.SourceVideoAssetID, "character_asset_ids": req.CharacterAssetIDs,
				"engine_mode": engineMode, "prompt": req.Prompt, "short_edge": shortEdge,
				"duration_sec": req.DurationSec, "anti_liquify": req.AntiLiquify,
				"lora_id": req.LoRAID, "lora_scale": req.LoRAScale, "seed": req.Seed,
			},
		})
		if err != nil {
			common.WriteTaskCreateError(w, err)
			return
		}
		loraScale := 1.0
		if req.LoRAScale != nil && *req.LoRAScale > 0 {
			loraScale = *req.LoRAScale
		}
		loraCfg := srvor.ResolveH3LoRAConfig(req.LoRAID, loraScale)
		promptNorm := srvor.InjectRefPromptTokens(req.Prompt, len(req.CharacterAssetIDs), 1, 0)
		go executeMotionReplica(d, claims.WorkspaceID, claims.UserID, task.ID, req.SourceVideoAssetID, req.CharacterAssetIDs, engineMode, req.Prompt, shortEdge, req.DurationSec, req.AntiLiquify, loraCfg, req.Seed)
		common.OK(w, map[string]any{
			"task_id": task.ID, "engine_mode": engineMode, "prompt_normalized": promptNorm,
			"lora": loraCfg, "status": queue.StatusQueued,
		})
	}
}

func executeMotionReplica(
	d *common.Deps, workspaceID, userID, taskID, srcVideoID string, charIDs []string,
	engineMode, prompt string, shortEdge, durSec int, antiLiquify string, loraCfg *srvor.LoRAConfig, seed *int64,
) {
	defer recoverClipOpsPanic(d, workspaceID, taskID, "多视图动作复刻", nil)
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Minute)
	defer cancel()
	d.Queue.RegisterWorkspaceCancel(workspaceID, taskID, cancel)
	defer d.Queue.UnregisterCancel(taskID)

	fail := func(msg string) { failTaskSafe(d, workspaceID, taskID, msg) }
	srcVid, err := loadAsset(ctx, d, workspaceID, srcVideoID)
	if err != nil || srcVid.AbsPath == "" {
		fail("源视频素材不存在")
		return
	}
	refImages := make([]srvor.FilePart, 0, len(charIDs))
	refMapping := make([]map[string]any, 0, len(charIDs)+1)
	for _, cid := range charIDs {
		ast, err := loadAsset(ctx, d, workspaceID, cid)
		if err != nil || ast.AbsPath == "" {
			fail("多视图角色参考图不存在: " + cid)
			return
		}
		raw, err := os.ReadFile(ast.AbsPath)
		if err != nil {
			fail("读取角色参考图失败: " + err.Error())
			return
		}
		refImages = append(refImages, srvor.FilePart{Filename: ast.Filename, Data: raw})
		refMapping = append(refMapping, map[string]any{
			"placeholder": fmt.Sprintf("<Picture %d>", len(refImages)),
			"type":        "image", "asset_id": cid, "label": ast.Filename,
		})
	}

	_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusRunning, 20, 1, 3, "镜头切点与人物动作分析", "", "", nil)
	analysisInfo := map[string]any{"engine_mode": engineMode}
	if d.Media != nil {
		if sc, err := d.Media.SceneDetect(ctx, srcVid.AbsPath, 0.30); err == nil {
			analysisInfo["scene_detect"] = sc
		}
	}
	motionDesc := ""
	if d.SRVOR != nil {
		if rawVid, err := os.ReadFile(srcVid.AbsPath); err == nil {
			if u, err := d.SRVOR.UnderstandMedia(ctx, srvor.FilePart{Filename: srcVid.Filename, Data: rawVid}, 6, "zh"); err == nil {
				analysisInfo["media_understand"] = u
				motionDesc = strFromAny(u["summary"])
				if motionDesc == "" {
					motionDesc = strFromAny(u["description"])
				}
			}
		}
	}

	_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusRunning, 45, 2, 3, "规范化多视图 Ref2VA 输入与动作视频", "", "", analysisInfo)
	targetDur := srcVid.DurationSec
	if durSec > 0 {
		targetDur = float64(durSec)
	}
	var refVideos []srvor.FilePart
	var srcKeyframes []srvor.FilePart
	if vp, okVp := prepareRef2VAVideoPart(ctx, d, srcVid.AbsPath, 0, targetDur); okVp {
		refVideos = append(refVideos, *vp)
		refMapping = append(refMapping, map[string]any{"placeholder": "<Video 1>", "type": "video", "asset_id": srcVideoID, "label": vp.Filename})
	} else {
		srcKeyframes, _ = extractKeyframesFromVideo(ctx, d, srcVid.AbsPath, 2)
		analysisInfo["source_keyframes_extracted"] = len(srcKeyframes)
	}
	imgInputs := append(append([]srvor.FilePart{}, refImages...), srcKeyframes...)
	rawPrompt := strings.TrimSpace(prompt)
	if rawPrompt == "" {
		rawPrompt = "保持参考角色面部、发型与服装高度一致，严格遵循参考视频中的肢体姿态与镜头运动节奏。"
	}
	if motionDesc != "" {
		rawPrompt += "\n源镜头动作参考：" + motionDesc
	}
	promptNorm := srvor.InjectRefPromptTokens(rawPrompt, len(imgInputs), len(refVideos), 0)
	refSummary := map[string]int{"images": len(imgInputs), "videos": len(refVideos), "audios": 0, "total": len(imgInputs) + len(refVideos)}

	if ext, err := loadExternalProvider(ctx, d, workspaceID, "video_api"); err == nil && ext != nil && strings.TrimSpace(ext.BaseURL) != "" {
		extURL := strings.TrimRight(ext.BaseURL, "/") + "/v1/videos/motion-replica"
		if extResp, extErr := d.SRVOR.ExternalJSONCall(ctx, http.MethodPost, extURL, ext.APIKey, nil, map[string]any{
			"model": ext.ModelID, "engine_mode": engineMode, "prompt": promptNorm,
			"source_video_asset_id": srcVideoID, "character_asset_ids": charIDs, "short_edge": shortEdge,
		}); extErr == nil {
			_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusCompleted, 100, 3, 3, "外部动作复刻通道已完成提交", "", "", map[string]any{
				"engine_mode": engineMode, "local_engine": "external_video_api", "external_response": extResp, "analysis": analysisInfo,
			})
			return
		}
	}

	h3Dur := max(4, min(15, int(targetDur+0.5)))
	aspectRatio := "16:9"
	if srcVid.Height > srcVid.Width {
		aspectRatio = "9:16"
	} else if srcVid.Width > 0 && srcVid.Width == srcVid.Height {
		aspectRatio = "1:1"
	}
	genSound := false
	h3Ctx := srvor.WithH3StatusHook(ctx, func(st string) {
		switch st {
		case "queued", "pending", "waiting", "submitted", "in_queue":
			_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusQueued, 45, 2, 3, "上游视频引擎排队等待中", "", "", nil)
		case "running", "in_progress", "processing":
			_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusRunning, 55, 2, 3, "调用 MiniMax-H3 Ref2VA 渲染动作复刻", "", "", nil)
		}
	})
	h3Res, err := d.SRVOR.GenerateH3VideoSync(h3Ctx, srvor.H3VideoRequest{
		Prompt: promptNorm, Task: "ref2va", Duration: h3Dur, FPS: 24,
		AspectRatio: aspectRatio, ShortEdge: shortEdge, TurboMode: "ref2v_turbo8",
		Seed: seed, GenerateSound: &genSound, InputImages: imgInputs, InputVideos: refVideos,
		AntiLiquify: antiLiquify, LoRA: loraCfg,
	})
	if err != nil {
		fail("动作复刻推理失败: " + err.Error())
		return
	}

	_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusRunning, 85, 3, 3, "精确裁切对齐原片时长并保留原音轨", "", "", nil)
	finalMP4, audioPreserved := trimAndMuxOriginalAudio(ctx, d, h3Res.MP4Bytes, targetDur, srcVid.AbsPath, true)
	localEngine := "minimax_h3_ref2va_video_guided"
	if len(refVideos) == 0 {
		localEngine = "minimax_h3_ref2va_keyframe_guided"
	}
	outAsset, err := registerAssetFromBytes(ctx, d, workspaceID, userID, "video", "gen_video",
		fmt.Sprintf("motion_replica_%s.mp4", taskID), "video/mp4", "", finalMP4, map[string]any{
			"engine_mode": engineMode, "local_engine": localEngine, "prompt_normalized": promptNorm,
			"reference_mapping": refMapping, "input_references_summary": refSummary,
			"source_video_asset_id": srcVideoID, "original_audio_preserved": audioPreserved, "analysis": analysisInfo,
		})
	if err != nil {
		fail(err.Error())
		return
	}
	recordAssetLineageEdge(ctx, d, workspaceID, srcVideoID, outAsset.ID, "motion_replica_source", taskID, nil)
	for _, cid := range charIDs {
		recordAssetLineageEdge(ctx, d, workspaceID, cid, outAsset.ID, "motion_replica_view", taskID, nil)
	}
	outURL := assetDownloadURL(outAsset.ID)
	_ = d.Queue.UpdateProgress(context.Background(), workspaceID, taskID, queue.StatusCompleted, 100, 3, 3, "多视图动作复刻完成", "", outAsset.ID, map[string]any{
		"output_asset_id": outAsset.ID, "output_url": outURL, "video_url": outURL,
		"engine_mode": engineMode, "local_engine": localEngine, "prompt_normalized": promptNorm,
		"reference_mapping": refMapping, "input_references_summary": refSummary, "lora": loraCfg,
		"original_audio_preserved": audioPreserved, "analysis": analysisInfo,
	})
}

type cachedOpenLicenseCatalog struct {
	SourceGrounding    string           `json:"source_grounding"`
	OpenSourceModels   []map[string]any `json:"open_source_models"`
	OpenMotionDatasets []map[string]any `json:"open_motion_datasets"`
}

// HandleAnalysisOpenLicenses GET /analysis/open-licenses：返回开源动作/深度/白模模型许可与本地硬件能力边界（按 mtime 缓存目录读取）。
func HandleAnalysisOpenLicenses(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p := resolveAssetFilePath(d, "catalog", "lora_catalog.json")
		cat, ok := loadCachedCatalog(p, func(raw []byte) (cachedOpenLicenseCatalog, bool) {
			var parsed cachedOpenLicenseCatalog
			if err := json.Unmarshal(raw, &parsed); err != nil {
				return cachedOpenLicenseCatalog{}, false
			}
			return parsed, true
		})
		if !ok {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "读取或解析开源许可目录失败")
			return
		}
		models := make([]map[string]any, 0, len(cat.OpenSourceModels))
		for _, m := range cat.OpenSourceModels {
			catStr := strFromAny(m["category"])
			if strings.Contains(catStr, "姿态") || strings.Contains(catStr, "白模") || strings.Contains(catStr, "动作") ||
				strings.Contains(catStr, "深度") || strings.Contains(catStr, "分割") || strings.Contains(catStr, "视频") {
				models = append(models, cloneStringAnyMap(m))
			}
		}
		common.OK(w, map[string]any{
			"source_grounding": cat.SourceGrounding,
			"models":           models,
			"related_models":   models,
			"datasets":         cat.OpenMotionDatasets,
			"datasets_total":   len(cat.OpenMotionDatasets),
			"hardware_capabilities": []map[string]any{
				{
					"id": "depth_onnx_29196", "name": "Depth-Anything-V2-Small + RMBG-1.4",
					"status": "onnx_ready", "runtime": ":29196/v1/whitemodel/generate (onnxruntime 1.32, 12 threads)",
					"latency_note": "~322ms/帧（stride=3 15s 视频实测 ~191s）", "fallback_note": "侧车离线时自动降级 pure-CPU cpu_temporal_depth",
				},
				{
					"id": "clay_cpu_fallback", "name": "粘土白模与纯 CPU 时序深度降级",
					"status": "cpu_fallback", "runtime": "media-worker :29131 (/internal/v1/white-model & /depth)",
					"latency_note": "纯 CPU Scharr 法线+双光源+AO 亚光粘土渲染", "fallback_note": "media-venv 零 onnxruntime，默认优先调用 :29196 ONNX",
				},
				{
					"id": "h3_ref2va_29102", "name": "MiniMax-H3 Ref2VA 动作迁移复刻",
					"status": "npu_ready", "runtime": "NPU 6+7 :29102/v1/videos/sync (input_references + 单 lora)",
					"latency_note": "24fps 4-15s，上限 <=9图+<=3视+<=3音(总<=12)", "fallback_note": "严禁传 images[]/loras[]/AddGuide/TST/subject_reference",
				},
				{
					"id": "qwen_vlm_29101", "name": "Qwen3.8-27B 多模态运镜与分镜理解",
					"status": "npu_ready", "runtime": "NPU 4 :29101 + :29196 Faster-Whisper ASR",
					"latency_note": "单次 4-8s（DisableThinking）", "fallback_note": "本地全离线可用，无需外部密钥",
				},
			},
		})
	}
}
