package handlers_core

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNormalizeBatchIDs(t *testing.T) {
	if _, msg := normalizeBatchIDs([]string{" ", ""}, 200); msg == "" {
		t.Fatal("空数组应返回校验错误")
	}
	got, msg := normalizeBatchIDs([]string{"ast_1", " ast_2 ", "ast_1", ""}, 200)
	if msg != "" || len(got) != 2 || got[0] != "ast_1" || got[1] != "ast_2" {
		t.Fatalf("去重结果不符合预期: got=%v msg=%q", got, msg)
	}
	over := make([]string, 201)
	for i := range over {
		over[i] = fmt.Sprintf("ast_%d", i)
	}
	if _, msg := normalizeBatchIDs(over, 200); msg == "" {
		t.Fatal("超过 200 项应拒绝")
	}
}

func TestAssetsBatchDeleteGuardAndValidation(t *testing.T) {
	r, _, sm := newTestRouter(t, "")
	tok := issueTestToken(t, sm, "usr_a", "ws_a", "creator")

	// 未登录访问返回 401
	unauth := httptest.NewRequest(http.MethodPost, "/api/v1/assets/batch-delete", strings.NewReader(`{"asset_ids":["a1"]}`))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, unauth)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("未认证期望 401，实际 %d", rec.Code)
	}

	// 空数组返回 400
	emptyReq := httptest.NewRequest(http.MethodPost, "/api/v1/assets/batch-delete", strings.NewReader(`{"asset_ids":[]}`))
	emptyReq.Header.Set("Authorization", "Bearer "+tok)
	recEmpty := httptest.NewRecorder()
	r.ServeHTTP(recEmpty, emptyReq)
	if recEmpty.Code != http.StatusBadRequest {
		t.Fatalf("空列表期望 400，实际 %d: %s", recEmpty.Code, recEmpty.Body.String())
	}

	// 合法参数在无 DB 模式下返回 503
	okReq := httptest.NewRequest(http.MethodPost, "/api/v1/assets/batch-delete", strings.NewReader(`{"asset_ids":["ast_1","ast_2"],"force":false}`))
	okReq.Header.Set("Authorization", "Bearer "+tok)
	recOK := httptest.NewRecorder()
	r.ServeHTTP(recOK, okReq)
	if recOK.Code != http.StatusServiceUnavailable {
		t.Fatalf("无 DB 模式期望 503，实际 %d: %s", recOK.Code, recOK.Body.String())
	}
}
