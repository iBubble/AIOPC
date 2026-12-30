package handlers_clip_ops

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/ai-opc/opc-server/internal/media"
	"github.com/ai-opc/opc-server/internal/srvor"
	"github.com/go-chi/chi/v5"
)

func TestWaveB_WecomKF_ClientSyncDebounceAndRoutes(t *testing.T) {
	var mu sync.Mutex
	tokenIssued := 0
	syncCalls := 0
	var sentBodies []map[string]any

	wecomMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/gettoken":
			mu.Lock()
			tokenIssued++
			curTok := "tok_" + string(rune('0'+tokenIssued))
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"errcode": 0, "errmsg": "ok", "access_token": curTok, "expires_in": 7200})
		case "/kf/sync_msg":
			mu.Lock()
			syncCalls++
			callN := syncCalls
			mu.Unlock()
			if callN == 1 {
				_ = json.NewEncoder(w).Encode(map[string]any{"errcode": 40014, "errmsg": "invalid access_token"})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"errcode": 0, "errmsg": "ok", "next_cursor": "cur_02", "has_more": 0,
				"msg_list": []map[string]any{{
					"msgid": "wxm_1", "open_kfid": "wkf_01", "external_userid": "wm_u1",
					"send_time": 1735000000, "origin": 3, "msgtype": "text",
					"text": map[string]string{"content": "你好请问价格"},
				}},
			})
		case "/kf/send_msg":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			sentBodies = append(sentBodies, body)
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"errcode": 0, "errmsg": "ok", "msgid": "wx_out_001"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer wecomMock.Close()

	restoreBase := setWecomAPIBaseURLForTest(wecomMock.URL)
	defer restoreBase()

	deps, tok := buildTestDeps(t, "", "")
	cli := NewWecomKFClient(deps, "")
	cli.InvalidateAccessToken(context.Background(), "corp_test", "sec_test")

	// 1. 测试 Token 过期码 40014 自动刷新重试 + sync_msg 拉取
	syncRes, err := cli.SyncMsg(context.Background(), "corp_test", "sec_test", WecomSyncMsgRequest{OpenKfID: "wkf_01", Cursor: "cur_01"})
	if err != nil || syncRes.NextCursor != "cur_02" || len(syncRes.MsgList) != 1 || bool(syncRes.HasMore) {
		t.Fatalf("企微 sync_msg 或 40014 自动刷新失败: res=%+v err=%v", syncRes, err)
	}
	mu.Lock()
	tokCnt := tokenIssued
	mu.Unlock()
	if tokCnt != 2 {
		t.Fatalf("期望 40014 触发重新获取 token（共 2 次），实际 %d 次", tokCnt)
	}

	// 2. 测试 UTF-8 2048 字节安全截断 + msgid 幂等发送
	longChinese := strings.Repeat("测", 800) // 2400 bytes
	sendRes, err := cli.SendTextMsg(context.Background(), "corp_test", "sec_test", "wm_u1", "wkf_01", longChinese, "msg_idem_01")
	if err != nil || sendRes.MsgID != "wx_out_001" {
		t.Fatalf("SendTextMsg 发送失败: res=%+v err=%v", sendRes, err)
	}
	mu.Lock()
	lastSent := sentBodies[len(sentBodies)-1]
	sentBodies = nil
	mu.Unlock()
	sentText := lastSent["text"].(map[string]any)["content"].(string)
	if len(sentText) > wecomMaxTextBytes || !utf8.ValidString(sentText) {
		t.Fatalf("企微消息未安全截断 <=2048B 或出现半个 UTF-8 字符: bytes=%d valid=%v", len(sentText), utf8.ValidString(sentText))
	}
	if lastSent["msgid"] != "msg_idem_01" {
		t.Fatalf("SendTextMsg 缺少幂等 msgid: %+v", lastSent)
	}

	// 3. 测试 reply_delay_ms 消息防抖合并（同会话连发 2 条 -> 旧待发标 superseded，仅合并发 1 条）
	llmMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "c1", "choices": []map[string]any{{"index": 0, "message": map[string]any{"role": "assistant", "content": "已合并回复：标准版 199 元含税。"}}},
		})
	}))
	defer llmMock.Close()
	deps.Config.SRVOR.LLMURL = llmMock.URL
	deps.SRVOR = srvor.NewClient(deps.Config.SRVOR)
	cfg := &kfChannelConfig{
		WorkspaceID: "ws_deb_test", CorpID: "corp_test", Secret: "sec_test", OpenKfID: "wkf_01",
		AutoReply: true, ReplyDelayMS: 120, ContextWindow: 10, LLMModel: "qwen3.8-27b",
	}
	rec1 := scheduleKFDebouncedReply(deps, cfg, "conv_deb_1", "wm_u1", "kfm_in_1", "请问标准版多少钱", true)
	rec2 := scheduleKFDebouncedReply(deps, cfg, "conv_deb_1", "wm_u1", "kfm_in_2", "含税开发票吗", true)
	r1, ok1 := getKFDebounceRecord(rec1)
	if !ok1 || r1.Status != "superseded" || r1.SupersededBy != "kfm_in_2" {
		t.Fatalf("防抖窗口内旧待发记录应立即标为 superseded: %+v", r1)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if r2, ok2 := getKFDebounceRecord(rec2); ok2 && r2.Status == "sent" {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	r2, _ := getKFDebounceRecord(rec2)
	mu.Lock()
	debSentCnt := len(sentBodies)
	mu.Unlock()
	if r2.Status != "sent" || debSentCnt != 1 {
		t.Fatalf("防抖合并后只应发送 1 次企微消息: status=%s sentCount=%d", r2.Status, debSentCnt)
	}

	// 4. 测试挂载的企微回调 kf_msg_or_event (200 success) + preflight + handoff-rules
	r := chi.NewRouter()
	RegisterRoutes(r, deps)
	cbReq := httptest.NewRequest(http.MethodPost, "/wechat-agent/callback", strings.NewReader(`<xml><ToUserName><![CDATA[ww1]]></ToUserName><Event><![CDATA[kf_msg_or_event]]></Event><Token><![CDATA[cb_tok]]></Token><OpenKfId><![CDATA[wkf_01]]></OpenKfId></xml>`))
	cbRec := httptest.NewRecorder()
	r.ServeHTTP(cbRec, cbReq)
	if cbRec.Code != http.StatusOK || strings.TrimSpace(cbRec.Body.String()) != "success" {
		t.Fatalf("kf_msg_or_event 必须立即同步返回 200 success，实际 %d %q", cbRec.Code, cbRec.Body.String())
	}
	for _, path := range []string{"/kf/preflight", "/kf/handoff-rules"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s 失败: %d %s", path, rec.Code, rec.Body.String())
		}
	}
}

