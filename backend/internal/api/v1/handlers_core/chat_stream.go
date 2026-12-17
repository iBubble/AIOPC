package handlers_core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/ai-opc/opc-server/internal/srvor"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type chatCompletionReq struct {
	Content     string           `json:"content"`
	Attachments []chatAttachment `json:"attachments"`
	ModelID     string           `json:"model_id"`
	PresetMode  string           `json:"preset_mode"`
	AgentView   string           `json:"agent_view"`
	Temperature *float64         `json:"temperature"`
	MaxTokens   int              `json:"max_tokens"`
}

func handleChatCompletions(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.DB == nil || d.DB.Pool == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		claims, _ := security.ClaimsFromContext(r.Context())
		sessID := chi.URLParam(r, "id")
		var req chatCompletionReq
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		if strings.TrimSpace(req.Content) == "" && len(req.Attachments) == 0 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请输入对话内容或添加附件")
			return
		}
		if len(req.Attachments) > maxChatAttachments {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, fmt.Sprintf("单条消息最多支持 %d 个附件", maxChatAttachments))
			return
		}

		var title, view, mode, modelID string
		err := d.DB.Pool.QueryRow(r.Context(), `
			SELECT title, agent_view, preset_mode, model_id FROM chat_sessions
			WHERE id=$1 AND workspace_id=$2
		`, sessID, claims.WorkspaceID).Scan(&title, &view, &mode, &modelID)
		if errors.Is(err, errNoRows) {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "会话不存在")
			return
		}
		if req.AgentView != "" {
			view = normalizeAgentView(req.AgentView)
		}
		if req.PresetMode != "" {
			mode = normalizePresetMode(req.PresetMode)
		}
		if strings.TrimSpace(req.ModelID) != "" {
			modelID = strings.TrimSpace(req.ModelID)
		}

		attBytes, _ := json.Marshal(req.Attachments)
		if req.Attachments == nil {
			attBytes = []byte("[]")
		}
		userMsgID := "msg_" + uuid.NewString()[:12]
		if _, err := d.DB.Pool.Exec(r.Context(), `
			INSERT INTO chat_messages(id, session_id, role, content, attachments, status)
			VALUES($1,$2,'user',$3,$4::jsonb,'completed')
		`, userMsgID, sessID, req.Content, string(attBytes)); err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "保存用户消息失败")
			return
		}
		if title == "新对话" && strings.TrimSpace(req.Content) != "" {
			newTitle := truncateRunes(strings.TrimSpace(req.Content), 24)
			_, _ = d.DB.Pool.Exec(r.Context(), `UPDATE chat_sessions SET title=$2, agent_view=$3, preset_mode=$4, model_id=$5, updated_at=NOW() WHERE id=$1`,
				sessID, newTitle, view, mode, modelID)
		} else {
			_, _ = d.DB.Pool.Exec(r.Context(), `UPDATE chat_sessions SET agent_view=$2, preset_mode=$3, model_id=$4, updated_at=NOW() WHERE id=$1`,
				sessID, view, mode, modelID)
		}
		executeChatStream(w, r, d, claims.WorkspaceID, sessID, userMsgID, view, mode, modelID, req)
	}
}

func handleChatMessageRetry(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.DB == nil || d.DB.Pool == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		claims, _ := security.ClaimsFromContext(r.Context())
		msgID := chi.URLParam(r, "id")

		var sessID, role, content, view, mode, modelID string
		var attRaw []byte
		var createdAt time.Time
		err := d.DB.Pool.QueryRow(r.Context(), `
			SELECT m.session_id, m.role, m.content, m.attachments, m.created_at, s.agent_view, s.preset_mode, s.model_id
			FROM chat_messages m JOIN chat_sessions s ON s.id = m.session_id
			WHERE m.id=$1 AND s.workspace_id=$2
		`, msgID, claims.WorkspaceID).Scan(&sessID, &role, &content, &attRaw, &createdAt, &view, &mode, &modelID)
		if errors.Is(err, errNoRows) {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "消息不存在")
			return
		}
		userMsgID := msgID
		if role == "assistant" {
			// 找到该助手消息紧邻的前一条用户消息用于重放
			if err := d.DB.Pool.QueryRow(r.Context(), `
				SELECT id, content, attachments FROM chat_messages
				WHERE session_id=$1 AND role='user' AND created_at <= $2
				ORDER BY created_at DESC LIMIT 1
			`, sessID, createdAt).Scan(&userMsgID, &content, &attRaw); err != nil {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "未找到可重试的原始用户提问")
				return
			}
		}
		var atts []chatAttachment
		_ = json.Unmarshal(attRaw, &atts)
		req := chatCompletionReq{Content: content, Attachments: atts, ModelID: modelID, PresetMode: mode, AgentView: view}
		executeChatStream(w, r, d, claims.WorkspaceID, sessID, userMsgID, view, mode, modelID, req)
	}
}

