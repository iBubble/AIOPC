package handlers_core

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/points"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/google/uuid"
)

func handleMemberPlans(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, _ := security.ClaimsFromContext(r.Context())
		seedActivationCodes(r.Context(), d)

		current := map[string]any{"tier": "free", "points_balance": int64(1000), "valid_until": nil}
		if d.DB != nil && d.DB.Pool != nil {
			var tier string
			var pts int64
			var validUntil *time.Time
			if err := d.DB.Pool.QueryRow(r.Context(), `
				SELECT tier, points_balance, valid_until FROM memberships WHERE user_id=$1
			`, claims.UserID).Scan(&tier, &pts, &validUntil); err == nil {
				current["tier"] = tier
				current["points_balance"] = pts
				current["valid_until"] = validUntil
			}
		}

		plans := []map[string]any{
			{"tier": "free", "name": "创作者免费版", "price_cny": 0, "storage_gb": 100, "monthly_points": 1000, "features": []string{"本地全模态大模型基础配额", "单工作空间素材库 100GB", "基础 AI 智能助手与文生图"}},
			{"tier": "pro", "name": "专业创作版 Pro", "price_cny": 199, "storage_gb": 500, "monthly_points": 5000, "features": []string{"MiniMax-H3 高速视频与数字人优先队列", "电商一键套图与导演分镜全功能", "500GB 空间与无水印高清视频验收"}},
			{"tier": "studio", "name": "工作室旗舰版 Studio", "price_cny": 599, "storage_gb": 2048, "monthly_points": 20000, "features": []string{"多并发异步任务队列与 2TB 素材存储", "全套动效模板剪辑与剪映/OTIO 导出", "微信智能客服与多平台短视频矩阵"}},
			{"tier": "enterprise", "name": "企业私有算力版", "price_cny": 1999, "storage_gb": 10240, "monthly_points": 100000, "features": []string{"独享 8×昇腾 910B4 算力调度与高并发", "自定义品牌白标与企业级安全审计", "专属 API 开放通道与技术支持"}},
		}
		common.OK(w, map[string]any{"current": current, "plans": plans})
	}
}

func handleMemberRedeem(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.DB == nil || d.DB.Pool == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		claims, _ := security.ClaimsFromContext(r.Context())
		var req struct {
			Code string `json:"code"`
		}
		if err := common.DecodeJSON(r, &req); err != nil || strings.TrimSpace(req.Code) == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请输入有效的核销卡密")
			return
		}
		code := strings.ToUpper(strings.TrimSpace(req.Code))
		seedActivationCodes(r.Context(), d)

		tx, err := d.DB.Pool.Begin(r.Context())
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "开启核销事务失败")
			return
		}
		defer func() { _ = tx.Rollback(r.Context()) }()

		var actID, actTier, status string
		var durationDays int
		var bonusPoints int64
		err = tx.QueryRow(r.Context(), `
			SELECT id, tier, duration_days, bonus_points, status
			FROM activation_codes WHERE code=$1 FOR UPDATE
		`, code).Scan(&actID, &actTier, &durationDays, &bonusPoints, &status)
		if errors.Is(err, errNoRows) {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "卡密不存在或输入有误")
			return
		}
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询卡密失败")
			return
		}
		if status != "unused" {
			common.Error(w, http.StatusConflict, common.CodeConflict, "该卡密已被核销或作废")
			return
		}

		var curTier string
		var curPoints int64
		var curValid *time.Time
		if err := tx.QueryRow(r.Context(), `
			SELECT tier, points_balance, valid_until FROM memberships WHERE user_id=$1 FOR UPDATE
		`, claims.UserID).Scan(&curTier, &curPoints, &curValid); err != nil {
			curTier = "free"
			_, _ = tx.Exec(r.Context(), `INSERT INTO memberships(id, user_id, tier, points_balance) VALUES($1,$2,'free',0) ON CONFLICT (user_id) DO NOTHING`, "mem_"+uuid.NewString()[:12], claims.UserID)
		}

		finalTier := curTier
		if tierRank(actTier) >= tierRank(curTier) {
			finalTier = actTier
		}
		baseTime := time.Now()
		if curValid != nil && curValid.After(baseTime) {
			baseTime = *curValid
		}
		newValid := baseTime.AddDate(0, 0, durationDays)
		newPoints := curPoints + bonusPoints

		if _, err := tx.Exec(r.Context(), `
			UPDATE activation_codes SET status='redeemed', redeemed_by=$2, redeemed_at=NOW() WHERE id=$1
		`, actID, claims.UserID); err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "标记卡密已核销失败")
			return
		}
		if _, err := tx.Exec(r.Context(), `
			UPDATE memberships SET tier=$2, valid_until=$3, updated_at=NOW() WHERE user_id=$1
		`, claims.UserID, finalTier, newValid); err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "更新会员权益失败")
			return
		}
		newPoints = curPoints
		if bonusPoints != 0 {
			ptsSvc := d.Points
			if ptsSvc == nil {
				ptsSvc = points.NewService(d.DB.Pool)
			}
			newPoints, err = ptsSvc.AdjustPointsTx(r.Context(), tx, points.AdjustParams{
				UserID:         claims.UserID,
				WorkspaceID:    claims.WorkspaceID,
				ChangeType:     "redeem_code",
				Delta:          bonusPoints,
				RefType:        "activation_code",
				RefID:          actID,
				Reason:         fmt.Sprintf("核销卡密 %s 获赠 %d 积分", code, bonusPoints),
				OperatorUserID: claims.UserID,
				Meta:           map[string]any{"code": code, "tier": actTier, "duration_days": durationDays},
			})
			if err != nil {
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, "记录卡密核销积分流水失败")
				return
			}
		}
		if err := tx.Commit(r.Context()); err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "提交卡密核销失败")
			return
		}
		common.OK(w, map[string]any{
			"redeemed": true, "code": code, "tier": finalTier,
			"added_days": durationDays, "added_points": bonusPoints,
			"points_balance": newPoints, "valid_until": newValid,
		})
	}
}

