package handlers_avatar_audio

import (
	"fmt"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/srvor"
)

type textAvatarReq struct {
	ImageAssetID        string `json:"image_asset_id"`
	AvatarID            string `json:"avatar_id"`
	RoleID              string `json:"role_id"`
	VoiceSource         string `json:"voice_source"` // system | shared | temp
	VoiceID             string `json:"voice_id"`
	Dialect             string `json:"dialect"`
	Language            string `json:"language"`
	TempAudioAssetID    string `json:"temp_audio_asset_id"`
	Script              string `json:"script"`
	Text                string `json:"text"`
	ExpressionStyle     string `json:"expression_style"`
	PerformancePrompt   string `json:"performance_prompt"`
	AspectRatio         string `json:"aspect_ratio"`
	DurationSec         int    `json:"duration_sec"`           // 0 表示按字数智能推荐
	AutoDurationByChars *bool  `json:"auto_duration_by_chars"` // true 时按字数推荐时长
	DriverEngine        string `json:"driver_engine"`          // wan22_s2v (默认) | ditto_fullhead | h3_ref2va
	Resolution          string `json:"resolution"`             // 480p (默认) | 512p | 720p
	Framing             string `json:"framing"`                // full_body | half_body | portrait
	MotionTemplateID    string `json:"motion_template_id"`
	Seed                *int64 `json:"seed"`
}

