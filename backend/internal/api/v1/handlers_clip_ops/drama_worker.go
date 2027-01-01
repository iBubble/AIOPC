package handlers_clip_ops

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/media"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/srvor"
)

func acquireDramaURLVideo(ctx context.Context, d *common.Deps, workspaceID, userID, projID, srcURL string) (string, string, map[string]any, func(), error) {
	if _, err := validateSafePublicURL(ctx, srcURL); err != nil {
		return "", "", nil, nil, err
	}
	rel := filepath.Join("assets", workspaceID, "drama_source", fmt.Sprintf("drama_%s.mp4", projID))
	dstAbs := filepath.Join(os.TempDir(), fmt.Sprintf("opc_drama_%s.mp4", projID))
	cleanup := func() { _ = os.Remove(dstAbs) }
	if d != nil && d.Storage != nil {
		if safeAbs, sErr := d.Storage.SafePath(rel); sErr == nil {
			dstAbs = safeAbs
			cleanup = func() {}
		}
	}
	_ = os.MkdirAll(filepath.Dir(dstAbs), 0o755)
	var dlMeta map[string]any
	if d != nil && d.Media != nil {
		res, dlErr := d.Media.DownloadVideoURL(ctx, media.VideoDownloadURLRequest{
			URL: srcURL, OutputPath: dstAbs, OutputDir: filepath.Dir(dstAbs),
			MaxDurationSec: 3600, MaxSizeMB: 500, TimeoutSec: 180, FormatPreference: "mp4_best",
		})
		if dlErr == nil {
			dlMeta = res
			if p := defaultClipStr(strFromAny(res["output_path"]), strFromAny(res["file_path"])); p != "" {
				dstAbs = p
			}
		} else if !strings.Contains(dlErr.Error(), "返回错误 404") {
			return "", "", nil, nil, dlErr
		} else if _, fbErr := downloadURLToTemp(ctx, srcURL, dstAbs); fbErr != nil {
			return "", "", nil, nil, fbErr
		}
	} else if _, fbErr := downloadURLToTemp(ctx, srcURL, dstAbs); fbErr != nil {
		return "", "", nil, nil, fbErr
	}
	st, stErr := os.Stat(dstAbs)
	if stErr != nil || st.Size() == 0 {
		return "", "", nil, cleanup, fmt.Errorf("未获取到有效短剧视频文件")
	}
	var astID string
	if d != nil && d.Storage != nil {
		if ast, rErr := registerAssetAtPath(ctx, d, workspaceID, userID, "video", "drama_url_import", filepath.Base(dstAbs), "video/mp4", projID, rel, dstAbs, st.Size(), "", map[string]any{
			"source_url": srcURL, "ytdlp": dlMeta,
		}); rErr == nil && ast != nil {
			astID = ast.ID
			if d.DB != nil && d.DB.Pool != nil {
				_, _ = d.DB.Pool.Exec(ctx, `UPDATE drama_projects SET source_asset_id=$2, updated_at=NOW() WHERE id=$1`, projID, astID)
			}
		}
	}
	return dstAbs, astID, dlMeta, cleanup, nil
}

type dramaDecomposeJSON struct {
	Summary          string           `json:"summary"`
	DirectorThinking map[string]any   `json:"director_thinking"`
	CharacterBible   []map[string]any `json:"character_bible"`
	Storyboard       []map[string]any `json:"storyboard"`
}

