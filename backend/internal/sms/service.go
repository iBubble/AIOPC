package sms

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	// CodeTTL 为短信验证码有效时长（5 分钟）。
	CodeTTL = 5 * time.Minute
	// CooldownTTL 为同一手机号发送冷却时间（60 秒）。
	CooldownTTL = 60 * time.Second
	// MaxAttempts 为同一验证码最多允许的连续错误校验次数。
	MaxAttempts = 5
	// IPHourlyLimit 为单客户端 IP 每小时最多允许触发注册短信次数。
	IPHourlyLimit = 20
)

var (
	ErrInvalidPhone  = errors.New("请输入正确的 11 位手机号码")
	ErrCooldown      = errors.New("短信发送过于频繁，请 60 秒后再试")
	ErrIPRateLimited = errors.New("当前网络请求短信验证码过于频繁，请稍后再试")
	ErrSendFailed    = errors.New("短信发送失败，请稍后重试")
)

type smsRecord struct {
	Code     string `json:"code"`
	Attempts int    `json:"attempts"`
}

type memEntry struct {
	val       string
	expiresAt time.Time
}

// SenderFunc 为底层短信发送回调，默认对接蓝队云 LanduiSendSms。
type SenderFunc func(ctx context.Context, cfg Config, phoneNumbers, signName, templateCode string, templateParam map[string]string) (int, error, string)

// Service 提供注册短信验证码发送、防刷限流与校验能力（优先 Redis，支持内存降级）。
type Service struct {
	cfg    Config
	rdb    *redis.Client
	sender SenderFunc
	mu     sync.Mutex
	mem    map[string]memEntry
}

// NewService 初始化短信验证码服务。
func NewService(cfg Config, rdb *redis.Client) *Service {
	def := DefaultConfig()
	if strings.TrimSpace(cfg.AccessKeyID) == "" {
		cfg.AccessKeyID = def.AccessKeyID
	}
	if strings.TrimSpace(cfg.AccessKeySecret) == "" {
		cfg.AccessKeySecret = def.AccessKeySecret
	}
	if strings.TrimSpace(cfg.Endpoint) == "" {
		cfg.Endpoint = def.Endpoint
	}
	if strings.TrimSpace(cfg.SignName) == "" {
		cfg.SignName = def.SignName
	}
	if strings.TrimSpace(cfg.TemplateCode) == "" {
		cfg.TemplateCode = def.TemplateCode
	}
	if strings.TrimSpace(cfg.ParamName) == "" {
		cfg.ParamName = def.ParamName
	}
	return &Service{
		cfg:    cfg,
		rdb:    rdb,
		sender: LanduiSendSms,
		mem:    make(map[string]memEntry),
	}
}

// SetSenderForTest 替换底层发送回调（仅供单元测试拦截使用）。
func (s *Service) SetSenderForTest(fn SenderFunc) {
	if fn != nil {
		s.sender = fn
	}
}

