package srvor

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
)

// GenerateZImage 调用 Z-Image-Turbo (:29103) 文生图；强制自动补齐 9 步与 0.0 引导以防退化至 50 步。
func (c *Client) GenerateZImage(ctx context.Context, req ZImageRequest) (*ImageGenResponse, error) {
	if req.Model == "" {
		req.Model = "Z-Image-Turbo"
	}
	if req.N <= 0 {
		req.N = 1
	}
	if req.Size == "" {
		req.Size = "1024x1024"
	}
	if req.NumInferenceSteps <= 0 {
		req.NumInferenceSteps = 9
	}
	// Z-Image-Turbo 蒸馏权重严格要求 guidance_scale = 0.0
	req.GuidanceScale = 0.0
	if req.ResponseFormat == "" {
		req.ResponseFormat = "b64_json"
	}
	if req.OutputFormat == "" {
		req.OutputFormat = "png"
	}

	bodyBytes, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	release, err := c.getSlotGate().Acquire(ctx, "npu2_image", "Z-Image 图像引擎")
	if err != nil {
		return nil, err
	}
	defer release()
	endpoint := c.cfg.T2IURL + "/v1/images/generations"
	doPost := func() (*http.Response, error) {
		return c.doWithRetry(ctx, c.httpClient, func() (*http.Request, error) {
			r, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
			if err != nil {
				return nil, err
			}
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Authorization", "Bearer EMPTY")
			return r, nil
		}, 2)
	}
	resp, err := doPost()
	if err != nil && isUpstreamUnreachableErr(err) {
		switched, friendlyErr := c.ensureNPU2Mode(ctx, "dual-resident", "z_image", "Z-Image-Turbo (:29103)")
		if friendlyErr != nil {
			return nil, friendlyErr
		}
		if switched {
			if resp, err = doPost(); err != nil {
				return nil, fmt.Errorf("已切换至 Z-Image-Turbo (:29103) 但生成仍失败: %w", err)
			}
		}
	}
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024*1024))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("Z-Image-Turbo 返回 %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var out ImageGenResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("解析 Z-Image-Turbo 响应失败: %w", err)
	}
	return &out, nil
}

// EditQwenImage 调用 Qwen-Image-Edit-2511 (:29105) 支持 1~4 张参考图与 LoRA（如 2K 超分 / 多视角）。
func (c *Client) EditQwenImage(ctx context.Context, req QwenEditRequest) (*ImageGenResponse, error) {
	if len(req.Images) == 0 || len(req.Images) > 4 {
		return nil, fmt.Errorf("Qwen-Image-Edit-2511 仅支持 1~4 张参考图，当前为 %d 张", len(req.Images))
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("model", "Qwen-Image-Edit-2511")
	_ = mw.WriteField("prompt", req.Prompt)
	n := req.N
	if n <= 0 {
		n = 1
	}
	_ = mw.WriteField("n", strconv.Itoa(n))
	size := req.Size
	if size == "" {
		size = "auto"
	}
	_ = mw.WriteField("size", size)
	_ = mw.WriteField("response_format", "b64_json")
	_ = mw.WriteField("output_format", "png")
	if req.Seed != nil {
		_ = mw.WriteField("seed", strconv.FormatInt(*req.Seed, 10))
	}
	if req.NumInferenceSteps != nil {
		_ = mw.WriteField("num_inference_steps", strconv.Itoa(*req.NumInferenceSteps))
	}
	if req.GuidanceScale != nil {
		_ = mw.WriteField("guidance_scale", strconv.FormatFloat(*req.GuidanceScale, 'f', -1, 64))
	}
	if req.NegativePrompt != "" {
		_ = mw.WriteField("negative_prompt", req.NegativePrompt)
	}
	if req.LoRA != nil {
		loraJSON, _ := json.Marshal(req.LoRA)
		_ = mw.WriteField("lora", string(loraJSON))
	}
	for i, img := range req.Images {
		if img.Filename == "" {
			img.Filename = fmt.Sprintf("ref_%d.png", i+1)
		}
		if err := writeFilePart(mw, "image", img); err != nil {
			return nil, err
		}
	}
	if err := mw.Close(); err != nil {
		return nil, err
	}

	release, err := c.getSlotGate().Acquire(ctx, "qwen_edit", "Qwen-Edit 图像引擎")
	if err != nil {
		return nil, err
	}
	defer release()
	endpoint := c.cfg.I2IURL + "/v1/images/edits"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(buf.Bytes()))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", mw.FormDataContentType())
	httpReq.Header.Set("Authorization", "Bearer EMPTY")

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024*1024))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("Qwen-Image-Edit 返回 %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var out ImageGenResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("解析 Qwen-Image-Edit 响应失败: %w", err)
	}
	return &out, nil
}

