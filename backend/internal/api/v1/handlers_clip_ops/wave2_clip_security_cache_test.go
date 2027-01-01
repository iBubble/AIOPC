package handlers_clip_ops

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestWave13ZipBombWhitelistRemapAndFaceMeta(t *testing.T) {
	deps, _ := buildTestDeps(t, "", "")

	// 1. ZIP 炸弹条目数超限(>64)拦截
	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	for i := 0; i < 66; i++ {
		fw, _ := zw.Create(fmt.Sprintf("f_%02d.txt", i))
		_, _ = fw.Write([]byte("x"))
	}
	_ = zw.Close()
	if _, _, err := importDirectorPackZIP(context.Background(), deps, "ws_test", "usr_test", zipBuf.Bytes()); err == nil || !strings.Contains(err.Error(), "条目过多") {
		t.Fatalf("超过 64 条目应被 ZIP 炸弹校验拦截，实际 err=%v", err)
	}

	// 2. collectPackAssetIDs 覆盖 common_params 与 segments 内嵌芯片，且 remapPackAssetIDs 精确重映射 URL 与芯片而不误伤前缀子串
	pack := directorPackRecord{
		ID:        "dp_1",
		AssetRefs: []map[string]any{{"asset_id": "ast_old"}},
		CommonParams: map[string]any{
			"ref_image_asset_id": "ast_common",
			"prompt":             "引用 @[image:ast_old|主角] 与 @[image:ast_old_extra|保留]",
			"ref_url":            "/api/v1/assets/ast_old/raw",
		},
		Segments: []map[string]any{
			{
				"index":    0,
				"prompt":   "分镜使用 @[video:ast_seg|动作参考] 和 /api/v1/assets/ast_seg/raw",
				"audio_id": "ast_seg_extra",
			},
		},
	}
	seenIDs := map[string]bool{}
	collectPackAssetIDs(pack.AssetRefs, true, func(id string) { seenIDs[id] = true })
	collectPackAssetIDs(pack.CommonParams, false, func(id string) { seenIDs[id] = true })
	collectPackAssetIDs(pack.Segments, false, func(id string) { seenIDs[id] = true })
	for _, want := range []string{"ast_old", "ast_common", "ast_seg"} {
		if !seenIDs[want] {
			t.Fatalf("collectPackAssetIDs 漏采资产 ID %q: %+v", want, seenIDs)
		}
	}
	remapped := remapPackAssetIDs(pack, map[string]string{
		"ast_old":    "ast_new_old",
		"ast_common": "ast_new_common",
		"ast_seg":    "ast_new_seg",
	})
	cpPrompt, _ := remapped.CommonParams["prompt"].(string)
	cpURL, _ := remapped.CommonParams["ref_url"].(string)
	segPrompt, _ := remapped.Segments[0]["prompt"].(string)
	if !strings.Contains(cpPrompt, "@[image:ast_new_old|主角]") || !strings.Contains(cpPrompt, "@[image:ast_old_extra|保留]") {
		t.Fatalf("芯片重映射边界错误: %q", cpPrompt)
	}
	if cpURL != "/api/v1/assets/ast_new_old/raw" {
		t.Fatalf("URL 内嵌路径重映射错误: %q", cpURL)
	}
	if !strings.Contains(segPrompt, "ast_new_seg") {
		t.Fatalf("分段提示词重映射失败: %q", segPrompt)
	}

	// 3. readReplicaLocalImageFile 白名单严格拦截 /etc/passwd，放行安全根目录内文件
	if _, ok := readReplicaLocalImageFile(deps, "/etc/passwd"); ok {
		t.Fatal("安全白名单必须拒绝读取 /etc/passwd")
	}
	safeDir, _ := deps.Storage.SafePath("safe_chars")
	_ = os.MkdirAll(safeDir, 0o755)
	safeImg := filepath.Join(safeDir, "hero.png")
	_ = os.WriteFile(safeImg, []byte("PNGDATA"), 0o644)
	if fp, ok := readReplicaLocalImageFile(deps, safeImg); !ok || len(fp.Data) == 0 {
		t.Fatalf("安全根目录内参考图应允许读取: ok=%v", ok)
	}

	// 4. parseReplicaPromptMentions 同时识别 @角色 与 @音频 与 @动作，且 buildCandidateFaceTrackMetaPatches 按 clip_index 拆分合入对象
	parsedMentions := parseReplicaPromptMentions("让 @[character:chr_1|美妆主播] 配音 @[audio:aud_1|磁性旁白] 演示 @白模_挥手01")
	if len(parsedMentions.RoleIDs) != 1 || parsedMentions.RoleIDs[0] != "chr_1" || len(parsedMentions.AudioIDs) != 1 || parsedMentions.AudioIDs[0] != "aud_1" || len(parsedMentions.MotionIDs) != 1 {
		t.Fatalf("多角色/@音频 解析异常: %+v", parsedMentions)
	}
	patches := buildCandidateFaceTrackMetaPatches(
		[]renderCandidateSpec{
			{ID: "cand_1", StartSec: 0, EndSec: 5},
			{ID: "cand_2", StartSec: 5, EndSec: 12},
		},
		[]any{
			map[string]any{"clip_index": 0, "cx": 0.42},
			map[string]any{"clip_index": 1, "cx": 0.68},
		},
	)
	if patches["cand_1"]["cx"] != 0.42 || patches["cand_2"]["cx"] != 0.68 || intFromAny(patches["cand_1"]["clip_index"]) != 0 || intFromAny(patches["cand_2"]["clip_index"]) != 1 {
		t.Fatalf("face_track_meta 对象按 clip_index 拆分失败: %+v", patches)
	}
	if raw, err := json.Marshal(patches["cand_1"]); err != nil || !strings.HasPrefix(string(raw), "{") {
		t.Fatalf("合入结构必须保持 JSON 对象而非数组: %s", string(raw))
	}
}

