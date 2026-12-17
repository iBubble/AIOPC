package srvor

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
)

const (
	minimaxH3FixedFPS     = 24
	minimaxH3MinDuration  = 4
	minimaxH3MaxDuration  = 15
	minimaxH3ShortEdge    = 768
	minimaxH3MaxPixels    = 768 * 1344
	minimaxH3DefaultShift = 12.0
	minimaxH3AudioShift   = 3.0
)

// normalizeH3SamplerMode 强制将采样器规范为 MiniMax-H3 仅支持的 euler / res_multistep，杜绝 'default' 触发 500。
func normalizeH3SamplerMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "euler":
		return "euler"
	case "res_multistep":
		return "res_multistep"
	default:
		return "res_multistep"
	}
}

// resolveH3CanvasFromShortEdge 将非 768 的短边（如 540/480/1080）换算为 32 像素对齐的显式宽高，
// 避免触发 MiniMax-H3 target.short_edge must be 768 的硬校验错误。
func resolveH3CanvasFromShortEdge(aspectRatio string, shortEdge int) (int, int, bool) {
	if shortEdge <= 0 || shortEdge == minimaxH3ShortEdge {
		return 0, 0, false
	}
	r := strings.ToLower(strings.TrimSpace(aspectRatio))
	if r == "" || r == "adaptive" {
		return 0, 0, false
	}
	var ratio float64
	switch r {
	case "16:9":
		ratio = 16.0 / 9.0
	case "9:16":
		ratio = 9.0 / 16.0
	case "1:1":
		ratio = 1.0
	case "4:3":
		ratio = 4.0 / 3.0
	case "3:4":
		ratio = 3.0 / 4.0
	case "21:9":
		ratio = 21.0 / 9.0
	default:
		parts := strings.Split(r, ":")
		if len(parts) != 2 {
			return 0, 0, false
		}
		a, err1 := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
		b, err2 := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
		if err1 != nil || err2 != nil || a <= 0 || b <= 0 {
			return 0, 0, false
		}
		ratio = a / b
	}
	if ratio < 0.25 || ratio > 4.0 {
		return 0, 0, false
	}
	var w, h float64
	if ratio >= 1.0 {
		h = float64(shortEdge)
		w = h * ratio
	} else {
		w = float64(shortEdge)
		h = w / ratio
	}
	if area := w * h; area > minimaxH3MaxPixels {
		scale := math.Sqrt(minimaxH3MaxPixels / area)
		w *= scale
		h *= scale
	}
	align32 := func(v float64) int {
		n := int(math.Round(v/32.0)) * 32
		if n < 256 {
			n = 256
		}
		return n
	}
	return align32(w), align32(h), true
}

