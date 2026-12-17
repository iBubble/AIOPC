package handlers_avatar_audio

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/ai-opc/opc-server/internal/security"
)

func TestDHBuildStylePromptAndSafeH3NoTextOrLipConflict(t *testing.T) {
	for _, st := range []string{"", "calm", "passionate", "自然沉稳口播"} {
		p := buildStylePrompt(st, "talking presenter with realistic lip motion and subtitle")
		low := strings.ToLower(p)
		for _, bad := range []string{"talking", "lip motion", "presenter", "speaking"} {
			if strings.Contains(low, bad) {
				t.Fatalf("buildStylePrompt(%q) 仍含危险词 %q: %s", st, bad, p)
			}
		}
		if !strings.Contains(p, "NO text, NO subtitles") {
			t.Fatalf("buildStylePrompt(%q) 缺少无文字强约束: %s", st, p)
		}
	}
	h3p := buildSafeH3PortraitPrompt("talking presenter, natural hand gesture, lip motion")
	if !strings.Contains(h3p, "lips gently closed without speaking") || !strings.Contains(h3p, "strictly NO text, NO subtitles, NO captions") {
		t.Fatalf("buildSafeH3PortraitPrompt 缺少闭口无字强约束: %s", h3p)
	}
	if strings.Contains(strings.ToLower(h3p), "talking") || strings.Contains(strings.ToLower(h3p), "lip motion") {
		t.Fatalf("buildSafeH3PortraitPrompt 未彻底剔除危险词: %s", h3p)
	}
}

