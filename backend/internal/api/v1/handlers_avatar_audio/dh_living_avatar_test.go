package handlers_avatar_audio

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ai-opc/opc-server/internal/srvor"
	"github.com/ai-opc/opc-server/internal/sse"
)

func TestLivingAvatarNormalizationAndPrompt(t *testing.T) {
	cases := map[string]string{
		"":                   livingEngineWan22S2V,
		"wan22_s2v":          livingEngineWan22S2V,
		"wan2.2":             livingEngineWan22S2V,
		"echomimic_v3":       livingEngineWan22S2V,
		"auto":               livingEngineWan22S2V,
		"ditto_liveportrait": livingEngineDittoFullHead,
		"ditto":              livingEngineDittoFullHead,
		"ditto_fullhead":     livingEngineDittoFullHead,
		"h3_ref2va":          livingEngineH3Ref2VA,
	}
	for in, want := range cases {
		if got := normalizeLivingAvatarEngine(in); got != want {
			t.Fatalf("normalizeLivingAvatarEngine(%q) = %q, want %q", in, got, want)
		}
	}
	if got := normalizeLivingFraming("", "upper_body_hands", "portrait"); got != "half_body" {
		t.Fatalf("normalizeLivingFraming visible_body 映射异常: %q", got)
	}
	if got := normalizeLivingFraming("full", "", "half_body"); got != "full_body" {
		t.Fatalf("normalizeLivingFraming framing=full 映射异常: %q", got)
	}
	if got := normalizeLivingFraming("", "", ""); got != "full_body" {
		t.Fatalf("normalizeLivingFraming 空参数兜底应为 full_body, got=%q", got)
	}

	pFull := buildLivingAvatarPrompt("full_body", "calm", "warm smile", nil)
	if !strings.Contains(pFull, "full-body standing framing from head to toe") {
		t.Fatalf("buildLivingAvatarPrompt 全身景别描述缺失: %s", pFull)
	}
	p := buildLivingAvatarPrompt("upper_body_hands", "calm", "warm smile", []timelineActionItem{{StartSec: 0, EndSec: 5, Action: "右手挥手微笑"}})
	for _, want := range []string{
		"with natural expressive hand gestures while speaking",
		"[0s-5s] 右手挥手微笑",
		"clean studio background, high clarity, strictly no text, no subtitles, no captions, no watermark",
	} {
		if !strings.Contains(p, want) {
			t.Fatalf("buildLivingAvatarPrompt 缺少关键片段 %q: %s", want, p)
		}
	}

	if g, u := resolveLivingAvatarResolution("720p"); g != "480p" || u != "720p" {
		t.Fatalf("720p 档位映射异常: gen=%s up=%s", g, u)
	}
	if g, u := resolveLivingAvatarResolution("1080p"); g != "480p" || u != "1080p" {
		t.Fatalf("1080p 档位映射异常: gen=%s up=%s", g, u)
	}
	if g, u := resolveLivingAvatarResolution("2k"); g != "480p" || u != "4k" {
		t.Fatalf("2k 档位映射异常: gen=%s up=%s", g, u)
	}
}

