package security

import (
	"errors"
	"fmt"
	"unicode"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

const (
	MinPasswordLen = 8
	MaxPasswordLen = 128
)

// ValidatePasswordPolicy 校验密码长度在 8-128 字符范围内，且包含大小写字母和数字（不要求特殊符号）。
func ValidatePasswordPolicy(password string) error {
	n := utf8.RuneCountInString(password)
	if n < MinPasswordLen || n > MaxPasswordLen {
		return fmt.Errorf("密码长度必须在 %d 到 %d 个字符之间，且包含大小写字母和数字", MinPasswordLen, MaxPasswordLen)
	}
	var hasUpper, hasLower, hasDigit bool
	for _, r := range password {
		switch {
		case unicode.IsUpper(r):
			hasUpper = true
		case unicode.IsLower(r):
			hasLower = true
		case unicode.IsDigit(r):
			hasDigit = true
		}
	}
	if !hasUpper || !hasLower || !hasDigit {
		return fmt.Errorf("密码须为 %d-%d 位，且必须包含大写字母、小写字母和数字", MinPasswordLen, MaxPasswordLen)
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
