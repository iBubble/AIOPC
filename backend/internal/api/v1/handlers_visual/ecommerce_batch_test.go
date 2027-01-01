package handlers_visual

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/srvor"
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

func TestEcommerceTimingFieldsInListAndSlots(t *testing.T) {
	env := newVisualTestEnv(t)
	defer env.closeFn()

	masterBytes := makeTestPNGBytes(t, 64, 64)
	masterPart := srvor.FilePart{Filename: "master.png", Data: masterBytes}
	proj := &ecommerceProjectView{
		ID:               "ecp_timing_01",
		WorkspaceID:      "ws_test",
		ProductName:      "计时测试商品",
		PlatformTemplate: "taobao",
		DeliveryTier:     "v3_lite",
		Status:           queue.StatusQueued,
		Slots: []ecommerceSlot{
			{
				Index: 1, SlotKey: "main_1", Category: "main", Title: "正面视角",
				DeliveryAspect: "1:1", DeliveryFormat: "1024x1024", Size: "1024x1024",
				Prompt: "product hero shot", Status: queue.StatusQueued,
			},
		},
		CreatedAt: time.Now(),
	}
	if err := saveEcommerceProject(context.Background(), env.deps, "usr_test", proj, true); err != nil {
		t.Fatalf("初始化测试电商项目失败: %v", err)
	}
	defer func() {
		memEcomStore.Lock()
		delete(memEcomStore.items, "ecp_timing_01")
		memEcomStore.Unlock()
	}()

	if err := executeEcommerceSlotBatch(context.Background(), env.deps, "ws_test", "usr_test", "tsk_ecp_t1", proj, masterPart, []int{0}); err != nil {
		t.Fatalf("executeEcommerceSlotBatch 执行失败: %v", err)
	}

	recList, envList := env.doJSON(t, http.MethodGet, "/api/v1/ecommerce/projects", nil)
	if recList.Code != http.StatusOK {
		t.Fatalf("查询电商列表期望 200，实际 %d: %s", recList.Code, recList.Body.String())
	}
	pageBytes, _ := json.Marshal(envList.Data)
	var page struct {
		Items []struct {
			ID                   string     `json:"id"`
			StartedAt            *time.Time `json:"started_at"`
			FinishedAt           *time.Time `json:"finished_at"`
			ActiveDurationMs     int64      `json:"active_duration_ms"`
			GenerationDurationMs int64      `json:"generation_duration_ms"`
			Slots                []struct {
				SlotKey              string     `json:"slot_key"`
				Status               string     `json:"status"`
				StartedAt            *time.Time `json:"started_at"`
				FinishedAt           *time.Time `json:"finished_at"`
				GenerationDurationMs int64      `json:"generation_duration_ms"`
			} `json:"slots"`
		} `json:"items"`
	}
	if err := json.Unmarshal(pageBytes, &page); err != nil {
		t.Fatalf("反序列化列表失败: %v", err)
	}
	var found bool
	for _, it := range page.Items {
		if it.ID != "ecp_timing_01" {
			continue
		}
		found = true
		if it.StartedAt == nil || it.FinishedAt == nil || it.ActiveDurationMs <= 0 || it.GenerationDurationMs <= 0 {
			t.Fatalf("项目计时字段缺失: %+v", it)
		}
		if len(it.Slots) != 1 || it.Slots[0].Status != queue.StatusCompleted ||
			it.Slots[0].StartedAt == nil || it.Slots[0].FinishedAt == nil || it.Slots[0].GenerationDurationMs <= 0 {
			t.Fatalf("槽位计时字段缺失: %+v", it.Slots)
		}
	}
	if !found {
		t.Fatalf("列表未返回目标电商项目 ecp_timing_01")
	}
}
