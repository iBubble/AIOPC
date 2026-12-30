package v1

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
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

	// 1.1 按需缩略图 ?thumb=1 与 ?w=320 返回压缩缓存 JPEG 及 86400s 缓存头
	wThumb := httptest.NewRecorder()
	router.ServeHTTP(wThumb, httptest.NewRequest(http.MethodGet, "/output/avatars/avatar_01_beauty_host.png?thumb=1", nil))
	if wThumb.Code != http.StatusOK {
		t.Fatalf("缩略图 ?thumb=1 期望 200，实际 %d", wThumb.Code)
	}
	if ct := wThumb.Header().Get("Content-Type"); !strings.Contains(ct, "image/jpeg") {
		t.Fatalf("缩略图 Content-Type 期望 image/jpeg，实际 %q", ct)
	}
	if cc := wThumb.Header().Get("Cache-Control"); !strings.Contains(cc, "max-age=86400") {
		t.Fatalf("缩略图 Cache-Control 期望含 max-age=86400，实际 %q", cc)
	}
	if wThumb.Body.Len() == 0 || wThumb.Body.Len() >= w1.Body.Len()/2 {
		t.Fatalf("缩略图体积应远小于原 PNG: orig=%d thumb=%d", w1.Body.Len(), wThumb.Body.Len())
	}

	wThumb320 := httptest.NewRecorder()
	router.ServeHTTP(wThumb320, httptest.NewRequest(http.MethodGet, "/api/v1/static/output/avatars/avatar_01_beauty_host.png?w=320", nil))
	if wThumb320.Code != http.StatusOK || !strings.Contains(wThumb320.Header().Get("Content-Type"), "image/jpeg") {
		t.Fatalf("/api/v1/static/output ?w=320 异常: code=%d ct=%q", wThumb320.Code, wThumb320.Header().Get("Content-Type"))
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

	// 4. 签名直链 /media/s/{token}/{filename} 同时支持 GET 与 HEAD 探活并携带 nosniff 与 Accept-Ranges
	rel, _, _, _, err := store.SaveBytes("ws_sig", "image", "sample.png", strings.NewReader("fake-png-bytes-12345"))
	if err != nil {
		t.Fatalf("SaveBytes 失败: %v", err)
	}
	_, token, _, err := store.SignPublicURL(rel, "sample.png", 5*time.Minute)
	if err != nil {
		t.Fatalf("SignPublicURL 失败: %v", err)
	}
	wHead := httptest.NewRecorder()
	router.ServeHTTP(wHead, httptest.NewRequest(http.MethodHead, "/media/s/"+token+"/sample.png", nil))
	if wHead.Code != http.StatusOK || wHead.Body.Len() != 0 {
		t.Fatalf("签名直链 HEAD 期望 200 且空 Body，实际 code=%d bodyLen=%d", wHead.Code, wHead.Body.Len())
	}
	if wHead.Header().Get("X-Content-Type-Options") != "nosniff" || wHead.Header().Get("Accept-Ranges") != "bytes" || wHead.Header().Get("Content-Length") != "20" {
		t.Fatalf("签名直链 HEAD 响应头不符合预期: nosniff=%q ranges=%q len=%q",
			wHead.Header().Get("X-Content-Type-Options"), wHead.Header().Get("Accept-Ranges"), wHead.Header().Get("Content-Length"))
	}
}

func TestMountSPACacheControlHeaders(t *testing.T) {
	distDir := t.TempDir()
	assetsDir := filepath.Join(distDir, "assets")
	if err := os.MkdirAll(assetsDir, 0o755); err != nil {
		t.Fatalf("创建测试目录失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(distDir, "index.html"), []byte("<!doctype html><html><body>opc</body></html>"), 0o644); err != nil {
		t.Fatalf("写入 index.html 失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(assetsDir, "index-abc123.js"), []byte("console.log('opc');"), 0o644); err != nil {
		t.Fatalf("写入分包失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(distDir, "favicon.ico"), []byte("ico"), 0o644); err != nil {
		t.Fatalf("写入 favicon.ico 失败: %v", err)
	}

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("加载配置失败: %v", err)
	}
	cfg.FrontendDistDir = distDir
	cfg.AssetsDir = "../../../../assets"
	store, _ := storage.NewLocalStore(t.TempDir(), "https://opc.liukun.com", "secret")
	broker := sse.NewBroker(nil)
	router := NewRouter(&common.Deps{
		Config:   cfg,
		Sessions: security.NewSessionManager(cfg.JWTSecret, time.Hour, nil),
		SRVOR:    srvor.NewClient(cfg.SRVOR),
		Storage:  store,
		Media:    media.NewClient("http://127.0.0.1:29131", "tok"),
		SSE:      broker,
		Queue:    queue.NewManager(nil, broker),
	})

	for _, spaRoute := range []string{"/", "/index.html", "/smart-clip", "/history-projects"} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, spaRoute, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("SPA 路由 %s 期望 200，实际 %d", spaRoute, rec.Code)
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "no-cache, no-store, must-revalidate" {
			t.Fatalf("SPA 路由 %s Cache-Control 期望 no-cache, no-store, must-revalidate，实际 %q", spaRoute, cc)
		}
		if rec.Header().Get("Pragma") != "no-cache" || rec.Header().Get("Expires") != "0" {
			t.Fatalf("SPA 路由 %s Pragma/Expires 头异常: pragma=%q expires=%q", spaRoute, rec.Header().Get("Pragma"), rec.Header().Get("Expires"))
		}
	}

	wAsset := httptest.NewRecorder()
	router.ServeHTTP(wAsset, httptest.NewRequest(http.MethodGet, "/assets/index-abc123.js", nil))
	if wAsset.Code != http.StatusOK {
		t.Fatalf("哈希分包期望 200，实际 %d", wAsset.Code)
	}
	if cc := wAsset.Header().Get("Cache-Control"); !strings.Contains(cc, "max-age=31536000") || !strings.Contains(cc, "immutable") {
		t.Fatalf("哈希分包 Cache-Control 期望含 max-age=31536000 与 immutable，实际 %q", cc)
	}

	wFav := httptest.NewRecorder()
	router.ServeHTTP(wFav, httptest.NewRequest(http.MethodGet, "/favicon.ico", nil))
	if wFav.Code != http.StatusOK || wFav.Header().Get("Cache-Control") != "no-cache" {
		t.Fatalf("favicon.ico 期望 200 且 Cache-Control=no-cache，实际 code=%d cc=%q", wFav.Code, wFav.Header().Get("Cache-Control"))
	}

	wTrav := httptest.NewRecorder()
	router.ServeHTTP(wTrav, httptest.NewRequest(http.MethodGet, "/../secret.txt", nil))
	if wTrav.Code != http.StatusForbidden && wTrav.Code != http.StatusNotFound {
		t.Fatalf("目录穿越期望 403/404，实际 %d", wTrav.Code)
	}
}
