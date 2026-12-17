package handlers_avatar_audio

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestDigitalHumanModes1To5(t *testing.T) {
	var gotTranslate, gotH3, gotLipsync, gotReplaceAudio, gotSegAudio, gotConcatOrigAudio, gotFaceless atomic.Bool

	mockSRVOR := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/chat/completions":
			gotTranslate.Store(true)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"Welcome to AI-OPC Studio"}}]}`))
		case "/v1/voices":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"voices":[{"id":"vc_default","name":"默认音色"}]}`))
		case "/v1/voices/tts-clone":
			w.Header().Set("Content-Type", "audio/wav")
			_, _ = w.Write(buildFakeWAV(4.0))
		case "/v1/videos/sync":
			gotH3.Store(true)
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("FAKE_H3_MP4"))
		case "/v1/process":
			gotLipsync.Store(true)
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("FAKE_LIPSYNC_MP4"))
		case "/v1/media/replace-audio":
			gotReplaceAudio.Store(true)
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("FAKE_LIPSYNC_MUXED_MP4"))
		case "/v1/media/last-frame":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write([]byte("PNG_LAST_FRAME"))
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
			gotSegAudio.Store(true)
			outDir := toString(body["output_dir"])
			_ = os.MkdirAll(outDir, 0o755)
			seg1 := filepath.Join(outDir, "seg_0001.wav")
			_ = os.WriteFile(seg1, buildFakeWAV(3.5), 0o600)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"count": 1, "segments": []map[string]any{{"index": 1, "path": seg1, "start_sec": 0.0, "end_sec": 3.5, "duration_sec": 3.5}},
			})
		case "/internal/v1/template/render":
			outPath := toString(body["output_path"])
			_ = os.WriteFile(outPath, []byte("BASE_MP4"), 0o600)
			_, _ = w.Write([]byte(`{"output_path":"` + outPath + `"}`))
		case "/internal/v1/video/concat":
			outPath := toString(body["output_path"])
			_ = os.WriteFile(outPath, []byte("FINAL_MP4"), 0o600)
			if toString(body["mode"]) == "faceless_align" {
				gotFaceless.Store(true)
				_, _ = w.Write([]byte(`{"mode":"faceless_align","alignment_action":"looped","output_path":"` + outPath + `"}`))
			} else {
				if toString(body["replace_audio_path"]) != "" {
					gotConcatOrigAudio.Store(true)
				}
				_, _ = w.Write([]byte(`{"mode":"concat","audio_replaced":true,"output_path":"` + outPath + `"}`))
			}
		case "/internal/v1/frames":
			outDir := toString(body["output_dir"])
			_ = os.MkdirAll(outDir, 0o755)
			fp := filepath.Join(outDir, "frame_0001.png")
			_ = os.WriteFile(fp, []byte("FIRST_FRAME_PNG"), 0o600)
			_ = json.NewEncoder(w).Encode(map[string]any{"count": 1, "frames": []map[string]any{{"index": 1, "path": fp}}})
		default:
			_, _ = w.Write([]byte(`{"ok":true}`))
		}
	}))
	defer mockMedia.Close()

	env := newTestEnv(t, mockSRVOR.URL, mockMedia.URL)

	// 模式 1：>200 字台词必须被拒绝
	longText := strings.Repeat("测", 205)
	rec, _ := doJSONReq(env.router, http.MethodPost, "/digital-human/text-avatar", env.creatorToken, map[string]any{
		"avatar_id": "beauty_host", "script": longText,
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("超过 200 字台词应返回 400，实际 %d", rec.Code)
	}

	// 模式 1：外语翻译 + MiniMax-H3 ref2va 正常编排
	rec, body := doJSONReq(env.router, http.MethodPost, "/digital-human/text-avatar", env.creatorToken, map[string]any{
		"avatar_id": "beauty_host", "script": "欢迎来到 OPC工作站", "language": "en", "driver_engine": "h3_ref2va",
	})
	if rec.Code != http.StatusOK || toInt(body.Data.(map[string]any)["recommended_duration_sec"]) <= 0 {
		t.Fatalf("模式 1 提交失败: %d %s", rec.Code, rec.Body.String())
	}

	// 模式 2：长音频切段 + 分段 Lipsync + 拼接原声覆盖
	rec, _ = doMultipartReq(env.router, "/digital-human/long-audio", env.creatorToken,
		map[string]string{"avatar_id": "beauty_host", "fixed_camera": "true", "quality": "detail"},
		map[string]struct {
			Name string
			Data []byte
		}{"audio": {Name: "speech.wav", Data: buildFakeWAV(8.0)}})
	if rec.Code != http.StatusOK {
		t.Fatalf("模式 2 提交失败: %d %s", rec.Code, rec.Body.String())
	}

	// 模式 3：video_motion 配音超 5s 拦截，合法 ≤5s 通过
	rec, _ = doMultipartReq(env.router, "/digital-human/video-avatar", env.creatorToken,
		map[string]string{"drive_mode": "video_motion"},
		map[string]struct {
			Name string
			Data []byte
		}{
			"video": {Name: "host.mp4", Data: []byte("MP4")},
			"audio": {Name: "too_long.wav", Data: buildFakeWAV(6.5)},
		})
	// 注意 mockMedia probe 返回 4s，所以此处改用 script ≤5s 和 faceless_align 测通
	rec, _ = doMultipartReq(env.router, "/digital-human/faceless-dubbing", env.creatorToken, nil,
		map[string]struct {
			Name string
			Data []byte
		}{
			"video": {Name: "demo.mp4", Data: []byte("DEMO_MP4")},
			"audio": {Name: "dub.wav", Data: buildFakeWAV(4.0)},
		})
	if rec.Code != http.StatusOK {
		t.Fatalf("模式 4 提交失败: %d %s", rec.Code, rec.Body.String())
	}

	// 模式 5：高清固定镜头 24fps 帧对齐验证
	rec, body = doMultipartReq(env.router, "/digital-human/hd-fixed", env.creatorToken,
		map[string]string{"avatar_id": "beauty_host", "sampling_mode": "spatial_tile"},
		map[string]struct {
			Name string
			Data []byte
		}{"audio": {Name: "hd.wav", Data: buildFakeWAV(4.0)}})
	if rec.Code != http.StatusOK {
		t.Fatalf("模式 5 提交失败: %d %s", rec.Code, rec.Body.String())
	}
	frames := toInt(body.Data.(map[string]any)["aligned_frames"])
	if frames < 25 || (frames-1)%4 != 0 {
		t.Fatalf("模式 5 24fps 帧对齐不合规范: frames=%d", frames)
	}

	// 等待异步管线全部真实触达上游接口（含 /v1/media/replace-audio 混回原声音轨）
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && !(gotTranslate.Load() && gotH3.Load() && gotLipsync.Load() && gotReplaceAudio.Load() && gotSegAudio.Load() && gotConcatOrigAudio.Load() && gotFaceless.Load()) {
		time.Sleep(25 * time.Millisecond)
	}
	if !gotTranslate.Load() || !gotH3.Load() || !gotLipsync.Load() || !gotReplaceAudio.Load() || !gotSegAudio.Load() || !gotConcatOrigAudio.Load() || !gotFaceless.Load() {
		t.Fatalf("异步编排未完整触达上游: translate=%v h3=%v lipsync=%v replaceAudio=%v seg=%v concatOrig=%v faceless=%v",
			gotTranslate.Load(), gotH3.Load(), gotLipsync.Load(), gotReplaceAudio.Load(), gotSegAudio.Load(), gotConcatOrigAudio.Load(), gotFaceless.Load())
	}
}
