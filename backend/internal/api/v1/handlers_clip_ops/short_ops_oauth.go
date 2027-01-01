package handlers_clip_ops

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

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/go-chi/chi/v5"
)

const (
	douyinScopeUserInfo        = "user_info"
	douyinScopeVideoCreateBind = "video.create.bind"
	douyinOAuthSessionTTL      = 10 * time.Minute
	douyinTokenRefreshWindow   = 5 * time.Minute
)

// allowInsecureDouyinRedirectForTest 仅用于单元测试注入本地 httptest 回调地址，生产环境恒为 false。
var allowInsecureDouyinRedirectForTest = false

type douyinOAuthSession struct {
	ID                 string
	WorkspaceID        string
	UserID             string
	Purpose            string // login | publish
	AccountID          string
	AccountName        string
	ExpectedOpenIDHash string
	StateHash          string
	ClientKey          string
	ClientSecretEnc    string
	RedirectURI        string
	Scopes             []string
	Status             string // pending | exchanging | completed | denied | failed | expired
	ResultAccountID    string
	ErrorCode          string
	ErrorMessage       string
	CreatedAt          time.Time
	ExpiresAt          time.Time
	UsedAt             *time.Time
}

type douyinTokenResult struct {
	AccessToken      string
	RefreshToken     string
	OpenID           string
	ExpiresIn        int64
	RefreshExpiresIn int64
	Scopes           []string
}

var (
	douyinOAuthMu       sync.Mutex
	douyinOAuthSessions = map[string]*douyinOAuthSession{}
)

func sha256HexString(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func maskOpenID(openID string) string {
	r := []rune(strings.TrimSpace(openID))
	if len(r) == 0 {
		return ""
	}
	if len(r) <= 6 {
		return "***"
	}
	return string(r[:2]) + "***" + string(r[len(r)-4:])
}

func normalizeDouyinScopes(raw []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		for _, part := range strings.FieldsFunc(item, func(r rune) bool {
			return r == ',' || r == ' ' || r == '\t' || r == '\n'
		}) {
			s := strings.TrimSpace(part)
			if s != "" && !seen[s] {
				seen[s] = true
				out = append(out, s)
			}
		}
	}
	return out
}

func hasDouyinScope(scopes []string, oauthScope, target string) bool {
	for _, sc := range normalizeDouyinScopes(append(append([]string{}, scopes...), oauthScope)) {
		if sc == target {
			return true
		}
	}
	return false
}

