package handlers_core

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ai-opc/opc-server/internal/security"
	"github.com/ai-opc/opc-server/internal/sms"
	"github.com/go-chi/chi/v5"
)

func TestAuthSMSSendAndRegisterValidation(t *testing.T) {
	r, deps, _ := newTestRouter(t, "")
	svc := sms.NewService(deps.Config.SMS, nil)
	var issuedCode string
	svc.SetSenderForTest(func(_ context.Context, _ sms.Config, _ string, _ string, _ string, param map[string]string) (int, error, string) {
		issuedCode = param["code"]
		return http.StatusOK, nil, "OK"
	})
	deps.SMS = svc

	// 1. 获取防人机图形验证码接口正常返回 PNG Base64
	capReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/sms/captcha", nil)
	capReq.RemoteAddr = "192.168.10.9:5000"
	capRec := httptest.NewRecorder()
	r.ServeHTTP(capRec, capReq)
	if capRec.Code != http.StatusOK || !strings.Contains(capRec.Body.String(), "data:image/png;base64,") {
		t.Fatalf("获取图形验证码接口异常: %d %s", capRec.Code, capRec.Body.String())
	}

	// 1.1 非法手机号拒绝发送
	badReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/sms/send", strings.NewReader(`{"phone":"12345"}`))
	badRec := httptest.NewRecorder()
	r.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("非法手机号期望 400，实际 %d: %s", badRec.Code, badRec.Body.String())
	}

	// 1.2 未携带或错误图形验证码拒绝发送短信
	for _, body := range []string{
		`{"phone":"13800138000","scene":"register"}`,
		`{"phone":"13800138000","scene":"register","captcha_id":"missing","captcha_code":"ABCD"}`,
	} {
		noCapReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/sms/send", strings.NewReader(body))
		noCapRec := httptest.NewRecorder()
		r.ServeHTTP(noCapRec, noCapReq)
		if noCapRec.Code != http.StatusBadRequest || issuedCode != "" {
			t.Fatalf("缺失/错误图形验证码期望 400 且不发短信，实际 %d code=%q body=%s", noCapRec.Code, issuedCode, noCapRec.Body.String())
		}
	}

	// 2. 通过人机验证后发送成功、销毁原挑战并触发 60 秒冷却限流
	svc.IssueCaptchaForTest(context.Background(), "cap_ok_1", "A7K9")
	okReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/sms/send", strings.NewReader(`{"phone":"13800138000","scene":"register","captcha_id":"cap_ok_1","captcha_code":"a7k9"}`))
	okReq.RemoteAddr = "192.168.10.10:5000"
	okRec := httptest.NewRecorder()
	r.ServeHTTP(okRec, okReq)
	if okRec.Code != http.StatusOK || !strings.Contains(okRec.Body.String(), `"cooldown_seconds":60`) || !strings.Contains(okRec.Body.String(), "138****8000") {
		t.Fatalf("发送注册验证码失败: %d %s", okRec.Code, okRec.Body.String())
	}
	if len(issuedCode) != 6 {
		t.Fatalf("未生成 6 位验证码: %q", issuedCode)
	}

	reuseCapReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/sms/send", strings.NewReader(`{"phone":"13800138001","scene":"register","captcha_id":"cap_ok_1","captcha_code":"A7K9"}`))
	reuseCapRec := httptest.NewRecorder()
	r.ServeHTTP(reuseCapRec, reuseCapReq)
	if reuseCapRec.Code != http.StatusBadRequest {
		t.Fatalf("已消费图形验证码二次使用期望 400，实际 %d %s", reuseCapRec.Code, reuseCapRec.Body.String())
	}

	svc.IssueCaptchaForTest(context.Background(), "cap_ok_2", "B8M3")
	cdReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/sms/send", strings.NewReader(`{"phone":"13800138000","captcha_id":"cap_ok_2","captcha_code":"B8M3"}`))
	cdReq.RemoteAddr = "192.168.10.10:5001"
	cdRec := httptest.NewRecorder()
	r.ServeHTTP(cdRec, cdReq)
	if cdRec.Code != http.StatusTooManyRequests || !strings.Contains(cdRec.Body.String(), "42901") {
		t.Fatalf("60s 冷却期内再发送期望 429/42901，实际 %d %s", cdRec.Code, cdRec.Body.String())
	}

	// 3. 注册接口缺失手机号、缺失验证码、错码、弱密码或重复密码不一致均拦截返回 400
	for _, body := range []string{
		`{"username":"newcreator","password":"ValidPassword123"}`,
		`{"username":"newcreator","password":"ValidPassword123","phone":"13800138000","sms_code":"12"}`,
		`{"username":"newcreator","password":"ValidPassword123","phone":"13800138000","sms_code":"000000"}`,
		`{"username":"newcreator","password":"lowercase123","confirm_password":"lowercase123","phone":"13800138000","sms_code":"` + issuedCode + `"}`,
		`{"username":"newcreator","password":"ValidPassword123","confirm_password":"MismatchPassword1","phone":"13800138000","sms_code":"` + issuedCode + `"}`,
	} {
		regReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", strings.NewReader(body))
		regRec := httptest.NewRecorder()
		r.ServeHTTP(regRec, regReq)
		if regRec.Code != http.StatusBadRequest {
			t.Fatalf("注册非法参数/错码期望 400，实际 %d body=%s resp=%s", regRec.Code, body, regRec.Body.String())
		}
	}

	// 4. 正确验证码通过短信核验（无库测试环境抵达 DB 检查返回 503），且单次消费后第二次返回 400
	passBody := `{"username":"newcreator","password":"ValidPassword123","phone":"13800138000","sms_code":"` + issuedCode + `"}`
	passReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", strings.NewReader(passBody))
	passRec := httptest.NewRecorder()
	r.ServeHTTP(passRec, passReq)
	if passRec.Code != http.StatusServiceUnavailable {
		t.Fatalf("正确短信验证码通过核验后无库期望 503，实际 %d: %s", passRec.Code, passRec.Body.String())
	}

	reuseReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", strings.NewReader(passBody))
	reuseRec := httptest.NewRecorder()
	r.ServeHTTP(reuseRec, reuseReq)
	if reuseRec.Code != http.StatusBadRequest {
		t.Fatalf("已消费验证码二次提交期望 400，实际 %d: %s", reuseRec.Code, reuseRec.Body.String())
	}
}

