package handlers_core

import (
	"errors"
	"net"
	"net/http"
	"strings"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/sms"
)

func extractClientIP(r *http.Request) string {
	if r == nil {
		return ""
	}
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		parts := strings.Split(xff, ",")
		if len(parts) > 0 && strings.TrimSpace(parts[0]) != "" {
			return strings.TrimSpace(parts[0])
		}
	}
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		return xri
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && host != "" {
		return host
	}
	return strings.TrimSpace(r.RemoteAddr)
}

func resolveSMSService(d *common.Deps) *sms.Service {
	if d != nil && d.SMS != nil {
		return d.SMS
	}
	var cfg sms.Config
	if d != nil && d.Config != nil {
		cfg = d.Config.SMS
	}
	if d != nil {
		return sms.NewService(cfg, d.Redis)
	}
	return sms.NewService(cfg, nil)
}

func normalizeSMSScene(raw string) (string, error) {
	scene := strings.ToLower(strings.TrimSpace(raw))
	if scene == "" {
		return sms.SceneRegister, nil
	}
	if scene == sms.SceneRegister || scene == sms.SceneResetPassword {
		return scene, nil
	}
	return "", sms.ErrInvalidScene
}

func handleGetRegisterSMSCaptcha(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scene, err := normalizeSMSScene(r.URL.Query().Get("scene"))
		if err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
			return
		}
		if scene == sms.SceneRegister {
			regPolicy := loadRegistrationPolicy(r.Context(), d)
			if !regPolicy.AllowRegistration {
				common.Error(w, http.StatusForbidden, common.CodeForbidden, "当前系统已关闭开放注册，无法获取验证码")
				return
			}
		}
		challenge, err := resolveSMSService(d).GenerateCaptcha(r.Context(), extractClientIP(r))
		if err != nil {
			if errors.Is(err, sms.ErrCaptchaRateLimited) {
				common.Error(w, http.StatusTooManyRequests, common.CodeTooManyReqs, err.Error())
				return
			}
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "生成图形验证码失败")
			return
		}
		common.OK(w, challenge)
	}
}

func handleSendRegisterSMS(d *common.Deps) http.HandlerFunc {
	return handleSendSMSWithStore(d, newPgPasswordResetStore(d))
}

func handleSendSMSWithStore(d *common.Deps, store passwordResetStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Phone       string `json:"phone"`
			Scene       string `json:"scene"`
			CaptchaID   string `json:"captcha_id"`
			CaptchaCode string `json:"captcha_code"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		scene, err := normalizeSMSScene(req.Scene)
		if err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
			return
		}
		if scene == sms.SceneRegister {
			regPolicy := loadRegistrationPolicy(r.Context(), d)
			if !regPolicy.AllowRegistration {
				common.Error(w, http.StatusForbidden, common.CodeForbidden, "当前系统已关闭开放注册，无法发送注册验证码")
				return
			}
		}
		phone := strings.TrimSpace(req.Phone)
		if !sms.IsValidPhone(phone) {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, sms.ErrInvalidPhone.Error())
			return
		}
		svc := resolveSMSService(d)
		if err := svc.VerifyAndConsumeCaptcha(r.Context(), req.CaptchaID, req.CaptchaCode); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
			return
		}
		if scene == sms.SceneRegister {
			if d != nil && d.DB != nil && d.DB.Pool != nil {
				var phoneUsed bool
				if err := d.DB.Pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM users WHERE phone=$1)`, phone).Scan(&phoneUsed); err == nil && phoneUsed {
					common.Error(w, http.StatusConflict, common.CodeConflict, "该手机号已被注册，请直接登录或更换手机号")
					return
				}
			}
		} else {
			if store == nil {
				common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
				return
			}
			_, status, findErr := store.FindUserStatusByPhone(r.Context(), phone)
			if findErr != nil {
				if errors.Is(findErr, errResetUserNotFound) {
					common.Error(w, http.StatusNotFound, common.CodeNotFound, findErr.Error())
					return
				}
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询账号信息失败，请稍后重试")
				return
			}
			if status != "active" {
				common.Error(w, http.StatusForbidden, common.CodeForbidden, errResetUserDisabled.Error())
				return
			}
		}
		cooldownSec, expiresSec, err := svc.SendCode(r.Context(), scene, phone, extractClientIP(r))
		if err != nil {
			switch {
			case errors.Is(err, sms.ErrInvalidPhone), errors.Is(err, sms.ErrInvalidScene):
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
			case errors.Is(err, sms.ErrCooldown), errors.Is(err, sms.ErrIPRateLimited):
				common.Error(w, http.StatusTooManyRequests, common.CodeTooManyReqs, err.Error())
			default:
				common.Error(w, http.StatusBadGateway, common.CodeUpstream, err.Error())
			}
			return
		}
		common.OK(w, map[string]any{
			"sent":             true,
			"scene":            scene,
			"phone_masked":     sms.MaskPhone(phone),
			"cooldown_seconds": cooldownSec,
			"expires_in":       expiresSec,
		})
	}
}
