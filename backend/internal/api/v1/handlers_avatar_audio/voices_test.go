package handlers_avatar_audio

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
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
			_, _ = w.Write([]byte(`{"status":"ok","duration_s":3.2,"elapsed_ms":145,"cues":[{"text":"欢迎来到"},{"text":"OPC工作站"}]}`))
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
	if toInt(data["builtin_count"]) < 1 || data["srvor_online"] != true {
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
	if body.Data.(map[string]any)["text"] != "欢迎来到 OPC工作站" {
		t.Fatalf("STT 识别文本不匹配: %+v", body.Data)
	}
}

func TestClonedVoiceSignedSampleURLNoAuthAndPitchMeta(t *testing.T) {
	mockSRVOR := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/voices/learn":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"voice":{"id":"vc_female_238","name":"验收女声","duration_s":6.0,"pitch_label":"女声清亮(238Hz)","f0_median_hz":238.5,"embedding_dim":192}}`))
		case "/v1/voices":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"voices":[]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer mockSRVOR.Close()

	env := newTestEnv(t, mockSRVOR.URL, "http://127.0.0.1:1")
	// 挂载与线上 router.go 一致的免鉴权 HMAC 签名媒体路由，端到端验证浏览器 <audio> 无 Bearer 秒播
	env.router.Get("/media/s/{token}/{filename}", func(w http.ResponseWriter, r *http.Request) {
		absPath, err := env.deps.Storage.VerifySignedToken(chi.URLParam(r, "token"))
		if err != nil {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Header().Set("Accept-Ranges", "bytes")
		http.ServeFile(w, r, absPath)
	})

	wav6s := buildFakeWAV(6.0)
	rec, body := doMultipartReq(env.router, "/voices/clone", env.creatorToken,
		map[string]string{"name": "验收女声", "dialect": "standard", "authorized": "true"},
		map[string]struct {
			Name string
			Data []byte
		}{"audio": {Name: "female_ref.wav", Data: wav6s}})
	if rec.Code != http.StatusOK {
		t.Fatalf("克隆音色失败: %d %s", rec.Code, rec.Body.String())
	}
	dm := body.Data.(map[string]any)
	sampleURL := toString(dm["sample_url"])
	if !strings.HasPrefix(sampleURL, "/media/s/") {
		t.Fatalf("克隆音色 sample_url 应为免鉴权 /media/s/ 签名直链，实际: %q", sampleURL)
	}
	if toString(dm["pitch_label"]) != "女声清亮(238Hz)" || toFloat(dm["f0_median_hz"]) < 238.0 || toString(dm["description"]) != "声纹音域：女声清亮(238Hz)" {
		t.Fatalf("克隆音色音域字段或默认描述未补齐: %+v", dm)
	}

	// 不带 Authorization 头直连 sample_url（模拟浏览器 <audio src> 与直接下载），必须返 200 + audio/* + 完整音频
	noAuthReq := httptest.NewRequest(http.MethodGet, sampleURL, nil)
	noAuthRec := httptest.NewRecorder()
	env.router.ServeHTTP(noAuthRec, noAuthReq)
	if noAuthRec.Code != http.StatusOK || !strings.HasPrefix(noAuthRec.Header().Get("Content-Type"), "audio/") || !bytes.Equal(noAuthRec.Body.Bytes(), wav6s) {
		t.Fatalf("无鉴权访问克隆音色签名直链异常: code=%d ct=%q len=%d wantLen=%d",
			noAuthRec.Code, noAuthRec.Header().Get("Content-Type"), len(noAuthRec.Body.Bytes()), len(wav6s))
	}

	// 验证 Range 206 秒播支持
	rangeReq := httptest.NewRequest(http.MethodGet, sampleURL, nil)
	rangeReq.Header.Set("Range", "bytes=0-63")
	rangeRec := httptest.NewRecorder()
	env.router.ServeHTTP(rangeRec, rangeReq)
	if rangeRec.Code != http.StatusPartialContent || len(rangeRec.Body.Bytes()) != 64 {
		t.Fatalf("克隆音色签名直链 Range 206 异常: code=%d len=%d", rangeRec.Code, len(rangeRec.Body.Bytes()))
	}

	// 验证无本地文件时 buildVoiceSampleURL 回退 /api/v1/voices/{id}/sample，以及 enrichClonedVoicePitchAndDesc 兜底补齐
	h := NewHandler(env.deps)
	if fb := h.buildVoiceSampleURL("vp_missing_01", "assets/not_exist.wav"); fb != "/api/v1/voices/vp_missing_01/sample" {
		t.Fatalf("缺失文件回退路径异常: %q", fb)
	}
	entry := map[string]any{
		"id":   "vp_meta_only",
		"meta": map[string]any{"voice": map[string]any{"pitch_label": "男声低沉(108Hz)", "f0_median_hz": 108.2}},
	}
	enrichClonedVoicePitchAndDesc(entry)
	if toString(entry["pitch_label"]) != "男声低沉(108Hz)" || toFloat(entry["f0_median_hz"]) != 108.2 || toString(entry["description"]) != "声纹音域：男声低沉(108Hz)" {
		t.Fatalf("meta['voice'] 音域兜底补齐失败: %+v", entry)
	}
}
