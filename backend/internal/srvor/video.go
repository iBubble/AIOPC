package srvor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type h3StatusHookKey struct{}

// WithH3StatusHook 在上下文中注入上游 MiniMax-H3 任务状态变化回调，用于精准扣除排队等待时间。
func WithH3StatusHook(ctx context.Context, fn func(status string)) context.Context {
	if fn == nil {
		return ctx
	}
	return context.WithValue(ctx, h3StatusHookKey{}, fn)
}

func emitH3Status(ctx context.Context, status string) {
	if ctx == nil {
		return
	}
	if fn, ok := ctx.Value(h3StatusHookKey{}).(func(string)); ok && fn != nil {
		fn(strings.ToLower(strings.TrimSpace(status)))
	}
}

func emitH3InferEvent(ctx context.Context, status string, pos, ahead int) {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "queued", "pending", "waiting", "submitted", "in_queue":
		EmitInferStatus(ctx, InferQueueEvent{
			Status:   "queued",
			Engine:   "MiniMax-H3 视频引擎",
			Position: pos,
			Ahead:    ahead,
		})
	case "running", "in_progress", "processing":
		EmitInferStatus(ctx, InferQueueEvent{
			Status: "running",
			Engine: "MiniMax-H3 视频引擎",
		})
	}
}

func emitH3StatusDetail(ctx context.Context, status string, pos, ahead int) {
	emitH3Status(ctx, status)
	emitH3InferEvent(ctx, status, pos, ahead)
}

