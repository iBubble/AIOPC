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

var (
	atMentionPattern        = regexp.MustCompile(`@([^\s@,，。；;]+)`)
	structuredReplicaChipRe = regexp.MustCompile(`@\[(character|asset|motion|video|audio|voice):([^|\]]+)\|([^\]]+)\]`)
)

type parsedReplicaMentions struct {
	CleanPrompt  string
	RoleIDs      []string
	MotionIDs    []string
	AudioIDs     []string
	RoleLabels   []string
	MotionLabels []string
}

func parseReplicaMentions(prompt string) (roleMentions []string, motionMentions []string) {
	parsed := parseReplicaPromptMentions(prompt)
	return parsed.RoleIDs, parsed.MotionIDs
}

func parseReplicaPromptMentions(prompt string) parsedReplicaMentions {
	out := parsedReplicaMentions{CleanPrompt: strings.TrimSpace(prompt)}
	occupied := make([][2]int, 0)
	var b strings.Builder
	last := 0
	for _, idx := range structuredReplicaChipRe.FindAllStringSubmatchIndex(prompt, -1) {
		kind := strings.ToLower(prompt[idx[2]:idx[3]])
		id := strings.TrimSpace(prompt[idx[4]:idx[5]])
		label := strings.TrimSpace(prompt[idx[6]:idx[7]])
		b.WriteString(prompt[last:idx[0]])
		b.WriteString(label)
		last = idx[1]
		occupied = append(occupied, [2]int{idx[0], idx[1]})
		switch kind {
		case "motion", "video":
			if id != "" {
				out.MotionIDs = append(out.MotionIDs, id)
			}
			if label != "" {
				out.MotionLabels = append(out.MotionLabels, label)
			}
		case "audio", "voice":
			if id != "" {
				out.AudioIDs = append(out.AudioIDs, id)
			}
		default:
			if id != "" {
				out.RoleIDs = append(out.RoleIDs, id)
			}
			if label != "" {
				out.RoleLabels = append(out.RoleLabels, label)
			}
		}
	}
	b.WriteString(prompt[last:])
	if len(occupied) > 0 {
		out.CleanPrompt = strings.TrimSpace(b.String())
	}
	for _, idx := range atMentionPattern.FindAllStringSubmatchIndex(prompt, -1) {
		inChip := false
		for _, r := range occupied {
			if idx[0] < r[1] && idx[1] > r[0] {
				inChip = true
				break
			}
		}
		if inChip {
			continue
		}
		token := strings.TrimSpace(prompt[idx[2]:idx[3]])
		if token == "" || strings.HasPrefix(token, "[") {
			continue
		}
		if strings.Contains(token, "白模") || strings.HasPrefix(token, "mot_") {
			out.MotionIDs = append(out.MotionIDs, token)
			out.MotionLabels = append(out.MotionLabels, token)
		} else {
			out.RoleIDs = append(out.RoleIDs, token)
			out.RoleLabels = append(out.RoleLabels, token)
		}
	}
	return out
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
			AudioAssetID        string     `json:"audio_asset_id"`
			Prompt              string     `json:"prompt"`
			Quality             flexString `json:"quality"` // 512 | 768 | 1280（兼容 string/number）
			KeepMotionAudio     *bool      `json:"keep_motion_audio"`
			AspectPolicy        string     `json:"aspect_policy"`
			ConsistencyStrength flexString `json:"consistency_strength"` // 兼容 number(0.85) / string("0.85"|"high")
			LoRAID              string     `json:"lora_id"`
			LoRAScale           *float64   `json:"lora_scale"`
			AntiLiquify         string     `json:"anti_liquify"`
			Seed                *int64     `json:"seed"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		parsedMentions := parseReplicaPromptMentions(req.Prompt)
		roleRefs, motionRefs, audioRefs := parsedMentions.RoleIDs, parsedMentions.MotionIDs, parsedMentions.AudioIDs
		if cid := strings.TrimSpace(req.CharacterID); cid != "" {
			hasChar := false
			for _, existing := range req.CharacterAssetIDs {
				if strings.TrimSpace(existing) == cid {
					hasChar = true
					break
				}
			}
			if !hasChar {
				req.CharacterAssetIDs = append([]string{cid}, req.CharacterAssetIDs...)
			}
		}
		if strings.TrimSpace(req.AudioAssetID) == "" && len(audioRefs) > 0 {
			req.AudioAssetID = audioRefs[0]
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
		loraScale := 1.0
		if req.LoRAScale != nil && *req.LoRAScale > 0 {
			loraScale = *req.LoRAScale
		}
		loraCfg := srvor.ResolveH3LoRAConfig(req.LoRAID, loraScale)
		cleanPrompt := parsedMentions.CleanPrompt
		previewCharCount := min(9, maxInt(1, len(req.CharacterAssetIDs)+len(roleRefs)))
		previewAudioCount := min(3, len(audioRefs))
		if req.AudioAssetID != "" && previewAudioCount == 0 {
			previewAudioCount = 1
		}
		previewPrompt := srvor.InjectRefPromptTokens(cleanPrompt, previewCharCount, 1, previewAudioCount)
		execParams := whiteModelExecParams{
			CharIDs:      req.CharacterAssetIDs,
			RoleRefs:     roleRefs,
			MotionTplID:  req.MotionTemplateID,
			WhiteAssetID: req.WhiteModelAssetID,
			AudioAssetID: req.AudioAssetID,
			AudioRefs:    audioRefs,
			MotionRefs:   motionRefs,
			CleanPrompt:  cleanPrompt,
			ShortEdge:    shortEdge,
			KeepAudio:    keepAudio,
			AspectPolicy: req.AspectPolicy,
			LoRAConfig:   loraCfg,
			AntiLiquify:  req.AntiLiquify,
			Seed:         req.Seed,
		}
		task, err := d.Queue.Create(r.Context(), &queue.Task{
			WorkspaceID: claims.WorkspaceID, UserID: claims.UserID,
			Module: "replica", SubMode: "white_model", Engine: "srvor_local",
			PricingKey: "replica", PricingQuantity: 1,
			Title: "白模动作迁移复刻", Stage: "解析 @角色 与 @白模 引用",
			ParamsSnapshot: map[string]any{
				"character_asset_ids": req.CharacterAssetIDs, "parsed_role_refs": roleRefs,
				"motion_template_id": req.MotionTemplateID, "white_model_asset_id": req.WhiteModelAssetID,
				"audio_asset_id": req.AudioAssetID, "parsed_audio_refs": audioRefs,
				"prompt": req.Prompt, "prompt_normalized": previewPrompt, "short_edge": shortEdge,
				"keep_motion_audio": keepAudio, "aspect_policy": req.AspectPolicy,
				"consistency_strength": string(req.ConsistencyStrength),
				"lora_id":              req.LoRAID, "lora_scale": req.LoRAScale, "lora": loraCfg,
				"anti_liquify": req.AntiLiquify, "seed": req.Seed,
			},
		})
		if err != nil {
			common.WriteTaskCreateError(w, err)
			return
		}
		go executeWhiteModelReplica(d, claims.WorkspaceID, claims.UserID, task.ID, execParams)
		common.OK(w, map[string]any{
			"task_id": task.ID, "parsed_role_refs": roleRefs, "parsed_motion_refs": motionRefs,
			"parsed_audio_refs": audioRefs, "prompt_normalized": previewPrompt, "lora": loraCfg, "status": queue.StatusQueued,
		})
	}
}

type whiteModelExecParams struct {
	CharIDs, RoleRefs, MotionRefs, AudioRefs []string
	MotionTplID, WhiteAssetID, AudioAssetID  string
	CleanPrompt, AspectPolicy, AntiLiquify   string
	ShortEdge                                int
	KeepAudio                                bool
	LoRAConfig                               *srvor.LoRAConfig
	Seed                                     *int64
}

// prepareRef2VAVideoPart 将本地参考视频裁剪规范化为 :29102 支持的 MP4 (2.0-15.0s, <=50MB)。
func prepareRef2VAVideoPart(ctx context.Context, d *common.Deps, videoAbsPath string, startSec, durSec float64) (*srvor.FilePart, bool) {
	if strings.TrimSpace(videoAbsPath) == "" {
		return nil, false
	}
	ext := strings.ToLower(filepath.Ext(videoAbsPath))
	if ext != ".mp4" && ext != ".mov" {
		return nil, false
	}
	const maxRefBytes = 50 << 20
	if startSec <= 0.05 && (durSec <= 0 || (durSec >= 2.0 && durSec <= 15.0)) {
		if st, err := os.Stat(videoAbsPath); err == nil && st.Size() > 0 && st.Size() <= maxRefBytes {
			if raw, err := os.ReadFile(videoAbsPath); err == nil {
				return &srvor.FilePart{Filename: filepath.Base(videoAbsPath), Data: raw}, true
			}
		}
	}
	if d == nil || d.Media == nil {
		return nil, false
	}
	targetDur := durSec
	if targetDur < 2.0 {
		targetDur = 2.0
	}
	if targetDur > 15.0 {
		targetDur = 15.0
	}
	tmpDir, err := os.MkdirTemp("", "opc-refvid-*")
	if err != nil {
		return nil, false
	}
	defer os.RemoveAll(tmpDir)
	outPath := filepath.Join(tmpDir, "ref_norm.mp4")
	if startSec > 0.05 {
		err = d.Media.CallJSON(ctx, "/internal/v1/video/edit-render", map[string]any{
			"output_path": outPath,
			"fps":         24.0,
			"clips": []map[string]any{{
				"input_path": videoAbsPath, "start_sec": startSec, "end_sec": startSec + targetDur, "crop_mode": "fit",
			}},
		}, nil)
	} else {
		_, err = d.Media.ConcatVideo(ctx, map[string]any{
			"input_paths": []string{videoAbsPath}, "output_path": outPath,
			"mode": "concat", "target_fps": 24.0, "trim_durations": []float64{round3(targetDur)},
		})
	}
	if err != nil {
		return nil, false
	}
	if raw, rErr := os.ReadFile(outPath); rErr == nil && len(raw) > 0 && len(raw) <= maxRefBytes {
		return &srvor.FilePart{Filename: "ref_guide.mp4", Data: raw}, true
	}
	return nil, false
}

func executeWhiteModelReplica(d *common.Deps, workspaceID, userID, taskID string, p whiteModelExecParams) {
	defer recoverClipOpsPanic(d, workspaceID, taskID, "白模动作迁移复刻", nil)
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Minute)
	defer cancel()
	d.Queue.RegisterWorkspaceCancel(workspaceID, taskID, cancel)
	defer d.Queue.UnregisterCancel(taskID)

	fail := func(msg string) { failTaskSafe(d, workspaceID, taskID, msg) }
	refImages := make([]srvor.FilePart, 0, 9)
	parentAssetIDs := make([]string, 0, 4)
	charRefIDs := make([]string, 0, 4)
	refMapping := make([]map[string]any, 0, 12)
	seenCharKeys := map[string]bool{}
	seenResolvedAssets := map[string]bool{}
	addChar := func(cid string) {
		k := strings.TrimSpace(cid)
		if k == "" || seenCharKeys[k] || len(refImages) >= 9 {
			return
		}
		seenCharKeys[k] = true
		if detail, ok := resolveReplicaCharDetail(ctx, d, workspaceID, k); ok {
			if detail.AssetID != "" {
				if seenResolvedAssets[detail.AssetID] {
					return
				}
				seenResolvedAssets[detail.AssetID] = true
			}
			refImages = append(refImages, detail.File)
			refMapping = append(refMapping, map[string]any{
				"placeholder": fmt.Sprintf("<Picture %d>", len(refImages)),
				"type":        "image", "asset_id": firstNonEmptyStr(detail.AssetID, k), "label": detail.File.Filename,
			})
			charRefIDs = append(charRefIDs, k)
		}
	}
	for _, cid := range p.CharIDs {
		addChar(cid)
	}
	// 同时选角色与 @角色 时必须继续解析 RoleRefs 合并追加，严禁静默丢弃额外角色
	for _, name := range p.RoleRefs {
		addChar(name)
	}
	if len(refImages) == 0 {
		fail("未能解析到有效的角色参考图")
		return
	}

	var srcVidID, srcAudioID string
	whiteAssetID := p.WhiteAssetID
	if p.MotionTplID != "" && d.DB != nil && d.DB.Pool != nil {
		_ = d.DB.Pool.QueryRow(ctx, `
			SELECT COALESCE(output_asset_id,''), COALESCE(source_video_asset_id,''), COALESCE(source_audio_asset_id,'')
			FROM motion_templates WHERE id=$1 AND (workspace_id=$2 OR workspace_id IS NULL)
		`, p.MotionTplID, workspaceID).Scan(&whiteAssetID, &srcVidID, &srcAudioID)
	} else if whiteAssetID == "" && len(p.MotionRefs) > 0 && d.DB != nil && d.DB.Pool != nil {
		_ = d.DB.Pool.QueryRow(ctx, `
			SELECT COALESCE(output_asset_id,''), COALESCE(source_video_asset_id,''), COALESCE(source_audio_asset_id,'')
			FROM motion_templates WHERE (workspace_id=$1 OR workspace_id IS NULL) AND (name ILIKE $2 OR id=$3) LIMIT 1
		`, workspaceID, "%"+p.MotionRefs[0]+"%", p.MotionRefs[0]).Scan(&whiteAssetID, &srcVidID, &srcAudioID)
	}

	aspectRatio, targetDur := "9:16", 6.0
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
			motionVideoPath, audioPath = wm.AbsPath, wm.AbsPath
			parentAssetIDs = append(parentAssetIDs, wm.ID)
		}
	}
	if ap := strings.TrimSpace(p.AspectPolicy); ap == "16:9" || ap == "9:16" || ap == "1:1" || ap == "3:4" || ap == "4:3" {
		aspectRatio = ap
	}
	// 收集显式音频与全部 @音频 引用，避免同时存在时静默丢弃
	refAudios := make([]srvor.FilePart, 0, 3)
	seenAudioIDs := map[string]bool{}
	explicitAudioPicked := false
	addAudioID := func(aid string) {
		aid = strings.TrimSpace(aid)
		if aid == "" || seenAudioIDs[aid] {
			return
		}
		seenAudioIDs[aid] = true
		if aa, err := loadAsset(ctx, d, workspaceID, aid); err == nil && aa.AbsPath != "" {
			if !explicitAudioPicked {
				audioPath = aa.AbsPath
				srcAudioID = aa.ID
				explicitAudioPicked = true
			}
			parentAssetIDs = append(parentAssetIDs, aa.ID)
			if len(refAudios) < 3 {
				if rawAud, rErr := os.ReadFile(aa.AbsPath); rErr == nil && len(rawAud) > 0 && len(rawAud) <= 32<<20 {
					refAudios = append(refAudios, srvor.FilePart{Filename: aa.Filename, Data: rawAud})
					refMapping = append(refMapping, map[string]any{
						"placeholder": fmt.Sprintf("<Audio %d>", len(refAudios)),
						"type":        "audio", "asset_id": aa.ID, "label": aa.Filename,
					})
				}
			}
		}
	}
	if p.AudioAssetID != "" {
		addAudioID(p.AudioAssetID)
	}
	for _, aid := range p.AudioRefs {
		addAudioID(aid)
	}
	if !explicitAudioPicked && srcAudioID != "" {
		addAudioID(srcAudioID)
	} else if !explicitAudioPicked && srcVidID != "" {
		if sv, err := loadAsset(ctx, d, workspaceID, srcVidID); err == nil && sv.AbsPath != "" {
			if audioPath == "" {
				audioPath = sv.AbsPath
			}
			if motionVideoPath == "" {
				motionVideoPath = sv.AbsPath
			}
			parentAssetIDs = append(parentAssetIDs, sv.ID)
		}
	}

	// 优先把白模/动作引导视频规范化为 2-15s MP4 传给 :29102 input_references (<Video 1>)，不可用时回退抽帧
	_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusRunning, 25, 1, 3, "准备 @角色 与 @白模 多模态 Ref2VA 参考", "", "", nil)
	var refVideos []srvor.FilePart
	var motionKeyframes []srvor.FilePart
	if vidPart, okVid := prepareRef2VAVideoPart(ctx, d, motionVideoPath, 0, targetDur); okVid {
		refVideos = append(refVideos, *vidPart)
		refMapping = append(refMapping, map[string]any{"placeholder": "<Video 1>", "type": "video", "asset_id": whiteAssetID, "label": vidPart.Filename})
	} else if motionVideoPath != "" {
		if kfs, kfErr := extractKeyframesFromVideo(ctx, d, motionVideoPath, 2); kfErr == nil {
			motionKeyframes = kfs
		}
	}
	imgInputs := make([]srvor.FilePart, 0, min(9, len(refImages)+len(motionKeyframes)))
	imgInputs = append(imgInputs, refImages...)
	for _, kf := range motionKeyframes {
		if len(imgInputs) >= 9 {
			break
		}
		imgInputs = append(imgInputs, kf)
	}

	h3Dur := int(targetDur + 0.5)
	if h3Dur < 4 {
		h3Dur = 4
	}
	if h3Dur > 15 {
		h3Dur = 15
	}
	rawPrompt := strings.TrimSpace(p.CleanPrompt)
	if rawPrompt == "" {
		rawPrompt = "严格保持参考人物面部、发型与服装一致性，完美复现参考白模视频中的全身动作轨迹与镜头节奏。"
	}
	// MiniMax-H3 ref2va 多模态总参考数上限 12（图像<=9, 视频<=3, 音频<=3）
	maxAudios := min(3, max(0, 12-len(imgInputs)-len(refVideos)))
	if len(refAudios) > maxAudios {
		refAudios = refAudios[:maxAudios]
	}
	promptNormalized := srvor.InjectRefPromptTokens(rawPrompt, len(imgInputs), len(refVideos), len(refAudios))
	refSummary := map[string]int{"images": len(imgInputs), "videos": len(refVideos), "audios": len(refAudios), "total": len(imgInputs) + len(refVideos) + len(refAudios)}

	_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusRunning, 45, 2, 3, "调用 MiniMax-H3 Ref2VA 执行动作迁移", "", "", map[string]any{
		"prompt_normalized": promptNormalized, "reference_mapping": refMapping, "input_references_summary": refSummary,
	})
	genSound := !p.KeepAudio
	h3Req := srvor.H3VideoRequest{
		Prompt:        promptNormalized,
		Task:          "ref2va",
		Duration:      h3Dur,
		FPS:           24,
		AspectRatio:   aspectRatio,
		ShortEdge:     p.ShortEdge,
		TurboMode:     "ref2v_turbo8",
		Seed:          p.Seed,
		GenerateSound: &genSound,
		InputImages:   imgInputs,
		InputVideos:   refVideos,
		InputAudios:   refAudios,
		AntiLiquify:   p.AntiLiquify,
		LoRA:          p.LoRAConfig,
	}
	h3Ctx := srvor.WithH3StatusHook(ctx, func(st string) {
		switch st {
		case "queued", "pending", "waiting", "submitted", "in_queue":
			_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusQueued, 45, 2, 3, "上游视频引擎排队等待中", "", "", nil)
		case "running", "in_progress", "processing":
			_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusRunning, 50, 2, 3, "调用 MiniMax-H3 Ref2VA 执行动作迁移", "", "", nil)
		}
	})
	h3Res, err := d.SRVOR.GenerateH3VideoSync(h3Ctx, h3Req)
	if err != nil {
		fail("白模动作迁移生成失败: " + err.Error())
		return
	}

	_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusRunning, 82, 3, 3, "精确裁切对齐白模时长并保留原声音轨", "", "", nil)
	finalBytes, audioPreserved := trimAndMuxOriginalAudio(ctx, d, h3Res.MP4Bytes, targetDur, audioPath, p.KeepAudio)
	if p.KeepAudio && !audioPreserved && audioPath != "" && d.SRVOR != nil {
		if audRaw, rErr := os.ReadFile(audioPath); rErr == nil {
			if replaced, repErr := d.SRVOR.ReplaceAudio(ctx, srvor.FilePart{Filename: "replica.mp4", Data: finalBytes}, srvor.FilePart{Filename: "origin_audio.mp4", Data: audRaw}, 0.0); repErr == nil && replaced.IsBinary && len(replaced.BinaryData) > 0 {
				finalBytes = replaced.BinaryData
				audioPreserved = true
			}
		}
	}
	localEngine := "minimax_h3_ref2va_video_guided"
	if len(refVideos) == 0 {
		localEngine = "minimax_h3_ref2va_whitemodel_keyframe_guided"
	}
	outAsset, err := registerAssetFromBytes(ctx, d, workspaceID, userID, "video", "gen_video",
		fmt.Sprintf("replica_wm_%s.mp4", taskID), "video/mp4", "", finalBytes, map[string]any{
			"motion_template_id": p.MotionTplID, "aspect_ratio": aspectRatio,
			"local_engine": localEngine, "prompt_normalized": promptNormalized,
			"reference_mapping": refMapping, "input_references_summary": refSummary,
			"original_audio_preserved": audioPreserved, "preserved_audio": audioPreserved,
		})
	if err != nil {
		fail(err.Error())
		return
	}
	for _, cid := range charRefIDs {
		recordReplicaCharacterLineage(ctx, d, workspaceID, taskID, outAsset.ID, "replica_character_ref", cid, map[string]any{"prompt_normalized": promptNormalized})
	}
	for _, pid := range parentAssetIDs {
		edgeType := "replica_motion_guide"
		if pid == srcAudioID {
			edgeType = "replica_audio_ref"
		}
		recordAssetLineageEdge(ctx, d, workspaceID, pid, outAsset.ID, edgeType, taskID, map[string]any{"prompt_normalized": promptNormalized})
	}
	outURL := assetDownloadURL(outAsset.ID)
	_ = d.Queue.UpdateProgress(context.Background(), workspaceID, taskID, queue.StatusCompleted, 100, 3, 3, "白模动作迁移复刻完成", "", outAsset.ID, map[string]any{
		"output_asset_id": outAsset.ID, "output_url": outURL, "video_url": outURL,
		"local_engine": localEngine, "prompt_normalized": promptNormalized,
		"reference_mapping": refMapping, "input_references_summary": refSummary,
		"lora": p.LoRAConfig, "original_audio_preserved": audioPreserved,
	})
}

type resolvedReplicaChar struct {
	File       srvor.FilePart
	CharID     string
	AssetID    string
	SourceKind string
}

func resolveReplicaCharImage(ctx context.Context, d *common.Deps, workspaceID, key string) (srvor.FilePart, bool) {
	detail, ok := resolveReplicaCharDetail(ctx, d, workspaceID, key)
	return detail.File, ok
}

func resolveReplicaCharDetail(ctx context.Context, d *common.Deps, workspaceID, key string) (resolvedReplicaChar, bool) {
	key = strings.TrimSpace(key)
	if key == "" {
		return resolvedReplicaChar{}, false
	}
	if ast, err := loadAsset(ctx, d, workspaceID, key); err == nil && ast.AbsPath != "" {
		if raw, rErr := os.ReadFile(ast.AbsPath); rErr == nil && len(raw) > 0 {
			return resolvedReplicaChar{
				File: srvor.FilePart{Filename: ast.Filename, Data: raw}, CharID: ast.ID, AssetID: ast.ID, SourceKind: "media_asset",
			}, true
		}
	}
	var catID, imgPath, linkedAssetID, sourceKind string
	if d != nil && d.DB != nil && d.DB.Pool != nil {
		if d.DB.Pool.QueryRow(ctx, `
			SELECT COALESCE(id,''), COALESCE(image_path,''), COALESCE(meta->>'asset_id','') FROM character_catalog
			WHERE (workspace_id=$1 OR workspace_id IS NULL OR is_public=TRUE)
			  AND COALESCE(nsfw_flag, FALSE)=FALSE
			  AND (id=$2 OR code=$2 OR name ILIKE $3)
			LIMIT 1
		`, workspaceID, key, "%"+key+"%").Scan(&catID, &imgPath, &linkedAssetID) == nil {
			sourceKind = "character_catalog"
		}
	}
	if linkedAssetID != "" {
		if ast, err := loadAsset(ctx, d, workspaceID, linkedAssetID); err == nil && ast.AbsPath != "" {
			if raw, rErr := os.ReadFile(ast.AbsPath); rErr == nil && len(raw) > 0 {
				cid := firstNonEmptyStr(catID, key)
				return resolvedReplicaChar{
					File: srvor.FilePart{Filename: ast.Filename, Data: raw}, CharID: cid, AssetID: ast.ID, SourceKind: "character_catalog",
				}, true
			}
		}
	}
	if imgPath == "" {
		catID, imgPath = findLocalCatalogCharacter(d, key)
		if imgPath != "" {
			sourceKind = "local_catalog"
		}
	}
	if imgPath == "" {
		return resolvedReplicaChar{}, false
	}
	cid := firstNonEmptyStr(catID, key)
	if idx := strings.Index(imgPath, "/api/v1/assets/"); idx >= 0 {
		rest := imgPath[idx+len("/api/v1/assets/"):]
		if slash := strings.IndexByte(rest, '/'); slash > 0 {
			if ast, err := loadAsset(ctx, d, workspaceID, rest[:slash]); err == nil && ast.AbsPath != "" {
				if raw, rErr := os.ReadFile(ast.AbsPath); rErr == nil && len(raw) > 0 {
					return resolvedReplicaChar{
						File: srvor.FilePart{Filename: ast.Filename, Data: raw}, CharID: cid, AssetID: ast.ID, SourceKind: firstNonEmptyStr(sourceKind, "media_asset"),
					}, true
				}
			}
		}
	}
	if fp, ok := readReplicaLocalImageFile(d, imgPath); ok {
		return resolvedReplicaChar{File: fp, CharID: cid, AssetID: linkedAssetID, SourceKind: firstNonEmptyStr(sourceKind, "character_catalog")}, true
	}
	return resolvedReplicaChar{}, false
}

func findLocalCatalogCharacter(d *common.Deps, key string) (string, string) {
	paths := []string{
		resolveAssetFilePath(d, "characters", "portraits.json"),
		resolveAssetFilePath(d, "characters", "outfits.json"),
		resolveAssetFilePath(d, "characters", "poses.json"),
		resolveAssetFilePath(d, "characters", "avatars.json"),
		resolveAssetFilePath(d, "catalog", "pose_structures.json"),
	}
	lowerKey := strings.ToLower(strings.TrimSpace(key))
	for _, p := range paths {
		entries, ok := loadCachedCatalog(p, func(raw []byte) ([]map[string]any, bool) {
			var wrap struct {
				Items []map[string]any `json:"items"`
				Poses []map[string]any `json:"poses"`
			}
			if json.Unmarshal(raw, &wrap) != nil {
				return nil, false
			}
			list := wrap.Items
			if len(list) == 0 {
				list = wrap.Poses
			}
			return list, len(list) > 0
		})
		if !ok {
			continue
		}
		for _, it := range entries {
			if strings.EqualFold(strFromAny(it["id"]), key) ||
				strings.EqualFold(strFromAny(it["code"]), key) ||
				strings.Contains(strings.ToLower(strFromAny(it["name"])), lowerKey) {
				if ip := strFromAny(it["image_path"]); ip != "" {
					return strFromAny(it["id"]), ip
				}
			}
		}
	}
	return "", ""
}

func allowedReplicaLocalRoots(d *common.Deps) []string {
	roots := make([]string, 0, 10)
	addRoot := func(dir string) {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			return
		}
		if abs, err := filepath.Abs(filepath.Clean(dir)); err == nil {
			roots = append(roots, abs)
			if realDir, rErr := filepath.EvalSymlinks(abs); rErr == nil && realDir != abs {
				roots = append(roots, realDir)
			}
		}
	}
	if d != nil && d.Storage != nil {
		if root, err := d.Storage.SafePath("."); err == nil {
			addRoot(root)
		}
	}
	if d != nil && d.Config != nil {
		if d.Config.AssetsDir != "" {
			addRoot(d.Config.AssetsDir)
			addRoot(filepath.Join(filepath.Dir(filepath.Clean(d.Config.AssetsDir)), "output"))
		}
		if d.Config.OutputDir != "" {
			addRoot(d.Config.OutputDir)
		}
	}
	for _, rel := range []string{"assets", "output", "../assets", "../output", "/Users/gemini/Projects/Own/OPC/assets", "/Users/gemini/Projects/Own/OPC/output", "/mnt/data/opc/assets", "/mnt/data/opc/output"} {
		addRoot(rel)
	}
	return roots
}

func isPathInsideAllowedRoots(candidatePath string, roots []string) bool {
	absTarget, err := filepath.Abs(filepath.Clean(candidatePath))
	if err != nil {
		return false
	}
	realTarget, err := filepath.EvalSymlinks(absTarget)
	if err != nil {
		return false
	}
	for _, root := range roots {
		rel, rErr := filepath.Rel(root, realTarget)
		if rErr != nil {
			continue
		}
		if rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel) {
			return true
		}
	}
	return false
}

func readReplicaLocalImageFile(d *common.Deps, imgPath string) (srvor.FilePart, bool) {
	rawPath := strings.TrimSpace(imgPath)
	if rawPath == "" {
		return srvor.FilePart{}, false
	}
	roots := allowedReplicaLocalRoots(d)
	cands := make([]string, 0, 8)
	if filepath.IsAbs(rawPath) {
		clean := filepath.Clean(rawPath)
		if !isPathInsideAllowedRoots(clean, roots) {
			return srvor.FilePart{}, false
		}
		cands = append(cands, clean)
	} else {
		trimmed := strings.TrimPrefix(filepath.Clean(rawPath), "/")
		if strings.HasPrefix(trimmed, "..") || filepath.IsAbs(trimmed) {
			return srvor.FilePart{}, false
		}
		if d != nil && d.Storage != nil {
			if abs, err := d.Storage.SafePath(trimmed); err == nil {
				cands = append(cands, abs)
			}
		}
		if strings.HasPrefix(trimmed, "assets/") {
			cands = append(cands, resolveAssetFilePath(d, strings.TrimPrefix(trimmed, "assets/")))
		}
		if d != nil && d.Config != nil && d.Config.AssetsDir != "" {
			cands = append(cands, filepath.Join(filepath.Dir(d.Config.AssetsDir), trimmed), filepath.Join(d.Config.AssetsDir, trimmed))
		}
		cands = append(cands, trimmed, filepath.Join("..", trimmed), filepath.Join("/Users/gemini/Projects/Own/OPC", trimmed), filepath.Join("/mnt/data/opc", trimmed))
	}
	for _, p := range cands {
		if !isPathInsideAllowedRoots(p, roots) {
			continue
		}
		if raw, err := os.ReadFile(p); err == nil && len(raw) > 0 {
			return srvor.FilePart{Filename: filepath.Base(p), Data: raw}, true
		}
	}
	return srvor.FilePart{}, false
}

func buildReplicaCharacterLineageParams(ctx context.Context, d *common.Deps, workspaceID, rawCharKey string, extraMeta map[string]any) (string, map[string]any) {
	meta := make(map[string]any, len(extraMeta)+4)
	for k, v := range extraMeta {
		meta[k] = v
	}
	key := strings.TrimSpace(rawCharKey)
	if key == "" {
		return "", meta
	}
	parentID := key
	if detail, ok := resolveReplicaCharDetail(ctx, d, workspaceID, key); ok {
		if detail.CharID != "" {
			parentID = detail.CharID
		}
		if detail.SourceKind != "" {
			meta["character_source_kind"] = detail.SourceKind
		}
		if detail.AssetID != "" && detail.AssetID != parentID {
			meta["resolved_asset_id"] = detail.AssetID
		}
	}
	if len(parentID) > 64 {
		n := 0
		for _, r := range parentID {
			rl := len(string(r))
			if n+rl > 64 {
				break
			}
			n += rl
		}
		parentID = parentID[:n]
	}
	meta["character_id"] = parentID
	if parentID != key {
		meta["raw_character_ref"] = key
	}
	return parentID, meta
}

func recordReplicaCharacterLineage(ctx context.Context, d *common.Deps, workspaceID, taskID, childAssetID, edgeType, rawCharKey string, extraMeta map[string]any) {
	parentID, meta := buildReplicaCharacterLineageParams(ctx, d, workspaceID, rawCharKey, extraMeta)
	if parentID == "" {
		return
	}
	recordAssetLineageEdge(ctx, d, workspaceID, parentID, childAssetID, edgeType, taskID, meta)
}