type wechatBindState struct {
	UserID      string    `json:"user_id"`
	WorkspaceID string    `json:"workspace_id"`
	AppID       string    `json:"appid"`
	RedirectURI string    `json:"redirect_uri"`
	CreatedAt   time.Time `json:"created_at"`
}

type wechatOAuthToken struct {
	AccessToken  string `json:"access_token"`
	ExpiresIn    int    `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
	OpenID       string `json:"openid"`
	UnionID      string `json:"unionid"`
	Scope        string `json:"scope"`
	ErrCode      int    `json:"errcode"`
	ErrMsg       string `json:"errmsg"`
}

type wechatUserProfile struct {
	OpenID     string `json:"openid"`
	Nickname   string `json:"nickname"`
	HeadImgURL string `json:"headimgurl"`
	UnionID    string `json:"unionid"`
	ErrCode    int    `json:"errcode"`
	ErrMsg     string `json:"errmsg"`
}

type wechatStoredOAuth struct {
	OpenID             string `json:"openid"`
	UnionID            string `json:"unionid"`
	Nickname           string `json:"nickname"`
	AvatarURL          string `json:"avatar_url"`
	AccessTokenEnc     string `json:"access_token_enc"`
	RefreshTokenEnc    string `json:"refresh_token_enc"`
	AccessTokenExpires string `json:"access_token_expires_at"`
	ConnectedAt        string `json:"connected_at"`
	RefreshedAt        string `json:"refreshed_at"`
}

var (
	wxStateMu          sync.Mutex
	wxStates           = map[string]wechatBindState{}
	wxTokenMemMu       sync.RWMutex
	wxTokenMem         = map[string]wechatStoredOAuth{}
	wxOpenBaseMu       sync.RWMutex
	wxOpenBaseOverride string
	wxOpenTestAppID    string
	wxOpenTestSecret   string
)

func setWechatOpenCredsForTest(appID, secret string) func() {
	wxOpenBaseMu.Lock()
	prevID, prevSec := wxOpenTestAppID, wxOpenTestSecret
	wxOpenTestAppID = strings.TrimSpace(appID)
	wxOpenTestSecret = strings.TrimSpace(secret)
	wxOpenBaseMu.Unlock()
	return func() {
		wxOpenBaseMu.Lock()
		wxOpenTestAppID, wxOpenTestSecret = prevID, prevSec
		wxOpenBaseMu.Unlock()
	}
}

func setWechatOpenAPIBaseURLForTest(baseURL string) func() {
	wxOpenBaseMu.Lock()
	prev := wxOpenBaseOverride
	wxOpenBaseOverride = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	wxOpenBaseMu.Unlock()
	return func() {
		wxOpenBaseMu.Lock()
		wxOpenBaseOverride = prev
		wxOpenBaseMu.Unlock()
	}
}

func resolveWechatOpenAPIBaseURL() string {
	wxOpenBaseMu.RLock()
	ov := wxOpenBaseOverride
	wxOpenBaseMu.RUnlock()
	if ov != "" {
		return ov
	}
	return "https://api.weixin.qq.com"
}

func wxStateHash(raw string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(raw)))
	return hex.EncodeToString(sum[:])
}

func generateWechatOAuthState() string {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err == nil {
		return "wxbind_" + base64.RawURLEncoding.EncodeToString(buf)
	}
	return "wxbind_" + strings.ReplaceAll(uuid.NewString(), "-", "")
}

func handleWechatBindQR(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, _ := security.ClaimsFromContext(r.Context())
		state := generateWechatOAuthState()
		appID := loadWechatOpenAppID(r.Context(), d, claims.WorkspaceID)
		publicBase := ""
		if d != nil && d.Config != nil {
			publicBase = strings.TrimRight(d.Config.PublicBaseURL, "/")
		}
		redirectURI := publicBase + "/api/v1/member/wechat-bind/callback"
		st := wechatBindState{
			UserID: claims.UserID, WorkspaceID: claims.WorkspaceID,
			AppID: appID, RedirectURI: redirectURI, CreatedAt: time.Now(),
		}
		saveWechatBindState(r.Context(), d, state, st)

		qrURL := ""
		configured := appID != ""
		if configured {
			qrURL = fmt.Sprintf(
				"https://open.weixin.qq.com/connect/qrconnect?appid=%s&redirect_uri=%s&response_type=code&scope=snsapi_login&state=%s#wechat_redirect",
				url.QueryEscape(appID), url.QueryEscape(redirectURI), url.QueryEscape(state),
			)
		}

		var openID, wxNick, avatarURL string
		if d != nil && d.DB != nil && d.DB.Pool != nil {
			_ = d.DB.Pool.QueryRow(r.Context(), `
				SELECT COALESCE(wechat_openid,''), COALESCE(wechat_nickname,''), COALESCE(avatar_url,'')
				FROM users WHERE id=$1
			`, claims.UserID).Scan(&openID, &wxNick, &avatarURL)
		}
		stored, hasStored := loadWechatUserOAuthSession(r.Context(), d, claims.UserID, claims.WorkspaceID)
		if hasStored {
			if stored.Nickname != "" && wxNick == "" {
				wxNick = stored.Nickname
			}
			if stored.AvatarURL != "" {
				avatarURL = stored.AvatarURL
			}
		}

		common.OK(w, map[string]any{
			"state": state, "configured": configured, "appid": appID,
			"redirect_uri": redirectURI, "qr_url": qrURL, "expires_in": 600,
			"bound": openID != "", "wechat_openid": openID,
			"wechat_openid_masked":    security.MaskAPIKey(openID),
			"wechat_nickname":         wxNick,
			"wechat_avatar_url":       avatarURL,
			"access_token_expires_at": stored.AccessTokenExpires,
			"capabilities":            map[string]bool{"identity": true, "read_messages": false, "send_messages": false, "contacts": false},
			"hint":                    "如尚未配置微信开放平台 AppID/AppSecret，请先在微信客服渠道或系统配置中完善凭据后扫码绑定",
		})
	}
}

func handleWechatBindConfirm(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, _ := security.ClaimsFromContext(r.Context())
		var req struct {
			State          string `json:"state"`
			Code           string `json:"code"`
			WechatNickname string `json:"wechat_nickname"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		if strings.TrimSpace(req.State) == "" || !verifyWechatBindState(r.Context(), d, req.State, claims.UserID) {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "无效或已过期的微信扫码会话 state")
			return
		}
		code := strings.TrimSpace(req.Code)
		if code == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少微信 OAuth 回调授权 code，禁止直接传入 openid 绕过认证")
			return
		}
		if d.DB == nil || d.DB.Pool == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		appID, secret := loadWechatOpenCreds(r.Context(), d, claims.WorkspaceID)
		if appID == "" || secret == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "未配置微信开放平台 AppID 与 AppSecret，无法向微信换取授权信息")
			return
		}
		stored, err := completeWechatOAuthBinding(r.Context(), d, claims.UserID, claims.WorkspaceID, appID, secret, code, req.WechatNickname)
		if err != nil {
			common.Error(w, http.StatusBadGateway, common.CodeUpstream, err.Error())
			return
		}
		common.OK(w, map[string]any{
			"bound": true, "wechat_openid": stored.OpenID,
			"wechat_unionid": stored.UnionID, "wechat_nickname": stored.Nickname,
			"wechat_avatar_url": stored.AvatarURL,
		})
	}
}

