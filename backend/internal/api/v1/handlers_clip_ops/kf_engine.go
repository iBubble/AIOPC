package handlers_clip_ops

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/srvor"
	"github.com/ai-opc/opc-server/internal/sse"
)

type kfChannelConfig struct {
	ID              string
	WorkspaceID     string
	CorpID          string
	OpenKfID        string
	Secret          string
	CallbackToken   string
	EncodingAESKey  string
	AutoReply       bool
	ReplyDelayMS    int
	ContextWindow   int
	FallbackReply   string
	SystemPrompt    string
	LLMModel        string
	Temperature     float64
	WeChatOpenAppID string
}

type kfRuleItem struct {
	ID        string   `json:"id"`
	Priority  int      `json:"priority"`
	MatchMode string   `json:"match_mode"` // any | all | exact | prefix
	Keywords  []string `json:"keywords"`
	ReplyText string   `json:"reply_text"`
	Enabled   bool     `json:"enabled"`
}

func loadKFChannel(ctx context.Context, d *common.Deps, workspaceID string) (*kfChannelConfig, error) {
	cfg := &kfChannelConfig{
		WorkspaceID:   workspaceID,
		ContextWindow: 10,
		ReplyDelayMS:  1500,
		FallbackReply: "您好，人工客服正在为您接入，请稍候。",
		LLMModel:      "qwen3.8-27b",
		Temperature:   0.3,
	}
	if d == nil || d.DB == nil || d.DB.Pool == nil {
		return cfg, nil
	}
	var secEnc, tokEnc, aesEnc string
	err := d.DB.Pool.QueryRow(ctx, `
		SELECT id, corp_id, open_kfid, secret_encrypted, callback_token_encrypted, encoding_aes_key_encrypted,
		       auto_reply_enabled, reply_delay_ms, context_window, fallback_reply, system_prompt,
		       llm_model, temperature, wechat_open_appid
		FROM wechat_kf_channels WHERE workspace_id=$1
	`, workspaceID).Scan(
		&cfg.ID, &cfg.CorpID, &cfg.OpenKfID, &secEnc, &tokEnc, &aesEnc,
		&cfg.AutoReply, &cfg.ReplyDelayMS, &cfg.ContextWindow, &cfg.FallbackReply,
		&cfg.SystemPrompt, &cfg.LLMModel, &cfg.Temperature, &cfg.WeChatOpenAppID,
	)
	if err != nil {
		return cfg, err
	}
	if d.Cipher != nil {
		cfg.Secret, _ = d.Cipher.Decrypt(secEnc)
		cfg.CallbackToken, _ = d.Cipher.Decrypt(tokEnc)
		cfg.EncodingAESKey, _ = d.Cipher.Decrypt(aesEnc)
	}
	if cfg.ContextWindow < 2 || cfg.ContextWindow > 50 {
		cfg.ContextWindow = 10
	}
	return cfg, nil
}

// matchKFRules 按 priority 升序执行 4 种模式关键词匹配（any / all / exact / prefix）。
func matchKFRules(rules []kfRuleItem, message string) (kfRuleItem, bool) {
	text := strings.ToLower(strings.TrimSpace(message))
	if text == "" {
		return kfRuleItem{}, false
	}
	for _, rule := range rules {
		if !rule.Enabled || len(rule.Keywords) == 0 {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(rule.MatchMode)) {
		case "exact":
			for _, kw := range rule.Keywords {
				if k := strings.ToLower(strings.TrimSpace(kw)); k != "" && text == k {
					return rule, true
				}
			}
		case "prefix":
			for _, kw := range rule.Keywords {
				if k := strings.ToLower(strings.TrimSpace(kw)); k != "" && strings.HasPrefix(text, k) {
					return rule, true
				}
			}
		case "all":
			matchedAll := true
			validCount := 0
			for _, kw := range rule.Keywords {
				if k := strings.ToLower(strings.TrimSpace(kw)); k != "" {
					validCount++
					if !strings.Contains(text, k) {
						matchedAll = false
						break
					}
				}
			}
			if validCount > 0 && matchedAll {
				return rule, true
			}
		default: // any
			for _, kw := range rule.Keywords {
				if k := strings.ToLower(strings.TrimSpace(kw)); k != "" && strings.Contains(text, k) {
					return rule, true
				}
			}
		}
	}
	return kfRuleItem{}, false
}

// generateKFReply 执行标准三级客服回复链路：优先级关键词话术 -> AI 大脑(含历史上下文) -> 失败兜底回复。
func generateKFReply(
	ctx context.Context, d *common.Deps, cfg *kfChannelConfig, rules []kfRuleItem,
	history []srvor.ChatMessage, userText string,
) (replyText, source, shortSource, matchedRuleID string) {
	if rule, ok := matchKFRules(rules, userText); ok {
		return rule.ReplyText, "rule_reply", "rule", rule.ID
	}

	sysPrompt := strings.TrimSpace(cfg.SystemPrompt)
	if sysPrompt == "" {
		sysPrompt = "你是专业友善的企业微信智能客服助理，请基于上下文简明准确地回复客户咨询。"
	}
	msgs := make([]srvor.ChatMessage, 0, len(history)+2)
	msgs = append(msgs, srvor.ChatMessage{Role: "system", Content: sysPrompt})
	maxHist := cfg.ContextWindow
	if maxHist < 2 {
		maxHist = 2
	}
	if maxHist > 50 {
		maxHist = 50
	}
	if len(history) > maxHist {
		history = history[len(history)-maxHist:]
	}
	msgs = append(msgs, history...)
	msgs = append(msgs, srvor.ChatMessage{Role: "user", Content: userText})

	if ans, _, err := runLLMChat(ctx, d, cfg.WorkspaceID, "kf_llm", cfg.LLMModel, msgs, cfg.Temperature, 1024); err == nil && ans != "" {
		return ans, "ai_agent", "ai", ""
	}
	fallback := strings.TrimSpace(cfg.FallbackReply)
	if fallback == "" {
		fallback = "您好，人工客服正在为您接入，请稍候。"
	}
	return fallback, "ai_agent", "ai", ""
}

func loadKFRules(ctx context.Context, d *common.Deps, workspaceID string) []kfRuleItem {
	rules := make([]kfRuleItem, 0)
	if d == nil || d.DB == nil || d.DB.Pool == nil {
		return rules
	}
	rows, err := d.DB.Pool.Query(ctx, `
		SELECT id, priority, match_mode, keywords, reply_text, enabled
		FROM kf_reply_rules WHERE workspace_id=$1 ORDER BY priority ASC, created_at ASC
	`, workspaceID)
	if err != nil {
		return rules
	}
	defer rows.Close()
	for rows.Next() {
		var r kfRuleItem
		var kwRaw []byte
		if rows.Scan(&r.ID, &r.Priority, &r.MatchMode, &kwRaw, &r.ReplyText, &r.Enabled) == nil {
			_ = json.Unmarshal(kwRaw, &r.Keywords)
			rules = append(rules, r)
		}
	}
	return rules
}

func publishKFMessageSSE(ctx context.Context, d *common.Deps, workspaceID string, payload map[string]any) {
	if d == nil || d.SSE == nil || workspaceID == "" {
		return
	}
	_ = d.SSE.Publish(ctx, sse.WorkspaceChannel(workspaceID), sse.Event{
		Type: "kf.message",
		Data: payload,
	})
}
