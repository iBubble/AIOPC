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
		pr.Post("/digital-human/text-avatar", h.handleTextAvatar)
		pr.Post("/digital-human/long-audio", h.handleLongAudio)
		pr.Post("/digital-human/video-avatar", h.handleVideoAvatar)
		pr.Post("/digital-human/faceless-dubbing", h.handleFacelessDubbing)
		pr.Post("/digital-human/faceless-dubbing/save-voice", h.handleFacelessSaveTempVoice)
		pr.Post("/digital-human/hd-fixed", h.handleHDFixed)
		pr.Post("/digital-human/speech/preview", h.handleDigitalHumanSpeechPreview)
		pr.Post("/digital-human/translate", h.handleDigitalHumanTranslate)
		pr.Get("/digital-human/presets", h.handleDigitalHumanPresets)
		pr.Get("/digital-human/public-avatars", h.handlePublicAvatars)
		pr.Get("/digital-human/custom-roles", h.handleListCustomRoles)
		pr.Post("/digital-human/custom-roles", h.handleCreateCustomRole)
		pr.Delete("/digital-human/custom-roles/{id}", h.handleDeleteCustomRole)
		pr.Get("/digital-human/channels", h.handleGetChannels)
		pr.Put("/digital-human/channels", h.handlePutChannels)
		pr.Post("/digital-human/full-drive/match-actions", h.handleFullDriveMatchActions)
		pr.Post("/digital-human/full-drive/voices/clone", h.handleFullDriveCloudVoiceClone)
		pr.Get("/digital-human/full-drive/voices/{voice_id}", h.handleFullDriveCloudVoiceStatus)
		pr.Post("/digital-human/full-drive/speech", h.handleFullDriveCloudSpeech)
		pr.Get("/digital-human/full-drive/speech/{tts_task_id}", h.handleFullDriveCloudSpeechStatus)
		pr.Post("/digital-human/full-drive/submit", h.handleFullDriveSubmit)
		pr.Get("/digital-human/full-drive/tasks/{remote_id}", h.handleGetFullDriveTask)

		// 音乐创作 (模块 09)
		pr.Post("/music/polish-style", h.handleMusicPolishStyle)
		pr.Post("/music/generate-lyrics", h.handleMusicGenerateLyrics)
		pr.Post("/music/generate", h.handleMusicGenerate)
		pr.Get("/music/tasks", h.handleListMusicTasks)
		pr.Get("/music/tasks/{id}", h.handleGetMusicTaskDetail)
		pr.Post("/music/transcribe", h.handleMusicTranscribe)
		pr.Get("/music/backend-status", h.handleMusicBackendStatus)

		// 语音实验室 & 全局 F1 中文语音转文字 (模块 10)
		pr.Get("/voices", h.handleListVoices)
		pr.Get("/voices/{id}/sample", h.handleVoiceSample)
		pr.Post("/voices/clone", h.handleCloneVoice)
		pr.Delete("/voices/{id}", h.handleDeleteVoice)
		pr.Get("/voices/dialects", h.handleListDialects)
		pr.Post("/voices/tts", h.handleVoiceTTS)
		pr.Post("/voices/convert", h.handleVoiceConvert)
		pr.Post("/voices/separate", h.handleVoiceSeparate)
		pr.Get("/voices/volc-catalog", h.handleVolcCatalog)
		pr.Post("/voices/volc-synthesize", h.handleVolcSynthesize)
		pr.Post("/audio/stt", h.handleAudioSTT)
	})
}
