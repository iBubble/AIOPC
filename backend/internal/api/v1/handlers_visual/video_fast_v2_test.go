package handlers_visual

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ai-opc/opc-server/internal/sse"
)

func TestFastT2VKeyframeLinkageAndSSE(t *testing.T) {
	env := newV2TestEnv(t, "ws_v2_fast_t2v")
	defer env.closeFn()

	// 1. 建立真实内存 SSE 订阅流以捕获「首帧已生成」阶段推送
	sseSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		env.deps.SSE.ServeHTTP(w, r, sse.WorkspaceChannel(env.wsID))
	}))
	defer sseSrv.Close()

	sseCtx, sseCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer sseCancel()
	sseReq, _ := http.NewRequestWithContext(sseCtx, http.MethodGet, sseSrv.URL, nil)
	sseResp, err := http.DefaultClient.Do(sseReq)
	if err != nil {
		t.Fatalf("连接测试 SSE 失败: %v", err)
	}
	defer sseResp.Body.Close()

	evCh := make(chan map[string]any, 16)
	readyCh := make(chan struct{})
	go func() {
		sc := bufio.NewScanner(sseResp.Body)
		var curData string
		for sc.Scan() {
			line := sc.Text()
			if line == ": connected" {
				close(readyCh)
				continue
			}
			if strings.HasPrefix(line, "data: ") {
				curData = strings.TrimPrefix(line, "data: ")
			} else if line == "" && curData != "" {
				var m map[string]any
				if json.Unmarshal([]byte(curData), &m) == nil {
					evCh <- m
				}
				curData = ""
			}
		}
	}()
	<-readyCh

	// 2. 发起 fast_t2v 极速文生请求，验证 Z-Image 首帧 -> SSE 推送 -> H3 fl2va+turbo4(5步) 联动
	rec, envResp := env.doJSON(t, http.MethodPost, "/api/v1/videos/generate", map[string]any{
		"prompt":       "清晨手冲咖啡第一滴坠入玻璃壶",
		"task":         "fast_t2v",
		"aspect_ratio": "16:9",
		"duration_sec": 6,
		"sync":         true,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /videos/generate fast_t2v 失败: %d %s", rec.Code, rec.Body.String())
	}
	data := envResp.Data.(map[string]any)
	kfPreviewURL, _ := data["keyframe_preview_url"].(string)
	if data["task_mode"] != "fast_t2v" || toInt(data["short_edge"]) != 544 ||
		data["turbo_mode"] != "fl2v_turbo4" || toInt(data["num_inference_steps"]) != 5 ||
		!strings.HasPrefix(kfPreviewURL, "/api/v1/assets/") {
		t.Fatalf("fast_t2v 返回字段不符合预期: %+v", data)
	}

	env.mu.Lock()
	zCalls := append([]map[string]any(nil), env.zCalls...)
	h3Calls := append([]v2H3Record(nil), env.h3Calls...)
	env.mu.Unlock()
	if len(zCalls) != 1 || toInt(zCalls[0]["num_inference_steps"]) != 9 || toFloat(zCalls[0]["guidance_scale"]) != 0.0 || zCalls[0]["size"] != "1344x768" {
		t.Fatalf("Z-Image-Turbo 首帧参数异常: %+v", zCalls)
	}
	if len(h3Calls) != 1 || h3Calls[0].Task != "fl2va" || !strings.Contains(h3Calls[0].LoRA, "fl2v_turbo_4step") ||
		h3Calls[0].Steps != 5 || h3Calls[0].Width != 960 || h3Calls[0].Height != 544 || h3Calls[0].RefCount != 1 ||
		!bytes.Equal(h3Calls[0].FirstRef, makeOpaqueRGBPNG(t, 64, 48)) {
		t.Fatalf("MiniMax-H3 fl2va 首帧联动异常: %+v", h3Calls)
	}

	seenKFEvent := false
	timeout := time.After(2 * time.Second)
	for !seenKFEvent {
		select {
		case ev := <-evCh:
			if ev["stage"] == "首帧已生成" {
				rp, _ := ev["result_payload"].(map[string]any)
				if rp != nil && rp["keyframe_preview_url"] == kfPreviewURL {
					seenKFEvent = true
				}
			}
		case <-timeout:
			t.Fatalf("未收到含 keyframe_preview_url 的 SSE 阶段事件「首帧已生成」")
		}
	}

	// 3. 验证 short_edge=512 预览档透传与 short_edge=200 边界拦截
	if rec512, env512 := env.doJSON(t, http.MethodPost, "/api/v1/videos/generate", map[string]any{
		"prompt": "512预览档", "task": "fast_t2v", "short_edge": 512, "sync": true,
	}); rec512.Code != http.StatusOK || toInt(env512.Data.(map[string]any)["short_edge"]) != 512 {
		t.Fatalf("short_edge=512 透传失败: %d %s", rec512.Code, rec512.Body.String())
	}
	if recBadEdge, _ := env.doJSON(t, http.MethodPost, "/api/v1/videos/generate", map[string]any{
		"prompt": "非法短边", "task": "fast_t2v", "short_edge": 200,
	}); recBadEdge.Code != http.StatusBadRequest {
		t.Fatalf("short_edge=200 期望 400，实际 %d", recBadEdge.Code)
	}
}

