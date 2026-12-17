package handlers_avatar_audio

import (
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
)

func TestLivingAvatarNormalizationAndPrompt(t *testing.T) {
	cases := map[string]string{
		"":                   livingEngineEchoMimicV3,
		"echomimic_v3":       livingEngineEchoMimicV3,
		"auto":               livingEngineEchoMimicV3,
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

	if g, u := resolveLivingAvatarResolution("720p"); g != "512p" || u != "720p" {
		t.Fatalf("720p 档位映射异常: gen=%s up=%s", g, u)
	}
	if g, u := resolveLivingAvatarResolution("1080p"); g != "720p" || u != "1080p" {
		t.Fatalf("1080p 档位映射异常: gen=%s up=%s", g, u)
	}
	if g, u := resolveLivingAvatarResolution("2k"); g != "720p" || u != "4k" {
		t.Fatalf("2k 档位映射异常: gen=%s up=%s", g, u)
	}
}

func TestLivingAvatarModes1256EndToEndAndFallback(t *testing.T) {
	type avatarCall struct {
		Engine     string
		Resolution string
		Prompt     string
	}
	var mu sync.Mutex
	var calls []avatarCall
	var failEchoOnce atomic.Bool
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
			if eng == livingEngineEchoMimicV3 && failEchoOnce.CompareAndSwap(true, false) {
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte(`{"error":"echomimic busy"}`))
				return
			}
			mu.Lock()
			calls = append(calls, avatarCall{Engine: eng, Resolution: r.FormValue("resolution"), Prompt: r.FormValue("prompt")})
			mu.Unlock()
			w.Header().Set("Content-Type", "video/mp4")
			w.Header().Set("X-Avatar-Engine", eng)
			w.Header().Set("X-Avatar-Elapsed-Ms", "28500")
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

	// 1. 模式 1 默认路由 echomimic_v3 + 旧值 ditto_liveportrait 自动升级 ditto_fullhead
	rec, b1 := doJSONReq(env.router, http.MethodPost, "/digital-human/text-avatar", env.creatorToken, map[string]any{
		"avatar_id": "beauty_host", "script": "活体旗舰测试",
	})
	if rec.Code != http.StatusOK || toString(b1.Data.(map[string]any)["driver_engine"]) != livingEngineEchoMimicV3 {
		t.Fatalf("模式 1 默认引擎应为 echomimic_v3: %d %s", rec.Code, rec.Body.String())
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

	// 3. 模式 5 默认 EchoMimicV3 720p + 模式 6 全驱 1080p（720p 活体 + 1080p 超分 + 时间轴提示词）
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
		"avatar_id": "beauty_host", "script": "全驱活体手势实测", "resolution": "1080p",
		"motion_mode": "timeline", "visible_body": "upper_body_hands",
		"timeline_actions": []map[string]any{{"start_sec": 0, "end_sec": 4, "action": "自然手势介绍新品"}},
	})
	if rec.Code != http.StatusOK || toString(bfd.Data.(map[string]any)["engine_label"]) != "EchoMimicV3-Flash-Pro 活体手势数字人引擎" {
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
	var sawEcho512, sawDittoFull, sawEcho720HD, sawFullDriveGesture bool
	for _, c := range calls {
		if c.Engine == livingEngineEchoMimicV3 && c.Resolution == "512p" {
			sawEcho512 = true
		}
		if c.Engine == livingEngineDittoFullHead {
			sawDittoFull = true
		}
		if c.Engine == livingEngineEchoMimicV3 && c.Resolution == "720p" && strings.Contains(c.Prompt, "zero camera drift") {
			sawEcho720HD = true
		}
		if c.Engine == livingEngineEchoMimicV3 && c.Resolution == "720p" && strings.Contains(c.Prompt, "自然手势介绍新品") && strings.Contains(c.Prompt, "hand gestures") {
			sawFullDriveGesture = true
		}
	}
	mu.Unlock()
	if !sawEcho512 || !sawDittoFull || !sawEcho720HD || !sawFullDriveGesture || upscaleCount.Load() < 1 || longSegCount.Load() != 1 || longConcatTrimsCount.Load() < 1 {
		t.Fatalf("活体引擎全模式验证未达标: echo512=%v ditto=%v hd720=%v fullDrive=%v up=%d longSeg=%d longConcat=%d",
			sawEcho512, sawDittoFull, sawEcho720HD, sawFullDriveGesture, upscaleCount.Load(), longSegCount.Load(), longConcatTrimsCount.Load())
	}

	// 4. 验证 echomimic_v3 暂不可用时优雅回退至 ditto_fullhead 并如实回报生效引擎
	failEchoOnce.Store(true)
	h := NewHandler(env.deps)
	fbRes, fbErr := h.callLivingAvatarEngine(context.Background(),
		srvor.FilePart{Filename: "p.png", Data: []byte("PNG")},
		srvor.FilePart{Filename: "a.wav", Data: buildFakeWAV(2.0)},
		livingEngineEchoMimicV3, "test fallback", "512p", 24, nil)
	if fbErr != nil || fbRes.EffectiveEngine != livingEngineDittoFullHead {
		t.Fatalf("echomimic_v3 故障时未优雅回退 ditto_fullhead: err=%v res=%+v", fbErr, fbRes)
	}
}
