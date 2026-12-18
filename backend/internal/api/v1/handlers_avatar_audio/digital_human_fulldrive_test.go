package handlers_avatar_audio

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestDigitalHumanMode6FullDriveStudio(t *testing.T) {
	var gotUpscale atomic.Bool

	mockSRVOR := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/voices":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"voices":[{"id":"vc_studio","name":"主播音色"}]}`))
		case "/v1/voices/tts-clone":
			w.Header().Set("Content-Type", "audio/wav")
			_, _ = w.Write(buildFakeWAV(4.0))
		case "/v1/avatar/generate":
			w.Header().Set("Content-Type", "video/mp4")
			w.Header().Set("X-Avatar-Engine", "wan22_s2v")
			_, _ = w.Write([]byte("LIVING_FULLDRIVE_MP4"))
		case "/v1/videos/sync":
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("H3_BASE_MP4"))
		case "/v1/process":
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("DITTO_MP4"))
		case "/v1/media/replace-audio":
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("DITTO_MUXED_MP4"))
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
			_, _ = w.Write([]byte(`{"duration_sec":4.0,"width":768,"height":1024,"fps":24,"has_video":true,"has_audio":true}`))
		case "/internal/v1/audio/segment":
			outDir := toString(body["output_dir"])
			_ = os.MkdirAll(outDir, 0o755)
			seg1 := filepath.Join(outDir, "seg_0001.wav")
			_ = os.WriteFile(seg1, buildFakeWAV(4.0), 0o600)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"count": 1, "segments": []map[string]any{{"index": 1, "path": seg1, "start_sec": 0.0, "end_sec": 4.0, "duration_sec": 4.0}},
			})
		case "/internal/v1/template/render":
			outPath := toString(body["output_path"])
			_ = os.WriteFile(outPath, []byte("BASE_MP4"), 0o600)
			_, _ = w.Write([]byte(`{"output_path":"` + outPath + `"}`))
		case "/internal/v1/video/concat":
			outPath := toString(body["output_path"])
			_ = os.WriteFile(outPath, []byte("MERGED_MP4"), 0o600)
			_, _ = w.Write([]byte(`{"output_path":"` + outPath + `"}`))
		case "/internal/v1/upscale":
			gotUpscale.Store(true)
			outPath := toString(body["output_path"])
			_ = os.WriteFile(outPath, []byte("UPSCALED_2K_MP4"), 0o600)
			_, _ = w.Write([]byte(`{"output_path":"` + outPath + `"}`))
		default:
			_, _ = w.Write([]byte(`{"ok":true}`))
		}
	}))
	defer mockMedia.Close()

	env := newTestEnv(t, mockSRVOR.URL, mockMedia.URL)

	// 1. GET /digital-human/public-avatars：加载 assets/characters/avatars.json 全部 16 位真实主播形象
	rec, body := doJSONReq(env.router, http.MethodGet, "/digital-human/public-avatars", env.creatorToken, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET public-avatars 失败: %d %s", rec.Code, rec.Body.String())
	}
	if toInt(body.Data.(map[string]any)["total"]) != 16 {
		t.Fatalf("期望加载 16 位公共主播，实际: %+v", body.Data)
	}

	// 2. POST /digital-human/custom-roles：上传照片自动签发 HMAC 公网直链 /media/s/{token}/{filename}
	rec, body = doMultipartReq(env.router, "/digital-human/custom-roles", env.creatorToken,
		map[string]string{"name": "品牌主理人", "scene_desc": "简约会议室"},
		map[string]struct {
			Name string
			Data []byte
		}{"image": {Name: "host.png", Data: []byte("FAKE_PNG_DATA")}})
	if rec.Code != http.StatusOK {
		t.Fatalf("创建自定义角色失败: %d %s", rec.Code, rec.Body.String())
	}
	pubURL := toString(body.Data.(map[string]any)["public_image_url"])
	if !strings.Contains(pubURL, "/media/s/") {
		t.Fatalf("未生成 HMAC 签名公网直链: %s", pubURL)
	}

	// 3. PUT & GET /digital-human/channels：AES-256-GCM 加密且仅返回脱敏掩码（绝无明文）
	plainSecret := "sk-super-secret-avatar-key-987654"
	rec, body = doJSONReq(env.router, http.MethodPut, "/digital-human/channels", env.creatorToken, map[string]any{
		"channel_type": "main", "base_url": "https://a.apivip.vip", "api_key": plainSecret, "is_default": true,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("保存全驱渠道失败: %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), plainSecret) {
		t.Fatalf("严重安全违规：接口响应泄露明文 API Key!")
	}
	if !strings.Contains(rec.Body.String(), "sk-s****7654") {
		t.Fatalf("未返回标准脱敏掩码: %s", rec.Body.String())
	}

	// 4. POST /digital-human/full-drive/submit：校验自定义时间轴、泰语 MMS 提示与无外键自动路由本地全驱管线
	rec, _ = doJSONReq(env.router, http.MethodPost, "/digital-human/full-drive/submit", env.creatorToken, map[string]any{
		"avatar_id": "beauty_host", "script": "测试非法时间轴", "resolution": "1080p",
		"motion_mode": "timeline", "timeline_actions": []map[string]any{{"start_sec": 5, "end_sec": 3, "action": "挥手"}},
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("非法时间轴应返回 400，实际 %d", rec.Code)
	}

	rec, body = doJSONReq(env.router, http.MethodPost, "/digital-human/full-drive/submit", env.creatorToken, map[string]any{
		"avatar_id": "bilingual_founder", "script": "你好世界 [th] Sawasdee",
		"languages": []string{"zh", "en", "th"}, "resolution": "2k",
		"motion_mode": "timeline", "visible_body": "upper_body_hands",
		"timeline_actions": []map[string]any{{"start_sec": 0, "end_sec": 5, "action": "自然微笑介绍"}},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("全驱本地路由提交失败: %d %s", rec.Code, rec.Body.String())
	}
	fdData := body.Data.(map[string]any)
	if fdData["engine"] != "local_full_drive" {
		t.Fatalf("未优雅路由至本地全驱引擎: %+v", fdData)
	}
	if !strings.Contains(toString(fdData["thai_mms_notice"]), "MMS") {
		t.Fatalf("未返回泰语 MMS 非商业提示: %+v", fdData)
	}
	remoteID := toString(fdData["remote_task_id"])

	// 5. GET /digital-human/full-drive/tasks/{remote_id} 反查
	rec, _ = doJSONReq(env.router, http.MethodGet, "/digital-human/full-drive/tasks/"+remoteID, env.creatorToken, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("反查全驱任务失败: %d %s", rec.Code, rec.Body.String())
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && !gotUpscale.Load() {
		time.Sleep(25 * time.Millisecond)
	}
	if !gotUpscale.Load() {
		t.Fatalf("本地全驱 2K 管线未触发 media-worker /internal/v1/upscale 分辨率增强")
	}
}
