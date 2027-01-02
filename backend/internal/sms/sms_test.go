package sms

import (
	"bytes"
	"context"
	"encoding/base64"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLanduiSendSmsSignatureAndResponse(t *testing.T) {
	var capturedQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("期望 POST 请求，实际 %s", r.Method)
		}
		capturedQuery = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"Code":"OK","Message":"OK","BizId":"biz_01","RequestId":"req_01"}`))
	}))
	defer srv.Close()

	cfg := DefaultConfig()
	cfg.AccessKeyID = "test_ak_id"
	cfg.AccessKeySecret = "test_ak_secret"
	cfg.Endpoint = srv.URL
	status, err, detail := LanduiSendSms(context.Background(), cfg, "13800138000", cfg.SignName, cfg.TemplateCode, map[string]string{"code": "123456"})
	if err != nil || status != http.StatusOK {
		t.Fatalf("期望蓝队云发送成功，实际 status=%d err=%v detail=%s", status, err, detail)
	}
	for _, must := range []string{"Signature=", "Action=SendSms", "PhoneNumbers=13800138000", "TemplateCode=7281", "SignName=%E5%AE%89%E5%AE%81%E5%B0%BD%E8%A7%88%E4%BA%BA%E5%8A%9B%E8%B5%84%E6%BA%90", "SignatureMethod=HMAC-SHA1"} {
		if !strings.Contains(capturedQuery, must) {
			t.Fatalf("请求参数缺少 %q: %s", must, capturedQuery)
		}
	}

	failSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"Code":"isv.MOBILE_NUMBER_ILLEGAL","Message":"invalid phone","RequestId":"req_02"}`))
	}))
	defer failSrv.Close()
	cfg.Endpoint = failSrv.URL
	_, errFail, _ := LanduiSendSms(context.Background(), cfg, "13800138000", cfg.SignName, cfg.TemplateCode, map[string]string{"code": "123456"})
	if errFail == nil {
		t.Fatalf("非 OK 响应期望返回错误")
	}
}

func TestSMSServiceCooldownAttemptsAndIPRateLimit(t *testing.T) {
	ctx := context.Background()
	svc := NewService(DefaultConfig(), nil)
	var lastCode string
	svc.SetSenderForTest(func(_ context.Context, _ Config, _ string, _ string, _ string, param map[string]string) (int, error, string) {
		lastCode = param["code"]
		return http.StatusOK, nil, "OK"
	})

	if _, _, err := svc.SendRegisterCode(ctx, "12345", "10.0.0.1"); err == nil {
		t.Fatalf("非法手机号期望拦截")
	}
	cd, exp, err := svc.SendRegisterCode(ctx, "13900139000", "10.0.0.1")
	if err != nil || cd != 60 || exp != 300 || len(lastCode) != 6 {
		t.Fatalf("首次发送异常: cd=%d exp=%d code=%q err=%v", cd, exp, lastCode, err)
	}
	if _, _, err := svc.SendRegisterCode(ctx, "13900139000", "10.0.0.1"); err != ErrCooldown {
		t.Fatalf("60s 冷却期内再次发送期望 ErrCooldown，实际 %v", err)
	}

	// 错误 4 次后第 5 次仍可正确校验并单次销毁
	for i := 0; i < 4; i++ {
		if svc.VerifyRegisterCode(ctx, "13900139000", "000000") {
			t.Fatalf("错误验证码不应通过")
		}
	}
	if !svc.VerifyRegisterCode(ctx, "13900139000", lastCode) {
		t.Fatalf("正确验证码期望通过")
	}
	if svc.VerifyRegisterCode(ctx, "13900139000", lastCode) {
		t.Fatalf("验证码单次消费后不应再次通过")
	}

	// 连续错误 5 次自动销毁
	svc.delKey(ctx, "opc:sms:reg:cd:"+HashPhone("13900139001"))
	_, _, err = svc.SendRegisterCode(ctx, "13900139001", "10.0.0.2")
	if err != nil {
		t.Fatalf("发送失败: %v", err)
	}
	saved := lastCode
	for i := 0; i < MaxAttempts; i++ {
		if svc.VerifyRegisterCode(ctx, "13900139001", "999999") {
			t.Fatalf("错误码不应通过")
		}
	}
	if svc.VerifyRegisterCode(ctx, "13900139001", saved) {
		t.Fatalf("连续 5 次错误后验证码应已销毁")
	}

	// IP 每小时 20 次频控验证
	for i := 0; i < IPHourlyLimit; i++ {
		phone := "138001300" + string(rune('0'+i/10)) + string(rune('0'+i%10))
		if _, _, err := svc.SendRegisterCode(ctx, phone, "10.0.0.99"); err != nil {
			t.Fatalf("第 %d 次请求不应超限: %v", i+1, err)
		}
	}
	if _, _, err := svc.SendRegisterCode(ctx, "13800139999", "10.0.0.99"); err != ErrIPRateLimited {
		t.Fatalf("超过 IP 小时限流期望 ErrIPRateLimited，实际 %v", err)
	}
}

