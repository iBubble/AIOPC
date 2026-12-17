package srvor

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// ExternalProvider 描述用户工作空间解密后的外部第三方 API 路由凭据。
type ExternalProvider struct {
	CardType string // super_agent | image_std | image_26 | image_async | video_api | director_m4 | volc_tts_v3 | kf_llm | avatar_main | avatar_relay
	BaseURL  string
	APIKey   string
	ModelID  string
	Protocol string // chat_completions | responses | openai_image | async_task
}

// ExternalChatStream 按配置动态适配 OpenAI Chat Completions / Responses / MiniMax-M4 等外部大模型。
func (c *Client) ExternalChatStream(ctx context.Context, p ExternalProvider, req ChatRequest, onDelta func(ChatStreamDelta) error) error {
	base := strings.TrimRight(p.BaseURL, "/")
	if base == "" {
		return c.ChatStream(ctx, req, false, onDelta)
	}
	lowModel := strings.ToLower(strings.TrimSpace(req.Model))
	if (lowModel == "" || lowModel == "custom-super-agent" || lowModel == "openclaw-gateway") && p.ModelID != "" {
		req.Model = p.ModelID
	}
	endpoint := base
	if p.Protocol == "responses" {
		if !strings.HasSuffix(endpoint, "/responses") {
			if strings.HasSuffix(endpoint, "/v1") {
				endpoint += "/responses"
			} else {
				endpoint += "/v1/responses"
			}
		}
		return c.callExternalResponses(ctx, endpoint, p.APIKey, req, onDelta)
	}
	if !strings.HasSuffix(endpoint, "/chat/completions") {
		if strings.HasSuffix(endpoint, "/v1") {
			endpoint += "/chat/completions"
		} else {
			endpoint += "/v1/chat/completions"
		}
	}
	return c.streamOpenAIChat(ctx, endpoint, p.APIKey, req, onDelta)
}

func (c *Client) callExternalResponses(ctx context.Context, endpoint, apiKey string, req ChatRequest, onDelta func(ChatStreamDelta) error) error {
	payload := map[string]any{"model": req.Model, "input": req.Messages}
	b, _ := json.Marshal(payload)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(b))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+apiKey)
	}
	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16*1024*1024))
	if err != nil {
		return err
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("外部 Responses API 返回 %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var out struct {
		OutputText string `json:"output_text"`
	}
	_ = json.Unmarshal(raw, &out)
	return onDelta(ChatStreamDelta{Content: out.OutputText, FinishReason: "stop"})
}

// ExternalListModels 动态拉取外部中转站 /v1/models 可用模型清单（用于 API 接入卡片）。
func (c *Client) ExternalListModels(ctx context.Context, baseURL, apiKey string) ([]string, error) {
	base := strings.TrimRight(baseURL, "/")
	endpoint := base + "/v1/models"
	if strings.HasSuffix(base, "/v1") {
		endpoint = base + "/models"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8*1024*1024))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("拉取模型列表失败 %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var parsed struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(parsed.Data))
	for _, item := range parsed.Data {
		if item.ID != "" {
			ids = append(ids, item.ID)
		}
	}
	return ids, nil
}

// ExternalJSONCall 通用适配器：调用 Image 2.6 / GPT Image 异步 / 火山豆包 V3 / 全驱数字人主站与中转站 API。
func (c *Client) ExternalJSONCall(ctx context.Context, method, fullURL, apiKey string, extraHeaders map[string]string, payload any) (map[string]any, error) {
	var bodyReader io.Reader
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		bodyReader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, fullURL, bodyReader)
	if err != nil {
		return nil, err
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	for k, v := range extraHeaders {
		req.Header.Set(k, v)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 32*1024*1024))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("外部渠道 %s 返回 %d: %s", fullURL, resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return map[string]any{"raw": string(raw)}, nil
	}
	return out, nil
}
