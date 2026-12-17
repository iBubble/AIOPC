package handlers_clip_ops

import (
	"context"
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
			EngineMode  string `json:"engine_mode"` // SCAIL-2 | Wan-Animate-2
			Algorithm   string `json:"algorithm"`   // 兼容前端字段
			Prompt      string `json:"prompt"`
			Quality     string `json:"quality"` // 512 | 768
			AspectRatio string `json:"aspect_ratio"`
			Steps       int    `json:"steps"`
			DurationSec int    `json:"duration_sec"`
			Seed        *int64 `json:"seed"`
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
			Title: "原片多视图动作复刻 (" + engineMode + ")", Stage: "分析源视频镜头与人物主体",
			ParamsSnapshot: map[string]any{
				"source_video_asset_id": req.SourceVideoAssetID, "character_asset_ids": req.CharacterAssetIDs,
				"engine_mode": engineMode, "short_edge": shortEdge,
			},
		})
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		go executeMotionReplica(d, claims.WorkspaceID, claims.UserID, task.ID, req.SourceVideoAssetID, req.CharacterAssetIDs, engineMode, req.Prompt, shortEdge, req.DurationSec, req.Seed)
		common.OK(w, map[string]any{"task_id": task.ID, "engine_mode": engineMode, "status": queue.StatusQueued})
	}
}

func executeMotionReplica(
	d *common.Deps, workspaceID, userID, taskID, srcVideoID string, charIDs []string,
	engineMode, prompt string, shortEdge, durSec int, seed *int64,
) {
	defer recoverClipOpsPanic(d, workspaceID, taskID, "多视图动作复刻", nil)
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Minute)
	defer cancel()
	d.Queue.RegisterWorkspaceCancel(workspaceID, taskID, cancel)
	defer d.Queue.UnregisterCancel(taskID)

	fail := func(msg string) {
		failTaskSafe(d, workspaceID, taskID, msg)
	}
	srcVid, err := loadAsset(ctx, d, workspaceID, srcVideoID)
	if err != nil || srcVid.AbsPath == "" {
		fail("源视频素材不存在")
		return
	}
	refImages := make([]srvor.FilePart, 0, len(charIDs))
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
	}

	// 阶段 1: 先做镜头与人物主体分析（Media Worker 换镜检测 + srvor-subtitle 视觉理解）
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

	// 阶段 2: 路由至外部 video_api 通道（如已启用配置）或本机 MiniMax-H3 ref2va 执行动作复刻
	_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusRunning, 50, 2, 3, "执行多视图角色动作复刻推理", "", "", analysisInfo)
	finalPrompt := strings.TrimSpace(prompt)
	if finalPrompt == "" {
		finalPrompt = "保持参考角色面部、发型与服装完全一致，精准复刻源视频中的肢体动作、表情节奏与运镜。"
	}
	if motionDesc != "" {
		finalPrompt += "\n源镜头动作参考：" + motionDesc
	}
	if ext, err := loadExternalProvider(ctx, d, workspaceID, "video_api"); err == nil && ext != nil && strings.TrimSpace(ext.BaseURL) != "" {
		extURL := strings.TrimRight(ext.BaseURL, "/") + "/v1/videos/motion-replica"
		if extResp, extErr := d.SRVOR.ExternalJSONCall(ctx, http.MethodPost, extURL, ext.APIKey, nil, map[string]any{
			"model": ext.ModelID, "engine_mode": engineMode, "prompt": finalPrompt,
			"source_video_asset_id": srcVideoID, "character_asset_ids": charIDs, "short_edge": shortEdge,
		}); extErr == nil {
			_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusCompleted, 100, 3, 3, "外部动作复刻通道已完成提交", "", "", map[string]any{
				"engine_mode": engineMode, "external_response": extResp, "analysis": analysisInfo,
			})
			return
		}
	}
	if durSec <= 0 {
		durSec = int(srcVid.DurationSec)
		if durSec < 5 {
			durSec = 6
		}
		if durSec > 10 {
			durSec = 10
		}
	}
	aspectRatio := "16:9"
	if srcVid.Height > srcVid.Width {
		aspectRatio = "9:16"
	} else if srcVid.Width > 0 && srcVid.Width == srcVid.Height {
		aspectRatio = "1:1"
	}
	genSound := true
	h3Res, err := d.SRVOR.GenerateH3VideoSync(ctx, srvor.H3VideoRequest{
		Prompt:        finalPrompt,
		Task:          "ref2va",
		Duration:      durSec,
		FPS:           24,
		AspectRatio:   aspectRatio,
		ShortEdge:     shortEdge,
		TurboMode:     "ref2v_turbo8",
		Seed:          seed,
		GenerateSound: &genSound,
		InputImages:   refImages,
	})
	if err != nil {
		fail("动作复刻推理失败: " + err.Error())
		return
	}

	_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusRunning, 90, 3, 3, "保存动作复刻成片至素材库", "", "", nil)
	outAsset, err := registerAssetFromBytes(ctx, d, workspaceID, userID, "video", "gen_video",
		fmt.Sprintf("motion_replica_%s.mp4", taskID), "video/mp4", "", h3Res.MP4Bytes, map[string]any{
			"engine_mode": engineMode, "source_video_asset_id": srcVideoID, "analysis": analysisInfo,
		})
	if err != nil {
		fail(err.Error())
		return
	}
	_ = d.Queue.UpdateProgress(context.Background(), workspaceID, taskID, queue.StatusCompleted, 100, 3, 3, "多视图动作复刻完成", "", outAsset.ID, map[string]any{
		"output_asset_id": outAsset.ID, "video_url": "/api/v1/assets/" + outAsset.ID + "/download?inline=1",
		"engine_mode": engineMode, "analysis": analysisInfo,
	})
}
