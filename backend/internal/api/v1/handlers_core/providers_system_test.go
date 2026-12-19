package handlers_core

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestProvidersListTestModelsAndReference(t *testing.T) {
	mockUpstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/models":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[{"id":"qwen3.8-27b"},{"id":"gpt-4o"}]}`))
		case "/healthz", "/health":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer mockUpstream.Close()

	r, _, sm := newTestRouter(t, mockUpstream.URL)
	tok := issueTestToken(t, sm, "usr_1", "ws_1", "creator")

	// 1. 查询 8 类配置卡片
	req := httptest.NewRequest(http.MethodGet, "/api/v1/providers", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /providers 期望 200，实际 %d", rec.Code)
	}
	var listRes struct {
		Data struct {
			Items []map[string]any `json:"items"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &listRes)
	if len(listRes.Data.Items) != 8 {
		t.Fatalf("期望 8 类配置卡片，实际 %d", len(listRes.Data.Items))
	}

	// 2. 探活测试
	testReq := httptest.NewRequest(http.MethodPost, "/api/v1/providers/super_agent/test", strings.NewReader(`{"base_url":"`+mockUpstream.URL+`"}`))
	testReq.Header.Set("Authorization", "Bearer "+tok)
	testRec := httptest.NewRecorder()
	r.ServeHTTP(testRec, testReq)
	if testRec.Code != http.StatusOK || !strings.Contains(testRec.Body.String(), `"online":true`) {
		t.Fatalf("探活期望 online=true，实际 %d: %s", testRec.Code, testRec.Body.String())
	}

	// 3. 动态拉取模型列表
	modReq := httptest.NewRequest(http.MethodPost, "/api/v1/providers/super_agent/models", strings.NewReader(`{"base_url":"`+mockUpstream.URL+`"}`))
	modReq.Header.Set("Authorization", "Bearer "+tok)
	modRec := httptest.NewRecorder()
	r.ServeHTTP(modRec, modReq)
	if modRec.Code != http.StatusOK || !strings.Contains(modRec.Body.String(), "qwen3.8-27b") {
		t.Fatalf("拉取模型列表失败: %d %s", modRec.Code, modRec.Body.String())
	}

	// 4. 非法卡片类型应返回 400
	badReq := httptest.NewRequest(http.MethodPost, "/api/v1/providers/unknown_card/test", nil)
	badReq.Header.Set("Authorization", "Bearer "+tok)
	badRec := httptest.NewRecorder()
	r.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("非法 card_type 期望 400，实际 %d", badRec.Code)
	}

	// 5. 本地开放 API 参考
	refReq := httptest.NewRequest(http.MethodGet, "/api/v1/providers/local-reference", nil)
	refReq.Header.Set("Authorization", "Bearer "+tok)
	refRec := httptest.NewRecorder()
	r.ServeHTTP(refRec, refReq)
	if refRec.Code != http.StatusOK || !strings.Contains(refRec.Body.String(), "curl") {
		t.Fatalf("本地 API 参考异常: %d %s", refRec.Code, refRec.Body.String())
	}
}

func TestSystemTelemetrySSEPluginsAndRBAC(t *testing.T) {
	mockSRVOR := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}))
	defer mockSRVOR.Close()

	r, _, sm := newTestRouter(t, mockSRVOR.URL)
	creatorTok := issueTestToken(t, sm, "usr_c", "ws_c", "creator")

	// 1. 遥测单次快照
	req := httptest.NewRequest(http.MethodGet, "/api/v1/system/telemetry", nil)
	req.Header.Set("Authorization", "Bearer "+creatorTok)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"online_count":11`) || !strings.Contains(rec.Body.String(), `"Wan2.2-S2V-14B 全身数字人引擎"`) || strings.Contains(rec.Body.String(), "llm_deepseek") {
		t.Fatalf("系统遥测异常: %d %s", rec.Code, rec.Body.String())
	}

	// 2. 遥测 SSE 流式响应头与首帧验证
	sseCtx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	sseReq := httptest.NewRequest(http.MethodGet, "/api/v1/system/telemetry/stream?interval=2", nil).WithContext(sseCtx)
	sseReq.Header.Set("Authorization", "Bearer "+creatorTok)
	sseRec := httptest.NewRecorder()
	r.ServeHTTP(sseRec, sseReq)
	if !strings.Contains(sseRec.Header().Get("Content-Type"), "text/event-stream") ||
		sseRec.Header().Get("X-Accel-Buffering") != "no" ||
		!strings.Contains(sseRec.Body.String(), "event: system.telemetry") {
		t.Fatalf("遥测 SSE 头或首帧不合规: ct=%s body=%s", sseRec.Header().Get("Content-Type"), sseRec.Body.String())
	}

	// 3. 系统插件加载真实 19 个 LoRA
	plReq := httptest.NewRequest(http.MethodGet, "/api/v1/system/plugins", nil)
	plReq.Header.Set("Authorization", "Bearer "+creatorTok)
	plRec := httptest.NewRecorder()
	r.ServeHTTP(plRec, plReq)
	var plRes struct {
		Data struct {
			PEFTLoRAs []any `json:"peft_loras"`
		} `json:"data"`
	}
	_ = json.Unmarshal(plRec.Body.Bytes(), &plRes)
	if len(plRes.Data.PEFTLoRAs) != 19 {
		t.Fatalf("期望加载 19 个实测 PEFT LoRA，实际 %d", len(plRes.Data.PEFTLoRAs))
	}

	// 4. 非管理员修改系统设置必须被拦截返回 403
	setReq := httptest.NewRequest(http.MethodPut, "/api/v1/system/settings", strings.NewReader(`{"brand_name":"hacked"}`))
	setReq.Header.Set("Authorization", "Bearer "+creatorTok)
	setRec := httptest.NewRecorder()
	r.ServeHTTP(setRec, setReq)
	if setRec.Code != http.StatusForbidden {
		t.Fatalf("非管理员更新系统设置期望 403，实际 %d", setRec.Code)
	}

	// 5. 解析华为昇腾 npu-smi info 样本输出（跳过主业务占用的 NPU 0/1，仅保留 NPU 2-7）
	sample := `
| 0   910B4-1                 | OK            | 186.4       48                0    / 0             |
| 0                           | 0000:C1:00.0  | 75          2140 / 32768      58210/ 65536         |
| 1   910B4-1                 | OK            | 180.1       47                0    / 0             |
| 0                           | 0000:C2:00.0  | 70          2140 / 32768      58100/ 65536         |
| 2   910B4-1                 | OK            | 92.5        38                0    / 0             |
| 0                           | 0000:81:00.0  | 15          1500 / 32768      27359/ 65536         |
| 4   910B4-1                 | OK            | 142.0       44                0    / 0             |
| 0                           | 0000:01:00.0  | 32          1800 / 32768      49100/ 65536         |
`
	devs := parseNPUSMIOutput(sample)
	if len(devs) != 2 || devs[0].ID != 2 || devs[0].HBMUsedMB != 27359 || devs[1].ID != 4 || devs[1].AICorePct != 32 {
		t.Fatalf("npu-smi 解析结果异常: %+v", devs)
	}
}
