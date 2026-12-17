package handlers_clip_ops

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestClipOpsFixes_SSRF_NonVideoHTML_NoFakeDrama_AndHistorySchema(t *testing.T) {
	// 1. SSRF 拦截校验：非 http(s) 与全部内网/回环/保留 IP 必须被拒绝
	blockedURLs := []string{
		"file:///etc/passwd",
		"ftp://example.com/v.mp4",
		"http://127.0.0.1/a.mp4",
		"http://localhost:8080/a.mp4",
		"http://10.0.0.5/a.mp4",
		"http://172.16.1.2/a.mp4",
		"http://192.168.1.10/a.mp4",
		"http://169.254.169.254/latest/meta-data",
		"http://[::1]/a.mp4",
		"http://[fc00::1]/a.mp4",
	}
	for _, u := range blockedURLs {
		if _, err := validateSafePublicURL(context.Background(), u); err == nil {
			t.Fatalf("SSRF 校验未拦截高危地址: %s", u)
		}
	}

	// 2. HTML 网页链接必须明确拒绝并提示上传 MP4，video/mp4 正常放行
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/share.html":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte("<!DOCTYPE html><html><body>抖音分享页</body></html>"))
		case "/octet-html":
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write([]byte("<html><body>伪装二进制的网页</body></html>"))
		case "/direct.mp4":
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("\x00\x00\x00\x18ftypmp42FAKEVIDEO"))
		}
	}))
	defer srv.Close()

	origAllow := allowLoopbackURLForTest
	allowLoopbackURLForTest = true
	defer func() { allowLoopbackURLForTest = origAllow }()

	tmpDir := t.TempDir()
	if _, err := downloadURLToTemp(context.Background(), srv.URL+"/share.html", filepath.Join(tmpDir, "a.mp4")); !errors.Is(err, ErrNonVideoURL) {
		t.Fatalf("text/html 链接必须返回 ErrNonVideoURL，实际: %v", err)
	}
	if _, err := downloadURLToTemp(context.Background(), srv.URL+"/octet-html", filepath.Join(tmpDir, "b.mp4")); !errors.Is(err, ErrNonVideoURL) {
		t.Fatalf("伪装为 octet-stream 的 HTML 必须返回 ErrNonVideoURL，实际: %v", err)
	}
	if n, err := downloadURLToTemp(context.Background(), srv.URL+"/direct.mp4", filepath.Join(tmpDir, "c.mp4")); err != nil || n == 0 {
		t.Fatalf("合法 video/mp4 直链应下载成功，实际 n=%d err=%v", n, err)
	}

	// 3. 严格禁止 LLM 异常时瞎编假分镜
	badLLM := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("upstream down"))
	}))
	defer badLLM.Close()
	depsBad, _ := buildTestDeps(t, "", badLLM.URL)
	if _, err := runDramaDirectorLLMStrict(context.Background(), depsBad, "ws_test", "测试短剧", "", 30, 10, "", nil); err == nil {
		t.Fatalf("LLM 失败时必须返回错误，严禁瞎编万能假分镜")
	}

	// 4. 17 历史项目与 19 短剧归档字段 100% 统一
	payload := normalizeHistoryDramaPayload("drama_decompose", map[string]any{
		"title": "逆袭第一集",
		"director_thinking": map[string]any{"core_conflict": "核心冲突"},
		"character_bible": []map[string]any{
			{"name": "林夏", "overall_prompt": "西装干练女主", "front_view_prompt": "正面图", "side_view_prompt": "侧面图", "back_view_prompt": "背面图"},
		},
		"storyboard": []map[string]any{
			{"shot_no": 1, "camera_move": "推镜头", "action": "推门而入", "h3_prompt": "push in shot"},
		},
	})
	bible := payload["character_bible"].([]map[string]any)
	sb := payload["storyboard"].([]map[string]any)
	if bible[0]["front_prompt"] != "正面图" || bible[0]["appearance"] != "西装干练女主" {
		t.Fatalf("历史报告角色圣经兼容字段未对齐: %+v", bible[0])
	}
	if sb[0]["camera"] != "推镜头" || sb[0]["visual"] != "推门而入" || sb[0]["prompt_en"] != "push in shot" {
		t.Fatalf("历史报告分镜兼容字段未对齐: %+v", sb[0])
	}
}

