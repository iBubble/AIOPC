package handlers_admin

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestAdminPromptCraftDegradationValidationAndRBAC(t *testing.T) {
	r, admTok, crtTok := resBuildTestRouter(t, "", nil)

	// 1. 普通创作者无权访问管理后台接口
	if forb := resDoReq(r, http.MethodGet, "/api/v1/admin/prompts/craft", crtTok, ""); forb.Code != http.StatusForbidden {
		t.Fatalf("creator 访问后台技法列表期望 403，实际 %d", forb.Code)
	}

	// 2. 管理员查询技法列表（无 DB 自动降级读取真实 JSON）
	listRec := resDoReq(r, http.MethodGet, "/api/v1/admin/prompts/craft?domain=emotion_arc&page=1&page_size=10", admTok, "")
	if listRec.Code != http.StatusOK {
		t.Fatalf("GET /admin/prompts/craft 期望 200，实际 %d: %s", listRec.Code, listRec.Body.String())
	}
	var listRes struct {
		Data struct {
			Items        []map[string]any `json:"items"`
			Total        int              `json:"total"`
			DomainCounts map[string]int   `json:"domain_counts"`
		} `json:"data"`
	}
	_ = json.Unmarshal(listRec.Body.Bytes(), &listRes)
	if listRes.Data.Total != 32 || len(listRes.Data.Items) != 10 || listRes.Data.DomainCounts["expression"] != 101 {
		t.Fatalf("后台技法列表统计异常: total=%d items=%d counts=%+v", listRes.Data.Total, len(listRes.Data.Items), listRes.Data.DomainCounts)
	}

	// 3. 参数校验（非法 domain / 空 title / 非法 batch action）
	if badDom := resDoReq(r, http.MethodPost, "/api/v1/admin/prompts/craft", admTok, `{"domain":"bad_domain","title":"x"}`); badDom.Code != http.StatusBadRequest {
		t.Fatalf("非法 domain 期望 400，实际 %d", badDom.Code)
	}
	if badTitle := resDoReq(r, http.MethodPost, "/api/v1/admin/prompts/craft", admTok, `{"domain":"emotion_arc","title":"  "}`); badTitle.Code != http.StatusBadRequest {
		t.Fatalf("空 title 期望 400，实际 %d", badTitle.Code)
	}
	if badBatch := resDoReq(r, http.MethodPost, "/api/v1/admin/prompts/craft/batch", admTok, `{"action":"bad","ids":["craft_arc_001"]}`); badBatch.Code != http.StatusBadRequest {
		t.Fatalf("非法 batch action 期望 400，实际 %d", badBatch.Code)
	}
	if emptyBatch := resDoReq(r, http.MethodPost, "/api/v1/admin/prompts/craft/batch", admTok, `{"action":"enable","ids":[]}`); emptyBatch.Code != http.StatusBadRequest {
		t.Fatalf("空 ids 批量操作期望 400，实际 %d", emptyBatch.Code)
	}

	// 4. 无 DB 时写操作返回 503 安全降级
	if noDB := resDoReq(r, http.MethodPost, "/api/v1/admin/prompts/craft", admTok, `{"domain":"emotion_arc","title":"测试新弧线"}`); noDB.Code != http.StatusServiceUnavailable {
		t.Fatalf("无 DB 新增期望 503，实际 %d", noDB.Code)
	}
}