func (s *Service) getKey(ctx context.Context, key string) (string, bool) {
	if s.rdb != nil {
		val, err := s.rdb.Get(ctx, key).Result()
		if err == nil {
			return val, true
		}
		if errors.Is(err, redis.Nil) {
			return "", false
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	ent, ok := s.mem[key]
	if !ok {
		return "", false
	}
	if time.Now().After(ent.expiresAt) {
		delete(s.mem, key)
		return "", false
	}
	return ent.val, true
}

func (s *Service) setKey(ctx context.Context, key, val string, ttl time.Duration) {
	if s.rdb != nil {
		if err := s.rdb.Set(ctx, key, val, ttl).Err(); err == nil {
			return
		}
	}
	s.mu.Lock()
	s.mem[key] = memEntry{val: val, expiresAt: time.Now().Add(ttl)}
	s.mu.Unlock()
}

func (s *Service) delKey(ctx context.Context, key string) {
	if s.rdb != nil {
		_ = s.rdb.Del(ctx, key).Err()
	}
	s.mu.Lock()
	delete(s.mem, key)
	s.mu.Unlock()
}

func (s *Service) incrAndCheckLimit(ctx context.Context, key string, window time.Duration, limit int) bool {
	if s.rdb != nil {
		cnt, err := s.rdb.Incr(ctx, key).Result()
		if err == nil {
			if cnt == 1 {
				_ = s.rdb.Expire(ctx, key, window).Err()
			}
			return cnt <= int64(limit)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	ent, ok := s.mem[key]
	cnt := 0
	exp := now.Add(window)
	if ok && now.Before(ent.expiresAt) {
		_, _ = fmt.Sscanf(ent.val, "%d", &cnt)
		exp = ent.expiresAt
	}
	cnt++
	s.mem[key] = memEntry{val: fmt.Sprintf("%d", cnt), expiresAt: exp}
	return cnt <= limit
}

func (s *Service) checkAndIncrIPRate(ctx context.Context, clientIP string) bool {
	ip := strings.TrimSpace(clientIP)
	if ip == "" {
		return true
	}
	return s.incrAndCheckLimit(ctx, "opc:sms:ip:"+ip, time.Hour, IPHourlyLimit)
}

// SendRegisterCode 发送新用户注册短信验证码，返回冷却秒数与有效秒数。
func (s *Service) SendRegisterCode(ctx context.Context, phone, clientIP string) (int, int, error) {
	phone = strings.TrimSpace(phone)
	if !IsValidPhone(phone) {
		return 0, 0, ErrInvalidPhone
	}
	hash := HashPhone(phone)
	cdKey := "opc:sms:reg:cd:" + hash
	if _, exists := s.getKey(ctx, cdKey); exists {
		return 0, 0, ErrCooldown
	}
	if !s.checkAndIncrIPRate(ctx, clientIP) {
		return 0, 0, ErrIPRateLimited
	}
	code, err := GenerateCode()
	if err != nil {
		return 0, 0, fmt.Errorf("生成短信验证码失败: %w", err)
	}
	paramKey := s.cfg.ParamName
	if paramKey == "" {
		paramKey = DefaultParamName
	}
	_, sendErr, detail := s.sender(ctx, s.cfg, phone, s.cfg.SignName, s.cfg.TemplateCode, map[string]string{paramKey: code})
	if sendErr != nil {
		slog.Error("注册短信发送失败", "phone", MaskPhone(phone), "error", sendErr, "detail", detail)
		return 0, 0, fmt.Errorf("%w: %v", ErrSendFailed, sendErr)
	}
	raw, _ := json.Marshal(smsRecord{Code: code, Attempts: 0})
	s.setKey(ctx, "opc:sms:reg:code:"+hash, string(raw), CodeTTL)
	s.setKey(ctx, cdKey, "1", CooldownTTL)
	slog.Info("注册短信发送成功", "phone", MaskPhone(phone), "detail", detail)
	return int(CooldownTTL.Seconds()), int(CodeTTL.Seconds()), nil
}

// VerifyRegisterCode 校验注册短信验证码（单次有效，最多允许 5 次错误尝试）。
func (s *Service) VerifyRegisterCode(ctx context.Context, phone, inputCode string) bool {
	phone = strings.TrimSpace(phone)
	inputCode = strings.TrimSpace(inputCode)
	if !IsValidPhone(phone) || len(inputCode) != 6 {
		return false
	}
	codeKey := "opc:sms:reg:code:" + HashPhone(phone)
	raw, ok := s.getKey(ctx, codeKey)
	if !ok {
		return false
	}
	var rec smsRecord
	if err := json.Unmarshal([]byte(raw), &rec); err != nil || rec.Code == "" {
		s.delKey(ctx, codeKey)
		return false
	}
	if subtle.ConstantTimeCompare([]byte(rec.Code), []byte(inputCode)) == 1 {
		s.delKey(ctx, codeKey)
		return true
	}
	rec.Attempts++
	if rec.Attempts >= MaxAttempts {
		s.delKey(ctx, codeKey)
	} else if updated, err := json.Marshal(rec); err == nil {
		s.setKey(ctx, codeKey, string(updated), CodeTTL)
	}
	return false
}
