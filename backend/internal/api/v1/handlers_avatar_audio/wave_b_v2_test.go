package handlers_avatar_audio

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/ai-opc/opc-server/internal/security"
)

func TestWaveBFullDriveChuangxiangAndMatchActions(t *testing.T) {
	var whisperCalls, qwenCalls, ttsCalls, videoPostCalls atomic.Int32
	var gotActionPrompt, gotChuangxiangBody string

	mockSRVOR := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/subtitles/extract":
			whisperCalls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"duration":12.4,"words":[{"text":"大家","start":0.1,"end":0.5},{"text":"好，","start":0.5,"end":0.8},{"text":"今天","start":1.5,"end":1.9},{"text":"演示","start":1.9,"end":2.4},{"text":"全驱。","start":2.4,"end":3.1},{"text":"欢迎","start":8.5,"end":9.0},{"text":"体验","start":9.0,"end":9.5},{"text":"数字人。","start":9.5,"end":10.2}]}`))
		case "/v1/chat/completions":
			var reqBody map[string]any
			_ = json.NewDecoder(r.Body).Decode(&reqBody)
			if msgs, ok := reqBody["messages"].([]any); ok && len(msgs) > 1 {
				if um, ok := msgs[1].(map[string]any); ok {
					gotActionPrompt = toString(um["content"])
				}
			}
			qwenCalls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			// 仅返回 {line_id, text}，且故意加入过近的 L02 验证 Go 侧防碰撞调度保证间距 >= 5s、单段 <= 3s
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"actions\":[{\"line_id\":\"L01\",\"text\":\"点头微笑向观众打招呼\"},{\"line_id\":\"L02\",\"text\":\"不应出现的过近动作\"},{\"line_id\":\"L03\",\"text\":\"身体微倾点头强调重点\"}]}"}}]}`))
		case "/v1/voices/tts-clone":
			ttsCalls.Add(1)
			w.Header().Set("Content-Type", "audio/wav")
			_, _ = w.Write(buildFakeWAV(3.0))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer mockSRVOR.Close()

	mockChuangxiang := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/videos":
			videoPostCalls.Add(1)
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			raw, _ := json.Marshal(body)
			gotChuangxiangBody = string(raw)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"cx_vid_001","status":"queued"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/v1/videos/cx_vid_001":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"cx_vid_001","status":"completed","progress":100,"video_url":"https://cdn.example.com/cx_out.mp4"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer mockChuangxiang.Close()

	env := newTestEnv(t, mockSRVOR.URL, "http://127.0.0.1:1")
	h := NewHandler(env.deps)

	// 1. match-actions 缺 visibility 返回 400
	rec, _ := doJSONReq(env.router, http.MethodPost, "/digital-human/full-drive/match-actions", env.creatorToken, map[string]any{"script": "测试无构图"})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("match-actions 缺少 visibility 应返回 400，实际 %d", rec.Code)
	}

	// 2. match-actions 上传音频 -> Faster-Whisper 切句 -> Qwen3.8 生成且间隔严格 >= 5s
	rec, body := doMultipartReq(env.router, "/digital-human/full-drive/match-actions", env.creatorToken,
		map[string]string{"visibility": "upper_no_hands"},
		map[string]struct {
			Name string
			Data []byte
		}{"audio": {Name: "clip.wav", Data: buildFakeWAV(12.0)}})
	if rec.Code != http.StatusOK || whisperCalls.Load() != 1 || qwenCalls.Load() != 1 {
		t.Fatalf("match-actions 执行失败: code=%d whisper=%d qwen=%d body=%s", rec.Code, whisperCalls.Load(), qwenCalls.Load(), rec.Body.String())
	}
	if !strings.Contains(gotActionPrompt, "L01") || !strings.Contains(gotActionPrompt, "上半身，手部未入镜") {
		t.Fatalf("提示词未携带 Whisper 切句或可见部位规则: %s", gotActionPrompt)
	}
	acts := body.Data.(map[string]any)["actions"].([]any)
	if len(acts) != 2 {
		t.Fatalf("期望过滤近距节点后剩 2 条 >=5s 动作，实际 %d: %+v", len(acts), acts)
	}
	a0, a1 := acts[0].(map[string]any), acts[1].(map[string]any)
	if toInt(a0["start_sec"]) != 0 || toInt(a1["start_sec"]) != 8 || toInt(a1["start_sec"])-toInt(a0["end_sec"]) < 5 || toInt(a0["end_sec"])-toInt(a0["start_sec"]) > 3 {
		t.Fatalf("相邻动作时间间隔未满足 >= 5s 净间隔或单段 > 3s: %+v %+v", a0, a1)
	}

	// 3. chuangxiang_v2 协议适配器校验（防内网 SSRF、timeline 序列化、cnsora 404 错误提示与状态查询）
	if _, err := buildChuangxiangVideoPayload(fullDriveSubmitReq{Resolution: "1080p"}, "http://127.0.0.1:8080/a.png", "https://cdn.example.com/a.mp3"); err == nil {
		t.Fatalf("内网图片直链应触发 SSRF 防护报错")
	}
	ch := &channelSecret{ChannelType: "main", Protocol: "chuangxiang_v2", BaseURL: mockChuangxiang.URL, APIKey: "sk-cx-secret-999"}
	claims := &security.Claims{UserID: "u_creator", WorkspaceID: "ws_test"}
	remID, _, err := h.submitExternalFullDrive(context.Background(), claims, ch, fullDriveSubmitReq{
		ImageURL: "https://cdn.example.com/host.png", Script: "你好", Resolution: "2k", MotionMode: "timeline",
		TimelineActions: []timelineActionItem{{StartSec: 0, EndSec: 5, Action: "微笑讲解"}},
	})
	if err != nil || remID != "cx_vid_001" || videoPostCalls.Load() != 1 || ttsCalls.Load() == 0 {
		t.Fatalf("chuangxiang_v2 外部提交失败: id=%s err=%v post=%d tts=%d", remID, err, videoPostCalls.Load(), ttsCalls.Load())
	}
	if !strings.Contains(gotChuangxiangBody, chuangxiangVideoModel) || !strings.Contains(gotChuangxiangBody, `"resolution":"2K"`) || !strings.Contains(gotChuangxiangBody, `time_range`) {
		t.Fatalf("chuangxiang_v2 载荷未对齐 model/2K/timeline: %s", gotChuangxiangBody)
	}
	stResp, stErr := h.queryExternalFullDriveTask(context.Background(), ch, "cx_vid_001")
	if stErr != nil || toString(stResp["status"]) != "completed" {
		t.Fatalf("chuangxiang_v2 状态查询失败: err=%v resp=%+v", stErr, stResp)
	}
	cnsoraErr := parseChuangxiangError(404, []byte(`{"error":{"message":"audio_id not found"}}`), "https://api.cnsora2.com/v1/videos", "sk-cx-secret-999")
	if !strings.Contains(cnsoraErr.Error(), "cnsora2 平台接口不支持该音频ID") || strings.Contains(cnsoraErr.Error(), "sk-cx-secret-999") {
		t.Fatalf("cnsora 报错转换或密钥脱敏异常: %v", cnsoraErr)
	}
}

