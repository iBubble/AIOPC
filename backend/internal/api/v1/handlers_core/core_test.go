package handlers_core

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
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

func newTestRouter(t *testing.T, srvorURL string) (*chi.Mux, *common.Deps, *security.SessionManager) {
	t.Helper()
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("加载配置失败: %v", err)
	}
	cfg.AssetsDir = "../../../../assets"
	if srvorURL != "" {
		cfg.SRVOR.GatewayURL = srvorURL
		cfg.SRVOR.LLMURL = srvorURL
		cfg.SRVOR.T2IURL = srvorURL
		cfg.SRVOR.I2IURL = srvorURL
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
		t.Fatalf("创建加密器失败: %v", err)
	}
	store, err := storage.NewLocalStore(t.TempDir(), "https://opc.liukun.com", "test-secret")
	if err != nil {
		t.Fatalf("创建本地存储失败: %v", err)
	}
	sm := security.NewSessionManager(cfg.JWTSecret, time.Hour, nil)
	broker := sse.NewBroker(nil)
	deps := &common.Deps{
		Config:   cfg,
		Cipher:   cipher,
		Sessions: sm,
		SRVOR:    srvor.NewClient(cfg.SRVOR),
		Storage:  store,
		Media:    media.NewClient("http://127.0.0.1:1", "tok"),
		SSE:      broker,
		Queue:    queue.NewManager(nil, broker),
	}
	r := chi.NewRouter()
	r.Route("/api/v1", func(api chi.Router) {
		RegisterRoutes(api, deps)
	})
	return r, deps, sm
}

func issueTestToken(t *testing.T, sm *security.SessionManager, uid, wid, role string) string {
	t.Helper()
	tok, _, _, err := sm.IssueToken(uid, wid, uid, role, 1)
	if err != nil {
		t.Fatalf("签发测试令牌失败: %v", err)
	}
	return tok
}

func TestUploadChunkIDORAndNoAbsPathLeak(t *testing.T) {
	r, _, sm := newTestRouter(t, "")
	tokA := issueTestToken(t, sm, "usr_a", "ws_a", "creator")
	tokB := issueTestToken(t, sm, "usr_b", "ws_b", "creator")

	// 1. 租户 A 初始化分片上传
	initBody := `{"filename":"clip.mp4","size":12,"mime_type":"video/mp4","category":"video","chunk_size":12}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/uploads/init", strings.NewReader(initBody))
	req.Header.Set("Authorization", "Bearer "+tokA)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("init 期望 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	var initResp struct {
		Data struct {
			UploadID string `json:"upload_id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &initResp)
	if initResp.Data.UploadID == "" {
		t.Fatalf("未返回 upload_id")
	}

	// 2. 租户 B 尝试跨租户写入分片与完成上传，必须全部返回 403
	reqB := httptest.NewRequest(http.MethodPut, "/api/v1/uploads/"+initResp.Data.UploadID+"/chunks/0", strings.NewReader("evil-payload"))
	reqB.Header.Set("Authorization", "Bearer "+tokB)
	recB := httptest.NewRecorder()
	r.ServeHTTP(recB, reqB)
	if recB.Code != http.StatusForbidden {
		t.Fatalf("跨租户上传分片期望 403，实际 %d", recB.Code)
	}

	reqB2 := httptest.NewRequest(http.MethodPost, "/api/v1/uploads/"+initResp.Data.UploadID+"/complete", nil)
	reqB2.Header.Set("Authorization", "Bearer "+tokB)
	recB2 := httptest.NewRecorder()
	r.ServeHTTP(recB2, reqB2)
	if recB2.Code != http.StatusForbidden {
		t.Fatalf("跨租户完成上传期望 403，实际 %d", recB2.Code)
	}

	// 3. 租户 A 正常上传并完成，检查不得泄露服务端绝对路径 abs_path
	reqA := httptest.NewRequest(http.MethodPut, "/api/v1/uploads/"+initResp.Data.UploadID+"/chunks/0", strings.NewReader("hello-video!"))
	reqA.Header.Set("Authorization", "Bearer "+tokA)
	recA := httptest.NewRecorder()
	r.ServeHTTP(recA, reqA)
	if recA.Code != http.StatusOK {
		t.Fatalf("合法分片上传期望 200，实际 %d", recA.Code)
	}

	reqDone := httptest.NewRequest(http.MethodPost, "/api/v1/uploads/"+initResp.Data.UploadID+"/complete", nil)
	reqDone.Header.Set("Authorization", "Bearer "+tokA)
	recDone := httptest.NewRecorder()
	r.ServeHTTP(recDone, reqDone)
	if recDone.Code != http.StatusOK {
		t.Fatalf("合法完成上传期望 200，实际 %d: %s", recDone.Code, recDone.Body.String())
	}
	if strings.Contains(recDone.Body.String(), "abs_path") {
		t.Fatalf("响应体泄露了服务端物理绝对路径 abs_path: %s", recDone.Body.String())
	}
}

