package handlers_clip_ops

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/ai-opc/opc-server/internal/srvor"
)

func TestTalkingAvatarDriverNormalization(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", talkingDriverWan22},
		{"auto", talkingDriverWan22},
		{"wan22_s2v", talkingDriverWan22},
		{"Wan2.2", talkingDriverWan22},
		{"ditto_fullhead", talkingDriverDitto},
		{"ditto", talkingDriverDitto},
		{"static", talkingDriverStatic},
		{"OFF", talkingDriverStatic},
		{"unknown_value", talkingDriverWan22},
	}
	for _, c := range cases {
		if got := normalizeTalkingAvatarDriver(c.in); got != c.want {
			t.Fatalf("normalizeTalkingAvatarDriver(%q)=%q, 期望 %q", c.in, got, c.want)
		}
	}
	if got := normalizeTalkingAvatarFraming("全身"); got != "full_body" {
		t.Fatalf("framing 全身 期望 full_body，实际 %q", got)
	}
	if got := normalizeTalkingAvatarFraming(""); got != "half_body" {
		t.Fatalf("framing 默认期望 half_body，实际 %q", got)
	}
}

func TestDriveTalkingPortraitDefaultWan22FallbackAndStatic(t *testing.T) {
	var mu sync.Mutex
	var enginesSeen []string
	var failWan22 bool

	avatarSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/avatar/generate" {
			http.NotFound(w, r)
			return
		}
		_ = r.ParseMultipartForm(16 << 20)
		eng := r.FormValue("engine")
		mu.Lock()
		enginesSeen = append(enginesSeen, eng)
		shouldFail := failWan22 && eng == talkingDriverWan22
		mu.Unlock()
		if shouldFail {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"detail":"wan22 busy"}`))
			return
		}
		w.Header().Set("Content-Type", "video/mp4")
		w.Header().Set("X-Avatar-Engine", eng)
		w.Header().Set("X-Avatar-Elapsed-Ms", "1234")
		_, _ = w.Write([]byte("fake_driven_mp4_bytes_" + eng))
	}))
	defer avatarSrv.Close()

	deps, _ := buildTestDeps(t, "", "")
	deps.Config.SRVOR.AvatarEngineURL = avatarSrv.URL
	deps.SRVOR = srvor.NewClient(deps.Config.SRVOR)

	tmpDir := t.TempDir()
	imgPath := filepath.Join(tmpDir, "host.png")
	audPath := filepath.Join(tmpDir, "voice.wav")
	_ = os.WriteFile(imgPath, []byte("png_bytes"), 0o644)
	_ = os.WriteFile(audPath, []byte("wav_bytes"), 0o644)

	// 1. 默认空 driver -> wan22_s2v 成功生成并落盘
	req := talkingRenderPayload{ProjectID: "prj_1"}
	abs1, aid1, used1, fb1, ms1 := driveTalkingPortraitIfNeeded(context.Background(), deps, "ws_1", "u_1", "tsk_1", &req, imgPath, audPath)
	if used1 != talkingDriverWan22 || abs1 == "" || aid1 == "" || fb1 != "" || ms1 != 1234 {
		t.Fatalf("默认 wan22 驱动异常: abs=%q aid=%q used=%q fb=%q ms=%d", abs1, aid1, used1, fb1, ms1)
	}
	if _, err := os.Stat(abs1); err != nil {
		t.Fatalf("驱动视频未落盘: %v", err)
	}

	// 2. wan22 异常时自动降级 ditto_fullhead 成功
	mu.Lock()
	failWan22 = true
	enginesSeen = nil
	mu.Unlock()
	abs2, _, used2, fb2, _ := driveTalkingPortraitIfNeeded(context.Background(), deps, "ws_1", "u_1", "tsk_2", &req, imgPath, audPath)
	if used2 != talkingDriverDitto || abs2 == "" || !strings.Contains(fb2, "Ditto") {
		t.Fatalf("wan22 失败降级 ditto 异常: abs=%q used=%q fb=%q", abs2, used2, fb2)
	}

	// 3. 显式 static 或纯音乐模式不触发远程活体调用
	mu.Lock()
	enginesSeen = nil
	mu.Unlock()
	reqStatic := talkingRenderPayload{AvatarDriver: "static"}
	abs3, _, used3, _, _ := driveTalkingPortraitIfNeeded(context.Background(), deps, "ws_1", "u_1", "tsk_3", &reqStatic, imgPath, audPath)
	reqMusic := talkingRenderPayload{IsPureMusic: true}
	abs4, _, used4, _, _ := driveTalkingPortraitIfNeeded(context.Background(), deps, "ws_1", "u_1", "tsk_4", &reqMusic, imgPath, audPath)
	mu.Lock()
	called := len(enginesSeen)
	mu.Unlock()
	if abs3 != "" || used3 != talkingDriverStatic || abs4 != "" || used4 != talkingDriverStatic || called != 0 {
		t.Fatalf("static/pure_music 跳过活体驱动断言失败: used3=%q used4=%q called=%d", used3, used4, called)
	}

	// 4. 快照复用保留 avatar_driver 与 avatar_framing
	dst := talkingRenderPayload{}
	mergeReqFromTalkingSnapshot(&dst, &talkingTaskSnapshot{
		Params: map[string]any{"avatar_driver": "ditto_fullhead", "avatar_framing": "full_body", "avatar_resolution": "512p"},
	})
	if dst.AvatarDriver != "ditto_fullhead" || dst.AvatarFraming != "full_body" || dst.AvatarResolution != "512p" {
		t.Fatalf("快照复用未保留 avatar 驱动字段: %+v", dst)
	}
}

func TestNormalizeTalkingASRLangs(t *testing.T) {
	cases := []struct {
		raw         string
		translateZH bool
		want        string
	}{
		{"", true, "zh,en,ja,ko,yue"},
		{"auto", true, "auto"},
		{"", false, "zh"},
		{"auto", false, "zh"},
		{"en", true, "en"},
		{"EN, zh, ja", true, "en,zh,ja"},
		{"ja", true, "ja"},
		{"ja", false, "ja"},
		{"fr,ko,yue", true, "fr,ko,yue"},
	}
	for _, tc := range cases {
		if got := normalizeTalkingASRLangs(tc.raw, tc.translateZH); got != tc.want {
			t.Fatalf("normalizeTalkingASRLangs(%q, %v)=%q, 期望 %q", tc.raw, tc.translateZH, got, tc.want)
		}
	}
}
