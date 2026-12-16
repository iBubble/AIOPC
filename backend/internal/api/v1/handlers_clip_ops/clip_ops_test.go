package handlers_clip_ops

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/config"
	"github.com/ai-opc/opc-server/internal/media"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/ai-opc/opc-server/internal/srvor"
	"github.com/ai-opc/opc-server/internal/storage"
	"github.com/go-chi/chi/v5"
)

func buildTestDeps(t *testing.T, mwURL, llmURL string) (*common.Deps, string) {
	t.Helper()
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("加载配置失败: %v", err)
	}
	cfg.AssetsDir = "/Users/gemini/Projects/Own/OPC/assets"
	if mwURL != "" {
		cfg.MediaWorkerURL = mwURL
	}
	if llmURL != "" {
		cfg.SRVOR.LLMURL = llmURL
	}
	store, err := storage.NewLocalStore(t.TempDir(), "https://opc.liukun.com", "test-secret")
	if err != nil {
		t.Fatalf("初始化存储失败: %v", err)
	}
	cipher, err := security.NewCipher(cfg.AESMasterKey)
	if err != nil {
		t.Fatalf("初始化加密器失败: %v", err)
	}
	sm := security.NewSessionManager(cfg.JWTSecret, time.Hour, nil)
	tok, _, _, _ := sm.IssueToken("usr_test", "ws_test", "creator1", "creator", 1)
	deps := &common.Deps{
		Config:   cfg,
		Cipher:   cipher,
		Sessions: sm,
		SRVOR:    srvor.NewClient(cfg.SRVOR),
		Storage:  store,
		Media:    media.NewClient(cfg.MediaWorkerURL, cfg.InternalMediaToken),
	}
	return deps, tok
}

func TestTemplatesAndPromptLibraryCatalogEndpoints(t *testing.T) {
	mwSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/internal/v1/templates" {
			_ = json.NewEncoder(w).Encode(map[string]any{"templates": builtinMediaWorkerTemplates})
			return
		}
		http.NotFound(w, r)
	}))
	defer mwSrv.Close()

	deps, tok := buildTestDeps(t, mwSrv.URL, "")
	r := chi.NewRouter()
	RegisterRoutes(r, deps)

	// 1. 验证 GET /clips/templates 合并加载 >=24 套且无重复 glass_star_orbit
	req := httptest.NewRequest(http.MethodGet, "/clips/templates", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("/clips/templates 期望 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	var tplResp struct {
		Code int `json:"code"`
		Data struct {
			Items []map[string]any `json:"items"`
			Total int              `json:"total"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &tplResp); err != nil || tplResp.Data.Total < 24 {
		t.Fatalf("口播模板合并总数应 >=24，实际 %d (err=%v)", tplResp.Data.Total, err)
	}
	glassCount := 0
	for _, it := range tplResp.Data.Items {
		if strFromAny(it["id"]) == "glass_star_orbit" {
			glassCount++
		}
	}
	if glassCount != 1 {
		t.Fatalf("glass_star_orbit 合并去重后应恰好 1 条，实际 %d 条", glassCount)
	}

	// 2. 验证 GET /ops/templates 返回完整 8 套竖屏模板
	reqOps := httptest.NewRequest(http.MethodGet, "/ops/templates", nil)
	reqOps.Header.Set("Authorization", "Bearer "+tok)
	recOps := httptest.NewRecorder()
	r.ServeHTTP(recOps, reqOps)
	if recOps.Code != http.StatusOK || !strings.Contains(recOps.Body.String(), "知识蓝卡") || !strings.Contains(recOps.Body.String(), "清爽聚焦") {
		t.Fatalf("/ops/templates 响应异常: %d %s", recOps.Code, recOps.Body.String())
	}

	// 3. 验证 GET /prompt-library/prompts 加载 >=80 条并支持按模态和关键词检索
	reqPrm := httptest.NewRequest(http.MethodGet, "/prompt-library/prompts?modality=t2i&q=电商", nil)
	reqPrm.Header.Set("Authorization", "Bearer "+tok)
	recPrm := httptest.NewRecorder()
	r.ServeHTTP(recPrm, reqPrm)
	if recPrm.Code != http.StatusOK {
		t.Fatalf("/prompt-library/prompts 期望 200，实际 %d", recPrm.Code)
	}
	var prmResp struct {
		Data struct {
			Total          int            `json:"total"`
			ModalityCounts map[string]int `json:"modality_counts"`
		} `json:"data"`
	}
	_ = json.Unmarshal(recPrm.Body.Bytes(), &prmResp)
	sumAll := 0
	for _, c := range prmResp.Data.ModalityCounts {
		sumAll += c
	}
	if sumAll < 80 || prmResp.Data.Total == 0 {
		t.Fatalf("大师提示词库总数应 >=80 且筛选有命中，实际 sumAll=%d filtered=%d", sumAll, prmResp.Data.Total)
	}
}

func TestDirectorPackZIPImportAndAssetRemapping(t *testing.T) {
	deps, _ := buildTestDeps(t, "", "")
	// 构造标准化导演包 ZIP（内含 manifest.json 与 1 张真实 PNG 参考图）
	var imgBuf bytes.Buffer
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	img.Set(8, 8, color.NRGBA{R: 255, G: 0, B: 0, A: 255})
	_ = png.Encode(&imgBuf, img)

	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	manifest := directorPackManifest{
		SchemaVersion: "opc-director-pack-v1",
		Pack: directorPackRecord{
			ID: "dpk_old_001", Name: "跨机迁移导演包", WorkflowID: "DIRECTOR_TESTED8",
			AssetRefs: []map[string]any{{"asset_id": "ast_old_hero", "role": "character"}},
			Segments:  []map[string]any{{"index": 1, "first_frame_asset_id": "ast_old_hero", "prompt": "开场特写"}},
		},
		BundledAssets: []bundledPackAssetRef{{
			OldAssetID: "ast_old_hero", ZipEntry: "assets/01_hero.png",
			Filename: "hero.png", AssetType: "image", MimeType: "image/png",
		}},
	}
	mb, _ := json.Marshal(manifest)
	fw1, _ := zw.Create("manifest.json")
	_, _ = fw1.Write(mb)
	fw2, _ := zw.Create("assets/01_hero.png")
	_, _ = fw2.Write(imgBuf.Bytes())
	_ = zw.Close()

	pack, idMap, err := importDirectorPackZIP(context.Background(), deps, "ws_new", "usr_new", zipBuf.Bytes())
	if err != nil {
		t.Fatalf("导入导演包 ZIP 失败: %v", err)
	}
	newHeroID := idMap["ast_old_hero"]
	if newHeroID == "" || newHeroID == "ast_old_hero" {
		t.Fatalf("未正确注册新媒体资产 ID: %+v", idMap)
	}
	if strFromAny(pack.Segments[0]["first_frame_asset_id"]) != newHeroID {
		t.Fatalf("分镜中旧资产 ID 未被无缝重映射: got=%s want=%s", pack.Segments[0]["first_frame_asset_id"], newHeroID)
	}
}
