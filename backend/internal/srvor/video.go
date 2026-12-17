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
)

// GenerateH3VideoSync 调用 MiniMax-H3 (:29102/v1/videos/sync)，严格按契约区分单图 input_reference 与多图 input_references，
// fl2va 双图自动注入 frame_indices:[0,-1]，启用 Turbo 时省略 sampler_mode，并直接接收 video/mp4 二进制流。
func (c *Client) GenerateH3VideoSync(ctx context.Context, req H3VideoRequest) (*H3VideoResult, error) {
	task := strings.TrimSpace(req.Task)
	if task == "" {
		task = "t2va"
	}
	if task != "t2va" && task != "fl2va" && task != "ref2va" {
		return nil, fmt.Errorf("不支持的 MiniMax-H3 task 类型: %s", task)
	}
	fps := req.FPS
	if fps <= 0 {
		fps = 24
	}
	duration := req.Duration
	if duration <= 0 {
		duration = 6
	}

	// 处理 Turbo LoRA 加速配置（启用 Turbo 时必须省略 sampler_mode）
	lora := req.LoRA
	steps := req.NumInferenceSteps
	flowShift := req.FlowShift
	audioFlowShift := req.AudioFlowShift
	usingTurbo := false
	switch req.TurboMode {
	case "fl2v_turbo4":
		// KUNGONG MiniMax-H3 Turbo 4 步实测强制三参数契约：5 sigma 点 (=4次denoiser)、flow_shift=6、audio_flow_shift=3
		usingTurbo = true
		if steps <= 0 || steps == 4 {
			steps = 5
		}
		if flowShift <= 0 {
			flowShift = 6.0
		}
		if audioFlowShift <= 0 {
			audioFlowShift = 3.0
		}
		lora = &LoRAConfig{Name: "turbo4", LocalPath: TurboFL2V4StepPath}
	case "ref2v_turbo8":
		// KUNGONG MiniMax-H3 Turbo 8 步实测强制三参数契约：9 sigma 点 (=8次denoiser)、flow_shift=6、audio_flow_shift=3
		usingTurbo = true
		if steps <= 0 || steps == 8 {
			steps = 9
		}
		if flowShift <= 0 {
			flowShift = 6.0
		}
		if audioFlowShift <= 0 {
			audioFlowShift = 3.0
		}
		lora = &LoRAConfig{Name: "turbo8", LocalPath: TurboRef2V8StepPath}
	default:
		if steps <= 0 {
			steps = 25
		}
	}

	extra := map[string]any{
		"task":     task,
		"duration": duration,
	}
	if audioFlowShift > 0 {
		extra["audio_flow_shift"] = audioFlowShift
	} else {
		extra["audio_flow_shift"] = 5.0
	}
	if !usingTurbo {
		mode := req.SamplerMode
		if mode == "" {
			mode = "default"
		}
		extra["sampler_mode"] = mode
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
	if req.Width > 0 && req.Height > 0 {
		_ = mw.WriteField("width", strconv.Itoa(req.Width))
		_ = mw.WriteField("height", strconv.Itoa(req.Height))
	} else {
		ratio := req.AspectRatio
		if ratio == "" {
			ratio = "16:9"
		}
		shortEdge := req.ShortEdge
		if shortEdge <= 0 {
			shortEdge = 768
		}
		_ = mw.WriteField("aspect_ratio", ratio)
		_ = mw.WriteField("short_edge", strconv.Itoa(shortEdge))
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
