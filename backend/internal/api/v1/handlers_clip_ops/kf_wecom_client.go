package handlers_clip_ops

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
)

const (
	defaultWecomAPIBaseURL = "https://qyapi.weixin.qq.com/cgi-bin"
	wecomMaxTextBytes      = 2048
)

var (
	wecomBaseURLMu       sync.RWMutex
	wecomBaseURLOverride string

	wecomMemTokenMu sync.RWMutex
	wecomMemTokens  = map[string]wecomTokenEntry{}

	wecomRefreshMu sync.Mutex
)

const wecomMemTokenMaxEntries = 512

type wecomTokenEntry struct {
	Token     string
	ExpiresAt time.Time
	UpdatedAt time.Time
}

// setWecomMemTokenLocked 写入内存企微 token 缓存并清理过期/超容(LRU)条目。
func setWecomMemTokenLocked(key string, entry wecomTokenEntry) {
	now := time.Now()
	entry.UpdatedAt = now
	for k, v := range wecomMemTokens {
		if !now.Before(v.ExpiresAt) {
			delete(wecomMemTokens, k)
		}
	}
	for len(wecomMemTokens) >= wecomMemTokenMaxEntries {
		if _, exists := wecomMemTokens[key]; exists {
			break
		}
		var oldestKey string
		var oldestAt time.Time
		for k, v := range wecomMemTokens {
			if oldestKey == "" || v.UpdatedAt.Before(oldestAt) {
				oldestKey = k
				oldestAt = v.UpdatedAt
			}
		}
		if oldestKey == "" {
			break
		}
		delete(wecomMemTokens, oldestKey)
	}
	wecomMemTokens[key] = entry
}

// setWecomAPIBaseURLForTest 允许单测并发安全地注入 Mock 企微 API 地址，并返回恢复函数。
func setWecomAPIBaseURLForTest(baseURL string) func() {
	wecomBaseURLMu.Lock()
	prev := wecomBaseURLOverride
	wecomBaseURLOverride = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	wecomBaseURLMu.Unlock()
	return func() {
		wecomBaseURLMu.Lock()
		wecomBaseURLOverride = prev
		wecomBaseURLMu.Unlock()
	}
}

func resolveWecomBaseURL(custom string) string {
	if c := strings.TrimRight(strings.TrimSpace(custom), "/"); c != "" {
		return c
	}
	wecomBaseURLMu.RLock()
	ov := wecomBaseURLOverride
	wecomBaseURLMu.RUnlock()
	if ov != "" {
		return ov
	}
	return defaultWecomAPIBaseURL
}

// WecomAPIError 表示企业微信接口返回的业务错误码与提示。
type WecomAPIError struct {
	ErrCode int
	ErrMsg  string
}

func (e *WecomAPIError) Error() string {
	return fmt.Sprintf("企业微信接口错误 (%d): %s", e.ErrCode, e.ErrMsg)
}

func isWecomTokenExpiredErr(code int) bool {
	return code == 40014 || code == 42001 || code == 40001
}

type flexBool bool

func (b *flexBool) UnmarshalJSON(data []byte) error {
	s := strings.TrimSpace(string(data))
	switch s {
	case "true", "1":
		*b = true
	case "false", "0", "", "null":
		*b = false
	default:
		var num float64
		if err := json.Unmarshal(data, &num); err == nil {
			*b = num != 0
			return nil
		}
		var bv bool
		if err := json.Unmarshal(data, &bv); err != nil {
			return err
		}
		*b = flexBool(bv)
	}
	return nil
}

// WecomSyncMsgRequest 对应 POST /cgi-bin/kf/sync_msg 请求体。
type WecomSyncMsgRequest struct {
	Cursor      string `json:"cursor"`
	Token       string `json:"token,omitempty"`
	Limit       int    `json:"limit"`
	VoiceFormat int    `json:"voice_format"`
	OpenKfID    string `json:"open_kfid,omitempty"`
}

// WecomSyncMessage 对应企微 sync_msg 返回的单条客服消息。
type WecomSyncMessage struct {
	MsgID          string `json:"msgid"`
	OpenKfID       string `json:"open_kfid"`
	ExternalUserID string `json:"external_userid"`
	SendTime       int64  `json:"send_time"`
	Origin         int    `json:"origin"`
	ServicerUserID string `json:"servicer_userid"`
	MsgType        string `json:"msgtype"`
	Text           struct {
		Content string `json:"content"`
	} `json:"text"`
	Image struct {
		MediaID string `json:"media_id"`
	} `json:"image"`
	Voice struct {
		MediaID string `json:"media_id"`
	} `json:"voice"`
	Video struct {
		MediaID string `json:"media_id"`
	} `json:"video"`
	File struct {
		MediaID string `json:"media_id"`
	} `json:"file"`
	Location struct {
		Latitude  float64 `json:"latitude"`
		Longitude float64 `json:"longitude"`
		Name      string  `json:"name"`
		Address   string  `json:"address"`
	} `json:"location"`
	Link struct {
		Title  string `json:"title"`
		Desc   string `json:"desc"`
		URL    string `json:"url"`
		PicURL string `json:"pic_url"`
	} `json:"link"`
	BusinessCard struct {
		UserID string `json:"userid"`
	} `json:"business_card"`
	Event struct {
		EventType      string `json:"event_type"`
		OpenKfID       string `json:"open_kfid"`
		ExternalUserID string `json:"external_userid"`
		FailMsgID      string `json:"fail_msgid"`
		FailType       int    `json:"fail_type"`
	} `json:"event"`
}

