package handlers_avatar_audio

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/config"
	"github.com/ai-opc/opc-server/internal/media"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/ai-opc/opc-server/internal/srvor"
	"github.com/ai-opc/opc-server/internal/sse"
	"github.com/ai-opc/opc-server/internal/storage"
	"github.com/go-chi/chi/v5"
)

type testEnv struct {
	router       chi.Router
	deps         *common.Deps
	creatorToken string
	adminToken   string
}

func newTestEnv(t *testing.T, srvorURL, mediaURL string) *testEnv {
	t.Helper()
	prevInsecure := allowInsecureVolcBaseURLForTest.Swap(true)
	t.Cleanup(func() { allowInsecureVolcBaseURLForTest.Store(prevInsecure) })
	aesKey := bytes.Repeat([]byte("a"), 32)
	cipher, err := security.NewCipher(aesKey)
	if err != nil {
		t.Fatalf("创建加密器失败: %v", err)
	}
	store, err := storage.NewLocalStore(t.TempDir(), "https://opc.liukun.com", "test-sign-secret")
	if err != nil {
		t.Fatalf("创建本地存储失败: %v", err)
	}
	sm := security.NewSessionManager("test-jwt-secret-32-bytes-minimum!", time.Hour, nil)
	broker := sse.NewBroker(nil)
	assetsDir, _ := filepath.Abs("../../../../../assets")
	outputDir, _ := filepath.Abs("../../../../../output")
	if _, statErr := os.Stat(filepath.Join(outputDir, "avatars")); statErr != nil {
		if _, fallbackErr := os.Stat("/Users/gemini/Projects/Own/OPC/output/avatars"); fallbackErr == nil {
			outputDir = "/Users/gemini/Projects/Own/OPC/output"
		}
	}
	cfg := &config.Config{
		PublicBaseURL: "https://opc.liukun.com",
		AssetsDir:     assetsDir,
		OutputDir:     outputDir,
		SRVOR: config.SRVORConfig{
			LLMURL:          srvorURL,
			VideoURL:        srvorURL,
			MusicURL:        srvorURL,
			VoiceCloneURL:   srvorURL,
			CosyVoiceURL:    srvorURL,
			SubtitleURL:     srvorURL,
			LipsyncURL:      srvorURL,
			AvatarEngineURL: srvorURL,
		},
	}
	deps := &common.Deps{
		Config:   cfg,
		Cipher:   cipher,
		Sessions: sm,
		SRVOR:    srvor.NewClient(cfg.SRVOR),
		Storage:  store,
		Media:    media.NewClient(mediaURL, "test-internal-tok"),
		SSE:      broker,
		Queue:    queue.NewManager(nil, broker),
	}
	r := chi.NewRouter()
	RegisterRoutes(r, deps)

	creatorTok, _, _, _ := sm.IssueToken("u_creator", "ws_test", "creator1", "creator", 1)
	adminTok, _, _, _ := sm.IssueToken("u_admin", "ws_test", "admin1", "admin", 1)
	return &testEnv{router: r, deps: deps, creatorToken: creatorTok, adminToken: adminTok}
}

// buildFakeWAV 生成精确指定时长的标准 16kHz 16-bit 单声道 PCM WAV 字节流。
func buildFakeWAV(seconds float64) []byte {
	sampleRate := uint32(16000)
	numSamples := uint32(seconds * float64(sampleRate))
	dataBytes := numSamples * 2
	buf := bytes.NewBuffer(make([]byte, 0, 44+dataBytes))
	buf.WriteString("RIFF")
	_ = binary.Write(buf, binary.LittleEndian, uint32(36+dataBytes))
	buf.WriteString("WAVEfmt ")
	_ = binary.Write(buf, binary.LittleEndian, uint32(16))
	_ = binary.Write(buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(buf, binary.LittleEndian, sampleRate)
	_ = binary.Write(buf, binary.LittleEndian, sampleRate*2)
	_ = binary.Write(buf, binary.LittleEndian, uint16(2))
	_ = binary.Write(buf, binary.LittleEndian, uint16(16))
	buf.WriteString("data")
	_ = binary.Write(buf, binary.LittleEndian, dataBytes)
	buf.Write(make([]byte, dataBytes))
	return buf.Bytes()
}

func doJSONReq(r http.Handler, method, path, token string, body any) (*httptest.ResponseRecorder, common.Envelope) {
	var b []byte
	if body != nil {
		b, _ = json.Marshal(body)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	var env common.Envelope
	_ = json.Unmarshal(rec.Body.Bytes(), &env)
	return rec, env
}

func doMultipartReq(r http.Handler, path, token string, fields map[string]string, files map[string]struct {
	Name string
	Data []byte
}) (*httptest.ResponseRecorder, common.Envelope) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	for k, f := range files {
		fw, _ := mw.CreateFormFile(k, f.Name)
		_, _ = fw.Write(f.Data)
	}
	_ = mw.Close()
	req := httptest.NewRequest(http.MethodPost, path, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	var env common.Envelope
	_ = json.Unmarshal(rec.Body.Bytes(), &env)
	return rec, env
}
