package handlers_clip_ops

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/config"
	"github.com/ai-opc/opc-server/internal/srvor"
)

func TestWeChatSignatureAndAESRoundTrip(t *testing.T) {
	// 43 位标准 Base64 EncodingAESKey（解码后严格为 32 字节 AES-256 密钥）
	aesKey43 := "abcdefghijklmnopqrstuvwxyz0123456789ABCDEFG"
	token := "opc_kf_callback_token_2026"
	corpID := "ww1234567890abcdef"
	plainXML := `<xml><ToUserName><![CDATA[ww1234567890abcdef]]></ToUserName><FromUserName><![CDATA[wmUser001]]></FromUserName><MsgType><![CDATA[text]]></MsgType><Content><![CDATA[你好，请问套餐价格？]]></Content></xml>`

	encrypted, err := encryptWeChatAES(aesKey43, []byte(plainXML), corpID)
	if err != nil {
		t.Fatalf("企业微信 AES 加密失败: %v", err)
	}
	ts, nonce := "1734412345", "nonce98765"
	sig := computeWeChatSignature(token, ts, nonce, encrypted)
	if !verifyWeChatSignature(token, ts, nonce, encrypted, sig) {
		t.Fatalf("合法签名校验应当通过")
	}
	if verifyWeChatSignature(token, ts, nonce, encrypted, "deadbeef") {
		t.Fatalf("非法签名校验不应通过")
	}

	gotPlain, gotCorp, err := decryptWeChatAES(aesKey43, encrypted, corpID)
	if err != nil {
		t.Fatalf("企业微信 AES 解密失败: %v", err)
	}
	if string(gotPlain) != plainXML || gotCorp != corpID {
		t.Fatalf("解密明文或 CorpID 不匹配: got=%q corp=%q", string(gotPlain), gotCorp)
	}
	if _, _, err := decryptWeChatAES(aesKey43, encrypted, "wrong_corp"); err == nil {
		t.Fatalf("CorpID 不匹配时应当拒绝解密")
	}
}

func TestKFRulePriorityAndFourMatchModes(t *testing.T) {
	rules := []kfRuleItem{
		{ID: "r1", Priority: 1, MatchMode: "exact", Keywords: []string{"人工"}, ReplyText: "正在转接人工", Enabled: true},
		{ID: "r2", Priority: 2, MatchMode: "prefix", Keywords: []string{"查订单"}, ReplyText: "请提供订单号", Enabled: true},
		{ID: "r3", Priority: 3, MatchMode: "all", Keywords: []string{"企业", "报价"}, ReplyText: "企业版年费详情如下", Enabled: true},
		{ID: "r4", Priority: 4, MatchMode: "any", Keywords: []string{"价格", "多少钱"}, ReplyText: "标准版价格请见官网", Enabled: true},
		{ID: "r5", Priority: 0, MatchMode: "any", Keywords: []string{"禁用"}, ReplyText: "不应命中", Enabled: false},
	}

	cases := []struct {
		msg    string
		wantID string
		wantOK bool
	}{
		{"人工", "r1", true},
		{"查订单 12345", "r2", true},
		{"请问企业版如何报价？", "r3", true},
		{"这个多少钱呀", "r4", true},
		{"测试禁用规则", "", false},
		{"随便聊聊天气", "", false},
	}
	for _, tc := range cases {
		got, ok := matchKFRules(rules, tc.msg)
		if ok != tc.wantOK || got.ID != tc.wantID {
			t.Fatalf("msg=%q 期望 (%v,%s)，实际 (%v,%s)", tc.msg, tc.wantOK, tc.wantID, ok, got.ID)
		}
	}
}

func TestWeChatCallbackPlaintextAndAIFallback(t *testing.T) {
	llmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "chatcmpl_1", "model": "qwen3.8-27b",
			"choices": []map[string]any{{"index": 0, "message": map[string]any{"role": "assistant", "content": "您好，AI-OPC 支持全模态创作。"}, "finish_reason": "stop"}},
		})
	}))
	defer llmSrv.Close()

	cfg, _ := config.Load()
	cfg.SRVOR.LLMURL = llmSrv.URL
	deps := &common.Deps{Config: cfg, SRVOR: srvor.NewClient(cfg.SRVOR)}

	// 1. GET URL 明文联调验证
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/wechat-agent/callback?plaintext=1&echostr=hello_wx_2026", nil)
	handleWeChatCallbackVerify(deps).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "hello_wx_2026" {
		t.Fatalf("GET 明文验证失败: code=%d body=%q", rec.Code, rec.Body.String())
	}

	// 2. POST JSON 明文联调触发 Qwen3.8 回复
	body := `{"external_user_id":"wx_u1","customer_name":"测试客户","content":"平台支持哪些能力？"}`
	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodPost, "/wechat-agent/callback", bytes.NewBufferString(body))
	handleWeChatCallbackEvent(deps).ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK || !strings.Contains(rec2.Body.String(), "全模态创作") {
		t.Fatalf("POST 回调 AI 回复失败: code=%d body=%s", rec2.Code, rec2.Body.String())
	}

	// 3. 模型不可达时自动触发兜底回复
	cfgBad, _ := config.Load()
	cfgBad.SRVOR.LLMURL = "http://127.0.0.1:1"
	depsBad := &common.Deps{Config: cfgBad, SRVOR: srvor.NewClient(cfgBad.SRVOR)}
	ans, _, shortSrc, _ := generateKFReply(context.Background(), depsBad, &kfChannelConfig{
		FallbackReply: "人工客服马上为您服务", ContextWindow: 5,
	}, nil, nil, "在吗")
	if ans != "人工客服马上为您服务" || shortSrc != "ai" {
		t.Fatalf("兜底回复不符合预期: ans=%q src=%q", ans, shortSrc)
	}
}
