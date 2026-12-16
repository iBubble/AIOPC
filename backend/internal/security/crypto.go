package security

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Cipher 提供基于 AES-256-GCM 的服务端密文加解密能力，用于外部 API Key 持久化。
type Cipher struct {
	aead cipher.AEAD
}

// NewCipher 使用 32 字节主密钥创建 AES-256-GCM 加密器。
func NewCipher(masterKey []byte) (*Cipher, error) {
	if len(masterKey) != 32 {
		return nil, errors.New("AES-256-GCM 主密钥必须严格为 32 字节")
	}
	block, err := aes.NewCipher(masterKey)
	if err != nil {
		return nil, fmt.Errorf("创建 AES Cipher 失败: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("创建 GCM 失败: %w", err)
	}
	return &Cipher{aead: aead}, nil
}

// Encrypt 将明文加密为 "v1:<base64(nonce||ciphertext)>" 格式。
func (c *Cipher) Encrypt(plaintext string) (string, error) {
	if plaintext == "" {
		return "", nil
	}
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("生成随机 Nonce 失败: %w", err)
	}
	sealed := c.aead.Seal(nonce, nonce, []byte(plaintext), nil)
	return "v1:" + base64.StdEncoding.EncodeToString(sealed), nil
}

// Decrypt 解密由 Encrypt 生成的密文。
func (c *Cipher) Decrypt(encoded string) (string, error) {
	if encoded == "" {
		return "", nil
	}
	rawStr := strings.TrimPrefix(encoded, "v1:")
	raw, err := base64.StdEncoding.DecodeString(rawStr)
	if err != nil {
		return "", fmt.Errorf("密文 Base64 解码失败: %w", err)
	}
	ns := c.aead.NonceSize()
	if len(raw) < ns {
		return "", errors.New("密文长度非法")
	}
	plain, err := c.aead.Open(nil, raw[:ns], raw[ns:], nil)
	if err != nil {
		return "", fmt.Errorf("AES-256-GCM 校验或解密失败: %w", err)
	}
	return string(plain), nil
}

// MaskAPIKey 对敏感密钥进行不可逆脱敏展示，严禁接口回传明文。
func MaskAPIKey(secret string) string {
	s := strings.TrimSpace(secret)
	if s == "" {
		return ""
	}
	r := []rune(s)
	n := len(r)
	if n <= 8 {
		return "****"
	}
	return string(r[:4]) + "****" + string(r[n-4:])
}

// ResolveSecretUpdate 实现“留空更新保原值”策略：若 incoming 为空，保留原有密文与掩码。
func (c *Cipher) ResolveSecretUpdate(incoming, existingEncrypted, existingMasked string) (string, string, error) {
	trimmed := strings.TrimSpace(incoming)
	if trimmed == "" {
		return existingEncrypted, existingMasked, nil
	}
	enc, err := c.Encrypt(trimmed)
	if err != nil {
		return "", "", err
	}
	return enc, MaskAPIKey(trimmed), nil
}