func TestLivingAvatarModes1256EndToEndAndFallback(t *testing.T) {
	type avatarCall struct {
		Engine     string
		Resolution string
		Framing    string
		HasPose    bool
		Prompt     string
	}
	var mu sync.Mutex
	var calls []avatarCall
	var failWanOnce atomic.Bool
	var upscaleCount, longSegCount, longConcatTrimsCount atomic.Int32

	mockSRVOR := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/voices":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"voices":[{"id":"vc_lv","name":"播报女声"}]}`))
		case "/v1/voices/tts-clone":
			w.Header().Set("Content-Type", "audio/wav")
			_, _ = w.Write(buildFakeWAV(4.0))
		case "/v1/avatar/generate":
			_ = r.ParseMultipartForm(32 << 20)
			eng := r.FormValue("engine")
			if eng == livingEngineWan22S2V && failWanOnce.CompareAndSwap(true, false) {
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte(`{"error":"wan22 busy"}`))
				return
			}
			_, _, poseErr := r.FormFile("pose_video")
			mu.Lock()
			calls = append(calls, avatarCall{
				Engine:     eng,
				Resolution: r.FormValue("resolution"),
				Framing:    r.FormValue("framing"),
				HasPose:    poseErr == nil,
				Prompt:     r.FormValue("prompt"),
			})
			mu.Unlock()
			w.Header().Set("Content-Type", "video/mp4")
			w.Header().Set("X-Avatar-Engine", eng)
			w.Header().Set("X-Avatar-Elapsed-Ms", "98500")
			w.Header().Set("X-Avatar-Duration", "4.0")
			_, _ = w.Write([]byte("LIVING_AVATAR_MP4_" + eng))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer mockSRVOR.Close()

	mockMedia := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/internal/v1/probe":
			inPath := toString(body["input_path"])
			if parseWAVDurationFile(inPath) > 5.0 {
				_, _ = w.Write([]byte(`{"duration_sec":60.0,"has_audio":true}`))
				return
			}
			_, _ = w.Write([]byte(`{"duration_sec":4.0,"width":720,"height":1280,"fps":24,"has_video":true,"has_audio":true}`))
		case "/internal/v1/audio/segment":
			longSegCount.Add(1)
			outDir := toString(body["output_dir"])
			_ = os.MkdirAll(outDir, 0o755)
			s1, s2 := filepath.Join(outDir, "s1.wav"), filepath.Join(outDir, "s2.wav")
			_ = os.WriteFile(s1, buildFakeWAV(1.0), 0o600)
			_ = os.WriteFile(s2, buildFakeWAV(1.0), 0o600)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"count": 2,
				"segments": []map[string]any{
					{"index": 1, "path": s1, "start_sec": 0.0, "end_sec": 30.0, "duration_sec": 30.0},
					{"index": 2, "path": s2, "start_sec": 30.0, "end_sec": 60.0, "duration_sec": 30.0},
				},
			})
		case "/internal/v1/thumbnail":
			outPath := toString(body["output_path"])
			_ = os.WriteFile(outPath, []byte("LAST_FRAME_PNG"), 0o600)
			_, _ = w.Write([]byte(`{"output_path":"` + outPath + `"}`))
		case "/internal/v1/video/concat":
			if trims, ok := body["trim_durations"].([]any); ok && len(trims) == 2 && toString(body["replace_audio_path"]) != "" {
				longConcatTrimsCount.Add(1)
			}
			outPath := toString(body["output_path"])
			_ = os.WriteFile(outPath, []byte("MERGED_LIVING_MP4"), 0o600)
			_, _ = w.Write([]byte(`{"output_path":"` + outPath + `"}`))
		case "/internal/v1/upscale":
			upscaleCount.Add(1)
			outPath := toString(body["output_path"])
			_ = os.WriteFile(outPath, []byte("UPSCALED_LIVING_MP4"), 0o600)
			_, _ = w.Write([]byte(`{"output_path":"` + outPath + `"}`))
		default:
			_, _ = w.Write([]byte(`{"ok":true}`))
		}
	}))
	defer mockMedia.Close()

	env := newTestEnv(t, mockSRVOR.URL, mockMedia.URL)

	// 1. 模式 1 默认路由 wan22_s2v（透传 full_body）+ 旧值 ditto_liveportrait 自动升级 ditto_fullhead
	rec, b1 := doJSONReq(env.router, http.MethodPost, "/digital-human/text-avatar", env.creatorToken, map[string]any{
		"avatar_id": "full_ecommerce_female", "script": "活体旗舰测试", "framing": "full_body",
	})
	if rec.Code != http.StatusOK || toString(b1.Data.(map[string]any)["driver_engine"]) != livingEngineWan22S2V {
		t.Fatalf("模式 1 默认引擎应为 wan22_s2v: %d %s", rec.Code, rec.Body.String())
	}
	rec, b2 := doJSONReq(env.router, http.MethodPost, "/digital-human/text-avatar", env.creatorToken, map[string]any{
		"avatar_id": "beauty_host", "script": "旧值升级测试", "driver_engine": "ditto_liveportrait",
	})
	if rec.Code != http.StatusOK || toString(b2.Data.(map[string]any)["driver_engine"]) != livingEngineDittoFullHead {
		t.Fatalf("模式 1 ditto_liveportrait 应自动升级为 ditto_fullhead: %d %s", rec.Code, rec.Body.String())
	}

	// 2. 模式 2：短音频 4s 一步直出 + 超长 60s 按 30s 大段续接与 trim_durations 拼接
	rec, _ = doMultipartReq(env.router, "/digital-human/long-audio", env.creatorToken,
		map[string]string{"avatar_id": "beauty_host"},
		map[string]struct {
			Name string
			Data []byte
		}{"audio": {Name: "short4s.wav", Data: buildFakeWAV(4.0)}})
	if rec.Code != http.StatusOK {
		t.Fatalf("模式 2 短音频提交失败: %d %s", rec.Code, rec.Body.String())
	}
	rec, _ = doMultipartReq(env.router, "/digital-human/long-audio", env.creatorToken,
		map[string]string{"avatar_id": "beauty_host"},
		map[string]struct {
			Name string
			Data []byte
		}{"audio": {Name: "long60s.wav", Data: buildFakeWAV(5.5)}})
	if rec.Code != http.StatusOK {
		t.Fatalf("模式 2 超长音频提交失败: %d %s", rec.Code, rec.Body.String())
	}

	// 3. 模式 5 默认 Wan2.2-S2V + 模式 6 全驱 1080p（480p 稳态渲染 + 1080p 超分 + 时间轴提示词 + 景别透传）
	rec, _ = doMultipartReq(env.router, "/digital-human/hd-fixed", env.creatorToken,
		map[string]string{"avatar_id": "beauty_host"},
		map[string]struct {
			Name string
			Data []byte
		}{"audio": {Name: "hd4s.wav", Data: buildFakeWAV(4.0)}})
	if rec.Code != http.StatusOK {
		t.Fatalf("模式 5 提交失败: %d %s", rec.Code, rec.Body.String())
	}
	rec, bfd := doJSONReq(env.router, http.MethodPost, "/digital-human/full-drive/submit", env.creatorToken, map[string]any{
		"avatar_id": "full_tech_male", "script": "全驱活体手势实测", "resolution": "1080p",
		"motion_mode": "timeline", "visible_body": "full_body", "framing": "full_body",
		"timeline_actions": []map[string]any{{"start_sec": 0, "end_sec": 4, "action": "自然手势介绍新品"}},
	})
	if rec.Code != http.StatusOK || toString(bfd.Data.(map[string]any)["engine_label"]) != "Wan2.2-S2V-14B 全身活体数字人引擎" {
		t.Fatalf("模式 6 全驱提交或引擎标签不符: %d %s", rec.Code, rec.Body.String())
	}

	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := len(calls)
		mu.Unlock()
		if n >= 7 && upscaleCount.Load() >= 1 && longSegCount.Load() == 1 && longConcatTrimsCount.Load() >= 1 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	mu.Lock()
	var sawWan480, sawDittoFull, sawWanHD, sawFullDriveGesture bool
	for _, c := range calls {
		if c.Engine == livingEngineWan22S2V && c.Resolution == "480p" && c.Framing == "full_body" {
			sawWan480 = true
		}
		if c.Engine == livingEngineDittoFullHead {
			sawDittoFull = true
		}
		if c.Engine == livingEngineWan22S2V && c.Resolution == "480p" && strings.Contains(c.Prompt, "zero camera drift") {
			sawWanHD = true
		}
		if c.Engine == livingEngineWan22S2V && c.Resolution == "480p" && c.Framing == "full_body" && strings.Contains(c.Prompt, "自然手势介绍新品") && strings.Contains(c.Prompt, "full-body") {
			sawFullDriveGesture = true
		}
	}
	mu.Unlock()
	if !sawWan480 || !sawDittoFull || !sawWanHD || !sawFullDriveGesture || upscaleCount.Load() < 1 || longSegCount.Load() != 1 || longConcatTrimsCount.Load() < 1 {
		t.Fatalf("活体引擎全模式验证未达标: wan480=%v ditto=%v hd=%v fullDrive=%v up=%d longSeg=%d longConcat=%d",
			sawWan480, sawDittoFull, sawWanHD, sawFullDriveGesture, upscaleCount.Load(), longSegCount.Load(), longConcatTrimsCount.Load())
	}

	// 4. 验证 wan22_s2v 暂不可用时优雅回退至 ditto_fullhead + PoseVideo 透传验证
	failWanOnce.Store(true)
	h := NewHandler(env.deps)
	fbRes, fbErr := h.callLivingAvatar(context.Background(), livingAvatarCallParams{
		ImagePart:  srvor.FilePart{Filename: "p.png", Data: []byte("PNG")},
		AudioPart:  srvor.FilePart{Filename: "a.wav", Data: buildFakeWAV(2.0)},
		PoseVideo:  &srvor.FilePart{Filename: "pose.mp4", Data: []byte("MP4")},
		Engine:     livingEngineWan22S2V,
		Framing:    "full_body",
		Prompt:     "test fallback",
		Resolution: "480p",
		FPS:        16,
	})
	if fbErr != nil || fbRes.EffectiveEngine != livingEngineDittoFullHead {
		t.Fatalf("wan22_s2v 故障时未优雅回退 ditto_fullhead: err=%v res=%+v", fbErr, fbRes)
	}
	mu.Lock()
	lastCall := calls[len(calls)-1]
	mu.Unlock()
	if !lastCall.HasPose || lastCall.Framing != "full_body" {
		t.Fatalf("callLivingAvatar 未透传 pose_video 或 framing: %+v", lastCall)
	}
}