// WecomSyncMsgResponse 对应 POST /cgi-bin/kf/sync_msg 响应体。
type WecomSyncMsgResponse struct {
	ErrCode    int                `json:"errcode"`
	ErrMsg     string             `json:"errmsg"`
	NextCursor string             `json:"next_cursor"`
	HasMore    flexBool           `json:"has_more"`
	MsgList    []WecomSyncMessage `json:"msg_list"`
}

// WecomSendMsgResponse 对应 POST /cgi-bin/kf/send_msg 响应体。
type WecomSendMsgResponse struct {
	ErrCode int    `json:"errcode"`
	ErrMsg  string `json:"errmsg"`
	MsgID   string `json:"msgid"`
}

// WecomKFClient 封装企业微信客服官方协议客户端（Token 缓存、自动刷新重试、sync_msg、send_msg）。
type WecomKFClient struct {
	deps       *common.Deps
	baseURL    string
	httpClient *http.Client
}

// NewWecomKFClient 创建企微客服协议客户端，支持注入测试 Mock BaseURL。
func NewWecomKFClient(d *common.Deps, customBaseURL string) *WecomKFClient {
	return &WecomKFClient{
		deps:       d,
		baseURL:    customBaseURL,
		httpClient: &http.Client{Timeout: 15 * time.Second},
	}
}

func wecomTokenCacheKey(baseURL, corpID, secret string) string {
	sum := sha256.Sum256([]byte(baseURL + "|" + corpID + "|" + secret))
	return hex.EncodeToString(sum[:12])
}

func (c *WecomKFClient) effectiveBaseURL() string {
	return resolveWecomBaseURL(c.baseURL)
}

// InvalidateAccessToken 清理内存与 Redis 中的企微 access_token 缓存。
func (c *WecomKFClient) InvalidateAccessToken(ctx context.Context, corpID, secret string) {
	key := wecomTokenCacheKey(c.effectiveBaseURL(), corpID, secret)
	wecomMemTokenMu.Lock()
	delete(wecomMemTokens, key)
	wecomMemTokenMu.Unlock()
	if c.deps != nil && c.deps.Redis != nil {
		_ = c.deps.Redis.Del(ctx, "opc:wecom:kf_token:"+key).Err()
	}
}

// GetAccessToken 读取内存/Redis 缓存的企微 access_token，失效或强制刷新时请求 /gettoken。
func (c *WecomKFClient) GetAccessToken(ctx context.Context, corpID, secret string, forceRefresh bool) (string, error) {
	corpID = strings.TrimSpace(corpID)
	secret = strings.TrimSpace(secret)
	if corpID == "" || secret == "" {
		return "", errors.New("企业微信 CorpID 或 Secret 尚未配置")
	}
	base := c.effectiveBaseURL()
	key := wecomTokenCacheKey(base, corpID, secret)
	redisKey := "opc:wecom:kf_token:" + key

	if !forceRefresh {
		wecomMemTokenMu.RLock()
		entry, ok := wecomMemTokens[key]
		wecomMemTokenMu.RUnlock()
		if ok && entry.Token != "" && time.Now().Add(60*time.Second).Before(entry.ExpiresAt) {
			return entry.Token, nil
		}
		if c.deps != nil && c.deps.Redis != nil {
			if tok, err := c.deps.Redis.Get(ctx, redisKey).Result(); err == nil && strings.TrimSpace(tok) != "" {
				wecomMemTokenMu.Lock()
				setWecomMemTokenLocked(key, wecomTokenEntry{Token: tok, ExpiresAt: time.Now().Add(5 * time.Minute)})
				wecomMemTokenMu.Unlock()
				return tok, nil
			}
		}
	}

	wecomRefreshMu.Lock()
	defer wecomRefreshMu.Unlock()
	if !forceRefresh {
		wecomMemTokenMu.RLock()
		entry, ok := wecomMemTokens[key]
		wecomMemTokenMu.RUnlock()
		if ok && entry.Token != "" && time.Now().Add(60*time.Second).Before(entry.ExpiresAt) {
			return entry.Token, nil
		}
	}

	u := base + "/gettoken?corpid=" + url.QueryEscape(corpID) + "&corpsecret=" + url.QueryEscape(secret)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("请求企微 gettoken 失败: %w", err)
	}
	defer resp.Body.Close()

	var parsed struct {
		ErrCode     int    `json:"errcode"`
		ErrMsg      string `json:"errmsg"`
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&parsed); err != nil {
		return "", fmt.Errorf("解析企微 gettoken 响应失败: %w", err)
	}
	if parsed.ErrCode != 0 || strings.TrimSpace(parsed.AccessToken) == "" {
		return "", &WecomAPIError{ErrCode: parsed.ErrCode, ErrMsg: parsed.ErrMsg}
	}

	ttlSec := parsed.ExpiresIn
	if ttlSec <= 0 {
		ttlSec = 7200
	}
	if ttlSec > 120 {
		ttlSec -= 60
	}
	ttl := time.Duration(ttlSec) * time.Second
	wecomMemTokenMu.Lock()
	setWecomMemTokenLocked(key, wecomTokenEntry{Token: parsed.AccessToken, ExpiresAt: time.Now().Add(ttl)})
	wecomMemTokenMu.Unlock()
	if c.deps != nil && c.deps.Redis != nil {
		_ = c.deps.Redis.Set(ctx, redisKey, parsed.AccessToken, ttl).Err()
	}
	return parsed.AccessToken, nil
}