func TestWave22ClipWindowProtect12RisksAndMMR(t *testing.T) {
	// 1. 90 句滑窗（重叠至 100 句）+ 拒绝虚构句号 enum
	cues := make([]SubtitleCueItem, 195)
	for i := range cues {
		s := float64(i) * 2.0
		cues[i] = SubtitleCueItem{Index: i + 1, StartSec: s, EndSec: s + 1.8, Text: fmt.Sprintf("第%d句口播内容陈述。", i+1)}
	}
	windows := buildSentenceWindows(buildIndexedSentences(cues))
	if len(windows) != 3 || len(windows[0]) != 100 || windows[1][0].ID != "S91" || windows[2][0].ID != "S181" {
		t.Fatalf("90 句滑窗切片异常: len=%d", len(windows))
	}
	allowed := map[string]clipIndexedSentence{"S1": windows[0][0], "S2": windows[0][1]}
	if _, _, ok := resolveCandidateWindowBounds(rawWindowCandidate{FirstID: "S1", LastID: "S999"}, windows[0], allowed); ok {
		t.Fatal("不在允许 enum 中的句号 S999 必须被拒绝")
	}

	// 2. 词边界保护 + 断章风险审计 + 2-gram MMR 多样性去重
	ps, pe := protectSpokenRange(1.4, 5.0, 0.8, 6.0, 10.0, []WordTimestamp{{Word: "核心技术", StartSec: 1.0, EndSec: 1.9}})
	if ps > 1.0 || pe != 5.0 {
		t.Fatalf("词边界保护未向左侧保完整单词: got=(%.3f, %.3f)", ps, pe)
	}
	riskCand := analyzedCandidate{
		StartSec: 10.0, EndSec: 25.0, SemanticScore: 0.9,
		Ranges: []CandidateRangeItem{
			{AssetID: "a1", StartSec: 10, EndSec: 14},
			{AssetID: "a2", StartSec: 18, EndSec: 25},
		},
	}
	allCues := []SubtitleCueItem{
		{Index: 1, StartSec: 6, EndSec: 9, Text: "这款到底值不值得买？"},
		{Index: 2, StartSec: 10, EndSec: 14, Text: "这个只要99元就能带回家"},
		{Index: 3, StartSec: 20, EndSec: 24, Text: "如果直接下单的话"},
		{Index: 4, StartSec: 25.2, EndSec: 28, Text: "但是仅限首单且不含运费"},
	}
	risks := auditCandidateContextRisks(&riskCand, allCues, 30.0)
	if len(risks) < 5 {
		t.Fatalf("应检出多项断章取义风险，实际=%+v", risks)
	}
	mmrOut := selectDiverseCandidatesMMR([]analyzedCandidate{
		{Title: "A1", StartSec: 0, EndSec: 10, SemanticScore: 0.92, SubtitleCues: []SubtitleCueItem{{Text: "今天分享效率提升十倍的核心方法技巧"}}, Ranges: []CandidateRangeItem{{AssetID: "a1"}}},
		{Title: "A1重复", StartSec: 20, EndSec: 30, SemanticScore: 0.91, SubtitleCues: []SubtitleCueItem{{Text: "今天分享效率提升十倍的核心方法技巧！"}}, Ranges: []CandidateRangeItem{{AssetID: "a1"}}},
		{Title: "B1异源", StartSec: 0, EndSec: 10, SemanticScore: 0.85, SubtitleCues: []SubtitleCueItem{{Text: "多模态视频剪辑实战工作流拆解"}}, Ranges: []CandidateRangeItem{{AssetID: "b1"}}},
	}, "效率", nil, 2)
	if len(mmrOut) != 2 || mmrOut[1].Title != "B1异源" {
		t.Fatalf("MMR 应过滤高重复文本并优先选入异源片段: %+v", mmrOut)
	}
}

