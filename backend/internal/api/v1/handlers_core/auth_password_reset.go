package handlers_core

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/ai-opc/opc-server/internal/sms"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	errResetUserNotFound = errors.New("该手机号尚未绑定账号，请核对后重试")
	errResetUserDisabled = errors.New("该账号已被禁用，请联系管理员")
)

type resetPasswordResult struct {
	UserID         string
	Username       string
	SessionVersion int
}

type passwordResetStore interface {
	FindUserStatusByPhone(ctx context.Context, phone string) (userID, status string, err error)
	ResetPasswordByPhone(ctx context.Context, phone, passwordHash string) (*resetPasswordResult, error)
}

type pgPasswordResetStore struct {
	pool *pgxpool.Pool
}

func newPgPasswordResetStore(d *common.Deps) passwordResetStore {
	if d == nil || d.DB == nil || d.DB.Pool == nil {
		return nil
	}
	return &pgPasswordResetStore{pool: d.DB.Pool}
}

func (s *pgPasswordResetStore) FindUserStatusByPhone(ctx context.Context, phone string) (string, string, error) {
	var uid, status string
	err := s.pool.QueryRow(ctx, `
		SELECT id, status FROM users WHERE phone=$1 AND phone <> '' ORDER BY created_at ASC LIMIT 1
	`, phone).Scan(&uid, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", errResetUserNotFound
	}
	if err != nil {
		return "", "", err
	}
	return uid, status, nil
}

func (s *pgPasswordResetStore) ResetPasswordByPhone(ctx context.Context, phone, passwordHash string) (*resetPasswordResult, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var uid, username, status string
	err = tx.QueryRow(ctx, `
		SELECT id, username, status FROM users
		WHERE phone=$1 AND phone <> '' ORDER BY created_at ASC LIMIT 1 FOR UPDATE
	`, phone).Scan(&uid, &username, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errResetUserNotFound
	}
	if err != nil {
		return nil, err
	}
	if status != "active" {
		return nil, errResetUserDisabled
	}

	var newVer int
	if err := tx.QueryRow(ctx, `
		UPDATE users SET password_hash=$2, session_version=session_version+1, updated_at=NOW()
		WHERE id=$1 RETURNING session_version
	`, uid, passwordHash).Scan(&newVer); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE sessions SET revoked=TRUE WHERE user_id=$1 AND revoked=FALSE`, uid); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &resetPasswordResult{UserID: uid, Username: username, SessionVersion: newVer}, nil
}

func isSixDigitCode(code string) bool {
	if len(code) != 6 {
		return false
	}
	for i := 0; i < len(code); i++ {
		if code[i] < '0' || code[i] > '9' {
			return false
		}
	}
	return true
}

func handleResetPasswordBySMS(d *common.Deps) http.HandlerFunc {
	return handleResetPasswordBySMSWithStore(d, newPgPasswordResetStore(d))
}

func handleResetPasswordBySMSWithStore(d *common.Deps, store passwordResetStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Phone           string `json:"phone"`
			SMSCode         string `json:"sms_code"`
			NewPassword     string `json:"new_password"`
			Password        string `json:"password"`
			ConfirmPassword string `json:"confirm_password"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		phone := strings.TrimSpace(req.Phone)
		if !sms.IsValidPhone(phone) {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, sms.ErrInvalidPhone.Error())
			return
		}
		smsCode := strings.TrimSpace(req.SMSCode)
		if !isSixDigitCode(smsCode) {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请输入 6 位数字短信验证码")
			return
		}
		newPwd := req.NewPassword
		if newPwd == "" {
			newPwd = req.Password
		}
		if newPwd == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请输入新密码")
			return
		}
		if req.ConfirmPassword == "" || req.ConfirmPassword != newPwd {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "两次输入的新密码不一致")
			return
		}
		newHash, err := security.HashPassword(newPwd)
		if err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
			return
		}
		if !resolveSMSService(d).VerifyResetPasswordCode(r.Context(), phone, smsCode) {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "短信验证码错误或已过期，请重新获取")
			return
		}
		if store == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		res, err := store.ResetPasswordByPhone(r.Context(), phone, newHash)
		if err != nil {
			switch {
			case errors.Is(err, errResetUserNotFound):
				common.Error(w, http.StatusNotFound, common.CodeNotFound, err.Error())
			case errors.Is(err, errResetUserDisabled):
				common.Error(w, http.StatusForbidden, common.CodeForbidden, err.Error())
			default:
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, "重置密码失败，请稍后重试")
			}
			return
		}
		if d != nil && d.Sessions != nil {
			_ = d.Sessions.BumpSessionVersion(r.Context(), res.UserID, res.SessionVersion)
		}
		clearAuthCookie(w, r)
		slog.Info("用户通过手机验证码重置密码成功", "user_id", res.UserID, "phone", sms.MaskPhone(phone), "session_version", res.SessionVersion)
		common.OK(w, map[string]any{
			"password_reset":  true,
			"phone_masked":    sms.MaskPhone(phone),
			"username":        res.Username,
			"session_version": res.SessionVersion,
			"message":         "密码已重置，全端历史会话已失效，请使用新密码登录",
		})
	}
}