func executeDramaDecompose(
	d *common.Deps, workspaceID, userID, projID, taskID, title, inputType, srcAssetID, srcURL string,
	targetSegSec int, modelOverride string, allowExternal bool,
) {
	markDramaFailed := func(fCtx context.Context) {
		if d.DB != nil && d.DB.Pool != nil {
			_, _ = d.DB.Pool.Exec(fCtx, `UPDATE drama_projects SET status='failed', updated_at=NOW() WHERE id=$1`, projID)
		}
	}
	defer recoverClipOpsPanic(d, workspaceID, taskID, "短剧导演级拆解", markDramaFailed)
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Minute)
	defer cancel()
	d.Queue.RegisterWorkspaceCancel(workspaceID, taskID, cancel)
	defer d.Queue.UnregisterCancel(taskID)

	fail := func(msg string) {
		fCtx, fCancel := context.WithTimeout(context.Background(), 5*time.Second)
		markDramaFailed(fCtx)
		fCancel()
		failTaskSafe(d, workspaceID, taskID, msg)
	}

	execStart := time.Now()
	if d.DB != nil && d.DB.Pool != nil {
		_, _ = d.DB.Pool.Exec(ctx, `UPDATE drama_projects SET started_at=COALESCE(started_at, $2), status='running', updated_at=NOW() WHERE id=$1`, projID, execStart)
	}
	_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusRunning, 15, 1, 3, "获取短剧视频与元信息", "", "", nil)
	var videoPath string
	var dlMeta map[string]any
	var durSec float64
	var resolution string
	if srcAssetID != "" {
		ast, err := loadAsset(ctx, d, workspaceID, srcAssetID)
		if err != nil || ast.AbsPath == "" {
			fail("无法加载本地短剧视频素材，请确认素材已上传且未被删除")
			return
		}
		videoPath = ast.AbsPath
		durSec = ast.DurationSec
		if ast.Width > 0 && ast.Height > 0 {
			resolution = fmt.Sprintf("%dx%d", ast.Width, ast.Height)
		}
	}
	if videoPath == "" && srcURL != "" {
		dlPath, dlAssetID, meta, cleanup, err := acquireDramaURLVideo(ctx, d, workspaceID, userID, projID, srcURL)
		if cleanup != nil {
			defer cleanup()
		}
		if err != nil {
			fail(err.Error())
			return
		}
		videoPath = dlPath
		dlMeta = meta
		if dlAssetID != "" {
			srcAssetID = dlAssetID
		}
	}
	if videoPath == "" {
		fail("未获取到有效短剧视频文件，请上传本地短剧 MP4 或提供可直连视频文件链接")
		return
	}

	if d.Media != nil {
		probed, err := d.Media.Probe(ctx, videoPath)
		if err != nil {
			fail("无法解析该视频文件（可能不是有效 MP4/MOV 视频流）: " + err.Error())
			return
		}
		if hasVid, ok := probed["has_video"].(bool); ok && !hasVid {
			fail("检测到文件不包含有效视频轨道，请上传有效短剧视频或提供真实视频直链")
			return
		}
		if durSec <= 0 {
			durSec = floatFromAny(probed["duration_sec"])
		}
		if resolution == "" {
			w, h := intFromAny(probed["width"]), intFromAny(probed["height"])
			if w > 0 && h > 0 {
				resolution = fmt.Sprintf("%dx%d", w, h)
			}
		}
	}

	// 步骤 1: 调用 :29196/v1/media/understand（抽帧 + ASR + 视觉理解）
	_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusRunning, 45, 2, 3, "调用多模态理解引擎抽帧与 ASR 语音转写", "", "", nil)
	var understandInfo map[string]any
	if d.SRVOR != nil {
		fVid, err := os.Open(videoPath)
		if err != nil {
			fail("读取短剧视频文件失败: " + err.Error())
			return
		}
		maxFrames := 12
		if durSec > 0 && targetSegSec > 0 {
			if est := int(durSec)/targetSegSec + 2; est > 12 {
				maxFrames = est
			}
		}
		if maxFrames > 24 {
			maxFrames = 24
		}
		u, uErr := d.SRVOR.UnderstandMedia(ctx, srvor.FilePart{Filename: filepath.Base(videoPath), Reader: fVid}, maxFrames, "zh")
		_ = fVid.Close()
		if uErr != nil {
			fail("多模态视频理解失败（拒绝脱离原片瞎编分镜）: " + uErr.Error())
			return
		}
		understandInfo = u
	}

	// 步骤 2: Local-First Qwen3.8-27B 生成完整三模块 JSON，解析失败直接标记 failed 绝不塞假模板
	_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusRunning, 75, 3, 3, "Qwen3.8-27B 深度生成导演思维、三视图圣经与逐镜分镜", "", "", nil)
	parsed, usedModel, engineSrc, llmErr := runDramaDirectorLLMStrictV2(ctx, d, workspaceID, title, srcURL, durSec, targetSegSec, modelOverride, allowExternal, understandInfo)
	if llmErr != nil {
		fail("短剧导演级拆解失败: " + llmErr.Error())
		return
	}
	normalizeDramaDecomposePayload(&parsed, title, targetSegSec)

	if d.DB != nil && d.DB.Pool != nil {
		execEnd := time.Now()
		execDurMs := max(int64(1), execEnd.Sub(execStart).Milliseconds())
		_, _ = d.DB.Pool.Exec(ctx, `
			UPDATE drama_projects
			SET status='completed', director_thinking=$2::jsonb, character_bible=$3::jsonb, storyboard=$4::jsonb,
			    started_at=COALESCE(started_at, $5), finished_at=$6, active_duration_ms=$7, updated_at=NOW()
			WHERE id=$1
		`, projID, marshalJSON(parsed.DirectorThinking, "{}"), marshalJSON(parsed.CharacterBible, "[]"), marshalJSON(parsed.Storyboard, "[]"), execStart, execEnd, execDurMs)

		repID := newID("rep")
		payload := map[string]any{
			"drama_project_id": projID, "source_asset_id": srcAssetID, "title": title,
			"target_segment_sec": targetSegSec, "engine": engineSrc, "model": usedModel,
			"ytdlp_meta": dlMeta, "director_thinking": parsed.DirectorThinking,
			"character_bible": parsed.CharacterBible, "storyboard": parsed.Storyboard,
			"media_understand": stripBase64ForPrompt(understandInfo),
			"generation_started_at": execStart, "generation_finished_at": execEnd, "generation_duration_ms": execDurMs,
		}
		_, _ = d.DB.Pool.Exec(ctx, `
			INSERT INTO history_reports(id, workspace_id, user_id, report_type, ref_id, title, duration_sec, resolution, summary, report_payload)
			VALUES($1,$2,$3,'drama_decompose',$4,$5,$6,$7,$8,$9::jsonb)
		`, repID, workspaceID, userID, projID, title, durSec, resolution, parsed.Summary, marshalJSON(payload, "{}"))
		_ = d.Queue.UpdateProgress(context.Background(), workspaceID, taskID, queue.StatusCompleted, 100, 3, 3, "短剧拆解完成并已自动归档至历史项目", "", srcAssetID, map[string]any{
			"drama_project_id": projID, "source_asset_id": srcAssetID, "history_report_id": repID,
			"shot_count": len(parsed.Storyboard), "engine": engineSrc, "model": usedModel,
		})
		return
	}
	fail("数据库连接不可用")
}

