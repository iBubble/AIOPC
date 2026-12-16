package security

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// Claims 定义 JWT 携带的用户与工作空间上下文载荷。
type Claims struct {
	UserID         string `json:"uid"`
	WorkspaceID    string `json:"wid"`
	Username       string `json:"uname"`
	Role           string `json:"role"` // admin | creator
	SessionVersion int    `json:"sver"`
	jwt.RegisteredClaims
}

// SessionManager 统一管理 JWT 签发校验与 Redis 会话版本控制（支持改密全端踢下线）。
type SessionManager struct {
	secret []byte
	expiry time.Duration
	rdb    *redis.Client
}

// NewSessionManager 创建会话管理器；rdb 允许为 nil（单元测试或降级模式）。
func NewSessionManager(secret string, expiry time.Duration, rdb *redis.Client) *SessionManager {
	if expiry <= 0 {
		expiry = 7 * 24 * time.Hour
	}
	return &SessionManager{
		secret: []byte(secret),
		expiry: expiry,
		rdb:    rdb,
	}
}

func sessionVersionKey(userID string) string {
	return "opc:auth:sessver:" + userID
}

func revokedJTIKey(jti string) string {
	return "opc:auth:revoked:" + jti
}

// IssueToken 签发新的访问令牌并返回 token、jti 与过期时间。
func (m *SessionManager) IssueToken(userID, workspaceID, username, role string, sessionVersion int) (string, string, time.Time, error) {
	now := time.Now()
	exp := now.Add(m.expiry)
	jti := uuid.NewString()
	claims := Claims{
		UserID:         userID,
		WorkspaceID:    workspaceID,
		Username:       username,
		Role:           role,
		SessionVersion: sessionVersion,
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        jti,
			Subject:   userID,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(exp),
			Issuer:    "ai-opc-server",
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(m.secret)
	if err != nil {
		return "", "", time.Time{}, fmt.Errorf("签发 JWT 失败: %w", err)
	}
	return signed, jti, exp, nil
}

// VerifyToken 解析并校验 JWT，同时检查 Redis 吊销列表与用户会话版本。
func (m *SessionManager) VerifyToken(ctx context.Context, tokenString string) (*Claims, error) {
	parsed, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("不支持的签名算法: %v", t.Header["alg"])
		}
		return m.secret, nil
	})
	if err != nil || !parsed.Valid {
		return nil, ErrInvalidToken
	}
	claims, ok := parsed.Claims.(*Claims)
	if !ok {
		return nil, ErrInvalidToken
	}

	if m.rdb != nil {
		if claims.ID != "" {
			if exists, err := m.rdb.Exists(ctx, revokedJTIKey(claims.ID)).Result(); err == nil && exists > 0 {
				return nil, ErrInvalidToken
			}
		}
		if rawVer, err := m.rdb.Get(ctx, sessionVersionKey(claims.UserID)).Result(); err == nil {
			if minVer, convErr := strconv.Atoi(rawVer); convErr == nil && claims.SessionVersion < minVer {
				return nil, ErrInvalidToken
			}
		}
	}
	return claims, nil
}

// RevokeToken 注销单个会话 JTI（退出登录）。
func (m *SessionManager) RevokeToken(ctx context.Context, jti string, ttl time.Duration) error {
	if m.rdb == nil || jti == "" {
		return nil
	}
	if ttl <= 0 {
		ttl = m.expiry
	}
	return m.rdb.Set(ctx, revokedJTIKey(jti), "1", ttl).Err()
}

// BumpSessionVersion 提升用户在 Redis 中的最低有效会话版本号，立即踢出全部历史端登录态。
func (m *SessionManager) BumpSessionVersion(ctx context.Context, userID string, newVersion int) error {
	if m.rdb == nil {
		return nil
	}
	return m.rdb.Set(ctx, sessionVersionKey(userID), strconv.Itoa(newVersion), 30*24*time.Hour).Err()
}