func executeChatStream(w http.ResponseWriter, r *http.Request, d *common.Deps, workspaceID, sessID, userMsgID, view, mode, modelID string, req chatCompletionReq) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		common.Error(w, http.StatusInternalServerError, common.CodeInternal, "当前连接不支持 SSE 流式输出")
		return
	}

	userContent, err := buildMultimodalUserContent(r.Context(), d, workspaceID, req.Content, req.Attachments)
	if err != nil {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
		return
	}
	messages := buildPromptHistory(r.Context(), d, sessID, userMsgID, mode, userContent)
	assistantMsgID := "msg_" + uuid.NewString()[:12]
	_, _ = d.DB.Pool.Exec(r.Context(), `
		INSERT INTO chat_messages(id, session_id, role, content, status)
		VALUES($1,$2,'assistant','','streaming')
	`, assistantMsgID, sessID)

	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("X-Accel-Buffering", "no")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)

	extProvider, useExternal, routeErr := resolveChatRoute(r.Context(), d, workspaceID, view, modelID)
	useDeepSeek := !useExternal && strings.Contains(strings.ToLower(modelID), "deepseek")
	effectiveModel := resolveEffectiveModelID(modelID, useExternal, useDeepSeek, extProvider)
	routeName := "srvor_qwen3.8"
	if useDeepSeek {
		routeName = "srvor_deepseek_r1"
	} else if useExternal {
		routeName = "external_provider"
	}

	writeSSEJSON(w, flusher, "chat.start", map[string]any{
		"session_id": sessID, "user_message_id": userMsgID,
		"assistant_message_id": assistantMsgID, "message_id": assistantMsgID,
		"model": effectiveModel, "route": routeName,
	})

	if routeErr != nil {
		saveCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		usageJSON, _ := json.Marshal(map[string]any{"route": routeName, "error": routeErr.Error()})
		_, _ = d.DB.Pool.Exec(saveCtx, `UPDATE chat_messages SET status='failed', token_usage=$2::jsonb WHERE id=$1`, assistantMsgID, string(usageJSON))
		cancel()
		writeSSEJSON(w, flusher, "chat.error", map[string]any{
			"session_id": sessID, "assistant_message_id": assistantMsgID, "message_id": assistantMsgID,
			"status": "failed", "error": routeErr.Error(),
		})
		return
	}

	chatReq := srvor.ChatRequest{
		Model: effectiveModel, Messages: messages, Temperature: req.Temperature, MaxTokens: req.MaxTokens, Stream: true,
	}
	var contentBuf, reasoningBuf strings.Builder
	onDelta := func(delta srvor.ChatStreamDelta) error {
		if delta.Content != "" {
			contentBuf.WriteString(delta.Content)
		}
		if delta.ReasoningContent != "" {
			reasoningBuf.WriteString(delta.ReasoningContent)
		}
		if delta.Content != "" || delta.ReasoningContent != "" {
			writeSSEJSON(w, flusher, "chat.delta", map[string]any{
				"session_id": sessID, "assistant_message_id": assistantMsgID, "message_id": assistantMsgID,
				"content": delta.Content, "reasoning_content": delta.ReasoningContent,
			})
		}
		return r.Context().Err()
	}

	var streamErr error
	if useExternal {
		streamErr = d.SRVOR.ExternalChatStream(r.Context(), extProvider, chatReq, onDelta)
	} else {
		streamErr = d.SRVOR.ChatStream(r.Context(), chatReq, useDeepSeek, onDelta)
	}

	finalStatus := "completed"
	if streamErr != nil {
		if r.Context().Err() != nil {
			finalStatus = "stopped"
		} else {
			finalStatus = "failed"
		}
	}
	// 使用独立超时上下文确保客户端断开中途停止时仍完整保留已生成文本！
	saveCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	usageMap := map[string]any{
		"completion_chars": utf8.RuneCountInString(contentBuf.String()),
		"reasoning_chars":  utf8.RuneCountInString(reasoningBuf.String()),
		"route":            routeName,
	}
	if finalStatus == "failed" && streamErr != nil {
		usageMap["error"] = streamErr.Error()
	}
	usageJSON, _ := json.Marshal(usageMap)
	_, _ = d.DB.Pool.Exec(saveCtx, `
		UPDATE chat_messages SET content=$2, reasoning_content=$3, status=$4, token_usage=$5::jsonb WHERE id=$1
	`, assistantMsgID, contentBuf.String(), reasoningBuf.String(), finalStatus, string(usageJSON))
	_, _ = d.DB.Pool.Exec(saveCtx, `UPDATE chat_sessions SET updated_at=NOW() WHERE id=$1`, sessID)

	if finalStatus == "failed" {
		writeSSEJSON(w, flusher, "chat.error", map[string]any{
			"session_id": sessID, "assistant_message_id": assistantMsgID, "message_id": assistantMsgID,
			"status": finalStatus, "error": streamErr.Error(),
		})
		return
	}
	writeSSEJSON(w, flusher, "chat.done", map[string]any{
		"session_id": sessID, "assistant_message_id": assistantMsgID, "message_id": assistantMsgID,
		"status": finalStatus, "content_length": utf8.RuneCountInString(contentBuf.String()),
	})
}

