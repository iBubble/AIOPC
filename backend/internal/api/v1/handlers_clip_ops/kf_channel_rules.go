package handlers_clip_ops

import (
	"context"
	"errors"
	"net/http"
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
		handoffRules, _ := loadKFHandoffRules(r.Context(), d, claims.WorkspaceID)
		var hasOpenSec bool
		_ = d.DB.Pool.QueryRow(r.Context(), `SELECT COALESCE(wechat_open_secret_encrypted, '') <> '' FROM wechat_kf_channels WHERE workspace_id=$1`, claims.WorkspaceID).Scan(&hasOpenSec)
		baseURL := ""
		if d.Config != nil {
			baseURL = d.Config.PublicBaseURL
		}
		common.OK(w, map[string]any{
			"workspace_id":           claims.WorkspaceID,
			"corp_id":                cfg.CorpID,
			"open_kfid":              cfg.OpenKfID,
			"has_secret":             cfg.Secret != "",
			"secret_masked":          security.MaskAPIKey(cfg.Secret),
			"has_callback_token":     cfg.CallbackToken != "",
			"callback_token_masked":  security.MaskAPIKey(cfg.CallbackToken),
			"has_encoding_aes_key":   cfg.EncodingAESKey != "",
			"encoding_aes_masked":    security.MaskAPIKey(cfg.EncodingAESKey),
			"auto_reply_enabled":     cfg.AutoReply,
			"reply_delay_ms":         cfg.ReplyDelayMS,
			"context_window":         cfg.ContextWindow,
			"fallback_reply":         cfg.FallbackReply,
			"system_prompt":          cfg.SystemPrompt,
			"llm_model":              cfg.LLMModel,
			"temperature":            cfg.Temperature,
			"wechat_open_appid":      cfg.WeChatOpenAppID,
			"has_wechat_open_secret": hasOpenSec,
			"sync_cursor":            cfg.SyncCursor,
			"last_sync_at":           cfg.LastSyncAt,
			"handoff_rules":          handoffRules,
			"callback_url":           baseURL + "/api/v1/wechat-agent/callback?workspace_id=" + claims.WorkspaceID,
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
		var req struct {
			CorpID         string `json:"corp_id"`
			Secret         string `json:"secret"`
			EncodingAESKey string `json:"encoding_aes_key"`
		}
		_ = common.DecodeJSON(r, &req)
		corpID := strings.TrimSpace(req.CorpID)
		if corpID == "" {
			corpID = cfg.CorpID
		}
		secret := strings.TrimSpace(req.Secret)
		if secret == "" {
			secret = cfg.Secret
		}
		aesKey := strings.TrimSpace(req.EncodingAESKey)
		if aesKey == "" {
			aesKey = cfg.EncodingAESKey
		}
		if corpID == "" || secret == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请先保存企业微信 CorpID 与 Secret")
			return
		}
		start := time.Now()
		client := NewWecomKFClient(d, "")
		_, err := client.GetAccessToken(r.Context(), corpID, secret, true)
		elapsed := time.Since(start).Milliseconds()
		if err != nil {
			errCode := -1
			errMsg := err.Error()
			var apiErr *WecomAPIError
			if errors.As(err, &apiErr) {
				errCode = apiErr.ErrCode
				errMsg = apiErr.ErrMsg
			}
			common.OK(w, map[string]any{
				"connected": false, "latency_ms": elapsed,
				"errcode": errCode, "errmsg": errMsg, "error": err.Error(),
				"aes_key_valid": len(aesKey) == 43,
			})
			return
		}
		common.OK(w, map[string]any{
			"connected": true, "latency_ms": elapsed,
			"errcode": 0, "errmsg": "ok", "aes_key_valid": len(aesKey) == 43,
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
		if !common.PrecheckSyncPoints(w, r, d, claims, "kf_ai_reply", 1) {
			return
		}
		start := time.Now()
		reply, usedModel, err := runLLMChat(r.Context(), d, claims.WorkspaceID, "kf_llm", model, msgs, temp, 1024)
		if err != nil {
			common.Error(w, http.StatusBadGateway, common.CodeUpstream, "模型直连失败: "+err.Error())
			return
		}
		_ = common.CommitSyncPoints(r.Context(), d, claims, "kf_ai_reply", "客服AI联调直连测试", 1)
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
		if !common.PrecheckSyncPoints(w, r, d, claims, "kf_ai_reply", 1) {
			return
		}
		if req.Persist {
			uid := req.ExternalUserID
			if uid == "" {
				uid = "sim_customer"
			}
			reply, src, convID := processInboundKFMessage(r.Context(), d, cfg, uid, "模拟测试客户", "text", req.Message, `{"simulated":true}`)
			if strings.TrimSpace(reply) != "" {
				_ = common.CommitSyncPoints(r.Context(), d, claims, "kf_ai_reply", "客服仿真模拟回复", 1)
			}
			common.OK(w, map[string]any{"conversation_id": convID, "reply": reply, "source": src, "persisted": true})
			return
		}
		rules := loadKFRules(r.Context(), d, claims.WorkspaceID)
		handoffRules, _ := loadKFHandoffRules(r.Context(), d, claims.WorkspaceID)
		matchedHandoff, handoffHit := matchKFHandoffRules(handoffRules, req.Message)
		reply, dbSrc, shortSrc, matchedID := generateKFReply(r.Context(), d, cfg, rules, req.History, req.Message)
		if strings.TrimSpace(reply) != "" {
			_ = common.CommitSyncPoints(r.Context(), d, claims, "kf_ai_reply", "客服仿真模拟回复", 1)
		}
		resp := map[string]any{
			"reply": reply, "source": shortSrc, "db_source": dbSrc,
			"matched_rule_id": matchedID, "persisted": false,
			"handoff_suggested": handoffHit,
		}
		if handoffHit {
			resp["handoff_rule"] = matchedHandoff
		}
		common.OK(w, resp)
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

func probeLocalKFModel(ctx context.Context, d *common.Deps) bool {
	if d == nil || d.Config == nil || strings.TrimSpace(d.Config.SRVOR.LLMURL) == "" {
		return false
	}
	probeCtx, cancel := context.WithTimeout(ctx, 800*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, strings.TrimRight(d.Config.SRVOR.LLMURL, "/")+"/v1/models", nil)
	if err != nil {
		return false
	}
	resp, err := (&http.Client{Timeout: 800 * time.Millisecond}).Do(req)
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode < 500
}

// HandleKFPreflight GET /api/v1/kf/preflight 返回企微客服上线前 4 大检查项就绪状态（供 @dev-be-douyin 挂载）。
func HandleKFPreflight(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok {
			return
		}
		cfg, _ := loadKFChannel(r.Context(), d, claims.WorkspaceID)
		rules := loadKFRules(r.Context(), d, claims.WorkspaceID)
		handoffRules, _ := loadKFHandoffRules(r.Context(), d, claims.WorkspaceID)

		missingChannel := make([]string, 0, 5)
		if strings.TrimSpace(cfg.CorpID) == "" {
			missingChannel = append(missingChannel, "corp_id")
		}
		if strings.TrimSpace(cfg.OpenKfID) == "" {
			missingChannel = append(missingChannel, "open_kfid")
		}
		if strings.TrimSpace(cfg.Secret) == "" {
			missingChannel = append(missingChannel, "secret")
		}
		if strings.TrimSpace(cfg.CallbackToken) == "" {
			missingChannel = append(missingChannel, "callback_token")
		}
		if len(strings.TrimSpace(cfg.EncodingAESKey)) != 43 {
			missingChannel = append(missingChannel, "encoding_aes_key(43位)")
		}
		channelReady := len(missingChannel) == 0

		ext, _ := loadExternalProvider(r.Context(), d, claims.WorkspaceID, "kf_llm")
		localReachable := probeLocalKFModel(r.Context(), d)
		modelReady := strings.TrimSpace(cfg.LLMModel) != "" && (ext != nil || (d != nil && d.SRVOR != nil))
		modelDetail := "默认使用本机 Qwen3.8-27B (:29101) 本地客服大脑"
		if ext != nil {
			extLabel := strings.TrimSpace(ext.ModelID)
			if extLabel == "" {
				extLabel = ext.BaseURL
			}
			modelDetail = "已配置外部客服模型渠道: " + extLabel
		} else if localReachable {
			modelDetail += "（本机推理节点实时连通正常）"
		}

		enabledRulesCount := 0
		for _, rl := range rules {
			if rl.Enabled {
				enabledRulesCount++
			}
		}
		rulesReady := enabledRulesCount > 0

		enabledHandoffCount := 0
		for _, hr := range handoffRules {
			if hr.Enabled {
				enabledHandoffCount++
			}
		}
		humanDutyReady := strings.TrimSpace(cfg.FallbackReply) != "" && enabledHandoffCount > 0

		checks := []map[string]any{
			{"key": "channel", "title": "官方渠道", "passed": channelReady, "missing": missingChannel, "detail": "企业 API 凭证、OpenKfID 与 43 位回调加密参数检查"},
			{"key": "model", "title": "模型参数", "passed": modelReady, "model": cfg.LLMModel, "external_configured": ext != nil, "local_reachable": localReachable, "detail": modelDetail},
			{"key": "rules", "title": "确定话术", "passed": rulesReady, "enabled_rules_count": enabledRulesCount, "detail": "高频问题可审计关键词规则配置状态"},
			{"key": "human_duty", "title": "人工值守", "passed": humanDutyReady, "handoff_rules_count": enabledHandoffCount, "has_fallback_reply": strings.TrimSpace(cfg.FallbackReply) != "", "detail": "兜底话术与建议转人工条件规则就绪状态"},
		}
		passedCount := 0
		for _, c := range checks {
			if okVal, _ := c["passed"].(bool); okVal {
				passedCount++
			}
		}
		common.OK(w, map[string]any{
			"ready":               passedCount == len(checks),
			"passed_count":        passedCount,
			"total_count":         len(checks),
			"checks":              checks,
			"channel_configured":  channelReady,
			"model_ready":         modelReady,
			"rules_ready":         rulesReady,
			"handoff_ready":       humanDutyReady,
			"auto_reply_enabled":  cfg.AutoReply,
			"enabled_rules_count": enabledRulesCount,
			"handoff_rules_count": enabledHandoffCount,
			"last_sync_at":        cfg.LastSyncAt,
			"sync_cursor":         cfg.SyncCursor,
		})
	}
}

func handleKFPreflight(d *common.Deps) http.HandlerFunc {
	return HandleKFPreflight(d)
}

// HandleGetKFHandoffRules GET /api/v1/kf/handoff-rules 读取「建议转人工条件规则」（供 @dev-be-douyin 挂载）。
func HandleGetKFHandoffRules(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok {
			return
		}
		items, isDefault := loadKFHandoffRules(r.Context(), d, claims.WorkspaceID)
		common.OK(w, map[string]any{
			"items":      items,
			"total":      len(items),
			"is_default": isDefault,
		})
	}
}

// HandlePutKFHandoffRules PUT /api/v1/kf/handoff-rules 保存或重置「建议转人工条件规则」（供 @dev-be-douyin 挂载）。
func HandlePutKFHandoffRules(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		var req struct {
			ResetDefault bool            `json:"reset_default"`
			Items        []kfHandoffRule `json:"items"`
			Rules        []kfHandoffRule `json:"rules"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		if req.ResetDefault {
			defaults := defaultKFHandoffRules()
			if err := saveKFHandoffRules(r.Context(), d, claims.WorkspaceID, defaults); err != nil {
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, "重置建议转人工条件规则失败")
				return
			}
			common.OK(w, map[string]any{"items": defaults, "total": len(defaults), "saved": true, "is_default": true})
			return
		}
		rawItems := req.Items
		if len(rawItems) == 0 && len(req.Rules) > 0 {
			rawItems = req.Rules
		}
		cleaned := make([]kfHandoffRule, 0, len(rawItems))
		for idx, it := range rawItems {
			title := strings.TrimSpace(it.Title)
			if title == "" {
				continue
			}
			kws := make([]string, 0, len(it.Keywords))
			seen := map[string]struct{}{}
			for _, kw := range it.Keywords {
				k := strings.TrimSpace(kw)
				if k == "" {
					continue
				}
				if _, dup := seen[k]; !dup {
					seen[k] = struct{}{}
					kws = append(kws, k)
				}
			}
			if len(kws) == 0 {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "每条转人工条件规则至少需包含 1 个触发关键词")
				return
			}
			action := strings.ToLower(strings.TrimSpace(it.Action))
			if action != "auto_handoff" {
				action = "suggest_handoff"
			}
			id := strings.TrimSpace(it.ID)
			if id == "" {
				id = newID("ho")
			}
			if idx >= 50 {
				break
			}
			cleaned = append(cleaned, kfHandoffRule{
				ID:          id,
				Title:       title,
				Description: strings.TrimSpace(it.Description),
				Keywords:    kws,
				Action:      action,
				Enabled:     it.Enabled,
			})
		}
		if err := saveKFHandoffRules(r.Context(), d, claims.WorkspaceID, cleaned); err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "保存建议转人工条件规则失败")
			return
		}
		common.OK(w, map[string]any{"items": cleaned, "total": len(cleaned), "saved": true, "is_default": false})
	}
}
