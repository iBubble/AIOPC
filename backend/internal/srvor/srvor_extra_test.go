package srvor

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ai-opc/opc-server/internal/config"
)

func TestQwenImageEditMultiImageAnd2KLoRA(t *testing.T) {
	var imageCount int
	var loraField string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(8 << 20); err != nil {
			t.Fatalf("multipart 解析失败: %v", err)
		}
		imageCount = len(r.MultipartForm.File["image"])
		loraField = r.FormValue("lora")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"b64_json":"aW1n"}],"output_format":"png"}`))
	}))
	defer srv.Close()

	cli := NewClient(config.SRVORConfig{I2IURL: srv.URL})
	res, err := cli.UpscaleImage2K(context.Background(), FilePart{Filename: "src.png", Data: []byte("png")}, "")
	if err != nil || len(res.Data) != 1 || imageCount != 1 {
		t.Fatalf("UpscaleImage2K 失败: err=%v images=%d", err, imageCount)
	}
	if !strings.Contains(loraField, "qwen2511-upscale-2k") {
		t.Fatalf("未注入 2K 超分 LoRA: %s", loraField)
	}

	// 验证超过 4 图被拒绝
	_, err = cli.EditQwenImage(context.Background(), QwenEditRequest{
		Prompt: "test",
		Images: make([]FilePart, 5),
	})
	if err == nil {
		t.Fatalf("超过 4 张图应返回校验错误")
	}
}

func TestVoiceCloneFormEncodedAndYuE2Tasks(t *testing.T) {
	var gotCT, gotDialect string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/voices/tts-clone":
			gotCT = r.Header.Get("Content-Type")
			_ = r.ParseForm()
			gotDialect = r.FormValue("tts_dialect")
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = w.Write([]byte("MP3_AUDIO"))
		case "/v1/music/tasks":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"mus_01","status":"queued"}`))
		}
	}))
	defer srv.Close()

	cli := NewClient(config.SRVORConfig{VoiceCloneURL: srv.URL, MusicURL: srv.URL})
	audioRes, err := cli.TTSClone(context.Background(), "欢迎来到创业谷", "vc_01", "sichuan", "+0%", "mp3", true, 12)
	if err != nil || !audioRes.IsBinary || string(audioRes.BinaryData) != "MP3_AUDIO" {
		t.Fatalf("TTSClone 失败: res=%+v err=%v", audioRes, err)
	}
	if !strings.Contains(gotCT, "application/x-www-form-urlencoded") || gotDialect != "sichuan" {
		t.Fatalf("VoiceClone 表单编码或方言错误: ct=%s dialect=%s", gotCT, gotDialect)
	}

	taskRes, err := cli.CreateMusicTask(context.Background(), map[string]any{"style": "pop", "lyrics": "[Chorus] Hi"})
	if err != nil || taskRes["id"] != "mus_01" {
		t.Fatalf("YuE2 异步任务创建失败: res=%+v err=%v", taskRes, err)
	}
}

func TestHealthSnapshotConcurrentSpeed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 模拟每个服务 150ms 延迟，10 个节点若串行需 1500ms，并发应 < 700ms
		time.Sleep(150 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	cli := NewClient(config.SRVORConfig{
		GatewayURL: srv.URL, LLMURL: srv.URL, T2IURL: srv.URL, I2IURL: srv.URL,
		VideoURL: srv.URL, MusicURL: srv.URL, VoiceCloneURL: srv.URL,
		CosyVoiceURL: srv.URL, SubtitleURL: srv.URL, LipsyncURL: srv.URL,
	})
	start := time.Now()
	snap := cli.HealthSnapshot(context.Background())
	elapsed := time.Since(start)
	if snap["online_count"] != 10 || snap["total_count"] != 10 {
		t.Fatalf("并发探活节点统计异常: %+v", snap)
	}
	if elapsed >= 700*time.Millisecond {
		t.Fatalf("探活耗时 %v 过长，疑似未并发执行", elapsed)
	}
}

func TestExternalResponsesURLDedupAndDeleteVoiceError(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"detail":"voice not found"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"output_text":"ok"}`))
	}))
	defer srv.Close()

	cli := NewClient(config.SRVORConfig{VoiceCloneURL: srv.URL})
	err := cli.ExternalChatStream(context.Background(), ExternalProvider{
		BaseURL:  srv.URL + "/v1",
		Protocol: "responses",
		ModelID:  "gpt-4.1",
	}, ChatRequest{Messages: []ChatMessage{{Role: "user", Content: "hi"}}}, func(d ChatStreamDelta) error {
		return nil
	})
	if err != nil {
		t.Fatalf("ExternalChatStream responses 调用失败: %v", err)
	}
	if gotPath != "/v1/responses" {
		t.Fatalf("BaseURL 含 /v1 时 responses 路径错拼: got=%s want=/v1/responses", gotPath)
	}

	if _, err := cli.DeleteVoice(context.Background(), "vc_missing"); err == nil {
		t.Fatalf("DeleteVoice 上游 404 时必须返回非 nil 错误")
	}
}
