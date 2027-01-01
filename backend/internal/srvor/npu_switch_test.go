package srvor

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ai-opc/opc-server/internal/config"
)

func reserveClosedAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("监听临时端口失败: %v", err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return addr
}

func startStubImageServer(t *testing.T, addr string) {
	t.Helper()
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatalf("重新占用端口 %s 失败: %v", addr, err)
	}
	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[{"b64_json":"aGVsbG8="}],"output_format":"png"}`))
		}),
	}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
}

func TestGenerateZImageAutoSwitchAndRetrySuccess(t *testing.T) {
	prevPoll := npuSwitchPollInterval
	npuSwitchPollInterval = 15 * time.Millisecond
	t.Cleanup(func() { npuSwitchPollInterval = prevPoll })
	t.Setenv("SRVOR_NPU5_SWITCHD_TOKEN", "secret-switch-tok")

	addr := reserveClosedAddr(t)
	var mu sync.Mutex
	activeMode := "h3-image-4k"
	zHealthy := false
	switchModes := []string{}

	switchd := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Switch-Token") != "secret-switch-tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if r.Method == http.MethodGet && r.URL.Path == "/status" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"active_mode": activeMode, "switching": false, "stage": "idle",
				"weights_ready": map[string]bool{"z_image": true, "h3_image": true},
				"services": map[string]any{
					"z_image": map[string]any{"running": zHealthy, "healthy": zHealthy, "port": 29103},
				},
			})
			return
		}
		if r.Method == http.MethodPost && r.URL.Path == "/switch" {
			var body struct {
				Mode string `json:"mode"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			switchModes = append(switchModes, body.Mode)
			startStubImageServer(t, addr)
			activeMode = body.Mode
			zHealthy = true
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"accepted":true,"target_mode":"dual-resident"}`))
		}
	}))
	defer switchd.Close()

	cli := NewClient(config.SRVORConfig{T2IURL: "http://" + addr, NPU5SwitchdURL: switchd.URL})
	res, err := cli.GenerateZImage(context.Background(), ZImageRequest{Prompt: "极简青瓷茶壶"})
	if err != nil || res == nil || len(res.Data) != 1 {
		t.Fatalf("期望切卡后自动重试出图成功，实际 res=%+v err=%v", res, err)
	}
	if len(switchModes) != 1 || switchModes[0] != "dual-resident" {
		t.Fatalf("期望触发 1 次 dual-resident 切换，实际: %v", switchModes)
	}
}

func TestGenerateZImageAutoSwitchFailedFriendlyError(t *testing.T) {
	prevPoll := npuSwitchPollInterval
	npuSwitchPollInterval = 15 * time.Millisecond
	t.Cleanup(func() { npuSwitchPollInterval = prevPoll })
	t.Setenv("SRVOR_NPU5_SWITCHD_TOKEN", "secret-switch-tok")

	addr := reserveClosedAddr(t)
	polls := 0
	switchd := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/switch" {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		polls++
		stage, switching, lastErr := "queued", true, ""
		if polls >= 2 {
			stage, switching, lastErr = "failed", false, "NPU 2 still busy after 30s"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"active_mode": "h3-image-4k", "switching": switching, "stage": stage, "last_error": lastErr,
			"weights_ready": map[string]bool{"z_image": true},
			"services":      map[string]any{"z_image": map[string]any{"running": false, "healthy": false}},
		})
	}))
	defer switchd.Close()

	cli := NewClient(config.SRVORConfig{T2IURL: "http://" + addr, NPU5SwitchdURL: switchd.URL})
	_, err := cli.GenerateZImage(context.Background(), ZImageRequest{Prompt: "测试失败提示"})
	if err == nil {
		t.Fatalf("期望切换失败时返回友好中文错误")
	}
	msg := err.Error()
	for _, want := range []string{"自动切换", "NPU 2 still busy after 30s", "Qwen-Edit-2511"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("错误信息缺少 %q: %s", want, msg)
		}
	}
	if strings.Contains(msg, "secret-switch-tok") {
		t.Fatalf("错误信息严禁泄露 token: %s", msg)
	}
}

func TestGenerateH3Image4KAutoSwitchAndWithoutSwitchd(t *testing.T) {
	prevPoll := npuSwitchPollInterval
	npuSwitchPollInterval = 15 * time.Millisecond
	t.Cleanup(func() { npuSwitchPollInterval = prevPoll })

	// 1. 未配 NPU5SwitchdURL 时直接透传原始连接拒连错误
	closedAddr := reserveClosedAddr(t)
	plainCli := NewClient(config.SRVORConfig{T2IURL: "http://" + closedAddr})
	if _, err := plainCli.GenerateZImage(context.Background(), ZImageRequest{Prompt: "passthrough"}); err == nil || !strings.Contains(err.Error(), "connection refused") {
		t.Fatalf("未配 switchd 时应透传 connection refused，实际: %v", err)
	}

	// 2. H3 4K 遇拒连应自动触发 h3-image-4k 切换并重试成功
	t.Setenv("SRVOR_NPU5_SWITCHD_TOKEN", "secret-switch-tok")
	h3Addr := reserveClosedAddr(t)
	h3Healthy := false
	switchd := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/switch" {
			var body struct {
				Mode string `json:"mode"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body.Mode != "h3-image-4k" {
				t.Fatalf("期望切往 h3-image-4k，实际: %s", body.Mode)
			}
			startStubImageServer(t, h3Addr)
			h3Healthy = true
			w.WriteHeader(http.StatusAccepted)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"active_mode": "dual-resident", "switching": false, "stage": "idle",
			"weights_ready": map[string]bool{"h3_image": true},
			"services":      map[string]any{"h3_image": map[string]any{"running": h3Healthy, "healthy": h3Healthy}},
		})
	}))
	defer switchd.Close()

	cli := NewClient(config.SRVORConfig{H3ImageURL: "http://" + h3Addr, NPU5SwitchdURL: switchd.URL})
	res, err := cli.GenerateH3Image4K(context.Background(), "4K studio product", "2048x2048", nil)
	if err != nil || res == nil || len(res.Data) != 1 {
		t.Fatalf("期望 H3 4K 切卡后出图成功，实际 res=%+v err=%v", res, err)
	}
}

