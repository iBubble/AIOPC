package handlers_clip_ops

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/srvor"
)

var atMentionPattern = regexp.MustCompile(`@([^\s@,，。；;]+)`)

func parseReplicaMentions(prompt string) (roleMentions []string, motionMentions []string) {
	matches := atMentionPattern.FindAllStringSubmatch(prompt, -1)
	for _, m := range matches {
		token := strings.TrimSpace(m[1])
		if token == "" {
			continue
		}
		if strings.Contains(token, "白模") || strings.HasPrefix(token, "mot_") {
			motionMentions = append(motionMentions, token)
		} else {
			roleMentions = append(roleMentions, token)
		}
	}
	return roleMentions, motionMentions
}

// flexString 兼容前端同时传入 JSON 字符串（"0.85"/"high"）、数值（0.85/768）或布尔/null，避免反序列化 400。
type flexString string

func (f *flexString) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" || trimmed == "null" {
		*f = ""
		return nil
	}
	if len(trimmed) >= 2 && trimmed[0] == '"' && trimmed[len(trimmed)-1] == '"' {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		*f = flexString(strings.TrimSpace(s))
		return nil
	}
	var num json.Number
	if err := json.Unmarshal(data, &num); err == nil {
		*f = flexString(num.String())
		return nil
	}
	var b bool
	if err := json.Unmarshal(data, &b); err == nil {
		if b {
			*f = "true"
		} else {
			*f = "false"
		}
		return nil
	}
	*f = flexString(trimmed)
	return nil
}

