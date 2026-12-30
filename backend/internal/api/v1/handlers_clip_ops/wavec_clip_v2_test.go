package handlers_clip_ops

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/srvor"
	"github.com/ai-opc/opc-server/internal/sse"
	"github.com/go-chi/chi/v5"
)

func TestWaveC_ClipV2_RoutesAuthAndModesRanges(t *testing.T) {
	deps, tok := buildTestDeps(t, "", "")
	r := chi.NewRouter()
	RegisterRoutes(r, deps)

	protectedRoutes := [][2]string{
		{http.MethodPatch, "/clips/projects/clp_1"},
		{http.MethodPost, "/clips/projects/clp_1/candidates/merge"},
		{http.MethodPost, "/clips/candidates/cnd_1/split"},
		{http.MethodDelete, "/clips/candidates/cnd_1"},
		{http.MethodPost, "/clips/projects/clp_1/versions/ver_1/restore"},
		{http.MethodPost, "/clips/projects/clp_1/export/srt"},
		{http.MethodPost, "/clips/projects/clp_1/export/clean"},
		{http.MethodGet, "/clips/analytics/ana_1"},
		{http.MethodPost, "/clips/analytics/ana_1/diagnose"},
		{http.MethodPost, "/drama/projects/drm_1/characters/import"},
	}
	for _, rt := range protectedRoutes {
		reqNoAuth := httptest.NewRequest(rt[0], rt[1], nil)
		recNoAuth := httptest.NewRecorder()
		r.ServeHTTP(recNoAuth, reqNoAuth)
		if recNoAuth.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s 未携带 Token 期望 401，实际 %d", rt[0], rt[1], recNoAuth.Code)
		}
		reqAuth := httptest.NewRequest(rt[0], rt[1], strings.NewReader(`{}`))
		reqAuth.Header.Set("Authorization", "Bearer "+tok)
		recAuth := httptest.NewRecorder()
		r.ServeHTTP(recAuth, reqAuth)
		if recAuth.Code == http.StatusNotFound || recAuth.Code == http.StatusMethodNotAllowed {
			t.Fatalf("%s %s 路由未正确挂载，返回 %d", rt[0], rt[1], recAuth.Code)
		}
	}

	modeCases := map[string]string{
		"":                     "single_replay_slice",
		"single_replay":        "single_replay_slice",
		"single_replay_slice":  "single_replay_slice",
		"multi_replay":         "multi_replay_best",
		"multi_replay_best":    "multi_replay_best",
		"multi_asset":          "multi_asset_assemble",
		"multi_asset_assemble": "multi_asset_assemble",
	}
	for raw, want := range modeCases {
		got, ok := normalizeClipMode(raw)
		if !ok || got != want {
			t.Fatalf("normalizeClipMode(%q) 期望 (%q,true)，实际 (%q,%v)", raw, want, got, ok)
		}
	}
	if _, ok := normalizeClipMode("invalid_mode"); ok {
		t.Fatalf("非法处理模式应被拒绝")
	}

	for _, fm := range []string{"keep_full", "crop_fill", "face_track", "portrait_follow", "dual_split"} {
		if got, ok := normalizeFramingMode(fm); !ok || got != fm {
			t.Fatalf("normalizeFramingMode(%q) 失败: %q %v", fm, got, ok)
		}
	}
	if _, ok := normalizeFramingMode("unknown_crop"); ok {
		t.Fatalf("非法构图策略应被拒绝")
	}

	ranges, minSF, maxEF, err := normalizeCandidateRanges([]CandidateRangeItem{
		{StartSec: 1.0, EndSec: 3.0, FramingMode: "face_track", Volume: 8.0, Label: "开头"},
		{ID: "rng_b", StartFrame: 120, EndFrame: 210, FramingMode: "dual_split", Volume: 0.75},
	}, 30.0, "keep_full", "ast_primary", 0, 0)
	if err != nil || len(ranges) != 2 || minSF != 30 || maxEF != 210 {
		t.Fatalf("多区间规范化异常: ranges=%+v min=%d max=%d err=%v", ranges, minSF, maxEF, err)
	}
	if ranges[0].Volume != 4.0 || ranges[0].StartFrame != 30 || ranges[1].AssetID != "ast_primary" {
		t.Fatalf("区间音量封顶或时间换算异常: %+v", ranges)
	}
	if _, _, _, err := normalizeCandidateRanges([]CandidateRangeItem{{StartFrame: 100, EndFrame: 90}}, 30.0, "keep_full", "", 0, 0); err == nil {
		t.Fatalf("出点帧 <= 入点帧的无效区间应报错")
	}
}

