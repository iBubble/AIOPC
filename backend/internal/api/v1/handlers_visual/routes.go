package handlers_visual

import (
	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/go-chi/chi/v5"
)

// RegisterRoutes 注册视觉与导演引擎业务包（7 大模块全部真实路由）。
func RegisterRoutes(r chi.Router, d *common.Deps) {
	registerVisualRetryHandlers(d)
	r.Group(func(pr chi.Router) {
		pr.Use(security.AuthMiddleware(d.Sessions))

		// 模块 03：智能图片生成 & 电商制图
		pr.Group(func(im chi.Router) {
			im.Use(common.RequireAnyPermission(d, "menu:image-gen"))
			im.Post("/images/generate", handleImageGenerate(d))
			im.Post("/images/edit", handleImageEdit(d))
			im.Get("/images/loras", handleListImageLoRAs(d))
			im.Get("/ecommerce/templates", handleEcommerceTemplates(d))
			im.Post("/ecommerce/organize-copy", handleEcommerceOrganizeCopy(d))
			im.Get("/ecommerce/projects", handleListEcommerceProjects(d))
			im.Post("/ecommerce/projects", handleCreateEcommerceProject(d))
			im.Get("/ecommerce/projects/{id}", handleGetEcommerceProject(d))
			im.Post("/ecommerce/projects/batch-delete", handleBatchDeleteEcommerceProjects(d))
			im.Delete("/ecommerce/projects/{id}", handleDeleteEcommerceProject(d))
			im.Post("/ecommerce/projects/{id}/retry-failed", handleRetryEcommerceFailed(d))
			im.Post("/ecommerce/projects/{id}/regenerate", handleRegenerateEcommerceProject(d))
			im.Post("/ecommerce/projects/{id}/slots/{slot_key}/regenerate", handleRegenerateEcommerceSlot(d))
			im.Get("/ecommerce/projects/{id}/zip", handleDownloadEcommerceZIP(d))
		})

		// 模块 04：视频生成 & 全功能导演台
		pr.With(common.RequireAnyPermission(d, "menu:video-gen", "menu:director-storyboard")).Post("/prompts/h3-rewrite", handleH3PromptRewrite(d))
		pr.Group(func(vd chi.Router) {
			vd.Use(common.RequireAnyPermission(d, "menu:video-gen"))
			vd.Post("/videos/generate", handleVideoGenerate(d))
			vd.Post("/videos/ai-write", handleVideoAIWrite(d))
			vd.Post("/videos/long-write", handleVideoLongWrite(d))
			vd.Post("/videos/grid-storyboard/split", handleGridStoryboardSplit(d))
			vd.Post("/videos/grid-storyboard/compose", handleGridStoryboardCompose(d))
			vd.Post("/videos/grid-storyboard/tasks/{task_id}/segments/{seg_index}/regenerate", handleGridStoryboardRegenerateSegment(d))
			vd.Post("/videos/grid-storyboard/tasks/{task_id}/restitch", handleGridStoryboardRestitch(d))
			vd.Post("/videos/director/submit", handleDirectorSubmit(d))
		})

		// 模块 05：360度商品展示
		pr.Group(func(p3 chi.Router) {
			p3.Use(common.RequireAnyPermission(d, "menu:product-360"))
			p3.Get("/product-360/capabilities", handleProduct360Capabilities(d))
			p3.Post("/product-360/generate", handleProduct360Generate(d))
			p3.Get("/product-360/tasks", handleListProduct360Tasks(d))
			p3.Post("/product-360/tasks/{id}/back-view/confirm", handleProduct360BackConfirm(d))
			p3.Post("/product-360/tasks/{id}/back-view/regenerate", handleProduct360BackRegenerate(d))
		})

		// 模块 07：AI 影视导演分镜系统（含宫格看图写词与修图诊断/复审）
		pr.Group(func(dr chi.Router) {
			dr.Use(common.RequireAnyPermission(d, "menu:director-storyboard"))
			dr.Post("/director/generate", handleDirectorScriptGenerate(d))
			dr.Post("/director/storyboard-shots", handleDirectorStoryboardShots(d))
			dr.Post("/director/image-repair-plan", handleDirectorImageRepairPlan(d))
			dr.Post("/director/image-repair-review", handleDirectorImageRepairReview(d))
			dr.Get("/director/templates", handleDirectorTemplates(d))
			dr.Get("/director/works", handleDirectorWorks(d))
			dr.Get("/director/scripts", handleListDirectorScripts(d))
			dr.Delete("/director/scripts/{id}", handleDeleteDirectorScript(d))
			dr.Get("/director/scripts/{id}/export", handleExportDirectorScript(d))
		})

		// 模块 11：视频高清处理
		pr.Group(func(hd chi.Router) {
			hd.Use(common.RequireAnyPermission(d, "menu:video-hd"))
			hd.Post("/video-hd/upscale", handleVideoHDUpscale(d))
			hd.Post("/video-hd/{task_id}/confirm", handleVideoHDConfirm(d))
		})

		// 模块 12：角色资源库 & 视频模板库（只读检索供全站 @ 引用；写操作与制模受菜单权限保护）
		pr.Get("/characters", handleListCharacters(d))
		pr.Get("/characters/gallery", HandleListReferenceGallery(d))
		pr.Get("/characters/gallery/image", HandleFetchReferenceGalleryImage(d))
		pr.Head("/characters/gallery/image", HandleFetchReferenceGalleryImage(d))
		pr.Get("/motion-templates", handleListMotionTemplates(d))
		pr.Get("/motion-templates/open-datasets", handleMotionOpenDatasets(d))
		pr.Group(func(cw chi.Router) {
			cw.Use(common.RequireAnyPermission(d, "menu:character-lib", "menu:video-analysis", "menu:video-replica", "menu:drama-workshop"))
			cw.Post("/characters", handleCreateCharacter(d))
			cw.Delete("/characters/{id}", handleDeleteCharacter(d))
			cw.Post("/characters/gallery/save", HandleSaveReferenceGalleryAsset(d))
			cw.Post("/motion-templates/from-video", handleMotionTemplateFromVideo(d))
			cw.Post("/motion-templates/import", handleImportMotionTemplate(d))
			cw.Post("/motion-templates/{id}/approve", handleApproveMotionTemplate(d))
			cw.Delete("/motion-templates/{id}", handleDeleteMotionTemplate(d))
		})
	})
}
