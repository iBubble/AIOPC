package handlers_core

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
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
	"github.com/go-chi/chi/v5"
)

func setupShowcaseTestRouter(t *testing.T) (http.Handler, *security.SessionManager) {
	t.Helper()
	storageRoot := t.TempDir()
	showcaseRoot := filepath.Join(storageRoot, "e2e_showcase")
	if err := os.MkdirAll(filepath.Join(showcaseRoot, "m1_visual_director"), 0o755); err != nil {
		t.Fatalf("创建测试展厅目录失败: %v", err)
	}

	var imgBuf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 800, 600))
	for y := 0; y < 600; y++ {
		for x := 0; x < 800; x++ {
			img.Set(x, y, color.RGBA{R: 40, G: 120, B: 220, A: 255})
		}
	}
	if err := png.Encode(&imgBuf, img); err != nil {
		t.Fatalf("编码测试 PNG 失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(showcaseRoot, "m1_visual_director", "keyframe.png"), imgBuf.Bytes(), 0o644); err != nil {
		t.Fatalf("写入测试图片失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(showcaseRoot, "m1_visual_director", "clip.mp4"), []byte("0123456789abcdef_mp4_payload"), 0o644); err != nil {
		t.Fatalf("写入测试视频失败: %v", err)
	}

	manifest := map[string]any{
		"schema_version": "1.0",
		"artifacts": []map[string]any{
			{
				"id":            "wave_a_01_demo",
				"wave":          "wave_a",
				"module":        "m1_visual_director",
				"file":          "m1_visual_director/clip.mp4",
				"related_files": []string{"m1_visual_director/keyframe.png", "m1_visual_director/clip.mp4"},
			},
		},
	}
	rawManifest, _ := json.Marshal(manifest)
	if err := os.WriteFile(filepath.Join(showcaseRoot, "manifest.json"), rawManifest, 0o644); err != nil {
		t.Fatalf("写入清单失败: %v", err)
	}

	cfg, _ := config.Load()
	cfg.StorageDir = storageRoot
	store, _ := storage.NewLocalStore(storageRoot, "https://opc.liukun.com", "secret")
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
	r := chi.NewRouter()
	r.Route("/api/v1", func(api chi.Router) {
		RegisterRoutes(api, deps)
	})
	return r, sm
}

func TestShowcaseManifestAndFilesSecurity(t *testing.T) {
	router, sm := setupShowcaseTestRouter(t)
	tok, _, _, _ := sm.IssueToken("u1", "ws1", "creator", "creator", 1)

	// 1. 未鉴权访问均应返回 401
	for _, path := range []string{"/api/v1/showcase/manifest", "/api/v1/showcase/files/m1_visual_director/clip.mp4"} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("未认证访问 %s 期望 401，实际 %d", path, w.Code)
		}
	}

	// 2. 携带 JWT 读取 manifest 应自动规范化并去重 media_files
	reqM := httptest.NewRequest(http.MethodGet, "/api/v1/showcase/manifest", nil)
	reqM.Header.Set("Authorization", "Bearer "+tok)
	wM := httptest.NewRecorder()
	router.ServeHTTP(wM, reqM)
	if wM.Code != http.StatusOK {
		t.Fatalf("manifest 期望 200，实际 %d: %s", wM.Code, wM.Body.String())
	}
	var env struct {
		Code int `json:"code"`
		Data struct {
			TotalArtifacts int              `json:"total_artifacts"`
			TotalFiles     int              `json:"total_files"`
			Artifacts      []map[string]any `json:"artifacts"`
		} `json:"data"`
	}
	if err := json.Unmarshal(wM.Body.Bytes(), &env); err != nil || env.Code != 0 {
		t.Fatalf("manifest 解析失败: %v", err)
	}
	if env.Data.TotalArtifacts != 1 || env.Data.TotalFiles != 2 {
		t.Fatalf("去重计数异常: artifacts=%d files=%d", env.Data.TotalArtifacts, env.Data.TotalFiles)
	}

	// 3. 图片 ?thumb=1 返回 JPEG 缩略图
	wThumb := httptest.NewRecorder()
	router.ServeHTTP(wThumb, httptest.NewRequest(http.MethodGet, "/api/v1/showcase/files/m1_visual_director/keyframe.png?thumb=1&token="+tok, nil))
	if wThumb.Code != http.StatusOK || !strings.Contains(wThumb.Header().Get("Content-Type"), "image/jpeg") {
		t.Fatalf("缩略图响应异常: code=%d ct=%q", wThumb.Code, wThumb.Header().Get("Content-Type"))
	}

	// 4. 视频 Range 206 与 ?download=1 附件下载头
	reqRange := httptest.NewRequest(http.MethodGet, "/api/v1/showcase/files/m1_visual_director/clip.mp4?token="+tok, nil)
	reqRange.Header.Set("Range", "bytes=0-15")
	wRange := httptest.NewRecorder()
	router.ServeHTTP(wRange, reqRange)
	if wRange.Code != http.StatusPartialContent || wRange.Body.Len() != 16 {
		t.Fatalf("Range 期望 206 (16B)，实际 %d len=%d", wRange.Code, wRange.Body.Len())
	}

	wDL := httptest.NewRecorder()
	router.ServeHTTP(wDL, httptest.NewRequest(http.MethodGet, "/api/v1/showcase/files/m1_visual_director/clip.mp4?download=1&token="+tok, nil))
	if wDL.Code != http.StatusOK || !strings.Contains(wDL.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("download=1 响应异常: code=%d disp=%q", wDL.Code, wDL.Header().Get("Content-Disposition"))
	}

	// 5. 目录穿越必须拦截
	wTrav := httptest.NewRecorder()
	router.ServeHTTP(wTrav, httptest.NewRequest(http.MethodGet, "/api/v1/showcase/files/../../secret?token="+tok, nil))
	if wTrav.Code != http.StatusForbidden && wTrav.Code != http.StatusNotFound {
		t.Fatalf("目录穿越期望 403/404，实际 %d", wTrav.Code)
	}
}