// GenerateH3VideoSync 调用 MiniMax-H3 (:29102/v1/videos/sync)，严格按 KUNGONG 原厂契约校准 fps/duration/turbo/sampler_mode/画布，
// 区分单图 input_reference 与多图 input_references，fl2va 双图自动注入 frame_indices:[0,-1]，并直接接收 video/mp4 二进制流。
func (c *Client) GenerateH3VideoSync(ctx context.Context, req H3VideoRequest) (*H3VideoResult, error) {
	task := strings.ToLower(strings.TrimSpace(req.Task))
	if task == "" {
		task = "t2va"
	}
	if task != "t2va" && task != "fl2va" && task != "ref2va" {
		return nil, fmt.Errorf("不支持的 MiniMax-H3 task 类型: %s", task)
	}
	// MiniMax-H3 底层硬校验：输出帧率严格固定为 24fps，时长严格限定在 [4, 15] 秒
	fps := minimaxH3FixedFPS
	duration := req.Duration
	if duration <= 0 {
		duration = 6
	}
	if duration < minimaxH3MinDuration {
		duration = minimaxH3MinDuration
	}
	if duration > minimaxH3MaxDuration {
		duration = minimaxH3MaxDuration
	}

	// 按 task 规范化 TurboMode：t2va 严禁挂载 Turbo LoRA，fl2va/ref2va 错配时自动纠偏
	turboMode := strings.ToLower(strings.TrimSpace(req.TurboMode))
	switch task {
	case "t2va":
		if turboMode != "" {
			turboMode = ""
			if req.NumInferenceSteps <= 9 {
				req.NumInferenceSteps = 25
			}
		}
	case "fl2va":
		if turboMode == "ref2v_turbo8" {
			turboMode = "fl2v_turbo4"
		}
	case "ref2va":
		if turboMode == "fl2v_turbo4" {
			turboMode = "ref2v_turbo8"
		}
	}

	// 处理 Turbo LoRA 加速配置（启用 Turbo 时必须省略 sampler_mode，并无条件锁死三参数契约）
	lora := req.LoRA
	steps := req.NumInferenceSteps
	flowShift := req.FlowShift
	audioFlowShift := req.AudioFlowShift
	usingTurbo := false
	switch turboMode {
	case "fl2v_turbo4", "fl2v_4step":
		// KUNGONG MiniMax-H3 Turbo 4 步强制契约：5 sigma 点 (=4次denoiser)、flow_shift=6、audio_flow_shift=3
		usingTurbo = true
		steps = 5
		flowShift = 6.0
		audioFlowShift = 3.0
		lora = &LoRAConfig{Name: "turbo4", LocalPath: TurboFL2V4StepPath}
	case "ref2v_turbo8", "ref2v_8step":
		// KUNGONG MiniMax-H3 Turbo 8 步强制契约：9 sigma 点 (=8次denoiser)、flow_shift=6、audio_flow_shift=3
		usingTurbo = true
		steps = 9
		flowShift = 6.0
		audioFlowShift = 3.0
		lora = &LoRAConfig{Name: "turbo8", LocalPath: TurboRef2V8StepPath}
	default:
		if steps <= 0 {
			steps = 25
		}
		if flowShift <= 0 {
			flowShift = minimaxH3DefaultShift
		}
		if audioFlowShift <= 0 {
			audioFlowShift = minimaxH3AudioShift
		}
	}

	extra := map[string]any{
		"task":             task,
		"duration":         duration,
		"audio_flow_shift": audioFlowShift,
	}
	if !usingTurbo {
		extra["sampler_mode"] = normalizeH3SamplerMode(req.SamplerMode)
	}
	// fl2va 上传首尾帧 2 张图时必须传入 frame_indices: [0, -1]
	if task == "fl2va" && len(req.InputImages) == 2 {
		extra["frame_indices"] = []int{0, -1}
	}
	extraJSON, _ := json.Marshal(extra)

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("prompt", req.Prompt)
	_ = mw.WriteField("fps", strconv.Itoa(fps))
	_ = mw.WriteField("num_inference_steps", strconv.Itoa(steps))
	if flowShift > 0 {
		_ = mw.WriteField("flow_shift", strconv.FormatFloat(flowShift, 'f', -1, 64))
	}
	outW, outH := req.Width, req.Height
	if outW > 0 && outH > 0 {
		outW = max(256, (outW/32)*32)
		outH = max(256, (outH/32)*32)
		_ = mw.WriteField("width", strconv.Itoa(outW))
		_ = mw.WriteField("height", strconv.Itoa(outH))
	} else if cw, ch, ok := resolveH3CanvasFromShortEdge(req.AspectRatio, req.ShortEdge); ok {
		_ = mw.WriteField("width", strconv.Itoa(cw))
		_ = mw.WriteField("height", strconv.Itoa(ch))
	} else {
		ratio := req.AspectRatio
		if ratio == "" {
			ratio = "16:9"
		}
		_ = mw.WriteField("aspect_ratio", ratio)
		_ = mw.WriteField("short_edge", strconv.Itoa(minimaxH3ShortEdge))
	}
	if req.Seed != nil {
		_ = mw.WriteField("seed", strconv.FormatInt(*req.Seed, 10))
	}
	if req.NegativePrompt != "" {
		_ = mw.WriteField("negative_prompt", req.NegativePrompt)
	}
	if req.GenerateSound != nil {
		_ = mw.WriteField("generate_sound", strconv.FormatBool(*req.GenerateSound))
	}
	_ = mw.WriteField("extra_params", string(extraJSON))

	if req.AudioReferenceURL != "" {
		audioRefJSON, _ := json.Marshal(map[string]string{"audio_url": req.AudioReferenceURL})
		_ = mw.WriteField("audio_reference", string(audioRefJSON))
	}
	if lora != nil {
		loraJSON, _ := json.Marshal(lora)
		_ = mw.WriteField("lora", string(loraJSON))
	}

	// 严格按数量区分参考图表单字段：单图 input_reference，多图重复 input_references
	if task != "t2va" {
		if len(req.InputImages) == 1 {
			if err := writeFilePart(mw, "input_reference", req.InputImages[0]); err != nil {
				return nil, err
			}
		} else if len(req.InputImages) >= 2 {
			for i, img := range req.InputImages {
				if img.Filename == "" {
					img.Filename = fmt.Sprintf("ref_%d.png", i+1)
				}
				if err := writeFilePart(mw, "input_references", img); err != nil {
					return nil, err
				}
			}
		}
	}
	if err := mw.Close(); err != nil {
		return nil, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.VideoURL+"/v1/videos/sync", bytes.NewReader(buf.Bytes()))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", mw.FormDataContentType())
	httpReq.Header.Set("Authorization", "Bearer EMPTY")

	resp, err := c.videoClient.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	// 上限 512 MiB
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024*1024))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("MiniMax-H3 返回 %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	return &H3VideoResult{
		MP4Bytes:       raw,
		InferenceTimeS: resp.Header.Get("X-Inference-Time-S"),
		PeakMemoryMB:   resp.Header.Get("X-Peak-Memory-MB"),
		RequestID:      resp.Header.Get("X-Request-Id"),
	}, nil
}
