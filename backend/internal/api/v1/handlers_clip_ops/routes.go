package handlers_clip_ops

import (
	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/go-chi/chi/v5"
)

// RegisterRoutes 注册智能剪辑、微信客服运营、视频分析复刻、短剧工坊、历史项目与提示词库业务包。
func RegisterRoutes(r chi.Router, d *common.Deps) {
	registerClipOpsRetryHandlers(d)
	startPublishTaskScheduler(d)
	// 企业微信客服官方公网 HTTPS 回调（微信服务器调用，免用户 JWT，依赖回调 Token/AES 验签）
	r.Get("/wechat-agent/callback", handleWeChatCallbackVerify(d))
	r.Post("/wechat-agent/callback", handleWeChatCallbackEvent(d))

	r.Group(func(pr chi.Router) {
		pr.Use(security.AuthMiddleware(d.Sessions))

		// 智能剪辑 / 口播模板 / 剪映与 OTIO 导出 / 分发复盘 (模块 06)
		pr.Get("/clips/projects", handleListClipProjects(d))
		pr.Post("/clips/projects", handleCreateClipProject(d))
		pr.Get("/clips/projects/{id}", handleGetClipProject(d))
		pr.Delete("/clips/projects/{id}", handleDeleteClipProject(d))
		pr.Post("/clips/projects/{id}/analyze", handleAnalyzeClipProject(d))
		pr.Get("/clips/projects/{id}/candidates", handleListClipCandidates(d))
		pr.Post("/clips/projects/{id}/candidates", handleCreateClipCandidate(d))
		pr.Patch("/clips/candidates/{cid}", handlePatchClipCandidate(d))
		pr.Get("/clips/projects/{id}/versions", handleListClipVersions(d))
		pr.Post("/clips/projects/{id}/versions", handleClipVersionAction(d))
		pr.Post("/clips/projects/{id}/render", handleRenderClipProject(d))
		pr.Get("/clips/templates", handleListClipTemplates(d))
		pr.Post("/clips/talking-render", handleTalkingRender(d))
		pr.Post("/clips/projects/{id}/export/jianying", handleExportJianying(d))
		pr.Post("/clips/projects/{id}/export/otio", handleExportOTIO(d))
		pr.Get("/clips/analytics", handleListClipAnalytics(d))
		pr.Post("/clips/analytics", handleCreateClipAnalytics(d))
		pr.Patch("/clips/analytics/{id}", handlePatchClipAnalytics(d))
		pr.Delete("/clips/analytics/{id}", handleDeleteClipAnalytics(d))

		// 微信智能客服与短视频运营矩阵 (模块 02)
		pr.Get("/kf/channel", handleGetKFChannel(d))
		pr.Put("/kf/channel", handlePutKFChannel(d))
		pr.Post("/kf/channel/test", handleTestKFChannel(d))
		pr.Get("/kf/rules", handleListKFRules(d))
		pr.Post("/kf/rules", handleCreateKFRule(d))
		pr.Put("/kf/rules/{id}", handleUpdateKFRule(d))
		pr.Delete("/kf/rules/{id}", handleDeleteKFRule(d))
		pr.Post("/kf/debug/chat", handleKFDebugChat(d))
		pr.Post("/kf/debug/simulate", handleKFDebugSimulate(d))
		pr.Get("/kf/conversations", handleListKFConversations(d))
		pr.Get("/kf/conversations/{id}/messages", handleListKFMessages(d))
		pr.Post("/kf/conversations/{id}/messages", handleSendKFHumanReply(d))
		pr.Post("/kf/conversations/{id}/takeover", handleKFTakeover(d))
		pr.Get("/ops/accounts", handleListOpsAccounts(d))
		pr.Post("/ops/accounts", handleCreateOpsAccount(d))
		pr.Delete("/ops/accounts/{id}", handleDeleteOpsAccount(d))
		pr.Get("/ops/templates", handleListOpsTemplates(d))
		pr.Post("/ops/videos/render", handleOpsRenderVideo(d))
		pr.Get("/ops/publish-tasks", handleListOpsPublishTasks(d))
		pr.Post("/ops/publish-tasks", handleCreateOpsPublishTask(d))
		pr.Delete("/ops/publish-tasks/{id}", handleDeleteOpsPublishTask(d))

		// 视频分析 (模块 15) & 视频复刻 (模块 16)
		pr.Post("/analysis/extract", handleAnalysisExtract(d))
		pr.Post("/analysis/motion-replica", handleAnalysisMotionReplica(d))
		pr.Post("/replica/white-model", handleReplicaWhiteModel(d))
		pr.Post("/replica/original/analyze", handleReplicaOriginalAnalyze(d))
		pr.Post("/replica/original/start", handleReplicaOriginalStart(d))

		// 短剧复刻工坊 (模块 19) & 历史项目 (模块 17) & 提示词库 (模块 18)
		pr.Post("/drama/decompose", handleDramaDecompose(d))
		pr.Get("/drama/projects", handleListDramaProjects(d))
		pr.Get("/drama/projects/{id}", handleGetDramaProject(d))
		pr.Delete("/drama/projects/{id}", handleDeleteDramaProject(d))
		pr.Get("/history/reports", handleListHistoryReports(d))
		pr.Get("/history/reports/{id}", handleGetHistoryReport(d))
		pr.Delete("/history/reports/{id}", handleDeleteHistoryReport(d))
		pr.Get("/history/export", handleExportHistoryReports(d))
		pr.Get("/prompt-library/packs", handleListPromptPacks(d))
		pr.Post("/prompt-library/packs", handleSavePromptPack(d))
		pr.Delete("/prompt-library/packs/{id}", handleDeletePromptPack(d))
		pr.Get("/prompt-library/packs/{id}/export", handleExportPromptPack(d))
		pr.Post("/prompt-library/packs/import", handleImportPromptPack(d))
		pr.Get("/prompt-library/prompts", handleListMasterPrompts(d))
	})
}
