package v1

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/config"
	"github.com/ai-opc/opc-server/internal/media"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/ai-opc/opc-server/internal/srvor"
	"github.com/ai-opc/opc-server/internal/sse"
	"github.com/ai-opc/opc-server/internal/storage"
)

func TestRouterHealthBootstrapAndProtectedRoutes(t *testing.T) {
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("加载配置失败: %v", err)
	}
	cfg.AssetsDir = "../../../../assets"
	store, err := storage.NewLocalStore(t.TempDir(), "https://opc.liukun.com", "secret")
	if err != nil {
		t.Fatalf("创建存储失败: %v", err)
	}
	sm := security.NewSessionManager(cfg.JWTSecret, time.Hour, nil)
	broker := sse.NewBroker(nil)
	deps := &common.Deps{
		Config:   cfg,
		Sessions: sm,
		SRVOR:    srvor.NewClient(cfg.SRVOR),
		Storage:  store,
		Media:    media.NewClient("http://127.0.0.1:29131", "tok"),
		SSE:      broker,
		Queue:    queue.NewManager(nil, broker),
	}
	router := NewRouter(deps)

	// 1. 免鉴权健康检查与公开引导
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("/healthz 期望 200，实际 %d", rec.Code)
	}
	var env common.Envelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil || env.Code != 0 {
		t.Fatalf("响应包装不合规: %s", rec.Body.String())
	}

	rec2 := httptest.NewRecorder()
	router.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/api/v1/public/bootstrap", nil))
	if rec2.Code != http.StatusOK {
		t.Fatalf("/api/v1/public/bootstrap 期望 200，实际 %d", rec2.Code)
	}

	// 2. 受保护业务接口无令牌必须返回 401
	rec3 := httptest.NewRecorder()
	router.ServeHTTP(rec3, httptest.NewRequest(http.MethodGet, "/api/v1/assets", nil))
	if rec3.Code != http.StatusUnauthorized {
		t.Fatalf("未认证访问 /api/v1/assets 期望 401，实际 %d", rec3.Code)
	}

	// 3. 携带有效 JWT 访问 4 大业务子包代表路由，验证已全部从 501 占位升级为真实 200 业务响应
	tok, _, _, _ := sm.IssueToken("u1", "ws1", "creator1", "creator", 1)
	for _, path := range []string{
		"/api/v1/providers/local-reference",
		"/api/v1/images/loras",
		"/api/v1/voices/dialects",
		"/api/v1/clips/templates",
	} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("路由 %s 期望 200 真实业务响应，实际 %d: %s", path, w.Code, w.Body.String())
		}
		var body common.Envelope
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body.Code != 0 {
			t.Fatalf("路由 %s 响应信封不合规: %s", path, w.Body.String())
		}
	}
}

func TestPublicOutputStaticWhitelistAndRange(t *testing.T) {
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("加载配置失败: %v", err)
	}
	cfg.AssetsDir = "../../../../assets"
	cfg.OutputDir = "../../../../output"
	store, _ := storage.NewLocalStore(t.TempDir(), "https://opc.liukun.com", "secret")
	sm := security.NewSessionManager(cfg.JWTSecret, time.Hour, nil)
	broker := sse.NewBroker(nil)
	router := NewRouter(&common.Deps{
		Config:   cfg,
		Sessions: sm,
		SRVOR:    srvor.NewClient(cfg.SRVOR),
		Storage:  store,
		Media:    media.NewClient("http://127.0.0.1:29131", "tok"),
		SSE:      broker,
		Queue:    queue.NewManager(nil, broker),
	})

	// 1. 白名单内真实主播 PNG 返回 200
	w1 := httptest.NewRecorder()
	router.ServeHTTP(w1, httptest.NewRequest(http.MethodGet, "/output/avatars/avatar_01_beauty_host.png", nil))
	if w1.Code != http.StatusOK || w1.Body.Len() < 1024 {
		t.Fatalf("公开主播图期望 200，实际 %d len=%d", w1.Code, w1.Body.Len())
	}

	// 2. /api/v1/static/output/* 别名 + MP4 Range 请求返回 206 Partial Content
	reqRange := httptest.NewRequest(http.MethodGet, "/api/v1/static/output/templates/demos/glass_star_orbit.mp4", nil)
	reqRange.Header.Set("Range", "bytes=0-1023")
	w2 := httptest.NewRecorder()
	router.ServeHTTP(w2, reqRange)
	if w2.Code != http.StatusPartialContent || w2.Body.Len() != 1024 {
		t.Fatalf("MP4 Range 期望 206 (1024B)，实际 %d len=%d", w2.Code, w2.Body.Len())
	}

	// 3. 严禁访问非白名单目录 (qa_runs) 或目录穿越 (..)
	for _, blocked := range []string{
		"/output/qa_runs/phase1_assets_qa.md",
		"/output/../.gitignore",
		"/output/avatars/../../backend/go.mod",
	} {
		wb := httptest.NewRecorder()
		router.ServeHTTP(wb, httptest.NewRequest(http.MethodGet, blocked, nil))
		if wb.Code != http.StatusForbidden && wb.Code != http.StatusNotFound {
			t.Fatalf("越界或非白名单路径 %s 期望 403/404，实际 %d", blocked, wb.Code)
		}
	}
}