func TestWaveB_Douyin_OAuthPipeUploadAndOpsRender(t *testing.T) {
	var uploadedPath, createdPath, uploadedSHA string
	var uploadedContentLen int64
	douyinMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/douyin/v1/video/upload_video/":
			uploadedPath = r.URL.Path
			uploadedContentLen = r.ContentLength
			_ = r.ParseMultipartForm(16 << 20)
			f, _, err := r.FormFile("video")
			if err == nil {
				b, _ := io.ReadAll(f)
				_ = f.Close()
				sum := sha256.Sum256(b)
				uploadedSHA = hex.EncodeToString(sum[:])
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"error_code": 0, "video": map[string]any{"video_id": "v_dy_001"}}})
		case "/api/douyin/v1/video/create_video/":
			createdPath = r.URL.Path
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"error_code": 0, "item_id": "item_dy_999"}})
		case "/oauth/refresh_token/":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": map[string]any{"error_code": 0, "access_token": "acc_new", "refresh_token": "ref_new", "open_id": "open_123", "expires_in": 86400, "refresh_expires_in": 2592000, "scope": "user_info,video.create.bind"},
			})
		case "/v1/voices/tts-clone":
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = w.Write([]byte("ID3mock-mp3-audio-bytes"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer douyinMock.Close()

	origBase := douyinAPIBaseURL
	origInsec := allowInsecureDouyinRedirectForTest
	douyinAPIBaseURL = douyinMock.URL
	allowInsecureDouyinRedirectForTest = true
	defer func() { douyinAPIBaseURL = origBase; allowInsecureDouyinRedirectForTest = origInsec }()

	deps, tok := buildTestDeps(t, "", "")
	deps.Config.SRVOR.VoiceCloneURL = douyinMock.URL
	deps.SRVOR = srvor.NewClient(deps.Config.SRVOR)
	r := chi.NewRouter()
	RegisterRoutes(r, deps)

	// 1. 抖音两阶段 OAuth state 一次性防重放 + 阶段2同 client_key/open_id 强校验
	authBody, _ := json.Marshal(map[string]any{
		"client_key": "ck_test", "client_secret": "cs_test",
		"redirect_uri": douyinMock.URL + "/cb", "account_name": "测试号",
	})
	authReq := httptest.NewRequest(http.MethodPost, "/short-ops/oauth/douyin/authorize", bytes.NewReader(authBody))
	authReq.Header.Set("Authorization", "Bearer "+tok)
	authReq.Header.Set("Content-Type", "application/json")
	authRec := httptest.NewRecorder()
	r.ServeHTTP(authRec, authReq)
	if authRec.Code != http.StatusOK {
		t.Fatalf("POST /short-ops/oauth/douyin/authorize 失败: %d %s", authRec.Code, authRec.Body.String())
	}
	var authResp struct {
		Data struct {
			AuthorizationURL string `json:"authorization_url"`
			OAuthScope       string `json:"oauth_scope"`
		} `json:"data"`
	}
	_ = json.Unmarshal(authRec.Body.Bytes(), &authResp)
	u, _ := url.Parse(authResp.Data.AuthorizationURL)
	rawState := u.Query().Get("state")
	if authResp.Data.OAuthScope != "user_info" || rawState == "" {
		t.Fatalf("阶段 1 OAuth scope 或 state 异常: %+v", authResp.Data)
	}
	if _, code, _ := claimDouyinOAuthSession(rawState); code != 0 {
		t.Fatalf("首次认领 state 失败: code=%d", code)
	}
	if _, code, _ := claimDouyinOAuthSession(rawState); code != http.StatusConflict {
		t.Fatalf("重放同一 state 期望 409，实际 %d", code)
	}
	if code, _ := validateDouyinStage2Binding("open_A", "ck_1", "ck_1", "open_B", sha256HexString("open_A")); code != http.StatusConflict {
		t.Fatalf("阶段 2 open_id 不匹配期望 409，实际 %d", code)
	}
	if code, _ := validateDouyinStage2Binding("open_A", "ck_1", "ck_1", "open_A", sha256HexString("open_A")); code != 0 {
		t.Fatalf("阶段 2 同 client_key+open_id 校验应当通过: %d", code)
	}

	// 2. io.Pipe 流式上传至官方 _video 路径 + 发布前 SHA-256 校验
	vidPath := filepath.Join(t.TempDir(), "ready_1080p.mp4")
	vidBytes := []byte("ftypisom-real-douyin-stream-payload-1234567890")
	if err := os.WriteFile(vidPath, vidBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(vidBytes)
	wantSHA := hex.EncodeToString(sum[:])
	ast := &assetRecord{ID: "ast_dy_1", Filename: "ready_1080p.mp4", MimeType: "video/mp4", AbsPath: vidPath, DurationSec: 12}
	if _, _, err := validateLocalDouyinVideo(context.Background(), deps, ast, "deadbeef", ""); err == nil {
		t.Fatalf("SHA-256 篡改校验应报错中止")
	}
	gotSHA, gotSize, err := validateLocalDouyinVideo(context.Background(), deps, ast, wantSHA, wantSHA)
	if err != nil || gotSHA != wantSHA || gotSize != int64(len(vidBytes)) {
		t.Fatalf("validateLocalDouyinVideo 异常: sha=%s size=%d err=%v", gotSHA, gotSize, err)
	}
	itemID, err := publishDouyinVideoWithValidated(context.Background(), "open_A", "tok_A", "新品推荐", []string{"科技", "OPC"}, ast, gotSize)
	if err != nil || itemID != "item_dy_999" || uploadedPath != "/api/douyin/v1/video/upload_video/" ||
		createdPath != "/api/douyin/v1/video/create_video/" || uploadedSHA != wantSHA || uploadedContentLen <= gotSize {
		t.Fatalf("抖音流式上传或官方路径异常: item=%s up=%s cr=%s shaMatch=%v len=%d err=%v", itemID, uploadedPath, createdPath, uploadedSHA == wantSHA, uploadedContentLen, err)
	}

	// 3. 短视频制作默认 1080x1920 + 配音留空自动取字幕降级 & /ops/voices/generate
	mwReq := buildOpsRenderMediaRequest("测试短片", "knowledge_blue_card", "/tmp/out.mp4", "video", vidPath, "", "replace", 10, 0, 0, nil)
	if intFromAny(mwReq["width"]) != 1080 || intFromAny(mwReq["height"]) != 1920 {
		t.Fatalf("短视频制作默认分辨率期望 1080x1920，实际 %vx%v", mwReq["width"], mwReq["height"])
	}
	vReqBody, _ := json.Marshal(map[string]any{
		"voice_id": "vc_auto", "subtitles": []map[string]any{{"index": 1, "start_sec": 0, "end_sec": 2, "text": "自动提取字幕配音"}},
	})
	vReq := httptest.NewRequest(http.MethodPost, "/ops/voices/generate", bytes.NewReader(vReqBody))
	vReq.Header.Set("Authorization", "Bearer "+tok)
	vReq.Header.Set("Content-Type", "application/json")
	vRec := httptest.NewRecorder()
	r.ServeHTTP(vRec, vReq)
	if vRec.Code != http.StatusOK || !strings.Contains(vRec.Body.String(), `"text_source":"subtitles"`) {
		t.Fatalf("POST /ops/voices/generate 字幕降级失败: %d %s", vRec.Code, vRec.Body.String())
	}
}

func TestWaveB_Talking19TemplatesAutoEnrichAndTranslateZH(t *testing.T) {
	var mwRenderBody map[string]any
	mwMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/internal/v1/templates":
			_ = json.NewEncoder(w).Encode(map[string]any{"templates": builtinMediaWorkerTemplates})
		case "/internal/v1/template/render":
			_ = json.NewDecoder(r.Body).Decode(&mwRenderBody)
			_ = json.NewEncoder(w).Encode(map[string]any{"output_path": mwRenderBody["output_path"], "render_engine": "opencv_vector"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer mwMock.Close()

	llmMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req srvor.ChatRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		sys, _ := req.Messages[0].Content.(string)
		reply := `{"title":"三分钟拆解产品力","eyebrow":"核心干货","stages":["01引入","02拆解","03总结"],"orbit_tags":["干货","实战","节奏","复盘"],"points":["要点1：极简零手填","要点2：双行高清字幕"]}`
		if strings.Contains(sys, "字幕译制") {
			reply = `[{"index":0,"text":"欢迎来到我们的工作室"},{"index":1,"text":"这是纯本地渲染管线"}]`
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "c_talk", "choices": []map[string]any{{"index": 0, "message": map[string]any{"role": "assistant", "content": reply}}},
		})
	}))
	defer llmMock.Close()

	deps, tok := buildTestDeps(t, mwMock.URL, llmMock.URL)
	r := chi.NewRouter()
	RegisterRoutes(r, deps)

	// 1. 验证 GET /clips/templates 返回 19 套官方原版体系 + 双画幅样片 + 过滤/单查/预览接口
	req := httptest.NewRequest(http.MethodGet, "/clips/templates?group=official", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /clips/templates?group=official 失败: %d", rec.Code)
	}
	var listResp struct {
		Data struct {
			Items []map[string]any `json:"items"`
			Total int              `json:"total"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &listResp)
	if listResp.Data.Total != 19 {
		t.Fatalf("官方口播模板期望 19 套，实际 %d", listResp.Data.Total)
	}
	for _, it := range listResp.Data.Items {
		if strFromAny(it["preview_vertical_url"]) == "" || strFromAny(it["preview_horizontal_url"]) == "" || strFromAny(it["cover_url"]) == "" {
			t.Fatalf("模板 %v 缺少双画幅样片或封面 URL", it["id"])
		}
	}
	reqPrev := httptest.NewRequest(http.MethodGet, "/clips/templates/translate-zh/preview?variant=a", nil)
	reqPrev.Header.Set("Authorization", "Bearer "+tok)
	recPrev := httptest.NewRecorder()
	r.ServeHTTP(recPrev, reqPrev)
	if recPrev.Code != http.StatusOK || !strings.Contains(recPrev.Body.String(), "英语口播 · 片段一") {
		t.Fatalf("translate-zh 样片预览标题异常: %d %s", recPrev.Code, recPrev.Body.String())
	}

	// 2. 验证多语言译中 + 零手填自动提炼 + 透传 palette/render_spec/renderer/pack/scene 给 media-worker
	enCues := []SubtitleCueItem{
		{Index: 1, StartSec: 0, EndSec: 2, Text: "Welcome to our studio"},
		{Index: 2, StartSec: 2, EndSec: 4, Text: "This is a local rendering pipeline"},
	}
	if !cuesNeedZHTranslation("en", enCues) || cuesNeedZHTranslation("zh", []SubtitleCueItem{{Text: "你好世界"}}) {
		t.Fatalf("cuesNeedZHTranslation 语言判断异常")
	}
	zhCues, okTrans := translateCuesToSimplifiedChinese(context.Background(), deps, "ws_test", "en", enCues)
	if !okTrans || zhCues[0].Text != "欢迎来到我们的工作室" {
		t.Fatalf("translateCuesToSimplifiedChinese 译中失败: ok=%v cues=%+v", okTrans, zhCues)
	}
	tplSpec := resolveTalkingTemplateSpec(context.Background(), deps, "podcast-wave")
	payloadReq := talkingRenderPayload{TemplateID: "podcast-wave", Subtitles: zhCues}
	enriched, warn := enrichTalkingElements(context.Background(), deps, "ws_test", "", tplSpec, &payloadReq, "talk.mp4")
	if !enriched || warn != "" || payloadReq.Title == "" || len(payloadReq.Stages) == 0 || len(payloadReq.Cards) == 0 {
		t.Fatalf("零手填自动提炼失败: enriched=%v title=%q stages=%v", enriched, payloadReq.Title, payloadReq.Stages)
	}
	cfg := buildMergedTalkingConfig(tplSpec, &payloadReq)
	_, rErr := deps.Media.RenderTalkingTemplate(context.Background(), media.TalkingRenderRequest{
		TemplateID: tplSpec.TemplateID, BasePreset: tplSpec.BasePreset, Renderer: tplSpec.Renderer,
		Pack: tplSpec.Pack, Scene: tplSpec.Scene, Palette: tplSpec.Palette, RenderSpec: tplSpec.RenderSpec,
		TranslateZH: true, SourceLang: "en", VideoPath: "/tmp/v.mp4", OutputPath: "/tmp/out.mp4", Config: cfg,
	})
	if rErr != nil || strFromAny(mwRenderBody["renderer"]) != "source-scene" || strFromAny(mwRenderBody["pack"]) != "podcast-wave" ||
		mwRenderBody["palette"] == nil || mwRenderBody["render_spec"] == nil {
		t.Fatalf("RenderTalkingTemplate 未完整透传引擎/动效包/调色板: err=%v body=%+v", rErr, mwRenderBody)
	}
}

func TestWaveB_WecomCallbackRejectsPlaintextBypassWhenEncrypted(t *testing.T) {
	deps, _ := buildTestDeps(t, "", "")
	r := chi.NewRouter()
	RegisterRoutes(r, deps)

	aesKey43 := "abcdefghijklmnopqrstuvwxyz0123456789ABCDEFG"
	cbToken := "opc_kf_strict_token"
	corpID := "ww_strict_corp"
	restoreCfg := setKFCallbackTestChannelForTest(&kfChannelConfig{
		WorkspaceID: "ws_strict_kf", CorpID: corpID, OpenKfID: "wkf_strict",
		CallbackToken: cbToken, EncodingAESKey: aesKey43, ContextWindow: 10,
	})
	defer restoreCfg()

	// 1. GET ?plaintext=1&echostr=bypass 必须 403
	getReq := httptest.NewRequest(http.MethodGet, "/wechat-agent/callback?plaintext=1&echostr=bypass", nil)
	getRec := httptest.NewRecorder()
	r.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusForbidden {
		t.Fatalf("已配置密钥时 GET ?plaintext=1 期望 403，实际 %d: %s", getRec.Code, getRec.Body.String())
	}

	// 2. POST 明文 JSON 与无 <Encrypt> 明文 XML 必须 403
	for _, body := range []string{
		`{"external_user_id":"attacker","content":"fake"}`,
		`<xml><ToUserName><![CDATA[ww]]></ToUserName><Event><![CDATA[kf_msg_or_event]]></Event><OpenKfId><![CDATA[wkf_strict]]></OpenKfId></xml>`,
	} {
		req := httptest.NewRequest(http.MethodPost, "/wechat-agent/callback", strings.NewReader(body))
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("已配置密钥时明文 POST 期望 403，实际 %d: %s", rec.Code, rec.Body.String())
		}
	}

	// 3. 合法签名 + AES 密文 GET 与 POST 均应 200 通过
	ts, nonce := "1735000123", "n987"
	encEcho, err := encryptWeChatAES(aesKey43, []byte("hello_echo_ok"), corpID)
	if err != nil {
		t.Fatal(err)
	}
	echoSig := computeWeChatSignature(cbToken, ts, nonce, encEcho)
	vReq := httptest.NewRequest(http.MethodGet, "/wechat-agent/callback?msg_signature="+echoSig+"&timestamp="+ts+"&nonce="+nonce+"&echostr="+url.QueryEscape(encEcho), nil)
	vRec := httptest.NewRecorder()
	r.ServeHTTP(vRec, vReq)
	if vRec.Code != http.StatusOK || vRec.Body.String() != "hello_echo_ok" {
		t.Fatalf("合法加密 GET 验证失败: %d %q", vRec.Code, vRec.Body.String())
	}

	innerXML := `<xml><ToUserName><![CDATA[` + corpID + `]]></ToUserName><Event><![CDATA[kf_msg_or_event]]></Event><Token><![CDATA[t1]]></Token><OpenKfId><![CDATA[wkf_strict]]></OpenKfId></xml>`
	encMsg, err := encryptWeChatAES(aesKey43, []byte(innerXML), corpID)
	if err != nil {
		t.Fatal(err)
	}
	msgSig := computeWeChatSignature(cbToken, ts, nonce, encMsg)
	outerXML := `<xml><Encrypt><![CDATA[` + encMsg + `]]></Encrypt></xml>`
	pReq := httptest.NewRequest(http.MethodPost, "/wechat-agent/callback?msg_signature="+msgSig+"&timestamp="+ts+"&nonce="+nonce, strings.NewReader(outerXML))
	pRec := httptest.NewRecorder()
	r.ServeHTTP(pRec, pReq)
	if pRec.Code != http.StatusOK || strings.TrimSpace(pRec.Body.String()) != "success" {
		t.Fatalf("合法加密 POST kf_msg_or_event 验证失败: %d %q", pRec.Code, pRec.Body.String())
	}
}
