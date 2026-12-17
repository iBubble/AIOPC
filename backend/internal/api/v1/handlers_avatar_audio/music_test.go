package handlers_avatar_audio

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestMusicStudioEndpointsAndAsyncCancel(t *testing.T) {
	origInterval := musicPollInterval
	musicPollInterval = 15 * time.Millisecond
	defer func() { musicPollInterval = origInterval }()

	var pollCount atomic.Int32
	var gotContentFetch atomic.Bool
	var gotCancelCall atomic.Bool

	mockSRVOR := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/v1/chat/completions":
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"流行电子 R&B，110 BPM，温暖模拟合成器铺底，清澈女声主唱"}}]}`))
		case r.URL.Path == "/healthz":
			_, _ = w.Write([]byte(`{"ok":true,"device":"npu:0","yue2_loaded":true,"vae_loaded":true,"sheetsage_loaded":true,"model":"YuE2-3B"}`))
		case r.URL.Path == "/v1/music/status":
			_, _ = w.Write([]byte(`{"running_count":1,"queued_count":2,"queued_tasks":["t1","t2"]}`))
		case r.URL.Path == "/v1/music/transcribe":
			_, _ = w.Write([]byte(`{"abc":"X:1\nK:C\nC D E F|","chords":[{"beat":0,"chord":"Cmaj7"}],"melody":[{"pitch":60}]}`))
		case r.URL.Path == "/v1/music/tasks" && r.Method == http.MethodPost:
			id := "mus_ok"
			if pollCount.Load() >= 10 {
				id = "mus_cancel"
			}
			_, _ = w.Write([]byte(`{"id":"` + id + `","status":"queued"}`))
		case r.URL.Path == "/v1/music/tasks/mus_ok" && r.Method == http.MethodGet:
			c := pollCount.Add(1)
			if c == 1 {
				_, _ = w.Write([]byte(`{"id":"mus_ok","status":"running","stage":"stage1_lm"}`))
			} else {
				_, _ = w.Write([]byte(`{"id":"mus_ok","status":"completed","abc":"X:1\nC D E|"}`))
			}
		case r.URL.Path == "/v1/music/tasks/mus_ok/content":
			gotContentFetch.Store(true)
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = w.Write([]byte("YUE2_MP3_STREAM"))
		case r.URL.Path == "/v1/music/tasks/mus_cancel" && r.Method == http.MethodGet:
			_, _ = w.Write([]byte(`{"id":"mus_cancel","status":"running","stage":"decoding"}`))
		case r.URL.Path == "/v1/music/tasks/mus_cancel/cancel":
			gotCancelCall.Store(true)
			_, _ = w.Write([]byte(`{"deleted":true,"id":"mus_cancel"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer mockSRVOR.Close()

	env := newTestEnv(t, mockSRVOR.URL, "http://127.0.0.1:1")

	// 1. POST /music/polish-style：仅整理曲风，绝不改歌词
	rec, body := doJSONReq(env.router, http.MethodPost, "/music/polish-style", env.creatorToken, map[string]any{
		"style": "电子流行", "lyrics": "[Chorus]\n保持歌词原封不动",
	})
	if rec.Code != http.StatusOK || body.Data.(map[string]any)["lyrics_untouched"] != true {
		t.Fatalf("整理曲风失败: %d %s", rec.Code, rec.Body.String())
	}

	// 2. GET /music/backend-status：普通用户脱敏 vs 管理员完整详情
	rec, creatorBody := doJSONReq(env.router, http.MethodGet, "/music/backend-status", env.creatorToken, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("普通用户查状态失败: %d", rec.Code)
	}
	cm := creatorBody.Data.(map[string]any)
	if cm["role_view"] != "creator_sanitized" || cm["healthz"] != nil {
		t.Fatalf("普通用户响应未脱敏: %+v", cm)
	}
	rec, adminBody := doJSONReq(env.router, http.MethodGet, "/music/backend-status", env.adminToken, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("管理员查状态失败: %d", rec.Code)
	}
	am := adminBody.Data.(map[string]any)
	if am["role_view"] != "admin_detail" || am["healthz"] == nil {
		t.Fatalf("管理员未返回详细设备状态: %+v", am)
	}

	// 3. POST /music/transcribe：SheetSage2 音频扒谱
	rec, body = doMultipartReq(env.router, "/music/transcribe", env.creatorToken,
		map[string]string{"melody_only": "false"},
		map[string]struct {
			Name string
			Data []byte
		}{"audio": {Name: "demo.mp3", Data: []byte("MP3_DATA")}})
	if rec.Code != http.StatusOK || body.Data.(map[string]any)["engine"] != "SheetSage2" {
		t.Fatalf("音乐扒谱失败: %d %s", rec.Code, rec.Body.String())
	}

	// 4. POST /music/generate：完整轮询并拉取音频流
	rec, body = doJSONReq(env.router, http.MethodPost, "/music/generate", env.creatorToken, map[string]any{
		"title": "夜空序曲", "style": "synthwave 115bpm", "lyrics": "[Chorus]\n星光照亮夜空", "duration_sec": 60, "output_format": "mp3",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("提交音乐任务失败: %d %s", rec.Code, rec.Body.String())
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && !gotContentFetch.Load() {
		time.Sleep(15 * time.Millisecond)
	}
	if !gotContentFetch.Load() {
		t.Fatalf("YuE2 后台协程未在预期时间内完成轮询并拉取 /content")
	}

	// 5. 取消联动：调用 Queue.Cancel 触发上游 /v1/music/tasks/{id}/cancel
	pollCount.Store(10)
	rec, body = doJSONReq(env.router, http.MethodPost, "/music/generate", env.creatorToken, map[string]any{
		"style": "rock", "duration_sec": 30,
	})
	taskID := toString(body.Data.(map[string]any)["task_id"])
	time.Sleep(45 * time.Millisecond)
	_ = env.deps.Queue.Cancel(context.Background(), "ws_test", taskID)
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && !gotCancelCall.Load() {
		time.Sleep(15 * time.Millisecond)
	}
	if !gotCancelCall.Load() {
		t.Fatalf("取消本地音乐任务时未联动调用 YuE2 /cancel")
	}
}

func TestMusicGenerateLyricsEndpointAndFallbacks(t *testing.T) {
	var callIdx atomic.Int32
	var lastPrompt string

	mockSRVOR := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var req map[string]any
		_ = json.NewDecoder(r.Body).Decode(&req)
		rawReq, _ := json.Marshal(req)
		lastPrompt = string(rawReq)
		w.Header().Set("Content-Type", "application/json")
		n := callIdx.Add(1)
		var content string
		switch n {
		case 1:
			content = "```json\n{\"title\":\"星河霓虹\",\"lyrics\":\"[Intro]\\n夜风轻拂过街角\\n\\n[Verse]\\n城市灯火像星海闪烁\\n\\n[Chorus]\\n奔向属于我们的银河\\n\\n[Outro]\\n余音在夜色里回响\",\"suggested_style\":\"synthpop, 116 BPM, lush pads, 现代都市流行\"}\n```"
		case 2:
			content = `{"title":"午夜独白","lyrics":"[Intro]\nRain on neon glass\n\n[Verse]\nWalking down the midnight avenue\n\n[Chorus]\nShine through the quiet night\n\n[Outro]\nFade into dawn","suggested_style":"indie pop, 108 BPM, guitar"}`
		default:
			// 模拟模型偶发返回纯文本无标签歌词，校验自动结构化兜底
			content = "第一句夜风吹过窗台\n第二句星光落在肩头\n第三句勇敢迈出下一步\n第四句前方是万里晴空"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]any{"content": content}}},
		})
	}))
	defer mockSRVOR.Close()

	env := newTestEnv(t, mockSRVOR.URL, "http://127.0.0.1:1")

	// 1. 正常 JSON 生成（带 ```json 围栏剥离、≤60s 短曲结构与粤语语种）
	rec, body := doJSONReq(env.router, http.MethodPost, "/music/generate-lyrics", env.creatorToken, map[string]any{
		"theme": "赛博都市追梦", "language": "yue", "duration_sec": 60, "mode": "generate",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("生成歌词失败: %d %s", rec.Code, rec.Body.String())
	}
	dm := body.Data.(map[string]any)
	if toString(dm["title"]) != "星河霓虹" || !strings.Contains(toString(dm["lyrics"]), "[Chorus]") || toString(dm["language"]) != "yue" || toInt(dm["duration_sec"]) != 60 || toString(dm["suggested_style"]) == "" {
		t.Fatalf("生成歌词响应字段不合预期: %+v", dm)
	}
	if !strings.Contains(lastPrompt, "精炼短曲版") {
		t.Fatalf("60s 歌词未命中短曲段落指导: %s", lastPrompt)
	}

	// 2. 全空入参允许按通用主题创作（绝不返 400）+ 超界 duration_sec 自动钳位到 [30, 300]
	rec, body = doJSONReq(env.router, http.MethodPost, "/music/generate-lyrics", env.creatorToken, map[string]any{
		"duration_sec": 999,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("全空参数生成歌词应放行，实际 %d %s", rec.Code, rec.Body.String())
	}
	dm2 := body.Data.(map[string]any)
	if toInt(dm2["duration_sec"]) != 300 || toString(dm2["language"]) != "zh" {
		t.Fatalf("时长钳位或默认语种异常: %+v", dm2)
	}

	// 3. rewrite 模式 + 纯文本返回自动补齐 [Verse]/[Chorus] 结构标签
	rec, body = doJSONReq(env.router, http.MethodPost, "/music/generate-lyrics", env.creatorToken, map[string]any{
		"mode": "rewrite", "existing_lyrics": "旧草稿歌词", "duration_sec": 15,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("润色模式失败: %d %s", rec.Code, rec.Body.String())
	}
	dm3 := body.Data.(map[string]any)
	if toInt(dm3["duration_sec"]) != 30 || !strings.Contains(toString(dm3["lyrics"]), "[Verse]") || !strings.Contains(toString(dm3["lyrics"]), "[Chorus]") {
		t.Fatalf("纯文本容错兜底未自动补齐结构标签或 30s 下限钳位失败: %+v", dm3)
	}
}
