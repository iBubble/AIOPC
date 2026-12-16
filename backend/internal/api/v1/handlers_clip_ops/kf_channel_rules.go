package handlers_clip_ops

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/ai-opc/opc-server/internal/srvor"
	"github.com/go-chi/chi/v5"
)

func handleGetKFChannel(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		cfg, _ := loadKFChannel(r.Context(), d, claims.WorkspaceID)
		baseURL := ""
		if d.Config != nil {
			baseURL = d.Config.PublicBaseURL
		}
		common.OK(w, map[string]any{
			"workspace_id":          claims.WorkspaceID,
			"corp_id":               cfg.CorpID,
			"open_kfid":             cfg.OpenKfID,
			"has_secret":            cfg.Secret != "",
			"secret_masked":         security.MaskAPIKey(cfg.Secret),
			"has_callback_token":    cfg.CallbackToken != "",
			"callback_token_masked": security.MaskAPIKey(cfg.CallbackToken),
			"has_encoding_aes_key":  cfg.EncodingAESKey != "",
			"encoding_aes_masked":   security.MaskAPIKey(cfg.EncodingAESKey),
			"auto_reply_enabled":    cfg.AutoReply,
			"reply_delay_ms":        cfg.ReplyDelayMS,
			"context_window":        cfg.ContextWindow,
			"fallback_reply":        cfg.FallbackReply,
			"system_prompt":         cfg.SystemPrompt,
			"llm_model":             cfg.LLMModel,
			"temperature":           cfg.Temperature,
			"wechat_open_appid":     cfg.WeChatOpenAppID,
			"callback_url":          baseURL + "/api/v1/wechat-agent/callback?workspace_id=" + claims.WorkspaceID,
		})
	}
}

