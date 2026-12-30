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
		pr.Post("/images/generate", handleImageGenerate(d))
		pr.Post("/images/edit", handleImageEdit(d))
		pr.Get("/images/loras", handleListImageLoRAs(d))
		pr.Get("/ecommerce/templates", handleEcommerceTemplates(d))
		pr.Post("/ecommerce/organize-copy", handleEcommerceOrganizeCopy(d))
		pr.Get("/ecommerce/projects", handleListEcommerceProjects(d))
		pr.Post("/ecommerce/projects", handleCreateEcommerceProject(d))
		pr.Get("/ecommerce/projects/{id}", handleGetEcommerceProject(d))
		pr.Post("/ecommerce/projects/batch-delete", handleBatchDeleteEcommerceProjects(d))
		pr.Delete("/ecommerce/projects/{id}", handleDeleteEcommerceProject(d))
		pr.Post("/ecommerce/projects/{id}/retry-failed", handleRetryEcommerceFailed(d))
		pr.Post("/ecommerce/projects/{id}/slots/{slot_key}/regenerate", handleRegenerateEcommerceSlot(d))
		pr.Get("/ecommerce/projects/{id}/zip", handleDownloadEcommerceZIP(d))

		// 模块 04：视频生成 & 全功能导演台
		pr.Post("/prompts/h3-rewrite", handleH3PromptRewrite(d))
		pr.Post("/videos/generate", handleVideoGenerate(d))
		pr.Post("/videos/ai-write", handleVideoAIWrite(d))
		pr.Post("/videos/long-write", handleVideoLongWrite(d))
		pr.Post("/videos/grid-storyboard/split", handleGridStoryboardSplit(d))
		pr.Post("/videos/grid-storyboard/compose", handleGridStoryboardCompose(d))
		pr.Post("/videos/director/submit", handleDirectorSubmit(d))

		// 模块 05：360度商品展示
		pr.Get("/product-360/capabilities", handleProduct360Capabilities(d))
		pr.Post("/product-360/generate", handleProduct360Generate(d))
		pr.Get("/product-360/tasks", handleListProduct360Tasks(d))
		pr.Post("/product-360/tasks/{id}/back-view/confirm", handleProduct360BackConfirm(d))
		pr.Post("/product-360/tasks/{id}/back-view/regenerate", handleProduct360BackRegenerate(d))

		// 模块 07：AI 影视导演分镜系统（含宫格看图写词与修图诊断/复审）
		pr.Post("/director/generate", handleDirectorScriptGenerate(d))
		pr.Post("/director/storyboard-shots", handleDirectorStoryboardShots(d))
		pr.Post("/director/image-repair-plan", handleDirectorImageRepairPlan(d))
		pr.Post("/director/image-repair-review", handleDirectorImageRepairReview(d))
		pr.Get("/director/templates", handleDirectorTemplates(d))
		pr.Get("/director/works", handleDirectorWorks(d))
		pr.Get("/director/scripts", handleListDirectorScripts(d))
		pr.Delete("/director/scripts/{id}", handleDeleteDirectorScript(d))
		pr.Get("/director/scripts/{id}/export", handleExportDirectorScript(d))

		// 模块 11：视频高清处理
		pr.Post("/video-hd/upscale", handleVideoHDUpscale(d))
		pr.Post("/video-hd/{task_id}/confirm", handleVideoHDConfirm(d))

		// 模块 12：角色资源库 & 视频模板库
		pr.Get("/characters", handleListCharacters(d))
		pr.Post("/characters", handleCreateCharacter(d))
		pr.Delete("/characters/{id}", handleDeleteCharacter(d))
		pr.Get("/characters/gallery", HandleListReferenceGallery(d))
		pr.Get("/characters/gallery/image", HandleFetchReferenceGalleryImage(d))
		pr.Head("/characters/gallery/image", HandleFetchReferenceGalleryImage(d))
		pr.Post("/characters/gallery/save", HandleSaveReferenceGalleryAsset(d))
		pr.Get("/motion-templates", handleListMotionTemplates(d))
		pr.Post("/motion-templates/from-video", handleMotionTemplateFromVideo(d))
		pr.Post("/motion-templates/import", handleImportMotionTemplate(d))
		pr.Post("/motion-templates/{id}/approve", handleApproveMotionTemplate(d))
		pr.Delete("/motion-templates/{id}", handleDeleteMotionTemplate(d))
		pr.Get("/motion-templates/open-datasets", handleMotionOpenDatasets(d))
	})
}
