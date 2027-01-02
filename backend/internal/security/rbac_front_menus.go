package security

import (
	"net/http"
	"strings"
)

var builtinFrontMenuPermissions = []PermissionDef{
	{Code: "menu:ai-assistant", Module: "front_hub", Name: "AI 智能助手", Description: "访问前台 01 · AI 智能助手工作台", Kind: "front_menu", SortOrder: 310},
	{Code: "menu:image-gen", Module: "front_visual", Name: "图片生成", Description: "访问前台 03 · 图片生成与电商套图工作台", Kind: "front_menu", SortOrder: 330},
	{Code: "menu:video-gen", Module: "front_visual", Name: "视频生成", Description: "访问前台 04 · 视频生成与全功能导演台", Kind: "front_menu", SortOrder: 340},
	{Code: "menu:product-360", Module: "front_visual", Name: "360度商品展示", Description: "访问前台 05 · 360度商品环绕展示", Kind: "front_menu", SortOrder: 350},
	{Code: "menu:director-storyboard", Module: "front_visual", Name: "导演分镜系统", Description: "访问前台 07 · 导演分镜系统", Kind: "front_menu", SortOrder: 360},
	{Code: "menu:video-hd", Module: "front_visual", Name: "视频高清处理", Description: "访问前台 11 · 视频超分与无水印验收", Kind: "front_menu", SortOrder: 370},
	{Code: "menu:digital-human", Module: "front_avatar_audio", Name: "数字人", Description: "访问前台 08 · 数字人 6 模式创作工作台", Kind: "front_menu", SortOrder: 380},
	{Code: "menu:music-studio", Module: "front_avatar_audio", Name: "音乐创作", Description: "访问前台 09 · AI 音乐创作与音频扒谱", Kind: "front_menu", SortOrder: 390},
	{Code: "menu:voice-lab", Module: "front_avatar_audio", Name: "语音实验室", Description: "访问前台 10 · 共享音色库与声音克隆", Kind: "front_menu", SortOrder: 400},
	{Code: "menu:smart-clip", Module: "front_clip_ops", Name: "智能剪辑", Description: "访问前台 06 · 智能剪辑与口播模板", Kind: "front_menu", SortOrder: 410},
	{Code: "menu:video-analysis", Module: "front_clip_ops", Name: "视频分析", Description: "访问前台 15 · 深度与人体白模视频分析", Kind: "front_menu", SortOrder: 420},
	{Code: "menu:video-replica", Module: "front_clip_ops", Name: "视频复刻", Description: "访问前台 16 · 白模迁移与单人替换复刻", Kind: "front_menu", SortOrder: 430},
	{Code: "menu:drama-workshop", Module: "front_clip_ops", Name: "短剧复刻工坊", Description: "访问前台 19 · 短剧拆解与分镜归档", Kind: "front_menu", SortOrder: 440},
	{Code: "menu:wechat-kf", Module: "front_clip_ops", Name: "微信智能客服", Description: "访问前台 02 · 微信智能客服与短视频运营", Kind: "front_menu", SortOrder: 450},
	{Code: "menu:character-lib", Module: "front_assets_system", Name: "角色资源库", Description: "访问前台 12 · 姿态服饰人像与视频模板库", Kind: "front_menu", SortOrder: 460},
	{Code: "menu:asset-lib", Module: "front_assets_system", Name: "素材库", Description: "访问前台 13 · 统一媒体资产与分片上传", Kind: "front_menu", SortOrder: 470},
	{Code: "menu:prompt-library", Module: "front_assets_system", Name: "提示词库", Description: "访问前台 18 · 提示词库与导演包管理", Kind: "front_menu", SortOrder: 475},
	{Code: "menu:history-projects", Module: "front_assets_system", Name: "历史项目", Description: "访问前台 17 · 历史项目检索与记忆导出", Kind: "front_menu", SortOrder: 480},
	{Code: "menu:api-config", Module: "front_assets_system", Name: "API 接入", Description: "访问前台 14 · 外部大模型与 API 接入配置", Kind: "front_menu", SortOrder: 490},
	{Code: "menu:system-center", Module: "front_assets_system", Name: "系统中心", Description: "访问前台 20 · 算力硬件监测与版本日志", Kind: "front_menu", SortOrder: 500},
	{Code: "menu:member-center", Module: "front_assets_system", Name: "会员中心", Description: "访问前台 21 · 账号安全与套餐卡密中心", Kind: "front_menu", SortOrder: 510},
}

var defaultExcludedCreatorMenus = map[string]bool{
	"menu:prompt-library": true,
	"menu:api-config":     true,
	"menu:system-center":  true,
}

// FrontMenuPermissionCode 将前台模块 slug 转换为对应的权限码。
func FrontMenuPermissionCode(slug string) string {
	return "menu:" + strings.TrimSpace(slug)
}

// FrontMenuPermissionCodes 返回全部 21 个前台菜单权限码列表。
func FrontMenuPermissionCodes() []string {
	out := make([]string, len(builtinFrontMenuPermissions))
	for i, p := range builtinFrontMenuPermissions {
		out[i] = p.Code
	}
	return out
}

// DefaultCreatorFrontMenuPermissions 返回内置创作者默认拥有的 18 项前台菜单权限码。
func DefaultCreatorFrontMenuPermissions() []string {
	out := make([]string, 0, len(builtinFrontMenuPermissions)-len(defaultExcludedCreatorMenus))
	for _, p := range builtinFrontMenuPermissions {
		if !defaultExcludedCreatorMenus[p.Code] {
			out = append(out, p.Code)
		}
	}
	return out
}

// RequireAnyPermission 校验登录用户是否具备指定权限码中的任意一项。
func RequireAnyPermission(rbac *RBACService, permCodes ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, ok := ClaimsFromContext(r.Context())
			if !ok {
				writeAuthError(w, http.StatusUnauthorized, 40101, "未认证请求，请先登录")
				return
			}
			if rbac == nil {
				allAdmin := len(permCodes) > 0
				for _, c := range permCodes {
					if !strings.HasPrefix(c, "admin:") {
						allAdmin = false
						break
					}
				}
				if allAdmin && !strings.EqualFold(strings.TrimSpace(claims.Role), "admin") {
					writeAuthError(w, http.StatusForbidden, 40301, "权限不足，该操作仅限管理员执行")
					return
				}
				next.ServeHTTP(w, r)
				return
			}
			_, perms, err := rbac.GetUserRolesAndPermissions(r.Context(), claims.UserID, claims.Role)
			if err != nil {
				writeAuthError(w, http.StatusInternalServerError, 50001, "校验用户权限失败")
				return
			}
			if len(permCodes) == 0 {
				next.ServeHTTP(w, r)
				return
			}
			permSet := make(map[string]struct{}, len(perms))
			for _, p := range perms {
				permSet[p] = struct{}{}
			}
			for _, need := range permCodes {
				if _, has := permSet[need]; has {
					next.ServeHTTP(w, r)
					return
				}
			}
			writeAuthError(w, http.StatusForbidden, 40301, "权限不足，当前角色未开通对应功能菜单权限")
		})
	}
}
