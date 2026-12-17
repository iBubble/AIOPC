package handlers_clip_ops

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/srvor"
)

func strFromAny(v any) string {
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case fmt.Stringer:
		return t.String()
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case int:
		return strconv.Itoa(t)
	case int64:
		return strconv.FormatInt(t, 10)
	}
	return ""
}

func intFromAny(v any) int {
	switch t := v.(type) {
	case int:
		return t
	case int64:
		return int(t)
	case float64:
		return int(t)
	case json.Number:
		n, _ := t.Int64()
		return int(n)
	case string:
		n, _ := strconv.Atoi(strings.TrimSpace(t))
		return n
	}
	return 0
}

func floatFromAny(v any) float64 {
	switch t := v.(type) {
	case float64:
		return t
	case float32:
		return float64(t)
	case int:
		return float64(t)
	case int64:
		return float64(t)
	case json.Number:
		f, _ := t.Float64()
		return f
	case string:
		f, _ := strconv.ParseFloat(strings.TrimSpace(t), 64)
		return f
	}
	return 0
}

// resolveAssetFilePath 按配置目录和常见相对路径定位 assets 下的 JSON 资产文件。
func resolveAssetFilePath(d *common.Deps, relParts ...string) string {
	candidates := make([]string, 0, 4)
	if d != nil && d.Config != nil && d.Config.AssetsDir != "" {
		candidates = append(candidates, filepath.Join(append([]string{d.Config.AssetsDir}, relParts...)...))
	}
	candidates = append(candidates,
		filepath.Join(append([]string{"..", "assets"}, relParts...)...),
		filepath.Join(append([]string{"assets"}, relParts...)...),
		filepath.Join(append([]string{"/Users/gemini/Projects/Own/OPC/assets"}, relParts...)...),
	)
	for _, p := range candidates {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return candidates[0]
}

// loadExternalProvider 从 provider_configs 读取工作空间自定义模型配置并解密 API Key。
func loadExternalProvider(ctx context.Context, d *common.Deps, workspaceID, cardType string) (*srvor.ExternalProvider, error) {
	if d == nil || d.DB == nil || d.DB.Pool == nil || d.Cipher == nil {
		return nil, nil
	}
	var baseURL, modelID, protocol, encKey string
	var enabled bool
	err := d.DB.Pool.QueryRow(ctx, `
		SELECT base_url, model_id, protocol, api_key_encrypted, enabled
		FROM provider_configs
		WHERE workspace_id=$1 AND card_type=$2
	`, workspaceID, cardType).Scan(&baseURL, &modelID, &protocol, &encKey, &enabled)
	if err != nil || !enabled || strings.TrimSpace(baseURL) == "" {
		return nil, nil
	}
	plainKey, err := d.Cipher.Decrypt(encKey)
	if err != nil {
		return nil, err
	}
	return &srvor.ExternalProvider{
		CardType: cardType,
		BaseURL:  baseURL,
		APIKey:   plainKey,
		ModelID:  modelID,
		Protocol: protocol,
	}, nil
}

var clipThinkRe = regexp.MustCompile(`(?s)<think>.*?</think>`)

// runLLMChat 优先路由至工作空间配置的外部大模型卡片，否则回落本机 SRVOR Qwen3.8-27B。
func runLLMChat(
	ctx context.Context, d *common.Deps, workspaceID, preferredCard, overrideModel string,
	messages []srvor.ChatMessage, temperature float64, maxTokens int,
) (string, string, error) {
	if d == nil || d.SRVOR == nil {
		return "", "", fmt.Errorf("模型客户端未初始化")
	}
	temp := temperature
	effMaxTokens := maxTokens
	if effMaxTokens > 0 && effMaxTokens < 4096 {
		effMaxTokens = 4096 // 防止 Qwen3.8/DeepSeek 思考链耗尽 token 导致 content 为空
	}
	req := srvor.ChatRequest{
		Model:           overrideModel,
		Messages:        messages,
		Temperature:     &temp,
		MaxTokens:       effMaxTokens,
		DisableThinking: !strings.Contains(strings.ToLower(overrideModel), "deepseek"),
	}
	if preferredCard != "" {
		if ext, err := loadExternalProvider(ctx, d, workspaceID, preferredCard); err == nil && ext != nil {
			var sb strings.Builder
			err := d.SRVOR.ExternalChatStream(ctx, *ext, req, func(delta srvor.ChatStreamDelta) error {
				sb.WriteString(delta.Content)
				return nil
			})
			if err == nil && strings.TrimSpace(sb.String()) != "" {
				usedModel := req.Model
				if usedModel == "" {
					usedModel = ext.ModelID
				}
				return strings.TrimSpace(clipThinkRe.ReplaceAllString(sb.String(), "")), usedModel, nil
			}
		}
	}
	useDeepSeek := strings.Contains(strings.ToLower(overrideModel), "deepseek")
	resp, err := d.SRVOR.ChatCompletions(ctx, req, useDeepSeek)
	if err != nil {
		return "", "", err
	}
	if len(resp.Choices) == 0 {
		return "", resp.Model, fmt.Errorf("模型未返回有效内容")
	}
	msg := resp.Choices[0].Message
	clean := strings.TrimSpace(clipThinkRe.ReplaceAllString(msg.Content, ""))
	if clean == "" {
		clean = strings.TrimSpace(clipThinkRe.ReplaceAllString(msg.ReasoningContent, ""))
	}
	return clean, resp.Model, nil
}

// failTaskSafe 使用独立超时上下文安全将任务置为 failed，stage 保持简短、完整报错写入 error_message，避免触发列宽溢出。
func failTaskSafe(d *common.Deps, workspaceID, taskID, msg string) {
	if d == nil || d.Queue == nil {
		return
	}
	fCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = d.Queue.UpdateProgress(fCtx, workspaceID, taskID, queue.StatusFailed, 0, 0, 0, "执行失败", msg, "", nil)
}

// recoverClipOpsPanic 统一捕获后台协程 panic 并置任务失败。
func recoverClipOpsPanic(d *common.Deps, workspaceID, taskID, workerName string, onFail func(ctx context.Context)) {
	if r := recover(); r != nil {
		slog.Error("剪辑/复刻/短剧后台任务发生异常崩溃", "worker", workerName, "task_id", taskID, "panic", r)
		msg := fmt.Sprintf("%s内部异常: %v", workerName, r)
		failTaskSafe(d, workspaceID, taskID, msg)
		if onFail != nil {
			fCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			onFail(fCtx)
			cancel()
		}
	}
}

// extractJSONBlock 从大模型可能包裹在 ```json ... ``` 或附带解释文本的输出中提取合法 JSON。
func extractJSONBlock(raw string) string {
	s := strings.TrimSpace(raw)
	if idx := strings.Index(s, "```json"); idx >= 0 {
		s = s[idx+len("```json"):]
		if end := strings.Index(s, "```"); end >= 0 {
			s = s[:end]
		}
		return strings.TrimSpace(s)
	}
	if idx := strings.Index(s, "```"); idx >= 0 {
		s = s[idx+len("```"):]
		if end := strings.Index(s, "```"); end >= 0 {
			s = s[:end]
		}
		return strings.TrimSpace(s)
	}
	firstObj := strings.Index(s, "{")
	firstArr := strings.Index(s, "[")
	start := -1
	endChar := byte('}')
	if firstObj >= 0 && (firstArr < 0 || firstObj < firstArr) {
		start = firstObj
		endChar = '}'
	} else if firstArr >= 0 {
		start = firstArr
		endChar = ']'
	}
	if start >= 0 {
		if end := strings.LastIndexByte(s, endChar); end > start {
			return strings.TrimSpace(s[start : end+1])
		}
	}
	return s
}

// downloadURLToTemp 安全拉取 http/https 远程视频至本地存储临时路径（限 512MB）。
func downloadURLToTemp(ctx context.Context, rawURL, dstPath string) (int64, error) {
	if !strings.HasPrefix(rawURL, "http://") && !strings.HasPrefix(rawURL, "https://") {
		return 0, fmt.Errorf("仅支持 http/https 视频链接")
	}
	cli := &http.Client{Timeout: 5 * time.Minute}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("User-Agent", "AI-OPC-Worker/1.0")
	resp, err := cli.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return 0, fmt.Errorf("下载链接返回状态码 %d", resp.StatusCode)
	}
	if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
		return 0, err
	}
	f, err := os.Create(dstPath)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	return io.Copy(f, io.LimitReader(resp.Body, 512*1024*1024))
}