func (c *WecomKFClient) doPostWithTokenRetry(ctx context.Context, corpID, secret, apiPath string, reqBody, out any) error {
	for attempt := 0; attempt < 2; attempt++ {
		tok, err := c.GetAccessToken(ctx, corpID, secret, attempt > 0)
		if err != nil {
			return err
		}
		raw, err := json.Marshal(reqBody)
		if err != nil {
			return err
		}
		endpoint := c.effectiveBaseURL() + "/" + strings.TrimLeft(apiPath, "/") + "?access_token=" + url.QueryEscape(tok)
		httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
		if err != nil {
			return err
		}
		httpReq.Header.Set("Content-Type", "application/json")
		resp, err := c.httpClient.Do(httpReq)
		if err != nil {
			return fmt.Errorf("请求企微 %s 失败: %w", apiPath, err)
		}
		bodyBytes, readErr := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		_ = resp.Body.Close()
		if readErr != nil {
			return fmt.Errorf("读取企微 %s 响应失败: %w", apiPath, readErr)
		}
		if resp.StatusCode >= 400 {
			return fmt.Errorf("企微 %s HTTP 状态异常: %d", apiPath, resp.StatusCode)
		}
		var errMeta struct {
			ErrCode int    `json:"errcode"`
			ErrMsg  string `json:"errmsg"`
		}
		if err := json.Unmarshal(bodyBytes, &errMeta); err != nil {
			return fmt.Errorf("解析企微 %s 响应 JSON 失败: %w", apiPath, err)
		}
		if isWecomTokenExpiredErr(errMeta.ErrCode) && attempt == 0 {
			c.InvalidateAccessToken(ctx, corpID, secret)
			continue
		}
		if errMeta.ErrCode != 0 {
			return &WecomAPIError{ErrCode: errMeta.ErrCode, ErrMsg: errMeta.ErrMsg}
		}
		if out != nil {
			if err := json.Unmarshal(bodyBytes, out); err != nil {
				return fmt.Errorf("解码企微 %s 数据失败: %w", apiPath, err)
			}
		}
		return nil
	}
	return errors.New("企微接口调用重试耗尽")
}

