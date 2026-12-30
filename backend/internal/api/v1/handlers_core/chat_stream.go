package handlers_core

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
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
	EnableTools *bool            `json:"enable_tools"`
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
	effectiveModel := resolveEffectiveModelID(modelID, useExternal, false, extProvider)
	routeName := "srvor_qwen3.8"
	if useExternal {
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

	var contentBuf, reasoningBuf strings.Builder
	var toolRecords []map[string]any
	var handoffCards []map[string]any
	var streamErr error

	enableTools := req.EnableTools == nil || *req.EnableTools
	if view == "openclaw" || (useExternal && extProvider.Protocol == "responses") {
		enableTools = false
	}

	if useExternal && extProvider.Protocol == "responses" {
		chatReq := srvor.ChatRequest{
			Model: effectiveModel, Messages: messages, Temperature: req.Temperature, MaxTokens: req.MaxTokens, Stream: true,
		}
		streamErr = d.SRVOR.ExternalChatStream(r.Context(), extProvider, chatReq, func(delta srvor.ChatStreamDelta) error {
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
		})
	} else {
		toolRecords, handoffCards, streamErr = runChatToolLoopSSE(
			r.Context(), w, flusher, d, workspaceID, sessID, assistantMsgID,
			useExternal, extProvider, effectiveModel, messages, req.Temperature, req.MaxTokens,
			enableTools, &contentBuf, &reasoningBuf,
		)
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
	if len(toolRecords) > 0 {
		usageMap["tool_calls"] = toolRecords
	}
	if len(handoffCards) > 0 {
		usageMap["handoff_cards"] = handoffCards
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
		"tool_calls": toolRecords, "handoff_cards": handoffCards,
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
	_ = useDeepSeek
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
	if m == "" || low == "qwen3.8-27b" || low == "local" || low == "srvor_local" || strings.Contains(low, "deepseek") {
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
	resolved, err := common.ResolveProvider(ctx, d, workspaceID, "super_agent")
	if err != nil || resolved == nil || !resolved.IsExternal {
		return srvor.ExternalProvider{}, false
	}
	ext := resolved.External
	if view == "openclaw" && resolved.ExtraConfig != nil {
		if u, ok := resolved.ExtraConfig["openclaw_url"].(string); ok && strings.TrimSpace(u) != "" {
			ext.BaseURL = strings.TrimSpace(u)
		}
	}
	if strings.TrimSpace(ext.BaseURL) == "" {
		return srvor.ExternalProvider{}, false
	}
	if ext.ModelID == "" {
		ext.ModelID = modelID
	}
	return ext, true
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

const maxChatToolRounds = 4

var chatStreamClient = &http.Client{Timeout: 0}

func runChatToolLoopSSE(
	ctx context.Context, w http.ResponseWriter, flusher http.Flusher, d *common.Deps,
	workspaceID, sessID, assistantMsgID string, useExternal bool, ext srvor.ExternalProvider,
	model string, initMsgs []srvor.ChatMessage, temp *float64, maxTokens int,
	enableTools bool, contentBuf, reasoningBuf *strings.Builder,
) ([]map[string]any, []map[string]any, error) {
	endpoint, apiKey := resolveChatRoundEndpoint(d, useExternal, ext)
	convMsgs := make([]map[string]any, 0, len(initMsgs)+8)
	for _, m := range initMsgs {
		convMsgs = append(convMsgs, map[string]any{"role": m.Role, "content": m.Content})
	}
	var tools []any
	if enableTools {
		tools = chatToolDefinitions()
	}
	toolRecords := make([]map[string]any, 0)
	handoffCards := make([]map[string]any, 0)

	for round := 0; round < maxChatToolRounds; round++ {
		rContent, _, rCalls, statusCode, err := streamOpenAIChatRound(
			ctx, endpoint, apiKey, model, convMsgs, tools, temp, maxTokens,
			func(deltaText, deltaReasoning string) {
				if deltaText != "" {
					contentBuf.WriteString(deltaText)
				}
				if deltaReasoning != "" {
					reasoningBuf.WriteString(deltaReasoning)
				}
				if deltaText != "" || deltaReasoning != "" {
					writeSSEJSON(w, flusher, "chat.delta", map[string]any{
						"session_id": sessID, "assistant_message_id": assistantMsgID, "message_id": assistantMsgID,
						"content": deltaText, "reasoning_content": deltaReasoning,
					})
				}
			},
		)
		// 兼容部分外部端点或简洁单测 Mock 不接收 tools 字段返回 400 的情况：首轮自动回退无 tools 直出
		if err != nil && round == 0 && len(tools) > 0 && statusCode == http.StatusBadRequest {
			tools = nil
			round--
			continue
		}
		if err != nil {
			return toolRecords, handoffCards, err
		}
		if len(rCalls) == 0 && len(tools) > 0 {
			rCalls = extractXMLToolCalls(rContent)
		}
		if len(rCalls) == 0 {
			break
		}

		assistantCallPayload := make([]map[string]any, 0, len(rCalls))
		for _, tc := range rCalls {
			assistantCallPayload = append(assistantCallPayload, map[string]any{
				"id": tc.ID, "type": "function",
				"function": map[string]any{"name": tc.Name, "arguments": tc.Arguments},
			})
		}
		convMsgs = append(convMsgs, map[string]any{
			"role": "assistant", "content": rContent, "tool_calls": assistantCallPayload,
		})

		for _, tc := range rCalls {
			writeSSEJSON(w, flusher, "chat.tool_call", map[string]any{
				"session_id": sessID, "assistant_message_id": assistantMsgID, "message_id": assistantMsgID,
				"tool_call_id": tc.ID, "tool_name": tc.Name, "title": "执行工具: " + tc.Name,
				"status": "running", "progress": 35, "arguments": tc.Arguments,
			})
			res := executeChatTool(ctx, d, workspaceID, tc.ID, tc.Name, tc.Arguments)
			toolRecords = append(toolRecords, map[string]any{
				"tool_call_id": res.ToolCallID, "tool_name": res.ToolName,
				"title": res.Title, "status": res.Status, "summary": res.Summary, "result_count": res.ResultCount,
			})
			if res.HandoffCard != nil {
				handoffCards = append(handoffCards, res.HandoffCard)
				writeSSEJSON(w, flusher, "chat.handoff", map[string]any{
					"session_id": sessID, "assistant_message_id": assistantMsgID, "message_id": assistantMsgID,
					"card": res.HandoffCard,
				})
			}
			writeSSEJSON(w, flusher, "chat.tool_result", map[string]any{
				"session_id": sessID, "assistant_message_id": assistantMsgID, "message_id": assistantMsgID,
				"tool_call_id": res.ToolCallID, "tool_name": res.ToolName, "title": res.Title,
				"status": res.Status, "progress": 100, "summary": res.Summary, "result_count": res.ResultCount,
			})
			resJSON, _ := json.Marshal(res)
			convMsgs = append(convMsgs, map[string]any{
				"role": "tool", "tool_call_id": tc.ID, "name": tc.Name, "content": string(resJSON),
			})
		}
	}
	return toolRecords, handoffCards, nil
}

func resolveChatRoundEndpoint(d *common.Deps, useExternal bool, ext srvor.ExternalProvider) (string, string) {
	if useExternal && strings.TrimSpace(ext.BaseURL) != "" {
		base := strings.TrimRight(ext.BaseURL, "/")
		if strings.HasSuffix(base, "/chat/completions") {
			return base, ext.APIKey
		}
		if strings.HasSuffix(base, "/v1") {
			return base + "/chat/completions", ext.APIKey
		}
		return base + "/v1/chat/completions", ext.APIKey
	}
	return strings.TrimRight(d.Config.SRVOR.LLMURL, "/") + "/v1/chat/completions", "EMPTY"
}

func streamOpenAIChatRound(
	ctx context.Context, endpoint, apiKey, model string, msgs []map[string]any, tools []any,
	temp *float64, maxTokens int, onDelta func(text, reasoning string),
) (string, string, []chatToolCallSpec, int, error) {
	payload := map[string]any{"model": model, "messages": msgs, "stream": true}
	if temp != nil {
		payload["temperature"] = *temp
	}
	if maxTokens > 0 {
		payload["max_tokens"] = maxTokens
	}
	if len(tools) > 0 {
		payload["tools"] = tools
		payload["tool_choice"] = "auto"
	}
	rawBody, err := json.Marshal(payload)
	if err != nil {
		return "", "", nil, 0, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(rawBody))
	if err != nil {
		return "", "", nil, 0, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")
	if apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+apiKey)
	}
	resp, err := chatStreamClient.Do(httpReq)
	if err != nil {
		return "", "", nil, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return "", "", nil, resp.StatusCode, fmt.Errorf("LLM 服务返回 %d: %s", resp.StatusCode, strings.TrimSpace(string(snippet)))
	}
	if strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "application/json") {
		var body struct {
			Choices []struct {
				Message struct {
					Content          string `json:"content"`
					ReasoningContent string `json:"reasoning_content"`
					ToolCalls        []struct {
						ID       string `json:"id"`
						Function struct {
							Name      string `json:"name"`
							Arguments string `json:"arguments"`
						} `json:"function"`
					} `json:"tool_calls"`
				} `json:"message"`
			} `json:"choices"`
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&body); err != nil || len(body.Choices) == 0 {
			return "", "", nil, resp.StatusCode, err
		}
		m := body.Choices[0].Message
		if m.Content != "" || m.ReasoningContent != "" {
			onDelta(m.Content, m.ReasoningContent)
		}
		calls := make([]chatToolCallSpec, 0, len(m.ToolCalls))
		for i, tc := range m.ToolCalls {
			id := tc.ID
			if id == "" {
				id = fmt.Sprintf("call_%d", i+1)
			}
			calls = append(calls, chatToolCallSpec{ID: id, Name: tc.Function.Name, Arguments: tc.Function.Arguments})
		}
		return m.Content, m.ReasoningContent, calls, resp.StatusCode, nil
	}
	return consumeChatSSEStream(ctx, resp.Body, onDelta, resp.StatusCode)
}

var xmlToolCallRe = regexp.MustCompile(`(?s)<tool_call>\s*(\{.*?\})\s*</tool_call>`)

func extractXMLToolCalls(content string) []chatToolCallSpec {
	matches := xmlToolCallRe.FindAllStringSubmatch(content, -1)
	if len(matches) == 0 {
		return nil
	}
	calls := make([]chatToolCallSpec, 0, len(matches))
	for i, m := range matches {
		var parsed struct {
			Name      string `json:"name"`
			Arguments any    `json:"arguments"`
		}
		if json.Unmarshal([]byte(m[1]), &parsed) != nil || strings.TrimSpace(parsed.Name) == "" {
			continue
		}
		argStr := "{}"
		switch v := parsed.Arguments.(type) {
		case string:
			argStr = v
		default:
			if b, err := json.Marshal(v); err == nil {
				argStr = string(b)
			}
		}
		calls = append(calls, chatToolCallSpec{ID: fmt.Sprintf("call_xml_%d", i+1), Name: parsed.Name, Arguments: argStr})
	}
	return calls
}

func consumeChatSSEStream(
	ctx context.Context, body io.Reader, onDelta func(text, reasoning string), statusCode int,
) (string, string, []chatToolCallSpec, int, error) {
	var contentBuf, reasoningBuf strings.Builder
	type accCall struct {
		id   string
		name string
		args strings.Builder
	}
	callMap := map[int]*accCall{}
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		if ctx.Err() != nil {
			return contentBuf.String(), reasoningBuf.String(), nil, statusCode, ctx.Err()
		}
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" || data == "[DONE]" {
			continue
		}
		var chunk struct {
			Choices []struct {
				Delta struct {
					Content          string `json:"content"`
					ReasoningContent string `json:"reasoning_content"`
					ToolCalls        []struct {
						Index    int    `json:"index"`
						ID       string `json:"id"`
						Function struct {
							Name      string `json:"name"`
							Arguments string `json:"arguments"`
						} `json:"function"`
					} `json:"tool_calls"`
				} `json:"delta"`
			} `json:"choices"`
		}
		if err := json.Unmarshal([]byte(data), &chunk); err != nil || len(chunk.Choices) == 0 {
			continue
		}
		dlt := chunk.Choices[0].Delta
		if dlt.Content != "" || dlt.ReasoningContent != "" {
			contentBuf.WriteString(dlt.Content)
			reasoningBuf.WriteString(dlt.ReasoningContent)
			onDelta(dlt.Content, dlt.ReasoningContent)
		}
		for _, tc := range dlt.ToolCalls {
			entry, ok := callMap[tc.Index]
			if !ok {
				entry = &accCall{id: tc.ID}
				callMap[tc.Index] = entry
			}
			if tc.ID != "" {
				entry.id = tc.ID
			}
			if tc.Function.Name != "" {
				entry.name += tc.Function.Name
			}
			if tc.Function.Arguments != "" {
				entry.args.WriteString(tc.Function.Arguments)
			}
		}
	}
	calls := make([]chatToolCallSpec, 0, len(callMap))
	for i := 0; i < len(callMap); i++ {
		if entry, ok := callMap[i]; ok && entry.name != "" {
			id := entry.id
			if id == "" {
				id = fmt.Sprintf("call_%d", i+1)
			}
			calls = append(calls, chatToolCallSpec{ID: id, Name: entry.name, Arguments: entry.args.String()})
		}
	}
	return contentBuf.String(), reasoningBuf.String(), calls, statusCode, scanner.Err()
}
