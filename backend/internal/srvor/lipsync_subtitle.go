package srvor

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
)

// ==================== Lipsync NPU (:29198) 双引擎口型驱动 ====================

// ProcessLipsync 调用 Lipsync NPU (:29198/v1/process)，支持 light (MuseTalk v1.5) 与 strong (Ditto LivePortrait)。
// 当传入外部 vocals 且返回二进制 MP4 时，自动调用 srvor-subtitle /v1/media/replace-audio 混回原声配音轨，
// 避免静态图/无声底片生成哑巴数字人视频。
func (c *Client) ProcessLipsync(ctx context.Context, video FilePart, vocals *FilePart, mode string, audioOffsetMS float64, closeSilentMouth bool) (*BinaryOrJSONResult, error) {
	if mode == "" {
		mode = "light"
	}
	// 预先将 vocals 物化为字节切片，保证既可用于 /v1/process 又可二次安全传给 ReplaceAudio 混回音轨
	var vocalCopy *FilePart
	if vocals != nil {
		data := vocals.Data
		if len(data) == 0 && vocals.Reader != nil {
			readBytes, err := io.ReadAll(io.LimitReader(vocals.Reader, 256*1024*1024))
			if err != nil {
				return nil, fmt.Errorf("读取数字人驱动音频失败: %w", err)
			}
			data = readBytes
		}
		name := vocals.Filename
		if name == "" {
			name = "vocals.wav"
		}
		vocalCopy = &FilePart{Filename: name, Data: data}
	}

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if err := writeFilePart(mw, "video", video); err != nil {
		return nil, err
	}
	if vocalCopy != nil {
		if err := writeFilePart(mw, "vocals", *vocalCopy); err != nil {
			return nil, err
		}
	}
	_ = mw.WriteField("mode", mode)
	if audioOffsetMS != 0 {
		_ = mw.WriteField("audio_offset_ms", strconv.FormatFloat(audioOffsetMS, 'f', 2, 64))
	}
	_ = mw.WriteField("close_silent_mouth", strconv.FormatBool(closeSilentMouth))
	_ = mw.Close()

	release, err := c.getSlotGate().Acquire(ctx, "lipsync", "口型同步引擎")
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.LipsyncURL+"/v1/process", bytes.NewReader(buf.Bytes()))
	if err != nil {
		release()
		return nil, err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := c.videoClient.Do(req)
	if err != nil {
		release()
		return nil, err
	}
	lipRes, err := decodeBinaryOrJSON(resp, 512*1024*1024)
	release()
	if err != nil {
		return nil, err
	}
	// 仅在传入外部配音且口型服务成功返回 MP4 时，调用 ReplaceAudio 混回原声音轨
	if vocalCopy != nil && len(vocalCopy.Data) > 0 && lipRes.IsBinary && len(lipRes.BinaryData) > 0 {
		if c.cfg.SubtitleURL == "" {
			return nil, fmt.Errorf("数字人口型视频混回音轨失败: 未配置 SRVOR_SUBTITLE_URL")
		}
		muxed, err := c.ReplaceAudio(ctx, FilePart{Filename: "lipsync.mp4", Data: lipRes.BinaryData}, *vocalCopy, 0.0)
		if err != nil {
			return nil, fmt.Errorf("数字人口型视频混回原声音轨失败: %w", err)
		}
		if !muxed.IsBinary || len(muxed.BinaryData) == 0 {
			return nil, fmt.Errorf("数字人口型混回音轨返回非二进制 MP4 (content-type=%s)", muxed.ContentType)
		}
		if muxed.Headers == nil {
			muxed.Headers = map[string]string{}
		}
		muxed.Headers["X-Audio-Muxed"] = "true"
		return muxed, nil
	}
	return lipRes, nil
}

// ==================== srvor-subtitle (:29196) CPU 多模态侧车 ====================

// normalizeSubtitleLangs 确保传给 :29196 字幕侧车的 langs 严格落在 {zh, en} 白名单内，避免 "auto" 触发 400。
func normalizeSubtitleLangs(langs string) string {
	trimmed := strings.ToLower(strings.TrimSpace(langs))
	if trimmed == "auto" {
		return "zh,en"
	}
	seen := make(map[string]struct{}, 2)
	allowed := make([]string, 0, 2)
	for _, part := range strings.Split(trimmed, ",") {
		lang := strings.TrimSpace(part)
		if lang != "zh" && lang != "en" {
			continue
		}
		if _, exists := seen[lang]; exists {
			continue
		}
		seen[lang] = struct{}{}
		allowed = append(allowed, lang)
	}
	if len(allowed) > 0 {
		return strings.Join(allowed, ",")
	}
	return "zh"
}

// ExtractSubtitles 调用 Faster-Whisper-Small 提取带时间戳字幕与转写文本（同时服务于 F1 中文 STT）。
func (c *Client) ExtractSubtitles(ctx context.Context, media FilePart, langs, prompt string, refine bool) (map[string]any, error) {
	langs = normalizeSubtitleLangs(langs)
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if err := writeFilePart(mw, "video", media); err != nil {
		return nil, err
	}
	_ = mw.WriteField("langs", langs)
	if prompt != "" {
		_ = mw.WriteField("prompt", prompt)
	}
	_ = mw.WriteField("refine", strconv.FormatBool(refine))
	_ = mw.Close()
	return c.postMultipartJSON(ctx, c.cfg.SubtitleURL+"/v1/subtitles/extract", mw.FormDataContentType(), buf.Bytes())
}