func TestEnsureNPU2ModeLockPreemptedByCtxDone(t *testing.T) {
	t.Setenv("SRVOR_NPU5_SWITCHD_TOKEN", "secret-switch-tok")
	firstEntered := make(chan struct{})
	releaseFirst := make(chan struct{})
	switchd := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/status" {
			select {
			case <-firstEntered:
			default:
				close(firstEntered)
			}
			<-releaseFirst
			_ = json.NewEncoder(w).Encode(map[string]any{
				"active_mode": "dual-resident", "switching": false, "stage": "idle",
				"services": map[string]any{"z_image": map[string]any{"running": true, "healthy": true}},
			})
		}
	}))
	defer switchd.Close()

	cli := NewClient(config.SRVORConfig{NPU5SwitchdURL: switchd.URL})
	firstDone := make(chan error, 1)
	go func() {
		_, err := cli.ensureNPU2Mode(context.Background(), "dual-resident", "z_image", "Z-Image")
		firstDone <- err
	}()
	<-firstEntered

	ctx2, cancel2 := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel2()
	start := time.Now()
	_, err2 := cli.ensureNPU2Mode(ctx2, "h3-image-4k", "h3_image", "H3-Image")
	if err2 == nil || !strings.Contains(err2.Error(), "取消或超时") {
		t.Fatalf("期望第二个协程在等待切卡锁时被 ctx 中断，实际 err=%v", err2)
	}
	if time.Since(start) > 500*time.Millisecond {
		t.Fatalf("ctx 中断抢占等待耗时过长: %v", time.Since(start))
	}

	close(releaseFirst)
	if err1 := <-firstDone; err1 != nil {
		t.Fatalf("第一个切卡协程应正常完成，实际 err=%v", err1)
	}
}

func TestGenerateH3Image4KRetries502And503TriggersAutoSwitch(t *testing.T) {
	prevPoll := npuSwitchPollInterval
	npuSwitchPollInterval = 15 * time.Millisecond
	t.Cleanup(func() { npuSwitchPollInterval = prevPoll })
	t.Setenv("SRVOR_NPU5_SWITCHD_TOKEN", "secret-switch-tok")

	var mu sync.Mutex
	switchedToH3 := false
	h3Srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		ready := switchedToH3
		mu.Unlock()
		if !ready {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"error":"npu2 in dual-resident mode"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"b64_json":"aGVsbG8="}],"output_format":"png"}`))
	}))
	defer h3Srv.Close()

	switchd := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/switch" {
			mu.Lock()
			switchedToH3 = true
			mu.Unlock()
			w.WriteHeader(http.StatusAccepted)
			return
		}
		mu.Lock()
		ready := switchedToH3
		mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{
			"active_mode": "h3-image-4k", "switching": false, "stage": "idle",
			"weights_ready": map[string]bool{"h3_image": true},
			"services":      map[string]any{"h3_image": map[string]any{"running": ready, "healthy": ready}},
		})
	}))
	defer switchd.Close()

	cli := NewClient(config.SRVORConfig{H3ImageURL: h3Srv.URL, NPU5SwitchdURL: switchd.URL})
	res, err := cli.GenerateH3Image4K(context.Background(), "4K studio product", "2048x2048", nil)
	if err != nil || res == nil || len(res.Data) != 1 {
		t.Fatalf("503 应触发 doWithRetry + NPU2 自动切卡并重试成功，实际 res=%+v err=%v", res, err)
	}
	mu.Lock()
	defer mu.Unlock()
	if !switchedToH3 {
		t.Fatalf("503 未触发 NPU 2 切卡至 h3-image-4k")
	}
}
