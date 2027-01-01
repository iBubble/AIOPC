package handlers_clip_ops

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/srvor"
	"github.com/go-chi/chi/v5"
)

func resolveOpsVoiceText(voiceText, subtitleText string, cues []SubtitleCueItem, title string) (string, string) {
	if s := strings.TrimSpace(voiceText); s != "" {
		return s, "voice_text"
	}
	if len(cues) > 0 {
		parts := make([]string, 0, len(cues))
		for _, c := range cues {
			if t := strings.TrimSpace(c.Text); t != "" {
				parts = append(parts, t)
			}
		}
		if len(parts) > 0 {
			return strings.Join(parts, "。"), "subtitles"
		}
	}
	if s := strings.TrimSpace(subtitleText); s != "" {
		return s, "subtitle_text"
	}
	if s := strings.TrimSpace(title); s != "" {
		return s, "title"
	}
	return "", ""
}

func resolveOpsRemoteVoice(ctx context.Context, d *common.Deps, workspaceID, voiceID, dialect string) (string, string) {
	vid := strings.TrimSpace(voiceID)
	effDialect := strings.TrimSpace(dialect)
	if vid != "" && d != nil && d.DB != nil && d.DB.Pool != nil {
		var rid, dbDialect string
		if err := d.DB.Pool.QueryRow(ctx, `
			SELECT COALESCE(remote_voice_id,''), COALESCE(dialect,'')
			FROM voice_profiles
			WHERE id=$1 AND (workspace_id IS NULL OR workspace_id=$2)
		`, vid, workspaceID).Scan(&rid, &dbDialect); err == nil {
			if effDialect == "" {
				effDialect = dbDialect
			}
			if strings.TrimSpace(rid) != "" {
				return strings.TrimSpace(rid), effDialect
			}
		}
	}
	if vid != "" {
		for _, catFile := range []string{"shared_voices.json", "preset_voices.json"} {
			p := resolveAssetFilePath(d, "catalog", catFile)
			if raw, err := os.ReadFile(p); err == nil {
				var wrap struct {
					Items []struct {
						ID                string `json:"id"`
						RemoteVoiceID     string `json:"remote_voice_id"`
						ExternalLearnName string `json:"external_learn_name"`
						Dialect           string `json:"dialect"`
						SamplePath        string `json:"sample_path"`
					} `json:"items"`
				}
				if json.Unmarshal(raw, &wrap) == nil {
					for _, it := range wrap.Items {
						if strings.EqualFold(it.ID, vid) {
							if effDialect == "" {
								effDialect = it.Dialect
							}
							if strings.TrimSpace(it.RemoteVoiceID) != "" {
								return strings.TrimSpace(it.RemoteVoiceID), effDialect
							}
							learnName := "共享外部_" + it.ID
							if strings.TrimSpace(it.ExternalLearnName) != "" {
								learnName = strings.TrimSpace(it.ExternalLearnName)
							}
							if d != nil && d.SRVOR != nil {
								if list, lErr := d.SRVOR.ListVoices(ctx); lErr == nil {
									if voices, ok := list["voices"].([]any); ok {
										for _, v := range voices {
											if m, ok := v.(map[string]any); ok && strings.EqualFold(strFromAny(m["name"]), learnName) {
												if rid := strFromAny(m["id"]); rid != "" {
													return rid, effDialect
												}
											}
										}
									}
								}
								relSample := strings.TrimPrefix(filepath.ToSlash(it.SamplePath), "/")
								var sampleCandidates []string
								if d.Config != nil {
									if strings.HasPrefix(relSample, "output/") && d.Config.OutputDir != "" {
										sampleCandidates = append(sampleCandidates, filepath.Join(d.Config.OutputDir, strings.TrimPrefix(relSample, "output/")))
									}
									if d.Config.AssetsDir != "" {
										sampleCandidates = append(sampleCandidates, filepath.Join(filepath.Dir(d.Config.AssetsDir), filepath.FromSlash(relSample)))
									}
								}
								sampleCandidates = append(sampleCandidates, filepath.FromSlash(relSample), filepath.Join("..", filepath.FromSlash(relSample)))
								for _, abs := range sampleCandidates {
									if b, rErr := os.ReadFile(abs); rErr == nil && len(b) > 0 {
										if learned, lErr := d.SRVOR.LearnVoice(ctx, srvor.FilePart{Filename: filepath.Base(abs), Data: b}, learnName); lErr == nil {
											if vObj, ok := learned["voice"].(map[string]any); ok {
												if rid := strFromAny(vObj["id"]); rid != "" {
													return rid, effDialect
												}
											}
											if rid := strFromAny(learned["id"]); rid != "" {
												return rid, effDialect
											}
										}
										break
									}
								}
							}
						}
					}
				}
			}
		}
		if vid != "auto" && vid != "default" {
			return vid, effDialect
		}
	}
	if d != nil && d.SRVOR != nil {
		if list, err := d.SRVOR.ListVoices(ctx); err == nil {
			if voices, ok := list["voices"].([]any); ok && len(voices) > 0 {
				if first, ok := voices[0].(map[string]any); ok {
					if id := strFromAny(first["id"]); id != "" {
						return id, effDialect
					}
				}
			}
		}
	}
	if effDialect == "" {
		effDialect = "standard"
	}
	return "default", effDialect
}

