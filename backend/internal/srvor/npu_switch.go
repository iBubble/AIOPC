package srvor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const defaultNPU5SwitchdTokenFile = "/mnt/data/srvor/webui/data/switch_token"

var (
	npuSwitchPollInterval = 2 * time.Second
	npuSwitchMaxWait      = 320 * time.Second
)

type npuSwitchServiceState struct {
	Running bool `json:"running"`
	Healthy bool `json:"healthy"`
	Port    int  `json:"port"`
}

type npuSwitchStatus struct {
	ActiveMode   string                           `json:"active_mode"`
	Switching    bool                             `json:"switching"`
	TargetMode   string                           `json:"target_mode"`
	Stage        string                           `json:"stage"`
	LastError    string                           `json:"last_error"`
	Services     map[string]npuSwitchServiceState `json:"services"`
	WeightsReady map[string]bool                  `json:"weights_ready"`
}

func loadSwitchdToken() string {
	if tok := strings.TrimSpace(os.Getenv("SRVOR_NPU5_SWITCHD_TOKEN")); tok != "" {
		return tok
	}
	path := strings.TrimSpace(os.Getenv("SRVOR_NPU5_SWITCHD_TOKEN_FILE"))
	if path == "" {
		path = defaultNPU5SwitchdTokenFile
	}
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}

func isUpstreamUnreachableErr(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) {
		return false
	}
	msg := strings.ToLower(err.Error())
	for _, pat := range []string{
		"connection refused", "connect:", "dial tcp", "eof",
		"no such host", "上游服务状态码 502", "上游服务状态码 503",
	} {
		if strings.Contains(msg, pat) {
			return true
		}
	}
	return false
}

func (c *Client) fetchNPU2Status(ctx context.Context, baseURL, token string) (*npuSwitchStatus, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, strings.TrimRight(baseURL, "/")+"/status", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Switch-Token", token)
	// 复用 Client 长连接池，避免高频轮询反复新建 http.Client 引发连接泄漏
	resp, err := c.getHTTPClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("查询 NPU 2 状态失败 (HTTP %d)", resp.StatusCode)
	}
	var st npuSwitchStatus
	if err := json.Unmarshal(raw, &st); err != nil {
		return nil, fmt.Errorf("解析 NPU 2 状态响应失败: %w", err)
	}
	return &st, nil
}

func (c *Client) triggerNPU2Switch(ctx context.Context, baseURL, token, targetMode string) error {
	reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	body, _ := json.Marshal(map[string]string{"mode": targetMode})
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, strings.TrimRight(baseURL, "/")+"/switch", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Switch-Token", token)
	// 复用 Client 长连接池，由外层 reqCtx 精确控制 10s 单次切卡请求超时
	resp, err := c.getHTTPClient().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 8*1024))
	if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusAccepted || resp.StatusCode == http.StatusConflict {
		return nil
	}
	return fmt.Errorf("触发 NPU 2 切换至 %s 失败 (HTTP %d)", targetMode, resp.StatusCode)
}

func formatNPU2Failure(engineLabel, activeMode, targetMode, detail string) error {
	reason := strings.TrimSpace(detail)
	if reason == "" {
		reason = "上游守护进程未报告详细原因"
	}
	if activeMode == "" {
		activeMode = "未知"
	}
	return fmt.Errorf("%s 当前不可用（NPU 2 处于 %s 模式），自动切换至 %s 失败（%s），请稍后重试或临时切换至 Qwen-Edit-2511",
		engineLabel, activeMode, targetMode, reason)
}

// ensureNPU2Mode 在上游生图服务拒连时按需调用官方 npu5_switchd 自动切卡并等待健康就绪。
func (c *Client) ensureNPU2Mode(ctx context.Context, targetMode, svcKey, engineLabel string) (bool, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(c.cfg.NPU5SwitchdURL), "/")
	token := loadSwitchdToken()
	if baseURL == "" || token == "" {
		return false, nil
	}
	unlock, lockErr := c.acquireSwitchLock(ctx)
	if lockErr != nil {
		return false, fmt.Errorf("%s 自动切卡等待被取消或超时（%w）", engineLabel, lockErr)
	}
	defer unlock()

	st, err := c.fetchNPU2Status(ctx, baseURL, token)
	if err != nil {
		return false, fmt.Errorf("%s 无法连接且 NPU 2 模式检查失败（%w），请稍后重试或切换至 Qwen-Edit-2511", engineLabel, err)
	}
	if svc := st.Services[svcKey]; svc.Running && svc.Healthy {
		EmitInferStatus(ctx, InferQueueEvent{Status: "running", Engine: engineLabel})
		return true, nil
	}
	if ready, ok := st.WeightsReady[svcKey]; ok && !ready {
		return false, fmt.Errorf("%s 模型权重尚未就绪，暂无法自动启动，请先检查本地权重或切换至 Qwen-Edit-2511", engineLabel)
	}
	EmitInferStatus(ctx, InferQueueEvent{Status: "queued", Engine: engineLabel, Reason: "等待 NPU 模型切卡就绪"})
	if !st.Switching {
		if err := c.triggerNPU2Switch(ctx, baseURL, token, targetMode); err != nil {
			return false, formatNPU2Failure(engineLabel, st.ActiveMode, targetMode, err.Error())
		}
	}

	deadline := time.Now().Add(npuSwitchMaxWait)
	for time.Now().Before(deadline) {
		timer := time.NewTimer(npuSwitchPollInterval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return false, fmt.Errorf("%s 自动切卡等待被取消或超时（%w）", engineLabel, ctx.Err())
		case <-timer.C:
		}
		cur, err := c.fetchNPU2Status(ctx, baseURL, token)
		if err != nil {
			continue
		}
		if svc := cur.Services[svcKey]; svc.Running && svc.Healthy {
			EmitInferStatus(ctx, InferQueueEvent{Status: "running", Engine: engineLabel})
			return true, nil
		}
		if !cur.Switching {
			if cur.Stage == "failed" {
				return false, formatNPU2Failure(engineLabel, cur.ActiveMode, targetMode, cur.LastError)
			}
			if cur.TargetMode != targetMode && cur.ActiveMode != targetMode {
				if err := c.triggerNPU2Switch(ctx, baseURL, token, targetMode); err != nil {
					return false, formatNPU2Failure(engineLabel, cur.ActiveMode, targetMode, err.Error())
				}
			}
		}
	}
	return false, formatNPU2Failure(engineLabel, st.ActiveMode, targetMode, "等待服务健康就绪超时")
}