func runDramaDirectorLLM(
	ctx context.Context, d *common.Deps, workspaceID, title, srcURL string,
	durSec float64, targetSegSec int, modelOverride string, understand map[string]any,
) dramaDecomposeJSON {
	out, _ := runDramaDirectorLLMStrict(ctx, d, workspaceID, title, srcURL, durSec, targetSegSec, modelOverride, understand)
	if len(out.Storyboard) > 0 {
		normalizeDramaDecomposePayload(&out, title, targetSegSec)
	}
	return out
}

// isBase64Key 判断 JSON 键名是否明显承载二进制或 base64 图像负载。
func isBase64Key(k string) bool {
	lk := strings.ToLower(strings.TrimSpace(k))
	return strings.Contains(lk, "b64") ||
		strings.Contains(lk, "base64") ||
		strings.Contains(lk, "image_data") ||
		strings.Contains(lk, "data_url") ||
		strings.Contains(lk, "frame_bytes") ||
		strings.Contains(lk, "raw_bytes")
}

// isLikelyBase64String 判断超长字符串是否属于 DataURL 或内联 base64 编码内容。
func isLikelyBase64String(s string) bool {
	trimmed := strings.TrimSpace(s)
	low := strings.ToLower(trimmed)
	if strings.HasPrefix(low, "data:image/") || strings.HasPrefix(low, "data:audio/") || strings.HasPrefix(low, "data:video/") {
		return true
	}
	if len(trimmed) <= 2000 {
		return false
	}
	b64Chars := 0
	nonSpace := 0
	for i := 0; i < len(trimmed); i++ {
		c := trimmed[i]
		if c == '\n' || c == '\r' || c == ' ' || c == '\t' {
			continue
		}
		nonSpace++
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '+' || c == '/' || c == '=' || c == '_' || c == '-' {
			b64Chars++
		}
	}
	return nonSpace > 2000 && float64(b64Chars)/float64(nonSpace) >= 0.94
}

// stripBase64ForPrompt 递归剥离多模态理解响应中的大尺寸 base64 图像字段，仅保留时间戳、帧号、ASR 转写、场景摘要等纯结构化文本。
func stripBase64ForPrompt(v any) any {
	switch val := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(val))
		for k, sub := range val {
			if isBase64Key(k) {
				continue
			}
			cleaned := stripBase64ForPrompt(sub)
			if cleaned == nil {
				continue
			}
			out[k] = cleaned
		}
		return out
	case []any:
		out := make([]any, 0, len(val))
		for _, item := range val {
			cleaned := stripBase64ForPrompt(item)
			if cleaned == nil {
				continue
			}
			out = append(out, cleaned)
		}
		return out
	case string:
		if isLikelyBase64String(val) {
			return nil
		}
		if len(val) > 4000 {
			return truncateUTF8Bytes(val, 4000) + "..."
		}
		return val
	default:
		return v
	}
}

