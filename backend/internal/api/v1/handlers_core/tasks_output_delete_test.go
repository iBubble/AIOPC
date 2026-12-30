package handlers_core

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPruneTaskOutputAssetBatchCases(t *testing.T) {
	payload := map[string]any{
		"output_url": "/api/v1/assets/ast_1/download?inline=1",
		"assets": []any{
			map[string]any{"id": "ast_1", "url": "/api/v1/assets/ast_1/download?inline=1"},
			map[string]any{"id": "ast_2", "url": "/api/v1/assets/ast_2/download?inline=1"},
			map[string]any{"id": "ast_3", "url": "/api/v1/assets/ast_3/download?inline=1"},
		},
	}

	// 1. 删除中间第 2 张：剩余 2 张，output_asset_id 保持第 1 张且原 payload 不受影响
	nextP, nextOut, remID, remCnt, ok := pruneTaskOutputAsset(payload, "ast_1", "ast_2", 1)
	if !ok || remCnt != 2 || remID != "ast_2" || nextOut != "ast_1" {
		t.Fatalf("删除中间项结果异常: ok=%v remCnt=%d remID=%q nextOut=%q", ok, remCnt, remID, nextOut)
	}
	if orig := payload["assets"].([]any); len(orig) != 3 {
		t.Fatalf("原 payload 不应被原地修改: len=%d", len(orig))
	}

	// 2. 删除第 1 张：output_asset_id 与 output_url 均推进到 ast_3
	nextP2, nextOut2, remID2, remCnt2, ok2 := pruneTaskOutputAsset(nextP, nextOut, "ast_1", 0)
	if !ok2 || remCnt2 != 1 || remID2 != "ast_1" || nextOut2 != "ast_3" {
		t.Fatalf("删除首张结果异常: ok=%v remCnt=%d remID=%q nextOut=%q", ok2, remCnt2, remID2, nextOut2)
	}
	if gotURL := nextP2["output_url"]; gotURL != "/api/v1/assets/ast_3/download?inline=1" {
		t.Fatalf("output_url 未推进至 ast_3: got=%v", gotURL)
	}

	// 3. 删除最后 1 张：remainingCount 应为 0
	_, nextOut3, remID3, remCnt3, ok3 := pruneTaskOutputAsset(nextP2, nextOut2, "ast_3", 0)
	if !ok3 || remCnt3 != 0 || remID3 != "ast_3" || nextOut3 != "" {
		t.Fatalf("删除末张结果异常: ok=%v remCnt=%d remID=%q nextOut=%q", ok3, remCnt3, remID3, nextOut3)
	}
}

func TestPruneTaskOutputAssetGuardAndCompat(t *testing.T) {
	// 1. 不存在的 asset_id 且列表含 ID 时，禁止按 asset_index 回退误删
	payload := map[string]any{
		"assets": []any{
			map[string]any{"id": "ast_10"},
			map[string]any{"id": "ast_20"},
		},
	}
	_, _, _, remCnt, ok := pruneTaskOutputAsset(payload, "ast_10", "ast_999", 0)
	if ok || remCnt != 2 {
		t.Fatalf("不存在的 asset_id 不应回退索引误删: ok=%v remCnt=%d", ok, remCnt)
	}

	// 2. 纯 URL 数组（images）按 asset_index 精准删除，且能识别下载链接中的资产 ID
	imgPayload := map[string]any{
		"images": []any{
			"/api/v1/assets/ast_a/download?inline=1",
			"https://cdn.example.com/raw-2.png",
		},
		"output_url": "/api/v1/assets/ast_a/download?inline=1",
	}
	nextImg, nextOut, remID, remCnt, ok := pruneTaskOutputAsset(imgPayload, "ast_a", "", 0)
	if !ok || remCnt != 1 || remID != "ast_a" || nextOut != "" {
		t.Fatalf("images 纯 URL 裁剪异常: ok=%v remCnt=%d remID=%q nextOut=%q", ok, remCnt, remID, nextOut)
	}
	if nextImg["output_url"] != "https://cdn.example.com/raw-2.png" {
		t.Fatalf("纯 URL output_url 未更新: got=%v", nextImg["output_url"])
	}

	// 3. 历史单图任务无 assets/images 数组
	legacy := map[string]any{"output_url": "/api/v1/assets/ast_single/download?inline=1"}
	_, _, remLegacy, remLegacyCnt, okLegacy := pruneTaskOutputAsset(legacy, "ast_single", "ast_single", 0)
	if !okLegacy || remLegacyCnt != 0 || remLegacy != "ast_single" {
		t.Fatalf("单图历史任务删除异常: ok=%v remCnt=%d remID=%q", okLegacy, remLegacyCnt, remLegacy)
	}
}

func TestHandleTaskDeleteAssetIndexValidation(t *testing.T) {
	r, _, sm := newTestRouter(t, "")
	tok := issueTestToken(t, sm, "usr_a", "ws_a", "creator")

	for _, rawIdx := range []string{"abc", "-1"} {
		req := httptest.NewRequest(http.MethodDelete, "/api/v1/tasks/tsk_1?asset_index="+rawIdx, nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("非法 asset_index=%s 期望 400，实际 %d: %s", rawIdx, rec.Code, rec.Body.String())
		}
	}

	reqValid := httptest.NewRequest(http.MethodDelete, "/api/v1/tasks/tsk_1?asset_id=ast_1&asset_index=0", nil)
	reqValid.Header.Set("Authorization", "Bearer "+tok)
	recValid := httptest.NewRecorder()
	r.ServeHTTP(recValid, reqValid)
	if recValid.Code != http.StatusServiceUnavailable {
		t.Fatalf("合法参数无 DB 模式期望 503，实际 %d: %s", recValid.Code, recValid.Body.String())
	}
}
