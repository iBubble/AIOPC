package handlers_clip_ops

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
)

// WeChatCallbackXML 解析企业微信加密或明文回调 XML 包。
type WeChatCallbackXML struct {
	XMLName      xml.Name `xml:"xml"`
	ToUserName   string   `xml:"ToUserName"`
	FromUserName string   `xml:"FromUserName"`
	CreateTime   int64    `xml:"CreateTime"`
	MsgType      string   `xml:"MsgType"`
	Content      string   `xml:"Content"`
	Event        string   `xml:"Event"`
	Token        string   `xml:"Token"`
	OpenKfID     string   `xml:"OpenKfId"`
	Encrypt      string   `xml:"Encrypt"`
	AgentID      string   `xml:"AgentID"`
	MsgID        string   `xml:"MsgId"`
}

// WeChatEncryptedReplyXML 企业微信被动加密回包标准 XML 结构。
type WeChatEncryptedReplyXML struct {
	XMLName      xml.Name `xml:"xml"`
	Encrypt      cdataStr `xml:"Encrypt"`
	MsgSignature cdataStr `xml:"MsgSignature"`
	TimeStamp    string   `xml:"TimeStamp"`
	Nonce        cdataStr `xml:"Nonce"`
}

type cdataStr struct {
	Value string `xml:",cdata"`
}

// computeWeChatSignature 计算企业微信 SHA1 签名（token/timestamp/nonce/encrypt 字典序拼接）。
func computeWeChatSignature(token, timestamp, nonce, encrypt string) string {
	parts := []string{token, timestamp, nonce}
	if encrypt != "" {
		parts = append(parts, encrypt)
	}
	sort.Strings(parts)
	h := sha1.Sum([]byte(strings.Join(parts, "")))
	return hex.EncodeToString(h[:])
}

// verifyWeChatSignature 校验企业微信回调 msg_signature。
func verifyWeChatSignature(token, timestamp, nonce, encrypt, msgSignature string) bool {
	if token == "" || msgSignature == "" {
		return false
	}
	expected := computeWeChatSignature(token, timestamp, nonce, encrypt)
	return strings.EqualFold(expected, strings.TrimSpace(msgSignature))
}

func decodeWeChatAESKey(encodingAESKey string) ([]byte, error) {
	k := strings.TrimSpace(encodingAESKey)
	if len(k) != 43 {
		return nil, fmt.Errorf("EncodingAESKey 长度必须为 43 位，当前为 %d 位", len(k))
	}
	key, err := base64.StdEncoding.DecodeString(k + "=")
	if err != nil || len(key) != 32 {
		return nil, errors.New("EncodingAESKey Base64 解码失败，无法得到 32 字节 AES 密钥")
	}
	return key, nil
}

// decryptWeChatAES 按企业微信官方协议（AES-256-CBC + PKCS#7 32 字节填充）解密消息密文。
func decryptWeChatAES(encodingAESKey, cipherB64, expectedReceiveID string) ([]byte, string, error) {
	aesKey, err := decodeWeChatAESKey(encodingAESKey)
	if err != nil {
		return nil, "", err
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(cipherB64))
	if err != nil {
		return nil, "", fmt.Errorf("密文 Base64 解码失败: %w", err)
	}
	if len(raw) == 0 || len(raw)%aes.BlockSize != 0 {
		return nil, "", errors.New("密文长度不是 AES 块大小的整数倍")
	}
	block, err := aes.NewCipher(aesKey)
	if err != nil {
		return nil, "", err
	}
	plain := make([]byte, len(raw))
	cipher.NewCBCDecrypter(block, aesKey[:aes.BlockSize]).CryptBlocks(plain, raw)

	// 去除企业微信 PKCS#7 (blockSize=32) 填充
	pad := int(plain[len(plain)-1])
	if pad < 1 || pad > 32 || pad > len(plain) {
		return nil, "", errors.New("PKCS#7 填充长度非法")
	}
	for i := len(plain) - pad; i < len(plain); i++ {
		if int(plain[i]) != pad {
			return nil, "", errors.New("PKCS#7 填充字节校验失败")
		}
	}
	unpadded := plain[:len(plain)-pad]
	if len(unpadded) < 20 {
		return nil, "", errors.New("解密后明文长度不足 20 字节头")
	}
	msgLen := int(binary.BigEndian.Uint32(unpadded[16:20]))
	if msgLen < 0 || 20+msgLen > len(unpadded) {
		return nil, "", errors.New("解密后消息长度字段越界")
	}
	msgBytes := unpadded[20 : 20+msgLen]
	receiveID := string(unpadded[20+msgLen:])
	if expectedReceiveID != "" && receiveID != "" && receiveID != expectedReceiveID {
		return nil, receiveID, fmt.Errorf("ReceiveID 不匹配: 期望 %s, 实际 %s", expectedReceiveID, receiveID)
	}
	return msgBytes, receiveID, nil
}

// encryptWeChatAES 按企业微信官方协议加密响应明文并返回 Base64 密文。
func encryptWeChatAES(encodingAESKey string, plainMsg []byte, receiveID string) (string, error) {
	aesKey, err := decodeWeChatAESKey(encodingAESKey)
	if err != nil {
		return "", err
	}
	random16 := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, random16); err != nil {
		return "", err
	}
	var buf bytes.Buffer
	buf.Write(random16)
	var lenBuf [4]byte
	binary.BigEndian.PutUint32(lenBuf[:], uint32(len(plainMsg)))
	buf.Write(lenBuf[:])
	buf.Write(plainMsg)
	buf.WriteString(receiveID)

	// 企业微信 PKCS#7 32 字节块填充
	pad := 32 - (buf.Len() % 32)
	if pad == 0 {
		pad = 32
	}
	buf.Write(bytes.Repeat([]byte{byte(pad)}, pad))

	raw := buf.Bytes()
	block, err := aes.NewCipher(aesKey)
	if err != nil {
		return "", err
	}
	out := make([]byte, len(raw))
	cipher.NewCBCEncrypter(block, aesKey[:aes.BlockSize]).CryptBlocks(out, raw)
	return base64.StdEncoding.EncodeToString(out), nil
}