func truncateUTF8Bytes(s string, maxBytes int) string {
	if len(s) <= maxBytes || maxBytes <= 0 {
		return s
	}
	end := maxBytes
	for end > 0 && (s[end]&0xC0) == 0x80 {
		end--
	}
	return s[:end]
}

// serializeUnderstandForPrompt 将清洗后的多模态理解结果序列化并严控总长度 <= maxBytes，杜绝撑爆大模型上下文。
func serializeUnderstandForPrompt(understand map[string]any, maxBytes int) string {
	if maxBytes <= 0 {
		maxBytes = 16000
	}
	cleaned := stripBase64ForPrompt(understand)
	raw := marshalJSON(cleaned, "{}")
	if len(raw) <= maxBytes {
		return raw
	}
	const suffix = "...(truncated)"
	limit := maxBytes - len(suffix)
	if limit < 64 {
		limit = maxBytes
	}
	return truncateUTF8Bytes(raw, limit) + suffix
}

// runDramaDirectorLLMStrict 严格调用大模型生成导演级三模块 JSON；上游失败或分镜为空时明确返错，严禁瞎编万能假模板！
func runDramaDirectorLLMStrict(
	ctx context.Context, d *common.Deps, workspaceID, title, srcURL string,
	durSec float64, targetSegSec int, modelOverride string, understand map[string]any,
) (dramaDecomposeJSON, error) {
	out, _, _, err := runDramaDirectorLLMStrictV2(ctx, d, workspaceID, title, srcURL, durSec, targetSegSec, modelOverride, false, understand)
	return out, err
}

func runDramaDirectorLLMStrictV2(
	ctx context.Context, d *common.Deps, workspaceID, title, srcURL string,
	durSec float64, targetSegSec int, modelOverride string, allowExternal bool, understand map[string]any,
) (dramaDecomposeJSON, string, string, error) {
	understandJSON := serializeUnderstandForPrompt(understand, 16000)
	sysPrompt := "你是顶级短剧总导演与分镜架构师。请严格基于真实视频多模态理解结果输出纯 JSON 对象，绝不夹杂解释文字。"
	userPrompt := fmt.Sprintf(
		"短剧标题：%s\n视频时长：%.1f 秒\n单段目标时长：%d 秒\n视频来源：%s\n多模态抽帧与 ASR 理解结果：\n%s\n\n"+
			"导演专业要求：action 须细化眼/眉/唇/呼吸/手势微表情与情绪转折节拍；camera_move 使用标准电影运镜术语（推/拉/摇/移/跟/俯仰/环绕/主观POV）；h3_prompt 遵循真人感动作因果与人物五官/手部防失真约束。\n\n"+
			"请严格输出以下 JSON 结构：\n"+
			"{\"summary\":\"一句话剧情与复刻价值概述\","+
			"\"director_thinking\":{\"core_conflict\":\"核心冲突\",\"golden_hook\":\"前3秒黄金钩子\",\"narrative_rhythm\":\"叙事节奏\",\"visual_tone\":\"视觉色调\",\"emotion_curve\":[{\"time_sec\":0,\"label\":\"起势\",\"intensity\":50,\"beat\":\"开场\"}],\"pacing_notes\":\"剪辑与节奏要点\"},"+
			"\"character_bible\":[{\"name\":\"角色名\",\"role\":\"主角/配角\",\"overall_prompt\":\"整体造型绘图提示词\",\"costume_props\":\"服装道具\",\"front_view_prompt\":\"正面视图提示词\",\"side_view_prompt\":\"侧面视图提示词\",\"back_view_prompt\":\"背面视图提示词\"}],"+
			"\"storyboard\":[{\"shot_no\":1,\"start_sec\":0,\"end_sec\":10,\"time_range\":\"00:00-00:10\",\"duration_sec\":10,\"shot_size\":\"中景\",\"camera_move\":\"缓推\",\"action\":\"人物表演动作\",\"dialogue\":\"台词\",\"sound\":\"环境音与音效\",\"h3_prompt\":\"可直接送入导演台的英文+中文视频生成提示词\"}]}",
		title, durSec, targetSegSec, srcURL, understandJSON,
	)
	model := strings.TrimSpace(modelOverride)
	if model == "" {
		model = "qwen3.8-27b"
	}
	raw, usedModel, engineSrc, err := runLLMChatLocalFirst(ctx, d, workspaceID, "director_m4", model, allowExternal, []srvor.ChatMessage{
		{Role: "system", Content: sysPrompt},
		{Role: "user", Content: userPrompt},
	}, 0.4, 4096)
	if err != nil {
		return dramaDecomposeJSON{}, "", "", fmt.Errorf("大模型导演拆解调用失败: %w", err)
	}
	var out dramaDecomposeJSON
	if err := json.Unmarshal([]byte(extractJSONBlock(raw)), &out); err != nil {
		return dramaDecomposeJSON{}, usedModel, engineSrc, fmt.Errorf("大模型返回非合法分镜 JSON: %w", err)
	}
	if len(out.Storyboard) == 0 {
		return dramaDecomposeJSON{}, usedModel, engineSrc, fmt.Errorf("大模型未能从视频内容中拆解出有效分镜条目")
	}
	return out, usedModel, engineSrc, nil
}