func normalizeDouyinRedirectURI(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("抖音回调地址不能为空")
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Host == "" {
		return "", errors.New("抖音回调地址格式无效")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "https" && (!allowInsecureDouyinRedirectForTest || scheme != "http") {
		return "", errors.New("抖音回调地址必须是 HTTPS 公网地址")
	}
	if u.User != nil || u.Fragment != "" {
		return "", errors.New("抖音回调地址不能包含账号信息或 URL 片段")
	}
	return u.String(), nil
}

func defaultDouyinRedirectURI(d *common.Deps) string {
	base := "https://opc.liukun.com"
	if d != nil && d.Config != nil && strings.TrimSpace(d.Config.PublicBaseURL) != "" {
		base = strings.TrimRight(d.Config.PublicBaseURL, "/")
	}
	return base + "/api/v1/short-ops/oauth/douyin/callback"
}

func generateDouyinOAuthState() (rawState, stateHash string, err error) {
	buf := make([]byte, 32)
	if _, err = io.ReadFull(rand.Reader, buf); err != nil {
		return "", "", fmt.Errorf("生成防重放 state 失败: %w", err)
	}
	rawState = base64.RawURLEncoding.EncodeToString(buf)
	return rawState, sha256HexString(rawState), nil
}

func cleanupOAuthSessionsLocked(now time.Time) {
	cutoff := now.Add(-24 * time.Hour)
	for id, sess := range douyinOAuthSessions {
		if sess == nil || sess.CreatedAt.Before(cutoff) || (!sess.ExpiresAt.IsZero() && sess.ExpiresAt.Add(30*time.Minute).Before(now) && sess.Status != "exchanging") {
			delete(douyinOAuthSessions, id)
		}
	}
	const maxSessions = 500
	if len(douyinOAuthSessions) <= maxSessions {
		return
	}
	// 先淘汰非 pending 状态的已完结会话
	for id, sess := range douyinOAuthSessions {
		if len(douyinOAuthSessions) <= maxSessions {
			return
		}
		if sess.Status != "pending" && sess.Status != "exchanging" {
			delete(douyinOAuthSessions, id)
		}
	}
	// 若全为 pending 洪泛会话，按 CreatedAt 从早到晚硬淘汰，防止内存无限增长
	for len(douyinOAuthSessions) > maxSessions {
		var oldestID string
		var oldestAt time.Time
		for id, sess := range douyinOAuthSessions {
			if oldestID == "" || sess.CreatedAt.Before(oldestAt) {
				oldestID = id
				oldestAt = sess.CreatedAt
			}
		}
		if oldestID == "" {
			break
		}
		delete(douyinOAuthSessions, oldestID)
	}
}

func claimDouyinOAuthSession(rawState string) (*douyinOAuthSession, int, string) {
	trimmed := strings.TrimSpace(rawState)
	if trimmed == "" {
		return nil, http.StatusBadRequest, "授权 state 不能为空"
	}
	candHash := []byte(sha256HexString(trimmed))

	douyinOAuthMu.Lock()
	defer douyinOAuthMu.Unlock()
	now := time.Now()
	cleanupOAuthSessionsLocked(now)

	var matched *douyinOAuthSession
	for _, sess := range douyinOAuthSessions {
		stored := []byte(sess.StateHash)
		if len(stored) == len(candHash) && subtle.ConstantTimeCompare(stored, candHash) == 1 {
			matched = sess
			break
		}
	}
	if matched == nil {
		return nil, http.StatusBadRequest, "授权 state 无效或不存在"
	}
	if matched.UsedAt != nil || matched.Status != "pending" {
		return nil, http.StatusConflict, "授权 state 已使用，不能重复提交"
	}
	if !matched.ExpiresAt.After(now) {
		matched.Status = "expired"
		matched.ClientSecretEnc = ""
		matched.ErrorCode = "DOUYIN_OAUTH_STATE_EXPIRED"
		matched.ErrorMessage = "授权 state 已过期，请重新扫码"
		return nil, http.StatusGone, matched.ErrorMessage
	}
	usedAt := now
	matched.UsedAt = &usedAt
	matched.Status = "exchanging"
	return matched, 0, ""
}

func buildDouyinAuthorizeURL(clientKey, redirectURI, state string, scopes []string) string {
	base := strings.TrimRight(douyinAPIBaseURL, "/")
	u, err := url.Parse(base + "/platform/oauth/connect/")
	if err != nil {
		return base + "/platform/oauth/connect/"
	}
	q := u.Query()
	q.Set("client_key", strings.TrimSpace(clientKey))
	q.Set("response_type", "code")
	q.Set("scope", strings.Join(normalizeDouyinScopes(scopes), ","))
	q.Set("redirect_uri", redirectURI)
	q.Set("state", state)
	u.RawQuery = q.Encode()
	return u.String()
}

func parseDouyinTokenHTTPResponse(resp *http.Response, opName string) (*douyinTokenResult, error) {
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, fmt.Errorf("读取抖音%s响应失败: %w", opName, err)
	}
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, fmt.Errorf("抖音%s返回了无效 JSON (HTTP %d)", opName, resp.StatusCode)
	}
	data := root
	if nested, ok := root["data"].(map[string]any); ok {
		data = nested
	}
	errCode := intFromAny(data["error_code"])
	if errCode == 0 {
		errCode = intFromAny(root["error_code"])
	}
	if resp.StatusCode >= 400 || errCode != 0 {
		desc := strFromAny(data["description"])
		if desc == "" {
			desc = strFromAny(data["error_description"])
		}
		if desc == "" {
			desc = strFromAny(root["message"])
		}
		return nil, fmt.Errorf("抖音%s失败 (code=%d http=%d): %s", opName, errCode, resp.StatusCode, desc)
	}
	accTok := strings.TrimSpace(strFromAny(data["access_token"]))
	openID := strings.TrimSpace(strFromAny(data["open_id"]))
	if accTok == "" || openID == "" {
		return nil, fmt.Errorf("抖音%s结果缺少 access_token 或 open_id", opName)
	}
	expSec := int64(intFromAny(data["expires_in"]))
	if expSec < 60 {
		expSec = 15 * 24 * 3600
	}
	refExpSec := int64(intFromAny(data["refresh_expires_in"]))
	if refExpSec < 60 {
		refExpSec = 30 * 24 * 3600
	}
	return &douyinTokenResult{
		AccessToken:      accTok,
		RefreshToken:     strings.TrimSpace(strFromAny(data["refresh_token"])),
		OpenID:           openID,
		ExpiresIn:        expSec,
		RefreshExpiresIn: refExpSec,
		Scopes:           normalizeDouyinScopes([]string{strFromAny(data["scope"])}),
	}, nil
}

func postDouyinOAuthForm(ctx context.Context, path string, form url.Values, opName string) (*douyinTokenResult, error) {
	endpoint := strings.TrimRight(douyinAPIBaseURL, "/") + path
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求抖音%s接口失败: %w", opName, err)
	}
	defer resp.Body.Close()
	return parseDouyinTokenHTTPResponse(resp, opName)
}

func exchangeDouyinCode(ctx context.Context, clientKey, clientSecret, code string) (*douyinTokenResult, error) {
	form := url.Values{}
	form.Set("client_key", strings.TrimSpace(clientKey))
	form.Set("client_secret", strings.TrimSpace(clientSecret))
	form.Set("code", strings.TrimSpace(code))
	form.Set("grant_type", "authorization_code")
	return postDouyinOAuthForm(ctx, "/oauth/access_token/", form, "授权换票")
}

func refreshDouyinAccessToken(ctx context.Context, clientKey, refreshToken string) (*douyinTokenResult, error) {
	form := url.Values{}
	form.Set("client_key", strings.TrimSpace(clientKey))
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", strings.TrimSpace(refreshToken))
	return postDouyinOAuthForm(ctx, "/oauth/refresh_token/", form, "令牌续期")
}

