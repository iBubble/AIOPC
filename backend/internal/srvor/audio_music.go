package srvor

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// ==================== YuE2-3B + SheetSage2 音乐服务 (:29109) ====================

// PlanMusic 调用 POST /v1/music/plan 预先规划 ABC 乐谱（走长超时 videoClient 避免 NPU 排队短超时）。
func (c *Client) PlanMusic(ctx context.Context, payload map[string]any) (map[string]any, error) {
	reqBody := make(map[string]any, len(payload)+2)
	for k, v := range payload {
		reqBody[k] = v
	}
	if _, ok := reqBody["model"]; !ok {
		reqBody["model"] = "YuE2-3B"
	}
	if _, ok := reqBody["cot"]; !ok {
		reqBody["cot"] = "full"
	}
	cli := c.videoClient
	if cli == nil {
		cli = c.httpClient
	}
	return c.postJSONMapWithClient(ctx, cli, c.cfg.MusicURL+"/v1/music/plan", reqBody)
}

// CreateMusicTask 提交异步音乐生成任务 POST /v1/music/tasks。
func (c *Client) CreateMusicTask(ctx context.Context, payload map[string]any) (map[string]any, error) {
	if _, ok := payload["model"]; !ok {
		payload["model"] = "YuE2-3B"
	}
	if _, ok := payload["cot"]; !ok {
		payload["cot"] = "full"
	}
	return c.postJSONMap(ctx, c.cfg.MusicURL+"/v1/music/tasks", payload)
}

// GetMusicTask 查询异步音乐任务快照（status: queued/running/completed/failed/canceled）。
func (c *Client) GetMusicTask(ctx context.Context, taskID string) (map[string]any, error) {
	return c.getJSONMap(ctx, c.cfg.MusicURL+"/v1/music/tasks/"+url.PathEscape(taskID))
}

// GetMusicTaskContent 获取已完成音乐音频二进制流或 JSON(audio_b64)。
func (c *Client) GetMusicTaskContent(ctx context.Context, taskID, format string) (*BinaryOrJSONResult, error) {
	u := c.cfg.MusicURL + "/v1/music/tasks/" + url.PathEscape(taskID) + "/content"
	if format != "" {
		u += "?format=" + url.QueryEscape(format)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	return decodeBinaryOrJSON(resp, 256*1024*1024)
}

// CancelMusicTask 取消指定音乐生成任务。
func (c *Client) CancelMusicTask(ctx context.Context, taskID string) (map[string]any, error) {
	return c.postJSONMap(ctx, c.cfg.MusicURL+"/v1/music/tasks/"+url.PathEscape(taskID)+"/cancel", map[string]any{})
}

// MusicStatus 查询音乐服务队列与忙碌态。
func (c *Client) MusicStatus(ctx context.Context) (map[string]any, error) {
	return c.getJSONMap(ctx, c.cfg.MusicURL+"/v1/music/status")
}

// TranscribeMusic 调用 SheetSage2 音频扒谱与和弦旋律提取。
func (c *Client) TranscribeMusic(ctx context.Context, audio FilePart, melodyOnly bool) (map[string]any, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if err := writeFilePart(mw, "audio", audio); err != nil {
		return nil, err
	}
	_ = mw.WriteField("melody_only", strconv.FormatBool(melodyOnly))
	_ = mw.Close()
	return c.postMultipartJSON(ctx, c.cfg.MusicURL+"/v1/music/transcribe", mw.FormDataContentType(), buf.Bytes())
}

// ==================== VoiceClone (:29110) + CosyVoice3 (:29111) ====================

// ListDialects 获取全部 19 种支持方言及 CosyVoice3 在线状态。
func (c *Client) ListDialects(ctx context.Context) (map[string]any, error) {
	return c.getJSONMap(ctx, c.cfg.VoiceCloneURL+"/v1/dialects")
}

// ListVoices 获取已学习的声纹档案列表。
func (c *Client) ListVoices(ctx context.Context) (map[string]any, error) {
	return c.getJSONMap(ctx, c.cfg.VoiceCloneURL+"/v1/voices")
}

// LearnVoice 上传 3~20s 人声样本学习并注册声纹。
func (c *Client) LearnVoice(ctx context.Context, audio FilePart, name string) (map[string]any, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if err := writeFilePart(mw, "audio", audio); err != nil {
		return nil, err
	}
	_ = mw.WriteField("name", name)
	_ = mw.Close()
	return c.postMultipartJSON(ctx, c.cfg.VoiceCloneURL+"/v1/voices/learn", mw.FormDataContentType(), buf.Bytes())
}

// DeleteVoice 从 VoiceClone 服务删除指定声纹，严格校验上游 HTTP 状态码。
func (c *Client) DeleteVoice(ctx context.Context, voiceID string) (map[string]any, error) {
	endpoint := c.cfg.VoiceCloneURL + "/v1/voices/" + url.PathEscape(voiceID)
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, endpoint, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("DELETE %s 返回 %d: %s", endpoint, resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var out map[string]any
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &out); err != nil {
			return nil, fmt.Errorf("解析 DeleteVoice 响应失败: %w", err)
		}
	}
	return out, nil
}

