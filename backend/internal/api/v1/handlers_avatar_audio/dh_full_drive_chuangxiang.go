package handlers_avatar_audio

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/go-chi/chi/v5"
)

const (
	chuangxiangVideoModel = "chuangxiang-Video-2.0"
	chuangxiangTTSModel   = "chuangxiang-tts-v2"
)

var (
	reAvatarExternalTaskID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,200}$`)
	reAudioDataURI         = regexp.MustCompile(`(?i)^data:(audio/[\w.+-]+);base64,(.+)$`)
)

func isValidExternalTaskID(id string) bool {
	return reAvatarExternalTaskID.MatchString(strings.TrimSpace(id))
}

func isValidHTTPBaseURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u == nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	return (scheme == "http" || scheme == "https") && u.Host != "" && u.User == nil
}

// isPublicExternalURL 对齐 avatar-api.cjs publicLink：仅放行不含账密且非内网/回环的 http/https 直链。
func isPublicExternalURL(raw string, restrictWebPort bool) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u == nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	if (scheme != "http" && scheme != "https") || u.User != nil || u.Host == "" {
		return false
	}
	if restrictWebPort {
		port := u.Port()
		if port != "" && port != "80" && port != "443" {
			return false
		}
	}
	host := strings.ToLower(strings.Trim(u.Hostname(), "[]"))
	if host == "" || host == "localhost" || host == "::1" || host == "0.0.0.0" ||
		host == "metadata.google.internal" || strings.HasSuffix(host, ".internal") || strings.HasSuffix(host, ".local") {
		return false
	}
	if ip := net.ParseIP(host); ip != nil {
		return !ip.IsLoopback() && !ip.IsPrivate() && !ip.IsLinkLocalUnicast() && !ip.IsLinkLocalMulticast() && !ip.IsMulticast() && !ip.IsUnspecified()
	}
	return true
}

func isForbiddenMetadataURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u == nil {
		return true
	}
	host := strings.ToLower(strings.Trim(u.Hostname(), "[]"))
	if host == "metadata.google.internal" || strings.HasPrefix(host, "169.254.") {
		return true
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast()
	}
	return false
}

func redactChannelSecret(msg, secret string) string {
	out := strings.TrimSpace(msg)
	if secret != "" {
		out = strings.ReplaceAll(out, secret, "***")
	}
	return out
}

func normalizeChuangxiangResolution(res string) string {
	switch strings.ToLower(strings.TrimSpace(res)) {
	case "720p":
		return "720p"
	case "2k":
		return "2K"
	default:
		return "1080p"
	}
}

// buildChuangxiangVideoPayload 按 avatar-api.cjs 1:1 契约构建 POST /v1/videos (model="chuangxiang-Video-2.0") 载荷。
func buildChuangxiangVideoPayload(req fullDriveSubmitReq, imageURL, audioVal string) (map[string]any, error) {
	if !isPublicExternalURL(imageURL, false) {
		return nil, errors.New("请填写公网可访问的人物图片直链")
	}
	resVal := normalizeChuangxiangResolution(req.Resolution)
	data := map[string]any{
		"model":      chuangxiangVideoModel,
		"image":      strings.TrimSpace(imageURL),
		"resolution": resVal,
	}
	ttsTask := strings.TrimSpace(req.TTSTaskID)
	audioStr := strings.TrimSpace(audioVal)
	if ttsTask != "" && audioStr == "" && isValidExternalTaskID(ttsTask) {
		data["tts_task_id"] = ttsTask
	} else if audioStr != "" && ttsTask == "" {
		if !reAudioDataURI.MatchString(audioStr) && !isPublicExternalURL(audioStr, true) {
			return nil, errors.New("请填写公网音频直链（端口限 80 或 443）或 <=32MiB Base64 音频")
		}
		data["audio"] = audioStr
	} else if ttsTask != "" && audioStr != "" && isValidExternalTaskID(ttsTask) && strings.EqualFold(req.AudioSource, "tts_task") {
		data["tts_task_id"] = ttsTask
	} else if audioStr != "" {
		data["audio"] = audioStr
	} else {
		return nil, errors.New("请提供一段音频或有效的创想 TTS 任务编号")
	}

	if req.MotionMode == "timeline" && len(req.TimelineActions) > 0 {
		for _, item := range req.TimelineActions {
			if item.StartSec < 0 || item.EndSec <= item.StartSec || item.EndSec > 3600 || strings.TrimSpace(item.Action) == "" {
				return nil, errors.New("请填写动作，并设置有效起止秒数（0 <= start < end <= 3600s）")
			}
		}
		sorted := normalizeTimelineActions(req.TimelineActions)
		end := 0
		timeline := make([]map[string]any, 0, len(sorted))
		for _, item := range sorted {
			if item.StartSec < end {
				return nil, errors.New("动作时间轴不能重叠，请按顺序设置不重叠的起止秒数")
			}
			end = item.EndSec
			timeline = append(timeline, map[string]any{
				"text":       strings.TrimSpace(item.Action),
				"time_range": []int{item.StartSec, item.EndSec},
			})
		}
		tlBytes, _ := json.Marshal(map[string]any{"actions": timeline})
		data["timeline"] = string(tlBytes)
	}
	return data, nil
}

type chuangxiangHTTPError struct {
	StatusCode int
	Message    string
}

func (e *chuangxiangHTTPError) Error() string { return e.Message }

func parseChuangxiangError(status int, raw []byte, baseURL, apiKey string) error {
	var parsed map[string]any
	msg := ""
	if json.Unmarshal(raw, &parsed) == nil && parsed != nil {
		if eObj, ok := parsed["error"].(map[string]any); ok {
			msg = defaultStr(toString(eObj["message"]), toString(eObj["msg"]))
		}
		if msg == "" {
			msg = defaultStr(toString(parsed["message"]), toString(parsed["msg"]))
		}
		if msg == "" {
			if s, ok := parsed["error"].(string); ok {
				msg = s
			}
		}
	}
	if msg == "" {
		msg = strings.TrimSpace(string(raw))
	}
	msg = redactChannelSecret(msg, apiKey)
	if strings.Contains(strings.ToLower(baseURL), "cnsora") && (status == 404 || strings.Contains(strings.ToLower(msg), "audio_id")) {
		msg = "cnsora2 平台接口不支持该音频ID，请改用音频直链"
	}
	if msg == "" {
		msg = fmt.Sprintf("创想外部渠道请求失败（HTTP %d）", status)
	} else {
		msg = fmt.Sprintf("创想外部渠道返回 HTTP %d: %s", status, msg)
	}
	return &chuangxiangHTTPError{StatusCode: status, Message: msg}
}

func (h *Handler) callChuangxiangJSON(ctx context.Context, method, fullURL, apiKey string, payload any) (map[string]any, error) {
	var bodyReader io.Reader
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		bodyReader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, fullURL, bodyReader)
	if err != nil {
		return nil, err
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if strings.TrimSpace(apiKey) != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(apiKey))
	}
	resp, err := h.extHTTP.Do(req)
	if err != nil {
		return nil, errors.New(redactChannelSecret(err.Error(), apiKey))
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		return nil, parseChuangxiangError(resp.StatusCode, raw, fullURL, apiKey)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return map[string]any{"raw": strings.TrimSpace(string(raw))}, nil
	}
	return out, nil
}

func (h *Handler) submitChuangxiangVideo(ctx context.Context, ch *channelSecret, req fullDriveSubmitReq, imageURL, audioVal string) (string, map[string]any, error) {
	payload, err := buildChuangxiangVideoPayload(req, imageURL, audioVal)
	if err != nil {
		return "", nil, err
	}
	baseURL := strings.TrimRight(ch.BaseURL, "/")
	resp, err := h.callChuangxiangJSON(ctx, http.MethodPost, baseURL+"/v1/videos", ch.APIKey, payload)
	if err != nil {
		return "", nil, err
	}
	remoteID := defaultStr(toString(resp["id"]), toString(resp["task_id"]))
	if remoteID == "" {
		if d, ok := resp["data"].(map[string]any); ok {
			remoteID = defaultStr(toString(d["id"]), toString(d["task_id"]))
		}
	}
	if remoteID == "" {
		return "", nil, errors.New("创想全驱接口未返回有效的任务编号")
	}
	return remoteID, resp, nil
}

func (h *Handler) queryChuangxiangVideoStatus(ctx context.Context, ch *channelSecret, remoteID string) (map[string]any, error) {
	if !isValidExternalTaskID(remoteID) {
		return nil, errors.New("任务编号格式非法")
	}
	baseURL := strings.TrimRight(ch.BaseURL, "/")
	return h.callChuangxiangJSON(ctx, http.MethodGet, baseURL+"/v1/videos/"+url.PathEscape(strings.TrimSpace(remoteID)), ch.APIKey, nil)
}

func (h *Handler) resolveChuangxiangChannelOrError(w http.ResponseWriter, r *http.Request, preferred string) (*channelSecret, bool) {
	claims, ok := requireClaims(w, r)
	if !ok {
		return nil, false
	}
	pref := normalizeAvatarChannelType(preferred)
	if pref == "local" {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "当前指定了本地通道，云端音色克隆与云端 TTS 需选择已配置的云端主通道或云端扩展通道")
		return nil, false
	}
	ch, found := h.resolveActiveExternalChannel(r.Context(), claims.WorkspaceID, pref)
	if !found || ch == nil {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "未配置可用的云端全驱通道 API Key，请先在全驱通道设置中填写（本地驱动与内置音色可直接使用）")
		return nil, false
	}
	ttsBase, ttsKey := ch.effectiveTTSAuth()
	if ttsKey == "" {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "当前通道缺少可用的语音密钥，请先在通道设置中填写")
		return nil, false
	}
	if !isPublicExternalURL(ttsBase, false) {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "外部全驱通道 BaseURL 必须为公网可访问 HTTP/HTTPS 地址")
		return nil, false
	}
	return ch, true
}

// handleFullDriveCloudVoiceClone POST /digital-human/full-drive/voices/clone：转发创想云端音色克隆 /chuangxiang-tts/v1/voices。
func (h *Handler) handleFullDriveCloudVoiceClone(w http.ResponseWriter, r *http.Request) {
	claims, ok := requireClaims(w, r)
	if !ok {
		return
	}
	var name, assetID, audioURL, channelType, filename string
	var audioBytes []byte
	ct := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.Contains(ct, "multipart/form-data") {
		if err := r.ParseMultipartForm(20 << 20); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "音频上传表单解析失败")
			return
		}
		name = strings.TrimSpace(r.FormValue("name"))
		channelType = r.FormValue("channel_type")
		if f, hdr, fErr := r.FormFile("audio"); fErr == nil {
			defer f.Close()
			filename = hdr.Filename
			audioBytes, _ = io.ReadAll(io.LimitReader(f, 16<<20))
		}
	} else {
		var req struct {
			Name         string `json:"name"`
			AudioAssetID string `json:"audio_asset_id"`
			AudioURL     string `json:"audio_url"`
			ChannelType  string `json:"channel_type"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体 JSON 格式非法")
			return
		}
		name, assetID, audioURL, channelType = strings.TrimSpace(req.Name), strings.TrimSpace(req.AudioAssetID), strings.TrimSpace(req.AudioURL), req.ChannelType
	}
	ch, ok := h.resolveChuangxiangChannelOrError(w, r, channelType)
	if !ok {
		return
	}
	if len(audioBytes) == 0 && assetID != "" {
		a, err := h.loadAsset(r.Context(), claims.WorkspaceID, assetID)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "参考音频资产不存在")
			return
		}
		filename = a.Filename
		audioBytes, err = os.ReadFile(a.AbsPath)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "读取本地参考音频失败")
			return
		}
	}
	if len(audioBytes) == 0 && isPublicExternalURL(audioURL, false) {
		dlReq, _ := http.NewRequestWithContext(r.Context(), http.MethodGet, audioURL, nil)
		if dlResp, dlErr := h.extHTTP.Do(dlReq); dlErr == nil {
			defer dlResp.Body.Close()
			if dlResp.StatusCode >= 200 && dlResp.StatusCode < 300 {
				audioBytes, _ = io.ReadAll(io.LimitReader(dlResp.Body, 16<<20))
				filename = filepath.Base(audioURL)
			}
		}
	}
	if len(audioBytes) == 0 {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请上传或选择 15MB 以内的参考音频用于云端音色克隆")
		return
	}
	if len(audioBytes) > 15<<20 {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "创想云端音色克隆参考音频需 <= 15MB")
		return
	}
	if name == "" || utf8.RuneCountInString(name) > 50 {
		name = "全驱音色"
	}
	if filename == "" {
		filename = "voice_ref.wav"
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, err := mw.CreateFormFile("audio", filename)
	if err != nil {
		common.Error(w, http.StatusInternalServerError, common.CodeInternal, "构造音频上传流失败")
		return
	}
	_, _ = part.Write(audioBytes)
	_ = mw.WriteField("name", name)
	_ = mw.Close()

	ttsBase, ttsKey := ch.effectiveTTSAuth()
	endpoint := strings.TrimRight(ttsBase, "/") + "/chuangxiang-tts/v1/voices"
	httpReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, endpoint, &buf)
	if err != nil {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "构造云端请求失败")
		return
	}
	httpReq.Header.Set("Content-Type", mw.FormDataContentType())
	if strings.TrimSpace(ttsKey) != "" {
		httpReq.Header.Set("Authorization", "Bearer "+strings.TrimSpace(ttsKey))
	}
	resp, err := h.extHTTP.Do(httpReq)
	if err != nil {
		common.Error(w, http.StatusBadGateway, common.CodeUpstream, "云端音色克隆失败: "+redactChannelSecret(err.Error(), ttsKey))
		return
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode >= 300 {
		common.Error(w, http.StatusBadGateway, common.CodeUpstream, parseChuangxiangError(resp.StatusCode, raw, endpoint, ttsKey).Error())
		return
	}
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	voiceID := defaultStr(toString(out["voice_id"]), defaultStr(toString(out["id"]), toString(out["task_id"])))
	common.OK(w, map[string]any{
		"voice_id": voiceID, "name": name, "channel_type": ch.ChannelType,
		"status": defaultStr(toString(out["status"]), "processing"), "result": out,
	})
}