func markDouyinAccountReauthRequired(ctx context.Context, d *common.Deps, workspaceID, accountID, reason string) {
	if d == nil || d.DB == nil || d.DB.Pool == nil || accountID == "" {
		return
	}
	_, _ = d.DB.Pool.Exec(ctx, `
		UPDATE social_accounts
		SET status='reauthorization_required',
		    auth_status='reauthorization_required',
		    meta=COALESCE(meta, '{}'::jsonb) || jsonb_build_object('last_error', $3::text),
		    updated_at=NOW()
		WHERE id=$1 AND workspace_id=$2
	`, accountID, workspaceID, strings.TrimSpace(reason))
}

func isDouyinTokenRefreshNeeded(accessToken string, expiresAt *time.Time, now time.Time) bool {
	if strings.TrimSpace(accessToken) == "" {
		return true
	}
	return expiresAt != nil && !expiresAt.After(now.Add(douyinTokenRefreshWindow))
}

func isDouyinRefreshTokenInvalid(refreshToken, clientKey string, refreshExpiresAt *time.Time, now time.Time) bool {
	if strings.TrimSpace(refreshToken) == "" || strings.TrimSpace(clientKey) == "" {
		return true
	}
	return refreshExpiresAt != nil && !refreshExpiresAt.After(now)
}

func validateDouyinStage2Binding(dbOpenID, dbClientKey, sessClientKey, callbackOpenID, expectedOpenIDHash string) (int, string) {
	if strings.TrimSpace(dbOpenID) == "" {
		return http.StatusConflict, "原登录账号缺少 open_id，无法绑定发布权限"
	}
	if dbClientKey != "" && dbClientKey != sessClientKey {
		return http.StatusConflict, "抖音应用 client_key 与原登录账号不一致，发布权限未绑定"
	}
	if expectedOpenIDHash == "" || sha256HexString(callbackOpenID) != expectedOpenIDHash || callbackOpenID != dbOpenID {
		return http.StatusConflict, "扫码账号与所选运营账号 open_id 不一致，发布权限未绑定"
	}
	return 0, ""
}

