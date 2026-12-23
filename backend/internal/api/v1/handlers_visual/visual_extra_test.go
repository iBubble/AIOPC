package handlers_visual

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/config"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/ai-opc/opc-server/internal/srvor"
	"github.com/go-chi/chi/v5"
)

func TestVideoDirector360HDAndCharactersModules(t *testing.T) {
	env := newVisualTestEnv(t)
	defer env.closeFn()

	ctx := context.Background()
	imgA, _ := saveAndRegisterAsset(ctx, env.deps, "ws_test", "usr_test", "image", "upload", "a.png", "image/png", "", "", makeTestPNGBytes(t, 120, 60), nil)
	imgB, _ := saveAndRegisterAsset(ctx, env.deps, "ws_test", "usr_test", "image", "upload", "b.png", "image/png", "", "", makeTestPNGBytes(t, 60, 120), nil)
	vidSrc, _ := saveAndRegisterAsset(ctx, env.deps, "ws_test", "usr_test", "video", "upload", "src.mp4", "video/mp4", "", "", []byte("mock-mp4"), nil)

	// 1. 视频生成 fl2va 双图首尾帧 + Turbo4 校验 + AI 写作 + 长视频拆分
	rec, _ := env.doJSON(t, http.MethodPost, "/api/v1/videos/generate", map[string]any{
		"prompt": "镜头从首帧平滑过渡到尾帧", "task": "fl2va", "duration_sec": 6,
		"turbo_mode": "fl2v_turbo4", "reference_asset_ids": []string{imgA.ID, imgB.ID}, "sync": true,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /videos/generate fl2va 失败: %d %s", rec.Code, rec.Body.String())
	}
	if recW, _ := env.doJSON(t, http.MethodPost, "/api/v1/videos/ai-write", map[string]any{"idea": "赛博汽车飞驰", "reference_asset_ids": []string{imgA.ID}}); recW.Code != http.StatusOK {
		t.Fatalf("POST /videos/ai-write 失败: %d %s", recW.Code, recW.Body.String())
	}
	if recL, _ := env.doJSON(t, http.MethodPost, "/api/v1/videos/long-write", map[string]any{"story": "创业者逆袭", "segment_count": 2, "segment_duration": 20}); recL.Code != http.StatusOK {
		t.Fatalf("POST /videos/long-write 失败: %d %s", recL.Code, recL.Body.String())
	}

	// 2. 宫格分镜拆格 + 静音硬切合成
	recSplit, envSplit := env.doJSON(t, http.MethodPost, "/api/v1/videos/grid-storyboard/split", map[string]any{
		"asset_id": imgA.ID, "grid_count": 9, "crop_margin": 0.05, "clear_corner_ratio": 0.12,
	})
	if recSplit.Code != http.StatusOK {
		t.Fatalf("宫格拆格失败: %d %s", recSplit.Code, recSplit.Body.String())
	}
	cells := envSplit.Data.(map[string]any)["cells"].([]any)
	if len(cells) != 9 {
		t.Fatalf("9 宫格拆格期望 9 格，实际 %d", len(cells))
	}
	firstCellID := cells[0].(map[string]any)["asset_id"].(string)
	recComp, _ := env.doJSON(t, http.MethodPost, "/api/v1/videos/grid-storyboard/compose", map[string]any{
		"title": "宫格成片", "sync": true,
		"shots": []map[string]any{{"index": 1, "asset_id": firstCellID, "inpaint_prompt": "修复边角", "duration_sec": 2}},
	})
	if recComp.Code != http.StatusOK {
		t.Fatalf("宫格合成失败: %d %s", recComp.Code, recComp.Body.String())
	}

	// 3. 全功能导演台：拒绝 15s 单段，通过 2x6s 拼接 + 保存导演包
	recBadDir, _ := env.doJSON(t, http.MethodPost, "/api/v1/videos/director/submit", map[string]any{
		"title": "超长拒绝测试", "workflow_id": "DIRECTOR_TESTED8",
		"segments": []map[string]any{{"mode": "t2v", "duration_sec": 15, "prompt": "太长了"}},
	})
	if recBadDir.Code != http.StatusBadRequest {
		t.Fatalf("导演台 15s 单段必须返回 400，实际 %d", recBadDir.Code)
	}
	recDir, envDir := env.doJSON(t, http.MethodPost, "/api/v1/videos/director/submit", map[string]any{
		"title": "品牌两段式", "workflow_id": "DIRECTOR_TESTED8", "save_as_pack": true, "pack_name": "品牌开场包", "sync": true,
		"common_params": map[string]any{"common_prompt": "高清电影感", "aspect_ratio": "16:9", "face_refine": true, "semantic_bridge": 0.6},
		"segments": []map[string]any{
			{"mode": "t2v", "duration_sec": 6, "prompt": "第一镜"},
			{"mode": "fl2v", "duration_sec": 6, "prompt": "第二镜", "chain_last_frame": true},
		},
	})
	if recDir.Code != http.StatusOK || envDir.Data.(map[string]any)["pack_id"] == "" {
		t.Fatalf("导演台提交失败: %d %s", recDir.Code, recDir.Body.String())
	}

	// 4. 360度商品展示：验证非方图等比白底补方 + multi-angles + bullet-time 环绕 MP4
	sqBytes, err := padImageToWhiteSquare(makeTestPNGBytes(t, 120, 60), 512)
	if err != nil {
		t.Fatalf("补白正方形失败: %v", err)
	}
	cfgImg, err := png.DecodeConfig(bytes.NewReader(sqBytes))
	if err != nil || cfgImg.Width != 512 || cfgImg.Height != 512 {
		t.Fatalf("补白尺寸期望 512x512，实际 %dx%d", cfgImg.Width, cfgImg.Height)
	}
	rec360, _ := env.doJSON(t, http.MethodPost, "/api/v1/product-360/generate", map[string]any{
		"asset_id": imgA.ID, "product_name": "智能咖啡杯", "steps": 8, "duration_sec": 5, "output_size": 512, "sync": true,
	})
	if rec360.Code != http.StatusOK {
		t.Fatalf("360°生成失败: %d %s", rec360.Code, rec360.Body.String())
	}
	if rec360List, env360List := env.doJSON(t, http.MethodGet, "/api/v1/product-360/tasks", nil); rec360List.Code != http.StatusOK || toInt(env360List.Data.(map[string]any)["total"]) < 1 {
		t.Fatalf("360°任务查询失败: %d %s", rec360List.Code, rec360List.Body.String())
	}

	// 5. AI 影视导演分镜系统（生成/模板/作品/导出）
	recDS, envDS := env.doJSON(t, http.MethodPost, "/api/v1/director/generate", map[string]any{
		"title": "新品发布片", "creative_brief": "展示产品核心卖点", "total_duration_sec": 20, "segment_duration_sec": 10,
	})
	if recDS.Code != http.StatusOK {
		t.Fatalf("导演分镜生成失败: %d %s", recDS.Code, recDS.Body.String())
	}
	scriptID := envDS.Data.(map[string]any)["id"].(string)
	if recDT, envDT := env.doJSON(t, http.MethodGet, "/api/v1/director/templates", nil); recDT.Code != http.StatusOK || toInt(envDT.Data.(map[string]any)["scripts_total"]) < 30 {
		t.Fatalf("导演模板库期望 >=30 套，实际 %s", recDT.Body.String())
	}
	if recDW, envDW := env.doJSON(t, http.MethodGet, "/api/v1/director/works", nil); recDW.Code != http.StatusOK || len(envDW.Data.(map[string]any)["works"].([]any)) != 8 {
		t.Fatalf("导演标杆作品期望 8 套，实际 %s", recDW.Body.String())
	}
	if recExp, _ := env.doJSON(t, http.MethodGet, "/api/v1/director/scripts/"+scriptID+"/export", nil); recExp.Code != http.StatusOK {
		t.Fatalf("导演脚本导出失败: %d", recExp.Code)
	}

	// 6. 视频高清处理：未勾选 confirm_upscale 必须 400 拦截；勾选后强制 pending_review -> confirm 无水印门禁
	if recNoConfirm, _ := env.doJSON(t, http.MethodPost, "/api/v1/video-hd/upscale", map[string]any{
		"asset_id": vidSrc.ID, "target_resolution": "1080p", "sync": true,
	}); recNoConfirm.Code != http.StatusBadRequest {
		t.Fatalf("未勾选 confirm_upscale 必须返回 400 拦截，实际: %d %s", recNoConfirm.Code, recNoConfirm.Body.String())
	}
	recHD, envHD := env.doJSON(t, http.MethodPost, "/api/v1/video-hd/upscale", map[string]any{
		"asset_id": vidSrc.ID, "target_resolution": "1080p", "keyframe_enhance": true, "keep_fps": true, "confirm_upscale": true, "sync": true,
	})
	if recHD.Code != http.StatusOK || envHD.Data.(map[string]any)["status"] != "pending_review" {
		t.Fatalf("视频高清处理必须停在 pending_review，实际: %d %s", recHD.Code, recHD.Body.String())
	}
	hdTaskID := envHD.Data.(map[string]any)["task_id"].(string)
	recConf, envConf := env.doJSON(t, http.MethodPost, "/api/v1/video-hd/"+hdTaskID+"/confirm", map[string]any{
		"watermark_free": true, "note": "已逐帧回放无水印",
	})
	if recConf.Code != http.StatusOK || envConf.Data.(map[string]any)["status"] != "completed" || envConf.Data.(map[string]any)["source_tag"] != "upscale_hd" {
		t.Fatalf("无水印确认解锁失败: %d %s", recConf.Code, recConf.Body.String())
	}

	// 7. 角色资源库（多维检索 + 私有增删 + 禁删公共）& 视频模板库（白模提取 + 强制验收 + 开源数据集）
	recChars, envChars := env.doJSON(t, http.MethodGet, "/api/v1/characters?kind=pose&view_angle=正面", nil)
	if recChars.Code != http.StatusOK || toInt(envChars.Data.(map[string]any)["total"]) == 0 {
		t.Fatalf("角色姿态正面检索失败: %d %s", recChars.Code, recChars.Body.String())
	}
	recAddChar, envAddChar := env.doJSON(t, http.MethodPost, "/api/v1/characters", map[string]any{
		"kind": "portrait", "name": "自建专属主播", "region": "华东", "hairstyle": "短发",
	})
	if recAddChar.Code != http.StatusOK {
		t.Fatalf("新增私有角色失败: %d", recAddChar.Code)
	}
	privID := envAddChar.Data.(map[string]any)["id"].(string)
	if recDelPub, _ := env.doJSON(t, http.MethodDelete, "/api/v1/characters/exec_male", nil); recDelPub.Code != http.StatusForbidden {
		t.Fatalf("删除公共角色期望 403，实际 %d", recDelPub.Code)
	}
	if recDelPriv, _ := env.doJSON(t, http.MethodDelete, "/api/v1/characters/"+privID, nil); recDelPriv.Code != http.StatusOK {
		t.Fatalf("删除私有角色失败: %d", recDelPriv.Code)
	}

	recWM, envWM := env.doJSON(t, http.MethodPost, "/api/v1/motion-templates/from-video", map[string]any{
		"name": "口播手势白模", "video_asset_id": vidSrc.ID, "long_side": 512, "window_sec": 5, "sync": true,
	})
	if recWM.Code != http.StatusOK || env.wmCalls.Load() != 1 {
		t.Fatalf("彩色原片制作白模失败: %d %s", recWM.Code, recWM.Body.String())
	}
	motID := envWM.Data.(map[string]any)["items"].([]any)[0].(map[string]any)["template"].(map[string]any)["id"].(string)
	// 未传 checklist 必须拒批
	if recNoChk, _ := env.doJSON(t, http.MethodPost, "/api/v1/motion-templates/"+motID+"/approve", map[string]any{"approved": true}); recNoChk.Code != http.StatusBadRequest {
		t.Fatalf("缺少检查项验收期望 400，实际 %d", recNoChk.Code)
	}
	recApp, envApp := env.doJSON(t, http.MethodPost, "/api/v1/motion-templates/"+motID+"/approve", map[string]any{
		"approved": true, "checklist": map[string]bool{"motion_accuracy": true, "limb_integrity": true},
	})
	if recApp.Code != http.StatusOK || envApp.Data.(map[string]any)["review_status"] != "approved" {
		t.Fatalf("白模验收失败: %d %s", recApp.Code, recApp.Body.String())
	}
	recDSets, envDSets := env.doJSON(t, http.MethodGet, "/api/v1/motion-templates/open-datasets", nil)
	if recDSets.Code != http.StatusOK || toInt(envDSets.Data.(map[string]any)["datasets_total"]) < 6 {
		t.Fatalf("开源动作数据集期望 >=6 套，实际 %s", recDSets.Body.String())
	}

	// 8. 额外边界验收：导入已有白模、服饰色系/人像分区检索、视频高清报告有水印阻断下载、电商仅重试失败项
	recImp, envImp := env.doJSON(t, http.MethodPost, "/api/v1/motion-templates/import", map[string]any{
		"name": "导入外部白模", "asset_id": vidSrc.ID, "source_video_asset_id": vidSrc.ID,
	})
	if recImp.Code != http.StatusOK || envImp.Data.(map[string]any)["review_status"] != "pending_review" {
		t.Fatalf("导入已有白模失败: %d %s", recImp.Code, recImp.Body.String())
	}
	if recML, envML := env.doJSON(t, http.MethodGet, "/api/v1/motion-templates", nil); recML.Code != http.StatusOK || toInt(envML.Data.(map[string]any)["total"]) < 2 {
		t.Fatalf("白模模板列表期望 >=2，实际 %s", recML.Body.String())
	}
	if recOutfit, envOutfit := env.doJSON(t, http.MethodGet, "/api/v1/characters?kind=outfit&category=商务正装&color_tone=炭黑色", nil); recOutfit.Code != http.StatusOK || toInt(envOutfit.Data.(map[string]any)["total"]) == 0 {
		t.Fatalf("服饰品类+色系组合检索失败: %d %s", recOutfit.Code, recOutfit.Body.String())
	}
	if recPort, envPort := env.doJSON(t, http.MethodGet, "/api/v1/characters?kind=portrait&region=华东都市", nil); recPort.Code != http.StatusOK || toInt(envPort.Data.(map[string]any)["total"]) == 0 {
		t.Fatalf("人像分区检索失败: %d %s", recPort.Code, recPort.Body.String())
	}
	// 视频高清报告有水印必须拦截下载解锁
	recHD2, envHD2 := env.doJSON(t, http.MethodPost, "/api/v1/video-hd/upscale", map[string]any{
		"asset_id": vidSrc.ID, "target_resolution": "4k", "confirm_upscale": true, "sync": true,
	})
	if recHD2.Code != http.StatusOK {
		t.Fatalf("4K 超分失败: %d", recHD2.Code)
	}
	hdTask2 := envHD2.Data.(map[string]any)["task_id"].(string)
	recRej, envRej := env.doJSON(t, http.MethodPost, "/api/v1/video-hd/"+hdTask2+"/confirm", map[string]any{
		"watermark_free": false, "note": "右下角发现残余标识",
	})
	if recRej.Code != http.StatusOK || envRej.Data.(map[string]any)["status"] != "failed" || envRej.Data.(map[string]any)["download_unlocked"] != false {
		t.Fatalf("有水印驳回逻辑异常: %d %s", recRej.Code, recRej.Body.String())
	}
}

func TestOrganizeCopyReasoningFallbackAndMaxTokens(t *testing.T) {
	// 场景：Qwen3.8-27B 思考链耗尽导致 content 为空，仅返回 reasoning_content（纯文本无 JSON）
	mockLLM := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req srvor.ChatRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.MaxTokens < 4096 {
			http.Error(w, "max_tokens too small", http.StatusBadRequest)
			return
		}
		if req.ChatTemplateKwargs == nil || req.ChatTemplateKwargs["enable_thinking"] != false {
			http.Error(w, "missing enable_thinking=false", http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "cmpl_think_empty",
			"choices": []map[string]any{{
				"index": 0,
				"message": map[string]any{
					"role":              "assistant",
					"content":           "",
					"reasoning_content": "先分析卖点：极简手冲壶，304食品级不锈钢，细口控流稳定。",
				},
			}},
		})
	}))
	defer mockLLM.Close()

	sm := security.NewSessionManager("test-jwt-secret-32bytes-minimum-len", time.Hour, nil)
	tok, _, _, _ := sm.IssueToken("u1", "ws1", "tester", "creator", 1)
	deps := &common.Deps{
		Sessions: sm,
		SRVOR:    srvor.NewClient(config.SRVORConfig{LLMURL: mockLLM.URL}),
	}
	r := chi.NewRouter()
	r.Route("/api/v1", func(api chi.Router) { RegisterRoutes(api, deps) })

	body, _ := json.Marshal(map[string]any{
		"product_name":        "手冲咖啡壶",
		"raw_text":            "304不锈钢细口壶，容量600ml，精准控流",
		"core_selling_points": "600ml大容量、天鹅颈细口精准控流",
		"platform_template":   "tmall",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/ecommerce/organize-copy", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("期望 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	var env common.Envelope
	_ = json.Unmarshal(rec.Body.Bytes(), &env)
	data := env.Data.(map[string]any)
	if data["copy_intro"] == "" || data["copy_detail"] == "" || data["copy_specs"] == "" {
		t.Fatalf("content 为空兜底后绝不允许返回空三段文案: %+v", data)
	}
}

func TestSavedAssetNoAbsPathLeakAndLocalImageProbeSkipsMediaWorker(t *testing.T) {
	env := newVisualTestEnv(t)
	defer env.closeFn()

	// 1. 验证文生图响应与 savedAsset 绝对不泄露 abs_path，且本地 PNG 宽高正确识别为 64x48（而非 mock media-worker 的 1280x720）
	rec, envResp := env.doJSON(t, http.MethodPost, "/api/v1/images/generate", map[string]any{
		"prompt": "极简氮化镓充电器商业棚拍", "n": 1, "aspect_ratio": "1:1", "sync": true,
	})
	if rec.Code != http.StatusOK || envResp.Code != 0 {
		t.Fatalf("POST /images/generate 失败: %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "abs_path") || strings.Contains(rec.Body.String(), "AbsPath") {
		t.Fatalf("生图响应泄露了宿主机物理绝对路径 abs_path: %s", rec.Body.String())
	}
	assets := envResp.Data.(map[string]any)["assets"].([]any)
	first := assets[0].(map[string]any)
	if toInt(first["width"]) != 64 || toInt(first["height"]) != 48 {
		t.Fatalf("图片应走本地 image.DecodeConfig 极速识别为 64x48 而非调远程 media-worker，实际 %vx%v", first["width"], first["height"])
	}
	firstURL, _ := first["url"].(string)
	expURL := fmt.Sprintf("/api/v1/assets/%v/download?inline=1", first["id"])
	if firstURL != expURL || strings.Contains(firstURL, "/media/s/") {
		t.Fatalf("文生图返回资产 URL 必须为永久鉴权直链 %q，实际: %q", expURL, firstURL)
	}

	// 2. 验证文生视频 t2va 传入 ref2v_turbo8 时自动校准为非 Turbo，不会错挂 Turbo LoRA
	recT2V, _ := env.doJSON(t, http.MethodPost, "/api/v1/videos/generate", map[string]any{
		"prompt": "雨夜霓虹咖啡馆蒸汽升腾", "task": "t2va", "duration_sec": 6,
		"turbo_mode": "ref2v_turbo8", "num_inference_steps": 8, "sync": true,
	})
	if recT2V.Code != http.StatusOK {
		t.Fatalf("t2va 容错校准失败: %d %s", recT2V.Code, recT2V.Body.String())
	}
}

func TestStripAudioTrackLossless(t *testing.T) {
	// 1. 伪造 mock 字节必须安全降级返回原数据，绝不阻断任务
	mockBytes := []byte("ftypisom-mock-mp4-video-stream")
	out, stripped := stripAudioTrackLossless(context.Background(), mockBytes)
	if stripped || !bytes.Equal(out, mockBytes) {
		t.Fatalf("mock 字节应安全降级返回原数据: stripped=%v len=%d", stripped, len(out))
	}

	// 2. 本机若具备 ffmpeg 与 ffprobe，构造带 32kHz 音轨的真实 MP4 并实测剥离后音轨数为 0
	ffBin := resolveFFmpegBinary()
	fpBin, fpErr := exec.LookPath("ffprobe")
	if ffBin == "" || fpErr != nil {
		t.Log("本机无 ffmpeg/ffprobe，跳过真实 MP4 剥离验证")
		return
	}
	tmpDir := t.TempDir()
	inPath := filepath.Join(tmpDir, "with_noise_audio.mp4")
	genCmd := exec.Command(ffBin,
		"-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "color=c=white:s=64x64:r=24:d=0.5",
		"-f", "lavfi", "-i", "anullsrc=r=32000:cl=mono",
		"-t", "0.5", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac",
		inPath,
	)
	if err := genCmd.Run(); err != nil {
		t.Skipf("本机 ffmpeg 编码测试样本失败（可能缺少 libx264）: %v", err)
	}
	rawMP4, err := os.ReadFile(inPath)
	if err != nil {
		t.Fatalf("读取测试 MP4 失败: %v", err)
	}
	cleanedMP4, ok := stripAudioTrackLossless(context.Background(), rawMP4)
	if !ok || len(cleanedMP4) == 0 {
		t.Fatalf("stripAudioTrackLossless 未能剥离真实 MP4 音轨: ok=%v len=%d", ok, len(cleanedMP4))
	}
	outPath := filepath.Join(tmpDir, "muted.mp4")
	if err := os.WriteFile(outPath, cleanedMP4, 0o600); err != nil {
		t.Fatalf("写出静音 MP4 失败: %v", err)
	}
	probeAudio, err := exec.Command(fpBin, "-v", "error", "-select_streams", "a", "-show_entries", "stream=codec_type", "-of", "csv=p=0", outPath).Output()
	if err != nil {
		t.Fatalf("ffprobe 检测音频轨失败: %v", err)
	}
	if strings.TrimSpace(string(probeAudio)) != "" {
		t.Fatalf("剥离后仍存在音频轨: %q", string(probeAudio))
	}
	probeVideo, err := exec.Command(fpBin, "-v", "error", "-select_streams", "v", "-show_entries", "stream=codec_type", "-of", "csv=p=0", outPath).Output()
	if err != nil || !strings.Contains(string(probeVideo), "video") {
		t.Fatalf("剥离后视频轨缺失: err=%v out=%q", err, string(probeVideo))
	}
}

func TestCharacterFacetLongWrite20sAndDeleteOutputs(t *testing.T) {
	// 1. 角色库胶囊筛选同义词与模糊包含匹配
	if !matchCharacterFacet("黑色西装极简", "黑白灰") || !matchCharacterFacet("驼色风衣", "大地暖棕") || !matchCharacterFacet("女", "female") || !matchCharacterFacet("front_portrait", "正面") {
		t.Fatalf("matchCharacterFacet 应命中常见胶囊同义词与子串")
	}
	if matchCharacterFacet("鲜红亮色", "黑白灰") {
		t.Fatalf("matchCharacterFacet 不应误命中不相关色系")
	}

	env := newVisualTestEnv(t)
	defer env.closeFn()

	// 2. 长视频 AI 写作选 20s（segment_count=2, segment_duration=20）绝不翻倍成 40s
	lwRec, lwEnv := env.doJSON(t, http.MethodPost, "/api/v1/videos/long-write", map[string]any{
		"story": "雨夜咖啡师手冲单品咖啡并递给推门进来的客人", "segment_count": 2, "segment_duration": 20, "aspect_ratio": "9:16",
	})
	if lwRec.Code != http.StatusOK {
		t.Fatalf("long-write 失败: %d %s", lwRec.Code, lwRec.Body.String())
	}
	lwData, ok := lwEnv.Data.(map[string]any)
	if !ok {
		t.Fatalf("long-write 响应 data 格式错误: %T", lwEnv.Data)
	}
	if toInt(lwData["effective_segments"]) != 2 || toInt(lwData["segment_duration_sec"]) != 10 {
		t.Fatalf("20s 长视频应精确规划为 2x10s，实际 segs=%v dur=%v", lwData["effective_segments"], lwData["segment_duration_sec"])
	}

	// 3. 角色库资产 ID 直接传入 /images/edit 不再报 400
	charImgPath := filepath.Join(t.TempDir(), "char_portrait.png")
	_ = os.WriteFile(charImgPath, makeTestPNGBytes(t, 64, 64), 0o600)
	memPrivateChars.Lock()
	memPrivateChars.items["chr_edit_ref"] = characterItem{
		ID: "chr_edit_ref", WorkspaceID: "ws_test", Kind: "portrait", Name: "测试角色", ImagePath: charImgPath,
	}
	memPrivateChars.Unlock()
	editRec, _ := env.doJSON(t, http.MethodPost, "/api/v1/images/edit", map[string]any{
		"prompt": "保持角色脸部一致，换上冬日米白色毛衣", "reference_asset_ids": []string{"chr_edit_ref"}, "sync": true,
	})
	if editRec.Code != http.StatusOK {
		t.Fatalf("角色库 ID 传入 /images/edit 期望 200，实际 %d %s", editRec.Code, editRec.Body.String())
	}

	// 4. DELETE /api/v1/ecommerce/projects/{id}：己方可删、跨空间 404
	memEcomStore.Lock()
	memEcomStore.items["eco_own"] = &ecommerceProjectView{ID: "eco_own", WorkspaceID: "ws_test", ProductName: "陶瓷杯"}
	memEcomStore.items["eco_other"] = &ecommerceProjectView{ID: "eco_other", WorkspaceID: "ws_other", ProductName: "他人项目"}
	memEcomStore.Unlock()
	if rec, _ := env.doJSON(t, http.MethodDelete, "/api/v1/ecommerce/projects/eco_other", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("跨空间删除电商项目应返 404，实际 %d", rec.Code)
	}
	if rec, _ := env.doJSON(t, http.MethodDelete, "/api/v1/ecommerce/projects/eco_own", nil); rec.Code != http.StatusOK {
		t.Fatalf("删除己方电商项目应返 200，实际 %d %s", rec.Code, rec.Body.String())
	}
	if rec, _ := env.doJSON(t, http.MethodDelete, "/api/v1/ecommerce/projects/eco_own", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("重复删除电商项目应返 404，实际 %d", rec.Code)
	}

	// 5. DELETE /api/v1/director/scripts/{id}：预置模板 403 禁删、己方可删、跨空间 404
	memDirectorScripts.Lock()
	memDirectorScripts.items["dsc_own"] = &directorScriptRecord{ID: "dsc_own", WorkspaceID: "ws_test", Title: "我的分镜"}
	memDirectorScripts.items["dsc_pub"] = &directorScriptRecord{ID: "dsc_pub", WorkspaceID: "", Title: "全局预置"}
	memDirectorScripts.items["dsc_other"] = &directorScriptRecord{ID: "dsc_other", WorkspaceID: "ws_other", Title: "他人分镜"}
	memDirectorScripts.Unlock()
	if rec, _ := env.doJSON(t, http.MethodDelete, "/api/v1/director/scripts/tpl_08s_coffee", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("删除内置分镜模板应返 403，实际 %d", rec.Code)
	}
	if rec, _ := env.doJSON(t, http.MethodDelete, "/api/v1/director/scripts/dsc_pub", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("删除无 workspace_id 预置分镜应返 403，实际 %d", rec.Code)
	}
	if rec, _ := env.doJSON(t, http.MethodDelete, "/api/v1/director/scripts/dsc_other", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("跨空间删除分镜应返 404，实际 %d", rec.Code)
	}
	if rec, _ := env.doJSON(t, http.MethodDelete, "/api/v1/director/scripts/dsc_own", nil); rec.Code != http.StatusOK {
		t.Fatalf("删除己方分镜应返 200，实际 %d %s", rec.Code, rec.Body.String())
	}

	// 6. DELETE /api/v1/motion-templates/{id}：公开模板 403 禁删、己方可删、跨空间 404
	memMotionTemplates.Lock()
	memMotionTemplates.items["mt_own"] = &motionTemplateRecord{ID: "mt_own", WorkspaceID: "ws_test", SourceType: "extracted", Name: "我的白模"}
	memMotionTemplates.items["mt_pub"] = &motionTemplateRecord{ID: "mt_pub", WorkspaceID: "", SourceType: "open_dataset", Name: "公开模板"}
	memMotionTemplates.items["mt_other"] = &motionTemplateRecord{ID: "mt_other", WorkspaceID: "ws_other", SourceType: "extracted", Name: "他人白模"}
	memMotionTemplates.Unlock()
	if rec, _ := env.doJSON(t, http.MethodDelete, "/api/v1/motion-templates/mt_pub", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("删除公开白模模板应返 403，实际 %d", rec.Code)
	}
	if rec, _ := env.doJSON(t, http.MethodDelete, "/api/v1/motion-templates/mt_other", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("跨空间删除白模应返 404，实际 %d", rec.Code)
	}
	if rec, _ := env.doJSON(t, http.MethodDelete, "/api/v1/motion-templates/mt_own", nil); rec.Code != http.StatusOK {
		t.Fatalf("删除己方白模应返 200，实际 %d %s", rec.Code, rec.Body.String())
	}
}