// SyncMsg 调用 POST /cgi-bin/kf/sync_msg 分页拉取企业微信客服消息。
func (c *WecomKFClient) SyncMsg(ctx context.Context, corpID, secret string, req WecomSyncMsgRequest) (*WecomSyncMsgResponse, error) {
	if req.Limit <= 0 || req.Limit > 1000 {
		req.Limit = 1000
	}
	var res WecomSyncMsgResponse
	if err := c.doPostWithTokenRetry(ctx, corpID, secret, "kf/sync_msg", req, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// SendTextMsg 调用 POST /cgi-bin/kf/send_msg 向企微客户真实发送文本消息（含 UTF-8 2048B 截断与 msgid 幂等）。
func (c *WecomKFClient) SendTextMsg(ctx context.Context, corpID, secret, externalUserID, openKfID, content, msgID string) (*WecomSendMsgResponse, error) {
	safeText := cleanAndTruncateWecomText(content, wecomMaxTextBytes)
	if safeText == "" {
		return nil, errors.New("发送消息内容不能为空")
	}
	if strings.TrimSpace(externalUserID) == "" || strings.TrimSpace(openKfID) == "" {
		return nil, errors.New("缺少 external_userid 或 open_kfid，无法发送企微消息")
	}
	payload := map[string]any{
		"touser":    strings.TrimSpace(externalUserID),
		"open_kfid": strings.TrimSpace(openKfID),
		"msgtype":   "text",
		"text":      map[string]string{"content": safeText},
	}
	if cleanID := sanitizeWecomMsgID(msgID); cleanID != "" {
		payload["msgid"] = cleanID
	}
	var res WecomSendMsgResponse
	if err := c.doPostWithTokenRetry(ctx, corpID, secret, "kf/send_msg", payload, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// cleanAndTruncateWecomText 清洗控制字符并复用 truncateUTF8Bytes 安全截断至指定字节上限。
func cleanAndTruncateWecomText(raw string, maxBytes int) string {
	cleaned := strings.ReplaceAll(raw, "\x00", "")
	cleaned = strings.ReplaceAll(cleaned, "\r\n", "\n")
	cleaned = strings.ReplaceAll(cleaned, "\r", "\n")
	cleaned = strings.TrimSpace(cleaned)
	return strings.TrimSpace(truncateUTF8Bytes(cleaned, maxBytes))
}

func sanitizeWecomMsgID(raw string) string {
	var sb strings.Builder
	for _, r := range raw {
		if (r >= '0' && r <= '9') || (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || r == '_' || r == '-' {
			sb.WriteRune(r)
			if sb.Len() >= 32 {
				break
			}
		}
	}
	return sb.String()
}

// normalizedWecomMsg 表示归一化后的企微消息，可直接入库 kf_messages。
type normalizedWecomMsg struct {
	ExternalMsgID  string
	OpenKfID       string
	ExternalUserID string
	Direction      string
	Source         string
	MsgType        string
	Content        string
	SendTime       time.Time
	RawPayload     map[string]any
}

func normalizeWecomSyncMessage(m WecomSyncMessage) normalizedWecomMsg {
	direction := "outbound"
	source := "system"
	switch m.Origin {
	case 3:
		direction = "inbound"
		source = "customer"
	case 5:
		direction = "outbound"
		source = "human_agent"
	}

	openKfID := strings.TrimSpace(m.OpenKfID)
	if openKfID == "" {
		openKfID = strings.TrimSpace(m.Event.OpenKfID)
	}
	extUID := strings.TrimSpace(m.ExternalUserID)
	if extUID == "" {
		extUID = strings.TrimSpace(m.Event.ExternalUserID)
	}
	if extUID == "" && m.Origin == 4 && openKfID != "" {
		extUID = "__system__"
	}

	msgType := strings.TrimSpace(m.MsgType)
	if msgType == "" {
		msgType = "unknown"
	}

	content := ""
	switch msgType {
	case "text":
		content = strings.TrimSpace(m.Text.Content)
	case "location":
		parts := make([]string, 0, 2)
		if s := strings.TrimSpace(m.Location.Name); s != "" {
			parts = append(parts, s)
		}
		if s := strings.TrimSpace(m.Location.Address); s != "" {
			parts = append(parts, s)
		}
		content = strings.Join(parts, " · ")
	case "link":
		parts := make([]string, 0, 3)
		for _, s := range []string{m.Link.Title, m.Link.Desc, m.Link.URL} {
			if t := strings.TrimSpace(s); t != "" {
				parts = append(parts, t)
			}
		}
		content = strings.Join(parts, "\n")
	case "business_card":
		content = strings.TrimSpace(m.BusinessCard.UserID)
	case "image":
		content = "[图片]"
	case "voice":
		content = "[语音]"
	case "video":
		content = "[视频]"
	case "file":
		content = "[文件]"
	case "event":
		if m.Event.EventType != "" {
			content = "[事件:" + m.Event.EventType + "]"
		}
	}

	sendAt := time.Now()
	if m.SendTime > 0 {
		sendAt = time.Unix(m.SendTime, 0)
	}

	mediaID := firstNonEmptyStr(m.Image.MediaID, m.Voice.MediaID, m.Video.MediaID, m.File.MediaID)
	rawMeta := map[string]any{
		"status":          "received",
		"wechat_origin":   m.Origin,
		"servicer_userid": strings.TrimSpace(m.ServicerUserID),
		"media_id":        mediaID,
		"event_type":      strings.TrimSpace(m.Event.EventType),
		"fail_msgid":      strings.TrimSpace(m.Event.FailMsgID),
		"fail_type":       m.Event.FailType,
	}

	return normalizedWecomMsg{
		ExternalMsgID:  strings.TrimSpace(m.MsgID),
		OpenKfID:       openKfID,
		ExternalUserID: extUID,
		Direction:      direction,
		Source:         source,
		MsgType:        msgType,
		Content:        content,
		SendTime:       sendAt,
		RawPayload:     rawMeta,
	}
}

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if t := strings.TrimSpace(v); t != "" {
			return t
		}
	}
	return ""
}