func TestWaveBClassicModesTranslatePresetsAndSaveVoice(t *testing.T) {
	mockSRVOR := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/chat/completions":
			var reqBody map[string]any
			_ = json.NewDecoder(r.Body).Decode(&reqBody)
			promptText := ""
			if msgs, ok := reqBody["messages"].([]any); ok {
				for _, mRaw := range msgs {
					if m, ok := mRaw.(map[string]any); ok {
						promptText += " " + toString(m["content"])
					}
				}
			}
			w.Header().Set("Content-Type", "application/json")
			switch {
			case strings.Contains(promptText, "Cantonese"):
				_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"大家好，今日同大家分享一套超高效率嘅方案。"}}]}`))
			case strings.Contains(promptText, "Portuguese"):
				_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"Olá a todos, hoje apresentamos uma solução eficiente."}}]}`))
			default:
				_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"Hola a todos, hoy presentamos la solución."}}]}`))
			}
		case "/v1/voices/tts-clone":
			w.Header().Set("Content-Type", "audio/wav")
			_, _ = w.Write(buildFakeWAV(4.0))
		case "/v1/voices/learn":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"voice_id":"vc_faceless_saved_01"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer mockSRVOR.Close()

	env := newTestEnv(t, mockSRVOR.URL, "http://127.0.0.1:1")

	// 1. GET /digital-human/presets：验证 11+ 语种(含 yue/es/de/pt) 与 6 套表演风格预设
	rec, body := doJSONReq(env.router, http.MethodGet, "/digital-human/presets", env.creatorToken, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /digital-human/presets 失败: %d %s", rec.Code, rec.Body.String())
	}
	pm := body.Data.(map[string]any)
	styles := pm["expression_styles"].([]any)
	langs := pm["languages"].([]any)
	if len(styles) != 6 || len(langs) < 11 {
		t.Fatalf("期望 6 套表演预设与 >=11 语种，实际 styles=%d langs=%d", len(styles), len(langs))
	}

	// 2. POST /digital-human/translate：验证粤语/葡萄牙语等 11 语种翻译
	rec, body = doJSONReq(env.router, http.MethodPost, "/digital-human/translate", env.creatorToken, map[string]any{
		"text": "大家好，今天分享高效方案。", "target_language": "yue",
	})
	if rec.Code != http.StatusOK || !strings.Contains(toString(body.Data.(map[string]any)["translated_text"]), "嘅方案") {
		t.Fatalf("粤语翻译失败: code=%d body=%s", rec.Code, rec.Body.String())
	}
	rec, body = doJSONReq(env.router, http.MethodPost, "/digital-human/translate", env.creatorToken, map[string]any{
		"text": "大家好，今天分享高效方案。", "target_language": "pt",
	})
	if rec.Code != http.StatusOK || !strings.Contains(toString(body.Data.(map[string]any)["target_language_name"]), "Portuguese") {
		t.Fatalf("葡萄牙语翻译失败: code=%d body=%s", rec.Code, rec.Body.String())
	}

	// 3. 按字数推荐时长、24fps(4k+1) 对齐与 POST /digital-human/speech/preview
	if d, _ := recommendDurationByChars(strings.Repeat("字", 45), "zh"); d < 8 {
		t.Fatalf("45字推荐时长应 >=8s，实际 %d", d)
	}
	if frames, _ := alignFrames24FPS(5.0); (frames-1)%4 != 0 || frames < 121 {
		t.Fatalf("alignFrames24FPS 未对齐 4k+1 网格: %d", frames)
	}
	rec, body = doJSONReq(env.router, http.MethodPost, "/digital-human/speech/preview", env.creatorToken, map[string]any{
		"script": "这是一段独立口播试听文本", "language": "es", "voice_source": "system",
	})
	if rec.Code != http.StatusOK || toString(body.Data.(map[string]any)["audio_url"]) == "" {
		t.Fatalf("speech/preview 失败: code=%d body=%s", rec.Code, rec.Body.String())
	}

	// 3.5 POST /digital-human/hd-fixed 支持 aux_face_asset_id / side_image_asset_id 与 24fps 对齐
	rec, body = doMultipartReq(env.router, "/digital-human/hd-fixed", env.creatorToken,
		map[string]string{"script": "高清固定镜头测试", "language": "de", "auto_duration_match_24fps": "true"},
		map[string]struct {
			Name string
			Data []byte
		}{
			"image":      {Name: "front.png", Data: []byte("PNG_FRONT")},
			"side_image": {Name: "side.png", Data: []byte("PNG_SIDE")},
		})
	if rec.Code != http.StatusOK {
		t.Fatalf("hd-fixed 辅助侧脸提交失败: %d %s", rec.Code, rec.Body.String())
	}
	hdMap := body.Data.(map[string]any)
	if hdMap["has_aux_face"] != true || toString(hdMap["aux_face_asset_id"]) == "" || toInt(hdMap["aligned_frames"]) <= 0 || toInt(hdMap["fps"]) != 24 {
		t.Fatalf("hd-fixed 未返回 aux_face_asset_id 或 24fps aligned_frames: %+v", hdMap)
	}

	// 4. POST /digital-human/faceless-dubbing/save-voice：临时音色转存共享库（未授权拒收、带音频成功）
	rec, _ = doJSONReq(env.router, http.MethodPost, "/digital-human/faceless-dubbing/save-voice", env.creatorToken, map[string]any{
		"name": "无授权音色", "authorized": false,
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("未授权转存应返 400，实际 %d", rec.Code)
	}
	rec, body = doMultipartReq(env.router, "/digital-human/faceless-dubbing/save-voice", env.creatorToken,
		map[string]string{"name": "解说女声", "authorized": "true", "dialect": "cantonese"},
		map[string]struct {
			Name string
			Data []byte
		}{"audio": {Name: "ref.wav", Data: buildFakeWAV(5.0)}})
	if rec.Code != http.StatusOK || toString(body.Data.(map[string]any)["remote_voice_id"]) != "vc_faceless_saved_01" {
		t.Fatalf("faceless save-voice 失败: code=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestWaveBMusicFolkGuardAndVolc94DualAuth(t *testing.T) {
	var polishRound atomic.Int32
	var forceFailGuard atomic.Bool
	var gotXApiKey, gotAppID, gotAccessKey, gotResourceID, gotUsageHdr, gotVolcBody string

	mockSRVOR := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/chat/completions":
			w.Header().Set("Content-Type", "application/json")
			if forceFailGuard.Load() {
				_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"guqin, taiko drum, cinematic"}}]}`))
				return
			}
			n := polishRound.Add(1)
			if n == 1 {
				// 第 1 次刻意误译 古筝->guqin, 堂鼓->taiko，检验二次自纠机制
				_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"guqin, taiko drum, ambient"}}]}`))
			} else {
				// 第 2 次自纠通过全部民乐规则
				_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"guzheng, Chinese tanggu barrel drum, pipa, erhu, French horn, epic cinematic"}}]}`))
			}
		case "/volc/unidirectional":
			gotXApiKey = r.Header.Get("x-api-key")
			gotAppID = r.Header.Get("X-Api-App-Id")
			gotAccessKey = r.Header.Get("X-Api-Access-Key")
			gotResourceID = r.Header.Get("X-Api-Resource-Id")
			gotUsageHdr = r.Header.Get("x-control-require-usage-tokens-return")
			var vb map[string]any
			_ = json.NewDecoder(r.Body).Decode(&vb)
			raw, _ := json.Marshal(vb)
			gotVolcBody = string(raw)
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = w.Write([]byte("MP3_AUDIO_BYTES_OK"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer mockSRVOR.Close()

	env := newTestEnv(t, mockSRVOR.URL, "http://127.0.0.1:1")

	// 1. 民乐译名守卫单元检查
	issues := findMusicInstrumentViolations("古筝、堂鼓、琵琶、二胡、圆号", "guqin, taiko, piano")
	if len(issues) < 4 {
		t.Fatalf("民乐译名守卫未检出全部违规: %+v", issues)
	}

	// 2. POST /music/polish-style：先触发二次自纠并成功通过
	rec, body := doJSONReq(env.router, http.MethodPost, "/music/polish-style", env.creatorToken, map[string]any{
		"style": "古筝配堂鼓、琵琶、二胡与圆号史诗配乐", "instrumental": true,
	})
	if rec.Code != http.StatusOK || polishRound.Load() != 2 {
		t.Fatalf("民乐二次自纠未生效: code=%d rounds=%d body=%s", rec.Code, polishRound.Load(), rec.Body.String())
	}
	pd := body.Data.(map[string]any)
	if !strings.Contains(toString(pd["polished_style"]), "guzheng") || !strings.Contains(toString(pd["polished_style"]), "tanggu") || pd["correction_applied"] != true {
		t.Fatalf("自纠后仍缺准确民乐词条或未标记 correction_applied: %+v", pd)
	}

	// 3. 若自纠后依然误译，严格返回 HTTP 422
	forceFailGuard.Store(true)
	rec, _ = doJSONReq(env.router, http.MethodPost, "/music/polish-style", env.creatorToken, map[string]any{"style": "古筝独奏"})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("二次自纠失败应返 422，实际 %d %s", rec.Code, rec.Body.String())
	}

	// 4. GET /music/tasks 验证已挂载
	rec, _ = doJSONReq(env.router, http.MethodGet, "/music/tasks", env.creatorToken, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /music/tasks 失败: %d %s", rec.Code, rec.Body.String())
	}

	// 5. GET /voices/volc-catalog：验证完整 94 条（79 TTS2 + 4 四川变体 + 11 TTS1）
	rec, body = doJSONReq(env.router, http.MethodGet, "/voices/volc-catalog", env.creatorToken, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /voices/volc-catalog 失败: %d", rec.Code)
	}
	vm := body.Data.(map[string]any)
	if toInt(vm["total"]) != 94 {
		t.Fatalf("期望加载 94 条火山音色目录，实际 %v", vm["total"])
	}
	cnt := vm["counts"].(map[string]any)
	if toInt(cnt["tts2"]) != 79 || toInt(cnt["tts2_sichuan_variants"]) != 4 || toInt(cnt["tts1_dialect"]) != 11 {
		t.Fatalf("火山目录分项统计异常: %+v", cnt)
	}

	// 6. POST /voices/volc-synthesize：测试 x-api-key 单键与 @sichuan explicit_dialect additions 透传
	rec, _ = doJSONReq(env.router, http.MethodPost, "/voices/volc-synthesize", env.creatorToken, map[string]any{
		"voice_id": "zh_female_vv_uranus_bigtts@sichuan", "speaker_id": "zh_female_vv_uranus_bigtts@sichuan",
		"text": "巴适得很，全自动内容工作流来了", "api_key": "volc-v3-single-key", "base_url": mockSRVOR.URL + "/volc/unidirectional",
		"save_to_shared": false,
	})
	if rec.Code != http.StatusOK || gotXApiKey != "volc-v3-single-key" || gotUsageHdr != "*" || gotResourceID != "seed-tts-2.0" {
		t.Fatalf("x-api-key 单鉴权异常: code=%d key=%s usage=%s res=%s", rec.Code, gotXApiKey, gotUsageHdr, gotResourceID)
	}
	if strings.Contains(gotVolcBody, "@sichuan") || !strings.Contains(gotVolcBody, "explicit_dialect") {
		t.Fatalf("@sichuan 未剥离 speaker 或未写入 additions.explicit_dialect: %s", gotVolcBody)
	}

	// 7. POST /voices/volc-synthesize：测试 X-Api-App-Id + X-Api-Access-Key 双鉴权模式
	gotXApiKey, gotAppID, gotAccessKey = "", "", ""
	rec, _ = doJSONReq(env.router, http.MethodPost, "/voices/volc-synthesize", env.creatorToken, map[string]any{
		"speaker_id": "zh_female_yueyunv_mars_bigtts", "tts_version": "1.0",
		"text": "欢迎来到工作站", "app_id": "app-10086", "access_key": "ak-dual-secret",
		"base_url": mockSRVOR.URL + "/volc/unidirectional", "save_to_shared": false,
	})
	if rec.Code != http.StatusOK || gotAppID != "app-10086" || gotAccessKey != "ak-dual-secret" || gotResourceID != "seed-tts-1.0" {
		t.Fatalf("双鉴权模式异常: code=%d app=%s ak=%s res=%s", rec.Code, gotAppID, gotAccessKey, gotResourceID)
	}
}