func TestUploadDirectAndTaskWorkspaceIsolation(t *testing.T) {
	r, deps, sm := newTestRouter(t, "")
	tokA := issueTestToken(t, sm, "usr_a", "ws_a", "creator")
	tokB := issueTestToken(t, sm, "usr_b", "ws_b", "creator")

	// 测试小文件直传
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", "note.txt")
	_, _ = fw.Write([]byte("ai-opc direct upload content"))
	_ = mw.WriteField("category", "docs")
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/uploads/direct", &body)
	req.Header.Set("Authorization", "Bearer "+tokA)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "abs_path") {
		t.Fatalf("小文件直传失败或泄露路径: %d %s", rec.Code, rec.Body.String())
	}

	// 测试任务 SSE 订阅与取消的跨租户隔离
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	deps.Queue.RegisterWorkspaceCancel("ws_a", "tsk_secret_1", cancel)

	streamReqB := httptest.NewRequest(http.MethodGet, "/api/v1/tasks/tsk_secret_1/stream", nil)
	streamReqB.Header.Set("Authorization", "Bearer "+tokB)
	streamRecB := httptest.NewRecorder()
	r.ServeHTTP(streamRecB, streamReqB)
	if streamRecB.Code != http.StatusForbidden {
		t.Fatalf("跨租户订阅任务 SSE 期望 403，实际 %d", streamRecB.Code)
	}

	cancelReqB := httptest.NewRequest(http.MethodPost, "/api/v1/tasks/tsk_secret_1/cancel", nil)
	cancelReqB.Header.Set("Authorization", "Bearer "+tokB)
	cancelRecB := httptest.NewRecorder()
	r.ServeHTTP(cancelRecB, cancelReqB)
	if cancelRecB.Code != http.StatusForbidden {
		t.Fatalf("跨租户取消任务期望 403，实际 %d", cancelRecB.Code)
	}
	if ctx.Err() != nil {
		t.Fatalf("跨租户取消不应触发租户 A 任务的 cancel")
	}

	cancelReqA := httptest.NewRequest(http.MethodPost, "/api/v1/tasks/tsk_secret_1/cancel", nil)
	cancelReqA.Header.Set("Authorization", "Bearer "+tokA)
	cancelRecA := httptest.NewRecorder()
	r.ServeHTTP(cancelRecA, cancelReqA)
	if cancelRecA.Code != http.StatusOK || ctx.Err() == nil {
		t.Fatalf("同租户取消任务失败: code=%d err=%v", cancelRecA.Code, ctx.Err())
	}
}

