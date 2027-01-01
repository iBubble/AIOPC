package handlers_visual

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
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

type v2H3Record struct {
	Task           string
	Prompt         string
	NegativePrompt string
	LoRA           string
	Steps          int
	Width          int
	Height         int
	ShortEdge      int
	RefCount       int
	FirstRef       []byte
	Extra          map[string]any
}

type v2MediaRecord struct {
	Path string
	Body map[string]any
}

type v2TestEnv struct {
	router    http.Handler
	token     string
	wsID      string
	deps      *common.Deps
	closeFn   func()
	mu        sync.Mutex
	llmCalls  []srvor.ChatRequest
	zCalls    []map[string]any
	qEdCalls  int
	qEditLogs []map[string]any
	h3Calls   []v2H3Record
	mCalls    []v2MediaRecord

	onChat      func(idx int, req srvor.ChatRequest) (string, string, int)
	onEdit      func(idx int, prompt string) (int, string)
	onComposite func(req map[string]any, origBytes, editedBytes []byte) (map[string]any, int)
	onRMBG      func(bgColor string, origBytes []byte) ([]byte, int)
}

func makeAlphaMaskPNG(t *testing.T, w, h int, withVisible bool) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	if withVisible {
		for y := 4; y < min(h, 24); y++ {
			for x := 4; x < min(w, 24); x++ {
				img.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("构造 RGBA 遮罩失败: %v", err)
	}
	return buf.Bytes()
}

func makeOpaqueRGBPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 30, G: 90, B: 180, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("构造无 Alpha RGB PNG 失败: %v", err)
	}
	return buf.Bytes()
}

func (e *v2TestEnv) doJSON(t *testing.T, method, path string, payload any) (*httptest.ResponseRecorder, common.Envelope) {
	t.Helper()
	var bodyReader *bytes.Reader
	if payload != nil {
		b, _ := json.Marshal(payload)
		bodyReader = bytes.NewReader(b)
	} else {
		bodyReader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, bodyReader)
	req.Header.Set("Authorization", "Bearer "+e.token)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	var env common.Envelope
	_ = json.Unmarshal(rec.Body.Bytes(), &env)
	return rec, env
}