func TestLivingAvatarPoseTemplateAndLegacyAlias(t *testing.T) {
	// 1. 验证 resolveMotionTemplatePoseVideo 从 catalog/motion_templates.json 的 source_video_path 解析姿态视频字节
	tmpRoot := t.TempDir()
	catDir := filepath.Join(tmpRoot, "assets", "catalog")
	outDir := filepath.Join(tmpRoot, "output", "motion_templates")
	if err := os.MkdirAll(catDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outDir, "src_03.mp4"), []byte("SRC_03_POSE_MP4"), 0o600); err != nil {
		t.Fatal(err)
	}
	catJSON := `{"templates":[{"id":"mt_biz_walk_wm","source_video_path":"output/motion_templates/src_03.mp4","video_path":"output/motion_templates/wm_03.mp4"}]}`
	if err := os.WriteFile(filepath.Join(catDir, "motion_templates.json"), []byte(catJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	tmpEnv := newTestEnv(t, "http://127.0.0.1:1", "http://127.0.0.1:1")
	tmpEnv.deps.Config.AssetsDir = filepath.Join(tmpRoot, "assets")
	tmpEnv.deps.Config.OutputDir = filepath.Join(tmpRoot, "output")
	tmpH := NewHandler(tmpEnv.deps)
	posePart := tmpH.resolveMotionTemplatePoseVideo(context.Background(), "ws_test", "mt_biz_walk_wm")
	if posePart == nil || posePart.Filename != "src_03.mp4" || string(posePart.Data) != "SRC_03_POSE_MP4" {
		t.Fatalf("resolveMotionTemplatePoseVideo 解析失败: %+v", posePart)
	}

	// 2. 验证 REST 提交兼容旧别名 echomimic_v3 并自动映射为 wan22_s2v 且快照保留 framing / motion_template_id
	var gotEngine, gotFraming string
	var gotReq atomic.Bool
	mockSRVOR := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/voices":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"voices":[{"id":"vc_1","name":"男声"}]}`))
		case "/v1/voices/tts-clone":
			w.Header().Set("Content-Type", "audio/wav")
			_, _ = w.Write(buildFakeWAV(3.0))
		case "/v1/avatar/generate":
			_ = r.ParseMultipartForm(16 << 20)
			gotEngine = r.FormValue("engine")
			gotFraming = r.FormValue("framing")
			gotReq.Store(true)
			w.Header().Set("Content-Type", "video/mp4")
			w.Header().Set("X-Avatar-Engine", gotEngine)
			w.Header().Set("X-Avatar-Detected-Framing", "portrait")
			w.Header().Set("X-Avatar-Effective-Framing", gotFraming)
			w.Header().Set("X-Avatar-Framing-Action", "qwen_outpaint")
			_, _ = w.Write([]byte("OK_MP4"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer mockSRVOR.Close()
	mockMedia := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"duration_sec":3.0,"ok":true}`))
	}))
	defer mockMedia.Close()

	env := newTestEnv(t, mockSRVOR.URL, mockMedia.URL)
	sseSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		env.deps.SSE.ServeHTTP(w, r, sse.WorkspaceChannel("ws_test"))
	}))
	defer sseSrv.Close()
	sseResp, sseErr := http.Get(sseSrv.URL)
	if sseErr != nil {
		t.Fatalf("连接 SSE 失败: %v", sseErr)
	}
	defer sseResp.Body.Close()
	doneCh := make(chan map[string]any, 4)
	go func() {
		sc := bufio.NewScanner(sseResp.Body)
		for sc.Scan() {
			line := sc.Text()
			if !strings.HasPrefix(line, "data: ") {
				continue
			}
			var ev map[string]any
			if json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &ev) == nil {
				if st := toString(ev["status"]); st == "completed" || st == "failed" {
					doneCh <- ev
				}
			}
		}
	}()

	rec, body := doJSONReq(env.router, http.MethodPost, "/digital-human/text-avatar", env.creatorToken, map[string]any{
		"avatar_id": "full_tech_male", "script": "历史别名兼容性测试",
		"driver_engine": "echomimic_v3", "framing": "full_body", "motion_template_id": "mt_biz_walk_wm",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("历史别名请求失败: %d %s", rec.Code, rec.Body.String())
	}
	data := body.Data.(map[string]any)
	if toString(data["driver_engine"]) != livingEngineWan22S2V {
		t.Fatalf("历史别名 echomimic_v3 未映射至 wan22_s2v: %+v", data)
	}
	snap, _ := data["params_snapshot"].(map[string]any)
	if toString(snap["framing"]) != "full_body" || toString(snap["motion_template_id"]) != "mt_biz_walk_wm" {
		t.Fatalf("params_snapshot 缺少 framing 或 motion_template_id: %+v", snap)
	}
	var doneEv map[string]any
	select {
	case doneEv = <-doneCh:
	case <-time.After(4 * time.Second):
		t.Fatalf("等待 text-avatar 完成事件超时")
	}
	if !gotReq.Load() || gotEngine != livingEngineWan22S2V || gotFraming != "full_body" {
		t.Fatalf("异步生成参数异常: got=%v eng=%q framing=%q", gotReq.Load(), gotEngine, gotFraming)
	}
	payload, _ := doneEv["result"].(map[string]any)
	if payload == nil {
		payload, _ = doneEv["result_payload"].(map[string]any)
	}
	if toString(payload["detected_framing"]) != "portrait" || toString(payload["effective_framing"]) != "full_body" || toString(payload["framing_action"]) != "qwen_outpaint" {
		t.Fatalf("任务 result 未正确记录景别遥测头: %+v", doneEv)
	}
}
