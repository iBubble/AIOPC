package srvor

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// applyThinkingPolicy 若开启 DisableThinking 且未显式提供 chat_template_kwargs，则自动注入关闭思考链参数（实测 Qwen3.8 提速 5-15 倍）。
func applyThinkingPolicy(req *ChatRequest) {
	if req == nil || !req.DisableThinking {
		return
	}
	if req.ChatTemplateKwargs == nil {
		req.ChatTemplateKwargs = map[string]any{"enable_thinking": false}
		return
	}
	if _, exists := req.ChatTemplateKwargs["enable_thinking"]; !exists {
		cp := make(map[string]any, len(req.ChatTemplateKwargs)+1)
		for k, v := range req.ChatTemplateKwargs {
			cp[k] = v
		}
		cp["enable_thinking"] = false
		req.ChatTemplateKwargs = cp
	}
}

// ChatCompletions 调用本机 Qwen3.8-27B（默认，支持 VLM 视觉理解）或 DeepSeek-R1-70B 同步推理。
func (c *Client) ChatCompletions(ctx context.Context, req ChatRequest, useDeepSeek bool) (*ChatResponse, error) {
	endpoint := c.cfg.LLMURL + "/v1/chat/completions"
	if useDeepSeek {
		endpoint = c.cfg.DeepSeekURL + "/v1/chat/completions"
		if req.Model == "" || strings.EqualFold(req.Model, "deepseek-r1-70b") {
			req.Model = "deepseek-r1-distill-llama-70b"
		}
	} else if req.Model == "" {
		req.Model = "qwen3.8-27b"
	}
	req.Stream = false
	applyThinkingPolicy(&req)
	bodyBytes, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	resp, err := c.doWithRetry(ctx, c.httpClient, func() (*http.Request, error) {
		r, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
		if err != nil {
			return nil, err
		}
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Authorization", "Bearer EMPTY")
		return r, nil
	}, 2)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16*1024*1024))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("LLM 服务返回 %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var out ChatResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("解析 LLM 响应失败: %w", err)
	}
	return &out, nil
}

// ChatStream 调用 Qwen3.8-27B 或 DeepSeek-R1-70B 并以 SSE 增量回调每个 Token 片段。
func (c *Client) ChatStream(ctx context.Context, req ChatRequest, useDeepSeek bool, onDelta func(ChatStreamDelta) error) error {
	endpoint := c.cfg.LLMURL + "/v1/chat/completions"
	if useDeepSeek {
		endpoint = c.cfg.DeepSeekURL + "/v1/chat/completions"
		if req.Model == "" || strings.EqualFold(req.Model, "deepseek-r1-70b") {
			req.Model = "deepseek-r1-distill-llama-70b"
		}
	} else if req.Model == "" {
		req.Model = "qwen3.8-27b"
	}
	applyThinkingPolicy(&req)
	return c.streamOpenAIChat(ctx, endpoint, "EMPTY", req, onDelta)
}

func (c *Client) streamOpenAIChat(ctx context.Context, endpoint, apiKey string, req ChatRequest, onDelta func(ChatStreamDelta) error) error {
	req.Stream = true
	bodyBytes, err := json.Marshal(req)
	if err != nil {
		return err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")
	if apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+apiKey)
	}

	resp, err := c.streamClient.Do(httpReq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("流式 LLM 返回 %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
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
				} `json:"delta"`
				FinishReason string `json:"finish_reason"`
			} `json:"choices"`
		}
		if err := json.Unmarshal([]byte(data), &chunk); err != nil || len(chunk.Choices) == 0 {
			continue
		}
		ch := chunk.Choices[0]
		if err := onDelta(ChatStreamDelta{
			Content:          ch.Delta.Content,
			ReasoningContent: ch.Delta.ReasoningContent,
			FinishReason:     ch.FinishReason,
		}); err != nil {
			return err
		}
	}
	return scanner.Err()
}