func synthesizeAndSaveOpsVoice(
	ctx context.Context, d *common.Deps, workspaceID, userID, voiceID, dialect, rate, outFmt, scriptText, textSource string,
) (*assetRecord, string, error) {
	if strings.TrimSpace(scriptText) == "" {
		return nil, "", errors.New("配音文案、字幕与主题均为空，无法生成配音")
	}
	if d == nil || d.SRVOR == nil {
		return nil, "", errors.New("本地 SRVOR 语音引擎未初始化")
	}
	remoteID, effDialect := resolveOpsRemoteVoice(ctx, d, workspaceID, voiceID, dialect)
	if effDialect == "" {
		effDialect = "standard"
	}
	if strings.TrimSpace(rate) == "" {
		rate = "+0%"
	}
	ext := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(outFmt), "."))
	if ext != "wav" && ext != "mp3" && ext != "flac" {
		ext = "mp3"
	}
	res, err := d.SRVOR.TTSClone(ctx, strings.TrimSpace(scriptText), remoteID, effDialect, rate, ext, true, 12)
	if err != nil {
		return nil, remoteID, fmt.Errorf("本地语音合成失败: %w", err)
	}
	if !res.IsBinary || len(res.BinaryData) == 0 {
		return nil, remoteID, errors.New("本地语音引擎未返回有效音频数据")
	}
	mime := "audio/mpeg"
	if ext == "wav" {
		mime = "audio/wav"
	} else if ext == "flac" {
		mime = "audio/flac"
	}
	ast, err := registerAssetFromBytes(
		ctx, d, workspaceID, userID, "audio", "short_ops_voice",
		fmt.Sprintf("ops_voice_%d.%s", time.Now().Unix(), ext), mime, "",
		res.BinaryData, map[string]any{
			"short_ops": true, "voice_id": voiceID, "remote_voice_id": remoteID,
			"dialect": effDialect, "text_source": textSource, "script_text": scriptText,
		},
	)
	if err != nil {
		return nil, remoteID, err
	}
	return ast, remoteID, nil
}

func buildCuesFromPlainSubtitleText(text string, totalDur float64) []SubtitleCueItem {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return nil
	}
	if totalDur <= 0 {
		totalDur = 12.0
	}
	rawLines := strings.FieldsFunc(trimmed, func(r rune) bool {
		return r == '\n' || r == '\r' || r == '。' || r == '！' || r == '？' || r == ';' || r == '；'
	})
	lines := make([]string, 0, len(rawLines))
	for _, l := range rawLines {
		if s := strings.TrimSpace(l); s != "" {
			lines = append(lines, s)
		}
	}
	if len(lines) == 0 {
		return nil
	}
	step := totalDur / float64(len(lines))
	if step < 0.6 {
		step = 0.6
	}
	out := make([]SubtitleCueItem, 0, len(lines))
	for i, l := range lines {
		start := round3(float64(i) * step)
		end := round3(float64(i+1) * step)
		out = append(out, SubtitleCueItem{Index: i + 1, StartSec: start, EndSec: end, Text: l})
	}
	return out
}