// ensureDouyinAccountFreshToken 发布前校验抖音账号发布权限与令牌有效期；临期自动 refresh_token 续期，失效标 reauthorization_required。
func ensureDouyinAccountFreshToken(ctx context.Context, d *common.Deps, workspaceID, accountID string) (string, string, error) {
	if d == nil || d.DB == nil || d.DB.Pool == nil || d.Cipher == nil {
		return "", "", errors.New("服务或加密组件未就绪")
	}
	var openID, clientKey, accEnc, refEnc, oauthScope, status, authStatus string
	var scopesRaw, metaRaw []byte
	var expAt, refExpAt *time.Time
	err := d.DB.Pool.QueryRow(ctx, `
		SELECT COALESCE(open_id,''), COALESCE(client_key,''),
		       COALESCE(access_token_encrypted,''), COALESCE(refresh_token_encrypted,''),
		       scopes, COALESCE(oauth_scope,''), COALESCE(status,''), COALESCE(auth_status,''),
		       token_expires_at, refresh_expires_at, meta
		FROM social_accounts
		WHERE id=$1 AND workspace_id=$2 AND platform='douyin'
	`, accountID, workspaceID).Scan(
		&openID, &clientKey, &accEnc, &refEnc, &scopesRaw, &oauthScope, &status, &authStatus, &expAt, &refExpAt, &metaRaw,
	)
	if err != nil {
		return "", "", fmt.Errorf("未找到抖音运营账号: %w", err)
	}
	if status == "reauthorization_required" || authStatus == "reauthorization_required" {
		return "", "", errors.New("抖音账号授权已失效（reauthorization_required），请重新扫码登录并授权发布")
	}
	scopes := unmarshalJSONOr(scopesRaw, []string{})
	if (oauthScope != "" || len(scopes) > 0) && !hasDouyinScope(scopes, oauthScope, douyinScopeVideoCreateBind) {
		return "", "", errors.New("该抖音账号仅完成登录，尚未获得 video.create.bind 发布能力授权")
	}

	accTok, decErr := d.Cipher.Decrypt(accEnc)
	if decErr != nil {
		markDouyinAccountReauthRequired(ctx, d, workspaceID, accountID, "凭据解密失败")
		return "", "", errors.New("抖音账号凭据不可用，已标记需重新授权")
	}
	refTok, _ := d.Cipher.Decrypt(refEnc)
	now := time.Now()
	if !isDouyinTokenRefreshNeeded(accTok, expAt, now) {
		return strings.TrimSpace(openID), strings.TrimSpace(accTok), nil
	}
	if isDouyinRefreshTokenInvalid(refTok, clientKey, refExpAt, now) {
		msg := "抖音刷新令牌缺失或已过期，请重新扫码授权"
		markDouyinAccountReauthRequired(ctx, d, workspaceID, accountID, msg)
		return "", "", errors.New(msg)
	}
	refreshed, rErr := refreshDouyinAccessToken(ctx, clientKey, refTok)
	if rErr != nil {
		markDouyinAccountReauthRequired(ctx, d, workspaceID, accountID, rErr.Error())
		return "", "", fmt.Errorf("抖音令牌自动续期失败，需重新授权: %w", rErr)
	}
	if openID != "" && refreshed.OpenID != "" && refreshed.OpenID != openID {
		msg := "抖音刷新令牌返回了不匹配的 open_id，已阻断发布"
		markDouyinAccountReauthRequired(ctx, d, workspaceID, accountID, msg)
		return "", "", errors.New(msg)
	}
	effOpenID := openID
	if effOpenID == "" {
		effOpenID = refreshed.OpenID
	}
	mergedScopes := scopes
	if len(refreshed.Scopes) > 0 {
		mergedScopes = normalizeDouyinScopes(append(append([]string{}, scopes...), refreshed.Scopes...))
		if !hasDouyinScope(refreshed.Scopes, "", douyinScopeVideoCreateBind) && (oauthScope != "" || hasDouyinScope(scopes, oauthScope, douyinScopeVideoCreateBind)) {
			msg := "续期后令牌不再包含 video.create.bind 发布权限，请重新授权"
			markDouyinAccountReauthRequired(ctx, d, workspaceID, accountID, msg)
			return "", "", errors.New(msg)
		}
	}
	newAccEnc, err := d.Cipher.Encrypt(refreshed.AccessToken)
	if err != nil {
		return "", "", err
	}
	newRefTok := refreshed.RefreshToken
	if newRefTok == "" {
		newRefTok = refTok
	}
	newRefEnc, err := d.Cipher.Encrypt(newRefTok)
	if err != nil {
		return "", "", err
	}
	newExpAt := now.Add(time.Duration(refreshed.ExpiresIn) * time.Second)
	newRefExpAt := now.Add(time.Duration(refreshed.RefreshExpiresIn) * time.Second)
	newScopeStr := strings.Join(mergedScopes, ",")

	metaMap := unmarshalJSONOr(metaRaw, map[string]any{})
	delete(metaMap, "last_error")
	metaMap["last_refreshed_at"] = now.Format(time.RFC3339)
	if hasDouyinScope(mergedScopes, newScopeStr, douyinScopeVideoCreateBind) {
		metaMap["capability"] = "official_publish"
	}
	_, uErr := d.DB.Pool.Exec(ctx, `
		UPDATE social_accounts
		SET access_token_encrypted=$3,
		    refresh_token_encrypted=$4,
		    token_expires_at=$5,
		    refresh_expires_at=$6,
		    oauth_scope=$7,
		    scopes=$8::jsonb,
		    status='connected',
		    auth_status='connected',
		    meta=$9::jsonb,
		    updated_at=NOW()
		WHERE id=$1 AND workspace_id=$2
	`, accountID, workspaceID, newAccEnc, newRefEnc, newExpAt, newRefExpAt, newScopeStr, marshalJSON(mergedScopes, "[]"), marshalJSON(metaMap, "{}"))
	if uErr != nil {
		return "", "", fmt.Errorf("保存续期后抖音令牌失败: %w", uErr)
	}
	return effOpenID, refreshed.AccessToken, nil
}
func createDouyinOAuthSession(
	d *common.Deps, workspaceID, userID, purpose, accountID, accountName, expectedOpenID, clientKey, clientSecret, redirectURI string, scopes []string,
) (map[string]any, int, string) {
	if d == nil || d.Cipher == nil {
		return nil, http.StatusServiceUnavailable, "加密组件未初始化"
	}
	ck := strings.TrimSpace(clientKey)
	cs := strings.TrimSpace(clientSecret)
	if ck == "" || cs == "" {
		return nil, http.StatusBadRequest, "Client Key 和 Client Secret 均不能为空"
	}
	if redirectURI == "" {
		redirectURI = defaultDouyinRedirectURI(d)
	}
	normRedirect, err := normalizeDouyinRedirectURI(redirectURI)
	if err != nil {
		return nil, http.StatusBadRequest, err.Error()
	}
	rawState, stateHash, err := generateDouyinOAuthState()
	if err != nil {
		return nil, http.StatusInternalServerError, err.Error()
	}
	secretEnc, err := d.Cipher.Encrypt(cs)
	if err != nil {
		return nil, http.StatusInternalServerError, "加密应用密钥失败"
	}
	now := time.Now()
	expAt := now.Add(douyinOAuthSessionTTL)
	expectedHash := ""
	if strings.TrimSpace(expectedOpenID) != "" {
		expectedHash = sha256HexString(strings.TrimSpace(expectedOpenID))
	}
	sess := &douyinOAuthSession{
		ID:                 newID("dyauth"),
		WorkspaceID:        workspaceID,
		UserID:             userID,
		Purpose:            purpose,
		AccountID:          accountID,
		AccountName:        strings.TrimSpace(accountName),
		ExpectedOpenIDHash: expectedHash,
		StateHash:          stateHash,
		ClientKey:          ck,
		ClientSecretEnc:    secretEnc,
		RedirectURI:        normRedirect,
		Scopes:             normalizeDouyinScopes(scopes),
		Status:             "pending",
		CreatedAt:          now,
		ExpiresAt:          expAt,
	}
	douyinOAuthMu.Lock()
	cleanupOAuthSessionsLocked(now)
	douyinOAuthSessions[sess.ID] = sess
	douyinOAuthMu.Unlock()

	authURL := buildDouyinAuthorizeURL(ck, normRedirect, rawState, sess.Scopes)
	return map[string]any{
		"session_id":        sess.ID,
		"provider":          "douyin",
		"purpose":           purpose,
		"account_id":        accountID,
		"authorization_url": authURL,
		"redirect_uri":      normRedirect,
		"scopes":            sess.Scopes,
		"oauth_scope":       strings.Join(sess.Scopes, ","),
		"expires_at":        expAt,
	}, 0, ""
}

