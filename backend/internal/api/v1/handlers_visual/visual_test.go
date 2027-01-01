package handlers_visual

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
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

func makeTestPNGBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 40, G: 120, B: 220, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("构造测试 PNG 失败: %v", err)
	}
	return buf.Bytes()
}

type visualTestEnv struct {
	router      http.Handler
	token       string
	deps        *common.Deps
	zImageCalls atomic.Int32
	qwenEdCalls atomic.Int32
	h3Calls     atomic.Int32
	wmCalls     atomic.Int32
	closeFn     func()
}

func newVisualTestEnv(t *testing.T) *visualTestEnv {
	t.Helper()
	env := &visualTestEnv{}
	samplePNG := makeTestPNGBytes(t, 64, 48)
	sampleB64 := base64.StdEncoding.EncodeToString(samplePNG)
	sampleMP4 := []byte("ftypisom-mock-mp4-video-stream")

	mockSRVOR := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v1/images/generations":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["model"] == "Z-Image-Turbo" {
				if toInt(body["num_inference_steps"]) != 9 || toFloat(body["guidance_scale"]) != 0.0 {
					http.Error(w, "Z-Image-Turbo 必须为 9 步且 guidance_scale=0.0", http.StatusBadRequest)
					return
				}
			}
			env.zImageCalls.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{"output_format": "png", "data": []map[string]any{{"b64_json": sampleB64}}})
		case r.URL.Path == "/v1/images/edits":
			if err := r.ParseMultipartForm(32 << 20); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			files := r.MultipartForm.File["image"]
			if len(files) == 0 || len(files) > 4 {
				http.Error(w, "Qwen-Image-Edit 仅允许 1~4 张 image", http.StatusBadRequest)
				return
			}
			env.qwenEdCalls.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{"output_format": "png", "data": []map[string]any{{"b64_json": sampleB64}}})
		case r.URL.Path == "/v1/videos/sync":
			if err := r.ParseMultipartForm(64 << 20); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			var extra map[string]any
			_ = json.Unmarshal([]byte(r.FormValue("extra_params")), &extra)
			if loraVal := strings.ToLower(r.FormValue("lora")); loraVal != "" && strings.Contains(loraVal, "turbo") {
				if strings.Contains(loraVal, ".safetensors") {
					if _, exists := extra["sampler_mode"]; exists {
						http.Error(w, "旧版 safetensors Turbo 模式禁止传 sampler_mode", http.StatusBadRequest)
						return
					}
				} else if sm, exists := extra["sampler_mode"]; exists {
					if sm != "euler" && sm != "res_multistep" {
						http.Error(w, "PEFT Turbo sampler_mode 非法", http.StatusBadRequest)
						return
					}
				}
			}
			if extra["task"] == "fl2va" && len(r.MultipartForm.File["input_references"]) == 2 {
				if _, ok := extra["frame_indices"]; !ok {
					http.Error(w, "fl2va 双图缺少 frame_indices", http.StatusBadRequest)
					return
				}
			}
			env.h3Calls.Add(1)
			w.Header().Set("Content-Type", "video/mp4")
			w.Header().Set("X-Inference-Time-S", "4.20")
			w.Header().Set("X-Peak-Memory-MB", "24500")
			_, _ = w.Write(sampleMP4)
		case r.URL.Path == "/v1/chat/completions":
			var req srvor.ChatRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req.MaxTokens < 4096 {
				http.Error(w, "Qwen3.8-27B MaxTokens 必须 >= 4096 防止思考链截断", http.StatusBadRequest)
				return
			}
			sysText := ""
			if len(req.Messages) > 0 {
				sysText, _ = req.Messages[0].Content.(string)
			}
			reply := `{"prompt_zh":"电影级缓慢推镜","prompt_en":"slow cinematic dolly in","camera_movement":"dolly-in"}`
			switch {
			case strings.Contains(sysText, "copy_intro"):
				reply = `{"copy_intro":"主打极简旗舰设计","copy_detail":"1.轻盈材质 2.全天续航","copy_specs":"尺寸 120x60mm / 重量 180g"}`
			case strings.Contains(sysText, "continuity_notes"):
				reply = `{"title":"三段故事","continuity_notes":"尾帧衔接","segments":[{"index":1,"duration_sec":10,"prompt_zh":"首段","prompt_en":"shot 1"},{"index":2,"duration_sec":10,"prompt_zh":"次段","prompt_en":"shot 2"}]}`
			case strings.Contains(sysText, "AI FILM DIRECTOR"):
				reply = `{"title":"新品大片","hook_strategy":"前3秒强反差","story_beats":[{"beat":"钩子","time_range":"00:00-00:10","goal":"吸睛"}],"asset_bible":{"characters":"主角","scenes":"工作室"},"segments":[{"index":1,"time_range":"00:00-00:10","duration_s":10,"start_state":"静置","end_state":"点亮","prompt_zh":"中文分镜1","prompt_en":"English shot 1"}]}`
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "cmpl_1", "choices": []map[string]any{{"index": 0, "message": map[string]any{"role": "assistant", "content": reply}}}})
		case r.URL.Path == "/v1/whitemodel/generate":
			_ = r.ParseMultipartForm(32 << 20)
			if r.FormValue("mode") != "subject_clay" {
				http.Error(w, "白模提取模式必须为 subject_clay", http.StatusBadRequest)
				return
			}
			env.wmCalls.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok", "mode": "subject_clay", "video_b64": base64.StdEncoding.EncodeToString(sampleMP4)})
		case r.URL.Path == "/v1/media/last-frame":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(samplePNG)
		default:
			http.NotFound(w, r)
		}
	}))

	mockMedia := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Internal-Token") != "test-media-token" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		switch r.URL.Path {
		case "/internal/v1/probe":
			_ = json.NewEncoder(w).Encode(map[string]any{"width": 1280, "height": 720, "duration_sec": 6.0, "fps": 24.0})
		case "/internal/v1/frames":
			outDir, _ := body["output_dir"].(string)
			_ = os.MkdirAll(outDir, 0o755)
			count := toInt(body["grid_count"])
			if body["mode"] == "keyframe" {
				count = 1
			}
			if count <= 0 {
				count = 4
			}
			frames := make([]map[string]any, 0, count)
			for i := 1; i <= count; i++ {
				fp := filepath.Join(outDir, "cell_"+string(rune('a'+i%26))+".png")
				_ = os.WriteFile(fp, samplePNG, 0o644)
				frames = append(frames, map[string]any{"index": i, "row": (i - 1) / 3, "col": (i - 1) % 3, "path": fp, "width": 64, "height": 48})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"mode": body["mode"], "cols": 3, "rows": 3, "count": len(frames), "frames": frames})
		case "/internal/v1/media/ecommerce-delivery-pad", "/internal/v1/media/ecommerce-long-image":
			outPath, _ := body["output_path"].(string)
			_ = os.MkdirAll(filepath.Dir(outPath), 0o755)
			_ = os.WriteFile(outPath, samplePNG, 0o600)
			_ = json.NewEncoder(w).Encode(map[string]any{"output_path": outPath, "width": 1080, "height": 1440})
		case "/internal/v1/upscale", "/internal/v1/video/concat":
			outPath, _ := body["output_path"].(string)
			_ = os.MkdirAll(filepath.Dir(outPath), 0o755)
			_ = os.WriteFile(outPath, sampleMP4, 0o644)
			_ = json.NewEncoder(w).Encode(map[string]any{"output_path": outPath, "output_size": []int{1920, 1080}})
		default:
			http.NotFound(w, r)
		}
	}))

	store, err := storage.NewLocalStore(t.TempDir(), "https://opc.liukun.com", "test-sign-secret")
	if err != nil {
		t.Fatalf("创建存储失败: %v", err)
	}
	sm := security.NewSessionManager("test-jwt-secret-32bytes-minimum-len", time.Hour, nil)
	tok, _, _, _ := sm.IssueToken("usr_test", "ws_test", "tester", "creator", 1)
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
		Storage: store, Media: media.NewClient(mockMedia.URL, "test-media-token"),
		SSE: broker, Queue: queue.NewManager(nil, broker),
	}
	r := chi.NewRouter()
	r.Route("/api/v1", func(api chi.Router) { RegisterRoutes(api, deps) })
	env.router, env.token, env.deps = r, tok, deps
	env.closeFn = func() { mockSRVOR.Close(); mockMedia.Close() }
	return env
}

