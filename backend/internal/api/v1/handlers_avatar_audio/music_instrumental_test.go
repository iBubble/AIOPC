package handlers_avatar_audio

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ai-opc/opc-server/internal/sse"
)

// makeTestPCMWAV 构造合法的 16kHz 单声道 16-bit PCM WAV 用于测试 RMS dBFS 计算与声学质检。
func makeTestPCMWAV(sampleCount int, amplitude int16) []byte {
	dataSize := sampleCount * 2
	buf := make([]byte, 44+dataSize)
	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], uint32(36+dataSize))
	copy(buf[8:12], "WAVE")
	copy(buf[12:16], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:20], 16)
	binary.LittleEndian.PutUint16(buf[20:22], 1)     // PCM
	binary.LittleEndian.PutUint16(buf[22:24], 1)     // Mono
	binary.LittleEndian.PutUint32(buf[24:28], 16000) // SampleRate
	binary.LittleEndian.PutUint32(buf[28:32], 32000) // ByteRate
	binary.LittleEndian.PutUint16(buf[32:34], 2)     // BlockAlign
	binary.LittleEndian.PutUint16(buf[34:36], 16)    // BitsPerSample
	copy(buf[36:40], "data")
	binary.LittleEndian.PutUint32(buf[40:44], uint32(dataSize))
	for i := 0; i < sampleCount; i++ {
		val := amplitude
		if i%2 == 1 {
			val = -amplitude
		}
		binary.LittleEndian.PutUint16(buf[44+i*2:44+i*2+2], uint16(val))
	}
	return buf
}

func TestMusicInstrumentalSanitizeAndHelpers(t *testing.T) {
	raw := "新中式国风，**人声质感**：无（纯器乐）或 空灵女声，古筝、唢呐、长笛，female vocal, singing, choir, 95 BPM"
	got := sanitizeInstrumentalStyle(raw)
	for _, forbidden := range []string{"**", "人声", "女声", "男声", "vocal", "singing", "choir"} {
		if strings.Contains(strings.ToLower(got), strings.ToLower(forbidden)) {
			t.Fatalf("净化后仍残留禁止词 %q: %s", forbidden, got)
		}
	}
	for _, want := range []string{"新中式国风", "古筝", "唢呐", "长笛", "95 BPM"} {
		if !strings.Contains(got, want) {
			t.Fatalf("净化误删核心器乐标签 %q: %s", want, got)
		}
	}

	// 顿号混排项仅移除人声词，保留乐器
	mixed := sanitizeInstrumentalStyle("古筝、空灵女声、长笛")
	if mixed != "古筝、长笛" {
		t.Fatalf("顿号混排净化不合预期: got=%q", mixed)
	}

	// cot 合法值归一
	cotCases := map[string]string{
		"full": "full", "melody": "melody", "off": "off",
		"none": "off", "NONE": "off", "": "full", "invalid": "full",
	}
	for in, want := range cotCases {
		if c := normalizeMusicCoT(in); c != want {
			t.Fatalf("normalizeMusicCoT(%q) = %q, want %q", in, c, want)
		}
	}

	// 25Hz token 换算（duration*25 + 75，钳位 [450, 9000]）
	if tok := calcMusicMaxNewTokens(60); tok != 1575 {
		t.Fatalf("60s token 换算异常: %d", tok)
	}
	if tok := calcMusicMaxNewTokens(90); tok != 2325 {
		t.Fatalf("90s token 换算异常: %d", tok)
	}
	if tok := calcMusicMaxNewTokens(360); tok != 9000 {
		t.Fatalf("360s token 上限钳位异常: %d", tok)
	}
	if tok := calcMusicMaxNewTokens(10); tok != 450 {
		t.Fatalf("10s token 下限保护异常: %d", tok)
	}

	// WAV RMS dBFS 测算
	silentDB, ok := computeWAVRMSdBFS(makeTestPCMWAV(1600, 0))
	if !ok || silentDB > -100 {
		t.Fatalf("静音 WAV RMS 异常: ok=%v db=%.2f", ok, silentDB)
	}
	loudDB, ok := computeWAVRMSdBFS(makeTestPCMWAV(1600, 12000))
	if !ok || loudDB <= vocalRMSThresholdDBFS {
		t.Fatalf("高能量 WAV RMS 异常: ok=%v db=%.2f", ok, loudDB)
	}
	if _, ok := computeWAVRMSdBFS([]byte("NOT_A_WAV")); ok {
		t.Fatalf("非法 WAV 数据应返回 ok=false")
	}
}