// handleFullDriveCloudVoiceStatus GET /digital-human/full-drive/voices/{voice_id}：查询创想云端音色克隆状态。
func (h *Handler) handleFullDriveCloudVoiceStatus(w http.ResponseWriter, r *http.Request) {
	voiceID := strings.TrimSpace(chi.URLParam(r, "voice_id"))
	if !isValidExternalTaskID(voiceID) {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "音色编号格式非法")
		return
	}
	ch, ok := h.resolveChuangxiangChannelOrError(w, r, r.URL.Query().Get("channel_type"))
	if !ok {
		return
	}
	ttsBase, ttsKey := ch.effectiveTTSAuth()
	endpoint := strings.TrimRight(ttsBase, "/") + "/chuangxiang-tts/v1/voices/" + url.PathEscape(voiceID)
	out, err := h.callChuangxiangJSON(r.Context(), http.MethodGet, endpoint, ttsKey, nil)
	if err != nil {
		common.Error(w, http.StatusBadGateway, common.CodeUpstream, err.Error())
		return
	}
	common.OK(w, map[string]any{
		"voice_id": voiceID, "channel_type": ch.ChannelType,
		"status": defaultStr(toString(out["status"]), "unknown"), "result": out,
	})
}

// handleFullDriveCloudSpeech POST /digital-human/full-drive/speech：转发创想云端 TTS 异步合成。
func (h *Handler) handleFullDriveCloudSpeech(w http.ResponseWriter, r *http.Request) {
	var req struct {
		VoiceID     string `json:"voice_id"`
		Text        string `json:"text"`
		Model       string `json:"model"`
		Emotion     string `json:"emotion"`
		ChannelType string `json:"channel_type"`
	}
	if err := common.DecodeJSON(r, &req); err != nil {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体 JSON 格式非法")
		return
	}
	req.Text = strings.TrimSpace(req.Text)
	req.VoiceID = strings.TrimSpace(req.VoiceID)
	if req.Text == "" || utf8.RuneCountInString(req.Text) > 1000 {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "文本不能为空且不能超过 1000 个字")
		return
	}
	if req.VoiceID == "" || !isValidExternalTaskID(req.VoiceID) {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请提供有效的云端音色 voice_id")
		return
	}
	ch, ok := h.resolveChuangxiangChannelOrError(w, r, req.ChannelType)
	if !ok {
		return
	}
	payload := map[string]any{
		"voice_id": req.VoiceID,
		"text":     req.Text,
		"model":    defaultStr(req.Model, chuangxiangTTSModel),
	}
	if em := strings.TrimSpace(req.Emotion); em != "" {
		payload["emotion"] = em
	}
	ttsBase, ttsKey := ch.effectiveTTSAuth()
	endpoint := strings.TrimRight(ttsBase, "/") + "/chuangxiang-tts/v1/speech"
	out, err := h.callChuangxiangJSON(r.Context(), http.MethodPost, endpoint, ttsKey, payload)
	if err != nil {
		common.Error(w, http.StatusBadGateway, common.CodeUpstream, err.Error())
		return
	}
	ttsID := defaultStr(toString(out["task_id"]), toString(out["id"]))
	common.OK(w, map[string]any{
		"tts_task_id": ttsID, "task_id": ttsID, "channel_type": ch.ChannelType,
		"status": defaultStr(toString(out["status"]), "processing"), "result": out,
	})
}