func TestPromptMentionsDetailedV2(t *testing.T) {
	env := newV2TestEnv(t, "ws_v2_mentions")
	defer env.closeFn()
	ctx := context.Background()

	img1, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_v2", "image", "upload", "p1.png", "image/png", "", "", makeOpaqueRGBPNG(t, 32, 32), nil)
	img2, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_v2", "image", "upload", "p2.png", "image/png", "", "", makeOpaqueRGBPNG(t, 32, 32), nil)
	vid1, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_v2", "video", "upload", "v1.mp4", "video/mp4", "", "", []byte("mp4-ref"), nil)
	aud1, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_v2", "audio", "upload", "a1.wav", "audio/wav", "", "", []byte("RIFFmockwav"), nil)

	slots := &promptMentionSlots{
		ImageIDs: []string{img1.ID, img2.ID},
		VideoIDs: []string{vid1.ID},
		AudioIDs: []string{aud1.ID},
	}
	prompt := "参考 @[character:exec_male|男主] 和 @图2 与 <Picture 1>，动作跟随 @视频1，配音用 @音频1，保留 contact@图1.png 和 @图10 文本"
	res := resolvePromptMentionsDetailed(ctx, env.deps, env.wsID, prompt, slots)
	if len(res.ImageIDs) != 3 || len(res.VideoIDs) != 1 || len(res.AudioIDs) != 1 {
		t.Fatalf("有效媒体 ID 分类数量异常: imgs=%v vids=%v auds=%v", res.ImageIDs, res.VideoIDs, res.AudioIDs)
	}
	if len(res.ImageParts) != 3 || len(res.VideoParts) != 1 || len(res.AudioParts) != 1 {
		t.Fatalf("音视频不得混入 ImageParts: imgParts=%d vidParts=%d audParts=%d", len(res.ImageParts), len(res.VideoParts), len(res.AudioParts))
	}
	if !strings.Contains(res.CleanPrompt, "contact@图1.png") || strings.Contains(res.CleanPrompt, "图片10") == false {
		t.Fatalf("普通邮箱不应被误吞，且 @图10 不得被拆成图片1+0: %q", res.CleanPrompt)
	}
	for _, r := range res.Images {
		if r.Index == 10 && r.ID != "" {
			t.Fatalf("@图10 不应误绑定第1槽或任何资产: %+v", r)
		}
	}
}