func TestUploadDirectWithMediaWorkerProbeDurationSec(t *testing.T) {
	mockMedia := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/internal/v1/probe":
			_, _ = w.Write([]byte(`{"width":1920,"height":1080,"fps":29.97,"duration_sec":12.345}`))
		case "/internal/v1/thumbnail":
			_, _ = w.Write([]byte(`{"ok":true}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer mockMedia.Close()

	r, deps, sm := newTestRouter(t, "")
	deps.Media = media.NewClient(mockMedia.URL, "tok")
	tok := issueTestToken(t, sm, "usr_p1", "ws_p1", "creator")

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", "demo.mp4")
	_, _ = fw.Write([]byte("fake-mp4-bytes"))
	_ = mw.WriteField("category", "video")
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/uploads/direct", &body)
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("视频直传期望 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	var res struct {
		Data struct {
			Width        int     `json:"width"`
			Height       int     `json:"height"`
			FPS          float64 `json:"fps"`
			DurationSec  float64 `json:"duration_sec"`
			Duration     float64 `json:"duration"`
			ThumbnailURL string  `json:"thumbnail_url"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &res)
	if res.Data.Width != 1920 || res.Data.Height != 1080 || res.Data.DurationSec != 12.345 || res.Data.Duration != 12.345 || res.Data.ThumbnailURL == "" {
		t.Fatalf("media-worker probe duration_sec 元数据解析不符合预期: %+v", res.Data)
	}
	// 同时验证兼容回退旧字段 duration
	_, _, durFallback, _ := extractProbeMetrics(map[string]any{"duration": 8.5})
	if durFallback != 8.5 {
		t.Fatalf("回退读取 duration 期望 8.5，实际 %v", durFallback)
	}
}

func TestUploadWhitelistAndSafeInlineXSSDefense(t *testing.T) {
	r, _, sm := newTestRouter(t, "")
	tok := issueTestToken(t, sm, "usr_sec1", "ws_sec1", "creator")

	// 1. 直传与分片初始化均严格拒绝 .exe/.html/.svg/.js 等高危扩展名
	for _, badName := range []string{"payload.exe", "xss.html", "vector.svg", "evil.js", "shell.sh", "noext"} {
		// 直传
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		fw, _ := mw.CreateFormFile("file", badName)
		_, _ = fw.Write([]byte("<script>alert(1)</script>"))
		_ = mw.Close()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/uploads/direct", &body)
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("直传高危文件 %s 期望 400，实际 %d %s", badName, rec.Code, rec.Body.String())
		}
		// 分片初始化
		initReq := httptest.NewRequest(http.MethodPost, "/api/v1/uploads/init", strings.NewReader(`{"filename":"`+badName+`","size":1024,"mime_type":"text/html"}`))
		initReq.Header.Set("Authorization", "Bearer "+tok)
		initReq.Header.Set("Content-Type", "application/json")
		initRec := httptest.NewRecorder()
		r.ServeHTTP(initRec, initReq)
		if initRec.Code != http.StatusBadRequest {
			t.Fatalf("分片初始化高危文件 %s 期望 400，实际 %d %s", badName, initRec.Code, initRec.Body.String())
		}
	}

	// 2. 同源 Stored XSS 拦截：非安全 MIME 即使 ?inline=1 也强转为 application/octet-stream + attachment
	for _, tc := range []struct {
		mime, name string
		wantInline bool
		expMime    string
		expDisp    string
	}{
		{"text/html; charset=utf-8", "page.html", true, "application/octet-stream", "attachment"},
		{"image/svg+xml", "icon.svg", true, "application/octet-stream", "attachment"},
		{"application/javascript", "app.js", true, "application/octet-stream", "attachment"},
		{"text/plain", "note.txt", true, "application/octet-stream", "attachment"},
		{"image/png", "photo.png", true, "image/png", "inline"},
		{"video/mp4", "clip.mp4", true, "video/mp4", "inline"},
		{"audio/mpeg", "voice.mp3", true, "audio/mpeg", "inline"},
		{"image/png", "evil.html", true, "application/octet-stream", "attachment"},
	} {
		gotMime, gotDisp := resolveSafeServeHeaders(tc.mime, tc.name, tc.wantInline)
		if gotMime != tc.expMime || gotDisp != tc.expDisp {
			t.Fatalf("resolveSafeServeHeaders(%q,%q,%v) 期望 (%q,%q)，实际 (%q,%q)", tc.mime, tc.name, tc.wantInline, tc.expMime, tc.expDisp, gotMime, gotDisp)
		}
	}
}