var (
	h3AsyncPollInterval   = 3 * time.Second
	errH3AsyncUnsupported = errors.New("srvor async video endpoint unsupported")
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

// TestedH3PEFTLoRAs 列出宿主机制造/推理容器 /mnt/data/srvor/weights/loras/minimax-h3 下已测 PEFT LoRA（共 11 个实存目录）。
var TestedH3PEFTLoRAs = []string{
	"h3-turbo4-v12",
	"h3-turbo8-fl2v-v12",
	"h3-turbo8-ref2v-v11",
	"h3-pika-flex-4step-lite",
	"h3-realism-people",
	"h3-dance-motion",
	"h3-fight-flow",
	"h3-realism-slider",
	"h3-locked-stab",
	"h3-bullet-time",
	"h3-age-slider",
}

// H3OptionalInferenceParams 预留 MiniMax-H3 (:29102) 可选隐藏推理参数透传接口，
// 供 ops-integrator 依据 V4 实机验证结论按需接入；所有指针为 nil 时不发送对应字段。
type H3OptionalInferenceParams struct {
	GuidanceScale            *float64       `json:"guidance_scale,omitempty"`
	GuidanceScale2           *float64       `json:"guidance_scale_2,omitempty"`
	BoundaryRatio            *float64       `json:"boundary_ratio,omitempty"`
	TrueCFGScale             *float64       `json:"true_cfg_scale,omitempty"`
	EnableFrameInterpolation *bool          `json:"enable_frame_interpolation,omitempty"`
	FrameInterpolationExp    *int           `json:"frame_interpolation_exp,omitempty"`
	FrameInterpolationScale  *float64       `json:"frame_interpolation_scale,omitempty"`
	ExtraFields              map[string]any `json:"extra_fields,omitempty"`
}

type h3OptionalParamsKey struct{}

// WithH3OptionalParams 在上下文中挂载可选 MiniMax-H3 推理透传参数（不修改基础 H3VideoRequest 签名）。
func WithH3OptionalParams(ctx context.Context, opts H3OptionalInferenceParams) context.Context {
	return context.WithValue(ctx, h3OptionalParamsKey{}, opts)
}

// H3OptionalParamsFromContext 从上下文读取已挂载的可选 MiniMax-H3 推理透传参数。
func H3OptionalParamsFromContext(ctx context.Context) (H3OptionalInferenceParams, bool) {
	if ctx == nil {
		return H3OptionalInferenceParams{}, false
	}
	opts, ok := ctx.Value(h3OptionalParamsKey{}).(H3OptionalInferenceParams)
	return opts, ok
}

func applyH3OptionalParams(mw *multipart.Writer, opts *H3OptionalInferenceParams) {
	if mw == nil || opts == nil {
		return
	}
	if opts.GuidanceScale != nil {
		_ = mw.WriteField("guidance_scale", strconv.FormatFloat(*opts.GuidanceScale, 'f', -1, 64))
	}
	if opts.GuidanceScale2 != nil {
		_ = mw.WriteField("guidance_scale_2", strconv.FormatFloat(*opts.GuidanceScale2, 'f', -1, 64))
	}
	if opts.BoundaryRatio != nil {
		_ = mw.WriteField("boundary_ratio", strconv.FormatFloat(*opts.BoundaryRatio, 'f', -1, 64))
	}
	if opts.TrueCFGScale != nil {
		_ = mw.WriteField("true_cfg_scale", strconv.FormatFloat(*opts.TrueCFGScale, 'f', -1, 64))
	}
	if opts.EnableFrameInterpolation != nil {
		_ = mw.WriteField("enable_frame_interpolation", strconv.FormatBool(*opts.EnableFrameInterpolation))
	}
	if opts.FrameInterpolationExp != nil {
		_ = mw.WriteField("frame_interpolation_exp", strconv.Itoa(*opts.FrameInterpolationExp))
	}
	if opts.FrameInterpolationScale != nil {
		_ = mw.WriteField("frame_interpolation_scale", strconv.FormatFloat(*opts.FrameInterpolationScale, 'f', -1, 64))
	}
	for k, v := range opts.ExtraFields {
		key := strings.TrimSpace(k)
		if key == "" || v == nil {
			continue
		}
		_ = mw.WriteField(key, fmt.Sprint(v))
	}
}

// normalizeH3TurboLoRAPath 将会被 vllm-omni 单文件白名单拒绝的 v1.2/v1.1 safetensors 自动纠偏为 NPU 实测通过的 PEFT 目录。
func normalizeH3TurboLoRAPath(cfg *LoRAConfig) {
	if cfg == nil {
		return
	}
	low := strings.ToLower(strings.TrimSpace(cfg.LocalPath))
	switch {
	case strings.Contains(low, "minimax_h3_fl2v_turbo_4step_v1.2"):
		cfg.LocalPath = TurboFL2V4StepPath
		cfg.Name = "h3-turbo4-v12"
	case strings.Contains(low, "minimax_h3_fl2v_turbo_8step_v1.2"):
		cfg.LocalPath = TurboFL2V8StepPath
		cfg.Name = "h3-turbo8-fl2v-v12"
	case strings.Contains(low, "minimax_h3_ref2v_turbo_8step_v1.1"):
		cfg.LocalPath = TurboRef2V8StepPath
		cfg.Name = "h3-turbo8-ref2v-v11"
	}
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
	case "turbo4", "fl2v_turbo4", "fl2v_4step", "h3-turbo4-v12":
		return &LoRAConfig{Name: "h3-turbo4-v12", LocalPath: TurboFL2V4StepPath, Scale: scale}
	case "pika_4step", "fl2v_pika4", "h3-pika-flex-4step-lite":
		return &LoRAConfig{Name: "h3-pika-flex-4step-lite", LocalPath: TurboPika4StepPath, Scale: scale}
	case "fl2v_turbo8", "fl2v_8step", "h3-turbo8-fl2v-v12":
		return &LoRAConfig{Name: "h3-turbo8-fl2v-v12", LocalPath: TurboFL2V8StepPath, Scale: scale}
	case "turbo8", "ref2v_turbo8", "ref2v_8step", "h3-turbo8-ref2v-v11":
		return &LoRAConfig{Name: "h3-turbo8-ref2v-v11", LocalPath: TurboRef2V8StepPath, Scale: scale}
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
	return c.GenerateH3VideoSyncWithOptions(ctx, req, nil)
}

// GenerateH3VideoSyncWithOptions 支持通过显式参数或上下文传入可选预留推理字段（V4 实证后按需透传）。
func (c *Client) GenerateH3VideoSyncWithOptions(ctx context.Context, req H3VideoRequest, opts *H3OptionalInferenceParams) (*H3VideoResult, error) {
	if opts == nil {
		if ctxOpts, ok := H3OptionalParamsFromContext(ctx); ok {
			opts = &ctxOpts
		}
	}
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
			turboMode = "fl2v_turbo8"
		}
	case "ref2va":
		if turboMode == "fl2v_turbo4" || turboMode == "fl2v_turbo8" || turboMode == "pika_4step" || turboMode == "fl2v_pika4" {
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
		normalizeH3TurboLoRAPath(&cp)
		lora = &cp
	}
	steps := req.NumInferenceSteps
	flowShift := req.FlowShift
	audioFlowShift := req.AudioFlowShift
	usingTurbo := false
	turboSampler := ""
	loraLower := ""
	if lora != nil {
		loraLower = strings.ToLower(lora.Name + lora.LocalPath)
	}
	if turboMode == "" && task != "t2va" && (strings.Contains(loraLower, "turbo") || strings.Contains(loraLower, "pika-flex")) {
		if strings.Contains(loraLower, "pika-flex") {
			turboMode = "pika_4step"
		} else if strings.Contains(loraLower, "4step") || strings.Contains(loraLower, "turbo4") {
			turboMode = "fl2v_turbo4"
		} else if strings.Contains(loraLower, "turbo8-fl2v") || strings.Contains(loraLower, "fl2v_turbo8") {
			turboMode = "fl2v_turbo8"
		} else if strings.Contains(loraLower, "turbo8") {
			turboMode = "ref2v_turbo8"
		}
	}
	hasCustomNonTurbo := lora != nil && !strings.Contains(loraLower, "turbo") && !strings.Contains(loraLower, "pika-flex")
	if hasCustomNonTurbo {
		turboMode = ""
	}
	switch turboMode {
	case "pika_4step", "fl2v_pika4":
		usingTurbo = true
		steps = 5
		flowShift = 6.0
		audioFlowShift = 3.0
		turboSampler = "res_multistep"
		if lora == nil {
			lora = &LoRAConfig{Name: "h3-pika-flex-4step-lite", LocalPath: TurboPika4StepPath, Scale: 1.0}
		}
	case "fl2v_turbo4", "fl2v_4step":
		usingTurbo = true
		steps = 5
		flowShift = 6.0
		audioFlowShift = 3.0
		turboSampler = "res_multistep"
		if lora == nil {
			lora = &LoRAConfig{Name: "h3-turbo4-v12", LocalPath: TurboFL2V4StepPath, Scale: 1.0}
		}
	case "fl2v_turbo8", "fl2v_8step":
		usingTurbo = true
		steps = 9
		flowShift = 6.0
		audioFlowShift = 3.0
		turboSampler = "euler"
		if lora == nil {
			lora = &LoRAConfig{Name: "h3-turbo8-fl2v-v12", LocalPath: TurboFL2V8StepPath, Scale: 1.0}
		}
	case "ref2v_turbo8", "ref2v_8step":
		usingTurbo = true
		steps = 9
		flowShift = 6.0
		audioFlowShift = 3.0
		turboSampler = "euler"
		if lora == nil {
			lora = &LoRAConfig{Name: "h3-turbo8-ref2v-v11", LocalPath: TurboRef2V8StepPath, Scale: 1.0}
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
	} else if lora != nil && !strings.HasSuffix(strings.ToLower(lora.LocalPath), ".safetensors") {
		// Turbo 权重对采样器高度敏感：锁定权重推荐采样器（8步 Euler / Pika 4步 res_multistep），防止外层默认值误覆盖导致马赛克/闪烁
		if turboSampler != "" {
			extra["sampler_mode"] = turboSampler
		} else {
			extra["sampler_mode"] = normalizeH3SamplerMode(req.SamplerMode)
		}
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
		if lora.Scale <= 0 {
			lora.Scale = 1.0
		}
		loraJSON, _ := json.Marshal(lora)
		_ = mw.WriteField("lora", string(loraJSON))
	}
	applyH3OptionalParams(mw, opts)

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

	bodyBytes := buf.Bytes()
	contentType := mw.FormDataContentType()
	if asyncRes, aErr := c.generateH3VideoViaAsync(ctx, bodyBytes, contentType); aErr == nil {
		return asyncRes, nil
	} else if !errors.Is(aErr, errH3AsyncUnsupported) {
		return nil, aErr
	}

	emitH3StatusDetail(ctx, "running", 0, 0)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.VideoURL+"/v1/videos/sync", bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", contentType)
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

type h3AsyncStatusResp struct {
	ID             string          `json:"id"`
	Status         string          `json:"status"`
	QueuePosition  int             `json:"queue_position"`
	Position       int             `json:"position"`
	QueueAhead     int             `json:"queue_ahead"`
	InferenceTimeS *float64        `json:"inference_time_s"`
	PeakMemoryMB   *float64        `json:"peak_memory_mb"`
	Error          json.RawMessage `json:"error"`
}

func extractH3PosAndAhead(st h3AsyncStatusResp) (int, int) {
	pos := st.QueuePosition
	if pos <= 0 {
		pos = st.Position
	}
	ahead := st.QueueAhead
	if ahead <= 0 && pos > 0 {
		ahead = pos
	}
	return pos, ahead
}

func extractH3AsyncError(raw json.RawMessage) string {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return ""
	}
	var obj struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(raw, &obj) == nil && strings.TrimSpace(obj.Message) != "" {
		return strings.TrimSpace(obj.Message)
	}
	var str string
	if json.Unmarshal(raw, &str) == nil && strings.TrimSpace(str) != "" {
		return strings.TrimSpace(str)
	}
	return trimmed
}

func (c *Client) generateH3VideoViaAsync(ctx context.Context, bodyBytes []byte, contentType string) (*H3VideoResult, error) {
	subReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.VideoURL+"/v1/videos", bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	subReq.Header.Set("Content-Type", contentType)
	subReq.Header.Set("Authorization", "Bearer EMPTY")
	subResp, err := c.httpClient.Do(subReq)
	if err != nil {
		return nil, err
	}
	subRaw, err := io.ReadAll(io.LimitReader(subResp.Body, 512*1024*1024))
	_ = subResp.Body.Close()
	if err != nil {
		return nil, err
	}
	if subResp.StatusCode == http.StatusNotFound || subResp.StatusCode == http.StatusMethodNotAllowed {
		return nil, errH3AsyncUnsupported
	}
	if subResp.StatusCode >= 400 {
		return nil, fmt.Errorf("MiniMax-H3 异步提交失败 %d: %s", subResp.StatusCode, strings.TrimSpace(string(subRaw)))
	}
	ct := strings.ToLower(subResp.Header.Get("Content-Type"))
	if strings.Contains(ct, "video/") || strings.Contains(ct, "application/octet-stream") {
		return &H3VideoResult{
			MP4Bytes:       subRaw,
			InferenceTimeS: subResp.Header.Get("X-Inference-Time-S"),
			PeakMemoryMB:   subResp.Header.Get("X-Peak-Memory-MB"),
			RequestID:      subResp.Header.Get("X-Request-Id"),
		}, nil
	}
	var created h3AsyncStatusResp
	if json.Unmarshal(subRaw, &created) != nil || strings.TrimSpace(created.ID) == "" {
		return nil, fmt.Errorf("MiniMax-H3 异步提交未返回有效任务 ID: %s", strings.TrimSpace(string(subRaw)))
	}
	jobID := strings.TrimSpace(created.ID)
	interval := h3AsyncPollInterval
	if interval <= 0 {
		interval = 3 * time.Second
	}
	consecErrs := 0
	finalStatus := created
	lastNotified := strings.ToLower(strings.TrimSpace(finalStatus.Status))
	lastPos, lastAhead := extractH3PosAndAhead(finalStatus)
	if lastNotified != "" {
		emitH3StatusDetail(ctx, lastNotified, lastPos, lastAhead)
	}
	for !strings.EqualFold(strings.TrimSpace(finalStatus.Status), "completed") {
		stLow := strings.ToLower(strings.TrimSpace(finalStatus.Status))
		curPos, curAhead := extractH3PosAndAhead(finalStatus)
		if stLow != "" && stLow != lastNotified {
			lastNotified = stLow
			lastPos, lastAhead = curPos, curAhead
			emitH3StatusDetail(ctx, stLow, curPos, curAhead)
		} else if stLow != "" && (curPos != lastPos || curAhead != lastAhead) {
			lastPos, lastAhead = curPos, curAhead
			emitH3InferEvent(ctx, stLow, curPos, curAhead)
		}
		if stLow == "failed" || stLow == "cancelled" {
			errTxt := extractH3AsyncError(finalStatus.Error)
			if errTxt == "" {
				errTxt = stLow
			}
			return nil, fmt.Errorf("MiniMax-H3 任务 %s 失败: %s", jobID, errTxt)
		}
		waitDur := interval
		if consecErrs > 0 {
			waitDur = min(30*time.Second, time.Duration(consecErrs)*2*time.Second)
		}
		timer := time.NewTimer(waitDur)
		select {
		case <-ctx.Done():
			timer.Stop()
			// 上下文被取消或超时时尽力向上游发送异步取消请求，及时释放 NPU 推理队列
			c.cancelH3AsyncVideoJob(jobID)
			return nil, ctx.Err()
		case <-timer.C:
		}
		pollReq, pErr := http.NewRequestWithContext(ctx, http.MethodGet, c.cfg.VideoURL+"/v1/videos/"+jobID, nil)
		if pErr != nil {
			return nil, pErr
		}
		pollReq.Header.Set("Authorization", "Bearer EMPTY")
		pollResp, pErr := c.httpClient.Do(pollReq)
		if pErr != nil {
			consecErrs++
			if consecErrs >= 8 {
				return nil, fmt.Errorf("MiniMax-H3 轮询任务 %s 连续失败: %w", jobID, pErr)
			}
			continue
		}
		pRaw, rErr := io.ReadAll(io.LimitReader(pollResp.Body, 2*1024*1024))
		_ = pollResp.Body.Close()
		if pollResp.StatusCode == http.StatusNotFound {
			return nil, fmt.Errorf("MiniMax-H3 异步任务 %s 不存在或已过期", jobID)
		}
		if pollResp.StatusCode >= 500 || rErr != nil {
			consecErrs++
			if consecErrs >= 8 {
				return nil, fmt.Errorf("MiniMax-H3 轮询任务 %s 异常 (%d): %s", jobID, pollResp.StatusCode, strings.TrimSpace(string(pRaw)))
			}
			continue
		}
		if pollResp.StatusCode >= 400 {
			return nil, fmt.Errorf("MiniMax-H3 轮询返回 %d: %s", pollResp.StatusCode, strings.TrimSpace(string(pRaw)))
		}
		consecErrs = 0
		if err := json.Unmarshal(pRaw, &finalStatus); err != nil {
			consecErrs++
			if consecErrs >= 8 {
				return nil, fmt.Errorf("解析 MiniMax-H3 任务 %s 状态失败: %w", jobID, err)
			}
		}
	}
	if stEnd := strings.ToLower(strings.TrimSpace(finalStatus.Status)); stEnd != "" && stEnd != lastNotified {
		endPos, endAhead := extractH3PosAndAhead(finalStatus)
		emitH3StatusDetail(ctx, stEnd, endPos, endAhead)
	}

	dlResp, err := c.doWithRetry(ctx, c.videoClient, func() (*http.Request, error) {
		r, rErr := http.NewRequestWithContext(ctx, http.MethodGet, c.cfg.VideoURL+"/v1/videos/"+jobID+"/content", nil)
		if rErr == nil {
			r.Header.Set("Authorization", "Bearer EMPTY")
		}
		return r, rErr
	}, 3)
	if err != nil {
		return nil, fmt.Errorf("下载 MiniMax-H3 视频 %s 失败: %w", jobID, err)
	}
	defer dlResp.Body.Close()
	dlCT := strings.ToLower(dlResp.Header.Get("Content-Type"))
	if dlResp.StatusCode >= 400 || strings.Contains(dlCT, "application/json") {
		errRaw, _ := io.ReadAll(io.LimitReader(dlResp.Body, 64*1024))
		return nil, fmt.Errorf("下载 MiniMax-H3 视频 %s 失败 (HTTP %d): %s", jobID, dlResp.StatusCode, strings.TrimSpace(string(errRaw)))
	}
	mp4Bytes, err := io.ReadAll(io.LimitReader(dlResp.Body, 512*1024*1024))
	if err != nil {
		return nil, fmt.Errorf("读取 MiniMax-H3 视频 %s 内容失败: %w", jobID, err)
	}
	infTime := dlResp.Header.Get("X-Inference-Time-S")
	if infTime == "" && finalStatus.InferenceTimeS != nil {
		infTime = fmt.Sprintf("%.2f", *finalStatus.InferenceTimeS)
	}
	peakMem := dlResp.Header.Get("X-Peak-Memory-MB")
	if peakMem == "" && finalStatus.PeakMemoryMB != nil && *finalStatus.PeakMemoryMB > 0 {
		peakMem = fmt.Sprintf("%.1f", *finalStatus.PeakMemoryMB)
	}
	return &H3VideoResult{MP4Bytes: mp4Bytes, InferenceTimeS: infTime, PeakMemoryMB: peakMem, RequestID: jobID}, nil
}

// cancelH3AsyncVideoJob 在本地上下文提前退出时尝试向上游发起任务取消，释放 NPU 队列资源。
func (c *Client) cancelH3AsyncVideoJob(jobID string) {
	base := strings.TrimRight(strings.TrimSpace(c.cfg.VideoURL), "/")
	if base == "" || strings.TrimSpace(jobID) == "" {
		return
	}
	cancelCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	tryCancel := func(method, url string) int {
		req, err := http.NewRequestWithContext(cancelCtx, method, url, nil)
		if err != nil {
			return 0
		}
		req.Header.Set("Authorization", "Bearer EMPTY")
		resp, err := c.getHTTPClient().Do(req)
		if err != nil {
			return 0
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 8*1024))
		_ = resp.Body.Close()
		return resp.StatusCode
	}
	code := tryCancel(http.MethodDelete, base+"/v1/videos/"+jobID)
	if code == http.StatusNotFound || code == http.StatusMethodNotAllowed {
		_ = tryCancel(http.MethodPost, base+"/v1/videos/"+jobID+"/cancel")
	}
}