// UpscaleImage2K 快捷调用 Qwen-Image-Edit-2511 + qwen2511-upscale-2k LoRA 实现 2K 无损超分。
// 根据输入图像实际宽高按长边 2048（32 像素对齐）换算目标分辨率；若 2048 档报错则自动降档至长边 1536 重试一次。
func (c *Client) UpscaleImage2K(ctx context.Context, img FilePart, prompt string) (*ImageGenResponse, error) {
	if strings.TrimSpace(prompt) == "" {
		prompt = "高清无损放大修复至2K超清细节，保持人物五官、构图与原始材质完全一致"
	}
	size2K := calcUpscaleAlignedSize(img.Data, 2048)
	baseReq := QwenEditRequest{
		Prompt: prompt,
		Images: []FilePart{img},
		Size:   size2K,
		LoRA: &LoRAConfig{
			Name:      "qwen2511-upscale-2k",
			LocalPath: LoRAUpscale2KPath,
			Scale:     0.9,
		},
	}
	resp, err := c.EditQwenImage(ctx, baseReq)
	if err != nil && ctx.Err() == nil {
		size1536 := calcUpscaleAlignedSize(img.Data, 1536)
		baseReq.Size = size1536
		if fallbackResp, fallbackErr := c.EditQwenImage(ctx, baseReq); fallbackErr == nil {
			return fallbackResp, nil
		} else {
			return nil, fmt.Errorf("2K 超分失败(%s): %v; 降档重试(%s)亦失败: %w", size2K, err, size1536, fallbackErr)
		}
	}
	return resp, err
}

func calcUpscaleAlignedSize(imgBytes []byte, targetLong int) string {
	if targetLong < 32 {
		targetLong = 2048
	}
	targetLong = (targetLong / 32) * 32
	cfg, _, err := image.DecodeConfig(bytes.NewReader(imgBytes))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return fmt.Sprintf("%dx%d", targetLong, targetLong)
	}
	align32 := func(v float64) int {
		n := int(math.Round(v/32.0)) * 32
		if n < 32 {
			return 32
		}
		if n > targetLong {
			return targetLong
		}
		return n
	}
	if cfg.Width >= cfg.Height {
		return fmt.Sprintf("%dx%d", targetLong, align32(float64(cfg.Height)*float64(targetLong)/float64(cfg.Width)))
	}
	return fmt.Sprintf("%dx%d", align32(float64(cfg.Width)*float64(targetLong)/float64(cfg.Height)), targetLong)
}

// GenerateH3Image4K 按需调用 MiniMax-H3-Image (:29106)，严格不传 negative_prompt 及非 1.0 guidance_scale。
func (c *Client) GenerateH3Image4K(ctx context.Context, prompt, size string, seed *int64) (*ImageGenResponse, error) {
	if size == "" {
		size = "2048x2048"
	}
	payload := map[string]any{
		"model":           "MiniMax-H3-Image",
		"prompt":          prompt,
		"n":               1,
		"size":            size,
		"response_format": "b64_json",
		"output_format":   "png",
	}
	if seed != nil {
		payload["seed"] = *seed
	}
	bodyBytes, _ := json.Marshal(payload)
	release, err := c.getSlotGate().Acquire(ctx, "npu2_image", "MiniMax-H3 4K 图像引擎")
	if err != nil {
		return nil, err
	}
	defer release()
	endpoint := c.cfg.H3ImageURL + "/v1/images/generations"
	doPost := func() (*http.Response, error) {
		// 经 doWithRetry 发起请求，使 502/503 错误能够归一化为上游不可达错误并触发 NPU 2 自动切卡
		return c.doWithRetry(ctx, c.httpClient, func() (*http.Request, error) {
			req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
			if err != nil {
				return nil, err
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer EMPTY")
			return req, nil
		}, 2)
	}
	resp, err := doPost()
	if err != nil && isUpstreamUnreachableErr(err) {
		switched, friendlyErr := c.ensureNPU2Mode(ctx, "h3-image-4k", "h3_image", "MiniMax-H3-Image (:29106)")
		if friendlyErr != nil {
			return nil, friendlyErr
		}
		if switched {
			if resp, err = doPost(); err != nil {
				return nil, fmt.Errorf("已切换至 MiniMax-H3-Image (:29106) 但生成仍失败: %w", err)
			}
		}
	}
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024*1024))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("MiniMax-H3-Image 返回 %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var out ImageGenResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