// handleWechatBindCallback GET /api/v1/member/wechat-bind/callback 公开微信开放平台扫码自动回调闭环。
func handleWechatBindCallback(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		state := strings.TrimSpace(q.Get("state"))
		code := strings.TrimSpace(q.Get("code"))
		st, ok := consumeWechatBindState(r.Context(), d, state, "")
		if !ok || st == nil || st.UserID == "" {
			writeWechatCallbackHTML(w, http.StatusBadRequest, false, "微信身份绑定失败", "微信身份授权状态无效或已过期，请返回工作台重新发起扫码。")
			return
		}
		if code == "" {
			writeWechatCallbackHTML(w, http.StatusBadRequest, false, "微信授权未完成", "微信开放平台未返回授权码（您可能取消了本次授权），请重新扫码。")
			return
		}
		wsID := resolveUserWorkspaceID(r.Context(), d, st.UserID, st.WorkspaceID)
		appID, secret := loadWechatOpenCreds(r.Context(), d, wsID)
		if appID == "" || secret == "" {
			writeWechatCallbackHTML(w, http.StatusBadRequest, false, "微信开放平台未配置", "当前工作空间尚未完整配置微信开放平台 AppID 与 AppSecret。")
			return
		}
		if st.AppID != "" && st.AppID != appID {
			writeWechatCallbackHTML(w, http.StatusConflict, false, "开放平台配置已变更", "微信开放平台 AppID 在授权期间发生变更，请返回重新发起扫码。")
			return
		}
		stored, err := completeWechatOAuthBinding(r.Context(), d, st.UserID, wsID, appID, secret, code, "")
		if err != nil {
			writeWechatCallbackHTML(w, http.StatusBadGateway, false, "微信身份核验失败", err.Error())
			return
		}
		nick := strings.TrimSpace(stored.Nickname)
		if nick == "" {
			nick = "您的微信账号"
		} else {
			nick = "“" + nick + "”"
		}
		writeWechatCallbackHTML(w, http.StatusOK, true, "微信身份绑定成功", nick+"已完成微信开放平台网站应用授权，可关闭本窗口返回 AI-OPC。")
	}
}