// handleFullDriveCloudSpeechStatus GET /digital-human/full-drive/speech/{tts_task_id}：查询创想云端 TTS 状态与 audio_url。
func (h *Handler) handleFullDriveCloudSpeechStatus(w http.ResponseWriter, r *http.Request) {
	ttsID := strings.TrimSpace(chi.URLParam(r, "tts_task_id"))
	if !isValidExternalTaskID(ttsID) {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "TTS 任务编号格式非法")
		return
	}
	ch, ok := h.resolveChuangxiangChannelOrError(w, r, r.URL.Query().Get("channel_type"))
	if !ok {
		return
	}
	ttsBase, ttsKey := ch.effectiveTTSAuth()
	endpoint := strings.TrimRight(ttsBase, "/") + "/chuangxiang-tts/v1/speech/" + url.PathEscape(ttsID)
	out, err := h.callChuangxiangJSON(r.Context(), http.MethodGet, endpoint, ttsKey, nil)
	if err != nil {
		common.Error(w, http.StatusBadGateway, common.CodeUpstream, err.Error())
		return
	}
	common.OK(w, map[string]any{
		"tts_task_id": ttsID, "channel_type": ch.ChannelType,
		"status":    defaultStr(toString(out["status"]), "unknown"),
		"audio_url": defaultStr(toString(out["audio_url"]), toString(out["url"])),
		"result":    out,
	})
}