type stubResetUser struct {
	UserID         string
	Username       string
	Status         string
	PasswordHash   string
	SessionVersion int
	RevokedAll     bool
}

type stubPasswordResetStore struct {
	users map[string]*stubResetUser
}

func (s *stubPasswordResetStore) FindUserStatusByPhone(_ context.Context, phone string) (string, string, error) {
	u, ok := s.users[phone]
	if !ok {
		return "", "", errResetUserNotFound
	}
	return u.UserID, u.Status, nil
}

func (s *stubPasswordResetStore) ResetPasswordByPhone(_ context.Context, phone, passwordHash string) (*resetPasswordResult, error) {
	u, ok := s.users[phone]
	if !ok {
		return nil, errResetUserNotFound
	}
	if u.Status != "active" {
		return nil, errResetUserDisabled
	}
	u.PasswordHash = passwordHash
	u.SessionVersion++
	u.RevokedAll = true
	return &resetPasswordResult{
		UserID:         u.UserID,
		Username:       u.Username,
		SessionVersion: u.SessionVersion,
	}, nil
}

func TestAuthResetPasswordSMSFlowAndSessionRevocation(t *testing.T) {
	noDBRouter, deps, _ := newTestRouter(t, "")
	svc := sms.NewService(deps.Config.SMS, nil)
	var issuedCode string
	svc.SetSenderForTest(func(_ context.Context, _ sms.Config, _ string, _ string, _ string, param map[string]string) (int, error, string) {
		issuedCode = param["code"]
		return http.StatusOK, nil, "OK"
	})
	deps.SMS = svc

	store := &stubPasswordResetStore{users: map[string]*stubResetUser{
		"13800138000": {UserID: "usr_active_1", Username: "creator1", Status: "active", SessionVersion: 1},
		"13800138001": {UserID: "usr_banned_1", Username: "banned1", Status: "disabled", SessionVersion: 1},
	}}
	r := chi.NewRouter()
	r.Route("/api/v1", func(api chi.Router) {
		api.Get("/auth/sms/captcha", handleGetRegisterSMSCaptcha(deps))
		api.Post("/auth/sms/send", handleSendSMSWithStore(deps, store))
		api.Post("/auth/password/reset", handleResetPasswordBySMSWithStore(deps, store))
	})

	// 1. 图形验证码 scene 校验与 reset_password 放行
	badCap := httptest.NewRequest(http.MethodGet, "/api/v1/auth/sms/captcha?scene=other", nil)
	badCapRec := httptest.NewRecorder()
	r.ServeHTTP(badCapRec, badCap)
	if badCapRec.Code != http.StatusBadRequest {
		t.Fatalf("非法 scene 期望 400，实际 %d", badCapRec.Code)
	}
	okCap := httptest.NewRequest(http.MethodGet, "/api/v1/auth/sms/captcha?scene=reset_password", nil)
	okCapRec := httptest.NewRecorder()
	r.ServeHTTP(okCapRec, okCap)
	if okCapRec.Code != http.StatusOK || !strings.Contains(okCapRec.Body.String(), "data:image/png;base64,") {
		t.Fatalf("reset_password 获取图形码期望 200 PNG，实际 %d", okCapRec.Code)
	}

	// 2. 无图形码(400)、未绑定手机号(404)、禁用账号(403)均拦截且不发送短信
	sendCases := []struct {
		body string
		cap  string
		want int
	}{
		{`{"phone":"13800138000","scene":"reset_password"}`, "", http.StatusBadRequest},
		{`{"phone":"13800139999","scene":"reset_password","captcha_id":"c1","captcha_code":"A7K9"}`, "A7K9", http.StatusNotFound},
		{`{"phone":"13800138001","scene":"reset_password","captcha_id":"c1","captcha_code":"A7K9"}`, "A7K9", http.StatusForbidden},
	}
	for _, tc := range sendCases {
		if tc.cap != "" {
			svc.IssueCaptchaForTest(context.Background(), "c1", tc.cap)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/sms/send", strings.NewReader(tc.body))
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != tc.want || issuedCode != "" {
			t.Fatalf("send body=%s 期望 %d 且不发短信，实际 %d code=%q body=%s", tc.body, tc.want, rec.Code, issuedCode, rec.Body.String())
		}
	}

	// 3. 活跃账号成功发送重置短信并触发 60s 冷却；同时在注册场景下也签发一枚验证码用于交叉拦截校验
	svc.IssueCaptchaForTest(context.Background(), "c_reg", "R4P2")
	_, _, _ = svc.SendRegisterCode(context.Background(), "13800138000", "192.168.10.21")
	regCode := issuedCode
	issuedCode = ""

	svc.IssueCaptchaForTest(context.Background(), "c_rst", "M8N5")
	rstReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/sms/send", strings.NewReader(`{"phone":"13800138000","scene":"reset_password","captcha_id":"c_rst","captcha_code":"m8n5"}`))
	rstReq.RemoteAddr = "192.168.10.21:5000"
	rstRec := httptest.NewRecorder()
	r.ServeHTTP(rstRec, rstReq)
	if rstRec.Code != http.StatusOK || len(issuedCode) != 6 || !strings.Contains(rstRec.Body.String(), `"scene":"reset_password"`) {
		t.Fatalf("发送重置密码短信失败: %d code=%q body=%s", rstRec.Code, issuedCode, rstRec.Body.String())
	}
	resetCode := issuedCode

	svc.IssueCaptchaForTest(context.Background(), "c_cd", "K3W7")
	cdRec := httptest.NewRecorder()
	r.ServeHTTP(cdRec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/sms/send", strings.NewReader(`{"phone":"13800138000","scene":"reset_password","captcha_id":"c_cd","captcha_code":"K3W7"}`)))
	if cdRec.Code != http.StatusTooManyRequests {
		t.Fatalf("60s 冷却期再发送期望 429，实际 %d", cdRec.Code)
	}

	// 4. 弱密码/不一致/注册码均返回 400 且不消耗有效重置码；合法提交成功重置并踢出会话
	for _, body := range []string{
		`{"phone":"13800138000","sms_code":"` + resetCode + `","new_password":"weak","confirm_password":"weak"}`,
		`{"phone":"13800138000","sms_code":"` + resetCode + `","new_password":"NewValidPwd123","confirm_password":"MismatchPwd123"}`,
		`{"phone":"13800138000","sms_code":"` + regCode + `","new_password":"NewValidPwd123","confirm_password":"NewValidPwd123"}`,
	} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/password/reset", strings.NewReader(body)))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("非法参数/错码期望 400，实际 %d body=%s resp=%s", rec.Code, body, rec.Body.String())
		}
	}

	okBody := `{"phone":"13800138000","sms_code":"` + resetCode + `","new_password":"NewValidPwd123","confirm_password":"NewValidPwd123"}`
	okReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/password/reset", strings.NewReader(okBody))
	okReq.Header.Set("X-Forwarded-Proto", "https")
	okRec := httptest.NewRecorder()
	r.ServeHTTP(okRec, okReq)
	if okRec.Code != http.StatusOK || !strings.Contains(okRec.Body.String(), `"password_reset":true`) || !strings.Contains(okRec.Body.String(), `"session_version":2`) {
		t.Fatalf("重置密码期望 200 且递增 session_version，实际 %d: %s", okRec.Code, okRec.Body.String())
	}
	if ck := findCookie(okRec.Result().Cookies(), authCookieName); ck == nil || ck.MaxAge >= 0 || ck.Value != "" {
		t.Fatalf("重置密码后期望清除认证 Cookie，实际 %+v", ck)
	}
	if u := store.users["13800138000"]; !u.RevokedAll || !security.VerifyPassword("NewValidPwd123", u.PasswordHash) {
		t.Fatalf("未正确更新 bcrypt 密码或吊销全端会话: %+v", u)
	}

	replayRec := httptest.NewRecorder()
	r.ServeHTTP(replayRec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/password/reset", strings.NewReader(okBody)))
	if replayRec.Code != http.StatusBadRequest {
		t.Fatalf("重置验证码重放期望 400，实际 %d", replayRec.Code)
	}

	// 5. 无库(store == nil)时发送 reset_password 与提交重置均返回 503
	svc.IssueCaptchaForTest(context.Background(), "c_nodb", "Q9T4")
	noDBSend := httptest.NewRecorder()
	noDBRouter.ServeHTTP(noDBSend, httptest.NewRequest(http.MethodPost, "/api/v1/auth/sms/send", strings.NewReader(`{"phone":"13800138009","scene":"reset_password","captcha_id":"c_nodb","captcha_code":"Q9T4"}`)))
	if noDBSend.Code != http.StatusServiceUnavailable {
		t.Fatalf("无库发送 reset_password 期望 503，实际 %d: %s", noDBSend.Code, noDBSend.Body.String())
	}
	_, _, _ = svc.SendResetPasswordCode(context.Background(), "13800138009", "192.168.10.22")
	noDBReset := httptest.NewRecorder()
	noDBRouter.ServeHTTP(noDBReset, httptest.NewRequest(http.MethodPost, "/api/v1/auth/password/reset", strings.NewReader(`{"phone":"13800138009","sms_code":"`+issuedCode+`","new_password":"NewValidPwd123","confirm_password":"NewValidPwd123"}`)))
	if noDBReset.Code != http.StatusServiceUnavailable {
		t.Fatalf("无库重置密码期望 503，实际 %d: %s", noDBReset.Code, noDBReset.Body.String())
	}
}