func writeWechatCallbackHTML(w http.ResponseWriter, status int, ok bool, title, message string) {
	tone := "#22c55e"
	mark := "✓"
	if !ok {
		tone = "#ef4444"
		mark = "!"
	}
	okStr := "false"
	if ok {
		okStr = "true"
	}
	body := fmt.Sprintf(`<!doctype html>
<html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>%s</title>
<style>html{color-scheme:dark light}body{margin:0;min-height:100vh;display:grid;place-items:center;background:#0b0d11;color:#f3f4f6;font:16px/1.65 system-ui,-apple-system,sans-serif}.card{width:min(520px,calc(100%% - 40px));padding:32px;border:1px solid #27272a;border-radius:18px;background:#141821}.mark{width:46px;height:46px;display:grid;place-items:center;border-radius:50%%;background:%s;color:#0b0d11;font-weight:900;font-size:22px}h1{margin:18px 0 8px;font-size:22px}p{margin:0;color:#a1a1aa}.hint{margin-top:18px;padding-top:16px;border-top:1px solid #27272a;font-size:13px;color:#71717a}</style>
</head><body><main class="card"><div class="mark">%s</div><h1>%s</h1><p>%s</p><p class="hint">授权仅用于确认微信开放平台网站应用身份，不读取好友、联系人或个人微信消息。您可以安全关闭此页面。</p></main>
<script>(function(){try{if(window.opener&&window.opener!==window){window.opener.postMessage({type:"opc-wechat-bind-complete",ok:%s},window.location.origin);}}catch(e){}})();</script>
</body></html>`, html.EscapeString(title), tone, mark, html.EscapeString(title), html.EscapeString(message), okStr)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(body))
}

// handleWechatUnbind POST /api/v1/member/wechat-unbind 解绑当前账号的微信个人号身份。
func handleWechatUnbind(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.DB == nil || d.DB.Pool == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		claims, _ := security.ClaimsFromContext(r.Context())
		if _, err := d.DB.Pool.Exec(r.Context(), `
			UPDATE users SET wechat_openid='', wechat_unionid='', wechat_nickname='', updated_at=NOW() WHERE id=$1
		`, claims.UserID); err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "解绑个人微信失败")
			return
		}
		deleteWechatUserOAuthSession(r.Context(), d, claims.UserID, claims.WorkspaceID)
		common.OK(w, map[string]any{"unbound": true, "bound": false})
	}
}

