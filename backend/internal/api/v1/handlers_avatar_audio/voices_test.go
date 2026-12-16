package handlers_avatar_audio

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestVoicesLabAndGlobalF1STT(t *testing.T) {
	var gotTTSFormCT, gotDialect, gotSTTPath string
	var gotZeroShot, gotConvert, gotSeparate, gotLearn, gotDelete bool

	mockSRVOR := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v1/voices" && r.Method == http.MethodGet:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"voices":[{"id":"vc_sys_01","name":"沉稳男声","duration_s":6.2,"pitch_label":"低音"}]}`))
		case r.URL.Path == "/v1/voices/learn":
			gotLearn = true
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"voice":{"id":"vc_learned_99","name":"自定义女声","duration_s":6.0,"embedding_dim":192}}`))
		case strings.HasPrefix(r.URL.Path, "/v1/voices/") && r.Method == http.MethodDelete:
			gotDelete = true
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"deleted":true}`))
		case r.URL.Path == "/v1/dialects":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"cosyvoice_online":true,"dialects":[{"id":"standard","name":"普通话"},{"id":"sichuan","name":"四川话"}]}`))
		case r.URL.Path == "/v1/voices/tts-clone":
			gotTTSFormCT = r.Header.Get("Content-Type")
			_ = r.ParseForm()
			gotDialect = r.FormValue("tts_dialect")
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = w.Write([]byte("FAKE_MP3_BYTES"))
		case r.URL.Path == "/v1/tts-dialect":
			gotZeroShot = true
			w.Header().Set("Content-Type", "audio/wav")
			_, _ = w.Write(buildFakeWAV(2.0))
		case r.URL.Path == "/v1/voices/convert":
			gotConvert = true
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = w.Write([]byte("CONVERTED_MP3"))
		case r.URL.Path == "/v1/voices/separate-vocals":
			gotSeparate = true
			w.Header().Set("Content-Type", "audio/wav")
			_, _ = w.Write(buildFakeWAV(2.5))
		case r.URL.Path == "/v1/subtitles/extract":
			gotSTTPath = r.URL.Path
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"ok","duration_s":3.2,"elapsed_ms":145,"cues":[{"text":"欢迎来到"},{"text":"AI-OPC 创业谷"}]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer mockSRVOR.Close()

	env := newTestEnv(t, mockSRVOR.URL, "http://127.0.0.1:1")

	// 1. GET /voices 融合上游内置声纹
	rec, body := doJSONReq(env.router, http.MethodGet, "/voices", env.creatorToken, nil)
	if rec.Code != http.StatusOK || body.Code != 0 {
		t.Fatalf("GET /voices 失败: %d %s", rec.Code, rec.Body.String())
	}
	data := body.Data.(map[string]any)
	if toInt(data["builtin_count"]) != 1 || data["srvor_online"] != true {
		t.Fatalf("融合声纹数据异常: %+v", data)
	}

	// 2. POST /voices/clone 强制校验 authorized == true
	wav6s := buildFakeWAV(6.0)
	rec, body = doMultipartReq(env.router, "/voices/clone", env.creatorToken,
		map[string]string{"name": "未授权测试", "authorized": "false"},
		map[string]struct {
			Name string
			Data []byte
		}{"audio": {Name: "ref.wav", Data: wav6s}})
	if rec.Code != http.StatusBadRequest || body.Code != 40001 {
		t.Fatalf("未勾选授权应被 40001 拦截，实际: %d %+v", rec.Code, body)
	}

	// 3. POST /voices/clone 校验时长必须在 3-20s（2s 应被拦截）
	rec, body = doMultipartReq(env.router, "/voices/clone", env.creatorToken,
		map[string]string{"name": "过短音频", "authorized": "true"},
		map[string]struct {
			Name string
			Data []byte
		}{"audio": {Name: "short.wav", Data: buildFakeWAV(2.0)}})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("2s 音频应被拒绝，实际: %d %s", rec.Code, rec.Body.String())
	}

	// 4. POST /voices/clone 合法 6s + authorized=true 真实调 :29110/v1/voices/learn
	rec, body = doMultipartReq(env.router, "/voices/clone", env.creatorToken,
		map[string]string{"name": "主播A", "dialect": "sichuan", "authorized": "true"},
		map[string]struct {
			Name string
			Data []byte
		}{"audio": {Name: "ok.wav", Data: wav6s}})
	if rec.Code != http.StatusOK || !gotLearn {
		t.Fatalf("合法声音克隆失败: %d %s", rec.Code, rec.Body.String())
	}

	// 5. DELETE /voices/{id} 同步清理上游
	rec, _ = doJSONReq(env.router, http.MethodDelete, "/voices/vc_learned_99", env.creatorToken, nil)
	if rec.Code != http.StatusOK || !gotDelete {
		t.Fatalf("删除音色失败: %d %s", rec.Code, rec.Body.String())
	}

	// 6. GET /voices/dialects
	rec, _ = doJSONReq(env.router, http.MethodGet, "/voices/dialects", env.creatorToken, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /voices/dialects 失败: %d", rec.Code)
	}

	// 7. POST /voices/tts（x-www-form-urlencoded 与零样本双路）
	rec, _ = doJSONReq(env.router, http.MethodPost, "/voices/tts", env.creatorToken, map[string]any{
		"text": "你好四川", "voice_id": "vc_sys_01", "dialect": "sichuan",
	})
	if rec.Code != http.StatusOK || !strings.Contains(gotTTSFormCT, "x-www-form-urlencoded") || gotDialect != "sichuan" {
		t.Fatalf("TTSClone 调用异常: code=%d ct=%s dialect=%s", rec.Code, gotTTSFormCT, gotDialect)
	}
	rec, _ = doMultipartReq(env.router, "/voices/tts", env.creatorToken,
		map[string]string{"text": "零样本粤语测试", "dialect": "cantonese"},
		map[string]struct {
			Name string
			Data []byte
		}{"prompt_wav": {Name: "ref.wav", Data: wav6s}})
	if rec.Code != http.StatusOK || !gotZeroShot {
		t.Fatalf("零样本 CosyVoice3 调用失败: %d %s", rec.Code, rec.Body.String())
	}

	// 8. POST /voices/convert & /voices/separate
	rec, _ = doMultipartReq(env.router, "/voices/convert", env.creatorToken,
		map[string]string{"voice_id": "vc_sys_01", "separate_bgm": "true"},
		map[string]struct {
			Name string
			Data []byte
		}{"song": {Name: "song.mp3", Data: []byte("SONG_BYTES")}})
	if rec.Code != http.StatusOK || !gotConvert {
		t.Fatalf("变声失败: %d", rec.Code)
	}
	rec, _ = doMultipartReq(env.router, "/voices/separate", env.creatorToken, nil,
		map[string]struct {
			Name string
			Data []byte
		}{"song": {Name: "song.mp3", Data: []byte("SONG_BYTES")}})
	if rec.Code != http.StatusOK || !gotSeparate {
		t.Fatalf("人声分离失败: %d", rec.Code)
	}

	// 9. GET /voices/volc-catalog & POST /voices/volc-synthesize（未配 Key 提示与本地降级）
	rec, body = doJSONReq(env.router, http.MethodGet, "/voices/volc-catalog?tts_version=2.0&q=Vivi", env.creatorToken, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("volc-catalog 失败: %d", rec.Code)
	}
	raw, _ := json.Marshal(body.Data)
	if !strings.Contains(string(raw), "zh_female_vv_uranus_bigtts") {
		t.Fatalf("volc-catalog 检索结果不符: %s", string(raw))
	}
	rec, body = doJSONReq(env.router, http.MethodPost, "/voices/volc-synthesize", env.creatorToken, map[string]any{
		"speaker_id": "zh_female_vv_uranus_bigtts", "text": "豆包试听降级测试", "fallback_local": true,
	})
	if rec.Code != http.StatusOK || body.Data.(map[string]any)["engine"] != "srvor_local_fallback" {
		t.Fatalf("volc-synthesize 降级失败: %d %s", rec.Code, rec.Body.String())
	}

	// 10. POST /audio/stt（全局 F1 悬浮球录音上传）
	rec, body = doMultipartReq(env.router, "/audio/stt", env.creatorToken,
		map[string]string{"language": "zh"},
		map[string]struct {
			Name string
			Data []byte
		}{"file": {Name: "voice-input.webm", Data: []byte("WEBM_AUDIO")}})
	if rec.Code != http.StatusOK || gotSTTPath != "/v1/subtitles/extract" {
		t.Fatalf("POST /audio/stt 失败: %d %s", rec.Code, rec.Body.String())
	}
	if body.Data.(map[string]any)["text"] != "欢迎来到 AI-OPC 创业谷" {
		t.Fatalf("STT 识别文本不匹配: %+v", body.Data)
	}
}
