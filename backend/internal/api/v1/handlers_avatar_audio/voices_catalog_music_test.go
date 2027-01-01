package handlers_avatar_audio

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ai-opc/opc-server/internal/sse"
)

func TestVoicesDualCategorySeparationAndLazyLearn(t *testing.T) {
	var learnCount atomic.Int32
	mockSRVOR := httptestServerForVoiceCatalogTests(t, &learnCount)
	defer mockSRVOR.Close()

	env := newTestEnv(t, mockSRVOR.URL, "http://127.0.0.1:1")

	// 1. 全量获取，验证 shared 与 system 严格互斥且共享音色库已扩充至 >=120、系统预置 >=26
	rec, body := doJSONReq(env.router, http.MethodGet, "/voices", env.creatorToken, nil)
	if rec.Code != http.StatusOK || body.Code != 0 {
		t.Fatalf("GET /voices 失败: %d %s", rec.Code, rec.Body.String())
	}
	dm := body.Data.(map[string]any)
	if toInt(dm["shared_count"]) < 120 || toInt(dm["system_count"]) < 26 {
		t.Fatalf("期望 shared_count >= 120 且 system_count >= 26，实际: %+v", dm)
	}

	// 2. ?category=shared 只能返回共享音色库（不得混入 system）
	recS, bodyS := doJSONReq(env.router, http.MethodGet, "/voices?category=shared", env.creatorToken, nil)
	if recS.Code != http.StatusOK {
		t.Fatalf("GET /voices?category=shared 失败: %d", recS.Code)
	}
	sharedItems := bodyS.Data.(map[string]any)["items"].([]any)
	if len(sharedItems) < 120 {
		t.Fatalf("shared 列表数量不足: %d", len(sharedItems))
	}
	sharedIDs := map[string]bool{}
	for _, raw := range sharedItems {
		it := raw.(map[string]any)
		if toString(it["library_category"]) != "shared" || it["is_system"] == true {
			t.Fatalf("shared 分类中混入了非共享音色: %+v", it)
		}
		sharedIDs[toString(it["id"])] = true
	}

	// 3. ?category=system 只能返回系统预置（与 shared 零交集）
	recP, bodyP := doJSONReq(env.router, http.MethodGet, "/voices?category=system", env.creatorToken, nil)
	if recP.Code != http.StatusOK {
		t.Fatalf("GET /voices?category=system 失败: %d", recP.Code)
	}
	sysItems := bodyP.Data.(map[string]any)["items"].([]any)
	if len(sysItems) < 26 {
		t.Fatalf("system 列表数量不足: %d", len(sysItems))
	}
	for _, raw := range sysItems {
		it := raw.(map[string]any)
		id := toString(it["id"])
		if toString(it["library_category"]) != "system" || it["is_system"] != true {
			t.Fatalf("system 分类中混入了非系统预置音色: %+v", it)
		}
		if sharedIDs[id] {
			t.Fatalf("shared 与 system 存在交集 ID: %s", id)
		}
	}

	// 4. 外部共享音色样音秒播（覆盖原有 Edge、Kokoro 中文与扩充国际音色）及并发懒学习互斥校验
	for _, sampleID := range []string{"shared_ext_01", "shared_ext_27", "shared_ext_77"} {
		recSample, _ := doJSONReq(env.router, http.MethodGet, "/voices/"+sampleID+"/sample", env.creatorToken, nil)
		if recSample.Code != http.StatusOK || !strings.HasPrefix(recSample.Header().Get("Content-Type"), "audio/") {
			t.Fatalf("外部共享音色 %s 样音拉取失败: code=%d ct=%s", sampleID, recSample.Code, recSample.Header().Get("Content-Type"))
		}
	}

	h := NewHandler(env.deps)
	var wg sync.WaitGroup
	rids := make([]string, 6)
	errs := make([]error, 6)
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			rids[idx], _, errs[idx] = h.resolveRemoteVoiceID(context.Background(), "ws_test", "shared_ext_05")
		}(i)
	}
	wg.Wait()
	for i := 0; i < 6; i++ {
		if errs[i] != nil || rids[i] == "" || rids[i] != rids[0] {
			t.Fatalf("并发外部音色懒学习解析失败[%d]: rid=%q rid0=%q err=%v", i, rids[i], rids[0], errs[i])
		}
	}
	if learnCount.Load() != 1 {
		t.Fatalf("并发解析同一未预热外部音色应仅触发 1 次 LearnVoice，实际次数=%d", learnCount.Load())
	}
}