// handleWechatSyncNickname POST /api/v1/member/wechat-sync-nickname 「使用微信昵称」一键同步至创作者资料。
func handleWechatSyncNickname(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.DB == nil || d.DB.Pool == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		claims, _ := security.ClaimsFromContext(r.Context())
		var req struct {
			Refresh    bool `json:"refresh"`
			SyncAvatar bool `json:"sync_avatar"`
		}
		if r.Body != nil {
			_ = common.DecodeJSON(r, &req)
		}

		var openID, wxNick, curAvatar string
		if err := d.DB.Pool.QueryRow(r.Context(), `
			SELECT COALESCE(wechat_openid,''), COALESCE(wechat_nickname,''), COALESCE(avatar_url,'')
			FROM users WHERE id=$1
		`, claims.UserID).Scan(&openID, &wxNick, &curAvatar); err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "用户不存在")
			return
		}
		if strings.TrimSpace(openID) == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "当前账号尚未绑定个人微信")
			return
		}

		stored, hasStored := loadWechatUserOAuthSession(r.Context(), d, claims.UserID, claims.WorkspaceID)
		tokenExpired := hasStored && isWechatTokenExpired(stored.AccessTokenExpires)
		if (req.Refresh || strings.TrimSpace(wxNick) == "" || tokenExpired) && hasStored && stored.RefreshTokenEnc != "" {
			if refreshed, err := refreshWechatUserSession(r.Context(), d, claims.UserID, claims.WorkspaceID); err == nil && refreshed != nil {
				stored = *refreshed
				if refreshed.Nickname != "" {
					wxNick = refreshed.Nickname
				}
			}
		}

		syncedNick := truncateRunesLimit(strings.TrimSpace(wxNick), 80)
		if syncedNick == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "暂未获取到有效的微信昵称，请重新扫码授权或点击刷新身份")
			return
		}
		nextAvatar := curAvatar
		if stored.AvatarURL != "" && (req.SyncAvatar || strings.TrimSpace(curAvatar) == "") {
			nextAvatar = stored.AvatarURL
		}
		if _, err := d.DB.Pool.Exec(r.Context(), `
			UPDATE users SET nickname=$2, avatar_url=$3, updated_at=NOW() WHERE id=$1
		`, claims.UserID, syncedNick, nextAvatar); err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "同步微信昵称失败")
			return
		}
		common.OK(w, map[string]any{
			"synced": true, "nickname": syncedNick,
			"wechat_nickname": syncedNick, "avatar_url": nextAvatar,
		})
	}
}

// handleWechatRefresh POST /api/v1/member/wechat-refresh 使用 refresh_token 刷新微信身份与昵称头像。
func handleWechatRefresh(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.DB == nil || d.DB.Pool == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		claims, _ := security.ClaimsFromContext(r.Context())
		stored, err := refreshWechatUserSession(r.Context(), d, claims.UserID, claims.WorkspaceID)
		if err != nil {
			common.Error(w, http.StatusBadGateway, common.CodeUpstream, err.Error())
			return
		}
		common.OK(w, map[string]any{
			"refreshed": true, "bound": true,
			"wechat_openid":           stored.OpenID,
			"wechat_unionid":          stored.UnionID,
			"wechat_nickname":         stored.Nickname,
			"wechat_avatar_url":       stored.AvatarURL,
			"access_token_expires_at": stored.AccessTokenExpires,
		})
	}
}

func truncateRunesLimit(s string, maxRunes int) string {
	if maxRunes <= 0 || utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	return string(runes[:maxRunes])
}