func (e *visualTestEnv) doJSON(t *testing.T, method, path string, payload any) (*httptest.ResponseRecorder, common.Envelope) {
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

func TestImageAndEcommerceModules(t *testing.T) {
	env := newVisualTestEnv(t)
	defer env.closeFn()

	// 1. LoRA 清单读取
	rec, envResp := env.doJSON(t, http.MethodGet, "/api/v1/images/loras?verified=true", nil)
	if rec.Code != http.StatusOK || envResp.Code != 0 {
		t.Fatalf("GET /images/loras 失败: %d %s", rec.Code, rec.Body.String())
	}
	loraData := envResp.Data.(map[string]any)
	if toInt(loraData["total"]) < 15 {
		t.Fatalf("实测 LoRA 数量期望 >=15，实际 %v", loraData["total"])
	}

	// 2. Z-Image-Turbo 文生图（批量 2 张 + LoRA + 校验 9 步 0.0 引导）
	rec, envResp = env.doJSON(t, http.MethodPost, "/api/v1/images/generate", map[string]any{
		"prompt": "赛博朋克都市霓虹街道", "n": 2, "aspect_ratio": "16:9", "lora_id": "zit-realism", "sync": true,
	})
	if rec.Code != http.StatusOK || env.zImageCalls.Load() != 2 {
		t.Fatalf("POST /images/generate 失败: %d calls=%d body=%s", rec.Code, env.zImageCalls.Load(), rec.Body.String())
	}

	// 3. Qwen-Image-Edit-2511 多图编辑（5 张参考图 + @character 引用 -> 仅传前 4 张且允许 1-9 张）
	b64 := base64.StdEncoding.EncodeToString(makeTestPNGBytes(t, 40, 30))
	rec, envResp = env.doJSON(t, http.MethodPost, "/api/v1/images/edit", map[string]any{
		"prompt":        "为 @[character:exec_male|职场精英男性] 更换霓虹棚拍光影",
		"images_base64": []string{b64, b64, b64, b64, b64},
		"lora_id":       "qwen2511-upscale-2k",
		"sync":          true,
	})
	if rec.Code != http.StatusOK || env.qwenEdCalls.Load() != 1 {
		t.Fatalf("POST /images/edit 失败: %d %s", rec.Code, rec.Body.String())
	}
	// 超过 9 张必须被拒
	ten := make([]string, 10)
	for i := range ten {
		ten[i] = b64
	}
	recOver, _ := env.doJSON(t, http.MethodPost, "/api/v1/images/edit", map[string]any{"prompt": "test", "images_base64": ten})
	if recOver.Code != http.StatusBadRequest {
		t.Fatalf("超过 9 张参考图期望 400，实际 %d", recOver.Code)
	}

	// 4. 电商模板 + AI 文案整理 + 一图生整套 + 分类 ZIP 导出
	recTpl, envTpl := env.doJSON(t, http.MethodGet, "/api/v1/ecommerce/templates", nil)
	if recTpl.Code != http.StatusOK || len(envTpl.Data.(map[string]any)["platforms"].([]any)) != 9 {
		t.Fatalf("电商平台模板期望 9 个，实际 %s", recTpl.Body.String())
	}
	recCopy, envCopy := env.doJSON(t, http.MethodPost, "/api/v1/ecommerce/organize-copy", map[string]any{
		"product_name": "旗舰无线耳机", "raw_text": "轻盈降噪续航30小时",
	})
	if recCopy.Code != http.StatusOK || envCopy.Data.(map[string]any)["copy_intro"] == "" {
		t.Fatalf("AI 整理三段文案失败: %d %s", recCopy.Code, recCopy.Body.String())
	}
	masterAsset, _ := saveAndRegisterAsset(context.Background(), env.deps, "ws_test", "usr_test", "image", "upload", "prod.png", "image/png", "", "", makeTestPNGBytes(t, 80, 60), nil)
	recProj, envProj := env.doJSON(t, http.MethodPost, "/api/v1/ecommerce/projects", map[string]any{
		"master_asset_id": masterAsset.ID, "product_name": "极简香薰机", "platform_template": "tmall", "delivery_tier": "v3_lite",
	})
	if recProj.Code != http.StatusOK {
		t.Fatalf("创建电商项目失败: %d %s", recProj.Code, recProj.Body.String())
	}
	projID := envProj.Data.(map[string]any)["project"].(map[string]any)["id"].(string)
	// 等待后台协程完成 11 张图生成
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		_, stEnv := env.doJSON(t, http.MethodGet, "/api/v1/ecommerce/projects/"+projID, nil)
		if stEnv.Data.(map[string]any)["status"] == "completed" {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	// 流式下载分类 ZIP 并校验目录结构
	zipReq := httptest.NewRequest(http.MethodGet, "/api/v1/ecommerce/projects/"+projID+"/zip", nil)
	zipReq.Header.Set("Authorization", "Bearer "+env.token)
	zipRec := httptest.NewRecorder()
	env.router.ServeHTTP(zipRec, zipReq)
	if zipRec.Code != http.StatusOK {
		t.Fatalf("下载电商 ZIP 失败: %d %s", zipRec.Code, zipRec.Body.String())
	}
	zr, err := zip.NewReader(bytes.NewReader(zipRec.Body.Bytes()), int64(zipRec.Body.Len()))
	if err != nil || len(zr.File) < 11 {
		t.Fatalf("电商 ZIP 损坏或图片数不足: err=%v count=%d", err, len(zr.File))
	}
}