func TestDirectorPartialRerunAndCommonSlotOverrides(t *testing.T) {
	env := newV2TestEnv(t, "ws_v2_dir_rerun")
	defer env.closeFn()
	ctx := context.Background()

	var imgs [6]string
	for i := 0; i < 6; i++ {
		a, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_v2", "image", "upload", "c.png", "image/png", "", "", makeOpaqueRGBPNG(t, 48, 48), nil)
		imgs[i] = a.ID
	}
	ovImg, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_v2", "image", "upload", "override.png", "image/png", "", "", makeOpaqueRGBPNG(t, 48, 48), nil)
	vid, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_v2", "video", "upload", "common.mp4", "video/mp4", "", "", []byte("mp4"), nil)
	aud, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_v2", "audio", "upload", "bgm.wav", "audio/wav", "", "", []byte("wav"), nil)

	// 1. 公共区放 10 图必须被拒 (限制 <=9)
	ten := make([]string, 10)
	for i := range ten {
		ten[i] = imgs[0]
	}
	if recOver, _ := env.doJSON(t, http.MethodPost, "/api/v1/videos/director/submit", map[string]any{
		"title":         "超限拦截",
		"common_params": map[string]any{"image_asset_ids": ten},
		"segments":      []map[string]any{{"mode": "t2v", "duration_sec": 6, "prompt": "a"}},
	}); recOver.Code != http.StatusBadRequest {
		t.Fatalf("公共区 10 图期望 400，实际 %d", recOver.Code)
	}

	// 2. 完整 3 段运行：验证 6 图公共区、第 2 段 @ 覆盖与第 3 段自动恢复、director_meta 透传及分段直链
	cfgVal, flowVal, audFlow, sbVal, ctxFrames := 5.5, 3.2, 1.8, 0.75, 48
	fullBody := map[string]any{
		"title":       "三段式局部重跑母本",
		"workflow_id": "DIRECTOR_TESTED8",
		"sync":        true,
		"common_params": map[string]any{
			"image_asset_ids": imgs[:], "video_asset_ids": []string{vid.ID}, "audio_asset_ids": []string{aud.ID},
			"aspect_ratio": "16:9", "fps": 24, "clean_vram": true, "face_refine": true, "self_lift": true,
			"semantic_bridge_strength": sbVal, "cfg": cfgVal, "flow_shift": flowVal, "audio_flow_shift": audFlow, "context_frames": ctxFrames,
		},
		"segments": []map[string]any{
			{"index": 1, "mode": "t2v", "duration_sec": 6, "prompt": "第一段开场"},
			{"index": 2, "mode": "i2v", "duration_sec": 6, "prompt": "第二段聚焦 @[" + "asset:" + ovImg.ID + "|特写图]"},
			{"index": 3, "mode": "i2v", "duration_sec": 6, "prompt": "第三段回归公共主视角"},
		},
	}
	rec1, env1 := env.doJSON(t, http.MethodPost, "/api/v1/videos/director/submit", fullBody)
	if rec1.Code != http.StatusOK {
		t.Fatalf("完整 3 段导演台失败: %d %s", rec1.Code, rec1.Body.String())
	}
	d1 := env1.Data.(map[string]any)
	taskID1 := d1["task_id"].(string)
	done1 := d1["completed_segments"].([]any)
	seg1Asset := done1[0].(map[string]any)["asset_id"].(string)
	seg2Asset := done1[1].(map[string]any)["asset_id"].(string)
	seg3Asset := done1[2].(map[string]any)["asset_id"].(string)
	seg2EffImgs := done1[1].(map[string]any)["effective_images"].([]any)
	seg3EffImgs := done1[2].(map[string]any)["effective_images"].([]any)
	if seg2EffImgs[0] != ovImg.ID || seg3EffImgs[0] != imgs[0] {
		t.Fatalf("单段 @ 覆盖或下段恢复失败: seg2=%v seg3=%v", seg2EffImgs, seg3EffImgs)
	}
	if u, _ := done1[0].(map[string]any)["url"].(string); !strings.Contains(u, "/api/v1/assets/"+seg1Asset+"/download?inline=1") {
		t.Fatalf("分段缺少永久可播直链: %q", u)
	}
	meta1 := d1["director_meta"].(map[string]any)
	if meta1["clean_vram"] != true || meta1["self_lift"] != true || toFloat(meta1["cfg"]) != cfgVal || toInt(meta1["context_frames"]) != ctxFrames {
		t.Fatalf("director_meta 元数据透传不完整: %+v", meta1)
	}

	// 3. 局部重跑：仅选中第 2 段 (selected_segment_indices: [2])，必须只调 1 次 H3 并复用第 1、3 段后重拼接
	env.mu.Lock()
	env.h3Calls = nil
	env.mCalls = nil
	env.mu.Unlock()
	fullBody["selected_segment_indices"] = []int{2}
	fullBody["reuse_task_id"] = taskID1
	rec2, env2 := env.doJSON(t, http.MethodPost, "/api/v1/videos/director/submit", fullBody)
	if rec2.Code != http.StatusOK {
		t.Fatalf("导演台局部重跑失败: %d %s", rec2.Code, rec2.Body.String())
	}
	d2 := env2.Data.(map[string]any)
	if toInt(d2["run_segments"]) != 1 || toInt(d2["reused_segments"]) != 2 {
		t.Fatalf("局部重跑段数统计异常: run=%v reused=%v", d2["run_segments"], d2["reused_segments"])
	}
	env.mu.Lock()
	h3Cnt := len(env.h3Calls)
	mCalls := append([]v2MediaRecord(nil), env.mCalls...)
	env.mu.Unlock()
	if h3Cnt != 1 {
		t.Fatalf("局部重跑 1/3 段只应触发 1 次 H3 推理，实际 %d", h3Cnt)
	}
	done2 := d2["completed_segments"].([]any)
	if done2[0].(map[string]any)["asset_id"] != seg1Asset || done2[0].(map[string]any)["reused"] != true ||
		done2[1].(map[string]any)["asset_id"] == seg2Asset || done2[1].(map[string]any)["reused"] == true ||
		done2[2].(map[string]any)["asset_id"] != seg3Asset || done2[2].(map[string]any)["reused"] != true {
		t.Fatalf("局部重跑复用与重生成资产 ID 不符预期: %+v", done2)
	}
	hasConcat := false
	for _, mc := range mCalls {
		if mc.Path == "/internal/v1/video/concat" {
			hasConcat = true
		}
	}
	if !hasConcat {
		t.Fatalf("局部重跑后未触发 media-worker 视频重拼接")
	}
}