// normalizeDramaDecomposePayload 统一 19 短剧拆解与 17 历史项目自动归档的全部核心与兼容字段，确保 100% 字段一致。
func normalizeDramaDecomposePayload(out *dramaDecomposeJSON, title string, targetSegSec int) {
	if out.DirectorThinking == nil {
		out.DirectorThinking = map[string]any{}
	}
	dt := out.DirectorThinking
	hook := defaultClipStr(strFromAny(dt["golden_hook"]), strFromAny(dt["golden_hook_3s"]))
	rhythm := defaultClipStr(strFromAny(dt["narrative_rhythm"]), strFromAny(dt["pacing_notes"]))
	dt["golden_hook"], dt["golden_hook_3s"] = hook, hook
	dt["narrative_rhythm"], dt["pacing_notes"] = rhythm, rhythm
	if strFromAny(dt["visual_tone"]) == "" {
		dt["visual_tone"] = "高对比叙事电影质感"
	}
	for i := range out.CharacterBible {
		c := out.CharacterBible[i]
		if strFromAny(c["id"]) == "" {
			c["id"] = fmt.Sprintf("char_%d", i+1)
		}
		overall := defaultClipStr(strFromAny(c["overall_prompt"]), strFromAny(c["appearance"]))
		front := defaultClipStr(strFromAny(c["front_view_prompt"]), strFromAny(c["front_prompt"]))
		side := defaultClipStr(strFromAny(c["side_view_prompt"]), strFromAny(c["side_prompt"]))
		back := defaultClipStr(strFromAny(c["back_view_prompt"]), strFromAny(c["back_prompt"]))
		c["overall_prompt"], c["appearance"] = overall, overall
		c["front_view_prompt"], c["front_prompt"] = front, front
		c["side_view_prompt"], c["side_prompt"] = side, side
		c["back_view_prompt"], c["back_prompt"] = back, back
		out.CharacterBible[i] = c
	}
	cursor := 0
	for i := range out.Storyboard {
		s := out.Storyboard[i]
		if intFromAny(s["shot_no"]) <= 0 {
			s["shot_no"] = i + 1
		}
		dur := intFromAny(s["duration_sec"])
		if dur <= 0 && targetSegSec > 0 {
			dur = targetSegSec
			s["duration_sec"] = dur
		}
		if s["start_sec"] == nil {
			s["start_sec"] = cursor
		}
		if s["end_sec"] == nil {
			s["end_sec"] = cursor + dur
		}
		cursor += dur
		cam := defaultClipStr(strFromAny(s["camera_move"]), defaultClipStr(strFromAny(s["camera_movement"]), strFromAny(s["camera"])))
		act := defaultClipStr(strFromAny(s["action"]), defaultClipStr(strFromAny(s["visual_desc"]), strFromAny(s["visual"])))
		prm := defaultClipStr(strFromAny(s["h3_prompt"]), strFromAny(s["prompt_en"]))
		dlg := defaultClipStr(strFromAny(s["dialogue_sfx"]), strings.TrimSpace(strFromAny(s["dialogue"])+" "+strFromAny(s["sound"])))
		s["camera_move"], s["camera_movement"], s["camera"] = cam, cam, cam
		s["action"], s["visual_desc"], s["visual"] = act, act, act
		s["dialogue_sfx"] = dlg
		s["h3_prompt"], s["prompt_en"] = prm, prm
		out.Storyboard[i] = s
	}
	if strings.TrimSpace(out.Summary) == "" {
		out.Summary = fmt.Sprintf("已完成《%s》的导演级拆解，共 %d 镜，单段目标 %d 秒。", title, len(out.Storyboard), targetSegSec)
	}
}