func handleReplicaWhiteModel(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		var req struct {
			CharacterAssetIDs   []string   `json:"character_asset_ids"`
			CharacterID         string     `json:"character_id"`
			MotionTemplateID    string     `json:"motion_template_id"`
			WhiteModelAssetID   string     `json:"white_model_asset_id"`
			Prompt              string     `json:"prompt"`
			Quality             flexString `json:"quality"` // 512 | 768 | 1280（兼容 string/number）
			KeepMotionAudio     *bool      `json:"keep_motion_audio"`
			AspectPolicy        string     `json:"aspect_policy"`
			ConsistencyStrength flexString `json:"consistency_strength"` // 兼容 number(0.85) / string("0.85"|"high")
			Seed                *int64     `json:"seed"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		roleRefs, motionRefs := parseReplicaMentions(req.Prompt)
		if req.CharacterID != "" && len(req.CharacterAssetIDs) == 0 {
			req.CharacterAssetIDs = []string{req.CharacterID}
		}
		if len(req.CharacterAssetIDs) == 0 && len(roleRefs) == 0 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请上传角色参考图或在要求中通过 @角色 绑定角色")
			return
		}
		if req.MotionTemplateID == "" && req.WhiteModelAssetID == "" && len(motionRefs) == 0 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请选择白模模板或在要求中通过 @白模 绑定白模视频")
			return
		}
		shortEdge := 768
		switch strings.TrimSpace(string(req.Quality)) {
		case "512":
			shortEdge = 512
		case "1280", "1080":
			shortEdge = 1080
		}

		keepAudio := req.KeepMotionAudio == nil || *req.KeepMotionAudio
		task, err := d.Queue.Create(r.Context(), &queue.Task{
			WorkspaceID: claims.WorkspaceID, UserID: claims.UserID,
			Module: "replica", SubMode: "white_model", Engine: "srvor_local",
			Title: "白模动作迁移复刻", Stage: "解析 @角色 与 @白模 引用",
			ParamsSnapshot: map[string]any{
				"character_asset_ids": req.CharacterAssetIDs, "motion_template_id": req.MotionTemplateID,
				"white_model_asset_id": req.WhiteModelAssetID, "prompt": req.Prompt,
				"short_edge": shortEdge, "keep_motion_audio": keepAudio, "aspect_policy": req.AspectPolicy,
				"consistency_strength": string(req.ConsistencyStrength),
			},
		})
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		go executeWhiteModelReplica(d, claims.WorkspaceID, claims.UserID, task.ID, req.CharacterAssetIDs, roleRefs, req.MotionTemplateID, req.WhiteModelAssetID, motionRefs, req.Prompt, shortEdge, keepAudio, req.AspectPolicy, req.Seed)
		common.OK(w, map[string]any{"task_id": task.ID, "parsed_role_refs": roleRefs, "parsed_motion_refs": motionRefs, "status": queue.StatusQueued})
	}
}

func executeWhiteModelReplica(
	d *common.Deps, workspaceID, userID, taskID string, charIDs, roleRefs []string,
	motionTplID, whiteAssetID string, motionRefs []string, prompt string, shortEdge int, keepAudio bool, aspectPolicy string, seed *int64,
) {
	defer recoverClipOpsPanic(d, workspaceID, taskID, "白模动作迁移复刻", nil)
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Minute)
	defer cancel()
	d.Queue.RegisterWorkspaceCancel(workspaceID, taskID, cancel)
	defer d.Queue.UnregisterCancel(taskID)

	fail := func(msg string) {
		failTaskSafe(d, workspaceID, taskID, msg)
	}
	// 解析角色参考图（依次支持 media_assets ID、character_catalog 数据库条目、内置角色种子 JSON）
	refImages := make([]srvor.FilePart, 0, 3)
	for _, cid := range charIDs {
		if fp, ok := resolveReplicaCharImage(ctx, d, workspaceID, cid); ok {
			refImages = append(refImages, fp)
		}
	}
	if len(refImages) == 0 && len(roleRefs) > 0 {
		for _, name := range roleRefs {
			if fp, ok := resolveReplicaCharImage(ctx, d, workspaceID, name); ok {
				refImages = append(refImages, fp)
			}
		}
	}
	if len(refImages) == 0 {
		fail("未能解析到有效的角色参考图")
		return
	}

	// 解析白模关联原视频、画幅与原声资产
	var srcVidID, srcAudioID string
	if motionTplID != "" && d.DB != nil && d.DB.Pool != nil {
		_ = d.DB.Pool.QueryRow(ctx, `
			SELECT COALESCE(output_asset_id,''), COALESCE(source_video_asset_id,''), COALESCE(source_audio_asset_id,'')
			FROM motion_templates WHERE id=$1 AND (workspace_id=$2 OR workspace_id IS NULL)
		`, motionTplID, workspaceID).Scan(&whiteAssetID, &srcVidID, &srcAudioID)
	} else if whiteAssetID == "" && len(motionRefs) > 0 && d.DB != nil && d.DB.Pool != nil {
		_ = d.DB.Pool.QueryRow(ctx, `
			SELECT COALESCE(output_asset_id,''), COALESCE(source_video_asset_id,''), COALESCE(source_audio_asset_id,'')
			FROM motion_templates WHERE (workspace_id=$1 OR workspace_id IS NULL) AND (name ILIKE $2 OR id=$3) LIMIT 1
		`, workspaceID, "%"+motionRefs[0]+"%", motionRefs[0]).Scan(&whiteAssetID, &srcVidID, &srcAudioID)
	}

	aspectRatio := "9:16"
	targetDur := 6.0
	var audioPath, motionVideoPath string
	if whiteAssetID != "" {
		if wm, err := loadAsset(ctx, d, workspaceID, whiteAssetID); err == nil {
			if wm.Width > wm.Height {
				aspectRatio = "16:9"
			} else if wm.Width > 0 && wm.Width == wm.Height {
				aspectRatio = "1:1"
			}
			if wm.DurationSec > 0.5 {
				targetDur = wm.DurationSec
			}
			motionVideoPath = wm.AbsPath
			audioPath = wm.AbsPath
		}
	}
	if ap := strings.TrimSpace(aspectPolicy); ap == "16:9" || ap == "9:16" || ap == "1:1" || ap == "3:4" || ap == "4:3" {
		aspectRatio = ap
	}
	if srcAudioID != "" {
		if aa, err := loadAsset(ctx, d, workspaceID, srcAudioID); err == nil && aa.AbsPath != "" {
			audioPath = aa.AbsPath
		}
	} else if srcVidID != "" {
		if sv, err := loadAsset(ctx, d, workspaceID, srcVidID); err == nil && sv.AbsPath != "" {
			if audioPath == "" {
				audioPath = sv.AbsPath
			}
			if motionVideoPath == "" {
				motionVideoPath = sv.AbsPath
			}
		}
	}

	// 真实从白模/动作源视频抽取首尾与姿态参考关键帧，与角色参考图组合传入 MiniMax-H3 ref2va
	_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusRunning, 25, 1, 3, "从白模视频抽取动作参考关键帧", "", "", nil)
	motionKeyframes := []srvor.FilePart{}
	if motionVideoPath != "" {
		if kfs, kfErr := extractKeyframesFromVideo(ctx, d, motionVideoPath, 2); kfErr == nil {
			motionKeyframes = kfs
		}
	}
	combinedRefs := make([]srvor.FilePart, 0, len(refImages)+len(motionKeyframes))
	combinedRefs = append(combinedRefs, refImages...)
	combinedRefs = append(combinedRefs, motionKeyframes...)

	h3Dur := int(targetDur + 0.5)
	if h3Dur < 4 {
		h3Dur = 4
	}
	if h3Dur > 10 {
		h3Dur = 10
	}
	finalPrompt := strings.TrimSpace(prompt)
	if finalPrompt == "" {
		finalPrompt = "以角色参考图锁定人物面部与服饰外观，严格遵循白模动作关键帧的肢体姿态与镜头轨迹生成自然流畅视频。"
	} else if len(motionKeyframes) > 0 {
		finalPrompt += "。严格参考白模动作关键帧的姿态节奏与构图运动，同时锁定角色面部与服装一致性。"
	}

	_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusRunning, 45, 2, 3, "调用 MiniMax-H3 ref2va 执行白模关键帧联合动作迁移", "", "", nil)
	genSound := !keepAudio
	h3Res, err := d.SRVOR.GenerateH3VideoSync(ctx, srvor.H3VideoRequest{
		Prompt:        finalPrompt,
		Task:          "ref2va",
		Duration:      h3Dur,
		FPS:           24,
		AspectRatio:   aspectRatio,
		ShortEdge:     shortEdge,
		TurboMode:     "ref2v_turbo8",
		Seed:          seed,
		GenerateSound: &genSound,
		InputImages:   combinedRefs,
	})
	if err != nil {
		fail("白模动作迁移生成失败: " + err.Error())
		return
	}

	// 精确裁切对齐原片/白模时长并无缝保留原音轨
	_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusRunning, 82, 3, 3, "精确裁切对齐白模时长并保留原声音轨", "", "", nil)
	finalBytes, audioPreserved := trimAndMuxOriginalAudio(ctx, d, h3Res.MP4Bytes, targetDur, audioPath, keepAudio)
	if keepAudio && !audioPreserved && audioPath != "" && d.SRVOR != nil {
		if audRaw, rErr := os.ReadFile(audioPath); rErr == nil {
			if replaced, repErr := d.SRVOR.ReplaceAudio(ctx, srvor.FilePart{Filename: "replica.mp4", Data: finalBytes}, srvor.FilePart{Filename: "origin_audio.mp4", Data: audRaw}, 0.0); repErr == nil && replaced.IsBinary && len(replaced.BinaryData) > 0 {
				finalBytes = replaced.BinaryData
				audioPreserved = true
			}
		}
	}
	localEngine := "minimax_h3_ref2va_whitemodel_keyframe_guided"
	outAsset, err := registerAssetFromBytes(ctx, d, workspaceID, userID, "video", "gen_video",
		fmt.Sprintf("replica_wm_%s.mp4", taskID), "video/mp4", "", finalBytes, map[string]any{
			"motion_template_id": motionTplID, "aspect_ratio": aspectRatio,
			"local_engine": localEngine, "motion_keyframes_used": len(motionKeyframes),
			"original_audio_preserved": audioPreserved, "preserved_audio": audioPreserved,
		})
	if err != nil {
		fail(err.Error())
		return
	}
	outURL := assetDownloadURL(outAsset.ID)
	_ = d.Queue.UpdateProgress(context.Background(), workspaceID, taskID, queue.StatusCompleted, 100, 3, 3, "白模动作迁移复刻完成", "", outAsset.ID, map[string]any{
		"output_asset_id": outAsset.ID, "output_url": outURL, "video_url": outURL,
		"local_engine": localEngine, "motion_keyframes_used": len(motionKeyframes),
		"original_audio_preserved": audioPreserved,
	})
}

func resolveReplicaCharImage(ctx context.Context, d *common.Deps, workspaceID, key string) (srvor.FilePart, bool) {
	key = strings.TrimSpace(key)
	if key == "" {
		return srvor.FilePart{}, false
	}
	// 1. 优先尝试直接按 media_assets ID 加载
	if ast, err := loadAsset(ctx, d, workspaceID, key); err == nil && ast.AbsPath != "" {
		if raw, rErr := os.ReadFile(ast.AbsPath); rErr == nil && len(raw) > 0 {
			return srvor.FilePart{Filename: ast.Filename, Data: raw}, true
		}
	}
	// 2. 查 character_catalog 表（按 id / code / name）
	imgPath := ""
	if d != nil && d.DB != nil && d.DB.Pool != nil {
		_ = d.DB.Pool.QueryRow(ctx, `
			SELECT image_path FROM character_catalog
			WHERE (workspace_id=$1 OR workspace_id IS NULL OR is_public=TRUE)
			  AND (id=$2 OR code=$2 OR name ILIKE $3)
			LIMIT 1
		`, workspaceID, key, "%"+key+"%").Scan(&imgPath)
	}
	// 3. 回退查本地种子角色 JSON 目录
	if imgPath == "" {
		for _, sub := range []string{"portraits.json", "outfits.json", "poses.json"} {
			p := resolveAssetFilePath(d, "characters", sub)
			raw, err := os.ReadFile(p)
			if err != nil {
				continue
			}
			var wrap struct {
				Items []map[string]any `json:"items"`
			}
			if json.Unmarshal(raw, &wrap) != nil {
				continue
			}
			for _, it := range wrap.Items {
				if strings.EqualFold(strFromAny(it["id"]), key) || strings.EqualFold(strFromAny(it["code"]), key) || strings.Contains(strings.ToLower(strFromAny(it["name"])), strings.ToLower(key)) {
					if ip := strFromAny(it["image_path"]); ip != "" {
						imgPath = ip
						break
					}
				}
			}
			if imgPath != "" {
				break
			}
		}
	}
	if imgPath == "" {
		return srvor.FilePart{}, false
	}
	// 若 image_path 是站内资产下载链接 /api/v1/assets/{id}/download...，解析 assetID 读取
	if idx := strings.Index(imgPath, "/api/v1/assets/"); idx >= 0 {
		rest := imgPath[idx+len("/api/v1/assets/"):]
		if slash := strings.IndexByte(rest, '/'); slash > 0 {
			if ast, err := loadAsset(ctx, d, workspaceID, rest[:slash]); err == nil && ast.AbsPath != "" {
				if raw, rErr := os.ReadFile(ast.AbsPath); rErr == nil && len(raw) > 0 {
					return srvor.FilePart{Filename: ast.Filename, Data: raw}, true
				}
			}
		}
	}
	// 物理路径或相对 assets/ 路径读取
	cands := []string{imgPath}
	trimmed := strings.TrimPrefix(imgPath, "/")
	if strings.HasPrefix(trimmed, "assets/") {
		cands = append(cands, resolveAssetFilePath(d, strings.TrimPrefix(trimmed, "assets/")))
	}
	if d != nil && d.Config != nil && d.Config.AssetsDir != "" {
		cands = append(cands, filepath.Join(filepath.Dir(d.Config.AssetsDir), filepath.Clean(trimmed)))
	}
	for _, p := range cands {
		if raw, err := os.ReadFile(p); err == nil && len(raw) > 0 {
			return srvor.FilePart{Filename: filepath.Base(p), Data: raw}, true
		}
	}
	return srvor.FilePart{}, false
}
