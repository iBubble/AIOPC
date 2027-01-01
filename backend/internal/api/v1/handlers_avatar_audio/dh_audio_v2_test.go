package handlers_avatar_audio

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func TestWaveB_DHAudioStressAndEdgeCases(t *testing.T) {
	var chatBatches atomic.Int32
	mockSRVOR := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/chat/completions":
			n := chatBatches.Add(1)
			w.Header().Set("Content-Type", "application/json")
			if n == 1 {
				_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"actions\":[{\"line_id\":\"L01\",\"text\":\"微笑点头看着镜头\"},{\"line_id\":\"L06\",\"text\":\"眼神聚焦温和表达\"}]}"}}]}`))
			} else {
				_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"actions\":[{\"line_id\":\"L38\",\"text\":\"微微颔首收尾致意\"}]}"}}]}`))
			}
		case "/v1/music/generate":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"task_id":"yue2_job_1","status":"queued"}`))
		case "/volc/ndjson":
			w.Header().Set("Content-Type", "text/event-stream")
			p1 := base64.StdEncoding.EncodeToString([]byte("ID3_PART1_"))
			p2 := base64.StdEncoding.EncodeToString([]byte("PART2_END"))
			_, _ = w.Write([]byte("data: {\"code\":0,\"data\":\"" + p1 + "\"}\n\n" +
				"data: {\"code\":0,\"audio\":\"" + p2 + "\"}\n\n" +
				"data: [DONE]\n\n"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer mockSRVOR.Close()

	env := newTestEnv(t, mockSRVOR.URL, "http://127.0.0.1:1")

	// 1. 全驱 Local-First：显式选 main 无密钥返 400；本地 default 正常排队（不依赖外部 Key）
	recNoKey, _ := doJSONReq(env.router, http.MethodPost, "/digital-human/full-drive/submit", env.creatorToken, map[string]any{
		"channel_type": "main", "script": "你好", "resolution": "1080p", "image_url": "https://cdn.example.com/a.png",
	})
	if recNoKey.Code != http.StatusBadRequest {
		t.Fatalf("未配密钥显式选 main 通道应返 400，实际 %d", recNoKey.Code)
	}
	recLocal, envLocal := doJSONReq(env.router, http.MethodPost, "/digital-human/full-drive/submit", env.creatorToken, map[string]any{
		"script": "全本地驱动测试文案", "resolution": "1080p", "image_url": "https://cdn.example.com/host.png",
	})
	if recLocal.Code != http.StatusOK || toString(envLocal.Data.(map[string]any)["task_id"]) == "" {
		t.Fatalf("默认 local 全驱提交失败: %d %s", recLocal.Code, recLocal.Body.String())
	}

	// 2. match-actions 45 行超长台词无音频兜底 + 分 2 批调 LLM + 相邻 >=5s
	var lines []string
	for i := 1; i <= 45; i++ {
		lines = append(lines, fmt.Sprintf("第%d句口播测试内容。", i))
	}
	recAct, envAct := doJSONReq(env.router, http.MethodPost, "/digital-human/full-drive/match-actions", env.creatorToken, map[string]any{
		"script": strings.Join(lines, ""), "visibility": "head_shoulders",
	})
	if recAct.Code != http.StatusOK || chatBatches.Load() != 2 {
		t.Fatalf("45行台词分批 match-actions 异常: code=%d batches=%d body=%s", recAct.Code, chatBatches.Load(), recAct.Body.String())
	}
	acts := envAct.Data.(map[string]any)["actions"].([]any)
	for i := 1; i < len(acts); i++ {
		prev := toInt(acts[i-1].(map[string]any)["start_sec"])
		cur := toInt(acts[i].(map[string]any)["start_sec"])
		if cur-prev < 5 {
			t.Fatalf("动作间隔必须 >=5s: prev=%d cur=%d", prev, cur)
		}
	}

	// 3. 音乐生成返回 actual_style（自动净化人声描述）
	recMus, envMus := doJSONReq(env.router, http.MethodPost, "/music/generate", env.creatorToken, map[string]any{
		"title": "纯乐测试", "style": "古筝、空灵女声、竹笛", "instrumental": true, "duration_sec": 30,
	})
	if recMus.Code != http.StatusOK {
		t.Fatalf("POST /music/generate 失败: %d %s", recMus.Code, recMus.Body.String())
	}
	actualStyle := toString(envMus.Data.(map[string]any)["actual_style"])
	if !strings.Contains(actualStyle, "instrumental") || strings.Contains(actualStyle, "女声") {
		t.Fatalf("actual_style 未净化人声或丢失纯器乐标签: %q", actualStyle)
	}

	// 4. 火山 V3：未配 Key 返 400 + NDJSON 多帧 Base64 拼接 + 8 协程并发查 94 目录无 race
	recUnconf, _ := doJSONReq(env.router, http.MethodPost, "/voices/volc-synthesize", env.creatorToken, map[string]any{
		"speaker_id": "zh_female_vv_uranus_bigtts", "text": "未配置测试",
	})
	if recUnconf.Code != http.StatusBadRequest {
		t.Fatalf("未配火山 Key 且无 fallback_local 必须返 400，实际 %d", recUnconf.Code)
	}
	recND, envND := doJSONReq(env.router, http.MethodPost, "/voices/volc-synthesize", env.creatorToken, map[string]any{
		"speaker_id": "zh_female_vv_uranus_bigtts", "text": "分块流测试",
		"api_key": "vk_test", "base_url": mockSRVOR.URL + "/volc/ndjson", "save_to_shared": false,
	})
	if recND.Code != http.StatusOK {
		t.Fatalf("火山 NDJSON 合成失败: %d %s", recND.Code, recND.Body.String())
	}
	assetID := toString(envND.Data.(map[string]any)["asset_id"])
	if assetID == "" {
		t.Fatalf("缺少合成资产 ID")
	}
	foundVoiceBytes := ""
	rootPath, _ := env.deps.Storage.SafePath("assets/ws_test/voice")
	_ = filepath.Walk(rootPath, func(p string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() && strings.HasSuffix(p, ".mp3") {
			if b, rErr := os.ReadFile(p); rErr == nil {
				foundVoiceBytes = string(b)
			}
		}
		return nil
	})
	if foundVoiceBytes != "ID3_PART1_PART2_END" {
		t.Fatalf("NDJSON 分块拼接落盘字节异常: got=%q", foundVoiceBytes)
	}

	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			q := "/voices/volc-catalog?dialect=四川话&tts_version=2.0"
			if idx%2 == 1 {
				q = "/voices/volc-catalog?q=粤语"
			}
			rc, bd := doJSONReq(env.router, http.MethodGet, q, env.creatorToken, nil)
			if rc.Code != http.StatusOK || toInt(bd.Data.(map[string]any)["catalog_total"]) != 94 {
				t.Errorf("并发查火山目录失败: code=%d body=%v", rc.Code, bd.Message)
			}
		}(g)
	}
	wg.Wait()
}