func TestDHAutoFullDriveAndLongAudioPureBaseAndExactTrimDurations(t *testing.T) {
	var mu sync.Mutex
	var h3Calls []string
	var renderDurs []float64
	var finalConcatTrims [][]float64
	var alignMuteCalls int

	mockSRVOR := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/voices":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"voices":[{"id":"vc_female_01","name":"知性女声"}]}`))
		case "/v1/voices/tts-clone":
			w.Header().Set("Content-Type", "audio/wav")
			_, _ = w.Write(buildFakeWAV(6.2))
		case "/v1/avatar/generate":
			w.Header().Set("Content-Type", "video/mp4")
			w.Header().Set("X-Avatar-Engine", "echomimic_v3")
			_, _ = w.Write([]byte("LIVING_AUTO_MP4"))
		case "/v1/videos/sync":
			_ = r.ParseMultipartForm(16 << 20)
			mu.Lock()
			h3Calls = append(h3Calls, r.FormValue("prompt"))
			mu.Unlock()
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("RAW_H3_4S_MP4"))
		case "/v1/process":
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("DITTO_SYNCED_MP4"))
		case "/v1/media/replace-audio":
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("DITTO_MUXED_MP4"))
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
			_, _ = w.Write([]byte(`{"duration_sec":4.0,"width":720,"height":1280,"fps":24,"has_video":true,"has_audio":true}`))
		case "/internal/v1/audio/segment":
			outDir := toString(body["output_dir"])
			_ = os.MkdirAll(outDir, 0o755)
			seg1, seg2 := filepath.Join(outDir, "seg_0001.wav"), filepath.Join(outDir, "seg_0002.wav")
			_ = os.WriteFile(seg1, buildFakeWAV(3.42), 0o600)
			_ = os.WriteFile(seg2, buildFakeWAV(2.78), 0o600)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"count": 2,
				"segments": []map[string]any{
					{"index": 1, "path": seg1, "start_sec": 0.0, "end_sec": 3.42, "duration_sec": 3.42},
					{"index": 2, "path": seg2, "start_sec": 3.42, "end_sec": 6.20, "duration_sec": 2.78},
				},
			})
		case "/internal/v1/template/render":
			outPath := toString(body["output_path"])
			_ = os.WriteFile(outPath, []byte("PURE_BASE_MP4"), 0o600)
			mu.Lock()
			renderDurs = append(renderDurs, toFloat(body["duration_sec"]))
			mu.Unlock()
			_, _ = w.Write([]byte(`{"output_path":"` + outPath + `"}`))
		case "/internal/v1/video/concat":
			outPath := toString(body["output_path"])
			_ = os.WriteFile(outPath, []byte("CONCAT_ALIGNED_MP4"), 0o600)
			var trims []float64
			if rawTrims, ok := body["trim_durations"].([]any); ok {
				for _, v := range rawTrims {
					trims = append(trims, toFloat(v))
				}
			}
			mu.Lock()
			if muted, _ := body["mute"].(bool); muted && len(trims) >= 1 {
				alignMuteCalls++
			}
			if toString(body["replace_audio_path"]) != "" {
				finalConcatTrims = append(finalConcatTrims, trims)
			}
			mu.Unlock()
			_, _ = w.Write([]byte(`{"output_path":"` + outPath + `"}`))
		case "/internal/v1/upscale":
			outPath := toString(body["output_path"])
			_ = os.WriteFile(outPath, []byte("UPSCALED_MP4"), 0o600)
			_, _ = w.Write([]byte(`{"output_path":"` + outPath + `"}`))
		default:
			_, _ = w.Write([]byte(`{"ok":true}`))
		}
	}))
	defer mockMedia.Close()

	env := newTestEnv(t, mockSRVOR.URL, mockMedia.URL)

	// 1. 全驱 auto 模式：使用 fd_local_ 前缀、0 次 H3、路由至 EchoMimicV3-Flash-Pro 活体引擎
	rec, body := doJSONReq(env.router, http.MethodPost, "/digital-human/full-drive/submit", env.creatorToken, map[string]any{
		"avatar_id": "beauty_host", "voice_id": "vc_female_01",
		"script": "你好，这是一条精准口型同步测试台词", "resolution": "1080p", "motion_mode": "auto",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("auto 全驱提交失败: %d %s", rec.Code, rec.Body.String())
	}
	fd := body.Data.(map[string]any)
	if !strings.HasPrefix(toString(fd["remote_task_id"]), "fd_local_") {
		t.Fatalf("本地全驱任务号前缀应为 fd_local_，实际: %q", toString(fd["remote_task_id"]))
	}

	// 2. 验证传统分段管线（UseLegacyLipsync: true）auto 模式 0 次 H3 + 精确浮点底片 + ConcatVideo 精确 trim_durations
	h := NewHandler(env.deps)
	claims := &security.Claims{UserID: "u_creator", WorkspaceID: "ws_test"}
	tmpDir := t.TempDir()
	tmpImg, tmpAud := filepath.Join(tmpDir, "p.png"), filepath.Join(tmpDir, "a.wav")
	_ = os.WriteFile(tmpImg, []byte("PNG"), 0o600)
	_ = os.WriteFile(tmpAud, buildFakeWAV(6.2), 0o600)
	if _, _, err := h.runLongAudioPipeline(context.Background(), claims, "tsk_legacy_auto", longAudioPipelineOpts{
		ImagePath: tmpImg, ImageBytes: []byte("PNG"), AudioPath: tmpAud,
		MotionMode: "auto", FPS: 24.0, UseLegacyLipsync: true,
	}); err != nil {
		t.Fatalf("传统分段 auto 管线失败: %v", err)
	}

	mu.Lock()
	if len(h3Calls) != 0 {
		t.Fatalf("auto 模式不应触发 H3（防乱码字幕），实际触发 %d 次", len(h3Calls))
	}
	if len(renderDurs) < 2 {
		t.Fatalf("期望至少 2 段纯净底片渲染，实际 %v", renderDurs)
	}
	for idx, trims := range finalConcatTrims {
		if len(trims) != 2 || math.Abs(trims[0]-3.42) > 0.005 || math.Abs(trims[1]-2.78) > 0.005 {
			t.Fatalf("第 %d 次 ConcatVideo trim_durations 未精准匹配各段音频时长: %v", idx+1, trims)
		}
	}
	mu.Unlock()

	// 3. 传统分段显式 timeline 动作模式：允许受控闭口无字 H3，且输出喂 Ditto 前必须经 mute+trim_durations 对齐
	if _, _, err := h.runLongAudioPipeline(context.Background(), claims, "tsk_legacy_tl", longAudioPipelineOpts{
		ImagePath: tmpImg, ImageBytes: []byte("PNG"), AudioPath: tmpAud,
		MotionMode: "timeline", TimelineActions: []timelineActionItem{{StartSec: 0, EndSec: 6, Action: "右手轻举展示"}},
		FPS: 24.0, UseLegacyLipsync: true,
	}); err != nil {
		t.Fatalf("传统分段 timeline 管线失败: %v", err)
	}
	mu.Lock()
	if len(h3Calls) < 2 || alignMuteCalls < 2 {
		t.Fatalf("期望 timeline 触发 2 次闭口 H3 与 2 次静音对齐: h3=%d alignMute=%d", len(h3Calls), alignMuteCalls)
	}
	for _, hp := range h3Calls {
		if !strings.Contains(hp, "lips gently closed without speaking") || !strings.Contains(hp, "strictly NO text, NO subtitles") {
			t.Fatalf("timeline H3 Prompt 缺少闭口无字约束: %s", hp)
		}
	}
	mu.Unlock()
}
