package handlers_clip_ops

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
)

func TestSRTBlueOverlayMentionsAndHistoryFormatters(t *testing.T) {
	// 1. SRT 解析与反向格式化
	rawSRT := "1\n00:00:01,250 --> 00:00:04,500\n第一句高光台词\n\n2\n00:00:05,000 --> 00:00:09,100\n第二句收尾总结\n"
	cues := parseSRT(rawSRT)
	if len(cues) != 2 || cues[0].StartSec != 1.25 || cues[1].Text != "第二句收尾总结" {
		t.Fatalf("SRT 解析异常: %+v", cues)
	}
	rebuilt := buildSRT(cues)
	if !strings.Contains(rebuilt, "00:00:01,250 --> 00:00:04,500") || !strings.Contains(rebuilt, "第二句收尾总结") {
		t.Fatalf("SRT 生成异常: %s", rebuilt)
	}

	// 2. 蓝色人物分割叠加预览图 PNG 像素验证
	orig := image.NewNRGBA(image.Rect(0, 0, 10, 10))
	fg := image.NewNRGBA(image.Rect(0, 0, 10, 10))
	for y := 0; y < 10; y++ {
		for x := 0; x < 10; x++ {
			orig.SetNRGBA(x, y, color.NRGBA{R: 100, G: 100, B: 100, A: 255})
			if x >= 3 && x <= 6 && y >= 3 && y <= 6 {
				fg.SetNRGBA(x, y, color.NRGBA{R: 200, G: 200, B: 200, A: 255})
			}
		}
	}
	var origBuf, fgBuf bytes.Buffer
	_ = png.Encode(&origBuf, orig)
	_ = png.Encode(&fgBuf, fg)
	outPNG, err := composeBlueMaskOverlay(origBuf.Bytes(), fgBuf.Bytes())
	if err != nil {
		t.Fatalf("生成蓝色人物分割叠加图失败: %v", err)
	}
	decoded, err := png.Decode(bytes.NewReader(outPNG))
	if err != nil {
		t.Fatalf("解码叠加预览图失败: %v", err)
	}
	rFg, _, bFg, _ := decoded.At(5, 5).RGBA()
	rBg, _, bBg, _ := decoded.At(0, 0).RGBA()
	if bFg <= rFg || bBg != rBg {
		t.Fatalf("蓝色人物分割叠加像素不符合预期: fg=(r=%d,b=%d) bg=(r=%d,b=%d)", rFg>>8, bFg>>8, rBg>>8, bBg>>8)
	}

	// 3. @角色 与 @白模 解析
	roles, motions := parseReplicaMentions("使用 @美妆主播 复刻 @白模_挥手01 动作并保留原服装")
	if len(roles) != 1 || roles[0] != "美妆主播" || len(motions) != 1 || motions[0] != "白模_挥手01" {
		t.Fatalf("@引用解析异常: roles=%v motions=%v", roles, motions)
	}

	// 4. 历史项目 Markdown 与 JSONL 导出格式核验
	sample := []historyReportRow{{
		ID: "rep_01", ReportType: "drama_decompose", Title: "逆袭短剧第一集",
		DurationSec: 45.5, Resolution: "1080x1920", Summary: "强反转三幕短剧",
		Payload: map[string]any{"shots": 5}, CreatedAt: time.Now(),
	}}
	md := formatHistoryMarkdown(sample)
	jsonl := formatHistoryJSONL(sample)
	if !strings.Contains(md, "逆袭短剧第一集") || !strings.Contains(jsonl, `"drama_decompose"`) {
		t.Fatalf("历史报告导出格式异常")
	}
}

