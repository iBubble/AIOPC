package media

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestClientClipV2_NilGuard(t *testing.T) {
	var c *Client
	ctx := context.Background()
	checks := []error{
		func() error { _, err := c.GenerateWhiteModel(ctx, WhiteModelRequest{}); return err }(),
		func() error { _, err := c.ExtractDepth(ctx, DepthExtractRequest{}); return err }(),
		func() error { _, err := c.DownloadVideoURL(ctx, VideoDownloadURLRequest{}); return err }(),
		func() error { _, err := c.EditRender(ctx, EditRenderRequest{}); return err }(),
		func() error { _, err := c.ExportJianyingV2(ctx, JianyingExportV2Request{}); return err }(),
		func() error { _, err := c.ExportOTIOV2(ctx, OTIOExportV2Request{}); return err }(),
		func() error { _, err := c.ExtractDocumentText(ctx, "/tmp/a.pdf", 0); return err }(),
		func() error { _, err := c.AudioSyncOffset(ctx, "/tmp/a.mp4", "/tmp/b.mp4", 0, 0); return err }(),
		func() error { _, err := c.ExtractTailClip(ctx, TailClipExtractRequest{}); return err }(),
	}
	for i, err := range checks {
		if err == nil || !strings.Contains(err.Error(), "未初始化") {
			t.Fatalf("nil 客户端校验 #%d 未触发预期错误: %v", i, err)
		}
	}
}

func TestClientClipV2_AllEndpointsAndPayloads(t *testing.T) {
	var mu sync.Mutex
	captured := map[string]map[string]any{}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Internal-Token") != "tok_wavec" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/internal/v1/fail" {
			http.Error(w, "bad upstream payload", http.StatusBadRequest)
			return
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		mu.Lock()
		captured[r.URL.Path] = body
		mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "path": r.URL.Path, "engine": "mock_ok"})
	}))
	defer srv.Close()

	c := NewClient(srv.URL, "tok_wavec")
	ctx := context.Background()
	useSRVOR := true

	if out, err := c.GenerateWhiteModel(ctx, WhiteModelRequest{
		InputPath: "/tmp/in.mp4", OutputPath: "/tmp/wm.mp4", Mode: "clay_white_model",
		UseSRVOR: &useSRVOR, ClayContrast: 1.25, AOStrength: 0.45,
	}); err != nil || out["engine"] != "mock_ok" {
		t.Fatalf("GenerateWhiteModel 失败: out=%+v err=%v", out, err)
	}
	if _, err := c.ExtractDepth(ctx, DepthExtractRequest{InputPath: "/tmp/in.mp4", OutputPath: "/tmp/d.mp4", Stride: 2}); err != nil {
		t.Fatalf("ExtractDepth 失败: %v", err)
	}
	if _, err := c.DownloadVideoURL(ctx, VideoDownloadURLRequest{
		URL: "https://example.com/v.mp4", MaxDurationSec: 3600, MaxSizeMB: 500, FormatPreference: "mp4_best",
	}); err != nil {
		t.Fatalf("DownloadVideoURL 失败: %v", err)
	}
	if _, err := c.EditRender(ctx, EditRenderRequest{
		OutputPath: "/tmp/out.mp4", Width: 1080, Height: 1920, FPS: 30, Loudnorm: true,
		Clips: []EditRenderClipSpec{{
			InputPath: "/tmp/in.mp4", StartSec: 1.0, EndSec: 5.0, FramingMode: "face_track", CropMode: "fill", Volume: 1.2,
			Ranges: []EditRenderRangeSpec{{ID: "rng_1", StartSec: 1.0, EndSec: 3.0, FramingMode: "dual_split"}},
		}},
	}); err != nil {
		t.Fatalf("EditRender 失败: %v", err)
	}
	if _, err := c.ExportJianyingV2(ctx, JianyingExportV2Request{
		ProjectName: "demo", OutputZipPath: "/tmp/jy.zip", Width: 1920, Height: 1080, FPS: 30,
		BundleMedia: true, StrictBundle: true,
		Clips: []TimelineClipV2{{Name: "c1", MediaPath: "/tmp/in.mp4", TrackType: "video", TrackIndex: 1, DurationSec: 4.0, Speed: 1.2}},
	}); err != nil {
		t.Fatalf("ExportJianyingV2 失败: %v", err)
	}
	if _, err := c.ExportOTIOV2(ctx, OTIOExportV2Request{
		ProjectName: "demo", OutputPath: "/tmp/t.otio", FPS: 30,
		Clips:   []TimelineClipV2{{Name: "c1", MediaPath: "/tmp/in.mp4", TrackType: "video", DurationSec: 4.0}},
		Markers: []map[string]any{{"name": "hook", "time_sec": 0.5}},
	}); err != nil {
		t.Fatalf("ExportOTIOV2 失败: %v", err)
	}
	if _, err := c.ExtractDocumentText(ctx, "/tmp/brief.docx", 0); err != nil {
		t.Fatalf("ExtractDocumentText 失败: %v", err)
	}
	if _, err := c.AudioSyncOffset(ctx, "/tmp/cam1.mp4", "/tmp/cam2.mp4", 45, 8); err != nil {
		t.Fatalf("AudioSyncOffset 失败: %v", err)
	}
	if _, err := c.ExtractTailClip(ctx, TailClipExtractRequest{
		InputPath: "/tmp/seg1.mp4", OutputPath: "/tmp/seg1_tail.mp4", TailSec: 1.2, KeepAudio: false, MaxSizeMB: 4.9,
	}); err != nil {
		t.Fatalf("ExtractTailClip 失败: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(captured) != 9 {
		t.Fatalf("期望命中 9 个接口，实际 %d", len(captured))
	}
	if captured["/internal/v1/video/extract-tail-clip"]["tail_sec"] != float64(1.2) {
		t.Fatalf("ExtractTailClip 参数透传异常: %+v", captured["/internal/v1/video/extract-tail-clip"])
	}
	if captured["/internal/v1/doc/extract-text"]["max_chars"] != float64(24000) {
		t.Fatalf("ExtractDocumentText 默认 max_chars 应为 24000: %+v", captured["/internal/v1/doc/extract-text"])
	}
	if captured["/internal/v1/audio/sync-offset"]["max_analyze_sec"] != float64(45) {
		t.Fatalf("AudioSyncOffset 参数透传异常: %+v", captured["/internal/v1/audio/sync-offset"])
	}
	if err := c.CallJSON(ctx, "/internal/v1/fail", map[string]any{"x": 1}, nil); err == nil || !strings.Contains(err.Error(), "400") {
		t.Fatalf("上游 400 错误应透传: %v", err)
	}
}
