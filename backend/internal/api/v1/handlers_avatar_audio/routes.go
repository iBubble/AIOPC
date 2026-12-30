package handlers_avatar_audio

import (
	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/go-chi/chi/v5"
)

// RegisterRoutes 注册数字人与音频业务包全部真实业务接口（数字人 6 模式 / 音乐创作 / 语音实验室 / 全局 F1 STT）。
func RegisterRoutes(r chi.Router, d *common.Deps) {
	h := NewHandler(d)
	h.registerAvatarAudioRetryHandlers()

	r.Group(func(pr chi.Router) {
		pr.Use(security.AuthMiddleware(d.Sessions))

		// 数字人 6 模式 (模块 08)
		pr.Group(func(dh chi.Router) {
			dh.Use(common.RequireAnyPermission(d, "menu:digital-human"))
			dh.Post("/digital-human/text-avatar", h.handleTextAvatar)
			dh.Post("/digital-human/long-audio", h.handleLongAudio)
			dh.Post("/digital-human/video-avatar", h.handleVideoAvatar)
			dh.Post("/digital-human/faceless-dubbing", h.handleFacelessDubbing)
			dh.Post("/digital-human/faceless-dubbing/save-voice", h.handleFacelessSaveTempVoice)
			dh.Post("/digital-human/hd-fixed", h.handleHDFixed)
			dh.Post("/digital-human/speech/preview", h.handleDigitalHumanSpeechPreview)
			dh.Post("/digital-human/translate", h.handleDigitalHumanTranslate)
			dh.Get("/digital-human/presets", h.handleDigitalHumanPresets)
			dh.Get("/digital-human/public-avatars", h.handlePublicAvatars)
			dh.Get("/digital-human/custom-roles", h.handleListCustomRoles)
			dh.Post("/digital-human/custom-roles", h.handleCreateCustomRole)
			dh.Delete("/digital-human/custom-roles/{id}", h.handleDeleteCustomRole)
			dh.Get("/digital-human/channels", h.handleGetChannels)
			dh.Put("/digital-human/channels", h.handlePutChannels)
			dh.Post("/digital-human/full-drive/match-actions", h.handleFullDriveMatchActions)
			dh.Post("/digital-human/full-drive/voices/clone", h.handleFullDriveCloudVoiceClone)
			dh.Get("/digital-human/full-drive/voices/{voice_id}", h.handleFullDriveCloudVoiceStatus)
			dh.Post("/digital-human/full-drive/speech", h.handleFullDriveCloudSpeech)
			dh.Get("/digital-human/full-drive/speech/{tts_task_id}", h.handleFullDriveCloudSpeechStatus)
			dh.Post("/digital-human/full-drive/submit", h.handleFullDriveSubmit)
			dh.Get("/digital-human/full-drive/tasks/{remote_id}", h.handleGetFullDriveTask)
		})

		// 音乐创作 (模块 09)
		pr.Group(func(ms chi.Router) {
			ms.Use(common.RequireAnyPermission(d, "menu:music-studio"))
			ms.Post("/music/polish-style", h.handleMusicPolishStyle)
			ms.Post("/music/generate-lyrics", h.handleMusicGenerateLyrics)
			ms.Post("/music/generate", h.handleMusicGenerate)
			ms.Get("/music/tasks", h.handleListMusicTasks)
			ms.Get("/music/tasks/{id}", h.handleGetMusicTaskDetail)
			ms.Post("/music/transcribe", h.handleMusicTranscribe)
			ms.Get("/music/backend-status", h.handleMusicBackendStatus)
		})

		// 语音实验室 & 全局 F1 中文语音转文字 (模块 10：只读音色列表及 F1 STT 全员可用)
		pr.Get("/voices", h.handleListVoices)
		pr.Get("/voices/{id}/sample", h.handleVoiceSample)
		pr.Get("/voices/dialects", h.handleListDialects)
		pr.Post("/audio/stt", h.handleAudioSTT)
		pr.Group(func(vl chi.Router) {
			vl.Use(common.RequireAnyPermission(d, "menu:voice-lab", "menu:digital-human", "menu:wechat-kf"))
			vl.Post("/voices/clone", h.handleCloneVoice)
			vl.Delete("/voices/{id}", h.handleDeleteVoice)
			vl.Post("/voices/tts", h.handleVoiceTTS)
			vl.Post("/voices/convert", h.handleVoiceConvert)
			vl.Post("/voices/separate", h.handleVoiceSeparate)
			vl.Get("/voices/volc-catalog", h.handleVolcCatalog)
			vl.Post("/voices/volc-synthesize", h.handleVolcSynthesize)
		})
	})
}
