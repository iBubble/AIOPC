package handlers_admin

import (
	"context"
	"net"
	"net/http"
	"strings"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func resClientIP(r *http.Request) string {
	if r == nil {
		return ""
	}
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		if idx := strings.Index(xff, ","); idx > 0 {
			return strings.TrimSpace(xff[:idx])
		}
		return xff
	}
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		return xri
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && host != "" {
		return host
	}
	return strings.TrimSpace(r.RemoteAddr)
}

// resRecordAudit 独立写入管理后台操作审计日志至 admin_audit_logs 表（不依赖 audit.go）。
func resRecordAudit(ctx context.Context, d *common.Deps, r *http.Request, action, resourceType, resourceID, summary string, detail map[string]any) {
	if !resHasDB(d) {
		return
	}
	var opID, opUser string
	if claims, ok := security.ClaimsFromContext(ctx); ok {
		opID = claims.UserID
		opUser = claims.Username
	} else if r != nil {
		if claims, ok := security.ClaimsFromContext(r.Context()); ok {
			opID = claims.UserID
			opUser = claims.Username
		}
	}
	if opID == "" {
		opID = "system"
	}
	if opUser == "" {
		opUser = "system"
	}
	if detail == nil {
		detail = map[string]any{}
	}
	auditID := "aud_" + uuid.NewString()[:12]
	_, _ = d.DB.Pool.Exec(ctx, `
		INSERT INTO admin_audit_logs(id, operator_user_id, operator_username, action, resource_type, resource_id, summary, detail, client_ip)
		VALUES($1, $2, $3, $4, $5, $6, $7, $8::jsonb, $9)
	`, auditID, opID, opUser, action, resourceType, resourceID, summary, resMarshalJSON(detail, "{}"), resClientIP(r))
}

// registerResourceAdminRoutes 按 RBAC 细粒度权限点挂载大模型治理、提示词库与各类素材管理路由。
func registerResourceAdminRoutes(r chi.Router, d *common.Deps) {
	resRegisterRoutesWithStore(r, d, resNewPGModelStore(d))
}