func handlePutKFChannel(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		var req struct {
			CorpID           string   `json:"corp_id"`
			OpenKfID         string   `json:"open_kfid"`
			Secret           string   `json:"secret"`
			CallbackToken    string   `json:"callback_token"`
			EncodingAESKey   string   `json:"encoding_aes_key"`
			AutoReplyEnabled *bool    `json:"auto_reply_enabled"`
			ReplyDelayMS     *int     `json:"reply_delay_ms"`
			ContextWindow    *int     `json:"context_window"`
			FallbackReply    *string  `json:"fallback_reply"`
			SystemPrompt     *string  `json:"system_prompt"`
			LLMModel         *string  `json:"llm_model"`
			Temperature      *float64 `json:"temperature"`
			WeChatOpenAppID  string   `json:"wechat_open_appid"`
			WeChatOpenSecret string   `json:"wechat_open_secret"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		if k := strings.TrimSpace(req.EncodingAESKey); k != "" && len(k) != 43 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "EncodingAESKey 长度必须严格为 43 位")
			return
		}
		if req.ReplyDelayMS != nil && (*req.ReplyDelayMS < 0 || *req.ReplyDelayMS > 60000) {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "回复延迟必须在 0-60000ms 范围内")
			return
		}
		if req.ContextWindow != nil && (*req.ContextWindow < 2 || *req.ContextWindow > 50) {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "上下文历史消息数必须在 2-50 条范围内")
			return
		}
		if d.Cipher == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "加密组件未初始化")
			return
		}

		// 读取旧密文实现“留空更新保原值”
		var oldSec, oldTok, oldAES, oldOpenSec string
		var autoReply bool
		delayMS, ctxWin := 1500, 10
		fallback, sysPrompt, llmModel := "您好，人工客服正在为您接入，请稍候。", "", "qwen3.8-27b"
		temp := 0.3
		_ = d.DB.Pool.QueryRow(r.Context(), `
			SELECT secret_encrypted, callback_token_encrypted, encoding_aes_key_encrypted, wechat_open_secret_encrypted,
			       auto_reply_enabled, reply_delay_ms, context_window, fallback_reply, system_prompt, llm_model, temperature
			FROM wechat_kf_channels WHERE workspace_id=$1
		`, claims.WorkspaceID).Scan(&oldSec, &oldTok, &oldAES, &oldOpenSec, &autoReply, &delayMS, &ctxWin, &fallback, &sysPrompt, &llmModel, &temp)

		newSec, _, err := d.Cipher.ResolveSecretUpdate(req.Secret, oldSec, "")
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "加密 Secret 失败")
			return
		}
		newTok, _, _ := d.Cipher.ResolveSecretUpdate(req.CallbackToken, oldTok, "")
		newAES, _, _ := d.Cipher.ResolveSecretUpdate(req.EncodingAESKey, oldAES, "")
		newOpenSec, _, _ := d.Cipher.ResolveSecretUpdate(req.WeChatOpenSecret, oldOpenSec, "")
		if req.AutoReplyEnabled != nil {
			autoReply = *req.AutoReplyEnabled
		}
		if req.ReplyDelayMS != nil {
			delayMS = *req.ReplyDelayMS
		}
		if req.ContextWindow != nil {
			ctxWin = *req.ContextWindow
		}
		if req.FallbackReply != nil {
			fallback = *req.FallbackReply
		}
		if req.SystemPrompt != nil {
			sysPrompt = *req.SystemPrompt
		}
		if req.LLMModel != nil && strings.TrimSpace(*req.LLMModel) != "" {
			llmModel = strings.TrimSpace(*req.LLMModel)
		}
		if req.Temperature != nil {
			temp = *req.Temperature
		}

		_, err = d.DB.Pool.Exec(r.Context(), `
			INSERT INTO wechat_kf_channels(id, workspace_id, corp_id, open_kfid, secret_encrypted,
				callback_token_encrypted, encoding_aes_key_encrypted, auto_reply_enabled, reply_delay_ms,
				context_window, fallback_reply, system_prompt, llm_model, temperature, wechat_open_appid, wechat_open_secret_encrypted)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)
			ON CONFLICT (workspace_id) DO UPDATE SET
				corp_id=EXCLUDED.corp_id, open_kfid=EXCLUDED.open_kfid, secret_encrypted=EXCLUDED.secret_encrypted,
				callback_token_encrypted=EXCLUDED.callback_token_encrypted, encoding_aes_key_encrypted=EXCLUDED.encoding_aes_key_encrypted,
				auto_reply_enabled=EXCLUDED.auto_reply_enabled, reply_delay_ms=EXCLUDED.reply_delay_ms,
				context_window=EXCLUDED.context_window, fallback_reply=EXCLUDED.fallback_reply,
				system_prompt=EXCLUDED.system_prompt, llm_model=EXCLUDED.llm_model, temperature=EXCLUDED.temperature,
				wechat_open_appid=EXCLUDED.wechat_open_appid, wechat_open_secret_encrypted=EXCLUDED.wechat_open_secret_encrypted,
				updated_at=NOW()
		`, newID("kch"), claims.WorkspaceID, strings.TrimSpace(req.CorpID), strings.TrimSpace(req.OpenKfID),
			newSec, newTok, newAES, autoReply, delayMS, ctxWin, fallback, sysPrompt, llmModel, temp,
			strings.TrimSpace(req.WeChatOpenAppID), newOpenSec)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "保存企业微信渠道配置失败")
			return
		}
		common.OK(w, map[string]any{"saved": true, "workspace_id": claims.WorkspaceID})
	}
}

func handleTestKFChannel(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		cfg, _ := loadKFChannel(r.Context(), d, claims.WorkspaceID)
		if cfg.CorpID == "" || cfg.Secret == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请先保存企业微信 CorpID 与 Secret")
			return
		}
		start := time.Now()
		u := "https://qyapi.weixin.qq.com/cgi-bin/gettoken?corpid=" + url.QueryEscape(cfg.CorpID) + "&corpsecret=" + url.QueryEscape(cfg.Secret)
		req, _ := http.NewRequestWithContext(r.Context(), http.MethodGet, u, nil)
		resp, err := (&http.Client{Timeout: 8 * time.Second}).Do(req)
		elapsed := time.Since(start).Milliseconds()
		if err != nil {
			common.OK(w, map[string]any{"connected": false, "latency_ms": elapsed, "error": err.Error()})
			return
		}
		defer resp.Body.Close()
		var wxRes map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&wxRes)
		errCode := intFromAny(wxRes["errcode"])
		common.OK(w, map[string]any{
			"connected": errCode == 0, "latency_ms": elapsed,
			"errcode": errCode, "errmsg": strFromAny(wxRes["errmsg"]),
			"aes_key_valid": len(cfg.EncodingAESKey) == 43,
		})
	}
}

func handleListKFRules(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		rules := loadKFRules(r.Context(), d, claims.WorkspaceID)
		common.OK(w, map[string]any{"items": rules, "total": len(rules)})
	}
}

func handleCreateKFRule(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		var req kfRuleItem
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		if !validKFMatchMode(req.MatchMode) {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "匹配模式仅支持 any/all/exact/prefix")
			return
		}
		if len(req.Keywords) == 0 || strings.TrimSpace(req.ReplyText) == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "关键词列表与回复内容不能为空")
			return
		}
		if req.Priority <= 0 {
			req.Priority = 10
		}
		id := newID("kfr")
		_, err := d.DB.Pool.Exec(r.Context(), `
			INSERT INTO kf_reply_rules(id, workspace_id, priority, match_mode, keywords, reply_text, enabled)
			VALUES($1,$2,$3,$4,$5::jsonb,$6,$7)
		`, id, claims.WorkspaceID, req.Priority, req.MatchMode, marshalJSON(req.Keywords, "[]"), req.ReplyText, true)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "新建关键词话术规则失败")
			return
		}
		req.ID, req.Enabled = id, true
		common.OK(w, req)
	}
}

func handleUpdateKFRule(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		id := chi.URLParam(r, "id")
		var req kfRuleItem
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		if req.MatchMode != "" && !validKFMatchMode(req.MatchMode) {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "匹配模式仅支持 any/all/exact/prefix")
			return
		}
		tag, err := d.DB.Pool.Exec(r.Context(), `
			UPDATE kf_reply_rules
			SET priority=$3, match_mode=$4, keywords=$5::jsonb, reply_text=$6, enabled=$7, updated_at=NOW()
			WHERE id=$1 AND workspace_id=$2
		`, id, claims.WorkspaceID, req.Priority, req.MatchMode, marshalJSON(req.Keywords, "[]"), req.ReplyText, req.Enabled)
		if err != nil || tag.RowsAffected() == 0 {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "话术规则不存在")
			return
		}
		req.ID = id
		common.OK(w, req)
	}
}

func handleDeleteKFRule(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		id := chi.URLParam(r, "id")
		tag, err := d.DB.Pool.Exec(r.Context(), `DELETE FROM kf_reply_rules WHERE id=$1 AND workspace_id=$2`, id, claims.WorkspaceID)
		if err != nil || tag.RowsAffected() == 0 {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "话术规则不存在")
			return
		}
		common.OK(w, map[string]any{"id": id, "deleted": true})
	}
}

func handleKFDebugChat(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok {
			return
		}
		var req struct {
			Message      string              `json:"message"`
			SystemPrompt string              `json:"system_prompt"`
			Model        string              `json:"model"`
			Temperature  *float64            `json:"temperature"`
			History      []srvor.ChatMessage `json:"history"`
		}
		if err := common.DecodeJSON(r, &req); err != nil || strings.TrimSpace(req.Message) == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "测试消息不能为空")
			return
		}
		cfg, _ := loadKFChannel(r.Context(), d, claims.WorkspaceID)
		sys := req.SystemPrompt
		if sys == "" {
			sys = cfg.SystemPrompt
		}
		model := req.Model
		if model == "" {
			model = cfg.LLMModel
		}
		temp := cfg.Temperature
		if req.Temperature != nil {
			temp = *req.Temperature
		}
		msgs := append([]srvor.ChatMessage{{Role: "system", Content: sys}}, req.History...)
		msgs = append(msgs, srvor.ChatMessage{Role: "user", Content: req.Message})
		start := time.Now()
		reply, usedModel, err := runLLMChat(r.Context(), d, claims.WorkspaceID, "kf_llm", model, msgs, temp, 1024)
		if err != nil {
			common.Error(w, http.StatusBadGateway, common.CodeUpstream, "模型直连失败: "+err.Error())
			return
		}
		common.OK(w, map[string]any{"reply": reply, "model": usedModel, "latency_ms": time.Since(start).Milliseconds()})
	}
}

func handleKFDebugSimulate(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok {
			return
		}
		var req struct {
			Message        string              `json:"message"`
			ExternalUserID string              `json:"external_user_id"`
			Persist        bool                `json:"persist"`
			History        []srvor.ChatMessage `json:"history"`
		}
		if err := common.DecodeJSON(r, &req); err != nil || strings.TrimSpace(req.Message) == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "模拟客户消息不能为空")
			return
		}
		cfg, _ := loadKFChannel(r.Context(), d, claims.WorkspaceID)
		if req.Persist {
			uid := req.ExternalUserID
			if uid == "" {
				uid = "sim_customer"
			}
			reply, src, convID := processInboundKFMessage(r.Context(), d, cfg, uid, "模拟测试客户", "text", req.Message, `{"simulated":true}`)
			common.OK(w, map[string]any{"conversation_id": convID, "reply": reply, "source": src, "persisted": true})
			return
		}
		rules := loadKFRules(r.Context(), d, claims.WorkspaceID)
		reply, dbSrc, shortSrc, matchedID := generateKFReply(r.Context(), d, cfg, rules, req.History, req.Message)
		common.OK(w, map[string]any{
			"reply": reply, "source": shortSrc, "db_source": dbSrc,
			"matched_rule_id": matchedID, "persisted": false,
		})
	}
}

func validKFMatchMode(mode string) bool {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "any", "all", "exact", "prefix":
		return true
	default:
		return false
	}
}
