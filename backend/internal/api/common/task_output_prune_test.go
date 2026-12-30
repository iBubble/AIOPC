package common

import "testing"

func TestPruneTaskOutputAssetPublicHelper(t *testing.T) {
	payload := map[string]any{
		"output_url": "/api/v1/assets/ast_1/download?inline=1",
		"assets": []any{
			map[string]any{"id": "ast_1", "url": "/api/v1/assets/ast_1/download?inline=1"},
			map[string]any{"id": "ast_2", "url": "/api/v1/assets/ast_2/download?inline=1"},
			map[string]any{"id": "ast_3", "url": "/api/v1/assets/ast_3/download?inline=1"},
		},
	}

	nextP, nextOut, remID, remCnt, ok := PruneTaskOutputAsset(payload, "ast_1", "ast_1", -1)
	if !ok || remCnt != 2 || remID != "ast_1" || nextOut != "ast_2" {
		t.Fatalf("删除第 1 张推进失败: ok=%v remCnt=%d remID=%q nextOut=%q", ok, remCnt, remID, nextOut)
	}
	if nextP["output_url"] != "/api/v1/assets/ast_2/download?inline=1" {
		t.Fatalf("output_url 未推进至 ast_2: %v", nextP["output_url"])
	}

	_, _, _, remCntMiss, okMiss := PruneTaskOutputAsset(nextP, nextOut, "ast_missing", 0)
	if okMiss || remCntMiss != 2 {
		t.Fatalf("未匹配目标 ID 时不允许按索引误删: ok=%v remCnt=%d", okMiss, remCntMiss)
	}

	nextP2, nextOut2, remID2, remCnt2, ok2 := PruneTaskOutputAsset(nextP, nextOut, "ast_3", -1)
	if !ok2 || remCnt2 != 1 || remID2 != "ast_3" || nextOut2 != "ast_2" {
		t.Fatalf("删除末项失败: ok=%v remCnt=%d remID=%q nextOut=%q", ok2, remCnt2, remID2, nextOut2)
	}

	_, nextOut3, remID3, remCnt3, ok3 := PruneTaskOutputAsset(nextP2, nextOut2, "ast_2", -1)
	if !ok3 || remCnt3 != 0 || remID3 != "ast_2" || nextOut3 != "" {
		t.Fatalf("删至最后 1 张失败: ok=%v remCnt=%d remID=%q nextOut=%q", ok3, remCnt3, remID3, nextOut3)
	}
}

func TestPruneEcommerceProjectSlots(t *testing.T) {
	slots := []map[string]any{
		{"index": 1, "status": "completed", "asset_id": "ast_e1", "asset_url": "/api/v1/assets/ast_e1/download?inline=1"},
		{"index": 2, "status": "completed", "asset_url": "/api/v1/assets/ast_e2/download?inline=1"},
		{"index": 3, "status": "failed", "error": "timeout"},
	}

	// 无关 ID 不改动
	_, remUnchanged, changedNo := PruneEcommerceProjectSlots(slots, "ast_other")
	if changedNo || remUnchanged != 2 {
		t.Fatalf("无关 ID 不应变更槽位: changed=%v rem=%d", changedNo, remUnchanged)
	}

	// 删除第 1 槽保留第 2 槽
	next1, rem1, changed1 := PruneEcommerceProjectSlots(slots, "ast_e1")
	if !changed1 || rem1 != 1 || len(next1) != 2 {
		t.Fatalf("删第 1 槽异常: changed=%v rem=%d len=%d", changed1, rem1, len(next1))
	}

	// 按 asset_url 匹配删除第 2 槽，仅剩失败空槽，remainingActive 应为 0
	next2, rem2, changed2 := PruneEcommerceProjectSlots(next1, "ast_e2")
	if !changed2 || rem2 != 0 || len(next2) != 1 {
		t.Fatalf("删末张有效槽异常: changed=%v rem=%d len=%d", changed2, rem2, len(next2))
	}
}