func httptestServerForVoiceCatalogTests(t *testing.T, learnCount *atomic.Int32) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/v1/voices" && r.Method == http.MethodGet:
			_, _ = w.Write([]byte(`{"voices":[{"id":"vc_20261220_131629_80b81a","name":"预设_青年女_清冷御姐","duration_s":7.0}]}`))
		case r.URL.Path == "/v1/voices/learn" && r.Method == http.MethodPost:
			learnCount.Add(1)
			_, _ = w.Write([]byte(`{"voice":{"id":"vc_learned_ext_05","name":"共享外部_shared_ext_05","duration_s":7.0,"embedding_dim":192}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
}

func TestMusicGenerateWithVoiceConvertAndInstrumentalSkip(t *testing.T) {
	origInterval := musicPollInterval
	musicPollInterval = 15 * time.Millisecond
	defer func() { musicPollInterval = origInterval }()

	var mu sync.Mutex
	var submittedStyles []string
	var convertCount atomic.Int32
	var convertSeparateBgm string
	var convertVoiceID string
	var learnCount atomic.Int32

	mockSRVOR := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v1/voices" && r.Method == http.MethodGet:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"voices":[{"id":"vc_20261220_131629_80b81a","name":"预设_青年女_清冷御姐"}]}`))
		case r.URL.Path == "/v1/voices/learn" && r.Method == http.MethodPost:
			learnCount.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"voice":{"id":"vc_learned_ext_01","name":"共享外部_shared_ext_01","duration_s":8.0}}`))
		case r.URL.Path == "/v1/voices/convert" && r.Method == http.MethodPost:
			_ = r.ParseMultipartForm(16 << 20)
			mu.Lock()
			convertSeparateBgm = r.FormValue("separate_bgm")
			convertVoiceID = r.FormValue("voice_id")
			mu.Unlock()
			convertCount.Add(1)
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = w.Write([]byte("CONVERTED_SONG_MP3"))
		case r.URL.Path == "/v1/music/plan" && r.Method == http.MethodPost:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"abc":"X:1\nK:C\nV:1\nC D E F|\nV:2\nG A B c|"}`))
		case r.URL.Path == "/v1/music/tasks" && r.Method == http.MethodPost:
			var reqBody map[string]any
			_ = json.NewDecoder(r.Body).Decode(&reqBody)
			mu.Lock()
			submittedStyles = append(submittedStyles, toString(reqBody["style"]))
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"mus_voice_ok","status":"queued"}`))
		case r.URL.Path == "/v1/music/tasks/mus_voice_ok" && r.Method == http.MethodGet:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"mus_voice_ok","status":"completed","abc":"X:1\nC D|"}`))
		case r.URL.Path == "/v1/music/tasks/mus_voice_ok/content":
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = w.Write([]byte("RAW_YUE2_MP3"))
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

	var completedMu sync.Mutex
	var completedPayload map[string]any
	sseCtx, sseCancel := context.WithCancel(context.Background())
	defer sseCancel()
	sseReq, _ := http.NewRequestWithContext(sseCtx, http.MethodGet, sseSrv.URL, nil)
	sseResp, sseErr := http.DefaultClient.Do(sseReq)
	if sseErr != nil {
		t.Fatalf("建立测试 SSE 连接失败: %v", sseErr)
	}
	defer sseResp.Body.Close()
	go func() {
		sc := bufio.NewScanner(sseResp.Body)
		curEvent := ""
		for sc.Scan() {
			line := sc.Text()
			if strings.HasPrefix(line, "event:") {
				curEvent = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
			} else if strings.HasPrefix(line, "data:") {
				var ev map[string]any
				if json.Unmarshal([]byte(strings.TrimSpace(strings.TrimPrefix(line, "data:"))), &ev) == nil {
					if curEvent == "task.completed" || toString(ev["status"]) == "completed" {
						completedMu.Lock()
						completedPayload = ev
						completedMu.Unlock()
					}
				}
			}
		}
	}()

	// 1. 选择共享外部女声音色创作歌曲：验证自动补充 clear female vocal 且成曲后自动调用 ConvertVoice(separate_bgm=true)
	rec, body := doJSONReq(env.router, http.MethodPost, "/music/generate", env.creatorToken, map[string]any{
		"title":        "月光情书",
		"style":        "Mandarin pop, 92 BPM, piano",
		"lyrics":       "[Chorus]\n星光照亮晚风",
		"duration_sec": 60,
		"voice_source": "shared",
		"voice_id":     "shared_ext_01",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("提交带音色音乐失败: %d %s", rec.Code, rec.Body.String())
	}
	snap := body.Data.(map[string]any)["params_snapshot"].(map[string]any)
	if toString(snap["voice_source"]) != "shared" || toString(snap["voice_id"]) != "shared_ext_01" || !strings.Contains(toString(snap["voice_name"]), "晓晓") {
		t.Fatalf("音乐 params_snapshot 音色字段异常: %+v", snap)
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		completedMu.Lock()
		done := completedPayload != nil
		completedMu.Unlock()
		if done {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	mu.Lock()
	gotBgm, gotVid := convertSeparateBgm, convertVoiceID
	mu.Unlock()
	if convertCount.Load() != 1 || gotBgm != "true" || gotVid == "" {
		t.Fatalf("期望调用 1 次 ConvertVoice(separate_bgm=true)，实际 count=%d bgm=%q vid=%q", convertCount.Load(), gotBgm, gotVid)
	}
	mu.Lock()
	firstStyle := submittedStyles[0]
	mu.Unlock()
	if !strings.Contains(strings.ToLower(firstStyle), "female vocal") {
		t.Fatalf("期望自动附加性别提示词 female vocal，实际 style=%q", firstStyle)
	}

	completedMu.Lock()
	resPayload, okRes := completedPayload["result_payload"].(map[string]any)
	if !okRes {
		resPayload, _ = completedPayload["result"].(map[string]any)
	}
	completedMu.Unlock()
	if resPayload["voice_applied"] != true || !strings.Contains(toString(resPayload["voice_name"]), "晓晓") {
		t.Fatalf("completed result_payload 未回传音色元数据: %+v", resPayload)
	}

	// 2. 纯音乐模式下即使传入 voice_source/voice_id 也不得触发换声
	completedMu.Lock()
	completedPayload = nil
	completedMu.Unlock()
	prevConverts := convertCount.Load()
	rec, body = doJSONReq(env.router, http.MethodPost, "/music/generate", env.creatorToken, map[string]any{
		"title":        "纯音乐测试",
		"style":        "ambient piano, 80 BPM",
		"instrumental": true,
		"duration_sec": 30,
		"voice_source": "system",
		"voice_id":     "preset_12",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("提交纯音乐失败: %d", rec.Code)
	}
	instSnap := body.Data.(map[string]any)["params_snapshot"].(map[string]any)
	if toString(instSnap["voice_id"]) != "" || toString(instSnap["voice_source"]) != "" {
		t.Fatalf("纯音乐模式应清空音色字段: %+v", instSnap)
	}
	time.Sleep(150 * time.Millisecond)
	if convertCount.Load() != prevConverts {
		t.Fatalf("纯音乐模式不得调用 ConvertVoice")
	}

	// 3. 临时参考模式缺少 temp_audio_asset_id 必须报错 400
	rec, _ = doJSONReq(env.router, http.MethodPost, "/music/generate", env.creatorToken, map[string]any{
		"style": "pop", "lyrics": "[Chorus]\n测试", "voice_source": "temp",
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("temp 模式缺资产应返回 400，实际 %d", rec.Code)
	}
}