func startDouyinPublishOAuthForAccount(
	ctx context.Context, d *common.Deps, workspaceID, userID, accountID, inClientKey, inClientSecret, inRedirectURI string,
) (map[string]any, int, string) {
	if d == nil || d.DB == nil || d.DB.Pool == nil || d.Cipher == nil {
		return nil, http.StatusServiceUnavailable, "数据库或加密组件未就绪"
	}
	var openID, dbClientKey, accName, status, authStatus string
	var metaRaw []byte
	err := d.DB.Pool.QueryRow(ctx, `
		SELECT COALESCE(open_id,''), COALESCE(client_key,''), account_name, COALESCE(status,''), COALESCE(auth_status,''), meta
		FROM social_accounts
		WHERE id=$1 AND workspace_id=$2 AND platform='douyin'
	`, accountID, workspaceID).Scan(&openID, &dbClientKey, &accName, &status, &authStatus, &metaRaw)
	if err != nil {
		return nil, http.StatusNotFound, "未找到该抖音运营账号"
	}
	if strings.TrimSpace(openID) == "" {
		return nil, http.StatusConflict, "请先完成抖音账号阶段 1 身份登录授权（缺少 open_id）"
	}
	ck := strings.TrimSpace(inClientKey)
	if ck == "" {
		ck = strings.TrimSpace(dbClientKey)
	}
	if dbClientKey != "" && ck != dbClientKey {
		return nil, http.StatusConflict, "发布能力升级必须使用该账号登录时的同一个抖音应用 client_key"
	}
	metaMap := unmarshalJSONOr(metaRaw, map[string]any{})
	cs := strings.TrimSpace(inClientSecret)
	if cs == "" {
		if encCS := strFromAny(metaMap["client_secret_encrypted"]); encCS != "" {
			cs, _ = d.Cipher.Decrypt(encCS)
		}
	}
	if cs == "" {
		return nil, http.StatusBadRequest, "缺少 Client Secret，请补充填写后再发起发布能力授权"
	}
	redir := strings.TrimSpace(inRedirectURI)
	if redir == "" {
		redir = strFromAny(metaMap["redirect_uri"])
	}
	return createDouyinOAuthSession(
		d, workspaceID, userID, "publish", accountID, accName, openID, ck, cs, redir, []string{douyinScopeVideoCreateBind},
	)
}

