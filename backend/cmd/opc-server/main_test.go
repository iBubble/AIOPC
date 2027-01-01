package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/ai-opc/opc-server/internal/config"
	"github.com/ai-opc/opc-server/internal/media"
	"github.com/ai-opc/opc-server/internal/srvor"
)

func TestBuildAutoResumeProbeWithNestedHealthSnapshot(t *testing.T) {
	var videoDown, mediaDown atomic.Bool

	commonSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer commonSrv.Close()

	videoSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if videoDown.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	defer videoSrv.Close()

	mediaSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if mediaDown.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"ok":false}`))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer mediaSrv.Close()

	srvorCli := srvor.NewClient(config.SRVORConfig{
		GatewayURL:    commonSrv.URL,
		LLMURL:        commonSrv.URL,
		T2IURL:        commonSrv.URL,
		I2IURL:        commonSrv.URL,
		VideoURL:      videoSrv.URL,
		MusicURL:      commonSrv.URL,
		VoiceCloneURL: commonSrv.URL,
		CosyVoiceURL:  commonSrv.URL,
		SubtitleURL:   commonSrv.URL,
		LipsyncURL:    commonSrv.URL,
	})
	mediaCli := media.NewClient(mediaSrv.URL, "tok")
	ctx := context.Background()

	// 1. 全服务在线时各关键模块均应就绪
	probeAll := buildAutoResumeProbe(srvorCli, mediaCli)
	for _, tc := range []struct{ mod, sub string }{
		{"video", "director_director_tested8"},
		{"video", "grid_storyboard_compose"},
		{"video", "fast_t2v"},
		{"image", "i2i_edit"},
		{"upscale", ""},
	} {
		if !probeAll(ctx, tc.mod, "srvor_local", tc.sub) {
			t.Fatalf("全服务在线时 (%s, %s) 应就绪", tc.mod, tc.sub)
		}
	}

	// 2. 仅 video_h3 离线时：导演台应阻塞，t2i 出图仍可恢复
	videoDown.Store(true)
	probeNoVideo := buildAutoResumeProbe(srvorCli, mediaCli)
	if probeNoVideo(ctx, "video", "srvor_local", "director_director_tested8") {
		t.Fatal("video_h3 离线时 director_director_tested8 不应误判就绪")
	}
	if !probeNoVideo(ctx, "image", "srvor_local", "t2i") {
		t.Fatal("仅 video_h3 离线时 image/t2i 应保持就绪")
	}
	videoDown.Store(false)

	// 3. media-worker 离线时：依赖拼接的导演台/超分阻塞，单段 t2va 仍可恢复
	mediaDown.Store(true)
	probeNoMedia := buildAutoResumeProbe(srvorCli, mediaCli)
	if probeNoMedia(ctx, "video", "srvor_local", "director_director_tested8") {
		t.Fatal("media-worker 离线时导演台拼接链不应就绪")
	}
	if probeNoMedia(ctx, "upscale", "srvor_local", "") {
		t.Fatal("media-worker 离线时 upscale 不应就绪")
	}
	if !probeNoMedia(ctx, "video", "srvor_local", "t2va") {
		t.Fatal("media-worker 离线时单段 t2va 应保持就绪")
	}
}
