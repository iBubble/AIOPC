package srvor

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// AvatarGenerateRequest 描述对本地活体数字人双引擎服务 opc-avatar (:29132/v1/avatar/generate) 的生成请求。
type AvatarGenerateRequest struct {
	Image      FilePart
	Audio      FilePart
	Engine     string // echomimic_v3 (默认) | ditto_fullhead
	Prompt     string
	FPS        int    // 默认 24
	Resolution string // 512p (默认) | 720p | 480p
	NumSteps   int    // 默认 8
	Seed       *int64
	Emo        int // 默认 4
}

func (c *Client) avatarEngineBaseURL() string {
	base := strings.TrimRight(strings.TrimSpace(c.cfg.AvatarEngineURL), "/")
	if base == "" {
		return "http://127.0.0.1:29132"
	}
	return base
}

// GenerateLivingAvatar 调用本地常驻活体数字人引擎 (:29132/v1/avatar/generate)，
// 支持 EchoMimicV3-Flash-Pro（活体半身手势/头部/眨眼/口型）与 Ditto 6DoF Full-Head（极速全头）。
func (c *Client) GenerateLivingAvatar(ctx context.Context, req AvatarGenerateRequest) (*BinaryOrJSONResult, error) {
	if len(req.Image.Data) == 0 && req.Image.Reader == nil {
		return nil, fmt.Errorf("活体数字人生成缺少人像图片 image")
	}
	if len(req.Audio.Data) == 0 && req.Audio.Reader == nil {
		return nil, fmt.Errorf("活体数字人生成缺少驱动音频 audio")
	}
	engine := strings.ToLower(strings.TrimSpace(req.Engine))
	if engine == "" {
		engine = "echomimic_v3"
	}
	fps := req.FPS
	if fps <= 0 {
		fps = 24
	}
	resolution := strings.ToLower(strings.TrimSpace(req.Resolution))
	if resolution == "" {
		resolution = "512p"
	}
	numSteps := req.NumSteps
	if numSteps <= 0 {
		numSteps = 8
	}
	emo := req.Emo
	if emo <= 0 {
		emo = 4
	}

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if err := writeFilePart(mw, "image", req.Image); err != nil {
		return nil, err
	}
	if err := writeFilePart(mw, "audio", req.Audio); err != nil {
		return nil, err
	}
	_ = mw.WriteField("engine", engine)
	if strings.TrimSpace(req.Prompt) != "" {
		_ = mw.WriteField("prompt", strings.TrimSpace(req.Prompt))
	}
	_ = mw.WriteField("fps", strconv.Itoa(fps))
	_ = mw.WriteField("resolution", resolution)
	_ = mw.WriteField("num_steps", strconv.Itoa(numSteps))
	if req.Seed != nil {
		_ = mw.WriteField("seed", strconv.FormatInt(*req.Seed, 10))
	}
	_ = mw.WriteField("emo", strconv.Itoa(emo))
	if err := mw.Close(); err != nil {
		return nil, err
	}

	endpoint := c.avatarEngineBaseURL() + "/v1/avatar/generate"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(buf.Bytes()))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := c.videoClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("调用活体数字人引擎失败: %w", err)
	}
	res, err := decodeBinaryOrJSON(resp, 512*1024*1024)
	if err != nil {
		return nil, err
	}
	if res.Headers == nil {
		res.Headers = map[string]string{}
	}
	// 规范回填三项核心响应头键名，方便调用方统一读取
	for _, k := range []string{"X-Avatar-Engine", "X-Avatar-Elapsed-Ms", "X-Avatar-Duration"} {
		if v := resp.Header.Get(k); v != "" {
			res.Headers[k] = v
		}
	}
	return res, nil
}

// AvatarEngineHealth 探活本地活体数字人双引擎服务 (:29132/healthz)。
func (c *Client) AvatarEngineHealth(ctx context.Context) (map[string]any, error) {
	endpoint := c.avatarEngineBaseURL() + "/healthz"
	probeCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	cli := &http.Client{Timeout: 3 * time.Second}
	resp, err := cli.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("活体数字人引擎健康检查返回 %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("解析活体数字人引擎健康响应失败: %w", err)
	}
	return out, nil
}
