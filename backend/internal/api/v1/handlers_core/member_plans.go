package handlers_core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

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
	UserID    string
	CreatedAt time.Time
}

var (
	wxStateMu sync.Mutex
	wxStates  = map[string]wechatBindState{}
)

func handleWechatBindQR(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, _ := security.ClaimsFromContext(r.Context())
		state := "wxbind_" + uuid.NewString()[:16]
		if d.Redis != nil {
			_ = d.Redis.Set(r.Context(), "opc:wxbind:"+state, claims.UserID, 10*time.Minute).Err()
		} else {
			wxStateMu.Lock()
			wxStates[state] = wechatBindState{UserID: claims.UserID, CreatedAt: time.Now()}
			wxStateMu.Unlock()
		}
		appID := loadWechatOpenAppID(r.Context(), d, claims.WorkspaceID)
		redirectURI := d.Config.PublicBaseURL + "/member-center?wechat_bind_state=" + state
		qrURL := ""
		configured := appID != ""
		if configured {
			qrURL = fmt.Sprintf(
				"https://open.weixin.qq.com/connect/qrconnect?appid=%s&redirect_uri=%s&response_type=code&scope=snsapi_login&state=%s#wechat_redirect",
				url.QueryEscape(appID), url.QueryEscape(redirectURI), url.QueryEscape(state),
			)
		}
		common.OK(w, map[string]any{
			"state": state, "configured": configured, "appid": appID,
			"redirect_uri": redirectURI, "qr_url": qrURL,
			"expires_in": 600,
			"hint":       "如尚未配置微信开放平台 AppID/AppSecret，请先在微信客服渠道或系统配置中完善凭据后扫码绑定",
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
		openID, unionID, err := exchangeWechatOAuth(r.Context(), appID, secret, code)
		if err != nil {
			common.Error(w, http.StatusBadGateway, common.CodeUpstream, err.Error())
			return
		}
		wxNick := strings.TrimSpace(req.WechatNickname)
		if _, err := d.DB.Pool.Exec(r.Context(), `
			UPDATE users SET wechat_openid=$2, wechat_unionid=$3, wechat_nickname=$4, updated_at=NOW() WHERE id=$1
		`, claims.UserID, openID, unionID, wxNick); err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "保存微信绑定关系失败")
			return
		}
		common.OK(w, map[string]any{"bound": true, "wechat_openid": openID, "wechat_unionid": unionID, "wechat_nickname": wxNick})
	}
}

func loadWechatOpenAppID(ctx context.Context, d *common.Deps, workspaceID string) string {
	appID, _ := loadWechatOpenCreds(ctx, d, workspaceID)
	return appID
}

func loadWechatOpenCreds(ctx context.Context, d *common.Deps, workspaceID string) (string, string) {
	if d.DB == nil || d.DB.Pool == nil {
		return "", ""
	}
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
	return "", ""
}

func verifyWechatBindState(ctx context.Context, d *common.Deps, state, userID string) bool {
	if d.Redis != nil {
		uid, err := d.Redis.GetDel(ctx, "opc:wxbind:"+state).Result()
		return err == nil && uid == userID
	}
	wxStateMu.Lock()
	defer wxStateMu.Unlock()
	st, ok := wxStates[state]
	if !ok || st.UserID != userID || time.Since(st.CreatedAt) > 10*time.Minute {
		return false
	}
	delete(wxStates, state)
	return true
}

func exchangeWechatOAuth(ctx context.Context, appID, secret, code string) (string, string, error) {
	endpoint := fmt.Sprintf("https://api.weixin.qq.com/sns/oauth2/access_token?appid=%s&secret=%s&code=%s&grant_type=authorization_code",
		url.QueryEscape(appID), url.QueryEscape(secret), url.QueryEscape(code))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", "", err
	}
	resp, err := (&http.Client{Timeout: 8 * time.Second}).Do(req)
	if err != nil {
		return "", "", fmt.Errorf("请求微信开放平台失败: %w", err)
	}
	defer resp.Body.Close()
	var parsed struct {
		OpenID  string `json:"openid"`
		UnionID string `json:"unionid"`
		ErrCode int    `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return "", "", fmt.Errorf("解析微信授权响应失败: %w", err)
	}
	if parsed.ErrCode != 0 || parsed.OpenID == "" {
		return "", "", fmt.Errorf("微信开放平台授权失败 (%d): %s", parsed.ErrCode, parsed.ErrMsg)
	}
	return parsed.OpenID, parsed.UnionID, nil
}