// handleTextAvatar POST /digital-human/text-avatar：模式 1 文字口播数字人（台词 ≤200 字、三选一音色、自动翻译、双驱动引擎）。
func (h *Handler) handleTextAvatar(w http.ResponseWriter, r *http.Request) {
	claims, ok := requireClaims(w, r)
	if !ok {
		return
	}
	var req textAvatarReq
	var imgFilename, imgAbsPath string
	var imgBytes []byte
	var tempAudioPart *srvor.FilePart

	if isMultipart(r) {
		fn, data, found, err := readUploadedFile(r, []string{"image", "portrait", "file"}, maxPortraitBytes)
		if err != nil {
			status, code := http.StatusBadRequest, common.CodeBadRequest
			if isPayloadTooLargeErr(err) {
				status, code = http.StatusRequestEntityTooLarge, common.CodePayloadTooBig
			}
			common.Error(w, status, code, err.Error())
			return
		}
		if found {
			a, err := h.saveMediaAsset(r.Context(), claims, "image", "digital_human", fn, "image/png", data, map[string]any{"usage": "text_avatar_portrait"})
			if err != nil {
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
				return
			}
			req.ImageAssetID, imgFilename, imgAbsPath, imgBytes = a.ID, fn, a.AbsPath, data
		}
		if tfn, tdata, tfound, terr := readUploadedFile(r, []string{"temp_audio", "reference_audio", "audio"}, maxShortAudio); terr == nil && tfound {
			tempAudioPart = &srvor.FilePart{Filename: tfn, Data: tdata}
			if ta, taErr := h.saveMediaAsset(r.Context(), claims, "audio", "digital_human_temp", tfn, mimeForAudioExt(filepath.Ext(tfn)), tdata, map[string]any{"usage": "text_avatar_temp_voice"}); taErr == nil {
				req.TempAudioAssetID = ta.ID
			}
		}
		req.AvatarID = strings.TrimSpace(r.FormValue("avatar_id"))
		req.RoleID = strings.TrimSpace(r.FormValue("role_id"))
		req.VoiceSource = strings.TrimSpace(r.FormValue("voice_source"))
		req.VoiceID = strings.TrimSpace(r.FormValue("voice_id"))
		req.Dialect = strings.TrimSpace(r.FormValue("dialect"))
		req.Language = strings.TrimSpace(r.FormValue("language"))
		req.TempAudioAssetID = strings.TrimSpace(r.FormValue("temp_audio_asset_id"))
		req.Script = defaultStr(r.FormValue("script"), r.FormValue("text"))
		req.ExpressionStyle = strings.TrimSpace(r.FormValue("expression_style"))
		req.PerformancePrompt = strings.TrimSpace(r.FormValue("performance_prompt"))
		req.AspectRatio = strings.TrimSpace(r.FormValue("aspect_ratio"))
		req.DriverEngine = strings.TrimSpace(r.FormValue("driver_engine"))
		req.Resolution = strings.TrimSpace(r.FormValue("resolution"))
		req.Framing = strings.TrimSpace(r.FormValue("framing"))
		req.MotionTemplateID = strings.TrimSpace(r.FormValue("motion_template_id"))
		if v := strings.TrimSpace(r.FormValue("auto_duration_by_chars")); v != "" {
			if b, err := strconv.ParseBool(v); err == nil {
				req.AutoDurationByChars = &b
			}
		}
		if v, err := strconv.Atoi(strings.TrimSpace(r.FormValue("duration_sec"))); err == nil && v > 0 {
			req.DurationSec = v
		}
		if v, err := strconv.ParseInt(strings.TrimSpace(r.FormValue("seed")), 10, 64); err == nil {
			req.Seed = &v
		}
	} else {
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体 JSON 格式非法")
			return
		}
		req.Script = defaultStr(req.Script, req.Text)
	}

	// 严格校验台词 ≤200 字、表演提示词 ≤6000 字
	if req.Script == "" {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请输入口播台词（script）")
		return
	}
	if n := utf8.RuneCountInString(req.Script); n > 200 {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, fmt.Sprintf("文字口播台词当前 %d 字，超出 200 字上限", n))
		return
	}
	if utf8.RuneCountInString(req.PerformancePrompt) > 6000 {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "表演提示词不能超过 6000 字")
		return
	}

	if len(imgBytes) == 0 {
		var err error
		imgFilename, imgAbsPath, imgBytes, err = h.resolveAvatarImage(r.Context(), claims.WorkspaceID, req.ImageAssetID, req.AvatarID, req.RoleID)
		if err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
			return
		}
	}

	// 临时音色时长 3-15s 校验
	if tempAudioPart != nil {
		if dur := parseWAVDurationBytes(tempAudioPart.Data); dur > 0 && (dur < 3.0 || dur > 15.0) {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, fmt.Sprintf("临时参考音色时长为 %.1f 秒，需在 3–15 秒范围内", dur))
			return
		}
	}
	if req.VoiceSource == "" {
		if tempAudioPart != nil || req.TempAudioAssetID != "" {
			req.VoiceSource = "temp"
		} else if req.VoiceID != "" {
			req.VoiceSource = "shared"
		} else {
			req.VoiceSource = "system"
		}
	}
	if !isAcceptedTextAvatarEngine(req.DriverEngine) {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "driver_engine 仅支持 wan22_s2v、ditto_fullhead 或 h3_ref2va")
		return
	}
	req.DriverEngine = normalizeLivingAvatarEngine(req.DriverEngine)
	req.Resolution = normalizeLivingGenRes(req.Resolution, "480p")
	req.Framing = normalizeLivingFraming(req.Framing, "", h.resolveAvatarFraming(r.Context(), req.AvatarID))
	if req.AspectRatio == "" {
		req.AspectRatio = "9:16"
	}
	if preset, ok := resolveExpressionStylePreset(req.ExpressionStyle); ok {
		req.ExpressionStyle = preset.ID
	} else if strings.TrimSpace(req.ExpressionStyle) == "" {
		req.ExpressionStyle = "natural"
	}
	autoDuration := req.DurationSec <= 0
	if req.AutoDurationByChars != nil {
		autoDuration = *req.AutoDurationByChars
	}
	recSec, estSec := recommendDurationByChars(req.Script, req.Language)
	targetDur := req.DurationSec
	if autoDuration || targetDur <= 0 {
		targetDur = recSec
	}

	engineLabel := livingAvatarEngineLabel(req.DriverEngine)
	snapshot := map[string]any{
		"script": req.Script, "voice_source": req.VoiceSource, "voice_id": req.VoiceID,
		"dialect": defaultStr(req.Dialect, "standard"), "language": defaultStr(req.Language, "zh"),
		"aspect_ratio": req.AspectRatio, "duration_sec": targetDur, "recommended_duration_sec": recSec,
		"auto_duration_by_chars": autoDuration,
		"driver_engine":          req.DriverEngine, "engine_label": engineLabel, "resolution": req.Resolution,
		"framing": req.Framing, "motion_template_id": req.MotionTemplateID,
		"expression_style": req.ExpressionStyle, "performance_prompt": req.PerformancePrompt,
		"temp_audio_asset_id": req.TempAudioAssetID, "image_asset_id": req.ImageAssetID,
		"avatar_id": req.AvatarID, "role_id": req.RoleID,
	}
	if req.Seed != nil {
		snapshot["seed"] = *req.Seed
	}
	task, err := h.createTaskRecord(r.Context(), &queue.Task{
		WorkspaceID: claims.WorkspaceID, UserID: claims.UserID,
		Module: "digital_human", SubMode: "text_avatar", Engine: "srvor_local",
		PricingKey: "digital_human", PricingQuantity: 1,
		Title:          "文字口播数字人 · " + truncateRunes(req.Script, 18),
		Status:         queue.StatusQueued,
		Stage:          "已进入文字口播数字人队列",
		ParamsSnapshot: snapshot,
	})
	if err != nil {
		common.WriteTaskCreateError(w, err)
		return
	}

	go h.runTextAvatarWorker(claims, task.ID, req, imgFilename, imgAbsPath, imgBytes, tempAudioPart, targetDur)

	common.OK(w, map[string]any{
		"task_id":                  task.ID,
		"status":                   task.Status,
		"auto_duration_by_chars":   autoDuration,
		"recommended_duration_sec": recSec,
		"estimated_duration_sec":   estSec,
		"target_duration_sec":      targetDur,
		"expression_style":         req.ExpressionStyle,
		"driver_engine":            req.DriverEngine,
		"params_snapshot":          snapshot,
	})
}