func completeWechatOAuthBinding(ctx context.Context, d *common.Deps, userID, workspaceID, appID, secret, code, fallbackNick string) (*wechatStoredOAuth, error) {
	tok, err := exchangeWechatOAuthToken(ctx, appID, secret, code)
	if err != nil {
		return nil, err
	}
	profile, err := fetchWechatUserInfo(ctx, tok.AccessToken, tok.OpenID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(profile.Nickname) == "" {
		profile.Nickname = strings.TrimSpace(fallbackNick)
	}
	if strings.TrimSpace(profile.UnionID) != "" {
		tok.UnionID = strings.TrimSpace(profile.UnionID)
	}
	return saveWechatUserOAuthSession(ctx, d, userID, workspaceID, tok, profile, "")
}

func refreshWechatUserSession(ctx context.Context, d *common.Deps, userID, workspaceID string) (*wechatStoredOAuth, error) {
	wsID := resolveUserWorkspaceID(ctx, d, userID, workspaceID)
	appID, _ := loadWechatOpenCreds(ctx, d, wsID)
	if appID == "" {
		return nil, errors.New("未配置微信开放平台 AppID，无法刷新授权")
	}
	existing, ok := loadWechatUserOAuthSession(ctx, d, userID, wsID)
	if !ok || strings.TrimSpace(existing.RefreshTokenEnc) == "" {
		return nil, errors.New("尚未保存可刷新的微信 refresh_token，请重新扫码绑定")
	}
	refreshTok := existing.RefreshTokenEnc
	if d != nil && d.Cipher != nil {
		dec, err := d.Cipher.Decrypt(existing.RefreshTokenEnc)
		if err != nil || strings.TrimSpace(dec) == "" {
			return nil, errors.New("解密本地微信 refresh_token 失败，请重新扫码绑定")
		}
		refreshTok = dec
	}
	tok, err := refreshWechatOAuthToken(ctx, appID, refreshTok)
	if err != nil {
		return nil, err
	}
	if existing.OpenID != "" && subtle.ConstantTimeCompare([]byte(tok.OpenID), []byte(existing.OpenID)) != 1 {
		return nil, errors.New("刷新后的微信身份与当前绑定账号不一致")
	}
	if strings.TrimSpace(tok.RefreshToken) == "" {
		tok.RefreshToken = refreshTok
	}
	if strings.TrimSpace(tok.UnionID) == "" {
		tok.UnionID = existing.UnionID
	}
	profile, err := fetchWechatUserInfo(ctx, tok.AccessToken, tok.OpenID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(profile.UnionID) != "" {
		tok.UnionID = strings.TrimSpace(profile.UnionID)
	}
	return saveWechatUserOAuthSession(ctx, d, userID, wsID, tok, profile, existing.ConnectedAt)
}

func saveWechatUserOAuthSession(ctx context.Context, d *common.Deps, userID, workspaceID string, tok *wechatOAuthToken, profile *wechatUserProfile, prevConnectedAt string) (*wechatStoredOAuth, error) {
	now := time.Now()
	nowISO := now.UTC().Format(time.RFC3339)
	connectedAt := prevConnectedAt
	if connectedAt == "" {
		connectedAt = nowISO
	}
	expiresIn := tok.ExpiresIn
	if expiresIn <= 0 {
		expiresIn = 7200
	}
	accEnc, refEnc := tok.AccessToken, tok.RefreshToken
	if d != nil && d.Cipher != nil {
		if e1, err := d.Cipher.Encrypt(tok.AccessToken); err == nil {
			accEnc = e1
		}
		if e2, err := d.Cipher.Encrypt(tok.RefreshToken); err == nil {
			refEnc = e2
		}
	}
	nick := truncateRunesLimit(strings.TrimSpace(profile.Nickname), 80)
	avatar := strings.TrimSpace(profile.HeadImgURL)
	stored := &wechatStoredOAuth{
		OpenID:             tok.OpenID,
		UnionID:            tok.UnionID,
		Nickname:           nick,
		AvatarURL:          avatar,
		AccessTokenEnc:     accEnc,
		RefreshTokenEnc:    refEnc,
		AccessTokenExpires: now.Add(time.Duration(expiresIn) * time.Second).UTC().Format(time.RFC3339),
		ConnectedAt:        connectedAt,
		RefreshedAt:        nowISO,
	}

	if d != nil && d.DB != nil && d.DB.Pool != nil {
		if _, err := d.DB.Pool.Exec(ctx, `
			UPDATE users
			SET wechat_openid=$2,
			    wechat_unionid=$3,
			    wechat_nickname=$4,
			    avatar_url=CASE WHEN $5 <> '' AND (COALESCE(avatar_url,'')='' OR avatar_url LIKE 'http%qlogo.cn%') THEN $5 ELSE avatar_url END,
			    updated_at=NOW()
			WHERE id=$1
		`, userID, stored.OpenID, stored.UnionID, stored.Nickname, stored.AvatarURL); err != nil {
			return nil, fmt.Errorf("保存微信绑定关系失败: %w", err)
		}
		wsID := resolveUserWorkspaceID(ctx, d, userID, workspaceID)
		if wsID != "" {
			if raw, mErr := json.Marshal(stored); mErr == nil {
				_, _ = d.DB.Pool.Exec(ctx, `
					UPDATE workspaces
					SET settings = jsonb_set(
						jsonb_set(COALESCE(settings, '{}'::jsonb), '{wechat_oauth}', COALESCE(settings->'wechat_oauth', '{}'::jsonb), true),
						ARRAY['wechat_oauth', $2::text], $3::jsonb, true
					),
					updated_at = NOW()
					WHERE id=$1
				`, wsID, userID, string(raw))
			}
		}
	}

	wxTokenMemMu.Lock()
	wxTokenMem[userID] = *stored
	wxTokenMemMu.Unlock()
	if d != nil && d.Redis != nil {
		if raw, mErr := json.Marshal(stored); mErr == nil {
			_ = d.Redis.Set(ctx, "opc:wxoauth:"+userID, string(raw), 30*24*time.Hour).Err()
		}
	}
	return stored, nil
}

func loadWechatUserOAuthSession(ctx context.Context, d *common.Deps, userID, workspaceID string) (wechatStoredOAuth, bool) {
	wxTokenMemMu.RLock()
	if st, ok := wxTokenMem[userID]; ok && st.OpenID != "" {
		wxTokenMemMu.RUnlock()
		return st, true
	}
	wxTokenMemMu.RUnlock()

	if d != nil && d.Redis != nil {
		if raw, err := d.Redis.Get(ctx, "opc:wxoauth:"+userID).Result(); err == nil && raw != "" {
			var st wechatStoredOAuth
			if json.Unmarshal([]byte(raw), &st) == nil && st.OpenID != "" {
				return st, true
			}
		}
	}
	if d != nil && d.DB != nil && d.DB.Pool != nil {
		wsID := resolveUserWorkspaceID(ctx, d, userID, workspaceID)
		if wsID != "" {
			var raw []byte
			if err := d.DB.Pool.QueryRow(ctx, `
				SELECT COALESCE(settings->'wechat_oauth'->>$2, '') FROM workspaces WHERE id=$1
			`, wsID, userID).Scan(&raw); err == nil && len(raw) > 0 {
				var st wechatStoredOAuth
				if json.Unmarshal(raw, &st) == nil && st.OpenID != "" {
					return st, true
				}
			}
		}
	}
	return wechatStoredOAuth{}, false
}

func deleteWechatUserOAuthSession(ctx context.Context, d *common.Deps, userID, workspaceID string) {
	wxTokenMemMu.Lock()
	delete(wxTokenMem, userID)
	wxTokenMemMu.Unlock()
	if d != nil && d.Redis != nil {
		_ = d.Redis.Del(ctx, "opc:wxoauth:"+userID).Err()
	}
	if d != nil && d.DB != nil && d.DB.Pool != nil {
		wsID := resolveUserWorkspaceID(ctx, d, userID, workspaceID)
		if wsID != "" {
			_, _ = d.DB.Pool.Exec(ctx, `
				UPDATE workspaces
				SET settings = CASE
					WHEN settings ? 'wechat_oauth' THEN jsonb_set(settings, '{wechat_oauth}', (settings->'wechat_oauth') - $2::text, true)
					ELSE settings
				END,
				updated_at = NOW()
				WHERE id=$1
			`, wsID, userID)
		}
	}
}

func isWechatTokenExpired(iso string) bool {
	if strings.TrimSpace(iso) == "" {
		return false
	}
	t, err := time.Parse(time.RFC3339, iso)
	if err != nil {
		return false
	}
	return !time.Now().Add(5 * time.Minute).Before(t)
}

func resolveUserWorkspaceID(ctx context.Context, d *common.Deps, userID, hintWS string) string {
	if strings.TrimSpace(hintWS) != "" {
		return strings.TrimSpace(hintWS)
	}
	if d == nil || d.DB == nil || d.DB.Pool == nil || strings.TrimSpace(userID) == "" {
		return ""
	}
	var wsID string
	_ = d.DB.Pool.QueryRow(ctx, `SELECT id FROM workspaces WHERE owner_user_id=$1 ORDER BY created_at ASC LIMIT 1`, userID).Scan(&wsID)
	return wsID
}

func loadWechatOpenAppID(ctx context.Context, d *common.Deps, workspaceID string) string {
	appID, _ := loadWechatOpenCreds(ctx, d, workspaceID)
	return appID
}

func loadWechatOpenCreds(ctx context.Context, d *common.Deps, workspaceID string) (string, string) {
	if d != nil && d.DB != nil && d.DB.Pool != nil {
		var appID, encSecret string
		if err := d.DB.Pool.QueryRow(ctx, `
			SELECT wechat_open_appid, wechat_open_secret_encrypted FROM wechat_kf_channels WHERE workspace_id=$1
		`, workspaceID).Scan(&appID, &encSecret); err == nil && appID != "" {
			secret := ""
			if d.Cipher != nil && encSecret != "" {
				secret, _ = d.Cipher.Decrypt(encSecret)
			}
			return appID, secret
		}
	}
	wxOpenBaseMu.RLock()
	testID, testSec := wxOpenTestAppID, wxOpenTestSecret
	wxOpenBaseMu.RUnlock()
	if testID != "" {
		return testID, testSec
	}
	return "", ""
}

func saveWechatBindState(ctx context.Context, d *common.Deps, state string, st wechatBindState) {
	hash := wxStateHash(state)
	if d != nil && d.Redis != nil {
		if raw, err := json.Marshal(st); err == nil {
			_ = d.Redis.Set(ctx, "opc:wxbind:"+hash, string(raw), 10*time.Minute).Err()
			return
		}
	}
	wxStateMu.Lock()
	wxStates[hash] = st
	wxStateMu.Unlock()
}

func consumeWechatBindState(ctx context.Context, d *common.Deps, state, expectedUserID string) (*wechatBindState, bool) {
	if strings.TrimSpace(state) == "" {
		return nil, false
	}
	hash := wxStateHash(state)
	if d != nil && d.Redis != nil {
		key := "opc:wxbind:" + hash
		raw, err := d.Redis.Get(ctx, key).Result()
		if err != nil {
			return nil, false
		}
		var st wechatBindState
		if strings.HasPrefix(strings.TrimSpace(raw), "{") {
			if json.Unmarshal([]byte(raw), &st) != nil {
				_ = d.Redis.Del(ctx, key).Err()
				return nil, false
			}
		} else {
			st = wechatBindState{UserID: raw, CreatedAt: time.Now()}
		}
		if expectedUserID != "" && st.UserID != expectedUserID {
			return nil, false
		}
		consumedRaw, delErr := d.Redis.GetDel(ctx, key).Result()
		if delErr != nil || consumedRaw == "" {
			return nil, false
		}
		if !st.CreatedAt.IsZero() && time.Since(st.CreatedAt) > 10*time.Minute {
			return nil, false
		}
		return &st, true
	}

	wxStateMu.Lock()
	defer wxStateMu.Unlock()
	st, ok := wxStates[hash]
	if !ok {
		return nil, false
	}
	if expectedUserID != "" && st.UserID != expectedUserID {
		return nil, false
	}
	delete(wxStates, hash)
	if time.Since(st.CreatedAt) > 10*time.Minute {
		return nil, false
	}
	cp := st
	return &cp, true
}

func verifyWechatBindState(ctx context.Context, d *common.Deps, state, userID string) bool {
	if strings.TrimSpace(userID) == "" {
		return false
	}
	_, ok := consumeWechatBindState(ctx, d, state, userID)
	return ok
}

func doWechatOpenGET(ctx context.Context, endpoint string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return fmt.Errorf("请求微信开放平台失败: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("读取微信开放平台响应失败: %w", err)
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("微信开放平台 HTTP 状态异常: %d", resp.StatusCode)
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("解析微信授权响应失败: %w", err)
	}
	return nil
}

func exchangeWechatOAuthToken(ctx context.Context, appID, secret, code string) (*wechatOAuthToken, error) {
	endpoint := fmt.Sprintf("%s/sns/oauth2/access_token?appid=%s&secret=%s&code=%s&grant_type=authorization_code",
		resolveWechatOpenAPIBaseURL(), url.QueryEscape(appID), url.QueryEscape(secret), url.QueryEscape(code))
	var parsed wechatOAuthToken
	if err := doWechatOpenGET(ctx, endpoint, &parsed); err != nil {
		return nil, err
	}
	if parsed.ErrCode != 0 || parsed.AccessToken == "" || parsed.OpenID == "" {
		return nil, fmt.Errorf("微信开放平台授权失败 (%d): %s", parsed.ErrCode, parsed.ErrMsg)
	}
	return &parsed, nil
}

func refreshWechatOAuthToken(ctx context.Context, appID, refreshToken string) (*wechatOAuthToken, error) {
	endpoint := fmt.Sprintf("%s/sns/oauth2/refresh_token?appid=%s&grant_type=refresh_token&refresh_token=%s",
		resolveWechatOpenAPIBaseURL(), url.QueryEscape(appID), url.QueryEscape(refreshToken))
	var parsed wechatOAuthToken
	if err := doWechatOpenGET(ctx, endpoint, &parsed); err != nil {
		return nil, err
	}
	if parsed.ErrCode != 0 || parsed.AccessToken == "" || parsed.OpenID == "" {
		return nil, fmt.Errorf("微信开放平台刷新授权失败 (%d): %s", parsed.ErrCode, parsed.ErrMsg)
	}
	return &parsed, nil
}

func fetchWechatUserInfo(ctx context.Context, accessToken, openID string) (*wechatUserProfile, error) {
	endpoint := fmt.Sprintf("%s/sns/userinfo?access_token=%s&openid=%s&lang=zh_CN",
		resolveWechatOpenAPIBaseURL(), url.QueryEscape(accessToken), url.QueryEscape(openID))
	var parsed wechatUserProfile
	if err := doWechatOpenGET(ctx, endpoint, &parsed); err != nil {
		return nil, err
	}
	if parsed.ErrCode != 0 {
		return nil, fmt.Errorf("读取微信用户信息失败 (%d): %s", parsed.ErrCode, parsed.ErrMsg)
	}
	if parsed.OpenID != "" && subtle.ConstantTimeCompare([]byte(parsed.OpenID), []byte(openID)) != 1 {
		return nil, errors.New("微信用户信息与授权 OpenID 不一致")
	}
	return &parsed, nil
}
