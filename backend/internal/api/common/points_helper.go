package common

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/ai-opc/opc-server/internal/points"
	"github.com/ai-opc/opc-server/internal/security"
)

// WriteTaskCreateError 统一写入任务创建或积分校验错误响应：积分不足返回 HTTP 402 + CodeInsufficientPoints(40201)。
func WriteTaskCreateError(w http.ResponseWriter, err error) {
	if errors.Is(err, points.ErrInsufficientPoints) {
		var iErr *points.InsufficientPointsError
		if errors.As(err, &iErr) {
			WriteJSON(w, http.StatusPaymentRequired, Envelope{
				Code: CodeInsufficientPoints,
				Data: map[string]any{
					"required_points": iErr.Required,
					"current_balance": iErr.Balance,
					"shortfall":       iErr.Shortfall,
					"pricing_key":     iErr.PricingKey,
					"quantity":        iErr.Quantity,
				},
				Message: iErr.Error(),
			})
			return
		}
		Error(w, http.StatusPaymentRequired, CodeInsufficientPoints, err.Error())
		return
	}
	Error(w, http.StatusInternalServerError, CodeInternal, err.Error())
}

// PrecheckSyncPoints 在同步 AI/媒体接口执行前检查积分余额；若不足立即返回 HTTP 402 并阻断后续执行。
func PrecheckSyncPoints(w http.ResponseWriter, r *http.Request, d *Deps, claims *security.Claims, pricingKey string, qty int) bool {
	if d == nil || d.Points == nil || claims == nil {
		return true
	}
	if _, _, err := d.Points.PrecheckPoints(r.Context(), claims.UserID, pricingKey, qty); err != nil {
		WriteTaskCreateError(w, err)
		return false
	}
	return true
}

// CommitSyncPoints 在同步 AI/媒体操作成功完成后扣减对应积分（不成功不调用即不扣分）。
func CommitSyncPoints(ctx context.Context, d *Deps, claims *security.Claims, pricingKey, title string, qty int) error {
	if d == nil || d.Points == nil || claims == nil {
		return nil
	}
	_, _, err := d.Points.ChargeSyncSuccess(ctx, claims.UserID, claims.WorkspaceID, pricingKey, "", title, qty)
	if err != nil {
		slog.Warn("同步功能成功后扣减积分受阻", "user_id", claims.UserID, "pricing_key", pricingKey, "qty", qty, "error", err)
		return err
	}
	return nil
}