// TTSClone 使用 application/x-www-form-urlencoded 调用 /v1/voices/tts-clone 返回二进制音频流。
func (c *Client) TTSClone(ctx context.Context, text, voiceID, dialect, rate, outputFormat string, autoPitch bool, diffusionSteps int) (*BinaryOrJSONResult, error) {
	if dialect == "" {
		dialect = "standard"
	}
	if rate == "" {
		rate = "+0%"
	}
	if outputFormat == "" {
		outputFormat = "mp3"
	}
	if diffusionSteps <= 0 {
		diffusionSteps = 12
	}
	form := url.Values{}
	form.Set("text", text)
	form.Set("voice_id", voiceID)
	form.Set("tts_voice", "auto")
	form.Set("tts_rate", rate)
	form.Set("tts_dialect", dialect)
	form.Set("output_format", outputFormat)
	form.Set("auto_pitch", strconv.FormatBool(autoPitch))
	form.Set("diffusion_steps", strconv.Itoa(diffusionSteps))

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.VoiceCloneURL+"/v1/voices/tts-clone", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	return decodeBinaryOrJSON(resp, 128*1024*1024)
}

// ConvertVoice 歌声或语音音色转换（支持保留伴奏）。
func (c *Client) ConvertVoice(ctx context.Context, song FilePart, voiceID, outputFormat string, separateBGM bool, diffusionSteps int) (*BinaryOrJSONResult, error) {
	if outputFormat == "" {
		outputFormat = "mp3"
	}
	if diffusionSteps <= 0 {
		diffusionSteps = 16
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if err := writeFilePart(mw, "song", song); err != nil {
		return nil, err
	}
	_ = mw.WriteField("voice_id", voiceID)
	_ = mw.WriteField("output_format", outputFormat)
	_ = mw.WriteField("auto_pitch", "true")
	_ = mw.WriteField("diffusion_steps", strconv.Itoa(diffusionSteps))
	_ = mw.WriteField("separate_bgm", strconv.FormatBool(separateBGM))
	_ = mw.Close()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.VoiceCloneURL+"/v1/voices/convert", bytes.NewReader(buf.Bytes()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	return decodeBinaryOrJSON(resp, 128*1024*1024)
}

// SeparateVocals 提取纯人声 WAV 音轨。
func (c *Client) SeparateVocals(ctx context.Context, song FilePart) (*BinaryOrJSONResult, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if err := writeFilePart(mw, "song", song); err != nil {
		return nil, err
	}
	_ = mw.Close()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.VoiceCloneURL+"/v1/voices/separate-vocals", bytes.NewReader(buf.Bytes()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	return decodeBinaryOrJSON(resp, 128*1024*1024)
}

// CosyVoiceZeroShotDialect 直连 :29111/v1/tts-dialect 使用临时参考音频免学声纹直接合成方言。
func (c *Client) CosyVoiceZeroShotDialect(ctx context.Context, text, dialect string, speed float64, promptWAV FilePart) (*BinaryOrJSONResult, error) {
	if speed <= 0 {
		speed = 1.0
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("text", text)
	_ = mw.WriteField("dialect", dialect)
	_ = mw.WriteField("speed", strconv.FormatFloat(speed, 'f', 2, 64))
	if err := writeFilePart(mw, "prompt_wav", promptWAV); err != nil {
		return nil, err
	}
	_ = mw.Close()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.CosyVoiceURL+"/v1/tts-dialect", bytes.NewReader(buf.Bytes()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	return decodeBinaryOrJSON(resp, 128*1024*1024)
}

func (c *Client) getJSONMap(ctx context.Context, endpoint string) (map[string]any, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16*1024*1024))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("GET %s 返回 %d: %s", endpoint, resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) postJSONMap(ctx context.Context, endpoint string, payload any) (map[string]any, error) {
	return c.postJSONMapWithClient(ctx, c.httpClient, endpoint, payload)
}

func (c *Client) postJSONMapWithClient(ctx context.Context, cli *http.Client, endpoint string, payload any) (map[string]any, error) {
	b, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := cli.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16*1024*1024))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("POST %s 返回 %d: %s", endpoint, resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) postMultipartJSON(ctx context.Context, endpoint, contentType string, body []byte) (map[string]any, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", contentType)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 32*1024*1024))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("POST %s 返回 %d: %s", endpoint, resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}