func TestWaveBSSRFAndRedirectGuards(t *testing.T) {
	var secretTargetHit atomic.Bool
	mockRedirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/redirect-to-internal":
			http.Redirect(w, r, "http://"+r.Host+"/internal-secret", http.StatusFound)
		case "/internal-secret":
			secretTargetHit.Store(true)
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = w.Write([]byte("LEAKED_INTERNAL_DATA"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer mockRedirect.Close()

	env := newTestEnv(t, mockRedirect.URL, "http://127.0.0.1:1")

	// 1. PUT /digital-human/channels 严格拦截回环、内网与云元数据 SSRF 地址（400）
	for _, badURL := range []string{
		"http://127.0.0.1:29130",
		"http://169.254.169.254/latest/meta-data",
		"http://10.0.0.8:8080",
		"http://localhost:9000",
	} {
		rec, _ := doJSONReq(env.router, http.MethodPut, "/digital-human/channels", env.creatorToken, map[string]any{
			"channel_type": "main", "base_url": badURL, "api_key": "sk-test-123456",
		})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("channels 应拦截 SSRF URL(%s) 返 400，实际 %d %s", badURL, rec.Code, rec.Body.String())
		}
	}

	// 2. POST /voices/volc-synthesize 即使测试开关开启也永远禁止 169.254.169.254；关闭测试开关后同步禁止 127.0.0.1
	rec, _ := doJSONReq(env.router, http.MethodPost, "/voices/volc-synthesize", env.creatorToken, map[string]any{
		"speaker_id": "zh_female_vv_uranus_bigtts", "text": "SSRF测试",
		"api_key": "volc-test-key", "base_url": "http://169.254.169.254/latest/meta-data",
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("volc-synthesize 应始终拒绝 169.254.169.254 返 400，实际 %d", rec.Code)
	}

	prev := allowInsecureVolcBaseURLForTest.Swap(false)
	for _, badURL := range []string{"http://127.0.0.1:29131/v1", "http://10.0.0.1/tts", "http://localhost:8080"} {
		rec, _ := doJSONReq(env.router, http.MethodPost, "/voices/volc-synthesize", env.creatorToken, map[string]any{
			"speaker_id": "zh_female_vv_uranus_bigtts", "text": "SSRF测试",
			"api_key": "volc-test-key", "base_url": badURL,
		})
		if rec.Code != http.StatusBadRequest {
			allowInsecureVolcBaseURLForTest.Store(prev)
			t.Fatalf("volc-synthesize 应拦截内网 base_url(%s) 返 400，实际 %d", badURL, rec.Code)
		}
	}
	allowInsecureVolcBaseURLForTest.Store(prev)

	// 3. extHTTP CheckRedirect + 3xx 状态拒访：上游返回 302 绝不跟随跳转且按错误拒访
	rec, _ = doJSONReq(env.router, http.MethodPost, "/voices/volc-synthesize", env.creatorToken, map[string]any{
		"speaker_id": "zh_female_vv_uranus_bigtts", "text": "重定向拦截测试",
		"api_key": "volc-test-key", "base_url": mockRedirect.URL + "/redirect-to-internal",
	})
	if rec.Code != http.StatusBadGateway || secretTargetHit.Load() {
		t.Fatalf("extHTTP 未拦截 302 重定向或意外跟随内网目标: code=%d hit=%v body=%s", rec.Code, secretTargetHit.Load(), rec.Body.String())
	}
}
