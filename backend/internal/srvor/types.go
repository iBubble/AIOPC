package srvor

import "io"

// LoRAConfig 定义 vLLM-Omni 图像与视频推理所挂载的 PEFT LoRA 配置。
type LoRAConfig struct {
	Name      string  `json:"name"`
	LocalPath string  `json:"local_path"`
	Scale     float64 `json:"scale,omitempty"`
}

// ChatMessage 兼容 OpenAI 文本与 VLM 多模态（[]ContentPart）消息结构。
type ChatMessage struct {
	Role    string `json:"role"`
	Content any    `json:"content"` // string 或 []map[string]any (含 image_url)
}

// ChatRequest 为 LLM/VLM 对话与推理入参。
type ChatRequest struct {
	Model              string         `json:"model"`
	Messages           []ChatMessage  `json:"messages"`
	Temperature        *float64       `json:"temperature,omitempty"`
	MaxTokens          int            `json:"max_tokens,omitempty"`
	Stream             bool           `json:"stream,omitempty"`
	Tools              []any          `json:"tools,omitempty"`
	ChatTemplateKwargs map[string]any `json:"chat_template_kwargs,omitempty"`
	DisableThinking    bool           `json:"-"` // 为 true 时自动注入 chat_template_kwargs: {"enable_thinking": false}
}

// ChatResponse 为非流式 LLM 响应结构（含思考链 reasoning_content）。
type ChatResponse struct {
	ID      string `json:"id"`
	Model   string `json:"model"`
	Choices []struct {
		Index   int `json:"index"`
		Message struct {
			Role             string `json:"role"`
			Content          string `json:"content"`
			ReasoningContent string `json:"reasoning_content,omitempty"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage map[string]any `json:"usage,omitempty"`
}

// ChatStreamDelta 为 SSE 流式回调单帧。
type ChatStreamDelta struct {
	Content          string `json:"content,omitempty"`
	ReasoningContent string `json:"reasoning_content,omitempty"`
	FinishReason     string `json:"finish_reason,omitempty"`
}

// ZImageRequest 为 Z-Image-Turbo 极速文生图请求（自动保证 9 步与 0.0 引导）。
type ZImageRequest struct {
	Model             string      `json:"model"`
	Prompt            string      `json:"prompt"`
	N                 int         `json:"n,omitempty"`
	Size              string      `json:"size,omitempty"`
	NumInferenceSteps int         `json:"num_inference_steps"`
	GuidanceScale     float64     `json:"guidance_scale"`
	Seed              *int64      `json:"seed,omitempty"`
	ResponseFormat    string      `json:"response_format,omitempty"`
	OutputFormat      string      `json:"output_format,omitempty"`
	LoRA              *LoRAConfig `json:"lora,omitempty"`
}

// ImageGenResponse 为文生图/图生图统一响应结构。
type ImageGenResponse struct {
	OutputFormat string `json:"output_format,omitempty"`
	Data         []struct {
		B64JSON string `json:"b64_json,omitempty"`
		URL     string `json:"url,omitempty"`
	} `json:"data"`
}

// FilePart 表示 multipart/form-data 中的内存或流式文件项。
type FilePart struct {
	Filename string
	Data     []byte
	Reader   io.Reader
}

// QwenEditRequest 为 Qwen-Image-Edit-2511 1~4 图参考编辑 / 2K 超分 / 多视角请求。
type QwenEditRequest struct {
	Prompt            string
	Images            []FilePart // 1~4 张参考图，表单字段名均为 "image"
	Size              string
	N                 int
	Seed              *int64
	NumInferenceSteps *int
	GuidanceScale     *float64
	NegativePrompt    string
	LoRA              *LoRAConfig
}

// H3VideoRequest 为 MiniMax-H3 视频生成强类型入参（对齐 :29102 Ref2VA input_references 与单 lora 契约）。
type H3VideoRequest struct {
	Prompt            string
	Task              string // t2va | fl2va | ref2va
	Duration          int    // 秒（如 4~15）
	FPS               int    // 默认 24
	Width             int
	Height            int
	AspectRatio       string // 如 16:9 | 9:16 | adaptive
	ShortEdge         int    // 如 768
	NumInferenceSteps int    // Turbo FL2V=4, Turbo Ref2V=8, 标准=25/30
	FlowShift         float64
	AudioFlowShift    float64
	SamplerMode       string // 启用 Turbo LoRA 时自动省略
	Seed              *int64
	NegativePrompt    string
	GenerateSound     *bool
	InputImages       []FilePart // 图片参考（与视频/音频合并走 input_references，单图走 input_reference）
	InputVideos       []FilePart // 参考视频（MP4/MOV, 24-60fps, 2.0-15.0s, <=50MB，最多 3 个）
	InputAudios       []FilePart // 参考音频文件（最多 3 个）
	AudioReferenceURL string
	TurboMode         string // "" | "fl2v_turbo4" | "ref2v_turbo8"
	StartTimeSeconds  *float64
	AntiLiquify       string // "" | "off" | "balanced" | "max"
	Target            string
	LoRA              *LoRAConfig
}

// H3VideoResult 包含 MiniMax-H3 返回的 MP4 二进制数据及诊断响应头。
type H3VideoResult struct {
	MP4Bytes       []byte
	InferenceTimeS string
	PeakMemoryMB   string
	RequestID      string
}

// BinaryOrJSONResult 处理 Lipsync / srvor-subtitle 等既可能返回二进制流也可能返回 JSON 提示的接口。
type BinaryOrJSONResult struct {
	ContentType string
	IsBinary    bool
	BinaryData  []byte
	JSONPayload map[string]any
	Headers     map[string]string
}