func TestWaveC_ClipV2_LocalFirstAnalysisRiskHighlightAndMulticam(t *testing.T) {
	var mu sync.Mutex
	var llmModels []string
	srvorMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/subtitles/extract":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"source":       "srvor_whisper",
				"duration_sec": 12.0,
				"cues": []map[string]any{
					{"start_sec": 0.0, "end_sec": 4.0, "text": "这款精华全网最低绝对好用"},
					{"start_sec": 4.2, "end_sec": 9.0, "text": "每天早晚坚持护理肌肤状态"},
				},
				"words": []map[string]any{
					{"word": "全网最低", "start_sec": 1.0, "end_sec": 2.0},
					{"word": "坚持护理", "start_sec": 5.0, "end_sec": 6.5},
				},
			})
		case "/v1/chat/completions":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			llmModels = append(llmModels, strFromAny(body["model"]))
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"model": "qwen3.8-27b",
				"choices": []map[string]any{{
					"message": map[string]any{
						"content": `[{"title":"黄金钩子切段","segment_type":"golden_hook","highlight_reason":"开场价格痛点抓人","start_sec":0.0,"end_sec":5.0,"semantic_score":0.91,"risk_words":[{"word":"精华","category":"自定义词","suggestion":"替换为护肤液"}]}]`,
					},
				}},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srvorMock.Close()

	mwMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/internal/v1/audio/sync-offset" {
			_ = json.NewEncoder(w).Encode(map[string]any{"offset_ms": 142.5, "confidence": 0.94, "is_valid": true})
			return
		}
		http.NotFound(w, r)
	}))
	defer mwMock.Close()

	deps, _ := buildTestDeps(t, mwMock.URL, srvorMock.URL)
	deps.Config.SRVOR.SubtitleURL = srvorMock.URL
	deps.SRVOR = srvor.NewClient(deps.Config.SRVOR)
	broker := sse.NewBroker(nil)
	deps.SSE = broker
	deps.Queue = queue.NewManager(nil, broker)

	cues := []SubtitleCueItem{
		{Index: 1, StartSec: 0.0, EndSec: 4.0, Text: "这款精华全网最低绝对好用"},
		{Index: 2, StartSec: 4.2, EndSec: 9.0, Text: "每天早晚坚持护理肌肤状态"},
	}
	cands, usedModel, engine := analyzeHighlightCandidatesV2(
		context.Background(), deps, "ws_test", "single_replay_slice", "golden_hook", "精华",
		30, 3, "ast_1", 30.0, cues, false,
	)
	if engine != "srvor_local" || usedModel != "qwen3.8-27b" || len(cands) != 1 {
		t.Fatalf("Local-First 分析结果异常: engine=%s model=%s len=%d", engine, usedModel, len(cands))
	}
	if len(cands[0].SubtitleCues) == 0 || !cands[0].SubtitleCues[0].HasRisk || cands[0].SubtitleCues[0].HighlightColor != "yellow" {
		t.Fatalf("风险词标黄未触发: %+v", cands[0].SubtitleCues)
	}
	if len(cands[0].RiskWords) < 3 || len(cands[0].Ranges) != 1 || cands[0].Ranges[0].AssetID != "ast_1" {
		t.Fatalf("风险词集合或默认 ranges_json 异常: risks=%+v ranges=%+v", cands[0].RiskWords, cands[0].Ranges)
	}
	words := extractWordTimestampsFromASR(map[string]any{
		"words": []map[string]any{{"word": "全网最低", "start_sec": 1.0, "end_sec": 2.0}},
	}, cands[0].SubtitleCues, cands)
	if len(words) != 1 || !words[0].IsHighlight || words[0].RiskLevel != "yellow" {
		t.Fatalf("词级时间戳高光与标黄标注异常: %+v", words)
	}

	tmpDir := t.TempDir()
	cam1 := filepath.Join(tmpDir, "cam1.mp4")
	cam2 := filepath.Join(tmpDir, "cam2.mp4")
	_ = os.WriteFile(cam1, []byte("fake-mp4-cam1"), 0o644)
	_ = os.WriteFile(cam2, []byte("fake-mp4-cam2"), 0o644)

	taskID := "tsk_clip_wavec_1"
	subReady := make(chan struct{})
	sseSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		broker.ServeHTTP(w, r, sse.TaskChannel(taskID))
	}))
	defer sseSrv.Close()

	resp, err := http.Get(sseSrv.URL)
	if err != nil {
		t.Fatalf("连接任务 SSE 频道失败: %v", err)
	}
	defer resp.Body.Close()
	close(subReady)
	<-subReady

	executeClipAnalysis(deps, "ws_test", "clp_1", taskID, "multi_asset_assemble", "golden_hook",
		[]clipSourceAssetReq{{Role: "primary", MediaPath: cam1}, {Role: "demo", MediaPath: cam2}},
		nil, "zh", "精华", 30, 2, true, false)

	// 读取服务端 SSE 流直至收到 task.completed 终态帧
	buf := make([]byte, 32*1024)
	var sseCollected strings.Builder
	for !strings.Contains(sseCollected.String(), "task.completed") {
		n, rErr := resp.Body.Read(buf)
		if n > 0 {
			sseCollected.Write(buf[:n])
		}
		if rErr != nil {
			break
		}
	}
	sseStr := sseCollected.String()
	if !strings.Contains(sseStr, "task.completed") || !strings.Contains(sseStr, `"offset_ms":142.5`) || !strings.Contains(sseStr, `"engine":"srvor_local"`) {
		t.Fatalf("executeClipAnalysis SSE 终态载荷缺少多机位偏移或 Local-First 标识: %s", sseStr)
	}
}

