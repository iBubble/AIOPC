package handlers_admin_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	v1 "github.com/ai-opc/opc-server/internal/api/v1"
	"github.com/ai-opc/opc-server/internal/api/v1/handlers_admin"
	"github.com/ai-opc/opc-server/internal/config"
	"github.com/ai-opc/opc-server/internal/media"
	"github.com/ai-opc/opc-server/internal/points"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/ai-opc/opc-server/internal/srvor"
	"github.com/ai-opc/opc-server/internal/sse"
	"github.com/ai-opc/opc-server/internal/storage"
	"github.com/go-chi/chi/v5"
)

func buildAdminIntegrationDeps(t *testing.T, srvorURL string) (*common.Deps, *security.SessionManager) {
	t.Helper()
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("加载测试配置失败: %v", err)
	}
	cfg.AssetsDir = "../../../../../assets"
	cfg.OutputDir = "../../../../../output"
	cfg.SRVOR.GatewayURL = srvorURL
	cfg.SRVOR.LLMURL = srvorURL
	cfg.SRVOR.DeepSeekURL = srvorURL
	cfg.SRVOR.T2IURL = srvorURL
	cfg.SRVOR.I2IURL = srvorURL
	cfg.SRVOR.H3ImageURL = srvorURL
	cfg.SRVOR.VideoURL = srvorURL
	cfg.SRVOR.MusicURL = srvorURL
	cfg.SRVOR.VoiceCloneURL = srvorURL
	cfg.SRVOR.CosyVoiceURL = srvorURL
	cfg.SRVOR.SubtitleURL = srvorURL
	cfg.SRVOR.LipsyncURL = srvorURL
	cfg.SRVOR.AvatarEngineURL = srvorURL

	cipher, err := security.NewCipher(cfg.AESMasterKey)
	if err != nil {
		t.Fatalf("初始化 AES 加密器失败: %v", err)
	}
	store, err := storage.NewLocalStore(t.TempDir(), "https://opc.liukun.com", "test-secret")
	if err != nil {
		t.Fatalf("初始化本地存储失败: %v", err)
	}
	sm := security.NewSessionManager(cfg.JWTSecret, time.Hour, nil)
	broker := sse.NewBroker(nil)
	deps := &common.Deps{
		Config:   cfg,
		Cipher:   cipher,
		Sessions: sm,
		RBAC:     security.NewRBACService(nil, nil),
		Points:   points.NewService(nil),
		SRVOR:    srvor.NewClient(cfg.SRVOR),
		Storage:  store,
		Media:    media.NewClient("http://127.0.0.1:1", "test-tok"),
		SSE:      broker,
		Queue:    queue.NewManager(nil, broker),
	}
	return deps, sm
}

func execAdminJSON(t *testing.T, handler http.Handler, method, path, tok string) (int, common.Envelope) {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	if tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	var env common.Envelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("解析 %s %s 响应 JSON 失败(%d): %v | body=%s", method, path, rec.Code, err, rec.Body.String())
	}
	return rec.Code, env
}

// TestAdminRoutesIntegrationViaV1Router 验证全量管理后台路由通过 v1.NewRouter 与 RegisterRoutes 无 panic 装配及权限穿透效果。
func TestAdminRoutesIntegrationViaV1Router(t *testing.T) {
	mockSRVOR := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","data":[{"id":"qwen3.8-27b"}]}`))
	}))
	defer mockSRVOR.Close()

	deps, sm := buildAdminIntegrationDeps(t, mockSRVOR.URL)
	router := v1.NewRouter(deps)

	// 同步验证独立 chi.NewRouter 直接挂载 handlers_admin.RegisterRoutes 无 panic 且行为一致
	directRouter := chi.NewRouter()
	directRouter.Route("/api/v1", func(api chi.Router) {
		handlers_admin.RegisterRoutes(api, deps)
	})

	admTok, _, _, err := sm.IssueToken("usr_adm_int", "ws_adm_int", "admin", "admin", 1)
	if err != nil {
		t.Fatalf("签发 admin 令牌失败: %v", err)
	}
	crtTok, _, _, err := sm.IssueToken("usr_crt_int", "ws_crt_int", "creator1", "creator", 1)
	if err != nil {
		t.Fatalf("签发 creator 令牌失败: %v", err)
	}

	endpoints := []string{
		"/api/v1/admin/overview",
		"/api/v1/admin/audit-logs",
		"/api/v1/admin/settings",
		"/api/v1/admin/models/policy",
		"/api/v1/admin/models/providers",
		"/api/v1/admin/prompts/templates",
		"/api/v1/admin/assets/characters",
	}

	for _, handler := range []http.Handler{router, directRouter} {
		for _, ep := range endpoints {
			// 1. 未认证请求必须返回 HTTP 401 与 40101
			code, env := execAdminJSON(t, handler, http.MethodGet, ep, "")
			if code != http.StatusUnauthorized || env.Code != common.CodeUnauthorized {
				t.Fatalf("未认证访问 %s 期望 401/40101，实际 %d/%d (%s)", ep, code, env.Code, env.Message)
			}

			// 2. 普通 creator 缺少 admin:access 必须返回 HTTP 403 与 40301
			code, env = execAdminJSON(t, handler, http.MethodGet, ep, crtTok)
			if code != http.StatusForbidden || env.Code != common.CodeForbidden {
				t.Fatalf("普通 creator 访问 %s 期望 403/40301，实际 %d/%d (%s)", ep, code, env.Code, env.Message)
			}

			// 3. admin 账号通过 admin:access 与细粒度权限校验后可穿透访问核心域与资源域接口
			code, env = execAdminJSON(t, handler, http.MethodGet, ep, admTok)
			if code != http.StatusOK || env.Code != common.CodeOK {
				t.Fatalf("admin 访问 %s 期望 200/0，实际 %d/%d (%s)", ep, code, env.Code, env.Message)
			}
		}
	}
}
