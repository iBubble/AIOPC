package handlers_admin

import (
	"context"
	"time"
)

// resLlmPolicy 描述全局大模型与全驱路由治理策略（对应 system_settings key='llm_policy'）。
type resLlmPolicy struct {
	AllowUserOverride  bool   `json:"allow_user_override"`
	DefaultRouteMode   string `json:"default_route_mode"`
	FallbackToSRVOR    bool   `json:"fallback_to_srvor"`
	AuditPromptEnabled bool   `json:"audit_prompt_enabled"`
	UpdatedAt          string `json:"updated_at,omitempty"`
}

func resDefaultPolicy() resLlmPolicy {
	return resLlmPolicy{
		AllowUserOverride:  true,
		DefaultRouteMode:   "user_first",
		FallbackToSRVOR:    true,
		AuditPromptEnabled: false,
	}
}

// resProviderCardMeta 描述后台支持管理的 10 种大模型与全驱数字人通道卡片元信息。
type resProviderCardMeta struct {
	CardType        string `json:"card_type"`
	DisplayName     string `json:"display_name"`
	Description     string `json:"description"`
	DefaultProtocol string `json:"default_protocol"`
	LocalModel      string `json:"local_model"`
	Category        string `json:"category"`
}

var resProviderCatalog = []resProviderCardMeta{
	{"super_agent", "超级智能体 LLM / VLM", "AI 智能助手与全局通用推理通道", "chat_completions", "qwen3.8-27b", "llm"},
	{"image_std", "智能图片标准通道", "文生图与图像编辑兼容 OpenAI Image 通道", "openai_image", "Z-Image-Turbo", "image"},
	{"image_26", "Image 2.6 商业生图", "高质量商业设计图与广告海报外部通道", "openai_image", "Qwen-Image-Edit-2511", "image"},
	{"image_async", "GPT Image 异步生图", "高分辨率异步任务制图像生成通道", "async_task", "Z-Image-Turbo", "image"},
	{"video_api", "外部视频生成 API", "云端文生/图生视频扩展通道", "async_task", "MiniMax-H3", "video"},
	{"director_m4", "导演分镜 MiniMax-M4", "影视导演分镜写作与结构化策划模型", "chat_completions", "qwen3.8-27b", "director"},
	{"volc_tts_v3", "火山豆包语音 V3", "云端多语种与情感播报参考音色合成", "async_task", "srvor-voiceclone", "audio"},
	{"kf_llm", "微信客服大脑 LLM", "企业微信智能客服自动回复推理模型", "chat_completions", "qwen3.8-27b", "kf"},
	{"avatar_main", "全驱数字人主站", "全驱数字人主站云端渠道（默认 a.apivip.vip）", "async_task", "wan2.2-s2v-14b", "avatar"},
	{"avatar_relay", "全驱数字人中转站", "全驱数字人中转站云端渠道（默认 api.cnsora2.com）", "async_task", "wan2.2-s2v-14b", "avatar"},
}

func resFindProviderMeta(cardType string) (resProviderCardMeta, bool) {
	for _, m := range resProviderCatalog {
		if m.CardType == cardType {
			return m, true
		}
	}
	return resProviderCardMeta{}, false
}

// resProviderRecord 描述系统全局模型通道条目（APIKeyEncrypted 绝不参与 JSON 序列化）。
type resProviderRecord struct {
	ID              string         `json:"id"`
	CardType        string         `json:"card_type"`
	DisplayName     string         `json:"display_name"`
	ProviderVendor  string         `json:"provider_vendor"`
	BaseURL         string         `json:"base_url"`
	ModelID         string         `json:"model_id"`
	Protocol        string         `json:"protocol"`
	APIKeyEncrypted string         `json:"-"`
	HasAPIKey       bool           `json:"has_api_key"`
	APIKeyMasked    string         `json:"api_key_masked"`
	IsDefault       bool           `json:"is_default"`
	Enabled         bool           `json:"enabled"`
	Priority        int            `json:"priority"`
	ExtraConfig     map[string]any `json:"extra_config"`
	CreatedAt       time.Time      `json:"created_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
}

// resProviderStore 抽象全局模型通道与策略持久化接口，便于 PG 生产实现与内存单测隔离验证。
type resProviderStore interface {
	GetPolicy(ctx context.Context) (resLlmPolicy, error)
	SavePolicy(ctx context.Context, p resLlmPolicy) error
	ListProviders(ctx context.Context, cardType string) ([]resProviderRecord, error)
	GetProvider(ctx context.Context, id string) (*resProviderRecord, error)
	CreateProvider(ctx context.Context, rec *resProviderRecord) error
	UpdateProvider(ctx context.Context, rec *resProviderRecord) error
	DeleteProvider(ctx context.Context, id string) (bool, error)
}