func TestSanitizeResultPayloadRewritesExpiredSignedURL(t *testing.T) {
	in := map[string]any{
		"video_url":      "https://opc.liukun.com/media/s/expired_tok/demo.mp4",
		"audio_url":      "https://opc.liukun.com/media/s/expired_aud/tts.wav",
		"download_url":   "https://opc.liukun.com/media/s/expired_dl/demo_hd.mp4",
		"audio_asset_id": "ast_aud_123",
		"abs_path":       "/mnt/data/opc/storage/secret.mp4",
		"assets": []any{
			map[string]any{
				"id":       "ast_img_01",
				"url":      "https://opc.liukun.com/media/s/expired_img_01/01.png",
				"abs_path": "/mnt/data/opc/storage/01.png",
			},
			map[string]any{
				"id":  "ast_img_02",
				"url": "https://opc.liukun.com/media/s/expired_img_02/02.png",
			},
		},
	}
	got := sanitizeResultPayload(in, "ast_vid_999")
	if _, hasAbs := got["abs_path"]; hasAbs {
		t.Fatalf("不应泄露 abs_path")
	}
	if got["video_url"] != "/api/v1/assets/ast_vid_999/download?inline=1" {
		t.Fatalf("过期视频签名链接应重写为永久下载接口，实际: %v", got["video_url"])
	}
	if got["download_url"] != "/api/v1/assets/ast_vid_999/download?inline=1" {
		t.Fatalf("过期 download_url 签名链接应重写为永久下载接口，实际: %v", got["download_url"])
	}
	if got["audio_url"] != "/api/v1/assets/ast_aud_123/download?inline=1" {
		t.Fatalf("过期音频签名链接应重写为永久下载接口，实际: %v", got["audio_url"])
	}
	assets := got["assets"].([]any)
	if assets[0].(map[string]any)["url"] != "/api/v1/assets/ast_img_01/download?inline=1" {
		t.Fatalf("assets[0].url 重写失败: %v", assets[0])
	}
	if _, hasNestedAbs := assets[0].(map[string]any)["abs_path"]; hasNestedAbs {
		t.Fatalf("嵌套 assets[0] 不应泄露 abs_path")
	}
	if assets[1].(map[string]any)["url"] != "/api/v1/assets/ast_img_02/download?inline=1" {
		t.Fatalf("assets[1].url 重写失败: %v", assets[1])
	}
}

func TestCrossWorkspaceAssetAccessAndWatermarkGate(t *testing.T) {
	ctx := context.Background()
	adminClaims := &security.Claims{UserID: "usr_adm", WorkspaceID: "ws_adm", Role: "admin"}
	creatorClaims := &security.Claims{UserID: "usr_c1", WorkspaceID: "ws_c1", Role: "creator"}

	// 1. 跨工作空间权限判定
	if common.CanViewCrossWorkspaceAssets(ctx, nil, nil) {
		t.Fatalf("nil claims 不应具备跨工作空间查看权限")
	}
	if !common.CanViewCrossWorkspaceAssets(ctx, nil, adminClaims) {
		t.Fatalf("无 RBAC 降级模式下 admin 应具备跨工作空间查看权限")
	}
	if common.CanViewCrossWorkspaceAssets(ctx, nil, creatorClaims) {
		t.Fatalf("creator 不应具备跨工作空间查看权限")
	}
	depsWithRBAC := &common.Deps{RBAC: security.NewRBACService(nil, nil)}
	if !common.CanViewCrossWorkspaceAssets(ctx, depsWithRBAC, adminClaims) {
		t.Fatalf("RBAC 降级模式下 admin 应具备跨工作空间查看权限")
	}
	if common.CanViewCrossWorkspaceAssets(ctx, depsWithRBAC, creatorClaims) {
		t.Fatalf("RBAC 降级模式下 creator 不应具备跨工作空间查看权限")
	}

	// 2. 无水印门禁校验：普通用户拦截 upscale_rejected 与非预览 upscale_pending；管理员允许在线审查预览
	if ok, _ := checkAssetWatermarkAccess("upscale_rejected", true, false, false); ok {
		t.Fatalf("普通用户不应预览已驳回素材")
	}
	if ok, _ := checkAssetWatermarkAccess("upscale_rejected", true, true, true); ok {
		t.Fatalf("管理员带 download=1 时不应跳过隔离附件下载限制")
	}
	if ok, _ := checkAssetWatermarkAccess("upscale_rejected", true, false, true); !ok {
		t.Fatalf("管理员在线审查预览已驳回素材应放行")
	}
	if ok, _ := checkAssetWatermarkAccess("upscale_pending", false, false, false); ok {
		t.Fatalf("非预览模式不应放行待验收高清成片")
	}
	if ok, _ := checkAssetWatermarkAccess("upscale_pending", true, true, false); ok {
		t.Fatalf("待验收高清成片带 download=1 时应拦截")
	}
	if ok, _ := checkAssetWatermarkAccess("upscale_pending", true, false, false); !ok {
		t.Fatalf("待验收高清成片在线预览应放行")
	}
	if ok, _ := checkAssetWatermarkAccess("gen_video", false, true, false); !ok {
		t.Fatalf("常规素材下载应正常放行")
	}
}