func TestClipOpsFixes_EditRender_NoFakeWhiteModelDepth_PackImport_MusicPrompts_AndDeletes(t *testing.T) {
	var gotDepthPath, gotFramesPath, gotConcatPath string
	var gotConcatTrim bool

	mwSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/internal/v1/depth":
			gotDepthPath = r.URL.Path
			outP := strFromAny(body["output_path"])
			_ = os.WriteFile(outP, []byte("REAL_DEPTH_MP4"), 0o600)
			_, _ = w.Write([]byte(`{"mode":"structural_temporal_depth","output_path":"` + outP + `","frame_count":24,"rmbg_foreground_guided":true}`))
		case "/internal/v1/frames":
			gotFramesPath = r.URL.Path
			outDir := strFromAny(body["output_dir"])
			_ = os.MkdirAll(outDir, 0o755)
			f1 := filepath.Join(outDir, "kf1.png")
			f2 := filepath.Join(outDir, "kf2.png")
			_ = os.WriteFile(f1, []byte("KF1"), 0o600)
			_ = os.WriteFile(f2, []byte("KF2"), 0o600)
			_ = json.NewEncoder(w).Encode(map[string]any{"frames": []map[string]any{{"path": f1}, {"path": f2}}})
		case "/internal/v1/video/concat":
			gotConcatPath = r.URL.Path
			if td, ok := body["trim_durations"].([]any); ok && len(td) > 0 {
				gotConcatTrim = true
			}
			outP := strFromAny(body["output_path"])
			_ = os.WriteFile(outP, []byte("TRIMMED_MUXED_MP4"), 0o600)
			_, _ = w.Write([]byte(`{"output_path":"` + outP + `"}`))
		case "/internal/v1/thumbnail":
			outP := strFromAny(body["output_path"])
			_ = os.WriteFile(outP, []byte("COVER_JPG_BYTES"), 0o600)
			_, _ = w.Write([]byte(`{"output_path":"` + outP + `"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer mwSrv.Close()

	deps, tok := buildTestDeps(t, mwSrv.URL, "")
	r := chi.NewRouter()
	RegisterRoutes(r, deps)

	// 1. 06 智能剪辑整工程 edit-render 请求构造与字幕时间轴平移
	editReq, mergedSubs := buildEditRenderRequest("/tmp/src.mp4", "/tmp/out.mp4", talkingRenderPayload{
		AspectRatio: "9:16", Resolution: "1080p", FPS: 30,
	}, []renderCandidateSpec{
		{
			ID: "c1", StartSec: 10, EndSec: 20, FramingMode: "crop_fill", CropMode: "fill", Volume: 1.2, Denoise: true,
			Subtitles: []SubtitleCueItem{{StartSec: 11, EndSec: 15, Text: "第一段纠错字幕"}},
		},
		{
			ID: "c2", StartSec: 30, EndSec: 38, FramingMode: "keep_full", CropMode: "fit", Volume: 0.9,
			Subtitles: []SubtitleCueItem{{StartSec: 31, EndSec: 36, Text: "第二段纠错字幕"}},
		},
	}, true, "", 0)
	clips := editReq["clips"].([]map[string]any)
	if len(clips) != 2 || clips[0]["crop_mode"] != "fill" || clips[1]["crop_mode"] != "fit" || len(mergedSubs) != 2 || mergedSubs[1].StartSec != 11 {
		t.Fatalf("edit-render 请求或字幕偏移计算异常: clips=%+v subs=%+v", clips, mergedSubs)
	}

	// 2. 15 视频分析：白模无有效产物必须返错禁止复制原片；深度必须走 /internal/v1/depth
	outWM := filepath.Join(t.TempDir(), "wm.mp4")
	if err := materializeExtractedVideo(context.Background(), map[string]any{"status": "ok"}, outWM); err == nil {
		t.Fatalf("白模上游未返回视频产物时必须失败，严禁静默复制彩色原片")
	}
	outDepth := filepath.Join(t.TempDir(), "depth.mp4")
	meta, err := generateTemporalDepthVideo(context.Background(), deps, "/tmp/in.mp4", outDepth, 768)
	if err != nil || gotDepthPath != "/internal/v1/depth" || strFromAny(meta["mode"]) != "structural_temporal_depth" {
		t.Fatalf("真实深度提取未命中 /internal/v1/depth: err=%v path=%s meta=%+v", err, gotDepthPath, meta)
	}

	// 3. 16 视频复刻：关键帧抽帧、精准裁切保原声与角色图裁切
	kfs, err := extractKeyframesFromVideo(context.Background(), deps, "/tmp/in.mp4", 2)
	if err != nil || len(kfs) != 2 || gotFramesPath != "/internal/v1/frames" {
		t.Fatalf("关键帧抽帧异常: err=%v len=%d path=%s", err, len(kfs), gotFramesPath)
	}
	aligned, preserved := trimAndMuxOriginalAudio(context.Background(), deps, []byte("RAW"), 5.5, "/tmp/src.mp4", true)
	if !preserved || !gotConcatTrim || gotConcatPath != "/internal/v1/video/concat" || string(aligned) != "TRIMMED_MUXED_MP4" {
		t.Fatalf("精准裁切保原声异常: preserved=%v trim=%v path=%s", preserved, gotConcatTrim, gotConcatPath)
	}
	var imgBuf bytes.Buffer
	img := image.NewNRGBA(image.Rect(0, 0, 90, 90))
	img.Set(10, 10, color.NRGBA{R: 255, A: 255})
	_ = png.Encode(&imgBuf, img)
	cropped := cropPortraitImage(imgBuf.Bytes(), "left_third")
	dec, _ := png.Decode(bytes.NewReader(cropped))
	if dec == nil || dec.Bounds().Dx() != 30 {
		t.Fatalf("left_third 角色图裁切尺寸异常")
	}

	// 4. 02 发布包 ZIP 与 8 套模板 preview_image
	pkgAst, err := buildStandardPublishPackageZIP(context.Background(), deps, "ws_test", "usr_test", "pub_01", "douyin", "测试爆款标题", []string{"AI创作"}, "")
	if err != nil || pkgAst == nil {
		t.Fatalf("生成标准发布包 ZIP 失败: %v", err)
	}
	reqOpsTpl := httptest.NewRequest(http.MethodGet, "/ops/templates", nil)
	reqOpsTpl.Header.Set("Authorization", "Bearer "+tok)
	recOpsTpl := httptest.NewRecorder()
	r.ServeHTTP(recOpsTpl, reqOpsTpl)
	if recOpsTpl.Code != http.StatusOK || !strings.Contains(recOpsTpl.Body.String(), `"preview_image":"/output/short_ops/`) {
		t.Fatalf("/ops/templates 缺少 preview_image: %s", recOpsTpl.Body.String())
	}

	// 5. 18 提示词库：导演包导入返回顶层 pack 及 id/name 兼容字段 + 11 条音乐卡片均非空
	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	fw, _ := zw.Create("manifest.json")
	_, _ = fw.Write([]byte(`{"schema_version":"opc-director-pack-v1","pack":{"name":"导入测试包","workflow_id":"DIRECTOR_TESTED8","segments":[{"prompt":"首镜"}]}}`))
	_ = zw.Close()
	reqImp := httptest.NewRequest(http.MethodPost, "/prompt-library/packs/import", bytes.NewReader(zipBuf.Bytes()))
	reqImp.Header.Set("Authorization", "Bearer "+tok)
	recImp := httptest.NewRecorder()
	r.ServeHTTP(recImp, reqImp)
	if recImp.Code != http.StatusOK || !strings.Contains(recImp.Body.String(), `"name":"导入测试包"`) || !strings.Contains(recImp.Body.String(), `"pack":`) {
		t.Fatalf("导入导演包响应未同时提供顶层 pack 与 id/name: %d %s", recImp.Code, recImp.Body.String())
	}

	reqMus := httptest.NewRequest(http.MethodGet, "/prompt-library/prompts?modality=music&page_size=50", nil)
	reqMus.Header.Set("Authorization", "Bearer "+tok)
	recMus := httptest.NewRecorder()
	r.ServeHTTP(recMus, reqMus)
	var musResp struct {
		Data struct {
			Items []map[string]any `json:"items"`
		} `json:"data"`
	}
	_ = json.Unmarshal(recMus.Body.Bytes(), &musResp)
	if len(musResp.Data.Items) < 11 {
		t.Fatalf("期望至少 11 条音乐提示词，实际 %d", len(musResp.Data.Items))
	}
	for _, it := range musResp.Data.Items {
		if strFromAny(it["prompt_zh"]) == "" || strFromAny(it["prompt_en"]) == "" || strFromAny(it["style"]) == "" {
			t.Fatalf("音乐提示词卡片存在空白字段: %+v", it)
		}
	}

	// 6. 验证全部新增安全删除端点均已注册并受鉴权保护
	for _, delPath := range []string{
		"/clips/projects/clp_1", "/drama/projects/drm_1", "/prompt-library/packs/dpk_1",
		"/ops/publish-tasks/pub_1", "/ops/accounts/acc_1",
	} {
		recUnauth := httptest.NewRecorder()
		r.ServeHTTP(recUnauth, httptest.NewRequest(http.MethodDelete, delPath, nil))
		if recUnauth.Code != http.StatusUnauthorized {
			t.Fatalf("DELETE %s 未鉴权应返 401，实际 %d", delPath, recUnauth.Code)
		}
		reqAuth := httptest.NewRequest(http.MethodDelete, delPath, nil)
		reqAuth.Header.Set("Authorization", "Bearer "+tok)
		recAuth := httptest.NewRecorder()
		r.ServeHTTP(recAuth, reqAuth)
		if recAuth.Code == http.StatusNotFound || recAuth.Code == http.StatusMethodNotAllowed {
			t.Fatalf("DELETE %s 路由未正确注册: %d", delPath, recAuth.Code)
		}
	}
}
