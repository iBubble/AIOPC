package handlers_avatar_audio

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestDigitalHumanEdgeGuardsAndSecondEngineBranches(t *testing.T) {
	var gotDittoStaticBase, gotDittoFullHead, gotExtractFrames, gotLipsyncCount, gotReplaceAudioCount atomic.Int32

	mockSRVOR := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/voices":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"voices":[{"id":"vc_edge","name":"边缘测试音色"}]}`))
		case "/v1/voices/tts-clone":
			w.Header().Set("Content-Type", "audio/wav")
			_, _ = w.Write(buildFakeWAV(3.5))
		case "/v1/avatar/generate":
			_ = r.ParseMultipartForm(16 << 20)
			if r.FormValue("engine") == livingEngineDittoFullHead {
				gotDittoFullHead.Add(1)
			}
			w.Header().Set("Content-Type", "video/mp4")
			w.Header().Set("X-Avatar-Engine", livingEngineDittoFullHead)
			_, _ = w.Write([]byte("DITTO_FULLHEAD_EDGE_MP4"))
		case "/v1/process":
			gotLipsyncCount.Add(1)
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("DITTO_EDGE_MP4"))
		case "/v1/media/replace-audio":
			gotReplaceAudioCount.Add(1)
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("DITTO_EDGE_MUXED_MP4"))
		case "/v1/videos/sync":
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("H3_EDGE_MP4"))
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
			// 针对过长/过短音频使用真实 WAV 头时长，对视频默认 6s
			if dur := parseWAVDurationFile(inPath); dur > 0 {
				_ = json.NewEncoder(w).Encode(map[string]any{"duration_sec": dur, "has_audio": true})
				return
			}
			_, _ = w.Write([]byte(`{"duration_sec":6.0,"width":720,"height":1280,"fps":24,"has_video":true,"has_audio":true}`))
		case "/internal/v1/template/render":
			gotDittoStaticBase.Add(1)
			outPath := toString(body["output_path"])
			_ = os.WriteFile(outPath, []byte("STATIC_BASE_MP4"), 0o600)
			_, _ = w.Write([]byte(`{"output_path":"` + outPath + `"}`))
		case "/internal/v1/frames":
			gotExtractFrames.Add(1)
			outDir := toString(body["output_dir"])
			_ = os.MkdirAll(outDir, 0o755)
			fp := filepath.Join(outDir, "frame_0001.png")
			_ = os.WriteFile(fp, []byte("FIRST_FRAME_PNG"), 0o600)
			_ = json.NewEncoder(w).Encode(map[string]any{"count": 1, "frames": []map[string]any{{"index": 1, "path": fp}}})
		case "/internal/v1/audio/segment":
			outDir := toString(body["output_dir"])
			_ = os.MkdirAll(outDir, 0o755)
			seg1 := filepath.Join(outDir, "seg_0001.wav")
			_ = os.WriteFile(seg1, buildFakeWAV(3.5), 0o600)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"count": 1, "segments": []map[string]any{{"index": 1, "path": seg1, "start_sec": 0.0, "end_sec": 3.5, "duration_sec": 3.5}},
			})
		case "/internal/v1/video/concat":
			outPath := toString(body["output_path"])
			_ = os.WriteFile(outPath, []byte("CONCAT_EDGE_MP4"), 0o600)
			_, _ = w.Write([]byte(`{"output_path":"` + outPath + `"}`))
		default:
			_, _ = w.Write([]byte(`{"ok":true}`))
		}
	}))
	defer mockMedia.Close()

	env := newTestEnv(t, mockSRVOR.URL, mockMedia.URL)

	// 1. 模式 1 ditto_liveportrait 分支：静态图渲染基础底片 + Ditto LivePortrait 精准口型
	rec, _ := doJSONReq(env.router, http.MethodPost, "/digital-human/text-avatar", env.creatorToken, map[string]any{
		"avatar_id": "beauty_host", "script": "测试精准口型引擎", "driver_engine": "ditto_liveportrait",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("ditto_liveportrait 模式提交失败: %d %s", rec.Code, rec.Body.String())
	}

	// 2. 模式 3 video_motion：配音 6.5s (>5s) 必须被严格拦截
	rec, body := doMultipartReq(env.router, "/digital-human/video-avatar", env.creatorToken,
		map[string]string{"drive_mode": "video_motion"},
		map[string]struct {
			Name string
			Data []byte
		}{
			"video": {Name: "host.mp4", Data: []byte("MP4")},
			"audio": {Name: "too_long.wav", Data: buildFakeWAV(6.5)},
		})
	if rec.Code != http.StatusBadRequest || body.Code != 40001 {
		t.Fatalf("video_motion 超 5s 配音应被 40001 拦截，实际: %d %+v", rec.Code, body)
	}

	// 3. 模式 3 first_frame_segmented：支持 >5s 长音频，自动抽取首帧并复用模式 2 分段管线
	rec, _ = doMultipartReq(env.router, "/digital-human/video-avatar", env.creatorToken,
		map[string]string{"drive_mode": "first_frame_segmented"},
		map[string]struct {
			Name string
			Data []byte
		}{
			"video": {Name: "host.mp4", Data: []byte("MP4")},
			"audio": {Name: "long_ok.wav", Data: buildFakeWAV(7.5)},
		})
	if rec.Code != http.StatusOK {
		t.Fatalf("first_frame_segmented 提交失败: %d %s", rec.Code, rec.Body.String())
	}

	// 4. 模式 5 高清固定镜头：音频 <3s（2.0s）必须被拦截
	rec, _ = doMultipartReq(env.router, "/digital-human/hd-fixed", env.creatorToken,
		map[string]string{"avatar_id": "beauty_host"},
		map[string]struct {
			Name string
			Data []byte
		}{"audio": {Name: "short.wav", Data: buildFakeWAV(2.0)}})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("模式 5 短于 3s 音频应被拒绝，实际 %d", rec.Code)
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && (gotDittoStaticBase.Load() < 1 || gotDittoFullHead.Load() < 1 || gotExtractFrames.Load() < 1 || gotLipsyncCount.Load() < 1 || gotReplaceAudioCount.Load() < 1) {
		time.Sleep(25 * time.Millisecond)
	}
	if gotDittoStaticBase.Load() < 1 || gotDittoFullHead.Load() < 1 || gotExtractFrames.Load() < 1 || gotLipsyncCount.Load() < 1 || gotReplaceAudioCount.Load() < 1 {
		t.Fatalf("双分支异步未全部命中: staticBase=%d dittoFullHead=%d frames=%d lipsync=%d replaceAudio=%d",
			gotDittoStaticBase.Load(), gotDittoFullHead.Load(), gotExtractFrames.Load(), gotLipsyncCount.Load(), gotReplaceAudioCount.Load())
	}
}