func TestLLMDrivenHighlightDramaAndKFDebugRoutes(t *testing.T) {
	llmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]any
		_ = json.NewDecoder(r.Body).Decode(&req)
		rawReq, _ := json.Marshal(req)
		reply := "模型直连正常响应"
		if strings.Contains(string(rawReq), "高光切片") {
			reply = "```json\n[{\"title\":\"核心反转高光\",\"start_sec\":1.0,\"end_sec\":12.0,\"semantic_score\":0.93,\"risk_flags\":[]}]\n```"
		} else if strings.Contains(string(rawReq), "短剧总导演") {
			reply = `{"summary":"高能反转短剧拆解","director_thinking":{"core_conflict":"身份揭晓","golden_hook":"开场冲突"},"character_bible":[{"name":"女主","front_view_prompt":"正面视图","side_view_prompt":"侧面视图","back_view_prompt":"背面视图"}],"storyboard":[{"shot_no":1,"time_range":"00:00-00:10","duration_sec":10,"h3_prompt":"cinematic push in"}]}`
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "cmpl_test", "model": "qwen3.8-27b",
			"choices": []map[string]any{{"index": 0, "message": map[string]any{"role": "assistant", "content": reply}, "finish_reason": "stop"}},
		})
	}))
	defer llmSrv.Close()

	deps, tok := buildTestDeps(t, "", llmSrv.URL)
	cands := analyzeHighlightCandidates(context.Background(), deps, "ws_test", "single_replay_slice", "full_qa", "AI", 15, 2, []SubtitleCueItem{
		{Index: 1, StartSec: 1.0, EndSec: 6.0, Text: "为什么现在要做 AI 视频"},
		{Index: 2, StartSec: 6.5, EndSec: 12.0, Text: "因为效率提升了十倍"},
	})
	if len(cands) != 1 || cands[0].Title != "核心反转高光" || cands[0].StartFrame != 30 || cands[0].EndFrame != 360 {
		t.Fatalf("LLM 高光候选解析失败: %+v", cands)
	}

	drama := runDramaDirectorLLM(context.Background(), deps, "ws_test", "豪门反转", "", 30, 10, "", map[string]any{"asr": "台词"})
	if drama.Summary != "高能反转短剧拆解" || len(drama.CharacterBible) != 1 || len(drama.Storyboard) != 1 {
		t.Fatalf("短剧拆解 JSON 解析失败: %+v", drama)
	}

	r := chi.NewRouter()
	RegisterRoutes(r, deps)

	// 无 JWT 访问受保护接口必须返回 401
	recNoAuth := httptest.NewRecorder()
	r.ServeHTTP(recNoAuth, httptest.NewRequest(http.MethodPost, "/kf/debug/chat", strings.NewReader(`{"message":"hi"}`)))
	if recNoAuth.Code != http.StatusUnauthorized {
		t.Fatalf("未鉴权期望 401，实际 %d", recNoAuth.Code)
	}

	// 携带 JWT 测试 /kf/debug/chat 与 /kf/debug/simulate
	reqChat := httptest.NewRequest(http.MethodPost, "/kf/debug/chat", strings.NewReader(`{"message":"测试直连"}`))
	reqChat.Header.Set("Authorization", "Bearer "+tok)
	recChat := httptest.NewRecorder()
	r.ServeHTTP(recChat, reqChat)
	if recChat.Code != http.StatusOK || !strings.Contains(recChat.Body.String(), "模型直连正常响应") {
		t.Fatalf("/kf/debug/chat 响应异常: %d %s", recChat.Code, recChat.Body.String())
	}

	reqSim := httptest.NewRequest(http.MethodPost, "/kf/debug/simulate", strings.NewReader(`{"message":"请问怎么购买？"}`))
	reqSim.Header.Set("Authorization", "Bearer "+tok)
	recSim := httptest.NewRecorder()
	r.ServeHTTP(recSim, reqSim)
	if recSim.Code != http.StatusOK || !strings.Contains(recSim.Body.String(), `"source":"ai"`) {
		t.Fatalf("/kf/debug/simulate 响应异常: %d %s", recSim.Code, recSim.Body.String())
	}
}

func TestTalkingRenderSubtitlesNonNullAndPointsToCards(t *testing.T) {
	// 1. nil subtitles 必须序列化为 [] 而非 null，杜绝 media-worker HTTP 422
	subs := sanitizeSubtitleCues(nil)
	raw, err := json.Marshal(map[string]any{"subtitles": subs})
	if err != nil || string(raw) != `{"subtitles":[]}` {
		t.Fatalf("空字幕序列化必须为 []，实际: %s err=%v", string(raw), err)
	}

	// 2. 前端 points 文本列表自动转为合规左右浮卡
	cards := buildFloatingCardsFromPoints([]string{
		"核心痛点：手工加花字耗时",
		"方案：数据驱动动效引擎",
		"纯文本要点无冒号",
	})
	if len(cards) != 3 || cards[0]["side"] != "left" || cards[1]["side"] != "right" || cards[0]["title"] != "核心痛点" {
		t.Fatalf("points 转换浮卡异常: %+v", cards)
	}
}
