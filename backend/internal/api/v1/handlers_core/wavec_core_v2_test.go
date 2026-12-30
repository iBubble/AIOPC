package handlers_core

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ai-opc/opc-server/internal/media"
	"github.com/ai-opc/opc-server/internal/srvor"
)

func TestWaveC_Core_ChatToolsPresetsMentionsAndDocs(t *testing.T) {
	round := 0
	llmMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/chat/completions":
			round++
			w.Header().Set("Content-Type", "text/event-stream")
			switch round {
			case 1:
				_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"c1\",\"function\":{\"name\":\"search_director_library\",\"arguments\":\"{\\\"query\\\":\\\"产品\\\"}\"}}]}}]}\n\ndata: [DONE]\n\n"))
			case 2:
				_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"c2\",\"function\":{\"name\":\"build_handoff_action_card\",\"arguments\":\"{\\\"target_module\\\":\\\"director-storyboard\\\",\\\"title\\\":\\\"带参进导演台\\\",\\\"prefill_params\\\":{\\\"theme\\\":\\\"新品\\\"}}\"}}]}}]}\n\ndata: [DONE]\n\n"))
			default:
				_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"检索并生成了跳转卡片。\"}}]}\n\ndata: [DONE]\n\n"))
			}
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok"})
		}
	}))
	defer llmMock.Close()

	mwMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/internal/v1/doc/extract-text" {
			_ = json.NewEncoder(w).Encode(map[string]any{"text": "来自侧车提取的剧本正文"})
			return
		}
		http.NotFound(w, r)
	}))
	defer mwMock.Close()

	r, deps, sm := newTestRouter(t, llmMock.URL)
	deps.Media = media.NewClient(mwMock.URL, "tok")
	tok := issueTestToken(t, sm, "usr_c1", "ws_c1", "creator")

	// 1. 验证 GET /api/v1/chat/presets 返回 4 预设与 Local-First 元数据
	reqP := httptest.NewRequest(http.MethodGet, "/api/v1/chat/presets", nil)
	reqP.Header.Set("Authorization", "Bearer "+tok)
	recP := httptest.NewRecorder()
	r.ServeHTTP(recP, reqP)
	if recP.Code != http.StatusOK || !strings.Contains(recP.Body.String(), `"doc_analysis"`) || !strings.Contains(recP.Body.String(), `"qwen3.8-27b"`) {
		t.Fatalf("/chat/presets 响应异常: %d %s", recP.Code, recP.Body.String())
	}

	// 2. 验证文档提取：先走 media-worker，不可用时回退纯 Go DOCX XML 并拦截二进制
	tmpDir := t.TempDir()
	docxPath := filepath.Join(tmpDir, "brief.docx")
	var zb bytes.Buffer
	zw := zip.NewWriter(&zb)
	fw, _ := zw.Create("word/document.xml")
	_, _ = fw.Write([]byte(`<w:document><w:body><w:p><w:r><w:t>短剧分镜需求</w:t></w:r></w:p></w:body></w:document>`))
	_ = zw.Close()
	_ = os.WriteFile(docxPath, zb.Bytes(), 0o644)

	txtSidecar, _ := extractDocumentAttachmentText(context.Background(), deps, docxPath, "brief.docx")
	if txtSidecar != "来自侧车提取的剧本正文" {
		t.Fatalf("侧车文档提取失败: %q", txtSidecar)
	}
	deps.Media = nil
	txtFallback, _ := extractDocumentAttachmentText(context.Background(), deps, docxPath, "brief.docx")
	if txtFallback != "短剧分镜需求" {
		t.Fatalf("DOCX XML 兜底提取失败: %q", txtFallback)
	}
	binPath := filepath.Join(tmpDir, "raw.bin")
	_ = os.WriteFile(binPath, []byte{0x00, 0xFF, 0x01}, 0o644)
	if binTxt, note := extractDocumentAttachmentText(context.Background(), deps, binPath, "raw.bin"); binTxt != "" || !strings.Contains(note, "二进制") {
		t.Fatalf("二进制文档必须被安全跳过: txt=%q note=%q", binTxt, note)
	}

	// 3. 验证行内 @ 芯片上下文丰富与 3 轮 Tool-Calling SSE + Handoff
	enriched := enrichPromptWithMentions(context.Background(), deps, "ws_c1", "请结合 @[asset:director_strategy:minimal-product-ad|极简产品] 创作")
	if !strings.Contains(enriched, "极简产品") || !strings.Contains(enriched, "导演策略") {
		t.Fatalf("@ 导演策略芯片解析失败: %q", enriched)
	}
	recSSE := httptest.NewRecorder()
	var cBuf, rBuf strings.Builder
	tools, cards, err := runChatToolLoopSSE(
		context.Background(), recSSE, recSSE, deps, "ws_c1", "chs_1", "msg_1",
		false, srvor.ExternalProvider{}, "qwen3.8-27b",
		[]srvor.ChatMessage{{Role: "user", Content: enriched}}, nil, 0, true, &cBuf, &rBuf,
	)
	if err != nil || len(tools) != 2 || len(cards) != 1 || cards[0]["route"] != "/director-storyboard" {
		t.Fatalf("多轮 Tool-Calling SSE 失败: err=%v tools=%+v cards=%+v", err, tools, cards)
	}
	for _, ev := range []string{"event: chat.tool_call", "event: chat.tool_result", "event: chat.handoff", "event: chat.delta"} {
		if !strings.Contains(recSSE.Body.String(), ev) {
			t.Fatalf("SSE 输出缺少事件 %s", ev)
		}
	}
}