// handleOpsGenerateVoice POST /ops/voices/generate：为短视频制作台生成配音并入库，文案留空时自动取字幕或主题。
func handleOpsGenerateVoice(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok {
			return
		}
		if d == nil || d.Storage == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "存储组件未初始化")
			return
		}
		var req struct {
			VoiceID      string            `json:"voice_id"`
			VoiceText    string            `json:"voice_text"`
			Text         string            `json:"text"`
			SubtitleText string            `json:"subtitle_text"`
			Subtitles    []SubtitleCueItem `json:"subtitles"`
			Title        string            `json:"title"`
			Topic        string            `json:"topic"`
			Dialect      string            `json:"dialect"`
			Rate         string            `json:"rate"`
			OutputFormat string            `json:"output_format"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		rawVoiceText := strings.TrimSpace(req.VoiceText)
		if rawVoiceText == "" {
			rawVoiceText = strings.TrimSpace(req.Text)
		}
		topicTitle := strings.TrimSpace(req.Title)
		if topicTitle == "" {
			topicTitle = strings.TrimSpace(req.Topic)
		}
		scriptText, textSource := resolveOpsVoiceText(rawVoiceText, req.SubtitleText, req.Subtitles, topicTitle)
		if scriptText == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "配音文案、字幕与主题均为空，请至少填写一项")
			return
		}
		if !common.PrecheckSyncPoints(w, r, d, claims, "voice_tts", 1) {
			return
		}
		ast, remoteID, err := synthesizeAndSaveOpsVoice(
			r.Context(), d, claims.WorkspaceID, claims.UserID,
			req.VoiceID, req.Dialect, req.Rate, req.OutputFormat, scriptText, textSource,
		)
		if err != nil {
			common.Error(w, http.StatusBadGateway, common.CodeUpstream, err.Error())
			return
		}
		_ = common.CommitSyncPoints(r.Context(), d, claims, "voice_tts", "短视频运营配音合成入库", 1)
		dlURL := assetDownloadURL(ast.ID)
		common.OK(w, map[string]any{
			"asset_id":        ast.ID,
			"id":              ast.ID,
			"filename":        ast.Filename,
			"download_url":    dlURL,
			"preview_url":     dlURL + "?inline=1",
			"script_text":     scriptText,
			"text_source":     textSource,
			"voice_id":        req.VoiceID,
			"remote_voice_id": remoteID,
		})
	}
}

// handleGetLatestOpsVideo GET /ops/videos/latest：返回工作空间内最近完成的模板成片供一键加载。
func handleGetLatestOpsVideo(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		var taskID, assetID, title, filename, mimeType string
		var snapRaw, metaRaw []byte
		var width, height int
		var durSec float64
		var createdAt time.Time

		err := d.DB.Pool.QueryRow(r.Context(), `
			SELECT t.id, a.id, COALESCE(t.title,''), a.filename, a.mime_type,
			       a.width, a.height, a.duration_sec, t.params_snapshot, a.meta, a.created_at
			FROM generation_tasks t
			JOIN media_assets a ON a.id = t.output_asset_id AND a.workspace_id = t.workspace_id AND a.deleted_at IS NULL
			WHERE t.workspace_id=$1
			  AND t.module='clip'
			  AND t.sub_mode IN ('short_ops_render', 'talking_render')
			  AND t.status='completed'
			  AND COALESCE(t.output_asset_id,'') <> ''
			ORDER BY t.updated_at DESC
			LIMIT 1
		`, claims.WorkspaceID).Scan(
			&taskID, &assetID, &title, &filename, &mimeType,
			&width, &height, &durSec, &snapRaw, &metaRaw, &createdAt,
		)
		if err != nil {
			err = d.DB.Pool.QueryRow(r.Context(), `
				SELECT id, filename, mime_type, width, height, duration_sec, meta, created_at
				FROM media_assets
				WHERE workspace_id=$1 AND asset_type='video' AND source_tag='clip_output' AND deleted_at IS NULL
				  AND (meta->>'short_ops' = 'true' OR meta ? 'template_id')
				ORDER BY created_at DESC
				LIMIT 1
			`, claims.WorkspaceID).Scan(&assetID, &filename, &mimeType, &width, &height, &durSec, &metaRaw, &createdAt)
		}
		if err != nil || assetID == "" {
			common.OK(w, map[string]any{"found": false, "item": nil})
			return
		}
		snap := unmarshalJSONOr(snapRaw, map[string]any{})
		meta := unmarshalJSONOr(metaRaw, map[string]any{})
		tplID := strFromAny(meta["template_id"])
		if tplID == "" {
			tplID = strFromAny(snap["template_id"])
		}
		mixMode := strFromAny(meta["audio_mix_mode"])
		if mixMode == "" {
			mixMode = strFromAny(snap["audio_mix_mode"])
		}
		if width <= 0 {
			width = 1080
		}
		if height <= 0 {
			height = 1920
		}
		dlURL := assetDownloadURL(assetID)
		item := map[string]any{
			"task_id":        taskID,
			"asset_id":       assetID,
			"filename":       filename,
			"title":          strings.TrimPrefix(title, "短视频 9:16 模板合成: "),
			"template_id":    tplID,
			"audio_mix_mode": mixMode,
			"width":          width,
			"height":         height,
			"duration_sec":   durSec,
			"mime_type":      mimeType,
			"download_url":   dlURL,
			"preview_url":    dlURL + "?inline=1",
			"created_at":     createdAt,
		}
		resp := make(map[string]any, len(item)+2)
		for k, v := range item {
			resp[k] = v
		}
		resp["found"] = true
		resp["item"] = item
		common.OK(w, resp)
	}
}

func buildOpsRenderMediaRequest(
	title, templateID, outAbs, srcAssetType, srcAbs, voicePath, audioMixMode string,
	durationSec float64, width, height int, cues []SubtitleCueItem,
) map[string]any {
	if width <= 0 || height <= 0 {
		width, height = 1080, 1920
	}
	preset := resolveShortOpsPreset(templateID)
	safeCues := sanitizeSubtitleCues(cues)
	mwReq := map[string]any{
		"template_id": preset,
		"output_path": outAbs,
		"width":       width,
		"height":      height,
		"fps":         30.0,
		"enable_rmbg": preset == "glass_star_orbit" || preset == "beauty_fast",
		"config":      map[string]any{"hero_title": title, "topic": title, "subtitles": safeCues},
	}
	if srcAssetType == "image" {
		mwReq["image_path"] = srcAbs
	} else {
		mwReq["video_path"] = srcAbs
	}
	if voicePath != "" && audioMixMode == "replace_original" {
		mwReq["audio_path"] = voicePath
	}
	if durationSec > 0 {
		mwReq["duration_sec"] = durationSec
	}
	return mwReq
}

type opsRenderVideoReq struct {
	SourceAssetID string            `json:"source_asset_id"`
	VoiceAssetID  string            `json:"voice_asset_id"`
	DubAssetID    string            `json:"dub_asset_id"`
	AudioAssetID  string            `json:"audio_asset_id"`
	VoiceID       string            `json:"voice_id"`
	VoiceText     string            `json:"voice_text"`
	Dialect       string            `json:"dialect"`
	AutoVoiceover bool              `json:"auto_voiceover"`
	TemplateID    string            `json:"template_id"`
	Title         string            `json:"title"`
	AudioMixMode  string            `json:"audio_mix_mode"` // keep_original | duck_original | replace_original
	Subtitles     []SubtitleCueItem `json:"subtitles"`
	SubtitleText  string            `json:"subtitle_text"`
	BurnSubtitles *bool             `json:"burn_subtitles"`
	AutoSubtitles bool              `json:"auto_subtitles"`
	DurationSec   float64           `json:"duration_sec"`
	Width         int               `json:"width"`
	Height        int               `json:"height"`
}

func handleOpsRenderVideo(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		var req opsRenderVideoReq
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		if req.SourceAssetID == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "必须提供主素材 source_asset_id")
			return
		}
		if len([]rune(req.Title)) > 500 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "短视频标题不能超过 500 字")
			return
		}
		if req.AudioMixMode == "" {
			req.AudioMixMode = "duck_original"
		}
		voiceAssetID := strings.TrimSpace(req.VoiceAssetID)
		if voiceAssetID == "" {
			voiceAssetID = strings.TrimSpace(req.DubAssetID)
		}
		if voiceAssetID == "" {
			voiceAssetID = strings.TrimSpace(req.AudioAssetID)
		}
		if req.AudioMixMode == "keep_original" {
			voiceAssetID = ""
		}
		req.VoiceAssetID = voiceAssetID
		burnSubs := req.BurnSubtitles == nil || *req.BurnSubtitles
		if req.TemplateID == "" {
			req.TemplateID = "ops_knowledge_blue"
		}
		width, height := req.Width, req.Height
		if width <= 0 || height <= 0 {
			width, height = 1080, 1920
		}
		task, err := d.Queue.Create(r.Context(), &queue.Task{
			WorkspaceID: claims.WorkspaceID, UserID: claims.UserID,
			Module: "clip", SubMode: "short_ops_render", Engine: "media_worker",
			PricingKey: "short_ops_render", PricingQuantity: 1,
			Title: "短视频 9:16 模板合成: " + req.Title, Stage: "准备素材与音频混音策略",
			ParamsSnapshot: map[string]any{
				"source_asset_id": req.SourceAssetID, "voice_asset_id": req.VoiceAssetID,
				"voice_id": req.VoiceID, "voice_text": req.VoiceText, "dialect": req.Dialect,
				"auto_voiceover": req.AutoVoiceover, "template_id": req.TemplateID,
				"title": req.Title, "audio_mix_mode": req.AudioMixMode,
				"duration_sec": req.DurationSec, "width": width, "height": height,
				"burn_subtitles": burnSubs, "auto_subtitles": req.AutoSubtitles,
				"subtitle_text": req.SubtitleText, "subtitles": req.Subtitles,
			},
		})
		if err != nil {
			common.WriteTaskCreateError(w, err)
			return
		}
		req.Width, req.Height = width, height
		go executeOpsRenderVideo(d, claims.WorkspaceID, claims.UserID, task.ID, req)
		common.OK(w, map[string]any{
			"task_id": task.ID, "template_id": req.TemplateID, "audio_mix_mode": req.AudioMixMode,
			"voice_asset_id": req.VoiceAssetID, "burn_subtitles": burnSubs, "width": width, "height": height,
		})
	}
}

func executeOpsRenderVideo(d *common.Deps, workspaceID, userID, taskID string, req opsRenderVideoReq) {
	defer recoverClipOpsPanic(d, workspaceID, taskID, "短视频9:16渲染", nil)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	d.Queue.RegisterWorkspaceCancel(workspaceID, taskID, cancel)
	defer d.Queue.UnregisterCancel(taskID)

	burnSubs := req.BurnSubtitles == nil || *req.BurnSubtitles
	width, height := req.Width, req.Height
	if width <= 0 || height <= 0 {
		width, height = 1080, 1920
	}
	if req.TemplateID == "" {
		req.TemplateID = "ops_knowledge_blue"
	}
	if req.AudioMixMode == "" {
		req.AudioMixMode = "duck_original"
	}
	src, err := loadAsset(ctx, d, workspaceID, req.SourceAssetID)
	if err != nil {
		failTaskSafe(d, workspaceID, taskID, err.Error())
		return
	}
	var voicePath, generatedVoiceAssetID, voiceScriptSource string
	effVoiceAssetID := req.VoiceAssetID
	if effVoiceAssetID != "" {
		if va, err := loadAsset(ctx, d, workspaceID, effVoiceAssetID); err == nil {
			voicePath = va.AbsPath
		}
	}
	cues := sanitizeSubtitleCues(req.Subtitles)
	if burnSubs {
		if len(cues) == 0 && strings.TrimSpace(req.SubtitleText) != "" {
			dur := req.DurationSec
			if dur <= 0 {
				dur = src.DurationSec
			}
			cues = buildCuesFromPlainSubtitleText(req.SubtitleText, dur)
		}
		if len(cues) == 0 && (req.AutoSubtitles || req.BurnSubtitles != nil) && d.SRVOR != nil {
			subSrc := src.AbsPath
			if voicePath != "" {
				subSrc = voicePath
			}
			if raw, err := os.ReadFile(subSrc); err == nil {
				if ext, err := d.SRVOR.ExtractSubtitles(ctx, srvor.FilePart{Filename: filepath.Base(subSrc), Data: raw}, "zh", req.Title, true); err == nil {
					cues = sanitizeSubtitleCues(extractCuesFromMap(ext))
				}
			}
		}
	} else {
		cues = []SubtitleCueItem{}
	}
	if voicePath == "" && req.AudioMixMode != "keep_original" && (req.AutoVoiceover || strings.TrimSpace(req.VoiceID) != "" || strings.TrimSpace(req.VoiceText) != "") {
		if scriptText, textSrc := resolveOpsVoiceText(req.VoiceText, req.SubtitleText, cues, req.Title); scriptText != "" {
			if vAst, _, vErr := synthesizeAndSaveOpsVoice(ctx, d, workspaceID, userID, req.VoiceID, req.Dialect, "+0%", "mp3", scriptText, textSrc); vErr == nil && vAst != nil {
				effVoiceAssetID = vAst.ID
				generatedVoiceAssetID = vAst.ID
				voiceScriptSource = textSrc
				voicePath = vAst.AbsPath
			}
		}
	}

	outRel := filepath.Join("assets", workspaceID, "clip_output", fmt.Sprintf("ops_%s.mp4", taskID))
	outAbs, _ := d.Storage.SafePath(outRel)
	_ = os.MkdirAll(filepath.Dir(outAbs), 0o755)
	safeCues := sanitizeSubtitleCues(cues)
	mwReq := buildOpsRenderMediaRequest(
		req.Title, req.TemplateID, outAbs, src.AssetType, src.AbsPath,
		voicePath, req.AudioMixMode, req.DurationSec, width, height, safeCues,
	)
	_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusRunning, 40, 1, 2, "调用 Media Worker 合成 9:16 竖屏成片", "", "", nil)
	if _, err := d.Media.RenderTemplate(ctx, mwReq); err != nil {
		failTaskSafe(d, workspaceID, taskID, err.Error())
		return
	}
	voiceApplied := voicePath != "" && req.AudioMixMode == "replace_original"
	if voicePath != "" && (req.AudioMixMode == "duck_original" || req.AudioMixMode == "keep_original") && d.SRVOR != nil {
		ambient := 0.2
		if req.AudioMixMode == "keep_original" {
			ambient = 0.85
		}
		_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusRunning, 75, 2, 2, "执行配音与原声混音", "", "", nil)
		if vRaw, err1 := os.ReadFile(outAbs); err1 == nil {
			if aRaw, err2 := os.ReadFile(voicePath); err2 == nil {
				if mixed, err3 := d.SRVOR.ReplaceAudio(ctx, srvor.FilePart{Filename: "rendered.mp4", Data: vRaw}, srvor.FilePart{Filename: filepath.Base(voicePath), Data: aRaw}, ambient); err3 == nil && mixed.IsBinary && len(mixed.BinaryData) > 0 {
					_ = os.WriteFile(outAbs, mixed.BinaryData, 0o644)
					voiceApplied = true
				}
			}
		}
	}
	ast, err := registerAssetAtPath(ctx, d, workspaceID, userID, "video", "clip_output", filepath.Base(outAbs), "video/mp4", "", outRel, outAbs, 0, "", map[string]any{
		"template_id": req.TemplateID, "audio_mix_mode": req.AudioMixMode, "voice_asset_id": effVoiceAssetID,
		"generated_voice_asset_id": generatedVoiceAssetID, "voice_script_source": voiceScriptSource,
		"voice_applied": voiceApplied, "burn_subtitles": burnSubs, "subtitle_count": len(safeCues),
		"width": width, "height": height, "short_ops": true,
	})
	if err != nil {
		failTaskSafe(d, workspaceID, taskID, err.Error())
		return
	}
	outURL := assetDownloadURL(ast.ID)
	_ = d.Queue.UpdateProgress(context.Background(), workspaceID, taskID, queue.StatusCompleted, 100, 2, 2, "竖屏短视频合成完成", "", ast.ID, map[string]any{
		"output_asset_id": ast.ID, "output_url": outURL, "video_url": outURL,
		"voice_asset_id": effVoiceAssetID, "generated_voice_asset_id": generatedVoiceAssetID,
		"voice_script_source": voiceScriptSource, "voice_applied": voiceApplied,
		"width": width, "height": height, "burn_subtitles": burnSubs, "subtitle_count": len(safeCues),
	})
}

func handleListOpsPublishTasks(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		page, size := common.ParsePagination(r)
		offset := (page - 1) * size
		var total int64
		_ = d.DB.Pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM publish_tasks WHERE workspace_id=$1`, claims.WorkspaceID).Scan(&total)
		rows, err := d.DB.Pool.Query(r.Context(), `
			SELECT p.id, COALESCE(p.account_id,''), COALESCE(sa.account_name,''), p.platform, p.title, p.tags,
			       COALESCE(p.source_asset_id,''), COALESCE(p.rendered_asset_id,''), p.template_id,
			       p.audio_mix_mode, p.schedule_at, p.status, p.remote_item_id, p.error_message, p.meta, p.created_at
			FROM publish_tasks p
			LEFT JOIN social_accounts sa ON sa.id = p.account_id AND sa.workspace_id = p.workspace_id
			WHERE p.workspace_id=$1 ORDER BY p.created_at DESC LIMIT $2 OFFSET $3
		`, claims.WorkspaceID, size, offset)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询发布任务失败")
			return
		}
		defer rows.Close()
		items := make([]map[string]any, 0)
		for rows.Next() {
			var id, accID, accName, plat, title, srcID, renID, tplID, mix, status, remoteID, errMsg string
			var tagsRaw, metaRaw []byte
			var schedAt *time.Time
			var createdAt time.Time
			if rows.Scan(&id, &accID, &accName, &plat, &title, &tagsRaw, &srcID, &renID, &tplID, &mix, &schedAt, &status, &remoteID, &errMsg, &metaRaw, &createdAt) == nil {
				metaMap := unmarshalJSONOr(metaRaw, map[string]any{})
				pkgID := strFromAny(metaMap["package_asset_id"])
				if pkgID == "" {
					pkgID = strFromAny(metaMap["manual_package_asset_id"])
				}
				pkgURL := strFromAny(metaMap["package_download_url"])
				if pkgURL == "" {
					pkgURL = strFromAny(metaMap["manual_package_download_url"])
				}
				if pkgURL == "" && pkgID != "" {
					pkgURL = "/api/v1/assets/" + pkgID + "/download"
				}
				items = append(items, map[string]any{
					"id": id, "account_id": accID, "account_name": accName, "platform": plat, "title": title,
					"tags": unmarshalJSONOr(tagsRaw, []string{}), "source_asset_id": srcID, "rendered_asset_id": renID,
					"template_id": tplID, "audio_mix_mode": mix, "schedule_at": schedAt, "status": status,
					"remote_item_id": remoteID, "error_message": errMsg,
					"source_content_sha256": strFromAny(metaMap["source_content_sha256"]),
					"package_asset_id":      pkgID, "package_download_url": pkgURL,
					"meta": metaMap, "created_at": createdAt,
				})
			}
		}
		common.OK(w, common.PageData{Items: items, Total: total, Page: page, PageSize: size})
	}
}