func TestWaveC_ClipV2_VersionDiffEditRenderAndTimelineExport(t *testing.T) {
	prevCands := []map[string]any{
		{"id": "cnd_1", "title": "开头钩子", "framing_mode": "keep_full", "approval_status": "pending", "start_frame": 0, "end_frame": 150},
		{"id": "cnd_2", "title": "冗余过场", "framing_mode": "keep_full", "approval_status": "rejected", "start_frame": 150, "end_frame": 300},
	}
	currCands := []map[string]any{
		{"id": "cnd_1", "title": "开头钩子", "framing_mode": "face_track", "approval_status": "approved", "start_frame": 0, "end_frame": 150, "review_notes": "已校对"},
		{"id": "cnd_3", "title": "新增卖点", "framing_mode": "dual_split", "approval_status": "approved", "start_frame": 300, "end_frame": 450},
	}
	diff := computeVersionDiffSummary(1, prevCands, currCands)
	if intFromAny(diff["added_count"]) != 1 || intFromAny(diff["modified_count"]) != 1 || intFromAny(diff["removed_count"]) != 1 || intFromAny(diff["approved_count"]) != 2 {
		t.Fatalf("版本 diff 统计异常: %+v", diff)
	}
	if !strings.Contains(strFromAny(diff["summary_text"]), "较 v1") {
		t.Fatalf("summary_text 缺少对比摘要: %+v", diff)
	}

	reqPayload := talkingRenderPayload{
		AspectRatio: "9:16",
		Resolution:  "1080p",
		FPS:         30,
		Config:      map[string]any{"quality": "high", "loudnorm": true},
	}
	cands := []renderCandidateSpec{
		{
			ID: "cnd_1", FramingMode: "face_track", CropMode: "fill", StartSec: 1.0, EndSec: 5.0, Volume: 1.3, Denoise: true,
			FaceTrackMeta: map[string]any{"strategy": "haar_ema"},
			Subtitles:     []SubtitleCueItem{{Index: 1, StartSec: 1.5, EndSec: 3.5, Text: "黄金前三秒"}},
		},
		{
			ID: "cnd_2", FramingMode: "dual_split", CropMode: "fill", StartSec: 10.0, EndSec: 14.0, Volume: 1.0,
			Subtitles: []SubtitleCueItem{{Index: 2, StartSec: 10.5, EndSec: 12.5, Text: "双机位对比"}},
		},
	}
	editReq, mergedSubs := buildEditRenderRequest("/tmp/src.mp4", "/tmp/out.mp4", reqPayload, cands, true, "/tmp/bgm.mp3", 0.22)
	if intFromAny(editReq["crf"]) != 17 || editReq["bgm_path"] != "/tmp/bgm.mp3" || floatFromAny(editReq["bgm_volume"]) != 0.22 {
		t.Fatalf("高质量渲染或 BGM 参数异常: %+v", editReq)
	}
	clips, _ := editReq["clips"].([]map[string]any)
	if len(clips) != 2 || clips[0]["framing_mode"] != "face_track" || clips[0]["crop_mode"] != "face_track" || clips[1]["framing_mode"] != "dual_split" {
		t.Fatalf("构图映射透传失败: %+v", clips)
	}
	seg0Subs, _ := clips[0]["subtitles"].([]map[string]any)
	if len(seg0Subs) != 1 || floatFromAny(seg0Subs[0]["start_sec"]) != 0.5 || floatFromAny(seg0Subs[0]["end_sec"]) != 2.5 {
		t.Fatalf("段内字幕相对时间平移异常: %+v", seg0Subs)
	}
	if len(mergedSubs) != 2 || mergedSubs[1].StartSec != 4.5 || mergedSubs[1].EndSec != 6.5 {
		t.Fatalf("全局拼接 SRT 时间轴累加异常: %+v", mergedSubs)
	}

	cleanReq, cleanMergedSubs := buildEditRenderRequest("/tmp/src.mp4", "/tmp/clean.mp4", reqPayload, cands, false, "", 0)
	cleanClips, _ := cleanReq["clips"].([]map[string]any)
	if segCleanSubs, _ := cleanClips[0]["subtitles"].([]map[string]any); len(segCleanSubs) != 0 || len(cleanMergedSubs) != 2 {
		t.Fatalf("洁净母版应省略烧录字幕但保留 SRT 提取: seg=%d merged=%d", len(segCleanSubs), len(cleanMergedSubs))
	}

	tlClips := toTimelineClipsV2([]map[string]any{
		{
			"id": "t1", "name": "主轨", "media_path": "/tmp/src.mp4", "track_type": "video", "track_index": 2,
			"source_in_sec": 1.0, "duration_sec": 4.0, "timeline_start_sec": 0.0, "framing_mode": "portrait_follow",
			"speed": 1.5, "keyframes": []any{map[string]any{"time_sec": 0.5, "scale": 1.1}},
		},
	})
	if len(tlClips) != 1 || tlClips[0].TrackIndex != 2 || tlClips[0].FramingMode != "portrait_follow" ||
		tlClips[0].Volume != 1.0 || tlClips[0].Speed != 1.5 || len(tlClips[0].Keyframes) != 1 {
		t.Fatalf("toTimelineClipsV2 Speed/Keyframes 透传异常: %+v", tlClips)
	}
	if !hasExportableRangeSource([]map[string]any{{"ranges_json": []CandidateRangeItem{{AssetID: "ast_src_1"}}}}) ||
		hasExportableRangeSource([]map[string]any{{"ranges_json": []CandidateRangeItem{{ID: "rng_1"}}}}) {
		t.Fatalf("hasExportableRangeSource 判定异常")
	}

	// 验证 #181/#184 多区间字幕严格按区间过滤（rng_2 绝不带入 rng_1 旧字幕）且不输出顶层 subtitles
	allAbsCues := []SubtitleCueItem{
		{Index: 1, StartSec: 0.2, EndSec: 3.2, Text: "第一段旧字幕"},
		{Index: 2, StartSec: 4.39, EndSec: 8.5, Text: "第二段当前字幕"},
	}
	r2Cues := sliceCuesForCandidateRange(allAbsCues, 0.0, 9.0, 4.39, 9.0)
	if len(r2Cues) != 1 || r2Cues[0].Text != "第二段当前字幕" || r2Cues[0].StartSec != 4.39 {
		t.Fatalf("sliceCuesForCandidateRange 未过滤第一段旧字幕: %+v", r2Cues)
	}
	mrReq, _ := buildEditRenderRequest("/tmp/src.mp4", "/tmp/mr.mp4", reqPayload, []renderCandidateSpec{
		{ID: "cnd_mr", RangeID: "rng_1", StartSec: 0.0, EndSec: 4.0, FramingMode: "face_track", Volume: 1.0, Subtitles: sliceCuesForCandidateRange(allAbsCues, 0.0, 9.0, 0.0, 4.0)},
		{ID: "cnd_mr", RangeID: "rng_2", StartSec: 4.39, EndSec: 9.0, FramingMode: "face_track", Volume: 1.0, Subtitles: r2Cues},
	}, true, "", 0)
	if mrReq["subtitles"] != nil {
		t.Fatalf("buildEditRenderRequest 不得重复输出顶层 subtitles 导致双份叠加")
	}
	mrClips, _ := mrReq["clips"].([]map[string]any)
	clip1Subs, _ := mrClips[1]["subtitles"].([]map[string]any)
	if len(clip1Subs) != 1 || clip1Subs[0]["text"] != "第二段当前字幕" || floatFromAny(clip1Subs[0]["start_sec"]) != 0 || floatFromAny(clip1Subs[0]["end_sec"]) != 4.11 {
		t.Fatalf("rng_2 字幕隔离或单次平移异常: %+v", clip1Subs)
	}
	relKeep := normalizeSegmentSubtitles(4.39, 9.0, 4.61, []SubtitleCueItem{{StartSec: 0.11, EndSec: 4.2, Text: "已相对字幕"}})
	if len(relKeep) != 1 || relKeep[0].StartSec != 0.11 || relKeep[0].EndSec != 4.2 {
		t.Fatalf("已相对段内字幕不得被二次减去 start_sec: %+v", relKeep)
	}
}

