package handlers_avatar_audio

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/ai-opc/opc-server/internal/api/common"
)

// ExpressionStylePreset 描述数字人 6 套标准表演风格预设。
type ExpressionStylePreset struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description"`
	PromptZH    string `json:"prompt_zh"`
	SafeEnglish string `json:"-"`
}

// digitalHumanExpressionPresets 对齐桌面端与前端的 6 套标准数字人表演风格预设。
var digitalHumanExpressionPresets = []ExpressionStylePreset{
	{
		ID:          "natural",
		Label:       "自然沉稳",
		Description: "放松克制、自然眨眼，减少点头和手势。",
		PromptZH:    "放松克制、自然眨眼，减少点头和手势。",
		SafeEnglish: "calm relaxed studio posture, natural eye blinking, restrained gentle head poise, steady broadcast presence",
	},
	{
		ID:          "enthusiastic",
		Label:       "热情讲解",
		Description: "积极自信、真诚微笑，重点处小幅点头，适度开放掌心。",
		PromptZH:    "积极自信、真诚微笑，重点处小幅点头，适度开放掌心。",
		SafeEnglish: "energetic confident demeanor, genuine warm smile, expressive attentive gaze, subtle emphasis nods and open-palm gestures",
	},
	{
		ID:          "professional",
		Label:       "专业播报",
		Description: "端正稳重，目光稳定，表情严谨，手势少而准确。",
		PromptZH:    "端正稳重，目光稳定，表情严谨，手势少而准确。",
		SafeEnglish: "poised authoritative posture, steady direct eye contact, composed serious facial expression, minimal precise gestures",
	},
	{
		ID:          "friendly",
		Label:       "亲切交流",
		Description: "温和亲切、自然微笑，像面对面交流，不夸张表演。",
		PromptZH:    "温和亲切、自然微笑，像面对面交流，不夸张表演。",
		SafeEnglish: "warm approachable expression, gentle friendly smile, conversational natural presence without exaggerated motion",
	},
	{
		ID:          "teaching",
		Label:       "知识讲解",
		Description: "耐心清晰，重点处轻微点头，使用原画面内的小幅解释手势。",
		PromptZH:    "耐心清晰，重点处轻微点头，使用原画面内的小幅解释手势。",
		SafeEnglish: "patient thoughtful instructor demeanor, subtle nods on key points, small explanatory hand movements within frame",
	},
	{
		ID:          "sales",
		Label:       "产品介绍",
		Description: "自信友好，适度展示原图中可见产品，不添加不存在的道具。",
		PromptZH:    "自信友好，适度展示原图中可见产品，不添加不存在的道具。",
		SafeEnglish: "confident welcoming showcase posture, natural welcoming gesture toward visible product without inventing extra props",
	},
}

func resolveExpressionStylePreset(style string) (ExpressionStylePreset, bool) {
	norm := strings.ToLower(strings.TrimSpace(style))
	switch norm {
	case "", "natural", "calm", "自然沉稳", "自然沉稳口播":
		return digitalHumanExpressionPresets[0], true
	case "enthusiastic", "passionate", "热情讲解", "热情观点讲解", "热情带货表达":
		return digitalHumanExpressionPresets[1], true
	case "professional", "专业播报":
		return digitalHumanExpressionPresets[2], true
	case "friendly", "亲切交流":
		return digitalHumanExpressionPresets[3], true
	case "teaching", "知识讲解":
		return digitalHumanExpressionPresets[4], true
	case "sales", "产品介绍":
		return digitalHumanExpressionPresets[5], true
	default:
		return ExpressionStylePreset{}, false
	}
}

// handleDigitalHumanPresets GET /digital-human/presets：下发 11 语种、6 套表演风格预设与时长档位。
func (h *Handler) handleDigitalHumanPresets(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireClaims(w, r); !ok {
		return
	}
	langs := make([]map[string]string, 0, len(supported11Languages))
	for _, item := range supported11Languages {
		langs = append(langs, map[string]string{
			"code": item.Code, "name": item.EnglishName, "label": item.Label,
		})
	}
	common.OK(w, map[string]any{
		"languages":         langs,
		"expression_styles": digitalHumanExpressionPresets,
		"duration_presets":  []int{5, 8, 10, 15, 20},
	})
}

// handleDigitalHumanTranslate POST /digital-human/translate：1:1 移植 digital-human-translation.cjs，调用本机 Qwen3.8-27B 执行 11 语种口播翻译。
func (h *Handler) handleDigitalHumanTranslate(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireClaims(w, r); !ok {
		return
	}
	var req struct {
		Text           string `json:"text"`
		TargetLanguage string `json:"target_language"`
		TargetLangAlt  string `json:"targetLanguage"`
		Language       string `json:"language"`
	}
	if err := common.DecodeJSON(r, &req); err != nil {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "数字人口播翻译请求不是有效 JSON")
		return
	}
	source := normalizeTranslationSourceText(req.Text)
	if source == "" {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请输入需要翻译的数字人口播文字")
		return
	}
	if utf8.RuneCountInString(source) > 200 {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "数字人口播原文不能超过 200 个字符")
		return
	}
	target := defaultStr(defaultStr(req.TargetLanguage, req.TargetLangAlt), req.Language)
	targetName, ok := resolveTranslationTargetName(target)
	if !ok {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "不支持的数字人口播目标语言: "+target)
		return
	}
	translatedText, didTranslate, err := h.translateIfForeign(r.Context(), source, target)
	if err != nil {
		common.Error(w, http.StatusBadGateway, common.CodeUpstream, err.Error())
		return
	}
	engine := "Qwen3.8-27B 本地翻译模型"
	if !didTranslate {
		engine = "无需翻译"
	}
	common.OK(w, map[string]any{
		"ok":                   true,
		"text":                 translatedText,
		"translated_text":      translatedText,
		"target_language":      target,
		"target_language_name": targetName,
		"translated":           didTranslate,
		"engine":               engine,
	})
}
