package common

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ai-opc/opc-server/internal/points"
	"github.com/ai-opc/opc-server/internal/security"
)

func TestWriteTaskCreateError_InsufficientPointsAndFallback(t *testing.T) {
	// 1. 结构化 InsufficientPointsError 返回 HTTP 402 + CodeInsufficientPoints(40201) 与差额明细
	rec := httptest.NewRecorder()
	WriteTaskCreateError(rec, &points.InsufficientPointsError{
		Required:   20,
		Balance:    5,
		Shortfall:  15,
		PricingKey: "image",
		Quantity:   4,
	})
	if rec.Code != http.StatusPaymentRequired {
		t.Fatalf("期望 HTTP 402，实际 %d: %s", rec.Code, rec.Body.String())
	}
	var env struct {
		Code    int            `json:"code"`
		Message string         `json:"message"`
		Data    map[string]any `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("解析响应 JSON 失败: %v", err)
	}
	if env.Code != CodeInsufficientPoints {
		t.Fatalf("期望业务码 %d，实际 %d", CodeInsufficientPoints, env.Code)
	}
	if env.Data["required_points"] != float64(20) || env.Data["current_balance"] != float64(5) ||
		env.Data["shortfall"] != float64(15) || env.Data["pricing_key"] != "image" || env.Data["quantity"] != float64(4) {
		t.Fatalf("积分不足缺口明细异常: %+v", env.Data)
	}

	// 2. 哨兵错误 ErrInsufficientPoints 同样返回 402/40201
	rec2 := httptest.NewRecorder()
	WriteTaskCreateError(rec2, points.ErrInsufficientPoints)
	if rec2.Code != http.StatusPaymentRequired {
		t.Fatalf("哨兵错误期望 HTTP 402，实际 %d", rec2.Code)
	}

	// 3. 非积分错误返回 HTTP 500 + CodeInternal(50001)
	rec3 := httptest.NewRecorder()
	WriteTaskCreateError(rec3, errors.New("database error"))
	if rec3.Code != http.StatusInternalServerError {
		t.Fatalf("普通错误期望 HTTP 500，实际 %d", rec3.Code)
	}
}

func TestPrecheckAndCommitSyncPoints_NilAndDisabledSafe(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/test", nil)
	rec := httptest.NewRecorder()
	claims := &security.Claims{UserID: "usr_1", WorkspaceID: "ws_1"}

	if ok := PrecheckSyncPoints(rec, req, nil, claims, "image", 1); !ok {
		t.Fatalf("Deps 为空时应安全放行")
	}
	if err := CommitSyncPoints(context.Background(), nil, claims, "image", "测试", 1); err != nil {
		t.Fatalf("Deps 为空时 CommitSyncPoints 不应报错: %v", err)
	}

	d := &Deps{Points: points.NewService(nil)}
	if ok := PrecheckSyncPoints(rec, req, d, claims, "image", 2); !ok {
		t.Fatalf("无数据库计费关闭时 PrecheckSyncPoints 应放行")
	}
	if err := CommitSyncPoints(context.Background(), d, claims, "image", "测试", 2); err != nil {
		t.Fatalf("无数据库计费关闭时 CommitSyncPoints 不应报错: %v", err)
	}
}
