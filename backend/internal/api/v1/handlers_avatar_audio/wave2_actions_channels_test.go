package handlers_avatar_audio

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestWave2ActionChoreographySchemaFallbackAndScheduling(t *testing.T) {
	var asrCalls, llmCalls atomic.Int32
	var forceFail atomic.Bool

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/subtitles/extract") {
			asrCalls.Add(1)
			t.Errorf("提供校对文案时不应调用 Whisper 二次转写")
		}
		if strings.Contains(r.URL.Path, "/chat/completions") {
			llmCalls.Add(1)
			if forceFail.Load() {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte("mock llm down"))
				return
			}
			// 刻意掺入手部动作、运镜幻觉与字幕幻觉，校验仅返回 {line_id, text} 后由 Go 侧硬正则清洗与调度
			reply, _ := json.Marshal([]map[string]string{
				{"line_id": "L1", "text": "举起双手挥舞欢迎大家来到直播间"},
				{"line_id": "L2", "text": "镜头拉近特写并弹出底部字幕，点头微笑强调重点"},
				{"line_id": "L3", "text": "身体前倾眼神坚定，强调限时福利与关键参数"},
				{"line_id": "L4", "text": "双手比划展示细节，随后自然抬眸微笑"},
			})
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []map[string]any{{"message": map[string]string{"content": string(reply)}}},
			})
		}
	}))
	defer srv.Close()

	env := newTestEnv(t, srv.URL, "")
	env.deps.Config.SRVOR.SubtitleURL = srv.URL

	// 1. 接入合成配音 clips + 总时长比例校准 + proofread_script 免 ASR + 无手模式幻觉清洗 + 间距调度
	body, _ := json.Marshal(map[string]any{
		"audio_base64":     "dGVzdA==",
		"proofread_script": "大家好欢迎体验新品！c'est incroyable 这是核心突破点！今すぐチェックしてください。",
		"duration_sec":     30.0,
		"visibility":       "upper_no_hands",
		"clips": []map[string]any{
			{"text": "大家好欢迎体验新品！", "start_sec": 0.0, "end_sec": 4.0},
			{"text": "c'est incroyable 这是核心突破点！", "start_sec": 4.2, "end_sec": 8.0},
			{"text": "今すぐチェックしてください，重点马上看！", "start_sec": 8.2, "end_sec": 12.0},
			{"text": "最后不要错过限时权益。", "start_sec": 12.5, "end_sec": 15.0},
		},
	})
	req := httptest.NewRequest(http.MethodPost, "/digital-human/full-drive/match-actions", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+env.creatorToken)
	rec := httptest.NewRecorder()
	env.router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("期望 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	if asrCalls.Load() != 0 {
		t.Fatalf("存在校对文案时不该触发 ASR，实际调用=%d", asrCalls.Load())
	}

	var envResp struct {
		Data struct {
			Fallback bool             `json:"fallback"`
			Duration float64          `json:"duration"`
			Actions  []map[string]any `json:"actions"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &envResp); err != nil {
		t.Fatalf("解析响应失败: %v", err)
	}
	resp := envResp.Data
	if resp.Fallback || len(resp.Actions) == 0 || resp.Duration < 29.9 {
		t.Fatalf("编排输出异常: fallback=%v dur=%.2f actions=%d body=%s", resp.Fallback, resp.Duration, len(resp.Actions), rec.Body.String())
	}
	prevEnd := -100.0
	for i, a := range resp.Actions {
		txt, _ := a["text"].(string)
		quote, _ := a["quote"].(string)
		s, _ := a["start_sec"].(float64)
		e, _ := a["end_sec"].(float64)
		if quote == "" {
			t.Fatalf("动作 #%d 缺少原台词 quote 引用: %+v", i, a)
		}
		for _, ban := range []string{"举起双手", "双手", "比划", "镜头拉", "拉近", "特写", "运镜", "字幕"} {
			if strings.Contains(txt, ban) {
				t.Fatalf("动作 #%d 残留未洗净的幻觉词 %q: %q", i, ban, txt)
			}
		}
		if e-s > 3.01 {
			t.Fatalf("动作 #%d 单段时长超 3s 限制: %.2fs", i, e-s)
		}
		if i > 0 && s-prevEnd < 4.99 {
			t.Fatalf("动作 #%d 与前动作间距小于 5s: prevEnd=%.2f start=%.2f", i, prevEnd, s)
		}
		prevEnd = e
	}

	// 2. LLM 异常时必须无条件规则降级返回 HTTP 200 {actions, fallback: true}
	forceFail.Store(true)
	reqFB := httptest.NewRequest(http.MethodPost, "/digital-human/full-drive/match-actions", bytes.NewReader(body))
	reqFB.Header.Set("Authorization", "Bearer "+env.creatorToken)
	recFB := httptest.NewRecorder()
	env.router.ServeHTTP(recFB, reqFB)
	if recFB.Code != http.StatusOK {
		t.Fatalf("LLM 失败应优雅降级为 200，实际 %d", recFB.Code)
	}
	var fbEnv struct {
		Data struct {
			Fallback bool             `json:"fallback"`
			Actions  []map[string]any `json:"actions"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recFB.Body.Bytes(), &fbEnv); err != nil || !fbEnv.Data.Fallback || len(fbEnv.Data.Actions) == 0 {
		t.Fatalf("降级返回格式异常: %+v err=%v body=%s", fbEnv.Data, err, recFB.Body.String())
	}
}

func TestWave2ChannelsNamingAndRelayTTSSecrets(t *testing.T) {
	if got := channelDisplayName("official"); got != "云端主通道" {
		t.Fatalf("main 通道显示名异常: %q", got)
	}
	if got := channelDisplayName("relay"); got != "云端扩展通道" {
		t.Fatalf("relay 通道显示名异常: %q", got)
	}

	sec := &channelSecret{
		BaseURL:    "https://main.example.com",
		APIKey:     "sk-main-only",
		TTSBaseURL: "https://tts.example.com/",
		TTSAPIKey:  "sk-tts-secret",
	}
	u, k := sec.effectiveTTSAuth()
	if u != "https://tts.example.com" || k != "sk-tts-secret" {
		t.Fatalf("effectiveTTSAuth 应优先使用独立 TTS 配置: url=%q key=%q", u, k)
	}

	extraOut, hasTTS, mask, ttsBase := sanitizeChannelExtraForDTO(map[string]any{
		"tts_api_key_encrypted": "cipher-xyz",
		"tts_api_key":           "plain-leak",
		"tts_api_key_masked":    "sk-t***cret",
		"tts_base_url":          "https://tts.example.com/",
	})
	if !hasTTS || mask != "sk-t***cret" || ttsBase != "https://tts.example.com" {
		t.Fatalf("脱敏返回摘要异常: hasTTS=%v mask=%q base=%q", hasTTS, mask, ttsBase)
	}
	for _, forbidden := range []string{"tts_api_key_encrypted", "tts_api_key"} {
		if _, exists := extraOut[forbidden]; exists {
			t.Fatalf("extra_config 不应泄露敏感字段 %q", forbidden)
		}
	}
}
