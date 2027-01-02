package sms

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"
)

// 蓝队云短信接口默认配置（密钥须通过环境变量 SMS_ACCESS_KEY_ID / SMS_ACCESS_KEY_SECRET 注入）
const (
	DefaultAccessKeyID     = ""
	DefaultAccessKeySecret = ""
	DefaultEndpoint        = "apisms.landui.com"
	DefaultSignName        = "安宁尽览人力资源"
	DefaultTemplateCode    = "7281"
	DefaultParamName       = "code"
	smsHTTPTimeout         = 10 * time.Second
)

var phoneRegexp = regexp.MustCompile(`^1[3-9]\d{9}$`)

// Config 定义蓝队云短信调用配置。
type Config struct {
	AccessKeyID       string
	AccessKeySecret   string
	Endpoint          string
	SignName          string
	TemplateCode      string
	ResetTemplateCode string
	ParamName         string
}

// DefaultConfig 返回与 docs/sms.go 一致的默认配置。
func DefaultConfig() Config {
	return Config{
		AccessKeyID:     DefaultAccessKeyID,
		AccessKeySecret: DefaultAccessKeySecret,
		Endpoint:        DefaultEndpoint,
		SignName:        DefaultSignName,
		TemplateCode:    DefaultTemplateCode,
		ParamName:       DefaultParamName,
	}
}

// IsValidPhone 校验中国大陆 11 位手机号码格式。
func IsValidPhone(phone string) bool {
	return phoneRegexp.MatchString(strings.TrimSpace(phone))
}

// MaskPhone 脱敏显示手机号（如 138****1234）。
func MaskPhone(phone string) string {
	p := strings.TrimSpace(phone)
	if len(p) != 11 {
		return "***"
	}
	return p[:3] + "****" + p[7:]
}

// HashPhone 计算手机号 SHA-256 摘要，用作缓存键避免直接暴露明文号码。
func HashPhone(phone string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(phone)))
	return hex.EncodeToString(sum[:])
}

// GenerateCode 生成 6 位安全随机数字短信验证码。
func GenerateCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

// LanduiSendSms 通过 HTTP RPC 协议（HMAC-SHA1 签名）调用蓝队云短信 SendSms 接口。
func LanduiSendSms(ctx context.Context, cfg Config, phoneNumbers, signName, templateCode string, templateParam map[string]string) (int, error, string) {
	if strings.TrimSpace(cfg.AccessKeyID) == "" || strings.TrimSpace(cfg.AccessKeySecret) == "" {
		return http.StatusInternalServerError, fmt.Errorf("未配置蓝队云短信密钥（SMS_ACCESS_KEY_ID / SMS_ACCESS_KEY_SECRET）"), ""
	}
	if strings.TrimSpace(phoneNumbers) == "" {
		return http.StatusBadRequest, fmt.Errorf("接收手机号不能为空"), ""
	}
	if strings.TrimSpace(templateCode) == "" {
		return http.StatusBadRequest, fmt.Errorf("未配置短信模板编号"), ""
	}
	if strings.TrimSpace(signName) == "" {
		signName = DefaultSignName
	}
	var templateParamStr string
	if len(templateParam) > 0 {
		b, err := json.Marshal(templateParam)
		if err != nil {
			return http.StatusInternalServerError, fmt.Errorf("模板参数序列化失败: %w", err), ""
		}
		templateParamStr = string(b)
	}
	nonceBytes := make([]byte, 16)
	_, _ = rand.Read(nonceBytes)
	params := map[string]string{
		"AccessKeyId": cfg.AccessKeyID, "Action": "SendSms", "Format": "JSON",
		"PhoneNumbers": phoneNumbers, "SignName": signName, "SignatureMethod": "HMAC-SHA1",
		"SignatureNonce": hex.EncodeToString(nonceBytes), "SignatureVersion": "1.0",
		"TemplateCode": templateCode, "Timestamp": time.Now().UTC().Format("2006-01-02T15:04:05Z"),
		"Version": "2017-05-25",
	}
	if templateParamStr != "" {
		params["TemplateParam"] = templateParamStr
	}
	canonicalQuery := buildCanonicalQuery(params)
	stringToSign := "POST&" + specialURLEncode("/") + "&" + specialURLEncode(canonicalQuery)
	mac := hmac.New(sha1.New, []byte(cfg.AccessKeySecret+"&"))
	mac.Write([]byte(stringToSign))
	signature := base64.StdEncoding.EncodeToString(mac.Sum(nil))

	endpoint := strings.TrimSpace(cfg.Endpoint)
	if endpoint == "" {
		endpoint = DefaultEndpoint
	}
	baseURL := endpoint
	if !strings.HasPrefix(baseURL, "http://") && !strings.HasPrefix(baseURL, "https://") {
		baseURL = "https://" + baseURL
	}
	reqURL := strings.TrimRight(baseURL, "/") + "/?Signature=" + specialURLEncode(signature) + "&" + canonicalQuery
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, reqURL, nil)
	if err != nil {
		return http.StatusInternalServerError, fmt.Errorf("构造短信请求失败: %w", err), ""
	}
	req.Header.Set("Accept", "application/json")
	slog.Info("调用蓝队云短信发送接口", "endpoint", endpoint, "template_code", templateCode, "phone", MaskPhone(phoneNumbers))

	resp, err := (&http.Client{Timeout: smsHTTPTimeout}).Do(req)
	if err != nil {
		slog.Error("请求蓝队云短信接口网络异常", "phone", MaskPhone(phoneNumbers), "error", err)
		return http.StatusBadGateway, fmt.Errorf("请求蓝队云短信接口失败: %w", err), ""
	}
	defer resp.Body.Close()

	bodyBytes, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return http.StatusBadGateway, fmt.Errorf("读取短信接口响应失败: %w", err), ""
	}
	var result struct {
		Code      string `json:"Code"`
		Message   string `json:"Message"`
		BizId     string `json:"BizId"`
		RequestId string `json:"RequestId"`
	}
	if err := json.Unmarshal(bodyBytes, &result); err != nil {
		return resp.StatusCode, fmt.Errorf("解析短信接口响应失败(HTTP %d): %s", resp.StatusCode, string(bodyBytes)), string(bodyBytes)
	}
	detail := fmt.Sprintf("Code=%s, Message=%s, BizId=%s, RequestId=%s", result.Code, result.Message, result.BizId, result.RequestId)
	if !strings.EqualFold(result.Code, "OK") {
		slog.Warn("蓝队云短信返回失败", "phone", MaskPhone(phoneNumbers), "detail", detail)
		return http.StatusBadGateway, fmt.Errorf("蓝队云短信发送失败: %s", detail), detail
	}
	return http.StatusOK, nil, detail
}

func buildCanonicalQuery(params map[string]string) string {
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, specialURLEncode(k)+"="+specialURLEncode(params[k]))
	}
	return strings.Join(parts, "&")
}

func specialURLEncode(s string) string {
	encoded := url.QueryEscape(s)
	encoded = strings.ReplaceAll(encoded, "+", "%20")
	encoded = strings.ReplaceAll(encoded, "*", "%2A")
	encoded = strings.ReplaceAll(encoded, "%7E", "~")
	return encoded
}