func TestWaveC_Core_SystemMatrixV2AndLineageRoutes(t *testing.T) {
	srvMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok"})
	}))
	defer srvMock.Close()

	r, _, sm := newTestRouter(t, srvMock.URL)
	tok := issueTestToken(t, sm, "usr_s1", "ws_s1", "creator")

	for _, ep := range []string{"/api/v1/system/version", "/api/v1/system/matrix", "/api/v1/system/plugins", "/api/v1/system/telemetry", "/api/v1/assets/ast_1/lineage"} {
		unauth := httptest.NewRecorder()
		r.ServeHTTP(unauth, httptest.NewRequest(http.MethodGet, ep, nil))
		if unauth.Code != http.StatusUnauthorized {
			t.Fatalf("%s 未认证期望 401，实际 %d", ep, unauth.Code)
		}
		req := httptest.NewRequest(http.MethodGet, ep, nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s 期望 200，实际 %d: %s", ep, rec.Code, rec.Body.String())
		}
	}

	reqM := httptest.NewRequest(http.MethodGet, "/api/v1/system/matrix", nil)
	reqM.Header.Set("Authorization", "Bearer "+tok)
	recM := httptest.NewRecorder()
	r.ServeHTTP(recM, reqM)
	var res struct {
		Data struct {
			Version        string           `json:"version"`
			LocalFirst     bool             `json:"local_first"`
			TestedH3LoRAs  []map[string]any `json:"tested_h3_loras"`
			CapabilityMat  []map[string]any `json:"capability_matrix"`
			HardwareBounds []string         `json:"hardware_boundaries"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recM.Body.Bytes(), &res); err != nil {
		t.Fatalf("解析 /system/matrix 失败: %v", err)
	}
	if res.Data.Version != "v2.0.0" || !res.Data.LocalFirst || len(res.Data.TestedH3LoRAs) < 11 || len(res.Data.CapabilityMat) < 5 || len(res.Data.HardwareBounds) < 4 {
		t.Fatalf("/system/matrix v2.0.0 矩阵内容不完整: %+v", res.Data)
	}
}

func TestChatPromptCraftToolDefinitionAndSearch(t *testing.T) {
	_, deps, _ := newTestRouter(t, "")
	deps.Config.AssetsDir = "../../../../../assets"

	defs := chatToolDefinitions()
	foundDef := false
	for _, raw := range defs {
		if m, ok := raw.(map[string]any); ok {
			if fn, ok := m["function"].(map[string]any); ok && fn["name"] == "search_prompt_craft_skills" {
				foundDef = true
				break
			}
		}
	}
	if !foundDef {
		t.Fatalf("chatToolDefinitions 未注册 search_prompt_craft_skills")
	}

	res := executeChatTool(context.Background(), deps, "ws_test", "call_craft_1", "search_prompt_craft_skills", `{"domain":"emotion_arc","query":"悲伤","limit":5}`)
	if res.Status != "completed" || res.ResultCount == 0 {
		t.Fatalf("执行 search_prompt_craft_skills 失败: status=%s count=%d summary=%s", res.Status, res.ResultCount, res.Summary)
	}
}