func buildPromptHistory(ctx context.Context, d *common.Deps, sessID, excludeMsgID, mode string, latestContent any) []srvor.ChatMessage {
	msgs := []srvor.ChatMessage{{Role: "system", Content: validPresetModes[normalizePresetMode(mode)]}}
	rows, err := d.DB.Pool.Query(ctx, `
		SELECT role, content FROM (
			SELECT role, content, created_at FROM chat_messages
			WHERE session_id=$1 AND id<>$2 AND status IN ('completed','stopped') AND content <> ''
			ORDER BY created_at DESC LIMIT 20
		) t ORDER BY created_at ASC
	`, sessID, excludeMsgID)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var role, content string
			if rows.Scan(&role, &content) == nil {
				msgs = append(msgs, srvor.ChatMessage{Role: role, Content: content})
			}
		}
	}
	msgs = append(msgs, srvor.ChatMessage{Role: "user", Content: latestContent})
	return msgs
}

func resolveEffectiveModelID(rawModel string, useExternal, useDeepSeek bool, ext srvor.ExternalProvider) string {
	m := strings.TrimSpace(rawModel)
	low := strings.ToLower(m)
	if useExternal {
		if m == "" || low == "custom-super-agent" || low == "openclaw-gateway" || low == "qwen3.8-27b" {
			if strings.TrimSpace(ext.ModelID) != "" {
				return strings.TrimSpace(ext.ModelID)
			}
		}
		return m
	}
	if useDeepSeek {
		if m == "" || low == "deepseek-r1-70b" || low == "deepseek-r1" {
			return "deepseek-r1-distill-llama-70b"
		}
		return m
	}
	if m == "" || low == "qwen3.8-27b" || low == "local" || low == "srvor_local" {
		return "qwen3.8-27b"
	}
	return m
}

func resolveChatRoute(ctx context.Context, d *common.Deps, workspaceID, view, modelID string) (srvor.ExternalProvider, bool, error) {
	low := strings.ToLower(strings.TrimSpace(modelID))
	// 显式选择本地模型且非 OpenClaw 视图时，严禁被已启用的外部 super_agent 渠道劫持
	if view != "openclaw" && (low == "" || low == "qwen3.8-27b" || strings.Contains(low, "deepseek")) {
		return srvor.ExternalProvider{}, false, nil
	}
	ext, ok := resolveSuperAgentExternal(ctx, d, workspaceID, view, modelID)
	if ok {
		return ext, true, nil
	}
	if view == "openclaw" || low == "custom-super-agent" || low == "openclaw-gateway" {
		return srvor.ExternalProvider{}, false, errors.New("尚未配置或启用外部「超级智能体 / OpenClaw」API 渠道，请先前往「14 API 接入」配置，或切换回本地 Qwen3.8-27B 模型")
	}
	return srvor.ExternalProvider{}, false, nil
}

func resolveSuperAgentExternal(ctx context.Context, d *common.Deps, workspaceID, view, modelID string) (srvor.ExternalProvider, bool) {
	if strings.Contains(strings.ToLower(modelID), "deepseek") && view != "openclaw" {
		return srvor.ExternalProvider{}, false
	}
	if d == nil || d.DB == nil || d.DB.Pool == nil {
		return srvor.ExternalProvider{}, false
	}
	var baseURL, cfgModel, proto, encKey string
	var enabled bool
	var extraRaw []byte
	err := d.DB.Pool.QueryRow(ctx, `
		SELECT base_url, model_id, protocol, api_key_encrypted, enabled, extra_config
		FROM provider_configs WHERE workspace_id=$1 AND card_type='super_agent'
	`, workspaceID).Scan(&baseURL, &cfgModel, &proto, &encKey, &enabled, &extraRaw)
	if err != nil || !enabled {
		return srvor.ExternalProvider{}, false
	}
	if view == "openclaw" {
		var extra map[string]any
		if json.Unmarshal(extraRaw, &extra) == nil {
			if u, ok := extra["openclaw_url"].(string); ok && strings.TrimSpace(u) != "" {
				baseURL = strings.TrimSpace(u)
			}
		}
	}
	if strings.TrimSpace(baseURL) == "" {
		return srvor.ExternalProvider{}, false
	}
	apiKey := ""
	if encKey != "" && d.Cipher != nil {
		apiKey, _ = d.Cipher.Decrypt(encKey)
	}
	if cfgModel == "" {
		cfgModel = modelID
	}
	return srvor.ExternalProvider{
		CardType: "super_agent", BaseURL: baseURL, APIKey: apiKey, ModelID: cfgModel, Protocol: proto,
	}, true
}

func writeSSEJSON(w http.ResponseWriter, flusher http.Flusher, event string, payload any) {
	raw, _ := json.Marshal(payload)
	_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, raw)
	flusher.Flush()
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}
