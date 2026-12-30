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

	DefaultH3LoRADir   = "/mnt/data/srvor/weights/loras/minimax-h3"
	h3MaxRefImages     = 9
	h3MaxRefVideos     = 3
	h3MaxRefAudios     = 3
	h3MaxRefTotal      = 12
	h3MaxRefVideoBytes = 50 << 20
)

// TestedH3PEFTLoRAs 列出宿主机制造/推理容器 /mnt/data/srvor/weights/loras/minimax-h3 下已测 PEFT LoRA。
var TestedH3PEFTLoRAs = []string{
	"h3-turbo4-v12",
	"h3-turbo8-fl2v-v12",
	"h3-turbo8-ref2v-v11",
	"h3-dance-motion",
	"h3-fight-flow",
	"h3-realism-slider",
	"h3-locked-stab",
	"h3-bullet-time",
	"h3-age-slider",
	"h3-camera-orbit",
	"h3-cinematic-grade",
}

// ResolveH3LoRAConfig 根据 LoRA ID/名称构造单路 LoRA JSON 对象，默认指向 /mnt/data/srvor/weights/loras/minimax-h3/<id>。
func ResolveH3LoRAConfig(loraID string, scale float64) *LoRAConfig {
	id := strings.TrimSpace(loraID)
	if id == "" {
		return nil
	}
	if scale <= 0 {
		scale = 1.0
	}
	switch strings.ToLower(id) {
	case "turbo4", "fl2v_turbo4", "fl2v_4step":
		return &LoRAConfig{Name: "turbo4", LocalPath: TurboFL2V4StepPath, Scale: scale}
	case "turbo8", "ref2v_turbo8", "ref2v_8step":
		return &LoRAConfig{Name: "turbo8", LocalPath: TurboRef2V8StepPath, Scale: scale}
	default:
		return &LoRAConfig{Name: id, LocalPath: DefaultH3LoRADir + "/" + id, Scale: scale}
	}
}

// ValidateH3RefInputs 校验 :29102 Ref2VA 多模态参考输入上限（<=9图 + <=3视 + <=3音，总 <=12，视频 MP4/MOV <=50MB）。
func ValidateH3RefInputs(images, videos, audios []FilePart) error {
	if len(images) > h3MaxRefImages {
		return fmt.Errorf("Ref2VA 参考图片不能超过 %d 张（当前 %d）", h3MaxRefImages, len(images))
	}
	if len(videos) > h3MaxRefVideos {
		return fmt.Errorf("Ref2VA 参考视频不能超过 %d 段（当前 %d）", h3MaxRefVideos, len(videos))
	}
	if len(audios) > h3MaxRefAudios {
		return fmt.Errorf("Ref2VA 参考音频不能超过 %d 段（当前 %d）", h3MaxRefAudios, len(audios))
	}
	total := len(images) + len(videos) + len(audios)
	if total > h3MaxRefTotal {
		return fmt.Errorf("Ref2VA 多模态参考文件总数不能超过 %d（当前 %d）", h3MaxRefTotal, total)
	}
	for i, v := range videos {
		name := strings.ToLower(strings.TrimSpace(v.Filename))
		if name != "" && !strings.HasSuffix(name, ".mp4") && !strings.HasSuffix(name, ".mov") {
			return fmt.Errorf("第 %d 个参考视频格式仅支持 MP4/MOV: %s", i+1, v.Filename)
		}
		if len(v.Data) > h3MaxRefVideoBytes {
			return fmt.Errorf("第 %d 个参考视频大小超过 50MB 上限 (%d bytes)", i+1, len(v.Data))
		}
	}
	return nil
}

// InjectRefPromptTokens 在提示词中自动注入规范标记 <Picture 1..N>、<Video 1..3>、<Audio 1..3>，避免重复注入。
func InjectRefPromptTokens(prompt string, imgCount, vidCount, audCount int) string {
	var prefix []string
	low := strings.ToLower(prompt)
	for i := 1; i <= imgCount && i <= h3MaxRefImages; i++ {
		tok := fmt.Sprintf("<Picture %d>", i)
		if !strings.Contains(low, strings.ToLower(tok)) {
			prefix = append(prefix, tok)
		}
	}
	for i := 1; i <= vidCount && i <= h3MaxRefVideos; i++ {
		tok := fmt.Sprintf("<Video %d>", i)
		if !strings.Contains(low, strings.ToLower(tok)) {
			prefix = append(prefix, tok)
		}
	}
	for i := 1; i <= audCount && i <= h3MaxRefAudios; i++ {
		tok := fmt.Sprintf("<Audio %d>", i)
		if !strings.Contains(low, strings.ToLower(tok)) {
			prefix = append(prefix, tok)
		}
	}
	trimmed := strings.TrimSpace(prompt)
	if len(prefix) == 0 {
		return trimmed
	}
	if trimmed == "" {
		return strings.Join(prefix, "")
	}
	return strings.Join(prefix, "") + " " + trimmed
}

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

