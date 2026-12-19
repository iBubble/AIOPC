package handlers_core

import (
	"archive/zip"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/ai-opc/opc-server/internal/srvor"
)

func TestMemberPlansWechatStateAndWorkflows(t *testing.T) {
	r, deps, sm := newTestRouter(t, "")
	tok := issueTestToken(t, sm, "usr_m1", "ws_m1", "creator")

	// 1. 会员套餐列表
	req := httptest.NewRequest(http.MethodGet, "/api/v1/member/plans", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"enterprise"`) {
		t.Fatalf("会员套餐查询异常: %d %s", rec.Code, rec.Body.String())
	}

	// 2. 微信扫码绑定 state 签发与防重放校验
	qrReq := httptest.NewRequest(http.MethodGet, "/api/v1/member/wechat-bind-qr", nil)
	qrReq.Header.Set("Authorization", "Bearer "+tok)
	qrRec := httptest.NewRecorder()
	r.ServeHTTP(qrRec, qrReq)
	if qrRec.Code != http.StatusOK {
		t.Fatalf("微信绑定二维码接口期望 200，实际 %d", qrRec.Code)
	}
	var qrRes struct {
		Data struct {
			State string `json:"state"`
		} `json:"data"`
	}
	_ = json.Unmarshal(qrRec.Body.Bytes(), &qrRes)
	if qrRes.Data.State == "" {
		t.Fatalf("未生成微信绑定 state")
	}
	if verifyWechatBindState(context.Background(), deps, qrRes.Data.State, "usr_other") {
		t.Fatalf("跨用户不应通过 state 校验")
	}
	if !verifyWechatBindState(context.Background(), deps, qrRes.Data.State, "usr_m1") {
		t.Fatalf("合法用户首次 state 校验应通过")
	}
	if verifyWechatBindState(context.Background(), deps, qrRes.Data.State, "usr_m1") {
		t.Fatalf("一次性 state 二次重放必须被拒绝")
	}

	// 3. 系统工作流目录与版本接口
	wfReq := httptest.NewRequest(http.MethodGet, "/api/v1/system/workflows", nil)
	wfReq.Header.Set("Authorization", "Bearer "+tok)
	wfRec := httptest.NewRecorder()
	r.ServeHTTP(wfRec, wfReq)
	if wfRec.Code != http.StatusOK || !strings.Contains(wfRec.Body.String(), "wf_video_h3_t2va") {
		t.Fatalf("系统工作流目录异常: %d %s", wfRec.Code, wfRec.Body.String())
	}

	verReq := httptest.NewRequest(http.MethodGet, "/api/v1/system/version", nil)
	verReq.Header.Set("Authorization", "Bearer "+tok)
	verRec := httptest.NewRecorder()
	r.ServeHTTP(verRec, verReq)
	if verRec.Code != http.StatusOK || !strings.Contains(verRec.Body.String(), "go_version") {
		t.Fatalf("系统版本接口异常: %d %s", verRec.Code, verRec.Body.String())
	}
}

func TestChatMultimodalAttachmentsAndSanitize(t *testing.T) {
	_, deps, _ := newTestRouter(t, "")

	// 1. 超过 8 个附件必须拒绝
	tooMany := make([]chatAttachment, 9)
	if _, err := buildMultimodalUserContent(context.Background(), deps, "ws_1", "分析附件", tooMany); err == nil {
		t.Fatalf("超过 8 个附件时必须返回校验错误")
	}

	// 2. 图片 data_url + 文本附件正确构建 OpenAI VLM 多模态数组
	atts := []chatAttachment{
		{Filename: "brief.txt", Text: "目标受众：25-35岁科技从业者"},
		{Filename: "hero.png", DataURL: "data:image/png;base64,iVBORw0KGgo="},
	}
	content, err := buildMultimodalUserContent(context.Background(), deps, "ws_1", "请点评海报与文案", atts)
	if err != nil {
		t.Fatalf("构建多模态内容失败: %v", err)
	}
	parts, ok := content.([]map[string]any)
	if !ok || len(parts) != 2 || parts[0]["type"] != "text" || parts[1]["type"] != "image_url" {
		t.Fatalf("多模态 VLM 内容结构不符合预期: %#v", content)
	}
	if !strings.Contains(parts[0]["text"].(string), "目标受众") {
		t.Fatalf("文本附件未注入上下文: %#v", parts[0]["text"])
	}

	// 3. 预设模式与智能体视图归一化校验
	for _, m := range []string{"deep_chat", "task_plan", "content_create", "doc_analysis"} {
		if normalizePresetMode(m) != m {
			t.Fatalf("预设模式 %s 归一化异常", m)
		}
	}
	if normalizePresetMode("invalid_mode") != "deep_chat" {
		t.Fatalf("未知模式应回退 deep_chat")
	}
	if normalizeAgentView("openclaw") != "openclaw" || normalizeAgentView("other") != "super_agent" {
		t.Fatalf("agent_view 归一化异常")
	}

	// 4. 参数快照递归脱敏校验
	rawSnap := map[string]any{
		"prompt":  "日落海边",
		"api_key": "sk-live-secret-123456",
		"nested": map[string]any{
			"client_secret": "top-secret-xyz",
			"steps":         9,
		},
	}
	clean := sanitizeSnapshot(rawSnap)
	if clean["api_key"] != "****" {
		t.Fatalf("顶层 api_key 未脱敏: %v", clean["api_key"])
	}
	nested := clean["nested"].(map[string]any)
	if nested["client_secret"] != "****" || nested["steps"] != 9 {
		t.Fatalf("嵌套敏感字段脱敏异常: %#v", nested)
	}

	// 5. UTF-8 中文按 rune 安全截断不产生乱码
	zh := "OPC工作站新媒体智能创作平台"
	cut := truncateString(zh, 6)
	if !utf8.ValidString(cut) || !strings.HasPrefix(cut, "OPC工作站") {
		t.Fatalf("UTF-8 安全截断异常: %q", cut)
	}
}

func TestPublicBootstrapLiveComputeStatus(t *testing.T) {
	mockSRVOR := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}))
	defer mockSRVOR.Close()

	bootstrapCacheMu.Lock()
	bootstrapCacheVal = nil
	bootstrapCacheMu.Unlock()

	r, _, _ := newTestRouter(t, mockSRVOR.URL)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/public/bootstrap", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("bootstrap 期望 200，实际 %d", rec.Code)
	}
	var resp struct {
		Code int `json:"code"`
		Data struct {
			BrandName     string `json:"brand_name"`
			ComputeStatus struct {
				Online       bool `json:"online"`
				ActiveModels int  `json:"active_models"`
				GatewayOK    bool `json:"gateway_ok"`
			} `json:"compute_status"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || resp.Code != 0 {
		t.Fatalf("解析 bootstrap 响应失败: %s", rec.Body.String())
	}
	if resp.Data.BrandName == "" || !resp.Data.ComputeStatus.Online || resp.Data.ComputeStatus.ActiveModels != 11 || !resp.Data.ComputeStatus.GatewayOK {
		t.Fatalf("bootstrap 算力探活状态不符合预期: %+v", resp.Data)
	}
}

func TestChatRoutingDocExtractAndTaskDeleteRoute(t *testing.T) {
	// 1. 聊天路由与模型名映射（历史 deepseek 标识平滑回退本机 qwen3.8-27b）
	ext := srvor.ExternalProvider{ModelID: "gpt-4.1-mini"}
	if got := resolveEffectiveModelID("deepseek-r1-70b", false, false, ext); got != "qwen3.8-27b" {
		t.Fatalf("历史 DeepSeek 标识回退映射错误: %q", got)
	}
	if got := resolveEffectiveModelID("custom-super-agent", true, false, ext); got != "gpt-4.1-mini" {
		t.Fatalf("外部占位名应替换为配置的 ext.ModelID: %q", got)
	}
	if got := resolveEffectiveModelID("openclaw-gateway", true, false, ext); got != "gpt-4.1-mini" {
		t.Fatalf("openclaw 占位名应替换为配置的 ext.ModelID: %q", got)
	}
	if _, useExt, err := resolveChatRoute(context.Background(), nil, "ws_1", "openclaw", "openclaw-gateway"); err == nil || useExt {
		t.Fatalf("未配置 OpenClaw 外部渠道时应报错引导，而非静默放行: useExt=%v err=%v", useExt, err)
	}
	if _, useExt, err := resolveChatRoute(context.Background(), nil, "ws_1", "assistant", "qwen3.8-27b"); err != nil || useExt {
		t.Fatalf("本地 Qwen 模型不应走外部渠道: useExt=%v err=%v", useExt, err)
	}

	// 2. 文档附件解析：DOCX 纯文本提取成功，二进制文件安全拦截不吐乱码
	tmpDir := t.TempDir()
	docxPath := filepath.Join(tmpDir, "brief.docx")
	f, err := os.Create(docxPath)
	if err != nil {
		t.Fatalf("创建临时 docx 失败: %v", err)
	}
	zw := zip.NewWriter(f)
	w, _ := zw.Create("word/document.xml")
	_, _ = w.Write([]byte(`<w:document><w:body><w:p><w:r><w:t>OPC工作站短视频脚本策划</w:t></w:r></w:p></w:body></w:document>`))
	_ = zw.Close()
	_ = f.Close()
	txt, note := extractDocumentAttachmentText(context.Background(), nil, docxPath, "brief.docx")
	if !strings.Contains(txt, "OPC工作站短视频脚本策划") || note != "" {
		t.Fatalf("DOCX 纯文本提取失败: txt=%q note=%q", txt, note)
	}

	binPath := filepath.Join(tmpDir, "raw.bin")
	_ = os.WriteFile(binPath, []byte{0x00, 0xFF, 0xFE, 0x12, 0x34}, 0o600)
	binTxt, binNote := extractDocumentAttachmentText(context.Background(), nil, binPath, "raw.bin")
	if binTxt != "" || binNote == "" {
		t.Fatalf("二进制附件必须安全拦截并给出提示: txt=%q note=%q", binTxt, binNote)
	}

	// 3. DELETE /api/v1/tasks/{id} 路由注册与微信绑定防绕过校验
	r, _, sm := newTestRouter(t, "")
	tok := issueTestToken(t, sm, "usr_d1", "ws_d1", "creator")

	delReq := httptest.NewRequest(http.MethodDelete, "/api/v1/tasks/tsk_unit_01?delete_asset=1", nil)
	delReq.Header.Set("Authorization", "Bearer "+tok)
	delRec := httptest.NewRecorder()
	r.ServeHTTP(delRec, delReq)
	if delRec.Code == http.StatusNotFound || delRec.Code == http.StatusMethodNotAllowed {
		t.Fatalf("DELETE /api/v1/tasks/{id} 路由未正确注册: %d %s", delRec.Code, delRec.Body.String())
	}

	// 微信直传 openid 无 code 必须被拒
	wxReq := httptest.NewRequest(http.MethodPost, "/api/v1/member/wechat-bind", strings.NewReader(`{"state":"fake","wechat_openid":"oBypass123"}`))
	wxReq.Header.Set("Authorization", "Bearer "+tok)
	wxReq.Header.Set("Content-Type", "application/json")
	wxRec := httptest.NewRecorder()
	r.ServeHTTP(wxRec, wxReq)
	if wxRec.Code != http.StatusBadRequest {
		t.Fatalf("微信直传 openid 绕过必须返回 400，实际 %d %s", wxRec.Code, wxRec.Body.String())
	}
}
