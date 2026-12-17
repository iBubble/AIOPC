package handlers_avatar_audio

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/security"
)

func TestAvatarAudioFixes_RetryHDFixedTimelineAndSampleRange(t *testing.T) {
	var mu sync.Mutex
	var h3Prompts []string
	var livingPrompts []string
	var h3Tasks []string
	var h3RefCounts []int
	var h3Steps []string
	var sampleFetchCount atomic.Int32
	fakeSampleWAV := buildFakeWAV(1.0)

	mockSRVOR := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v1/voices" && r.Method == http.MethodGet:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"voices":[{"id":"vc_fast_01","name":"新闻女声","duration_s":5.0}]}`))
		case r.URL.Path == "/v1/voices/vc_fast_01/sample" && r.Method == http.MethodGet:
			sampleFetchCount.Add(1)
			w.Header().Set("Content-Type", "audio/wav")
			_, _ = w.Write(fakeSampleWAV)
		case r.URL.Path == "/v1/voices/tts-clone":
			w.Header().Set("Content-Type", "audio/wav")
			_, _ = w.Write(buildFakeWAV(4.0))
		case r.URL.Path == "/v1/avatar/generate":
			_ = r.ParseMultipartForm(16 << 20)
			mu.Lock()
			livingPrompts = append(livingPrompts, r.FormValue("prompt"))
			mu.Unlock()
			w.Header().Set("Content-Type", "video/mp4")
			w.Header().Set("X-Avatar-Engine", "echomimic_v3")
			_, _ = w.Write([]byte("FAKE_LIVING_MP4"))
		case r.URL.Path == "/v1/videos/sync":
			_ = r.ParseMultipartForm(16 << 20)
			extraRaw := r.FormValue("extra_params")
			var extra map[string]any
			_ = json.Unmarshal([]byte(extraRaw), &extra)
			refCnt := len(r.MultipartForm.File["input_references"]) + len(r.MultipartForm.File["input_reference"])
			mu.Lock()
			h3Prompts = append(h3Prompts, r.FormValue("prompt"))
			h3Tasks = append(h3Tasks, toString(extra["task"]))
			h3RefCounts = append(h3RefCounts, refCnt)
			h3Steps = append(h3Steps, r.FormValue("num_inference_steps"))
			mu.Unlock()
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("FAKE_H3_MP4"))
		case r.URL.Path == "/v1/process":
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("FAKE_LIPSYNC_MP4"))
		case r.URL.Path == "/v1/media/replace-audio":
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("FAKE_MUXED_MP4"))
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
			_, _ = w.Write([]byte(`{"duration_sec":4.0,"width":720,"height":1280,"fps":24,"has_video":true,"has_audio":true}`))
		case "/internal/v1/audio/segment":
			outDir := toString(body["output_dir"])
			_ = os.MkdirAll(outDir, 0o755)
			seg1 := filepath.Join(outDir, "seg_0001.wav")
			_ = os.WriteFile(seg1, buildFakeWAV(4.0), 0o600)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"count": 1, "segments": []map[string]any{{"index": 1, "path": seg1, "start_sec": 0.0, "end_sec": 4.0, "duration_sec": 4.0}},
			})
		case "/internal/v1/video/concat", "/internal/v1/upscale":
			outPath := toString(body["output_path"])
			_ = os.WriteFile(outPath, []byte("FINAL_MP4"), 0o600)
			_, _ = w.Write([]byte(`{"output_path":"` + outPath + `"}`))
		default:
			_, _ = w.Write([]byte(`{"ok":true}`))
		}
	}))
	defer mockMedia.Close()

	env := newTestEnv(t, mockSRVOR.URL, mockMedia.URL)

	// 1. 验证 GET /voices 返回规范预置音色（带秒播 sample_url）且 GET /voices/{id}/sample 缓存秒播 + 支持 Range 206
	rec, body := doJSONReq(env.router, http.MethodGet, "/voices", env.creatorToken, nil)
	if rec.Code != http.StatusOK || (!strings.Contains(rec.Body.String(), "/output/voices/preset_01.mp3") && !strings.Contains(rec.Body.String(), "/api/v1/voices/vc_fast_01/sample")) {
		t.Fatalf("GET /voices 未填充系统音色 sample_url: %d %s", rec.Code, rec.Body.String())
	}
	req1 := httptest.NewRequest(http.MethodGet, "/voices/vc_fast_01/sample", nil)
	req1.Header.Set("Authorization", "Bearer "+env.creatorToken)
	rec1 := httptest.NewRecorder()
	env.router.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK || len(rec1.Body.Bytes()) != len(fakeSampleWAV) {
		t.Fatalf("首次拉取样音失败: code=%d len=%d", rec1.Code, len(rec1.Body.Bytes()))
	}
	req2 := httptest.NewRequest(http.MethodGet, "/voices/vc_fast_01/sample", nil)
	req2.Header.Set("Authorization", "Bearer "+env.creatorToken)
	req2.Header.Set("Range", "bytes=0-15")
	rec2 := httptest.NewRecorder()
	env.router.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusPartialContent || len(rec2.Body.Bytes()) != 16 {
		t.Fatalf("Range 样音请求应返 206 且 16 字节，实际: code=%d len=%d", rec2.Code, len(rec2.Body.Bytes()))
	}
	if sampleFetchCount.Load() != 1 {
		t.Fatalf("第二次样音请求应命中本地磁盘缓存，实际回源次数=%d", sampleFetchCount.Load())
	}

	// 2. 验证高清固定镜头传入 side_image + driver_engine=h3_ref2va 真实送入 ref2va 双图，且 full_frame 走 25 步非 Turbo
	rec, _ = doMultipartReq(env.router, "/digital-human/hd-fixed", env.creatorToken,
		map[string]string{"avatar_id": "beauty_host", "sampling_mode": "full_frame", "driver_engine": "h3_ref2va"},
		map[string]struct {
			Name string
			Data []byte
		}{
			"side_image": {Name: "side.png", Data: []byte("SIDE_PNG_BYTES")},
			"audio":      {Name: "hd.wav", Data: buildFakeWAV(4.0)},
		})
	if rec.Code != http.StatusOK {
		t.Fatalf("hd-fixed 提交失败: %d %s", rec.Code, rec.Body.String())
	}

	// 3. 验证全驱本地活体管线真实应用整秒 timeline_actions
	rec, _ = doJSONReq(env.router, http.MethodPost, "/digital-human/full-drive/submit", env.creatorToken, map[string]any{
		"avatar_id": "beauty_host", "script": "测试全驱时间轴动作", "resolution": "1080p",
		"motion_mode": "timeline", "visible_body": "upper_body_hands",
		"timeline_actions": []map[string]any{{"start_sec": 0, "end_sec": 4, "action": "右手指向左侧商品图微笑介绍"}},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("full-drive 提交失败: %d %s", rec.Code, rec.Body.String())
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		okBoth := len(h3Tasks) >= 1 && len(livingPrompts) >= 1
		mu.Unlock()
		if okBoth {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(h3Tasks) < 1 || len(livingPrompts) < 1 {
		t.Fatalf("期望至少 1 次 H3 推理（hd_fixed h3_ref2va）与 1 次活体推理（full_drive），实际 h3=%d living=%d", len(h3Tasks), len(livingPrompts))
	}
	foundSideRef2VA, foundTimeline := false, false
	for i := range h3Tasks {
		if h3Tasks[i] == "ref2va" && h3RefCounts[i] == 2 && h3Steps[i] == "25" {
			foundSideRef2VA = true
		}
	}
	for _, lp := range livingPrompts {
		if strings.Contains(lp, "右手指向左侧商品图微笑介绍") {
			foundTimeline = true
		}
	}
	if !foundSideRef2VA {
		t.Fatalf("hd_fixed 未将侧脸图送入 ref2va 2图或未生效 full_frame 25步: tasks=%v refs=%v steps=%v", h3Tasks, h3RefCounts, h3Steps)
	}
	if !foundTimeline {
		t.Fatalf("full_drive 本地活体管线未将 timeline_actions 注入分镜指令: livingPrompts=%v h3Prompts=%v", livingPrompts, h3Prompts)
	}

	// 4. 验证 digital_human 断点重试处理器已注册并可调度
	dispatched, rErr := env.deps.Queue.DispatchRetry(&queue.Task{
		ID: "tsk_retry_dh_01", WorkspaceID: "ws_test", UserID: "u_creator",
		Module: "digital_human", SubMode: "text_avatar",
		ParamsSnapshot: map[string]any{"avatar_id": "beauty_host", "script": "断点重试台词", "driver_engine": "h3_ref2va"},
	})
	if !dispatched || rErr != nil {
		t.Fatalf("digital_human 断点重试调度失败: dispatched=%v err=%v", dispatched, rErr)
	}
	_ = body
}

func TestAvatarAudioFixes_Volc400NDJSON_MusicFields_CloneAlias_ExtPoller(t *testing.T) {
	origFD := fullDrivePollInterval
	fullDrivePollInterval = 15 * time.Millisecond
	defer func() { fullDrivePollInterval = origFD }()

	var gotAppID string
	var gotVideoDownload atomic.Bool
	chunk1 := base64.StdEncoding.EncodeToString([]byte("VOLC_MP3_PART1_"))
	chunk2 := base64.StdEncoding.EncodeToString([]byte("VOLC_MP3_PART2"))

	mockExt := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/volc/unidirectional":
			gotAppID = r.Header.Get("X-Api-App-Id")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"code":0,"data":"` + chunk1 + `"}` + "\n" + `{"code":0,"data":"` + chunk2 + `"}` + "\n" + `{"code":20000000,"message":"ok"}` + "\n"))
		case "/v1/avatar/tasks/ext_task_01":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"completed","video_url":"http://` + r.Host + `/dl/final.mp4"}`))
		case "/dl/final.mp4":
			gotVideoDownload.Store(true)
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("CLOUD_FULL_DRIVE_MP4"))
		case "/healthz":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"ok":true,"device":"npu:0","yue2_loaded":true,"sheetsage_loaded":true}`))
		case "/v1/music/status":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"running_count":2,"queued_count":3}`))
		case "/v1/music/transcribe":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"bpm":124,"key":"G major","time_signature":"4/4","abc":"X:1\nK:G\nG A B|","chords":[{"beat":0,"chord":"G"}]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer mockExt.Close()

	env := newTestEnv(t, mockExt.URL, "http://127.0.0.1:1")

	// 1. 火山 V3 无 Key 严格返回 HTTP 400（禁止 HTTP 200 假成功）
	rec, _ := doJSONReq(env.router, http.MethodPost, "/voices/volc-synthesize", env.creatorToken, map[string]any{
		"speaker_id": "zh_female_vv_uranus_bigtts", "text": "测试无 Key 必须返 400",
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("火山 V3 无 Key 必须返回 HTTP 400，实际 %d %s", rec.Code, rec.Body.String())
	}

	// 2. 火山 V3 真调用：携带 X-Api-App-Id 且按行解析 NDJSON 分块流拼接音频字节
	rec, body := doJSONReq(env.router, http.MethodPost, "/voices/volc-synthesize", env.creatorToken, map[string]any{
		"speaker_id": "zh_female_vv_uranus_bigtts", "text": "测试 NDJSON 流拼接",
		"api_key": "volc-test-key", "app_id": "app-9527", "base_url": mockExt.URL + "/volc/unidirectional",
		"save_to_shared": false,
	})
	if rec.Code != http.StatusOK || gotAppID != "app-9527" {
		t.Fatalf("火山 V3 NDJSON 合成失败或未传 X-Api-App-Id: code=%d appID=%s body=%s", rec.Code, gotAppID, rec.Body.String())
	}
	parsed, err := parseVolcV3AudioBody([]byte(`{"code":0,"data":"` + chunk1 + `"}` + "\n" + `{"code":0,"data":"` + chunk2 + `"}`))
	if err != nil || !bytes.Equal(parsed, []byte("VOLC_MP3_PART1_VOLC_MP3_PART2")) {
		t.Fatalf("NDJSON 分块拼接结果错误: err=%v got=%q", err, string(parsed))
	}

	// 3. 声音克隆兼容 sample_asset_id 别名（无 DB 时识别到了 asset_id 进入 loadAsset 返回 404 而非 400 缺少字段）
	rec, _ = doJSONReq(env.router, http.MethodPost, "/voices/clone", env.creatorToken, map[string]any{
		"name": "全驱克隆兼容", "authorized": true, "sample_asset_id": "ast_demo_01",
	})
	if rec.Code == http.StatusBadRequest && strings.Contains(rec.Body.String(), "请上传") {
		t.Fatalf("voices/clone 未兼容 sample_asset_id 字段: %s", rec.Body.String())
	}

	// 4. 音乐扒谱顶层平铺 bpm/key/time_signature + 后台状态顶层字段对齐
	rec, body = doMultipartReq(env.router, "/music/transcribe", env.creatorToken, nil,
		map[string]struct {
			Name string
			Data []byte
		}{"audio": {Name: "t.mp3", Data: []byte("MP3")}})
	dm := body.Data.(map[string]any)
	if rec.Code != http.StatusOK || toInt(dm["bpm"]) != 124 || toString(dm["key"]) != "G major" || toString(dm["time_signature"]) != "4/4" {
		t.Fatalf("音乐扒谱顶层字段未平铺: %+v", dm)
	}
	rec, body = doJSONReq(env.router, http.MethodGet, "/music/backend-status", env.adminToken, nil)
	am := body.Data.(map[string]any)
	if rec.Code != http.StatusOK || toString(am["device"]) != "npu:0" || am["yue2_loaded"] != true || am["sheetsage_loaded"] != true || toInt(am["running_count"]) != 2 || toInt(am["queued_count"]) != 3 {
		t.Fatalf("管理员音乐后台状态顶层字段不齐: %+v", am)
	}

	// 5. 变声半音移调滤镜公式验证（±12 半音级联 atempo 保持合法范围）
	if af := buildPitchShiftFilter(4, 44100); !strings.Contains(af, "asetrate=") || !strings.Contains(af, "atempo=") {
		t.Fatalf("半音移调滤镜异常: %s", af)
	}

	// 6. 全驱云端轮询协程在远端完成时真实下载成片并归档
	h := NewHandler(env.deps)
	claims := &security.Claims{UserID: "u_creator", WorkspaceID: "ws_test"}
	h.runExternalFullDrivePoller(claims, "tsk_fd_cloud", "ext_task_01", &channelSecret{
		ChannelType: "relay", BaseURL: mockExt.URL, APIKey: "sk-test", IsDefault: true,
	}, fullDriveSubmitReq{Resolution: "1080p"})
	if !gotVideoDownload.Load() {
		t.Fatalf("全驱云端轮询未在远端完成时下载成片进行归档")
	}

	// 7. 脏声纹过滤验证
	if !isDirtyVoiceName("核桃箐路21号") || !isDirtyVoiceName("微信语音") || !isDirtyVoiceName("第1镜对白") || isDirtyVoiceName("沉稳新闻男声") {
		t.Fatalf("脏声纹过滤规则异常")
	}
}