func TestWave22RenderSnapshotCleanMasterAndTranslateZH(t *testing.T) {
	var subLangGot string
	var concatCalls, templateCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "/v1/subtitles/extract"):
			_ = r.ParseMultipartForm(1 << 20)
			subLangGot = r.FormValue("langs")
			_ = json.NewEncoder(w).Encode(map[string]any{"language": "ja", "segments": []map[string]any{{"start": 0, "end": 2, "text": "テスト"}}})
		case strings.Contains(r.URL.Path, "/internal/v1/video/concat"):
			concatCalls.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
		case strings.Contains(r.URL.Path, "/internal/v1/templates/render"):
			templateCalls.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
		}
	}))
	defer srv.Close()

	deps, _ := buildTestDeps(t, srv.URL, "")
	deps.Config.SRVOR.SubtitleURL = srv.URL

	// 1. mergeReqFromTalkingSnapshot 补全 10+ 字段
	var dst talkingRenderPayload
	mergeReqFromTalkingSnapshot(&dst, &talkingTaskSnapshot{
		Params: map[string]any{
			"source_kind": "talking", "source_lang": "ja", "translate_zh": true, "fps": 60,
			"duration_sec": 18.5, "enable_rmbg": true, "stages": []string{"开场"}, "orbit_tags": []string{"AI"},
			"points": []string{"重点1"}, "cards": []map[string]any{{"title": "卡片"}},
			"palette": map[string]any{"accent": "#38BDF8"}, "render_spec": map[string]any{"ver": 2},
			"config": map[string]any{"quality": "high"},
		},
	})
	if dst.FPS != 60 || dst.SourceLang != "ja" || dst.TranslateZH == nil || !*dst.TranslateZH || len(dst.Stages) != 1 || len(dst.Cards) != 1 || dst.Palette["accent"] != "#38BDF8" {
		t.Fatalf("mergeReqFromTalkingSnapshot 字段补全缺失: %+v", dst)
	}

	// 2. 多语种 translate-zh 直传 langs 且 clean_master 走纯 FFmpeg ConcatVideo
	tmpAudio := filepath.Join(t.TempDir(), "voice.wav")
	_ = os.WriteFile(tmpAudio, []byte("RIFF0000"), 0o644)
	if res, err := extractTalkingSubtitlesMultiLang(context.Background(), deps, tmpAudio, normalizeTalkingASRLangs("ja", true), "日语音"); err != nil || subLangGot != "ja" || res["language"] != "ja" {
		t.Fatalf("translate-zh 多语种参数被截断: langs=%q err=%v", subLangGot, err)
	}
	cleanOut := filepath.Join(t.TempDir(), "clean.mp4")
	if !cleanMasterFFmpegExport(context.Background(), deps, cleanOut, tmpAudio, "", tmpAudio, 1080, 1920, 30, 10) || concatCalls.Load() != 1 || templateCalls.Load() != 0 {
		t.Fatalf("clean_master 应调用纯 FFmpeg concat 而非 Python 模板渲染: concat=%d tpl=%d", concatCalls.Load(), templateCalls.Load())
	}
}

