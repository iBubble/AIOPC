package srvor

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/ai-opc/opc-server/internal/config"
)

const (
	TurboFL2V4StepPath  = "/mnt/data/srvor/weights/loras/minimax-h3/h3-turbo4-v12"
	TurboFL2V8StepPath  = "/mnt/data/srvor/weights/loras/minimax-h3/h3-turbo8-fl2v-v12"
	TurboRef2V8StepPath = "/mnt/data/srvor/weights/loras/minimax-h3/h3-turbo8-ref2v-v11"
	TurboPika4StepPath  = "/mnt/data/srvor/weights/loras/minimax-h3/h3-pika-flex-4step-lite"
	LoRAUpscale2KPath   = "/mnt/data/srvor/weights/loras/qwen-edit-2511/qwen2511-upscale-2k"
	LoRAMultiAnglesPath = "/mnt/data/srvor/weights/loras/qwen-edit-2511/qwen2511-multi-angles"
	LoRABulletTimePath  = "/mnt/data/srvor/weights/loras/minimax-h3/h3-bullet-time"
)

// Client 封装本机 SRVOR 全模态推理服务与外部自定义 API 适配器。
type Client struct {
	cfg           config.SRVORConfig
	httpClient    *http.Client
	streamClient  *http.Client
	videoClient   *http.Client
	switchSem     chan struct{} // 支持 ctx.Done() 中断抢占的 NPU 切卡互斥通道
	switchSemOnce sync.Once
	slotGate      *inferenceSlotGate
	slotGateOnce  sync.Once
}

func (c *Client) getHTTPClient() *http.Client {
	if c != nil && c.httpClient != nil {
		return c.httpClient
	}
	return http.DefaultClient
}

func (c *Client) getSwitchSem() chan struct{} {
	c.switchSemOnce.Do(func() {
		if c.switchSem == nil {
			c.switchSem = make(chan struct{}, 1)
		}
	})
	return c.switchSem
}

// acquireSwitchLock 使用容量为 1 的通道互斥锁保护 NPU 切卡流程，支持 ctx 取消时立即中断等待。
func (c *Client) acquireSwitchLock(ctx context.Context) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	sem := c.getSwitchSem()
	select {
	case sem <- struct{}{}:
		var once sync.Once
		return func() {
			once.Do(func() { <-sem })
		}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (c *Client) getSlotGate() *inferenceSlotGate {
	if c == nil {
		return nil
	}
	c.slotGateOnce.Do(func() {
		if c.slotGate == nil {
			c.slotGate = newInferenceSlotGate()
		}
	})
	return c.slotGate
}

// NewClient 初始化 SRVOR 强类型客户端（含长耗时视频超时与无超时 SSE 客户端）。
func NewClient(cfg config.SRVORConfig) *Client {
	dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 60 * time.Second}
	baseTransport := &http.Transport{
		DialContext:           dialer.DialContext,
		MaxIdleConns:          64,
		MaxIdleConnsPerHost:   16,
		IdleConnTimeout:       90 * time.Second,
		ResponseHeaderTimeout: 15 * time.Minute,
	}
	videoTransport := baseTransport.Clone()
	videoTransport.ResponseHeaderTimeout = 90 * time.Minute

	return &Client{
		cfg: cfg,
		httpClient: &http.Client{
			Transport: baseTransport,
			Timeout:   15 * time.Minute,
		},
		streamClient: &http.Client{
			Transport: baseTransport,
			Timeout:   0, // SSE 长流不设整体超时，由 context 控制取消
		},
		videoClient: &http.Client{
			Transport: videoTransport,
			Timeout:   90 * time.Minute,
		},
		switchSem: make(chan struct{}, 1),
		slotGate:  newInferenceSlotGate(),
	}
}

// doWithRetry 对瞬时网络错误或 502/503/504 执行指数退避重试（最多 3 次）。
func (c *Client) doWithRetry(ctx context.Context, cli *http.Client, makeReq func() (*http.Request, error), maxAttempts int) (*http.Response, error) {
	if maxAttempts <= 0 {
		maxAttempts = 3
	}
	var lastErr error
	backoff := 400 * time.Millisecond
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		req, err := makeReq()
		if err != nil {
			return nil, err
		}
		resp, err := cli.Do(req)
		if err == nil && resp.StatusCode < 500 && resp.StatusCode != http.StatusTooManyRequests {
			return resp, nil
		}
		if err != nil {
			lastErr = err
		} else {
			bodySnippet, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
			_ = resp.Body.Close()
			lastErr = fmt.Errorf("上游服务状态码 %d: %s", resp.StatusCode, strings.TrimSpace(string(bodySnippet)))
			if resp.StatusCode < 500 && resp.StatusCode != http.StatusTooManyRequests {
				return nil, lastErr
			}
		}
		if attempt == maxAttempts {
			break
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(backoff):
			backoff *= 2
		}
	}
	return nil, lastErr
}

