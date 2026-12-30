package handlers_visual

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestEcommerceProjectsBatchDeleteIsolation(t *testing.T) {
	env := newVisualTestEnv(t)
	defer env.closeFn()

	tokOther, _, _, err := env.deps.Sessions.IssueToken("usr_other", "ws_other", "other", "creator", 1)
	if err != nil {
		t.Fatalf("签发跨租户测试令牌失败: %v", err)
	}

	memEcomStore.Lock()
	memEcomStore.items["ecp_batch_1"] = &ecommerceProjectView{ID: "ecp_batch_1", WorkspaceID: "ws_test", ProductName: "商品一", CreatedAt: time.Now()}
	memEcomStore.items["ecp_batch_2"] = &ecommerceProjectView{ID: "ecp_batch_2", WorkspaceID: "ws_test", ProductName: "商品二", CreatedAt: time.Now()}
	memEcomStore.items["ecp_other_1"] = &ecommerceProjectView{ID: "ecp_other_1", WorkspaceID: "ws_other", ProductName: "他人商品", CreatedAt: time.Now()}
	memEcomStore.Unlock()
	defer func() {
		memEcomStore.Lock()
		delete(memEcomStore.items, "ecp_batch_1")
		delete(memEcomStore.items, "ecp_batch_2")
		delete(memEcomStore.items, "ecp_other_1")
		memEcomStore.Unlock()
	}()

	// 1. 跨租户尝试批量删除他人项目应被严格隔离
	reqOther := httptest.NewRequest(http.MethodPost, "/api/v1/ecommerce/projects/batch-delete",
		strings.NewReader(`{"project_ids":["ecp_batch_1","ecp_batch_2"]}`))
	reqOther.Header.Set("Authorization", "Bearer "+tokOther)
	reqOther.Header.Set("Content-Type", "application/json")
	recOther := httptest.NewRecorder()
	env.router.ServeHTTP(recOther, reqOther)
	if recOther.Code != http.StatusOK {
		t.Fatalf("跨租户请求期望 200（0 命中），实际 %d: %s", recOther.Code, recOther.Body.String())
	}
	var otherEnv struct {
		Data struct {
			DeletedCount int      `json:"deleted_count"`
			NotFoundIDs  []string `json:"not_found_ids"`
		} `json:"data"`
	}
	_ = json.Unmarshal(recOther.Body.Bytes(), &otherEnv)
	if otherEnv.Data.DeletedCount != 0 || len(otherEnv.Data.NotFoundIDs) != 2 {
		t.Fatalf("跨租户不应删除任何项目: %+v", otherEnv.Data)
	}

	// 2. 本租户批量删除自己的项目 + 混合不存在与他人的 ID
	recOK, envOK := env.doJSON(t, http.MethodPost, "/api/v1/ecommerce/projects/batch-delete", map[string]any{
		"project_ids": []string{"ecp_batch_1", "ecp_batch_2", "ecp_other_1", "ecp_missing", "ecp_batch_1"},
	})
	if recOK.Code != http.StatusOK {
		t.Fatalf("批量删除电商项目期望 200，实际 %d: %s", recOK.Code, recOK.Body.String())
	}
	dataMap, _ := envOK.Data.(map[string]any)
	if int(dataMap["deleted_count"].(float64)) != 2 {
		t.Fatalf("期望 deleted_count=2，实际 %v", dataMap)
	}
	memEcomStore.RLock()
	_, stillOther := memEcomStore.items["ecp_other_1"]
	_, stillDeleted := memEcomStore.items["ecp_batch_1"]
	memEcomStore.RUnlock()
	if !stillOther || stillDeleted {
		t.Fatalf("隔离或删除状态异常: stillOther=%v stillDeleted=%v", stillOther, stillDeleted)
	}

	// 3. 空数组与超 200 项返回 400
	recEmpty, _ := env.doJSON(t, http.MethodPost, "/api/v1/ecommerce/projects/batch-delete", map[string]any{"project_ids": []string{}})
	if recEmpty.Code != http.StatusBadRequest {
		t.Fatalf("空项目列表期望 400，实际 %d", recEmpty.Code)
	}
	over := make([]string, 201)
	for i := range over {
		over[i] = fmt.Sprintf("ecp_%d", i)
	}
	recOver, _ := env.doJSON(t, http.MethodPost, "/api/v1/ecommerce/projects/batch-delete", map[string]any{"project_ids": over})
	if recOver.Code != http.StatusBadRequest {
		t.Fatalf("超 200 项期望 400，实际 %d", recOver.Code)
	}
}