func TestWaveC_ClipV2_AnalyticDiagnosisAndDramaYTDLP(t *testing.T) {
	diagRound := 0
	onePixelPNG := base64.StdEncoding.EncodeToString([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 0})
	srvorMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/chat/completions":
			diagRound++
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			promptTxt := marshalJSON(body["messages"], "")
			if strings.Contains(promptTxt, "短剧标题") {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"model": "qwen3.8-27b",
					"choices": []map[string]any{{"message": map[string]any{
						"content": `{"director_thinking":{"golden_hook":"雨夜对峙反转"},"character_bible":[{"name":"沈晚","role":"女主","front_prompt":"正面冷艳定妆"}],"storyboard":[{"duration_sec":8,"camera_movement":"急推","visual_desc":"女主转身亮出证据","prompt_en":"woman turning with evidence"}]}`,
					}}},
				})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"model": "qwen3.8-27b",
				"choices": []map[string]any{{"message": map[string]any{
					"content": `{"overall_score":86,"health_level":"good","hook_diagnosis":"前3秒悬念充足","retention_diagnosis":"中段节奏紧凑","conversion_diagnosis":"CTA清晰","bottleneck_stage":"none","action_items":[]}`,
				}}},
			})
		case "/v1/images/generations":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": []map[string]any{{"b64_json": "data:image/png;base64," + onePixelPNG}},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srvorMock.Close()

	diagDeps, _ := buildTestDeps(t, "", srvorMock.URL)
	diagDeps.Config.SRVOR.T2IURL = srvorMock.URL
	diagDeps.SRVOR = srvor.NewClient(diagDeps.Config.SRVOR)

	diag, err := runClipAnalyticDiagnosis(context.Background(), diagDeps, "ws_test",
		map[string]any{"platform": "douyin", "ctr_rate": 4.85, "completion_rate": 38.2, "conversion_count": 19},
		map[string]any{"clip_project": map[string]any{"id": "clp_1", "name": "新品首秀"}}, false)
	if err != nil || intFromAny(diag["overall_score"]) != 86 || diag["engine"] != "srvor_local" || diag["model"] != "qwen3.8-27b" {
		t.Fatalf("AI 复盘诊断结果异常: err=%v diag=%+v", err, diag)
	}

	for _, badURL := range []string{
		"file:///etc/passwd", "http://127.0.0.1:8080/a.mp4",
		"http://10.0.0.1/a.mp4", "http://169.254.169.254/latest", "http://localhost/a.mp4",
	} {
		if _, sErr := validateSafePublicURL(context.Background(), badURL); sErr == nil {
			t.Fatalf("SSRF 防护未拦截危险链接: %s", badURL)
		}
	}

	mwMode := "ok"
	mwMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/internal/v1/video/download-url" {
			if mwMode == "404" {
				http.NotFound(w, r)
				return
			}
			var req map[string]any
			_ = json.NewDecoder(r.Body).Decode(&req)
			outPath := strFromAny(req["output_path"])
			_ = os.MkdirAll(filepath.Dir(outPath), 0o755)
			_ = os.WriteFile(outPath, []byte("ftypisom-mock-video-bytes"), 0o644)
			_ = json.NewEncoder(w).Encode(map[string]any{"output_path": outPath, "extractor": "yt-dlp", "duration_sec": 18.0})
			return
		}
		http.NotFound(w, r)
	}))
	defer mwMock.Close()

	dramaDeps, _ := buildTestDeps(t, mwMock.URL, srvorMock.URL)
	dramaDeps.Config.SRVOR.T2IURL = srvorMock.URL
	dramaDeps.SRVOR = srvor.NewClient(dramaDeps.Config.SRVOR)

	allowLoopbackURLForTest = true
	defer func() { allowLoopbackURLForTest = false }()

	vidPath, _, dlMeta, cleanup, dlErr := acquireDramaURLVideo(context.Background(), dramaDeps, "ws_test", "usr_test", "drm_1", "http://127.0.0.1:9999/drama.mp4")
	if cleanup != nil {
		defer cleanup()
	}
	if dlErr != nil || vidPath == "" || dlMeta["extractor"] != "yt-dlp" {
		t.Fatalf("acquireDramaURLVideo yt-dlp 路径异常: err=%v path=%s meta=%+v", dlErr, vidPath, dlMeta)
	}

	htmlSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<!DOCTYPE html><html><body>not a video</body></html>"))
	}))
	defer htmlSrv.Close()
	mwMode = "404"
	if _, _, _, _, htmlErr := acquireDramaURLVideo(context.Background(), dramaDeps, "ws_test", "usr_test", "drm_2", htmlSrv.URL); !errors.Is(htmlErr, ErrNonVideoURL) {
		t.Fatalf("网页 HTML 降级直链期望返回 ErrNonVideoURL，实际 %v", htmlErr)
	}

	parsedDrama, _, dEng, dErr := runDramaDirectorLLMStrictV2(context.Background(), dramaDeps, "ws_test", "雨夜逆袭", htmlSrv.URL, 24.0, 8, "", false, map[string]any{
		"asr": "雨夜对峙", "frame_b64": strings.Repeat("A", 3000),
	})
	if dErr != nil || dEng != "srvor_local" || len(parsedDrama.Storyboard) != 1 {
		t.Fatalf("短剧严谨拆解失败: err=%v eng=%s storyboard=%d", dErr, dEng, len(parsedDrama.Storyboard))
	}
	normalizeDramaDecomposePayload(&parsedDrama, "雨夜逆袭", 8)
	if parsedDrama.DirectorThinking["golden_hook_3s"] != "雨夜对峙反转" ||
		parsedDrama.CharacterBible[0]["front_view_prompt"] != "正面冷艳定妆" ||
		parsedDrama.Storyboard[0]["camera_move"] != "急推" ||
		!matchDramaCharSelection(0, parsedDrama.CharacterBible[0], map[string]bool{"沈晚": true}, nil) ||
		diagRound != 2 {
		t.Fatalf("短剧结构标准化或角色选择异常 (diagRound=%d): %+v", diagRound, parsedDrama)
	}
}
