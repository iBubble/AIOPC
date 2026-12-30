package security

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestAES256GCMAndMasking(t *testing.T) {
	key := []byte("0123456789abcdef0123456789abcdef")
	c, err := NewCipher(key)
	if err != nil {
		t.Fatalf("NewCipher 失败: %v", err)
	}

	secret := "sk-live-secret-api-key-9876543210"
	enc, err := c.Encrypt(secret)
	if err != nil {
		t.Fatalf("Encrypt 失败: %v", err)
	}
	if strings.Contains(enc, secret) || !strings.HasPrefix(enc, "v1:") {
		t.Fatalf("密文格式不符合要求: %s", enc)
	}

	plain, err := c.Decrypt(enc)
	if err != nil || plain != secret {
		t.Fatalf("Decrypt 失败: plain=%q err=%v", plain, err)
	}

	// 留空更新必须保留原加密值与原掩码
	masked := MaskAPIKey(secret)
	if masked != "sk-l****3210" {
		t.Fatalf("掩码结果错误: %s", masked)
	}
	keptEnc, keptMask, err := c.ResolveSecretUpdate("   ", enc, masked)
	if err != nil || keptEnc != enc || keptMask != masked {
		t.Fatalf("留空更新未保留原值: enc=%q mask=%q err=%v", keptEnc, keptMask, err)
	}

	// 篡改密文必须解密失败
	tampered := enc[:len(enc)-2] + "AA"
	if _, err := c.Decrypt(tampered); err == nil {
		t.Fatalf("篡改密文未被检测到")
	}
}

func TestPasswordPolicyAndBcrypt(t *testing.T) {
	for _, bad := range []string{
		"Abc1234",                  // 不足 8 位
		"abcdef12",                 // 缺少大写字母
		"ABCDEF12",                 // 缺少小写字母
		"Abcdefgh",                 // 缺少数字
		strings.Repeat("aA1", 43), // 超过 128 位
	} {
		if _, err := HashPassword(bad); err == nil {
			t.Fatalf("不合规密码 %q 应被拒绝", bad)
		}
	}
	// 8 位含大小写字母与数字（无特殊字符）应合法通过
	okPwd := "Abcdef12"
	h, err := HashPassword(okPwd)
	if err != nil {
		t.Fatalf("合法密码哈希失败: %v", err)
	}
	if !VerifyPassword(okPwd, h) || VerifyPassword("wrong-password-123", h) {
		t.Fatalf("密码核验逻辑异常")
	}
}

func TestJWTAndRBACMiddleware(t *testing.T) {
	sm := NewSessionManager("test-secret-32-bytes-minimum-key!", time.Hour, nil)
	tok, _, _, err := sm.IssueToken("u1", "ws1", "alice", "creator", 1)
	if err != nil {
		t.Fatalf("签发 JWT 失败: %v", err)
	}

	claims, err := sm.VerifyToken(context.Background(), tok)
	if err != nil || claims.UserID != "u1" || claims.Role != "creator" {
		t.Fatalf("校验 JWT 失败: claims=%+v err=%v", claims, err)
	}

	// 验证 RBAC 阻止 creator 访问 admin 路由
	adminHandler := AuthMiddleware(sm)(RequireRole("admin")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})))

	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	rec := httptest.NewRecorder()
	adminHandler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("creator 访问 admin 接口期望 403，实际 %d", rec.Code)
	}
}

func TestAuthMiddlewareCookieFallback(t *testing.T) {
	sm := NewSessionManager("test-secret-32-bytes-minimum-key!", time.Hour, nil)
	tok, _, _, err := sm.IssueToken("u_cookie", "ws_cookie", "bob", "creator", 1)
	if err != nil {
		t.Fatalf("签发 JWT 失败: %v", err)
	}

	var gotUser string
	h := AuthMiddleware(sm)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, ok := ClaimsFromContext(r.Context()); ok {
			gotUser = c.UserID
		}
		w.WriteHeader(http.StatusOK)
	}))

	// 1. 仅携带 opc_token Cookie 可通过鉴权（支持 <img>/<video>/<audio> 原生请求）
	req := httptest.NewRequest(http.MethodGet, "/api/v1/assets/ast_1/download?inline=1", nil)
	req.AddCookie(&http.Cookie{Name: "opc_token", Value: tok})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || gotUser != "u_cookie" {
		t.Fatalf("opc_token Cookie 鉴权失败: code=%d user=%s", rec.Code, gotUser)
	}

	// 2. 空值 Cookie 必须拒绝返回 401
	reqEmpty := httptest.NewRequest(http.MethodGet, "/api/v1/assets/ast_1/download?inline=1", nil)
	reqEmpty.AddCookie(&http.Cookie{Name: "opc_token", Value: "   "})
	recEmpty := httptest.NewRecorder()
	h.ServeHTTP(recEmpty, reqEmpty)
	if recEmpty.Code != http.StatusUnauthorized {
		t.Fatalf("空 opc_token Cookie 期望 401，实际 %d", recEmpty.Code)
	}
}