func newV2TestEnv(t *testing.T, wsID string) *v2TestEnv {
	t.Helper()
	if wsID == "" {
		wsID = "ws_v2_test"
	}
	env := &v2TestEnv{wsID: wsID}
	samplePNG := makeTestPNGBytes(t, 64, 48)
	kfPNG := makeOpaqueRGBPNG(t, 64, 48)
	sampleB64 := base64.StdEncoding.EncodeToString(kfPNG)
	sampleMP4 := []byte("ftypisom-mock-v2-mp4-stream")

	mockSRVOR := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/images/generations":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			env.mu.Lock()
			env.zCalls = append(env.zCalls, body)
			env.mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"output_format": "png",
				"data":          []map[string]any{{"b64_json": sampleB64}},
			})
		case "/v1/images/edits":
			if err := r.ParseMultipartForm(32 << 20); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			env.mu.Lock()
			idx := env.qEdCalls
			env.qEdCalls++
			env.qEditLogs = append(env.qEditLogs, map[string]any{
				"prompt":          r.FormValue("prompt"),
				"negative_prompt": r.FormValue("negative_prompt"),
				"size":            r.FormValue("size"),
				"image_count":     len(r.MultipartForm.File["image"]),
			})
			edCB := env.onEdit
			env.mu.Unlock()
			if edCB != nil {
				if st, msg := edCB(idx, r.FormValue("prompt")); st != 0 && st != http.StatusOK {
					http.Error(w, msg, st)
					return
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"output_format": "png",
				"data":          []map[string]any{{"b64_json": sampleB64}},
			})
		case "/v1/videos/sync":
			if err := r.ParseMultipartForm(64 << 20); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			var extra map[string]any
			_ = json.Unmarshal([]byte(r.FormValue("extra_params")), &extra)
			refs := r.MultipartForm.File["input_references"]
			if len(refs) == 0 {
				refs = r.MultipartForm.File["input_reference"]
			}
			var firstRef []byte
			if len(refs) > 0 {
				if f, err := refs[0].Open(); err == nil {
					firstRef, _ = io.ReadAll(f)
					_ = f.Close()
				}
			}
			rec := v2H3Record{
				Task:           firstNonEmptyStr(extra, "task"),
				Prompt:         r.FormValue("prompt"),
				NegativePrompt: r.FormValue("negative_prompt"),
				LoRA:           r.FormValue("lora"),
				Steps:          toInt(r.FormValue("num_inference_steps")),
				Width:     toInt(r.FormValue("width")),
				Height:    toInt(r.FormValue("height")),
				ShortEdge: toInt(r.FormValue("short_edge")),
				RefCount:  len(refs),
				FirstRef:  firstRef,
				Extra:     extra,
			}
			env.mu.Lock()
			env.h3Calls = append(env.h3Calls, rec)
			env.mu.Unlock()
			w.Header().Set("Content-Type", "video/mp4")
			w.Header().Set("X-Inference-Time-S", "3.10")
			_, _ = w.Write(sampleMP4)
		case "/v1/chat/completions":
			var req srvor.ChatRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			env.mu.Lock()
			idx := len(env.llmCalls)
			env.llmCalls = append(env.llmCalls, req)
			cb := env.onChat
			env.mu.Unlock()
			reply, finish, code := `{"ok":true}`, "stop", http.StatusOK
			if cb != nil {
				reply, finish, code = cb(idx, req)
			}
			if code != 0 && code != http.StatusOK {
				http.Error(w, reply, code)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": "cmpl_v2",
				"choices": []map[string]any{{
					"index":         0,
					"finish_reason": finish,
					"message":       map[string]any{"role": "assistant", "content": reply},
				}},
			})
		case "/v1/media/last-frame":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(samplePNG)
		case "/v1/image/rmbg":
			if err := r.ParseMultipartForm(32 << 20); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			env.mu.Lock()
			rmbgCB := env.onRMBG
			env.mu.Unlock()
			if rmbgCB == nil {
				http.NotFound(w, r)
				return
			}
			var origBytes []byte
			if files := r.MultipartForm.File["image"]; len(files) > 0 {
				if f, err := files[0].Open(); err == nil {
					origBytes, _ = io.ReadAll(f)
					_ = f.Close()
				}
			}
			outBytes, code := rmbgCB(r.FormValue("bg_color"), origBytes)
			if code != 0 && code != http.StatusOK {
				http.Error(w, "rmbg error", code)
				return
			}
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(outBytes)
		default:
			http.NotFound(w, r)
		}
	}))

	mockMedia := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Internal-Token") != "test-v2-token" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		env.mu.Lock()
		env.mCalls = append(env.mCalls, v2MediaRecord{Path: r.URL.Path, Body: body})
		compCB := env.onComposite
		env.mu.Unlock()

		switch r.URL.Path {
		case "/internal/v1/probe":
			_ = json.NewEncoder(w).Encode(map[string]any{"width": 1280, "height": 720, "duration_sec": 6.0, "fps": 24.0})
		case "/internal/v1/frames", "/internal/v1/media/grid-split":
			outDir, _ := body["output_dir"].(string)
			_ = os.MkdirAll(outDir, 0o755)
			count := toInt(body["grid_count"])
			if count <= 0 {
				count = 9
			}
			frames := make([]map[string]any, 0, count)
			for i := 1; i <= count; i++ {
				fp := filepath.Join(outDir, "cell_"+string(rune('a'+i%26))+".png")
				_ = os.WriteFile(fp, samplePNG, 0o644)
				frames = append(frames, map[string]any{
					"index": i, "row": (i - 1) / 3, "col": (i - 1) % 3, "path": fp,
					"width": 64, "height": 48, "badge_removed": body["remove_corner_badge"] == true,
				})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"mode": "grid_split", "cols": 3, "rows": count / 3, "count": len(frames),
				"badges_removed_count": len(frames), "frames": frames,
			})
		case "/internal/v1/media/inpaint-prepare":
			outPath, _ := body["output_path"].(string)
			_ = os.MkdirAll(filepath.Dir(outPath), 0o755)
			_ = os.WriteFile(outPath, samplePNG, 0o600)
			_ = json.NewEncoder(w).Encode(map[string]any{"output_path": outPath, "width": 64, "height": 48, "masked_pixels": 400})
		case "/internal/v1/media/inpaint-composite":
			origPath, _ := body["original_path"].(string)
			editedPath, _ := body["edited_path"].(string)
			outPath, _ := body["output_path"].(string)
			origBytes, _ := os.ReadFile(origPath)
			editedBytes, _ := os.ReadFile(editedPath)
			resp := map[string]any{"output_path": outPath, "mad": 18.5, "low_change": false}
			code := http.StatusOK
			if compCB != nil {
				resp, code = compCB(body, origBytes, editedBytes)
			}
			if code != http.StatusOK {
				http.Error(w, "composite error", code)
				return
			}
			_ = os.MkdirAll(filepath.Dir(outPath), 0o755)
			_ = os.WriteFile(outPath, kfPNG, 0o600)
			_ = json.NewEncoder(w).Encode(resp)
		case "/internal/v1/media/ecommerce-delivery-pad":
			outPath, _ := body["output_path"].(string)
			_ = os.MkdirAll(filepath.Dir(outPath), 0o755)
			_ = os.WriteFile(outPath, kfPNG, 0o600)
			_ = json.NewEncoder(w).Encode(map[string]any{"output_path": outPath, "width": 1080, "height": 1440})
		case "/internal/v1/media/ecommerce-long-image":
			outPath, _ := body["output_path"].(string)
			_ = os.MkdirAll(filepath.Dir(outPath), 0o755)
			_ = os.WriteFile(outPath, kfPNG, 0o600)
			_ = json.NewEncoder(w).Encode(map[string]any{"output_path": outPath, "layout": body["layout"], "width": 1080, "height": 3600})
		case "/internal/v1/video/concat", "/internal/v1/upscale":
			outPath, _ := body["output_path"].(string)
			_ = os.MkdirAll(filepath.Dir(outPath), 0o755)
			_ = os.WriteFile(outPath, sampleMP4, 0o644)
			_ = json.NewEncoder(w).Encode(map[string]any{"output_path": outPath, "output_size": []int{1280, 720}})
		default:
			http.NotFound(w, r)
		}
	}))

	store, err := storage.NewLocalStore(t.TempDir(), "https://opc.liukun.com", "test-sign-secret")
	if err != nil {
		t.Fatalf("创建存储失败: %v", err)
	}
	sm := security.NewSessionManager("test-jwt-secret-32bytes-minimum-len", time.Hour, nil)
	tok, _, _, _ := sm.IssueToken("usr_v2", env.wsID, "tester_v2", "creator", 1)
	broker := sse.NewBroker(nil)
	cfg := &config.Config{
		AssetsDir: "/Users/gemini/Projects/Own/OPC/assets",
		SRVOR: config.SRVORConfig{
			LLMURL: mockSRVOR.URL, T2IURL: mockSRVOR.URL,
			I2IURL: mockSRVOR.URL, H3ImageURL: mockSRVOR.URL, VideoURL: mockSRVOR.URL, SubtitleURL: mockSRVOR.URL,
		},
	}
	deps := &common.Deps{
		Config: cfg, Sessions: sm, SRVOR: srvor.NewClient(cfg.SRVOR),
		Storage: store, Media: media.NewClient(mockMedia.URL, "test-v2-token"),
		SSE: broker, Queue: queue.NewManager(nil, broker),
	}
	r := chi.NewRouter()
	r.Route("/api/v1", func(api chi.Router) {
		RegisterRoutes(api, deps)
		RegisterGridStoryboardRoutes(api, deps)
	})
	env.router, env.token, env.deps = r, tok, deps
	env.closeFn = func() { mockSRVOR.Close(); mockMedia.Close() }
	return env
}
