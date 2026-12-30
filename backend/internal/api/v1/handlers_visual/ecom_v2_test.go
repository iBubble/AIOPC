package handlers_visual

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/ai-opc/opc-server/internal/srvor"
)

func TestEcommerceV2_9PlatformsVariantsCopyWhitelistAndLongPad(t *testing.T) {
	env := newV2TestEnv(t, "ws_v2_ecom")
	defer env.closeFn()
	ctx := context.Background()

	// 1. 9 平台模板（含小红书）+ MAIN(9)/DETAIL(9)/BUYER(5)/COPY_SECTIONS(8)
	recTpl, envTpl := env.doJSON(t, http.MethodGet, "/api/v1/ecommerce/templates", nil)
	if recTpl.Code != http.StatusOK {
		t.Fatalf("GET /ecommerce/templates 失败: %d", recTpl.Code)
	}
	td := envTpl.Data.(map[string]any)
	plats := td["platforms"].([]any)
	if len(plats) != 9 || !strings.Contains(recTpl.Body.String(), `"xiaohongshu"`) {
		t.Fatalf("期望 9 平台含 xiaohongshu，实际 %d", len(plats))
	}
	if len(td["main_variants"].([]any)) != 9 || len(td["detail_variants"].([]any)) != 9 ||
		len(td["buyer_variants"].([]any)) != 5 || len(td["copy_sections"].([]any)) != 8 {
		t.Fatalf("电商变体/文案分区数量异常: %+v", td)
	}

	// 2. /ecommerce/organize-copy 8节 + 原文白名单拦截幻觉 + 502 确定性降级
	hallucinated, _ := json.Marshal(map[string]any{
		"copy_intro":           "极简氮化镓快充",
		"intro_quotes":         []string{"304不锈钢内胆", "IP68深水浸泡99%灭菌"},
		"selling_point_quotes": []string{"600ml大容量"},
		"specification_quotes": []string{"尺寸120x60mm"},
	})
	env.onChat = func(idx int, req srvor.ChatRequest) (string, string, int) {
		return string(hallucinated), "stop", http.StatusOK
	}
	recCopy, envCopy := env.doJSON(t, http.MethodPost, "/api/v1/ecommerce/organize-copy", map[string]any{
		"product_name":        "手冲咖啡壶",
		"platform_template":   "xiaohongshu",
		"raw_text":            "304不锈钢内胆，防烫手柄",
		"core_selling_points": "600ml大容量；细口控流",
		"specifications":      "尺寸120x60mm",
	})
	if recCopy.Code != http.StatusOK || strings.Contains(recCopy.Body.String(), "IP68深水浸泡") {
		t.Fatalf("原文白名单未拦截幻觉或请求失败: %d %s", recCopy.Code, recCopy.Body.String())
	}
	cd := envCopy.Data.(map[string]any)
	if len(cd["sections"].([]any)) != 8 || !strings.Contains(recCopy.Body.String(), "已拦截模型未在原始资料中出现的编造引文") {
		t.Fatalf("8 节结构或防幻觉警告缺失: %+v", cd)
	}
	env.onChat = func(idx int, req srvor.ChatRequest) (string, string, int) {
		return "upstream down", "stop", http.StatusBadGateway
	}
	recFB, envFB := env.doJSON(t, http.MethodPost, "/api/v1/ecommerce/organize-copy", map[string]any{
		"product_name": "手冲咖啡壶", "raw_text": "304不锈钢内胆",
	})
	if recFB.Code != http.StatusOK || envFB.Data.(map[string]any)["fallback"] != true || envFB.Data.(map[string]any)["model"] != "deterministic" {
		t.Fatalf("大模型不可用时未降级确定性文案器: %d %s", recFB.Code, recFB.Body.String())
	}

	// 3. client_request_id 幂等去重 + 3:4 pad + 微信/小红书超长图 + 单槽重绘 slot_overrides
	masterPNG := makeOpaqueRGBPNG(t, 80, 60)
	master, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_v2", "image", "upload", "cup.png", "image/png", "", "", masterPNG, nil)
	createBody := map[string]any{
		"client_request_id": "req_ecom_idem_001", "master_asset_id": master.ID,
		"product_name": "极简咖啡壶", "platform_template": "xiaohongshu", "delivery_tier": "v3_lite",
		"core_selling_points": "细口控流",
	}
	recP1, envP1 := env.doJSON(t, http.MethodPost, "/api/v1/ecommerce/projects", createBody)
	if recP1.Code != http.StatusOK {
		t.Fatalf("创建电商项目失败: %d %s", recP1.Code, recP1.Body.String())
	}
	projID := envP1.Data.(map[string]any)["project"].(map[string]any)["id"].(string)
	recP2, envP2 := env.doJSON(t, http.MethodPost, "/api/v1/ecommerce/projects", createBody)
	if recP2.Code != http.StatusOK || envP2.Data.(map[string]any)["deduplicated"] != true ||
		envP2.Data.(map[string]any)["project"].(map[string]any)["id"] != projID {
		t.Fatalf("client_request_id 幂等去重失败: %d %s", recP2.Code, recP2.Body.String())
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		_, stEnv := env.doJSON(t, http.MethodGet, "/api/v1/ecommerce/projects/"+projID, nil)
		if stEnv.Data.(map[string]any)["status"] == "completed" {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	env.mu.Lock()
	mCalls := append([]v2MediaRecord(nil), env.mCalls...)
	env.mu.Unlock()
	padCnt, longWechat, longXHS := 0, false, false
	for _, mc := range mCalls {
		switch mc.Path {
		case "/internal/v1/media/ecommerce-delivery-pad":
			padCnt++
		case "/internal/v1/media/ecommerce-long-image":
			if mc.Body["layout"] == "wechat" {
				longWechat = true
			} else if mc.Body["layout"] == "xiaohongshu" {
				longXHS = true
			}
		}
	}
	if padCnt != 6 || !longWechat || !longXHS {
		t.Fatalf("期望 6 次 3:4 模糊延展与微信/小红书双超长图，实际 pad=%d wechat=%v xhs=%v", padCnt, longWechat, longXHS)
	}

	recRegen, envRegen := env.doJSON(t, http.MethodPost, "/api/v1/ecommerce/projects/"+projID+"/slots/MAIN_01_FRONT_HERO/regenerate", map[string]any{
		"custom_prompt": "更换暖调大理石台面光影", "sync": true,
	})
	if recRegen.Code != http.StatusOK {
		t.Fatalf("单张槽位重绘失败: %d %s", recRegen.Code, recRegen.Body.String())
	}
	ov := envRegen.Data.(map[string]any)["project"].(map[string]any)["slot_overrides"].(map[string]any)
	if ov["MAIN_01_FRONT_HERO"] == nil {
		t.Fatalf("slot_overrides 未持久化微调提示词: %+v", ov)
	}
}

func TestEcommerceV2_BatchCircuitBreakerAndProduct360Confirm(t *testing.T) {
	env := newV2TestEnv(t, "ws_v2_ecom_cb")
	defer env.closeFn()
	ctx := context.Background()

	master, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_v2", "image", "upload", "watch.png", "image/png", "", "", makeOpaqueRGBPNG(t, 80, 80), nil)

	// 1. 内容安全拒审仅单张失败继续；retryable=false & can_retry=false
	env.onEdit = func(idx int, prompt string) (int, string) {
		if idx == 0 {
			return http.StatusBadRequest, `{"error":"safety_violation: content_policy blocked"}`
		}
		return http.StatusOK, ""
	}
	rec1, env1 := env.doJSON(t, http.MethodPost, "/api/v1/ecommerce/projects", map[string]any{
		"master_asset_id": master.ID, "product_name": "运动手表", "platform_template": "tmall", "delivery_tier": "v3_lite",
	})
	if rec1.Code != http.StatusOK {
		t.Fatalf("创建安全拒审测试项目失败: %d", rec1.Code)
	}
	p1ID := env1.Data.(map[string]any)["project"].(map[string]any)["id"].(string)
	deadline := time.Now().Add(5 * time.Second)
	var p1Data map[string]any
	for time.Now().Before(deadline) {
		_, st := env.doJSON(t, http.MethodGet, "/api/v1/ecommerce/projects/"+p1ID, nil)
		p1Data = st.Data.(map[string]any)
		if p1Data["status"] == "partial_completed" || p1Data["status"] == "completed" || p1Data["status"] == "failed" {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if p1Data["status"] != "partial_completed" || p1Data["can_retry"] == true {
		t.Fatalf("内容拒审应单张跳过标 partial_completed 且 can_retry=false，实际 status=%v can_retry=%v", p1Data["status"], p1Data["can_retry"])
	}

	// 2. 429 限流立即熔断整批并标 retryable=true & batch_halted=true & can_retry=true
	env.mu.Lock()
	env.qEdCalls = 0
	env.mu.Unlock()
	env.onEdit = func(idx int, prompt string) (int, string) {
		return http.StatusTooManyRequests, `{"error":"rate_limit exceeded status 429"}`
	}
	rec2, env2 := env.doJSON(t, http.MethodPost, "/api/v1/ecommerce/projects", map[string]any{
		"master_asset_id": master.ID, "product_name": "熔断手表", "platform_template": "jd", "delivery_tier": "v3_lite",
	})
	if rec2.Code != http.StatusOK {
		t.Fatalf("创建熔断测试项目失败: %d", rec2.Code)
	}
	p2ID := env2.Data.(map[string]any)["project"].(map[string]any)["id"].(string)
	deadline2 := time.Now().Add(5 * time.Second)
	var p2Data map[string]any
	for time.Now().Before(deadline2) {
		_, st := env.doJSON(t, http.MethodGet, "/api/v1/ecommerce/projects/"+p2ID, nil)
		p2Data = st.Data.(map[string]any)
		if p2Data["status"] == "failed" || p2Data["status"] == "completed" {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	env.mu.Lock()
	edCalls := env.qEdCalls
	env.mu.Unlock()
	if p2Data["status"] != "failed" || p2Data["can_retry"] != true || edCalls > 2 || !strings.Contains(toJSONForTest(p2Data["slots"]), `"batch_halted":true`) {
		t.Fatalf("429 熔断异常: status=%v can_retry=%v edCalls=%d", p2Data["status"], p2Data["can_retry"], edCalls)
	}

	// 3. 360° 24fps 帧数校验 + capabilities + 180° 背面图人工确认/重生成闭环
	env.onEdit = nil
	recCap, envCap := env.doJSON(t, http.MethodGet, "/api/v1/product-360/capabilities?seconds=6", nil)
	if recCap.Code != http.StatusOK || toInt(envCap.Data.(map[string]any)["frames"]) != 158 || toInt(envCap.Data.(map[string]any)["strict_24fps_frames"]) != 144 {
		t.Fatalf("360 capabilities 期望 frames=158 strict=144，实际 %d: %s", recCap.Code, recCap.Body.String())
	}
	if recBadF, _ := env.doJSON(t, http.MethodPost, "/api/v1/product-360/generate", map[string]any{
		"asset_id": master.ID, "product_name": "手表", "duration_sec": 6, "frame_count": 100,
	}); recBadF.Code != http.StatusBadRequest {
		t.Fatalf("24fps 帧数错配期望 400，实际 %d", recBadF.Code)
	}

	recPend, envPend := env.doJSON(t, http.MethodPost, "/api/v1/product-360/generate", map[string]any{
		"asset_id": master.ID, "product_name": "机械手表", "duration_sec": 6, "steps": 8, "output_size": 512, "require_back_confirm": true, "sync": true,
	})
	if recPend.Code != http.StatusOK || envPend.Data.(map[string]any)["status"] != "pending_review" {
		t.Fatalf("require_back_confirm 必须停在 pending_review，实际 %d %s", recPend.Code, recPend.Body.String())
	}
	tID := envPend.Data.(map[string]any)["task_id"].(string)
	if recRej, _ := env.doJSON(t, http.MethodPost, "/api/v1/product-360/tasks/"+tID+"/back-view/confirm", map[string]any{"approved": false}); recRej.Code != http.StatusOK {
		t.Fatalf("驳回 180° 背面图失败: %d", recRej.Code)
	}
	if recReg, _ := env.doJSON(t, http.MethodPost, "/api/v1/product-360/tasks/"+tID+"/back-view/regenerate", map[string]any{"prompt": "金属表扣居中", "sync": true}); recReg.Code != http.StatusOK {
		t.Fatalf("重生成 180° 背面图失败: %d %s", recReg.Code, recReg.Body.String())
	}
	recConf, envConf := env.doJSON(t, http.MethodPost, "/api/v1/product-360/tasks/"+tID+"/back-view/confirm", map[string]any{"approved": true, "sync": true})
	if recConf.Code != http.StatusOK || envConf.Data.(map[string]any)["status"] != "completed" {
		t.Fatalf("确认 180° 背面图合成 360° 失败: %d %s", recConf.Code, recConf.Body.String())
	}
}

func toJSONForTest(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