func TestWave23And32CachesBoundedMapsAndTemplates(t *testing.T) {
	// 1. mtime 缓存命中与失效刷新
	p := filepath.Join(t.TempDir(), "cat.json")
	_ = os.WriteFile(p, []byte(`{"v":1}`), 0o644)
	type doc struct {
		V int `json:"v"`
	}
	parse := func(raw []byte) (doc, bool) {
		var d doc
		return d, json.Unmarshal(raw, &d) == nil
	}
	d1, ok := loadCachedCatalog(p, parse)
	if !ok || d1.V != 1 {
		t.Fatalf("首次读取缓存失败")
	}
	_ = os.WriteFile(p, []byte(`{"v":2}`), 0o644)
	_ = os.Chtimes(p, time.Now().Add(3*time.Second), time.Now().Add(3*time.Second))
	if d2, _ := loadCachedCatalog(p, parse); d2.V != 2 {
		t.Fatalf("mtime 更新后应刷新目录缓存，实际=%+v", d2)
	}

	// 2. 内存兜底表硬容量淘汰
	douyinOAuthMu.Lock()
	douyinOAuthSessions = map[string]*douyinOAuthSession{}
	now := time.Now()
	for i := 0; i < 520; i++ {
		id := fmt.Sprintf("sess_%d", i)
		douyinOAuthSessions[id] = &douyinOAuthSession{ID: id, Status: "pending", CreatedAt: now.Add(time.Duration(i) * time.Millisecond)}
	}
	cleanupOAuthSessionsLocked(now)
	kept := len(douyinOAuthSessions)
	douyinOAuthSessions = map[string]*douyinOAuthSession{}
	douyinOAuthMu.Unlock()
	if kept > 500 {
		t.Fatalf("pending 洪泛未执行硬上限淘汰: kept=%d", kept)
	}

	wecomMemTokenMu.Lock()
	wecomMemTokens = map[string]wecomTokenEntry{}
	for i := 0; i < 530; i++ {
		setWecomMemTokenLocked(fmt.Sprintf("k_%d", i), wecomTokenEntry{Token: "tok", ExpiresAt: now.Add(time.Hour)})
	}
	tokKept := len(wecomMemTokens)
	wecomMemTokens = map[string]wecomTokenEntry{}
	wecomMemTokenMu.Unlock()
	if tokKept > wecomMemTokenMaxEntries {
		t.Fatalf("wecomMemTokens 超出容量上限 %d: actual=%d", wecomMemTokenMaxEntries, tokKept)
	}

	// 3. 19 套模板文案去同质化且 100% 保留原有 id 与 aliases
	if len(originalTemplateDefs) != 19 {
		t.Fatalf("应保留全部 19 套核心模板，实际=%d", len(originalTemplateDefs))
	}
	seenIDs := map[string]bool{}
	for _, tpl := range originalTemplateDefs {
		seenIDs[tpl.ID] = true
		if len(tpl.Aliases) == 0 {
			t.Fatalf("模板 %s 必须保留 aliases 数组", tpl.ID)
		}
		for _, ban := range []string{"阿杜", "iOS", "Liquid Glass React", "Remotion", "Motion Canvas", "ManimGL"} {
			if strings.Contains(tpl.Name, ban) || strings.Contains(tpl.Description, ban) {
				t.Fatalf("模板 %s 残留去同质化禁用词 %q: name=%q desc=%q", tpl.ID, ban, tpl.Name, tpl.Description)
			}
		}
	}
	for _, reqID := range []string{"glass-orbit-presenter", "stage-performance", "liquid-prism", "podcast-wave", "presenter-numbers", "translate-zh"} {
		if !seenIDs[reqID] {
			t.Fatalf("核心兼容模板 ID 丢失: %q", reqID)
		}
	}
}
