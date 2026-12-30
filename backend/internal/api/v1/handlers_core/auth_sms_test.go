package handlers_core

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ai-opc/opc-server/internal/sms"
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