func truncateRunes(s string, max int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= max {
		return string(r)
	}
	return string(r[:max]) + "…"
}

func aspectToDims(ratio string) (int, int) {
	switch strings.TrimSpace(ratio) {
	case "16:9":
		return 1280, 720
	case "1:1":
		return 768, 768
	case "2:3":
		return 576, 864
	case "3:4":
		return 768, 1024
	default:
		return 720, 1280
	}
}

func ensureExt(name, ext string) string {
	if filepath.Ext(name) != "" {
		return name
	}
	return name + ext
}

// handleDigitalHumanSpeechPreview POST /digital-human/speech/preview：独立口播合成试听接口（支持 11 语种翻译、三选一音色、字数推荐时长与 24fps 对齐测算）。
func (h *Handler) handleDigitalHumanSpeechPreview(w http.ResponseWriter, r *http.Request) {
	claims, ok := requireClaims(w, r)
	if !ok {
		return
	}
	var text, voiceSource, voiceID, dialect, language, tempAudioAssetID, outFmt, purpose string
	var tempPart *srvor.FilePart
	var autoTranslate = true

	if isMultipart(r) {
		if tfn, tdata, tfound, terr := readUploadedFile(r, []string{"temp_audio", "reference_audio", "audio"}, maxShortAudio); terr != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, terr.Error())
			return
		} else if tfound {
			tempPart = &srvor.FilePart{Filename: tfn, Data: tdata}
		}
		text = defaultStr(r.FormValue("script"), r.FormValue("text"))
		voiceSource = strings.TrimSpace(r.FormValue("voice_source"))
		voiceID = strings.TrimSpace(r.FormValue("voice_id"))
		dialect = strings.TrimSpace(r.FormValue("dialect"))
		language = strings.TrimSpace(r.FormValue("language"))
		tempAudioAssetID = strings.TrimSpace(r.FormValue("temp_audio_asset_id"))
		outFmt = strings.TrimSpace(r.FormValue("output_format"))
		purpose = strings.TrimSpace(r.FormValue("purpose"))
		if v := strings.TrimSpace(r.FormValue("auto_translate")); v != "" {
			autoTranslate, _ = strconv.ParseBool(v)
		}
	} else {
		var req struct {
			Script           string `json:"script"`
			Text             string `json:"text"`
			VoiceSource      string `json:"voice_source"`
			VoiceID          string `json:"voice_id"`
			Dialect          string `json:"dialect"`
			Language         string `json:"language"`
			TempAudioAssetID string `json:"temp_audio_asset_id"`
			OutputFormat     string `json:"output_format"`
			Purpose          string `json:"purpose"`
			AutoTranslate    *bool  `json:"auto_translate"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体 JSON 格式非法")
			return
		}
		text = defaultStr(req.Script, req.Text)
		voiceSource, voiceID = strings.TrimSpace(req.VoiceSource), strings.TrimSpace(req.VoiceID)
		dialect, language = strings.TrimSpace(req.Dialect), strings.TrimSpace(req.Language)
		tempAudioAssetID = strings.TrimSpace(req.TempAudioAssetID)
		outFmt, purpose = strings.TrimSpace(req.OutputFormat), strings.TrimSpace(req.Purpose)
		if req.AutoTranslate != nil {
			autoTranslate = *req.AutoTranslate
		}
	}

	maxRunes := 200
	if strings.EqualFold(purpose, "faceless") {
		maxRunes = 1200
	}
	if strings.TrimSpace(text) == "" {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请输入需要合成试听的台词")
		return
	}
	if n := utf8.RuneCountInString(strings.TrimSpace(text)); n > maxRunes {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, fmt.Sprintf("台词当前 %d 字，超出 %d 字上限", n, maxRunes))
		return
	}
	tempPath := ""
	if tempPart == nil && tempAudioAssetID != "" {
		a, err := h.loadAsset(r.Context(), claims.WorkspaceID, tempAudioAssetID)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, err.Error())
			return
		}
		tempPath = a.AbsPath
	}
	if voiceSource == "" {
		if tempPart != nil || tempPath != "" {
			voiceSource = "temp"
		} else if voiceID != "" {
			voiceSource = "shared"
		} else {
			voiceSource = "system"
		}
	}
	if !common.PrecheckSyncPoints(w, r, h.d, claims, "voice_tts", 1) {
		return
	}
	synth, err := h.synthesizeVoiceAudio(r.Context(), claims, synthAudioParams{
		VoiceSource:   voiceSource,
		VoiceID:       voiceID,
		Dialect:       dialect,
		Language:      defaultStr(language, "zh"),
		Text:          text,
		OutputFormat:  defaultStr(outFmt, "wav"),
		TempRefPart:   tempPart,
		TempRefPath:   tempPath,
		AutoTranslate: autoTranslate,
	})
	if err != nil {
		common.Error(w, http.StatusBadGateway, common.CodeUpstream, "独立试听合成失败: "+err.Error())
		return
	}
	_ = common.CommitSyncPoints(r.Context(), h.d, claims, "voice_tts", "数字人口播试听", 1)
	dur := synth.Asset.DurationSec
	if dur <= 0 {
		dur = h.probeDurationSec(r.Context(), synth.Asset.AbsPath, nil)
	}
	recSec, estSec := recommendDurationByChars(synth.FinalText, language)
	frames24, aligned24 := alignFrames24FPS(dur)
	common.OK(w, map[string]any{
		"asset_id":                 synth.Asset.ID,
		"audio_url":                synth.Asset.PublicURL,
		"duration_sec":             dur,
		"final_text":               synth.FinalText,
		"translated":               synth.Translated,
		"language":                 defaultStr(language, "zh"),
		"voice_id":                 defaultStr(synth.ResolvedVoiceID, voiceID),
		"engine":                   synth.Engine,
		"recommended_duration_sec": recSec,
		"estimated_duration_sec":   estSec,
		"aligned_frames_24fps":     frames24,
		"aligned_duration_sec":     aligned24,
	})
}
