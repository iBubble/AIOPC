package handlers_avatar_audio

import (
	"bufio"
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

	if mixed := sanitizeInstrumentalStyle("古筝、空灵女声、长笛"); mixed != "古筝、长笛" {
		t.Fatalf("顿号混排净化不合预期: got=%q", mixed)
	}

	cotCases := map[string]string{
		"full": "full", "melody": "melody", "off": "off",
		"none": "off", "NONE": "off", "": "full", "invalid": "full",
	}
	for in, want := range cotCases {
		if c := normalizeMusicCoT(in); c != want {
			t.Fatalf("normalizeMusicCoT(%q) = %q, want %q", in, c, want)
		}
	}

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
}

func TestConvertABCToPureInstrumentalProductionSamples(t *testing.T) {
	prodABC := strings.Join([]string{
		`X:1`,
		`T:Guofeng Instrumental`,
		`M:4/4`,
		`L:1/32`,
		`Q:1/4=125`,
		`V: Vocal name="Vocal"`,
		`V: Ins name="Ins"`,
		`K:G`,
		`% intro`,
		`V: Vocal`,
		`"G"z32|"Em"z32|"C"z32|"D"z32|`,
		`V: Ins`,
		`d8e8g8a8|b16a8g8|e16g8a8|d16b8a8|`,
		`% verse`,
		`V: Vocal`,
		`"G"d12e4g8a8|"Em"b16g8e8|"Am"c8e8"D"f8a8|`,
		`w: 山 水 烟 雨 间`,
		`V: Ins`,
		`Z3|`,
		`% pre-chorus`,
		`V: Vocal`,
		`"Am"z16"D"z16|"G"b16a8g8|Z2|`,
		`V: Ins`,
		`Z4|`,
		`% bridge`,
		`V: Vocal`,
		`"C"e16g16|"D"a16b16|`,
	}, "\n")

	out := convertABCToPureInstrumental(prodABC)
	if !verifyABCVocalSilent(out) {
		t.Fatalf("转换后 V: Vocal 仍含音符或歌词:\n%s", out)
	}
	for _, badSec := range []string{"% verse", "% pre-chorus", "% bridge", "w:"} {
		if strings.Contains(strings.ToLower(out), badSec) {
			t.Fatalf("转换后仍残留人声段落标记/歌词 %q:\n%s", badSec, out)
		}
	}
	for _, want := range []string{
		"% instrumental",
		`d8e8g8a8|b16a8g8|e16g8a8|d16b8a8|`,        // intro 原器乐完整保留
		`"G"z32|"Em"z32|"Am"z16"D"z16|`,            // verse Vocal 精准配平和弦休止符
		`d12e4g8a8|b16g8e8|c8e8f8a8|`,              // verse Vocal 旋律无损移交 Ins
		`"Am"z16"D"z16|"G"z32|Z2|`,                 // pre-chorus 保留 Z2 与双和弦均分
		`Z|b16a8g8|Z|Z|`,                           // pre-chorus Ins Z4 展开后精准接管第 2 小节
		`e16g16|a16b16|`,                           // bridge 单 Vocal 块自动补建 Ins 接管旋律
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("转换结果缺少预期乐谱片段 %q:\n%s", want, out)
		}
	}

	// 验证 3/4 拍（barUnits = 3*32/4 = 24）和弦均分与无和弦休止
	waltzABC := "X:1\nM:3/4\nL:1/32\nV: Vocal\nV: Ins\nK:C\n% chorus\nV: Vocal\n\"C\"c12e12|\"Am\"a12\"G\"g12|f12e12|\nV: Ins\nZ3|"
	waltzOut := convertABCToPureInstrumental(waltzABC)
	if !verifyABCVocalSilent(waltzOut) {
		t.Fatalf("3/4 拍乐谱静音化校验失败:\n%s", waltzOut)
	}
	if !strings.Contains(waltzOut, `"C"z24|"Am"z12"G"z12|z24|`) || !strings.Contains(waltzOut, `c12e12|a12g12|f12e12|`) {
		t.Fatalf("3/4 拍 barUnits=24 休止配平或移交异常:\n%s", waltzOut)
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

func TestMusicInstrumentalTwoStagePlanAndCustomABCStrip(t *testing.T) {
	origInterval := musicPollInterval
	musicPollInterval = 10 * time.Millisecond
	defer func() { musicPollInterval = origInterval }()

	var mu sync.Mutex
	var planPayloads []map[string]any
	var createPayloads []map[string]any
	var separateCalls int

	plannedABC := "X:1\nM:4/4\nL:1/32\nV: Vocal\nV: Ins\nK:G\n% verse\nV: Vocal\n\"G\"d12e4g8a8|\"Am\"c8e8\"D\"f8a8|\nw: la la\nV: Ins\nZ2|"

	mockSRVOR := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v1/chat/completions":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []map[string]any{{
					"message": map[string]any{"content": "modern guofeng, 125 BPM, guzheng, suona, bamboo flute"},
				}},
			})
		case r.URL.Path == "/v1/music/plan" && r.Method == http.MethodPost:
			var p map[string]any
			_ = json.NewDecoder(r.Body).Decode(&p)
			mu.Lock()
			planPayloads = append(planPayloads, p)
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "pln_01", "abc": plannedABC})
		case r.URL.Path == "/v1/music/tasks" && r.Method == http.MethodPost:
			var p map[string]any
			_ = json.NewDecoder(r.Body).Decode(&p)
			mu.Lock()
			createPayloads = append(createPayloads, p)
			idx := len(createPayloads)
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(fmt.Sprintf(`{"id":"mus_abc_%d","status":"queued"}`, idx)))
		case strings.HasPrefix(r.URL.Path, "/v1/music/tasks/mus_abc_") && strings.HasSuffix(r.URL.Path, "/content"):
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = w.Write([]byte("YUE2_PURE_INSTRUMENTAL_ABC_MP3"))
		case strings.HasPrefix(r.URL.Path, "/v1/music/tasks/mus_abc_") && r.Method == http.MethodGet:
			id := strings.TrimPrefix(r.URL.Path, "/v1/music/tasks/")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(fmt.Sprintf(`{"id":%q,"status":"completed"}`, id)))
		case r.URL.Path == "/v1/voices/separate-vocals":
			mu.Lock()
			separateCalls++
			mu.Unlock()
			w.WriteHeader(http.StatusInternalServerError)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer mockSRVOR.Close()

	env := newTestEnv(t, mockSRVOR.URL, "http://127.0.0.1:1")
	sseSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		env.deps.SSE.ServeHTTP(w, r, sse.WorkspaceChannel("ws_test"))
	}))
	defer sseSrv.Close()
	sseResp, err := http.Get(sseSrv.URL)
	if err != nil {
		t.Fatalf("连接 SSE 失败: %v", err)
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
			if json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &payload) == nil {
				if st := toString(payload["status"]); st == "completed" || st == "failed" {
					doneCh <- payload
				}
			}
		}
	}()

	// 1. 纯音乐未传 abc + 传入 cot="none" + 非空残留 lyrics：自动 plan → ABC 人声静音化 → 外置 abc + cot="full"
	rec, _ := doJSONReq(env.router, http.MethodPost, "/music/generate", env.creatorToken, map[string]any{
		"title": "纯器乐ABC锁定", "style": "新中式国风，**人声质感**：空灵女声，古筝、唢呐，125 BPM",
		"lyrics": "[Chorus]\n残留旧歌词", "instrumental": true, "duration_sec": 90, "cot": "none", "seed": 42,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("提交纯音乐失败: %d %s", rec.Code, rec.Body.String())
	}
	var ev1 map[string]any
	select {
	case ev1 = <-doneCh:
	case <-time.After(4 * time.Second):
		t.Fatalf("等待两阶段纯音乐生成完成超时")
	}

	// 2. 纯音乐带自定义 abc：不调 plan，直接清洗自定义 abc 锁死人声并强制 cot="full"
	rec, _ = doJSONReq(env.router, http.MethodPost, "/music/generate", env.creatorToken, map[string]any{
		"title": "自定义ABC纯器乐", "style": "guzheng, 100 BPM", "abc": plannedABC,
		"instrumental": true, "duration_sec": 60, "cot": "off",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("提交自定义 ABC 纯音乐失败: %d %s", rec.Code, rec.Body.String())
	}
	select {
	case <-doneCh:
	case <-time.After(4 * time.Second):
		t.Fatalf("等待自定义 ABC 纯音乐完成超时")
	}

	mu.Lock()
	defer mu.Unlock()
	if len(planPayloads) != 1 || len(createPayloads) != 2 || separateCalls != 0 {
		t.Fatalf("调用次数不符预期: plan=%d create=%d separate=%d", len(planPayloads), len(createPayloads), separateCalls)
	}
	p1, p2 := createPayloads[0], createPayloads[1]
	for idx, p := range []map[string]any{p1, p2} {
		abcSent := toString(p["abc"])
		if abcSent == "" || !verifyABCVocalSilent(abcSent) || !strings.Contains(abcSent, `d12e4g8a8|c8e8f8a8|`) {
			t.Fatalf("第 %d 次生成的外置 abc 未通过零人声校验或旋律未移交:\n%s", idx+1, abcSent)
		}
		if toString(p["cot"]) != "full" || toString(p["lyrics"]) != "[Instrumental]" {
			t.Fatalf("第 %d 次生成传入外置 abc 时 cot 必须为 full 且 lyrics=[Instrumental]: %+v", idx+1, p)
		}
	}
	if toInt(p1["max_new_tokens"]) != 2325 || toInt(p2["max_new_tokens"]) != 1575 {
		t.Fatalf("25Hz token 换算异常: p1=%v p2=%v", p1["max_new_tokens"], p2["max_new_tokens"])
	}
	rp, _ := ev1["result"].(map[string]any)
	if rp["abc_vocal_stripped"] != true || !verifyABCVocalSilent(toString(rp["abc"])) {
		t.Fatalf("result_payload 未记录 abc_vocal_stripped=true 或净化后 abc: %+v", rp)
	}
}