func validateDouyinAccountForPublish(ctx context.Context, d *common.Deps, workspaceID, accountID string) (int, string) {
	var plat, status, authStatus, oauthScope string
	var scopesRaw []byte
	err := d.DB.Pool.QueryRow(ctx, `
		SELECT platform, COALESCE(status,''), COALESCE(auth_status,''), COALESCE(oauth_scope,''), scopes
		FROM social_accounts WHERE id=$1 AND workspace_id=$2
	`, accountID, workspaceID).Scan(&plat, &status, &authStatus, &oauthScope, &scopesRaw)
	if err != nil {
		return http.StatusNotFound, "指定的发布账号不存在"
	}
	if !strings.EqualFold(plat, "douyin") {
		return 0, ""
	}
	if status == "reauthorization_required" || authStatus == "reauthorization_required" {
		return http.StatusConflict, "抖音账号授权已失效（reauthorization_required），请重新扫码授权"
	}
	if status == "pending_auth" || authStatus == "pending_auth" {
		return http.StatusConflict, "请先完成抖音账号官方扫码登录与发布授权"
	}
	scopes := unmarshalJSONOr(scopesRaw, []string{})
	if (oauthScope != "" || len(scopes) > 0) && !hasDouyinScope(scopes, oauthScope, douyinScopeVideoCreateBind) {
		return http.StatusForbidden, "该抖音账号尚未获得 video.create.bind 发布能力授权，请先在账号矩阵升级发布权限"
	}
	if err := checkDouyinDailyPublishLimit(ctx, d, workspaceID, accountID, ""); err != nil {
		return http.StatusTooManyRequests, err.Error()
	}
	return 0, ""
}