// BurnSubtitles 烧录硬字幕（传入 cuesJSON 时调用 burn-cues，否则自动识别并烧录）。
func (c *Client) BurnSubtitles(ctx context.Context, video FilePart, cuesJSON, subtitleConfig, langs string) (*BinaryOrJSONResult, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if err := writeFilePart(mw, "video", video); err != nil {
		return nil, err
	}
	endpoint := c.cfg.SubtitleURL + "/v1/subtitles/burn"
	if cuesJSON != "" {
		endpoint = c.cfg.SubtitleURL + "/v1/subtitles/burn-cues"
		_ = mw.WriteField("cues_json", cuesJSON)
	} else {
		_ = mw.WriteField("langs", normalizeSubtitleLangs(langs))
	}
	if subtitleConfig != "" {
		_ = mw.WriteField("subtitle_config", subtitleConfig)
	}
	_ = mw.Close()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(buf.Bytes()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := c.videoClient.Do(req)
	if err != nil {
		return nil, err
	}
	return decodeBinaryOrJSON(resp, 512*1024*1024)
}

// RemoveBackground 调用 /v1/image/rmbg 智能抠图（支持透明背景或自定义 bg_color）。
func (c *Client) RemoveBackground(ctx context.Context, img FilePart, bgColor string) (*BinaryOrJSONResult, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if err := writeFilePart(mw, "image", img); err != nil {
		return nil, err
	}
	if bgColor != "" {
		_ = mw.WriteField("bg_color", bgColor)
	}
	_ = mw.Close()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.SubtitleURL+"/v1/image/rmbg", bytes.NewReader(buf.Bytes()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	return decodeBinaryOrJSON(resp, 64*1024*1024)
}

// GenerateWhiteModel 调用 /v1/whitemodel/generate 提取人体白模/粘土动作视频。
func (c *Client) GenerateWhiteModel(ctx context.Context, video FilePart, mode string, duration float64, keepAudio bool, stride int) (map[string]any, error) {
	if mode == "" {
		mode = "subject_clay"
	}
	if stride <= 0 {
		stride = 3
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if err := writeFilePart(mw, "video", video); err != nil {
		return nil, err
	}
	_ = mw.WriteField("mode", mode)
	_ = mw.WriteField("duration", strconv.FormatFloat(duration, 'f', 2, 64))
	_ = mw.WriteField("keep_audio", strconv.FormatBool(keepAudio))
	_ = mw.WriteField("stride", strconv.Itoa(stride))
	_ = mw.Close()
	return c.postMultipartJSON(ctx, c.cfg.SubtitleURL+"/v1/whitemodel/generate", mw.FormDataContentType(), buf.Bytes())
}

// ExtractLastFrame 提取视频尾帧 PNG，供连续导演分镜续写。
func (c *Client) ExtractLastFrame(ctx context.Context, video FilePart) (*BinaryOrJSONResult, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if err := writeFilePart(mw, "video", video); err != nil {
		return nil, err
	}
	_ = mw.Close()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.SubtitleURL+"/v1/media/last-frame", bytes.NewReader(buf.Bytes()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	return decodeBinaryOrJSON(resp, 32*1024*1024)
}

// ReplaceAudio 为视频替换配音轨并支持按比例保留原环境声（ambient_volume）。
func (c *Client) ReplaceAudio(ctx context.Context, video, audio FilePart, ambientVolume float64) (*BinaryOrJSONResult, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if err := writeFilePart(mw, "video", video); err != nil {
		return nil, err
	}
	if err := writeFilePart(mw, "audio", audio); err != nil {
		return nil, err
	}
	_ = mw.WriteField("ambient_volume", strconv.FormatFloat(ambientVolume, 'f', 2, 64))
	_ = mw.Close()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.SubtitleURL+"/v1/media/replace-audio", bytes.NewReader(buf.Bytes()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := c.videoClient.Do(req)
	if err != nil {
		return nil, err
	}
	return decodeBinaryOrJSON(resp, 512*1024*1024)
}

// UnderstandMedia 调用 /v1/media/understand 执行抽帧 + ASR + Qwen3.8 视觉理解（短剧拆解与视频分析）。
func (c *Client) UnderstandMedia(ctx context.Context, media FilePart, maxFrames int, lang string) (map[string]any, error) {
	if maxFrames <= 0 {
		maxFrames = 8
	}
	if lang == "" {
		lang = "auto"
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if err := writeFilePart(mw, "file", media); err != nil {
		return nil, err
	}
	_ = mw.WriteField("max_frames", strconv.Itoa(maxFrames))
	_ = mw.WriteField("frame_mode", "uniform")
	_ = mw.WriteField("lang", lang)
	_ = mw.Close()
	return c.postMultipartJSON(ctx, c.cfg.SubtitleURL+"/v1/media/understand", mw.FormDataContentType(), buf.Bytes())
}

// ComposeMTV 调用 /v1/mtv/compose 合成多镜头卡点转场与歌词 MTV 视频。
func (c *Client) ComposeMTV(ctx context.Context, audio FilePart, clips []FilePart, transition, lyrics string, burnLyrics bool) (*BinaryOrJSONResult, error) {
	if transition == "" {
		transition = "fade_black"
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if err := writeFilePart(mw, "audio", audio); err != nil {
		return nil, err
	}
	for _, clip := range clips {
		if err := writeFilePart(mw, "clips", clip); err != nil {
			return nil, err
		}
	}
	_ = mw.WriteField("duration_mode", "full_song")
	_ = mw.WriteField("transition", transition)
	_ = mw.WriteField("burn_lyrics", strconv.FormatBool(burnLyrics))
	if lyrics != "" {
		_ = mw.WriteField("lyrics", lyrics)
	}
	_ = mw.Close()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.SubtitleURL+"/v1/mtv/compose", bytes.NewReader(buf.Bytes()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := c.videoClient.Do(req)
	if err != nil {
		return nil, err
	}
	return decodeBinaryOrJSON(resp, 512*1024*1024)
}