func resRegisterRoutesWithStore(r chi.Router, d *common.Deps, modelStore resProviderStore) {
	var rbac *security.RBACService
	if d != nil {
		rbac = d.RBAC
	}
	perm := func(code string) func(http.Handler) http.Handler {
		return security.RequirePermission(rbac, code)
	}

	// 1. 大模型与全驱渠道设置
	r.With(perm("admin:models:view")).Get("/models/policy", resHandleGetModelPolicy(d, modelStore))
	r.With(perm("admin:models:manage")).Put("/models/policy", resHandleUpdateModelPolicy(d, modelStore))
	r.With(perm("admin:models:view")).Get("/models/providers", resHandleListModelProviders(d, modelStore))
	r.With(perm("admin:models:manage")).Post("/models/providers", resHandleCreateModelProvider(d, modelStore))
	r.With(perm("admin:models:manage")).Put("/models/providers/{id}", resHandleUpdateModelProvider(d, modelStore))
	r.With(perm("admin:models:manage")).Delete("/models/providers/{id}", resHandleDeleteModelProvider(d, modelStore))
	r.With(perm("admin:models:manage")).Post("/models/providers/{id}/test", resHandleTestModelProvider(d, modelStore))
	r.With(perm("admin:models:manage")).Post("/models/providers/{id}/fetch-models", resHandleFetchProviderModels(d, modelStore))

	// 2. 提示词、导演包与分镜剧本模板管理
	r.With(perm("admin:prompts:view")).Get("/prompts/templates", resHandleListPrompts(d))
	r.With(perm("admin:prompts:manage")).Post("/prompts/templates", resHandleCreatePrompt(d))
	r.With(perm("admin:prompts:manage")).Put("/prompts/templates/{id}", resHandleUpdatePrompt(d))
	r.With(perm("admin:prompts:manage")).Delete("/prompts/templates/{id}", resHandleDeletePrompt(d))
	r.With(perm("admin:prompts:view")).Get("/prompts/packs", resHandleListPromptPacks(d))
	r.With(perm("admin:prompts:manage")).Put("/prompts/packs/{id}", resHandleUpdatePromptPack(d))
	r.With(perm("admin:prompts:manage")).Delete("/prompts/packs/{id}", resHandleDeletePromptPack(d))
	r.With(perm("admin:prompts:view")).Get("/prompts/director-scripts", resHandleListDirectorScripts(d))
	r.With(perm("admin:prompts:manage")).Post("/prompts/director-scripts", resHandleCreateDirectorScript(d))
	r.With(perm("admin:prompts:manage")).Put("/prompts/director-scripts/{id}", resHandleUpdateDirectorScript(d))
	r.With(perm("admin:prompts:manage")).Delete("/prompts/director-scripts/{id}", resHandleDeleteDirectorScript(d))
	r.With(perm("admin:prompts:view")).Get("/prompts/craft", resListPromptCraft(d))
	r.With(perm("admin:prompts:manage")).Post("/prompts/craft", resCreatePromptCraft(d))
	r.With(perm("admin:prompts:manage")).Put("/prompts/craft/{id}", resUpdatePromptCraft(d))
	r.With(perm("admin:prompts:manage")).Delete("/prompts/craft/{id}", resDeletePromptCraft(d))
	r.With(perm("admin:prompts:manage")).Post("/prompts/craft/batch", resBatchPromptCraft(d))

	// 3. 全站媒体素材与五大资产库管理
	r.With(perm("admin:assets:view")).Get("/assets/media", resHandleListMediaAssets(d))
	r.With(perm("admin:assets:view")).Post("/assets/media/batch-zip", resHandleBatchZIPMediaAssets(d))
	r.With(perm("admin:assets:manage")).Post("/assets/media/batch-delete", resHandleBatchDeleteMediaAssets(d))
	r.With(perm("admin:assets:manage")).Delete("/assets/media/{id}", resHandleDeleteMediaAsset(d))
	r.With(perm("admin:assets:view")).Get("/assets/characters", resHandleListCharacters(d))
	r.With(perm("admin:assets:manage")).Post("/assets/characters/batch", resHandleBatchCharacters(d))
	r.With(perm("admin:assets:manage")).Post("/assets/characters", resHandleCreateCharacter(d))
	r.With(perm("admin:assets:manage")).Put("/assets/characters/{id}", resHandleUpdateCharacter(d))
	r.With(perm("admin:assets:manage")).Delete("/assets/characters/{id}", resHandleDeleteCharacter(d))
	r.With(perm("admin:assets:view")).Get("/assets/motions", resHandleListMotions(d))
	r.With(perm("admin:assets:manage")).Post("/assets/motions/batch", resHandleBatchMotions(d))
	r.With(perm("admin:assets:manage")).Put("/assets/motions/{id}", resHandleUpdateMotion(d))
	r.With(perm("admin:assets:manage")).Post("/assets/motions/{id}/review", resHandleReviewMotion(d))
	r.With(perm("admin:assets:manage")).Delete("/assets/motions/{id}", resHandleDeleteMotion(d))
	r.With(perm("admin:assets:view")).Get("/assets/voices", resHandleListVoices(d))
	r.With(perm("admin:assets:manage")).Post("/assets/voices/batch", resHandleBatchVoices(d))
	r.With(perm("admin:assets:manage")).Post("/assets/voices", resHandleCreateVoice(d))
	r.With(perm("admin:assets:manage")).Put("/assets/voices/{id}", resHandleUpdateVoice(d))
	r.With(perm("admin:assets:manage")).Delete("/assets/voices/{id}", resHandleDeleteVoice(d))
	r.With(perm("admin:assets:view")).Get("/assets/avatars", resHandleListAvatars(d))
	r.With(perm("admin:assets:manage")).Post("/assets/avatars/batch", resHandleBatchAvatars(d))
	r.With(perm("admin:assets:manage")).Post("/assets/avatars", resHandleCreateAvatar(d))
	r.With(perm("admin:assets:manage")).Put("/assets/avatars/{id}", resHandleUpdateAvatar(d))
	r.With(perm("admin:assets:manage")).Delete("/assets/avatars/{id}", resHandleDeleteAvatar(d))
	r.With(perm("admin:assets:view")).Get("/assets/talking-templates", resHandleListTalkingTemplates(d))
	r.With(perm("admin:assets:manage")).Post("/assets/talking-templates/batch", resHandleBatchTalkingTemplates(d))
	r.With(perm("admin:assets:manage")).Post("/assets/talking-templates", resHandleCreateTalkingTemplate(d))
	r.With(perm("admin:assets:manage")).Put("/assets/talking-templates/{id}", resHandleUpdateTalkingTemplate(d))
	r.With(perm("admin:assets:manage")).Delete("/assets/talking-templates/{id}", resHandleDeleteTalkingTemplate(d))

	// 4. 4,070 参考图库治理、19+ 口播模板与导演策略库审计记录
	r.With(perm("admin:assets:view")).Get("/assets/reference-gallery", resHandleListReferenceGallery(d))
	r.With(perm("admin:assets:manage")).Put("/assets/reference-gallery/settings", resHandleUpdateReferenceGallerySettings(d))
	r.With(perm("admin:assets:manage")).Post("/assets/reference-gallery/batch", resHandleBatchReferenceGallery(d))
	r.With(perm("admin:assets:manage")).Put("/assets/reference-gallery/{id}", resHandleGovernReferenceGalleryItem(d))
	r.With(perm("admin:assets:view")).Get("/assets/talking-overview", resHandleListTalkingOverview(d))
	r.With(perm("admin:assets:manage")).Post("/assets/talking-overview/{id}/audit", resHandleAuditTalkingTemplate(d))
	r.With(perm("admin:assets:view")).Get("/assets/director-strategies", resHandleListDirectorStrategiesAdmin(d))
	r.With(perm("admin:assets:manage")).Post("/assets/director-strategies/{id}/audit", resHandleAuditDirectorStrategy(d))
	r.With(perm("admin:assets:view")).Get("/assets/catalog-audits", resHandleListCatalogAudits(d))
}