func handleCreateOpsPublishTask(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		var req struct {
			AccountID       string   `json:"account_id"`
			AccountIDs      []string `json:"account_ids"`
			Platform        string   `json:"platform"` // douyin | wechat_channels
			Title           string   `json:"title"`
			Tags            []string `json:"tags"`
			SourceAssetID   string   `json:"source_asset_id"`
			RenderedAssetID string   `json:"rendered_asset_id"`
			TemplateID      string   `json:"template_id"`
			AudioMixMode    string   `json:"audio_mix_mode"`
			ScheduleAt      string   `json:"schedule_at"` // RFC3339 可选
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		if len([]rune(req.Title)) > 500 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "发布文案不能超过 500 字")
			return
		}
		seenAcc := map[string]bool{}
		var accList []string
		for _, id := range append([]string{req.AccountID}, req.AccountIDs...) {
			if s := strings.TrimSpace(id); s != "" && !seenAcc[s] {
				seenAcc[s] = true
				accList = append(accList, s)
			}
		}
		if len(accList) > 1 {
			douyinCnt := 0
			for _, id := range accList {
				var p string
				if d.DB.Pool.QueryRow(r.Context(), `SELECT platform FROM social_accounts WHERE id=$1 AND workspace_id=$2`, id, claims.WorkspaceID).Scan(&p) == nil && strings.EqualFold(p, "douyin") {
					douyinCnt++
				}
			}
			if douyinCnt > 1 {
				common.Error(w, http.StatusConflict, http.StatusConflict, "抖音规范禁止将同一视频同时跨多个账号发布，请为每个账号生成差异化版本后分别发布")
				return
			}
		}
		if req.AccountID == "" && len(accList) > 0 {
			req.AccountID = accList[0]
		}
		plat := strings.ToLower(strings.TrimSpace(req.Platform))
		if plat == "" {
			plat = "douyin"
		}
		var schedPtr *time.Time
		status := "queued"
		if strings.TrimSpace(req.ScheduleAt) != "" {
			t, err := time.Parse(time.RFC3339, strings.TrimSpace(req.ScheduleAt))
			if err != nil {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "定时发布时间 schedule_at 须为 RFC3339 格式")
				return
			}
			schedPtr = &t
			status = "scheduled"
		}

		vidID := strings.TrimSpace(req.RenderedAssetID)
		if vidID == "" {
			vidID = strings.TrimSpace(req.SourceAssetID)
		}
		meta := map[string]any{}
		var sourceSHA string
		if strings.EqualFold(plat, "douyin") && req.AccountID != "" {
			if code, msg := validateDouyinAccountForPublish(r.Context(), d, claims.WorkspaceID, req.AccountID); code != 0 {
				common.Error(w, code, code, msg)
				return
			}
			if vidID != "" {
				_, actualSHA, _, vErr := validateAndHashDouyinVideo(r.Context(), d, claims.WorkspaceID, vidID, "")
				if vErr != nil {
					common.Error(w, http.StatusBadRequest, common.CodeBadRequest, vErr.Error())
					return
				}
				var prevAcc string
				if qErr := d.DB.Pool.QueryRow(r.Context(), `
					SELECT account_id FROM social_publish_ledger
					WHERE workspace_id=$1 AND platform='douyin' AND content_sha256=$2 AND account_id <> $3
					ORDER BY created_at DESC LIMIT 1
				`, claims.WorkspaceID, actualSHA, req.AccountID).Scan(&prevAcc); qErr == nil && prevAcc != "" {
					common.Error(w, http.StatusConflict, http.StatusConflict, fmt.Sprintf("防搬运校验拦截：同视频内容已在工作空间内由另一抖音账号（%s）发布，请先生成差异化版本", prevAcc))
					return
				}
				sourceSHA = actualSHA
				meta["source_content_sha256"] = actualSHA
			}
		}

		taskID := newID("pub")
		if plat == "wechat_channels" {
			status = "ready_to_publish"
			if pkgAsset, err := buildStandardPublishPackageZIP(r.Context(), d, claims.WorkspaceID, claims.UserID, taskID, plat, req.Title, req.Tags, vidID); err == nil && pkgAsset != nil {
				meta["package_asset_id"] = pkgAsset.ID
				meta["package_download_url"] = "/api/v1/assets/" + pkgAsset.ID + "/download"
				meta["manual_package_asset_id"] = pkgAsset.ID
				meta["manual_package_download_url"] = "/api/v1/assets/" + pkgAsset.ID + "/download"
			}
		}
		if req.TemplateID == "" {
			req.TemplateID = "knowledge_blue_card"
		}
		if req.AudioMixMode == "" {
			req.AudioMixMode = "duck_original"
		}
		var accPtr, srcPtr, renPtr any
		if req.AccountID != "" {
			accPtr = req.AccountID
		}
		if req.SourceAssetID != "" {
			srcPtr = req.SourceAssetID
		}
		if req.RenderedAssetID != "" {
			renPtr = req.RenderedAssetID
		}
		_, err := d.DB.Pool.Exec(r.Context(), `
			INSERT INTO publish_tasks(id, workspace_id, user_id, account_id, platform, title, tags,
				source_asset_id, rendered_asset_id, template_id, audio_mix_mode, schedule_at, status, meta)
			VALUES($1,$2,$3,$4,$5,$6,$7::jsonb,$8,$9,$10,$11,$12,$13,$14::jsonb)
		`, taskID, claims.WorkspaceID, claims.UserID, accPtr, plat, req.Title, marshalJSON(req.Tags, "[]"),
			srcPtr, renPtr, req.TemplateID, req.AudioMixMode, schedPtr, status, marshalJSON(meta, "{}"))
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "创建发布任务失败")
			return
		}
		if strings.EqualFold(plat, "douyin") && req.AccountID != "" && sourceSHA != "" {
			_ = checkAndRecordPublishLedger(r.Context(), d, claims.WorkspaceID, "douyin", req.AccountID, sourceSHA, taskID)
		}
		if status == "queued" || (status == "scheduled" && schedPtr != nil && !schedPtr.After(time.Now())) {
			go func(id string) {
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
				defer cancel()
				processSinglePublishTask(ctx, d, id)
			}(taskID)
		}
		common.OK(w, map[string]any{
			"id": taskID, "platform": plat, "status": status, "schedule_at": schedPtr,
			"source_content_sha256": sourceSHA,
			"package_asset_id":      meta["package_asset_id"], "package_download_url": meta["package_download_url"],
			"meta": meta,
		})
	}
}

// handleDeleteOpsPublishTask DELETE /ops/publish-tasks/{id}：按工作空间隔离安全删除短视频发布任务。
func handleDeleteOpsPublishTask(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		id := strings.TrimSpace(chi.URLParam(r, "id"))
		if id == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少发布任务 ID")
			return
		}
		tag, err := d.DB.Pool.Exec(r.Context(), `DELETE FROM publish_tasks WHERE id=$1 AND workspace_id=$2`, id, claims.WorkspaceID)
		if err != nil || tag.RowsAffected() == 0 {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "发布任务不存在")
			return
		}
		common.OK(w, map[string]any{"id": id, "deleted": true})
	}
}