// GenerateH3VideoSync 调用 MiniMax-H3 (:29102/v1/videos/sync)，严格按昇腾推理原厂契约校准 fps/duration/turbo/sampler_mode/画布，
// 区分单图 input_reference 与多图 input_references，fl2va 双图自动注入 frame_indices:[0,-1]，并直接接收 video/mp4 二进制流。
func (c *Client) GenerateH3VideoSync(ctx context.Context, req H3VideoRequest) (*H3VideoResult, error) {
	task := strings.ToLower(strings.TrimSpace(req.Task))
	if task == "" {
		task = "t2va"
	}
	if task != "t2va" && task != "fl2va" && task != "ref2va" {
		return nil, fmt.Errorf("不支持的 MiniMax-H3 task 类型: %s", task)
	}
	if err := ValidateH3RefInputs(req.InputImages, req.InputVideos, req.InputAudios); err != nil {
		return nil, err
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

	// 处理单路 LoRA（:29102 严禁 loras[] 数组；若显式传入自定义 PEFT LoRA 如 h3-dance-motion 则保持单路不叠加 Turbo）
	var lora *LoRAConfig
	if req.LoRA != nil && (strings.TrimSpace(req.LoRA.Name) != "" || strings.TrimSpace(req.LoRA.LocalPath) != "") {
		cp := *req.LoRA
		if strings.TrimSpace(cp.LocalPath) == "" {
			resolved := ResolveH3LoRAConfig(cp.Name, cp.Scale)
			cp = *resolved
		}
		lora = &cp
	}
	steps := req.NumInferenceSteps
	flowShift := req.FlowShift
	audioFlowShift := req.AudioFlowShift
	usingTurbo := false
	loraLower := ""
	if lora != nil {
		loraLower = strings.ToLower(lora.Name + lora.LocalPath)
	}
	if turboMode == "" && task != "t2va" && loraLower != "" {
		if strings.Contains(loraLower, "turbo4") {
			turboMode = "fl2v_turbo4"
		} else if strings.Contains(loraLower, "turbo8") {
			turboMode = "ref2v_turbo8"
		}
	}
	hasCustomNonTurbo := lora != nil && !strings.Contains(loraLower, "turbo")
	if hasCustomNonTurbo {
		turboMode = ""
	}
	switch turboMode {
	case "fl2v_turbo4", "fl2v_4step":
		usingTurbo = true
		steps = 5
		flowShift = 6.0
		audioFlowShift = 3.0
		if lora == nil {
			lora = &LoRAConfig{Name: "turbo4", LocalPath: TurboFL2V4StepPath}
		}
	case "ref2v_turbo8", "ref2v_8step":
		usingTurbo = true
		steps = 9
		flowShift = 6.0
		audioFlowShift = 3.0
		if lora == nil {
			lora = &LoRAConfig{Name: "turbo8", LocalPath: TurboRef2V8StepPath}
		}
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

	prompt := req.Prompt
	if task == "ref2va" && (len(req.InputVideos) > 0 || len(req.InputAudios) > 0) {
		prompt = InjectRefPromptTokens(prompt, len(req.InputImages), len(req.InputVideos), len(req.InputAudios))
	}

	extra := map[string]any{
		"task":             task,
		"duration":         duration,
		"audio_flow_shift": audioFlowShift,
	}
	if !usingTurbo {
		extra["sampler_mode"] = normalizeH3SamplerMode(req.SamplerMode)
	}
	if req.StartTimeSeconds != nil && *req.StartTimeSeconds >= 0 {
		extra["start_time_seconds"] = *req.StartTimeSeconds
	}
	if al := strings.ToLower(strings.TrimSpace(req.AntiLiquify)); al == "off" || al == "balanced" || al == "max" {
		extra["anti_liquify"] = al
	}
	if tgt := strings.TrimSpace(req.Target); tgt != "" {
		extra["target"] = tgt
	}
	// fl2va 上传首尾帧 2 张图时必须传入 frame_indices: [0, -1]
	if task == "fl2va" && len(req.InputImages) == 2 && len(req.InputVideos) == 0 {
		extra["frame_indices"] = []int{0, -1}
	}
	extraJSON, _ := json.Marshal(extra)

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("prompt", prompt)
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

	// 严格按数量与模态区分表单字段：仅单张参考图用 input_reference，多参考/含视频或音频全部重复使用 input_references
	if task != "t2va" {
		totalRefs := len(req.InputImages) + len(req.InputVideos) + len(req.InputAudios)
		if totalRefs == 1 && len(req.InputImages) == 1 {
			if err := writeFilePart(mw, "input_reference", req.InputImages[0]); err != nil {
				return nil, err
			}
		} else if totalRefs >= 1 {
			for i, img := range req.InputImages {
				if img.Filename == "" {
					img.Filename = fmt.Sprintf("ref_img_%d.png", i+1)
				}
				if err := writeFilePart(mw, "input_references", img); err != nil {
					return nil, err
				}
			}
			for i, vid := range req.InputVideos {
				if vid.Filename == "" {
					vid.Filename = fmt.Sprintf("ref_vid_%d.mp4", i+1)
				}
				if err := writeFilePart(mw, "input_references", vid); err != nil {
					return nil, err
				}
			}
			for i, aud := range req.InputAudios {
				if aud.Filename == "" {
					aud.Filename = fmt.Sprintf("ref_aud_%d.wav", i+1)
				}
				if err := writeFilePart(mw, "input_references", aud); err != nil {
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