func handleStartDouyinLoginOAuth(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok {
			return
		}
		var req struct {
			ClientKey    string `json:"client_key"`
			ClientSecret string `json:"client_secret"`
			RedirectURI  string `json:"redirect_uri"`
			AccountName  string `json:"account_name"`
			Purpose      string `json:"purpose"`
			AccountID    string `json:"account_id"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		if strings.EqualFold(strings.TrimSpace(req.Purpose), "publish") || strings.TrimSpace(req.AccountID) != "" {
			res, code, msg := startDouyinPublishOAuthForAccount(
				r.Context(), d, claims.WorkspaceID, claims.UserID,
				strings.TrimSpace(req.AccountID), req.ClientKey, req.ClientSecret, req.RedirectURI,
			)
			if code != 0 {
				common.Error(w, code, code, msg)
				return
			}
			common.OK(w, res)
			return
		}
		res, code, msg := createDouyinOAuthSession(
			d, claims.WorkspaceID, claims.UserID, "login", "", req.AccountName, "",
			req.ClientKey, req.ClientSecret, req.RedirectURI, []string{douyinScopeUserInfo},
		)
		if code != 0 {
			common.Error(w, code, code, msg)
			return
		}
		common.OK(w, res)
	}
}

func handleStartDouyinPublishOAuth(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok {
			return
		}
		accountID := strings.TrimSpace(chi.URLParam(r, "id"))
		if accountID == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少账号 ID")
			return
		}
		var req struct {
			ClientKey    string `json:"client_key"`
			ClientSecret string `json:"client_secret"`
			RedirectURI  string `json:"redirect_uri"`
		}
		_ = common.DecodeJSON(r, &req)
		res, code, msg := startDouyinPublishOAuthForAccount(
			r.Context(), d, claims.WorkspaceID, claims.UserID,
			accountID, req.ClientKey, req.ClientSecret, req.RedirectURI,
		)
		if code != 0 {
			common.Error(w, code, code, msg)
			return
		}
		common.OK(w, res)
	}
}
func persistDouyinOAuthAccount(
	ctx context.Context, d *common.Deps, sess *douyinOAuthSession, clientSecret string, tok *douyinTokenResult,
) (map[string]any, int, string) {
	if d == nil || d.DB == nil || d.DB.Pool == nil || d.Cipher == nil {
		return nil, http.StatusServiceUnavailable, "数据库或加密组件未就绪"
	}
	now := time.Now()
	accEnc, err := d.Cipher.Encrypt(tok.AccessToken)
	if err != nil {
		return nil, http.StatusInternalServerError, "加密 access_token 失败"
	}
	refEnc, err := d.Cipher.Encrypt(tok.RefreshToken)
	if err != nil {
		return nil, http.StatusInternalServerError, "加密 refresh_token 失败"
	}
	secEnc, err := d.Cipher.Encrypt(clientSecret)
	if err != nil {
		return nil, http.StatusInternalServerError, "加密 client_secret 失败"
	}
	expAt := now.Add(time.Duration(tok.ExpiresIn) * time.Second)
	refExpAt := now.Add(time.Duration(tok.RefreshExpiresIn) * time.Second)
	maskedOpenID := maskOpenID(tok.OpenID)

	if sess.Purpose == "publish" {
		var dbOpenID, dbClientKey, accName string
		var scopesRaw, metaRaw []byte
		qErr := d.DB.Pool.QueryRow(ctx, `
			SELECT COALESCE(open_id,''), COALESCE(client_key,''), account_name, scopes, meta
			FROM social_accounts WHERE id=$1 AND workspace_id=$2 AND platform='douyin'
		`, sess.AccountID, sess.WorkspaceID).Scan(&dbOpenID, &dbClientKey, &accName, &scopesRaw, &metaRaw)
		if qErr != nil {
			return nil, http.StatusNotFound, "发布授权对应的登录账号已不存在"
		}
		if code, msg := validateDouyinStage2Binding(dbOpenID, dbClientKey, sess.ClientKey, tok.OpenID, sess.ExpectedOpenIDHash); code != 0 {
			return nil, code, msg
		}
		oldScopes := unmarshalJSONOr(scopesRaw, []string{})
		mergedScopes := normalizeDouyinScopes(append(append([]string{}, oldScopes...), tok.Scopes...))
		oauthScope := strings.Join(mergedScopes, ",")
		capability := "permission_required"
		if hasDouyinScope(mergedScopes, oauthScope, douyinScopeVideoCreateBind) {
			capability = "official_publish"
		}
		metaMap := unmarshalJSONOr(metaRaw, map[string]any{})
		metaMap["client_secret_encrypted"] = secEnc
		metaMap["redirect_uri"] = sess.RedirectURI
		metaMap["external_id_masked"] = maskedOpenID
		metaMap["capability"] = capability
		delete(metaMap, "last_error")

		if _, uErr := d.DB.Pool.Exec(ctx, `
			UPDATE social_accounts
			SET client_key=$3, access_token_encrypted=$4, refresh_token_encrypted=$5,
			    scopes=$6::jsonb, oauth_scope=$7, status='connected', auth_status='connected',
			    token_expires_at=$8, refresh_expires_at=$9, meta=$10::jsonb, updated_at=NOW()
			WHERE id=$1 AND workspace_id=$2
		`, sess.AccountID, sess.WorkspaceID, sess.ClientKey, accEnc, refEnc,
			marshalJSON(mergedScopes, "[]"), oauthScope, expAt, refExpAt, marshalJSON(metaMap, "{}")); uErr != nil {
			return nil, http.StatusInternalServerError, "保存抖音发布授权账号失败"
		}
		return buildPublicDouyinAccountMap(sess.AccountID, accName, tok.OpenID, maskedOpenID, sess.ClientKey, mergedScopes, oauthScope, "connected", "connected", &expAt, &refExpAt), 0, ""
	}

	var existingID, existingName string
	var existingScopesRaw, existingMetaRaw []byte
	qErr := d.DB.Pool.QueryRow(ctx, `
		SELECT id, account_name, scopes, meta FROM social_accounts
		WHERE workspace_id=$1 AND platform='douyin' AND open_id=$2 LIMIT 1
	`, sess.WorkspaceID, tok.OpenID).Scan(&existingID, &existingName, &existingScopesRaw, &existingMetaRaw)
	mergedScopes := normalizeDouyinScopes(tok.Scopes)
	metaMap := map[string]any{}
	if qErr == nil && existingID != "" {
		mergedScopes = normalizeDouyinScopes(append(unmarshalJSONOr(existingScopesRaw, []string{}), tok.Scopes...))
		metaMap = unmarshalJSONOr(existingMetaRaw, map[string]any{})
	}
	oauthScope := strings.Join(mergedScopes, ",")
	capability := "permission_required"
	if hasDouyinScope(mergedScopes, oauthScope, douyinScopeVideoCreateBind) {
		capability = "official_publish"
	}
	metaMap["client_secret_encrypted"] = secEnc
	metaMap["redirect_uri"] = sess.RedirectURI
	metaMap["external_id_masked"] = maskedOpenID
	metaMap["capability"] = capability
	delete(metaMap, "last_error")

	accName := sess.AccountName
	if accName == "" {
		accName = existingName
	}
	if accName == "" {
		suffix := tok.OpenID
		if len(suffix) > 4 {
			suffix = suffix[len(suffix)-4:]
		}
		accName = "抖音账号 " + suffix
	}
	if existingID != "" {
		if _, uErr := d.DB.Pool.Exec(ctx, `
			UPDATE social_accounts
			SET account_name=$3, client_key=$4, access_token_encrypted=$5, refresh_token_encrypted=$6,
			    scopes=$7::jsonb, oauth_scope=$8, status='connected', auth_status='connected',
			    token_expires_at=$9, refresh_expires_at=$10, meta=$11::jsonb, updated_at=NOW()
			WHERE id=$1 AND workspace_id=$2
		`, existingID, sess.WorkspaceID, accName, sess.ClientKey, accEnc, refEnc,
			marshalJSON(mergedScopes, "[]"), oauthScope, expAt, refExpAt, marshalJSON(metaMap, "{}")); uErr != nil {
			return nil, http.StatusInternalServerError, "更新抖音登录账号失败"
		}
		return buildPublicDouyinAccountMap(existingID, accName, tok.OpenID, maskedOpenID, sess.ClientKey, mergedScopes, oauthScope, "connected", "connected", &expAt, &refExpAt), 0, ""
	}
	accID := newID("acc")
	if _, iErr := d.DB.Pool.Exec(ctx, `
		INSERT INTO social_accounts(
			id, workspace_id, platform, account_name, open_id, client_key,
			access_token_encrypted, refresh_token_encrypted, scopes, oauth_scope,
			status, auth_status, token_expires_at, refresh_expires_at, meta
		) VALUES($1,$2,'douyin',$3,$4,$5,$6,$7,$8::jsonb,$9,'connected','connected',$10,$11,$12::jsonb)
	`, accID, sess.WorkspaceID, accName, tok.OpenID, sess.ClientKey, accEnc, refEnc,
		marshalJSON(mergedScopes, "[]"), oauthScope, expAt, refExpAt, marshalJSON(metaMap, "{}")); iErr != nil {
		return nil, http.StatusInternalServerError, "写入抖音登录账号失败"
	}
	return buildPublicDouyinAccountMap(accID, accName, tok.OpenID, maskedOpenID, sess.ClientKey, mergedScopes, oauthScope, "connected", "connected", &expAt, &refExpAt), 0, ""
}
func buildPublicDouyinAccountMap(
	id, name, openID, maskedOpenID, clientKey string, scopes []string, oauthScope, status, authStatus string, expAt, refExpAt *time.Time,
) map[string]any {
	pubAuth := authStatus == "connected" && hasDouyinScope(scopes, oauthScope, douyinScopeVideoCreateBind)
	capName := "permission_required"
	if pubAuth {
		capName = "official_publish"
	}
	return map[string]any{
		"id":                 id,
		"platform":           "douyin",
		"account_name":       name,
		"open_id":            openID,
		"external_id_masked": maskedOpenID,
		"client_key":         clientKey,
		"has_token":          true,
		"has_refresh_token":  true,
		"scopes":             scopes,
		"oauth_scope":        oauthScope,
		"status":             status,
		"auth_status":        authStatus,
		"capability":         capName,
		"publish_authorized": pubAuth,
		"token_expires_at":   expAt,
		"refresh_expires_at": refExpAt,
	}
}

func wantsDouyinCallbackHTML(r *http.Request) bool {
	if strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("format")), "json") {
		return false
	}
	return strings.Contains(strings.ToLower(r.Header.Get("Accept")), "text/html")
}

func writeDouyinCallbackError(w http.ResponseWriter, r *http.Request, status int, msg string) {
	if !wantsDouyinCallbackHTML(r) {
		common.Error(w, status, status, msg)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	safeMsg := html.EscapeString(msg)
	payloadJSON, _ := json.Marshal(map[string]any{"type": "douyin_oauth_callback", "ok": false, "error": msg})
	_, _ = fmt.Fprintf(w, `<!doctype html><html lang="zh-CN"><meta charset="utf-8"><title>抖音授权未完成</title>
<body style="font-family:sans-serif;padding:32px;background:#0f172a;color:#f8fafc">
<h2>抖音授权未完成</h2><p>%s</p><p>请关闭此窗口并返回 OPC 工作站重试。</p>
<script>try{if(window.opener){window.opener.postMessage(%s,'*');}}catch(e){}</script></body></html>`, safeMsg, string(payloadJSON))
}

func handleDouyinOAuthCallback(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		sess, codeHTTP, stateMsg := claimDouyinOAuthSession(q.Get("state"))
		if codeHTTP != 0 {
			writeDouyinCallbackError(w, r, codeHTTP, stateMsg)
			return
		}

		markFailed := func(statusLabel, errCode, msg string) {
			douyinOAuthMu.Lock()
			sess.Status = statusLabel
			sess.ClientSecretEnc = ""
			sess.ErrorCode = errCode
			sess.ErrorMessage = msg
			douyinOAuthMu.Unlock()
		}

		if oauthErr := strings.TrimSpace(q.Get("error")); oauthErr != "" {
			desc := strings.TrimSpace(q.Get("error_description"))
			msg := "用户未完成抖音授权: " + oauthErr
			if desc != "" {
				msg += " (" + desc + ")"
			}
			markFailed("denied", "DOUYIN_OAUTH_DENIED", msg)
			writeDouyinCallbackError(w, r, http.StatusBadRequest, msg)
			return
		}
		authCode := strings.TrimSpace(q.Get("code"))
		if authCode == "" {
			markFailed("failed", "DOUYIN_OAUTH_CODE_REQUIRED", "抖音授权回调缺少 code 参数")
			writeDouyinCallbackError(w, r, http.StatusBadRequest, "抖音授权回调缺少 code 参数")
			return
		}
		if d == nil || d.Cipher == nil {
			markFailed("failed", "UNAVAILABLE", "加密组件未初始化")
			writeDouyinCallbackError(w, r, http.StatusServiceUnavailable, "加密组件未初始化")
			return
		}
		clientSecret, decErr := d.Cipher.Decrypt(sess.ClientSecretEnc)
		douyinOAuthMu.Lock()
		sess.ClientSecretEnc = ""
		douyinOAuthMu.Unlock()
		if decErr != nil || clientSecret == "" {
			markFailed("failed", "SHORT_VIDEO_CREDENTIAL_DECRYPT_FAILED", "会话临时密钥已失效，请重新发起授权")
			writeDouyinCallbackError(w, r, http.StatusInternalServerError, "会话临时密钥已失效，请重新发起授权")
			return
		}

		tok, exErr := exchangeDouyinCode(r.Context(), sess.ClientKey, clientSecret, authCode)
		if exErr != nil {
			markFailed("failed", "DOUYIN_TOKEN_EXCHANGE_FAILED", exErr.Error())
			writeDouyinCallbackError(w, r, http.StatusBadGateway, exErr.Error())
			return
		}
		if sess.Purpose == "login" && !hasDouyinScope(tok.Scopes, "", douyinScopeUserInfo) {
			msg := "抖音登录授权未授予 user_info 权限"
			markFailed("failed", "DOUYIN_USER_INFO_PERMISSION_REQUIRED", msg)
			writeDouyinCallbackError(w, r, http.StatusForbidden, msg)
			return
		}
		if sess.Purpose == "publish" && !hasDouyinScope(tok.Scopes, "", douyinScopeVideoCreateBind) {
			msg := "抖音发布授权未授予 video.create.bind 权限"
			markFailed("failed", "DOUYIN_VIDEO_CREATE_PERMISSION_REQUIRED", msg)
			writeDouyinCallbackError(w, r, http.StatusForbidden, msg)
			return
		}

		accMap, pCode, pMsg := persistDouyinOAuthAccount(r.Context(), d, sess, clientSecret, tok)
		if pCode != 0 {
			markFailed("failed", "DOUYIN_ACCOUNT_BIND_FAILED", pMsg)
			writeDouyinCallbackError(w, r, pCode, pMsg)
			return
		}
		douyinOAuthMu.Lock()
		sess.Status = "completed"
		sess.ResultAccountID = strFromAny(accMap["id"])
		douyinOAuthMu.Unlock()

		res := map[string]any{
			"ok":         true,
			"session_id": sess.ID,
			"purpose":    sess.Purpose,
			"account":    accMap,
		}
		if !wantsDouyinCallbackHTML(r) {
			common.OK(w, res)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		accName := html.EscapeString(strFromAny(accMap["account_name"]))
		payloadJSON, _ := json.Marshal(map[string]any{"type": "douyin_oauth_callback", "ok": true, "purpose": sess.Purpose, "account": accMap})
		_, _ = fmt.Fprintf(w, `<!doctype html><html lang="zh-CN"><meta charset="utf-8"><title>抖音授权成功</title>
<body style="font-family:sans-serif;padding:32px;background:#0f172a;color:#f8fafc">
<h2>抖音授权成功</h2><p>账号「%s」已完成授权（%s），请返回 OPC 工作站继续操作。</p>
<script>try{if(window.opener){window.opener.postMessage(%s,'*');setTimeout(function(){window.close();},1200);}}catch(e){}</script></body></html>`, accName, html.EscapeString(sess.Purpose), string(payloadJSON))
	}
}

func handleGetDouyinOAuthSessionStatus(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok {
			return
		}
		sessID := strings.TrimSpace(chi.URLParam(r, "session_id"))
		if sessID == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少授权会话 session_id")
			return
		}
		douyinOAuthMu.Lock()
		sess, exists := douyinOAuthSessions[sessID]
		var snap douyinOAuthSession
		if exists {
			snap = *sess
		}
		douyinOAuthMu.Unlock()
		if !exists || snap.WorkspaceID != claims.WorkspaceID {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "授权会话不存在")
			return
		}
		common.OK(w, map[string]any{
			"session_id":        snap.ID,
			"purpose":           snap.Purpose,
			"status":            snap.Status,
			"account_id":        snap.AccountID,
			"result_account_id": snap.ResultAccountID,
			"error_code":        snap.ErrorCode,
			"error_message":     snap.ErrorMessage,
			"expires_at":        snap.ExpiresAt,
			"used_at":           snap.UsedAt,
		})
	}
}
