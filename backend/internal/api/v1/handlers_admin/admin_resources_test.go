package handlers_admin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/config"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/ai-opc/opc-server/internal/srvor"
	"github.com/ai-opc/opc-server/internal/storage"
	"github.com/go-chi/chi/v5"
)

type resMemModelStore struct {
	mu        sync.RWMutex
	policy    resLlmPolicy
	providers map[string]*resProviderRecord
}

func newResMemModelStore() *resMemModelStore {
	return &resMemModelStore{
		policy:    resDefaultPolicy(),
		providers: map[string]*resProviderRecord{},
	}
}

func (m *resMemModelStore) GetPolicy(_ context.Context) (resLlmPolicy, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.policy, nil
}

func (m *resMemModelStore) SavePolicy(_ context.Context, p resLlmPolicy) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.policy = p
	return nil
}

func (m *resMemModelStore) ListProviders(_ context.Context, cardType string) ([]resProviderRecord, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]resProviderRecord, 0, len(m.providers))
	for _, p := range m.providers {
		if cardType != "" && p.CardType != cardType {
			continue
		}
		cp := *p
		out = append(out, cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (m *resMemModelStore) GetProvider(_ context.Context, id string) (*resProviderRecord, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	p, ok := m.providers[id]
	if !ok {
		return nil, errors.New("not found")
	}
	cp := *p
	return &cp, nil
}

func (m *resMemModelStore) CreateProvider(_ context.Context, rec *resProviderRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if rec.IsDefault {
		for _, item := range m.providers {
			if item.CardType == rec.CardType {
				item.IsDefault = false
			}
		}
	}
	cp := *rec
	m.providers[rec.ID] = &cp
	return nil
}

func (m *resMemModelStore) UpdateProvider(_ context.Context, rec *resProviderRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.providers[rec.ID]; !ok {
		return errors.New("not found")
	}
	if rec.IsDefault {
		for id, item := range m.providers {
			if id != rec.ID && item.CardType == rec.CardType {
				item.IsDefault = false
			}
		}
	}
	cp := *rec
	m.providers[rec.ID] = &cp
	return nil
}

func (m *resMemModelStore) DeleteProvider(_ context.Context, id string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.providers[id]; !ok {
		return false, nil
	}
	delete(m.providers, id)
	return true, nil
}

func resBuildTestRouter(t *testing.T, srvorURL string, store resProviderStore) (*chi.Mux, string, string) {
	t.Helper()
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("加载测试配置失败: %v", err)
	}
	cfg.AssetsDir = "../../../../../assets"
	if srvorURL != "" {
		cfg.SRVOR.GatewayURL = srvorURL
		cfg.SRVOR.LLMURL = srvorURL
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
	}
	cipher, err := security.NewCipher(cfg.AESMasterKey)
	if err != nil {
		t.Fatalf("初始化 AES 加密器失败: %v", err)
	}
	localStore, err := storage.NewLocalStore(t.TempDir(), "https://opc.liukun.com", "test-secret")
	if err != nil {
		t.Fatalf("初始化本地存储失败: %v", err)
	}
	sm := security.NewSessionManager(cfg.JWTSecret, time.Hour, nil)
	deps := &common.Deps{
		Config: cfg, Cipher: cipher, Sessions: sm,
		RBAC: security.NewRBACService(nil, nil), SRVOR: srvor.NewClient(cfg.SRVOR), Storage: localStore,
	}
	r := chi.NewRouter()
	r.Route("/api/v1/admin", func(adm chi.Router) {
		adm.Use(security.AuthMiddleware(deps.Sessions))
		adm.Use(security.RequirePermission(deps.RBAC))
		if store != nil {
			resRegisterRoutesWithStore(adm, deps, store)
		} else {
			registerResourceAdminRoutes(adm, deps)
		}
	})
	admTok, _, _, _ := sm.IssueToken("usr_adm", "ws_adm", "admin", "admin", 1)
	crtTok, _, _, _ := sm.IssueToken("usr_crt", "ws_crt", "creator", "creator", 1)
	return r, admTok, crtTok
}

func resDoReq(r http.Handler, method, path, tok, body string) *httptest.ResponseRecorder {
	var bodyReader *strings.Reader
	if body != "" {
		bodyReader = strings.NewReader(body)
	}
	var req *http.Request
	if bodyReader != nil {
		req = httptest.NewRequest(method, path, bodyReader)
		req.Header.Set("Content-Type", "application/json")
	} else {
		req = httptest.NewRequest(method, path, nil)
	}
	if tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestResAuthAndPermissionGuard(t *testing.T) {
	r, _, crtTok := resBuildTestRouter(t, "", nil)

	// 1. 未携带令牌访问后台资源接口应返回 401
	unauthRec := resDoReq(r, http.MethodGet, "/api/v1/admin/models/policy", "", "")
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("未登录访问期望 401，实际 %d", unauthRec.Code)
	}

	// 2. 普通创作者无后台权限访问各类资源接口应全量返回 403
	cases := []struct{ method, path, body string }{
		{http.MethodGet, "/api/v1/admin/models/policy", ""},
		{http.MethodPut, "/api/v1/admin/models/policy", `{"allow_user_override":false}`},
		{http.MethodGet, "/api/v1/admin/models/providers", ""},
		{http.MethodPost, "/api/v1/admin/models/providers", `{}`},
		{http.MethodGet, "/api/v1/admin/prompts/templates", ""},
		{http.MethodPost, "/api/v1/admin/prompts/templates", `{}`},
		{http.MethodGet, "/api/v1/admin/prompts/packs", ""},
		{http.MethodGet, "/api/v1/admin/prompts/director-scripts", ""},
		{http.MethodGet, "/api/v1/admin/assets/media", ""},
		{http.MethodDelete, "/api/v1/admin/assets/media/m1", ""},
		{http.MethodGet, "/api/v1/admin/assets/characters", ""},
		{http.MethodPost, "/api/v1/admin/assets/motions/m1/review", `{"review_status":"approved"}`},
		{http.MethodGet, "/api/v1/admin/assets/voices", ""},
		{http.MethodGet, "/api/v1/admin/assets/avatars", ""},
		{http.MethodPost, "/api/v1/admin/assets/talking-templates", `{}`},
	}
	for _, tc := range cases {
		rec := resDoReq(r, tc.method, tc.path, crtTok, tc.body)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s %s 期望 403，实际 %d: %s", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}
}

func TestResModelsPolicyAndDegradation(t *testing.T) {
	mockSRVOR := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/models":
			_, _ = w.Write([]byte(`{"data":[{"id":"qwen3.8-27b"}]}`))
		case "/healthz", "/health":
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer mockSRVOR.Close()

	r, admTok, _ := resBuildTestRouter(t, mockSRVOR.URL, nil)

	// 1. GET /models/policy 无库返回默认策略 + 12 个 SRVOR 节点探活 + 10 类卡片目录
	polRec := resDoReq(r, http.MethodGet, "/api/v1/admin/models/policy", admTok, "")
	if polRec.Code != http.StatusOK {
		t.Fatalf("GET /models/policy 期望 200，实际 %d: %s", polRec.Code, polRec.Body.String())
	}
	var polBody struct {
		Data struct {
			AllowUserOverride bool               `json:"allow_user_override"`
			SrvorNodes        []resSrvorNodeItem `json:"srvor_nodes"`
			CardTypes         []any              `json:"card_types"`
		} `json:"data"`
	}
	_ = json.Unmarshal(polRec.Body.Bytes(), &polBody)
	if !polBody.Data.AllowUserOverride || len(polBody.Data.CardTypes) != 10 || len(polBody.Data.SrvorNodes) != 12 {
		t.Fatalf("策略/节点/卡片目录数量异常: override=%v cards=%d nodes=%d",
			polBody.Data.AllowUserOverride, len(polBody.Data.CardTypes), len(polBody.Data.SrvorNodes))
	}
	for _, nd := range polBody.Data.SrvorNodes {
		if nd.ID == "llm_deepseek" || nd.Port == 28564 {
			t.Fatalf("不应包含已移除的 70B 节点: %+v", nd)
		}
	}
	if !polBody.Data.SrvorNodes[1].Online || polBody.Data.SrvorNodes[1].ModelName != "qwen3.8-27b" {
		t.Fatalf("SRVOR 探活结果异常: %+v", polBody.Data.SrvorNodes[1])
	}

	// 2. PUT /models/policy 参数校验与无库 503 降级
	if bad := resDoReq(r, http.MethodPut, "/api/v1/admin/models/policy", admTok, `{"default_route_mode":"invalid"}`); bad.Code != http.StatusBadRequest {
		t.Fatalf("非法 default_route_mode 期望 400，实际 %d", bad.Code)
	}
	if deg := resDoReq(r, http.MethodPut, "/api/v1/admin/models/policy", admTok, `{"allow_user_override":false}`); deg.Code != http.StatusServiceUnavailable {
		t.Fatalf("无库 PUT /models/policy 期望 503 降级，实际 %d", deg.Code)
	}
	if badPrv := resDoReq(r, http.MethodPost, "/api/v1/admin/models/providers", admTok, `{"card_type":"bad_type","display_name":"x"}`); badPrv.Code != http.StatusBadRequest {
		t.Fatalf("非法 card_type 期望 400，实际 %d", badPrv.Code)
	}
	if degPrv := resDoReq(r, http.MethodPost, "/api/v1/admin/models/providers", admTok, `{"card_type":"avatar_main","display_name":"主站"}`); degPrv.Code != http.StatusServiceUnavailable {
		t.Fatalf("无库 POST /models/providers 期望 503 降级，实际 %d", degPrv.Code)
	}
}

func TestResModelsSecretsKeepOriginalAndDefaultMutex(t *testing.T) {
	var authMu sync.Mutex
	var seenAuth string
	mockUpstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if auth := r.Header.Get("Authorization"); auth != "" {
			authMu.Lock()
			seenAuth = auth
			authMu.Unlock()
		}
		switch r.URL.Path {
		case "/v1/models":
			_, _ = w.Write([]byte(`{"data":[{"id":"gpt-4o"},{"id":"claude-sonnet"}]}`))
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer mockUpstream.Close()

	memStore := newResMemModelStore()
	r, admTok, _ := resBuildTestRouter(t, mockUpstream.URL, memStore)

	// 1. 更新并回读 llm_policy
	polPut := resDoReq(r, http.MethodPut, "/api/v1/admin/models/policy", admTok,
		`{"allow_user_override":false,"default_route_mode":"global_first","fallback_to_srvor":false,"audit_prompt_enabled":true}`)
	if polPut.Code != http.StatusOK {
		t.Fatalf("保存模型策略失败: %d %s", polPut.Code, polPut.Body.String())
	}
	polGet := resDoReq(r, http.MethodGet, "/api/v1/admin/models/policy", admTok, "")
	if !strings.Contains(polGet.Body.String(), `"allow_user_override":false`) || !strings.Contains(polGet.Body.String(), `"default_route_mode":"global_first"`) {
		t.Fatalf("策略回读不匹配: %s", polGet.Body.String())
	}

	// 2. 新增第一条默认渠道：验证不回传明文，仅返回 has_api_key + 掩码
	secret1 := "sk-secret-alpha-9999"
	c1 := resDoReq(r, http.MethodPost, "/api/v1/admin/models/providers", admTok,
		`{"card_type":"super_agent","display_name":"主通道","base_url":"`+mockUpstream.URL+`","model_id":"gpt-4o","api_key":"`+secret1+`","is_default":true}`)
	if c1.Code != http.StatusOK {
		t.Fatalf("创建渠道失败: %d %s", c1.Code, c1.Body.String())
	}
	if strings.Contains(c1.Body.String(), secret1) || strings.Contains(c1.Body.String(), "api_key_encrypted") {
		t.Fatalf("创建响应泄露了明文或密文字段: %s", c1.Body.String())
	}
	var c1Resp struct {
		Data resProviderRecord `json:"data"`
	}
	_ = json.Unmarshal(c1.Body.Bytes(), &c1Resp)
	p1ID := c1Resp.Data.ID
	if !c1Resp.Data.HasAPIKey || c1Resp.Data.APIKeyMasked != "sk-s****9999" || !c1Resp.Data.IsDefault {
		t.Fatalf("创建渠道返回脱敏信息异常: %+v", c1Resp.Data)
	}

	// 3. 留空 api_key 更新名称：必须保留原密文与掩码，探活时仍能解密出 secret1
	u1 := resDoReq(r, http.MethodPut, "/api/v1/admin/models/providers/"+p1ID, admTok,
		`{"display_name":"主通道已改名","api_key":""}`)
	if u1.Code != http.StatusOK || !strings.Contains(u1.Body.String(), `"api_key_masked":"sk-s****9999"`) {
		t.Fatalf("留空更新未保留原掩码: %d %s", u1.Code, u1.Body.String())
	}
	tstRec := resDoReq(r, http.MethodPost, "/api/v1/admin/models/providers/"+p1ID+"/test", admTok, `{}`)
	if tstRec.Code != http.StatusOK || !strings.Contains(tstRec.Body.String(), `"online":true`) {
		t.Fatalf("探活失败: %d %s", tstRec.Code, tstRec.Body.String())
	}
	authMu.Lock()
	gotAuth := seenAuth
	authMu.Unlock()
	if gotAuth != "Bearer "+secret1 {
		t.Fatalf("留空更新后探活未使用保留的原密文解密密钥，实际 Auth=%q", gotAuth)
	}

	// 4. 新增第二条渠道并设为默认：验证同 card_type 默认渠道互斥
	secret2 := "sk-secret-beta-8888"
	c2 := resDoReq(r, http.MethodPost, "/api/v1/admin/models/providers", admTok,
		`{"card_type":"super_agent","display_name":"备用通道","base_url":"`+mockUpstream.URL+`","api_key":"`+secret2+`","is_default":true}`)
	if c2.Code != http.StatusOK {
		t.Fatalf("创建第二条渠道失败: %d %s", c2.Code, c2.Body.String())
	}
	var c2Resp struct {
		Data resProviderRecord `json:"data"`
	}
	_ = json.Unmarshal(c2.Body.Bytes(), &c2Resp)
	p2ID := c2Resp.Data.ID

	listRec := resDoReq(r, http.MethodGet, "/api/v1/admin/models/providers?card_type=super_agent", admTok, "")
	if strings.Contains(listRec.Body.String(), secret1) || strings.Contains(listRec.Body.String(), secret2) {
		t.Fatalf("渠道列表泄露了明文密钥: %s", listRec.Body.String())
	}
	var listResp struct {
		Data struct {
			Items []resProviderRecord `json:"items"`
		} `json:"data"`
	}
	_ = json.Unmarshal(listRec.Body.Bytes(), &listResp)
	for _, it := range listResp.Data.Items {
		if it.ID == p1ID && it.IsDefault {
			t.Fatalf("默认渠道互斥失败：p1 仍为默认")
		}
		if it.ID == p2ID && !it.IsDefault {
			t.Fatalf("默认渠道互斥失败：p2 未成为默认")
		}
	}

	// 5. 拉取远端模型、清空密钥与删除渠道
	fmRec := resDoReq(r, http.MethodPost, "/api/v1/admin/models/providers/"+p2ID+"/fetch-models", admTok, `{}`)
	if fmRec.Code != http.StatusOK || !strings.Contains(fmRec.Body.String(), "claude-sonnet") || !strings.Contains(fmRec.Body.String(), `"total":2`) {
		t.Fatalf("拉取远端模型失败: %d %s", fmRec.Code, fmRec.Body.String())
	}
	clrRec := resDoReq(r, http.MethodPut, "/api/v1/admin/models/providers/"+p1ID, admTok, `{"clear_api_key":true}`)
	if clrRec.Code != http.StatusOK || !strings.Contains(clrRec.Body.String(), `"has_api_key":false`) {
		t.Fatalf("清空密钥失败: %d %s", clrRec.Code, clrRec.Body.String())
	}
	if delRec := resDoReq(r, http.MethodDelete, "/api/v1/admin/models/providers/"+p2ID, admTok, ""); delRec.Code != http.StatusOK {
		t.Fatalf("删除渠道失败: %d %s", delRec.Code, delRec.Body.String())
	}
	if del404 := resDoReq(r, http.MethodDelete, "/api/v1/admin/models/providers/"+p2ID, admTok, ""); del404.Code != http.StatusNotFound {
		t.Fatalf("重复删除渠道期望 404，实际 %d", del404.Code)
	}
}

func TestResPromptsValidationAndDegradation(t *testing.T) {
	r, admTok, _ := resBuildTestRouter(t, "", nil)

	// 1. 大师提示词：GET 降级加载 prompt_library.json，支持 modality 过滤与 counts
	pList := resDoReq(r, http.MethodGet, "/api/v1/admin/prompts/templates?modality=t2i&page=1&page_size=5", admTok, "")
	if pList.Code != http.StatusOK {
		t.Fatalf("GET /prompts/templates 期望 200，实际 %d", pList.Code)
	}
	var pRes struct {
		Data struct {
			Items          []map[string]any `json:"items"`
			Total          int64            `json:"total"`
			ModalityCounts map[string]int   `json:"modality_counts"`
		} `json:"data"`
	}
	_ = json.Unmarshal(pList.Body.Bytes(), &pRes)
	if pRes.Data.Total == 0 || len(pRes.Data.Items) == 0 || pRes.Data.ModalityCounts["music"] == 0 {
		t.Fatalf("提示词降级读取异常: total=%d counts=%+v", pRes.Data.Total, pRes.Data.ModalityCounts)
	}
	// 参数校验与 503 降级
	if bad := resDoReq(r, http.MethodPost, "/api/v1/admin/prompts/templates", admTok, `{"modality":"bad","title":"x"}`); bad.Code != http.StatusBadRequest {
		t.Fatalf("非法 modality 期望 400，实际 %d", bad.Code)
	}
	if bad := resDoReq(r, http.MethodPost, "/api/v1/admin/prompts/templates", admTok, `{"modality":"music","title":" "}`); bad.Code != http.StatusBadRequest {
		t.Fatalf("空 title 期望 400，实际 %d", bad.Code)
	}
	if deg := resDoReq(r, http.MethodPost, "/api/v1/admin/prompts/templates", admTok, `{"modality":"music","title":"国风流行","style":"国风","lyrics":"[verse] 月色","duration_preset":"180s","aspect_ratio":"16:9","engine":"YuE2-3B"}`); deg.Code != http.StatusServiceUnavailable {
		t.Fatalf("无库 POST /prompts/templates 期望 503，实际 %d", deg.Code)
	}
	if bad := resDoReq(r, http.MethodPut, "/api/v1/admin/prompts/templates/p1", admTok, `{"title":""}`); bad.Code != http.StatusBadRequest {
		t.Fatalf("更新空 title 期望 400，实际 %d", bad.Code)
	}
	if deg := resDoReq(r, http.MethodDelete, "/api/v1/admin/prompts/templates/p1", admTok, ""); deg.Code != http.StatusServiceUnavailable {
		t.Fatalf("无库 DELETE /prompts/templates 期望 503，实际 %d", deg.Code)
	}

	// 2. 全局导演包：GET 降级读取、名称长度超 120 校验与无库 503
	pkList := resDoReq(r, http.MethodGet, "/api/v1/admin/prompts/packs?page=1&page_size=10", admTok, "")
	if pkList.Code != http.StatusOK || !strings.Contains(pkList.Body.String(), `"items"`) {
		t.Fatalf("GET /prompts/packs 异常: %d %s", pkList.Code, pkList.Body.String())
	}
	longName := strings.Repeat("导", 121)
	if bad := resDoReq(r, http.MethodPut, "/api/v1/admin/prompts/packs/pk1", admTok, `{"name":"`+longName+`"}`); bad.Code != http.StatusBadRequest {
		t.Fatalf("超长导演包名称期望 400，实际 %d", bad.Code)
	}
	if deg := resDoReq(r, http.MethodPut, "/api/v1/admin/prompts/packs/pk1", admTok, `{"name":"标准导演包","is_public":true}`); deg.Code != http.StatusServiceUnavailable {
		t.Fatalf("无库 PUT /prompts/packs 期望 503，实际 %d", deg.Code)
	}
	if deg := resDoReq(r, http.MethodDelete, "/api/v1/admin/prompts/packs/pk1", admTok, ""); deg.Code != http.StatusServiceUnavailable {
		t.Fatalf("无库 DELETE /prompts/packs 期望 503，实际 %d", deg.Code)
	}

	// 3. 导演分镜模板：GET 降级读取、参数校验与无库 503
	scList := resDoReq(r, http.MethodGet, "/api/v1/admin/prompts/director-scripts?page=1&page_size=5", admTok, "")
	if scList.Code != http.StatusOK || !strings.Contains(scList.Body.String(), `"items"`) {
		t.Fatalf("GET /prompts/director-scripts 异常: %d %s", scList.Code, scList.Body.String())
	}
	if bad := resDoReq(r, http.MethodPost, "/api/v1/admin/prompts/director-scripts", admTok, `{"title":"x","script_kind":"unknown"}`); bad.Code != http.StatusBadRequest {
		t.Fatalf("非法 script_kind 期望 400，实际 %d", bad.Code)
	}
	if bad := resDoReq(r, http.MethodPost, "/api/v1/admin/prompts/director-scripts", admTok, `{"title":"x","segment_duration_sec":60}`); bad.Code != http.StatusBadRequest {
		t.Fatalf("超限 segment_duration_sec 期望 400，实际 %d", bad.Code)
	}
	if deg := resDoReq(r, http.MethodPost, "/api/v1/admin/prompts/director-scripts", admTok, `{"title":"新品发布分镜","script_kind":"template","segment_duration_sec":10}`); deg.Code != http.StatusServiceUnavailable {
		t.Fatalf("无库 POST /prompts/director-scripts 期望 503，实际 %d", deg.Code)
	}
}

func TestResMediaAndCatalogsValidationAndDegradation(t *testing.T) {
	r, admTok, _ := resBuildTestRouter(t, "", nil)

	// 1. 全站媒体素材：GET 降级返回空分页，DELETE 无库返回 503
	mList := resDoReq(r, http.MethodGet, "/api/v1/admin/assets/media?asset_type=video", admTok, "")
	if mList.Code != http.StatusOK || !strings.Contains(mList.Body.String(), `"total":0`) {
		t.Fatalf("GET /assets/media 降级异常: %d %s", mList.Code, mList.Body.String())
	}
	if mDel := resDoReq(r, http.MethodDelete, "/api/v1/admin/assets/media/ast_1?force=1", admTok, ""); mDel.Code != http.StatusServiceUnavailable {
		t.Fatalf("无库 DELETE /assets/media 期望 503，实际 %d", mDel.Code)
	}

	// 2. 角色资源库：GET 降级加载 + kind 校验 + 503 降级
	chList := resDoReq(r, http.MethodGet, "/api/v1/admin/assets/characters?kind=pose", admTok, "")
	if chList.Code != http.StatusOK || !strings.Contains(chList.Body.String(), `"kind":"pose"`) {
		t.Fatalf("GET /assets/characters 降级异常: %d %s", chList.Code, chList.Body.String())
	}
	if bad := resDoReq(r, http.MethodPost, "/api/v1/admin/assets/characters", admTok, `{"kind":"invalid","name":"x"}`); bad.Code != http.StatusBadRequest {
		t.Fatalf("非法角色 kind 期望 400，实际 %d", bad.Code)
	}
	if deg := resDoReq(r, http.MethodPost, "/api/v1/admin/assets/characters", admTok, `{"kind":"outfit","name":"职业西装"}`); deg.Code != http.StatusServiceUnavailable {
		t.Fatalf("无库 POST /assets/characters 期望 503，实际 %d", deg.Code)
	}

	// 3. 动作白模库：GET 降级 + 审核状态枚举校验 + 503 降级
	mtList := resDoReq(r, http.MethodGet, "/api/v1/admin/assets/motions?template_type=white_model", admTok, "")
	if mtList.Code != http.StatusOK || !strings.Contains(mtList.Body.String(), `"template_type":"white_model"`) {
		t.Fatalf("GET /assets/motions 降级异常: %d %s", mtList.Code, mtList.Body.String())
	}
	if bad := resDoReq(r, http.MethodPut, "/api/v1/admin/assets/motions/mt1", admTok, `{"long_side":999}`); bad.Code != http.StatusBadRequest {
		t.Fatalf("非法 long_side 期望 400，实际 %d", bad.Code)
	}
	if bad := resDoReq(r, http.MethodPost, "/api/v1/admin/assets/motions/mt1/review", admTok, `{"review_status":"pending_review"}`); bad.Code != http.StatusBadRequest {
		t.Fatalf("非法审核状态期望 400，实际 %d", bad.Code)
	}
	if deg := resDoReq(r, http.MethodPost, "/api/v1/admin/assets/motions/mt1/review", admTok, `{"review_status":"approved","note":"动作自然"}`); deg.Code != http.StatusServiceUnavailable {
		t.Fatalf("无库审核动作白模期望 503，实际 %d", deg.Code)
	}

	// 4. 共享音色库：GET 降级 + source 校验 + 503 降级
	vcList := resDoReq(r, http.MethodGet, "/api/v1/admin/assets/voices", admTok, "")
	if vcList.Code != http.StatusOK || !strings.Contains(vcList.Body.String(), `"items"`) {
		t.Fatalf("GET /assets/voices 降级异常: %d %s", vcList.Code, vcList.Body.String())
	}
	if bad := resDoReq(r, http.MethodPost, "/api/v1/admin/assets/voices", admTok, `{"name":"音色1","source":"bad_src"}`); bad.Code != http.StatusBadRequest {
		t.Fatalf("非法音色 source 期望 400，实际 %d", bad.Code)
	}
	if deg := resDoReq(r, http.MethodPost, "/api/v1/admin/assets/voices", admTok, `{"name":"甜美女声","source":"system","dialect":"standard"}`); deg.Code != http.StatusServiceUnavailable {
		t.Fatalf("无库 POST /assets/voices 期望 503，实际 %d", deg.Code)
	}

	// 5. 数字人主播库 & 口播动效模板库：GET 降级 + 参数校验 + 503 降级
	avList := resDoReq(r, http.MethodGet, "/api/v1/admin/assets/avatars", admTok, "")
	if avList.Code != http.StatusOK || !strings.Contains(avList.Body.String(), `"items"`) {
		t.Fatalf("GET /assets/avatars 降级异常: %d %s", avList.Code, avList.Body.String())
	}
	if bad := resDoReq(r, http.MethodPost, "/api/v1/admin/assets/avatars", admTok, `{"name":"  "}`); bad.Code != http.StatusBadRequest {
		t.Fatalf("空主播名期望 400，实际 %d", bad.Code)
	}
	if deg := resDoReq(r, http.MethodPut, "/api/v1/admin/assets/avatars/av1", admTok, `{"name":"主播新名"}`); deg.Code != http.StatusServiceUnavailable {
		t.Fatalf("无库 PUT /assets/avatars 期望 503，实际 %d", deg.Code)
	}

	tkList := resDoReq(r, http.MethodGet, "/api/v1/admin/assets/talking-templates?category=full_motion", admTok, "")
	if tkList.Code != http.StatusOK || !strings.Contains(tkList.Body.String(), `"glass_star_orbit"`) {
		t.Fatalf("GET /assets/talking-templates 降级异常: %d %s", tkList.Code, tkList.Body.String())
	}
	if bad := resDoReq(r, http.MethodPost, "/api/v1/admin/assets/talking-templates", admTok, `{"name":""}`); bad.Code != http.StatusBadRequest {
		t.Fatalf("空口播模板名期望 400，实际 %d", bad.Code)
	}
	if deg := resDoReq(r, http.MethodDelete, "/api/v1/admin/assets/talking-templates/tk1", admTok, ""); deg.Code != http.StatusServiceUnavailable {
		t.Fatalf("无库 DELETE /assets/talking-templates 期望 503，实际 %d", deg.Code)
	}
}

func TestResProbeOverrideAndUpdateValidations(t *testing.T) {
	var ovMu sync.Mutex
	var lastAuth string
	overrideSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ovMu.Lock()
		lastAuth = r.Header.Get("Authorization")
		ovMu.Unlock()
		if r.URL.Path == "/v1/models" {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer overrideSrv.Close()

	memStore := newResMemModelStore()
	r, admTok, _ := resBuildTestRouter(t, "", memStore)
	cRec := resDoReq(r, http.MethodPost, "/api/v1/admin/models/providers", admTok,
		`{"card_type":"avatar_relay","display_name":"中转站","base_url":"https://api.cnsora2.com","api_key":"sk-old-11112222"}`)
	var created struct {
		Data resProviderRecord `json:"data"`
	}
	_ = json.Unmarshal(cRec.Body.Bytes(), &created)

	// 1. 探活使用临时覆盖 base_url 与 api_key，/v1/models 失败后回落 /healthz 连通
	tRec := resDoReq(r, http.MethodPost, "/api/v1/admin/models/providers/"+created.Data.ID+"/test", admTok,
		`{"base_url":"`+overrideSrv.URL+`","api_key":"sk-override-9999"}`)
	if tRec.Code != http.StatusOK || !strings.Contains(tRec.Body.String(), `"online":true`) {
		t.Fatalf("覆盖探活期望连通: %d %s", tRec.Code, tRec.Body.String())
	}
	ovMu.Lock()
	gotAuth := lastAuth
	ovMu.Unlock()
	if gotAuth != "Bearer sk-override-9999" {
		t.Fatalf("探活未使用临时覆盖 api_key，实际=%q", gotAuth)
	}

	// 2. 拉模型遇到上游错误应返回 502
	fmRec := resDoReq(r, http.MethodPost, "/api/v1/admin/models/providers/"+created.Data.ID+"/fetch-models", admTok,
		`{"base_url":"`+overrideSrv.URL+`"}`)
	if fmRec.Code != http.StatusBadGateway {
		t.Fatalf("上游失败期望 502，实际 %d: %s", fmRec.Code, fmRec.Body.String())
	}

	// 3. 更新不存在 ID 返回 404，更新非法参数返回 400
	if nf := resDoReq(r, http.MethodPut, "/api/v1/admin/models/providers/not_exist", admTok, `{"is_default":true}`); nf.Code != http.StatusNotFound {
		t.Fatalf("更新不存在渠道期望 404，实际 %d", nf.Code)
	}
	if bad := resDoReq(r, http.MethodPut, "/api/v1/admin/models/providers/"+created.Data.ID, admTok, `{"display_name":""}`); bad.Code != http.StatusBadRequest {
		t.Fatalf("更新空名称期望 400，实际 %d", bad.Code)
	}
}

func TestResVoiceAndAvatarURLFormatting(t *testing.T) {
	now := time.Now()

	// 1. 音色私有存储路径不得拼成 /output/assets/...，有 sample_asset_id 时指向鉴权资产下载接口
	vWithAsset := resFormatVoiceItem(
		"vp_1", "ws_u1", "测试克隆音色", "srvor_voiceclone", "standard", "zh",
		"rem_1", "ast_voice_1", "assets/ws_u1/voice/sample.wav", 6.5, true, "ready", nil, now, now,
	)
	if got := vWithAsset["sample_url"]; got != "/api/v1/assets/ast_voice_1/download?inline=1" {
		t.Fatalf("带 sample_asset_id 的私有音色 sample_url 异常: %v", got)
	}

	// 2. 无 sample_asset_id 且存在过期 /media/s/ 时，回退至 /api/v1/voices/{id}/sample
	vFallback := resFormatVoiceItem(
		"vp_2", "ws_u1", "克隆音色2", "srvor_voiceclone", "standard", "zh",
		"rem_2", "", "assets/ws_u1/voice/legacy.wav", 5.0, true, "ready",
		map[string]any{"sample_url": "https://opc.liukun.com/media/s/expired_tok/legacy.wav"}, now, now,
	)
	if got := vFallback["sample_url"]; got != "/api/v1/voices/vp_2/sample" {
		t.Fatalf("过期或私有路径无 asset_id 应回退 /api/v1/voices/vp_2/sample，实际: %v", got)
	}

	// 3. 公开静态音色路径保留 /output/ 前缀
	vStatic := resFormatVoiceItem(
		"vp_pub", "", "系统预置音色", "system", "standard", "zh",
		"rem_pub", "", "output/voices/preset_01.mp3", 4.0, true, "ready", nil, now, now,
	)
	if got := vStatic["sample_url"]; got != "/output/voices/preset_01.mp3" {
		t.Fatalf("公开静态音色路径保留失败: %v", got)
	}

	// 4. 数字人自定义主播跳过过期 /media/s/ 并优先使用永久鉴权接口
	avCustom := resFormatAvatarItem(
		"role_1", "ws_u1", "我的主播", "直播间", "ast_role_1",
		"assets/ws_u1/digital_human/role.png",
		"https://opc.liukun.com/media/s/expired_role/role.png",
		false, nil, now, now,
	)
	if got := avCustom["image_url"]; got != "/api/v1/assets/ast_role_1/download?inline=1" {
		t.Fatalf("自定义主播应忽略过期 /media/s/ 并回退资产下载接口，实际: %v", got)
	}
}
