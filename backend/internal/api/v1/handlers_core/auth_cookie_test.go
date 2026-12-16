package handlers_core

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func findCookie(cookies []*http.Cookie, name string) *http.Cookie {
	for _, c := range cookies {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func TestAuthCookieSetAndClearAttributes(t *testing.T) {
	// 1. HTTPS (经 Caddy X-Forwarded-Proto: https 反代) 必须自动开启 Secure
	reqHTTPS := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	reqHTTPS.Header.Set("X-Forwarded-Proto", "https")
	recHTTPS := httptest.NewRecorder()
	exp := time.Now().Add(2 * time.Hour)
	setAuthCookie(recHTTPS, reqHTTPS, "jwt-sample-token", exp)

	c := findCookie(recHTTPS.Result().Cookies(), authCookieName)
	if c == nil {
		t.Fatalf("未下发 %s Cookie", authCookieName)
	}
	if c.Value != "jwt-sample-token" || c.Path != "/" || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.MaxAge <= 0 {
		t.Fatalf("HTTPS Cookie 属性不合规: %+v", c)
	}

	// 2. 本地纯 HTTP 开发环境下 Secure 为 false
	reqHTTP := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", nil)
	recHTTP := httptest.NewRecorder()
	setAuthCookie(recHTTP, reqHTTP, "jwt-dev-token", exp)
	cDev := findCookie(recHTTP.Result().Cookies(), authCookieName)
	if cDev == nil || cDev.Secure || !cDev.HttpOnly || cDev.SameSite != http.SameSiteLaxMode {
		t.Fatalf("HTTP Cookie 属性不合规: %+v", cDev)
	}

	// 3. 清除 Cookie 必须设置 MaxAge < 0 且 Value 为空
	recClear := httptest.NewRecorder()
	clearAuthCookie(recClear, reqHTTPS)
	cCleared := findCookie(recClear.Result().Cookies(), authCookieName)
	if cCleared == nil || cCleared.Value != "" || cCleared.MaxAge >= 0 || cCleared.Path != "/" || !cCleared.HttpOnly || !cCleared.Secure {
		t.Fatalf("清除 Cookie 属性不合规: %+v", cCleared)
	}
}

func TestAuthMeSeedsCookieAndLogoutClearsCookie(t *testing.T) {
	r, _, sm := newTestRouter(t, "")
	tok := issueTestToken(t, sm, "usr_ck1", "ws_ck1", "creator")

	// 1. 携带 Bearer 调用 /auth/me 自动补种 opc_token Cookie（HTTPS 下带 Secure）
	meReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	meReq.Header.Set("Authorization", "Bearer "+tok)
	meReq.Header.Set("X-Forwarded-Proto", "https")
	meRec := httptest.NewRecorder()
	r.ServeHTTP(meRec, meReq)
	if meRec.Code != http.StatusOK {
		t.Fatalf("GET /auth/me 期望 200，实际 %d: %s", meRec.Code, meRec.Body.String())
	}
	seeded := findCookie(meRec.Result().Cookies(), authCookieName)
	if seeded == nil || seeded.Value != tok || !seeded.HttpOnly || !seeded.Secure || seeded.SameSite != http.SameSiteLaxMode || seeded.Path != "/" || seeded.MaxAge <= 0 {
		t.Fatalf("GET /auth/me 未正确补种 opc_token Cookie: %+v", seeded)
	}

	// 2. 调用 POST /auth/logout 必须立即清除 opc_token Cookie（MaxAge=-1, Value=""）
	outReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	outReq.Header.Set("Authorization", "Bearer "+tok)
	outReq.Header.Set("X-Forwarded-Proto", "https")
	outReq.AddCookie(&http.Cookie{Name: authCookieName, Value: tok})
	outRec := httptest.NewRecorder()
	r.ServeHTTP(outRec, outReq)
	if outRec.Code != http.StatusOK {
		t.Fatalf("POST /auth/logout 期望 200，实际 %d: %s", outRec.Code, outRec.Body.String())
	}
	cleared := findCookie(outRec.Result().Cookies(), authCookieName)
	if cleared == nil || cleared.Value != "" || cleared.MaxAge >= 0 || !cleared.HttpOnly || !cleared.Secure || cleared.Path != "/" {
		t.Fatalf("POST /auth/logout 未正确清除 opc_token Cookie: %+v", cleared)
	}
}
