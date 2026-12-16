package security

import (
	"errors"
	"fmt"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

const (
	MinPasswordLen = 12
	MaxPasswordLen = 128
)

// ValidatePasswordPolicy 严格校验密码长度在 12-128 字符范围内。
func ValidatePasswordPolicy(password string) error {
	n := utf8.RuneCountInString(password)
	if n < MinPasswordLen || n > MaxPasswordLen {
		return fmt.Errorf("登录密码长度必须在 %d 到 %d 个字符之间", MinPasswordLen, MaxPasswordLen)
	}
	return nil
}

// HashPassword 先执行策略校验，再使用 bcrypt 生成安全密码哈希。
func HashPassword(password string) (string, error) {
	if err := ValidatePasswordPolicy(password); err != nil {
		return "", err
	}
	// bcrypt 单次最大 72 字节输入，超长密码仍校验策略并安全截断前 72 字节哈希以兼容 Go x/crypto
	raw := []byte(password)
	if len(raw) > 72 {
		raw = raw[:72]
	}
	hashed, err := bcrypt.GenerateFromPassword(raw, bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("生成 bcrypt 哈希失败: %w", err)
	}
	return string(hashed), nil
}

// VerifyPassword 校验明文密码与 bcrypt 哈希是否匹配。
func VerifyPassword(password, hash string) bool {
	if hash == "" || password == "" {
		return false
	}
	raw := []byte(password)
	if len(raw) > 72 {
		raw = raw[:72]
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), raw) == nil
}

// ErrInvalidToken 表示令牌无效、过期或已被改密踢出。
var ErrInvalidToken = errors.New("令牌无效或已失效")