func TestMusicPolishStyleInstrumentalZeroMarkdownAndNoVocals(t *testing.T) {
	var capturedPrompt string
	mockSRVOR := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var req map[string]any
		_ = json.NewDecoder(r.Body).Decode(&req)
		rawReq, _ := json.Marshal(req)
		capturedPrompt = string(rawReq)
		w.Header().Set("Content-Type", "application/json")
		// 故意模拟 LLM 输出包含 Markdown 粗体与人声描述，校验服务端后处理强制剥离并前置纯器乐约束
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{
				"message": map[string]any{
					"content": "**流派风格**：modern guofeng\n- **核心乐器**：guzheng, pipa, bamboo flute, 95 BPM\n- **人声质感**：无（纯器乐）或 空灵女声, female vocal, choir",
				},
			}},
		})
	}))
	defer mockSRVOR.Close()

	env := newTestEnv(t, mockSRVOR.URL, "http://127.0.0.1:1")
	rec, body := doJSONReq(env.router, http.MethodPost, "/music/polish-style", env.creatorToken, map[string]any{
		"style": "新中式古风纯器乐，古筝琵琶长笛，95 BPM", "instrumental": true,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("纯音乐曲风整理失败: %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(capturedPrompt, "纯器乐") || !strings.Contains(capturedPrompt, "no vocals") {
		t.Fatalf("System Prompt 未注入纯器乐无人声约束: %s", capturedPrompt)
	}
	dm := body.Data.(map[string]any)
	polished := toString(dm["polished_style"])
	if !strings.HasPrefix(polished, instrumentalPolishPrefix+", ") {
		t.Fatalf("纯音乐整理结果未以标准纯器乐前缀开头: %q", polished)
	}
	for _, bad := range []string{"**", "\n", "人声", "女声", "female vocal", "choir"} {
		if strings.Contains(strings.ToLower(polished), strings.ToLower(bad)) {
			t.Fatalf("纯音乐整理结果残留非法字符 %q: %q", bad, polished)
		}
	}
	for _, want := range []string{"guzheng", "pipa", "bamboo flute", "95 BPM"} {
		if !strings.Contains(polished, want) {
			t.Fatalf("纯音乐整理结果丢失乐器标签 %q: %q", want, polished)
		}
	}
}

func TestMusicInstrumentalGenerateOverrideAndAcousticRetry(t *testing.T) {
	origInterval := musicPollInterval
	musicPollInterval = 10 * time.Millisecond
	defer func() { musicPollInterval = origInterval }()

	var mu sync.Mutex
	var createPayloads []map[string]any
	var sepCalls int

	loudWAV := makeTestPCMWAV(1600, 12000)
	silentWAV := makeTestPCMWAV(1600, 0)

	mockSRVOR := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v1/chat/completions":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []map[string]any{{
					"message": map[string]any{
						"content": "modern guofeng, 95 BPM, guzheng, suona, bamboo flute, wide hall reverb",
					},
				}},
			})
		case r.URL.Path == "/v1/music/tasks" && r.Method == http.MethodPost:
			var p map[string]any
			_ = json.NewDecoder(r.Body).Decode(&p)
			mu.Lock()
			createPayloads = append(createPayloads, p)
			idx := len(createPayloads)
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(fmt.Sprintf(`{"id":"mus_inst_%d","status":"queued"}`, idx)))
		case strings.HasPrefix(r.URL.Path, "/v1/music/tasks/mus_inst_") && strings.HasSuffix(r.URL.Path, "/content"):
			w.Header().Set("Content-Type", "audio/mpeg")
			if strings.Contains(r.URL.Path, "mus_inst_1") {
				_, _ = w.Write([]byte("YUE2_ATTEMPT1_WITH_HUMMING"))
			} else {
				_, _ = w.Write([]byte("YUE2_ATTEMPT2_PURE_INSTRUMENTAL"))
			}
		case strings.HasPrefix(r.URL.Path, "/v1/music/tasks/mus_inst_") && r.Method == http.MethodGet:
			id := strings.TrimPrefix(r.URL.Path, "/v1/music/tasks/")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(fmt.Sprintf(`{"id":%q,"status":"completed","abc":"X:1\nC D E|"}`, id)))
		case r.URL.Path == "/v1/voices/separate-vocals" && r.Method == http.MethodPost:
			mu.Lock()
			sepCalls++
			callNo := sepCalls
			mu.Unlock()
			w.Header().Set("Content-Type", "audio/wav")
			if callNo == 1 {
				_, _ = w.Write(loudWAV)
			} else {
				_, _ = w.Write(silentWAV)
			}
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer mockSRVOR.Close()

	env := newTestEnv(t, mockSRVOR.URL, "http://127.0.0.1:1")

	// 订阅 SSE 工作空间频道以端到端校验最终 result_payload
	sseSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		env.deps.SSE.ServeHTTP(w, r, sse.WorkspaceChannel("ws_test"))
	}))
	defer sseSrv.Close()
	sseResp, err := http.Get(sseSrv.URL)
	if err != nil {
		t.Fatalf("连接 SSE 频道失败: %v", err)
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
			var payload map[string]any
			if json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &payload) == nil && payload != nil {
				st := toString(payload["status"])
				if st == "completed" || st == "failed" {
					doneCh <- payload
					return
				}
			}
		}
	}()

	rec, body := doJSONReq(env.router, http.MethodPost, "/music/generate", env.creatorToken, map[string]any{
		"title":         "国风纯器乐测试",
		"style":         "新中式国风，**人声质感**：无（纯器乐）或 空灵女声，古筝、唢呐、长笛，95 BPM",
		"lyrics":        "[Chorus]\n残留旧歌词绝对不能发给模型",
		"instrumental":  true,
		"duration_sec":  90,
		"cot":           "none",
		"seed":          42,
		"output_format": "mp3",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("提交纯音乐任务失败: %d %s", rec.Code, rec.Body.String())
	}
	_ = body

	var finalStatus string
	var resultPayload map[string]any
	select {
	case evData := <-doneCh:
		finalStatus = toString(evData["status"])
		if rp, ok := evData["result"].(map[string]any); ok {
			resultPayload = rp
		} else if rp, ok := evData["result_payload"].(map[string]any); ok {
			resultPayload = rp
		}
	case <-time.After(4 * time.Second):
		t.Fatalf("等待纯音乐声学质检与二次兜底任务 SSE 完成超时")
	}
	if finalStatus != "completed" {
		t.Fatalf("纯音乐声学质检与二次兜底任务未完成: status=%s payload=%+v", finalStatus, resultPayload)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(createPayloads) != 2 || sepCalls != 2 {
		t.Fatalf("期望触发 1 次首跑 + 1 次零人声自动重跑与 2 次声学质检，实际 create=%d sep=%d", len(createPayloads), sepCalls)
	}
	p1, p2 := createPayloads[0], createPayloads[1]
	if toString(p1["lyrics"]) != "[Instrumental]" {
		t.Fatalf("纯音乐模式未强制覆写非空旧歌词为 [Instrumental]: got=%q", toString(p1["lyrics"]))
	}
	if !strings.HasPrefix(toString(p1["style"]), instrumentalGenPrefix+", ") {
		t.Fatalf("首轮纯音乐 style 未前置强约束: %q", toString(p1["style"]))
	}
	if strings.Contains(toString(p1["style"]), "**") || strings.Contains(toString(p1["style"]), "女声") {
		t.Fatalf("首轮纯音乐 style 仍残留 Markdown 或人声词: %q", toString(p1["style"]))
	}
	if toInt(p1["max_new_tokens"]) != 2325 {
		t.Fatalf("90s 音乐未采用 25Hz 精准换算 (2325): got=%v", p1["max_new_tokens"])
	}
	if toString(p1["cot"]) != "off" {
		t.Fatalf("cot=\"none\" 未自动归一为 \"off\": got=%v", p1["cot"])
	}
	if toString(p2["lyrics"]) != "" {
		t.Fatalf("二次零人声重试未将 lyrics 置为空串: got=%q", toString(p2["lyrics"]))
	}
	if !strings.HasPrefix(toString(p2["style"]), instrumentalRetryPrefix+", ") {
		t.Fatalf("二次零人声重试 style 未升级为超强纯器乐约束: %q", toString(p2["style"]))
	}
	if toInt(p2["seed"]) == 42 {
		t.Fatalf("二次零人声重试未更换 seed: %v", p2["seed"])
	}
	if toString(resultPayload["remote_task_id"]) != "mus_inst_2" {
		t.Fatalf("声学质检未择优落库更纯净的第 2 轮成曲: %+v", resultPayload)
	}
	if verified, _ := resultPayload["instrumental_verified"].(bool); !verified {
		t.Fatalf("未记录 instrumental_verified=true: %+v", resultPayload)
	}
	if rms, ok := resultPayload["vocal_rms_db"].(float64); !ok || rms > vocalRMSThresholdDBFS {
		t.Fatalf("未记录达标的 vocal_rms_db: %+v", resultPayload)
	}
}
