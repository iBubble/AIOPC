package handlers_clip_ops

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/go-chi/chi/v5"
)

// shortOpsTemplates8 定义模块 02 短视频运营的 8 套 9:16 竖屏模板（对齐 seed_catalog.json 与 preview_image）。
var shortOpsTemplates8 = []map[string]any{
	{"id": "ops_clean_focus", "name": "清爽聚焦", "aspect_ratio": "9:16", "base_preset": "minimal_subtitle", "badge": "清爽", "preview_image": "/output/short_ops/ops_clean_focus.png", "description": "高清晰聚焦人像主体与通透白底圆角金句标题"},
	{"id": "ops_ecom_pitch", "name": "电商强卖点", "aspect_ratio": "9:16", "base_preset": "beauty_fast", "badge": "带货", "preview_image": "/output/short_ops/ops_ecom_pitch.png", "description": "顶部卖点利益标 + 右侧亮点勾选清单 + 强转化行动呼吁"},
	{"id": "ops_warm_story", "name": "暖调故事", "aspect_ratio": "9:16", "base_preset": "talking_notes", "badge": "叙事", "preview_image": "/output/short_ops/ops_warm_story.png", "description": "温暖氛围色调与章节式故事笔记浮卡，适配情感与探店"},
	{"id": "ops_cinema_margin", "name": "电影留白", "aspect_ratio": "9:16", "base_preset": "cinema_margin", "badge": "质感", "preview_image": "/output/short_ops/ops_cinema_margin.png", "description": "上下经典电影感留白配居中衬线字幕，高级故事感"},
	{"id": "ops_knowledge_blue", "name": "知识蓝卡", "aspect_ratio": "9:16", "base_preset": "knowledge_blue_card", "badge": "科普", "preview_image": "/output/short_ops/ops_knowledge_blue.png", "description": "深海靛蓝磨砂知识卡片与冰蓝重点步骤强调条"},
	{"id": "ops_hot_news", "name": "热点快讯", "aspect_ratio": "9:16", "base_preset": "knowledge_blue_card", "badge": "快讯", "preview_image": "/output/short_ops/ops_hot_news.png", "description": "醒目顶部快讯栏与滚动要点提示，适配资讯与行业速递"},
	{"id": "ops_trend_mag", "name": "潮流杂志", "aspect_ratio": "9:16", "base_preset": "glass_star_orbit", "badge": "杂志", "preview_image": "/output/short_ops/ops_trend_mag.png", "description": "开场人物前景压字大标 + 时尚杂志级星轨构图"},
	{"id": "ops_minimal_sub", "name": "极简字幕", "aspect_ratio": "9:16", "base_preset": "minimal_subtitle", "badge": "极简", "preview_image": "/output/short_ops/ops_minimal_sub.png", "description": "无多余遮挡的干净高对比双行描边字幕，适配日常口播"},
}

func loadMergedShortOpsTemplates(d *common.Deps) []map[string]any {
	p := resolveAssetFilePath(d, "catalog", "short_ops_templates.json")
	if raw, err := os.ReadFile(p); err == nil && len(raw) > 0 {
		var wrap struct {
			Items     []map[string]any `json:"items"`
			Templates []map[string]any `json:"templates"`
		}
		var list []map[string]any
		if json.Unmarshal(raw, &wrap) == nil {
			if len(wrap.Items) > 0 {
				list = wrap.Items
			} else if len(wrap.Templates) > 0 {
				list = wrap.Templates
			}
		}
		if len(list) == 0 {
			_ = json.Unmarshal(raw, &list)
		}
		if len(list) > 0 {
			for i := range list {
				if strFromAny(list[i]["preview_image"]) == "" {
					if cov := strFromAny(list[i]["cover_image"]); cov != "" {
						list[i]["preview_image"] = cov
					} else if id := strFromAny(list[i]["id"]); id != "" {
						list[i]["preview_image"] = "/output/short_ops/" + id + ".png"
					}
				}
			}
			return list
		}
	}
	return shortOpsTemplates8
}

func resolveShortOpsPreset(templateID string) string {
	for _, t := range shortOpsTemplates8 {
		if strFromAny(t["id"]) == templateID || strFromAny(t["name"]) == templateID {
			return strFromAny(t["base_preset"])
		}
	}
	return resolveMediaWorkerPreset(templateID, "short_ops")
}

func handleListOpsTemplates(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		items := loadMergedShortOpsTemplates(d)
		common.OK(w, map[string]any{"items": items, "total": len(items)})
	}
}