// HealthSnapshot 并发探活本机全部 SRVOR 全模态推理节点状态，供系统中心和顶栏徽标使用。
func (c *Client) HealthSnapshot(ctx context.Context) map[string]any {
	targets := map[string]string{
		"gateway":       c.cfg.GatewayURL + "/healthz",
		"llm_qwen":      c.cfg.LLMURL + "/v1/models",
		"t2i_zimage":    c.cfg.T2IURL + "/v1/models",
		"i2i_qwen":      c.cfg.I2IURL + "/v1/models",
		"video_h3":      c.cfg.VideoURL + "/v1/models",
		"music_yue2":    c.cfg.MusicURL + "/healthz",
		"voiceclone":    c.cfg.VoiceCloneURL + "/healthz",
		"cosyvoice3":    c.cfg.CosyVoiceURL + "/healthz",
		"subtitle":      c.cfg.SubtitleURL + "/healthz",
		"lipsync":       c.cfg.LipsyncURL + "/health",
		"avatar_engine": c.avatarEngineBaseURL() + "/healthz",
	}
	serviceLabels := map[string]string{
		"avatar_engine": "Wan2.2-S2V-14B 全身数字人引擎",
	}
	result := make(map[string]any, len(targets))
	probeCli := &http.Client{Timeout: 3 * time.Second}
	var (
		wg          sync.WaitGroup
		mu          sync.Mutex
		onlineCount int
	)
	for name, endpoint := range targets {
		wg.Add(1)
		go func(svcName, url string) {
			defer wg.Done()
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
			if err != nil {
				entry := map[string]any{"online": false, "error": err.Error()}
				if lbl, hasLbl := serviceLabels[svcName]; hasLbl {
					entry["name"] = lbl
				}
				mu.Lock()
				result[svcName] = entry
				mu.Unlock()
				return
			}
			resp, err := probeCli.Do(req)
			if err != nil {
				entry := map[string]any{"online": false, "error": err.Error()}
				if lbl, hasLbl := serviceLabels[svcName]; hasLbl {
					entry["name"] = lbl
				}
				mu.Lock()
				result[svcName] = entry
				mu.Unlock()
				return
			}
			_ = resp.Body.Close()
			ok := resp.StatusCode >= 200 && resp.StatusCode < 300
			entry := map[string]any{"online": ok, "status_code": resp.StatusCode, "endpoint": url}
			if lbl, hasLbl := serviceLabels[svcName]; hasLbl {
				entry["name"] = lbl
			}
			mu.Lock()
			if ok {
				onlineCount++
			}
			result[svcName] = entry
			mu.Unlock()
		}(name, endpoint)
	}
	wg.Wait()
	return map[string]any{
		"online_count": onlineCount,
		"total_count":  len(targets),
		"services":     result,
	}
}

func writeFilePart(mw *multipart.Writer, fieldName string, part FilePart) error {
	name := part.Filename
	if name == "" {
		name = "upload.bin"
	}
	fw, err := mw.CreateFormFile(fieldName, name)
	if err != nil {
		return err
	}
	if part.Reader != nil {
		_, err = io.Copy(fw, part.Reader)
		return err
	}
	_, err = io.Copy(fw, bytes.NewReader(part.Data))
	return err
}

func decodeBinaryOrJSON(resp *http.Response, maxBytes int64) (*BinaryOrJSONResult, error) {
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("SRVOR 服务返回 %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	headers := map[string]string{}
	for k, v := range resp.Header {
		if len(v) > 0 {
			headers[k] = v[0]
		}
	}
	if strings.Contains(ct, "application/json") {
		var payload map[string]any
		_ = json.Unmarshal(raw, &payload)
		return &BinaryOrJSONResult{ContentType: ct, IsBinary: false, JSONPayload: payload, Headers: headers}, nil
	}
	return &BinaryOrJSONResult{ContentType: ct, IsBinary: true, BinaryData: raw, Headers: headers}, nil
}