func TestCaptchaGenerateVerifyAndRateLimit(t *testing.T) {
	ctx := context.Background()
	svc := NewService(DefaultConfig(), nil)

	ch, err := svc.GenerateCaptcha(ctx, "10.0.1.1")
	if err != nil {
		t.Fatalf("生成图形验证码失败: %v", err)
	}
	if ch.CaptchaID == "" || ch.ExpiresIn != int(CaptchaTTL.Seconds()) || !strings.HasPrefix(ch.ImageDataURL, "data:image/png;base64,") {
		t.Fatalf("图形验证码返回结构异常: %+v", ch)
	}
	rawPNG, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(ch.ImageDataURL, "data:image/png;base64,"))
	if err != nil {
		t.Fatalf("图形验证码 Base64 解码失败: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(rawPNG))
	if err != nil || img.Bounds().Dx() != captchaWidth || img.Bounds().Dy() != captchaHeight {
		t.Fatalf("图形验证码 PNG 尺寸异常: err=%v bounds=%v", err, img.Bounds())
	}

	if err := svc.VerifyAndConsumeCaptcha(ctx, "", ""); err != ErrCaptchaRequired {
		t.Fatalf("空参数期望 ErrCaptchaRequired，实际 %v", err)
	}

	svc.IssueCaptchaForTest(ctx, "cap_case_1", "A7K9")
	if err := svc.VerifyAndConsumeCaptcha(ctx, "cap_case_1", "a7k9"); err != nil {
		t.Fatalf("忽略大小写校验期望通过，实际 %v", err)
	}
	if err := svc.VerifyAndConsumeCaptcha(ctx, "cap_case_1", "A7K9"); err != ErrCaptchaInvalid {
		t.Fatalf("单次消费后复用期望 ErrCaptchaInvalid，实际 %v", err)
	}

	svc.IssueCaptchaForTest(ctx, "cap_wrong_1", "M4P8")
	if err := svc.VerifyAndConsumeCaptcha(ctx, "cap_wrong_1", "ZZZZ"); err != ErrCaptchaInvalid {
		t.Fatalf("错误验证码期望 ErrCaptchaInvalid，实际 %v", err)
	}
	if err := svc.VerifyAndConsumeCaptcha(ctx, "cap_wrong_1", "M4P8"); err != ErrCaptchaInvalid {
		t.Fatalf("输错后原挑战应立即销毁，实际 %v", err)
	}

	for i := 0; i < CaptchaIPMinuteLimit; i++ {
		if _, err := svc.GenerateCaptcha(ctx, "10.0.1.99"); err != nil {
			t.Fatalf("第 %d 次获取不应触发限流: %v", i+1, err)
		}
	}
	if _, err := svc.GenerateCaptcha(ctx, "10.0.1.99"); err != ErrCaptchaRateLimited {
		t.Fatalf("超出每分钟限制期望 ErrCaptchaRateLimited，实际 %v", err)
	}
}

func TestSMSServiceSceneIsolationAndResetCode(t *testing.T) {
	ctx := context.Background()
	cfg := DefaultConfig()
	cfg.TemplateCode = "7281"
	cfg.ResetTemplateCode = "9902"
	svc := NewService(cfg, nil)

	var lastCode, lastTemplate string
	svc.SetSenderForTest(func(_ context.Context, _ Config, _ string, _ string, tplCode string, param map[string]string) (int, error, string) {
		lastCode = param["code"]
		lastTemplate = tplCode
		return http.StatusOK, nil, "OK"
	})

	if _, _, err := svc.SendCode(ctx, "unknown_scene", "13900139000", "10.0.2.1"); err != ErrInvalidScene {
		t.Fatalf("非法场景期望 ErrInvalidScene，实际 %v", err)
	}

	// 1. 注册与重置密码使用隔离的模板和缓存键
	if _, _, err := svc.SendRegisterCode(ctx, "13900139000", "10.0.2.1"); err != nil {
		t.Fatalf("发送注册码失败: %v", err)
	}
	regCode := lastCode
	if lastTemplate != "7281" {
		t.Fatalf("注册场景期望模板 7281，实际 %q", lastTemplate)
	}

	cd, exp, err := svc.SendResetPasswordCode(ctx, "13900139000", "10.0.2.1")
	if err != nil || cd != 60 || exp != 300 || len(lastCode) != 6 {
		t.Fatalf("同手机号不同场景应互不冷却阻塞: cd=%d exp=%d err=%v", cd, exp, err)
	}
	resetCode := lastCode
	if lastTemplate != "9902" {
		t.Fatalf("重置场景期望模板 9902，实际 %q", lastTemplate)
	}

	if svc.VerifyResetPasswordCode(ctx, "13900139000", regCode) {
		t.Fatalf("注册验证码禁止用于重置密码场景")
	}
	if svc.VerifyRegisterCode(ctx, "13900139000", resetCode) {
		t.Fatalf("重置密码验证码禁止用于注册场景")
	}
	if !svc.VerifyResetPasswordCode(ctx, "13900139000", resetCode) {
		t.Fatalf("正确重置密码验证码期望校验通过")
	}
	if svc.VerifyResetPasswordCode(ctx, "13900139000", resetCode) {
		t.Fatalf("重置密码验证码单次消费后不应复用")
	}

	// 2. 未配置 ResetTemplateCode 时自动回退 TemplateCode
	svcFallback := NewService(DefaultConfig(), nil)
	svcFallback.SetSenderForTest(func(_ context.Context, _ Config, _ string, _ string, tplCode string, param map[string]string) (int, error, string) {
		lastCode = param["code"]
		lastTemplate = tplCode
		return http.StatusOK, nil, "OK"
	})
	if _, _, err := svcFallback.SendResetPasswordCode(ctx, "13900139002", "10.0.2.2"); err != nil {
		t.Fatalf("回退默认模板发送失败: %v", err)
	}
	if lastTemplate != DefaultTemplateCode {
		t.Fatalf("空 ResetTemplateCode 期望回退 %q，实际 %q", DefaultTemplateCode, lastTemplate)
	}

	// 3. 跨场景共享同一 IP 小时限流
	for i := 0; i < IPHourlyLimit; i++ {
		phone := "137001300" + string(rune('0'+i/10)) + string(rune('0'+i%10))
		scene := SceneRegister
		if i%2 == 1 {
			scene = SceneResetPassword
		}
		if _, _, err := svc.SendCode(ctx, scene, phone, "10.0.2.99"); err != nil {
			t.Fatalf("第 %d 次跨场景请求不应限流: %v", i+1, err)
		}
	}
	if _, _, err := svc.SendResetPasswordCode(ctx, "13700139999", "10.0.2.99"); err != ErrIPRateLimited {
		t.Fatalf("超过跨场景 IP 小时限流期望 ErrIPRateLimited，实际 %v", err)
	}
}