func handleListOpsAccounts(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		rows, err := d.DB.Pool.Query(r.Context(), `
			SELECT id, platform, account_name, open_id, client_key,
			       access_token_encrypted <> '', scopes, status, token_expires_at, meta, created_at
			FROM social_accounts WHERE workspace_id=$1 ORDER BY created_at DESC
		`, claims.WorkspaceID)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询运营账号列表失败")
			return
		}
		defer rows.Close()

		items := make([]map[string]any, 0)
		for rows.Next() {
			var id, plat, name, openID, clientKey, status string
			var hasTok bool
			var scopesRaw, metaRaw []byte
			var expAt *time.Time
			var createdAt time.Time
			if rows.Scan(&id, &plat, &name, &openID, &clientKey, &hasTok, &scopesRaw, &status, &expAt, &metaRaw, &createdAt) == nil {
				items = append(items, map[string]any{
					"id": id, "platform": plat, "account_name": name, "open_id": openID,
					"client_key": clientKey, "has_token": hasTok,
					"scopes": unmarshalJSONOr(scopesRaw, []string{}), "status": status,
					"token_expires_at": expAt, "meta": unmarshalJSONOr(metaRaw, map[string]any{}), "created_at": createdAt,
				})
			}
		}
		common.OK(w, map[string]any{"items": items, "total": len(items)})
	}
}

func handleCreateOpsAccount(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		var req struct {
			Platform     string         `json:"platform"` // douyin | wechat_channels
			AccountName  string         `json:"account_name"`
			OpenID       string         `json:"open_id"`
			ClientKey    string         `json:"client_key"`
			AccessToken  string         `json:"access_token"`
			RefreshToken string         `json:"refresh_token"`
			Scopes       []string       `json:"scopes"`
			Meta         map[string]any `json:"meta"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		plat := strings.ToLower(strings.TrimSpace(req.Platform))
		if plat != "douyin" && plat != "wechat_channels" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "平台仅支持 douyin 或 wechat_channels")
			return
		}
		if strings.TrimSpace(req.AccountName) == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "账号名称不能为空")
			return
		}
		if d.Cipher == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "加密组件未初始化")
			return
		}
		accEnc, _ := d.Cipher.Encrypt(strings.TrimSpace(req.AccessToken))
		refEnc, _ := d.Cipher.Encrypt(strings.TrimSpace(req.RefreshToken))
		status := "connected"
		if plat == "wechat_channels" {
			status = "manual_only"
		}
		if len(req.Scopes) == 0 && plat == "douyin" {
			req.Scopes = []string{"video.create.bind", "official_publish"}
		}
		id := newID("acc")
		_, err := d.DB.Pool.Exec(r.Context(), `
			INSERT INTO social_accounts(id, workspace_id, platform, account_name, open_id, client_key,
				access_token_encrypted, refresh_token_encrypted, scopes, status, meta)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9::jsonb,$10,$11::jsonb)
		`, id, claims.WorkspaceID, plat, strings.TrimSpace(req.AccountName), strings.TrimSpace(req.OpenID),
			strings.TrimSpace(req.ClientKey), accEnc, refEnc, marshalJSON(req.Scopes, "[]"), status, marshalJSON(req.Meta, "{}"))
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "保存运营账号失败")
			return
		}
		common.OK(w, map[string]any{
			"id": id, "platform": plat, "account_name": req.AccountName, "status": status,
			"has_token": req.AccessToken != "", "token_masked": security.MaskAPIKey(req.AccessToken),
		})
	}
}

// handleDeleteOpsAccount DELETE /ops/accounts/{id}：按工作空间隔离安全删除短视频运营账号。
func handleDeleteOpsAccount(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		id := strings.TrimSpace(chi.URLParam(r, "id"))
		if id == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少运营账号 ID")
			return
		}
		_, _ = d.DB.Pool.Exec(r.Context(), `UPDATE publish_tasks SET account_id=NULL WHERE account_id=$1 AND workspace_id=$2`, id, claims.WorkspaceID)
		tag, err := d.DB.Pool.Exec(r.Context(), `DELETE FROM social_accounts WHERE id=$1 AND workspace_id=$2`, id, claims.WorkspaceID)
		if err != nil || tag.RowsAffected() == 0 {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "运营账号不存在")
			return
		}
		common.OK(w, map[string]any{"id": id, "deleted": true})
	}
}
