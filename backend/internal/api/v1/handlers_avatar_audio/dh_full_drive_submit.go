package handlers_avatar_audio

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/google/uuid"
)

type timelineActionItem struct {
	StartSec int    `json:"start_sec"`
	EndSec   int    `json:"end_sec"`
	Action   string `json:"action"`
}

type fullDriveSubmitReq struct {
	AvatarID          string               `json:"avatar_id"`
	RoleID            string               `json:"role_id"`
	ImageAssetID      string               `json:"image_asset_id"`
	ImageURL          string               `json:"image_url"`
	AudioSource       string               `json:"audio_source"` // tts | upload | url | tts_task
	Script            string               `json:"script"`
	VoiceID           string               `json:"voice_id"`
	VoiceSource       string               `json:"voice_source"`
	Dialect           string               `json:"dialect"`
	Languages         []string             `json:"languages"` // zh|en|ja|ko|fr|ru|th|ar
	AudioAssetID      string               `json:"audio_asset_id"`
	AudioURL          string               `json:"audio_url"`
	TTSTaskID         string               `json:"tts_task_id"`
	Resolution        string               `json:"resolution"`   // 720p | 1080p | 2k
	MotionMode        string               `json:"motion_mode"`  // auto | timeline
	VisibleBody       string               `json:"visible_body"` // full_body | head_shoulders | upper_body | upper_body_hands
	Framing           string               `json:"framing"`      // full_body | half_body | portrait
	MotionTemplateID  string               `json:"motion_template_id"`
	PerformancePrompt string               `json:"performance_prompt"`
	AIAutoMotion      bool                 `json:"ai_auto_motion"`
	TimelineActions   []timelineActionItem `json:"timeline_actions"`
	ChannelType       string               `json:"channel_type"`  // auto | main | relay | local
	DriverEngine      string               `json:"driver_engine"` // wan22_s2v (默认) | ditto_fullhead
}

var allowedFullDriveLangs = map[string]bool{
	"zh": true, "en": true, "ja": true, "ko": true,
	"fr": true, "ru": true, "th": true, "ar": true,
}

// handleFullDriveSubmit POST /digital-human/full-drive/submit：全驱数字人三步向导统一提交（外部云端代理 + 本地全驱优雅路由）。
func (h *Handler) handleFullDriveSubmit(w http.ResponseWriter, r *http.Request) {
	claims, ok := requireClaims(w, r)
	if !ok {
		return
	}
	var req fullDriveSubmitReq
	if err := common.DecodeJSON(r, &req); err != nil {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体 JSON 格式非法")
		return
	}

	// 1. 校验分辨率、动作模式、时间轴与可见部位
	resNorm := strings.ToLower(strings.TrimSpace(req.Resolution))
	if resNorm == "" {
		resNorm = "1080p"
	}
	if resNorm != "720p" && resNorm != "1080p" && resNorm != "2k" {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "resolution 仅支持 720p / 1080p / 2k")
		return
	}
	req.Resolution = resNorm

	req.MotionMode = strings.ToLower(defaultStr(req.MotionMode, "auto"))
	if req.MotionMode != "auto" && req.MotionMode != "timeline" {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "motion_mode 仅支持 auto 或 timeline")
		return
	}
	if req.MotionMode == "timeline" {
		if len(req.TimelineActions) == 0 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "自定义时间轴模式必须至少提供一条整秒动作条目")
			return
		}
		for idx, item := range req.TimelineActions {
			if item.StartSec < 0 || item.EndSec <= item.StartSec || item.EndSec > 3600 || strings.TrimSpace(item.Action) == "" {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, fmt.Sprintf("时间轴第 %d 条非法：要求 0 <= start_sec < end_sec <= 3600 且动作描述非空", idx+1))
				return
			}
		}
		sorted := normalizeTimelineActions(req.TimelineActions)
		prevEnd := 0
		for idx, item := range sorted {
			if item.StartSec < prevEnd {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, fmt.Sprintf("时间轴第 %d 条时间区间重叠：要求后一条 start_sec >= 前一条 end_sec", idx+1))
				return
			}
			prevEnd = item.EndSec
		}
		req.TimelineActions = sorted
	}

	req.VisibleBody = strings.ToLower(defaultStr(req.VisibleBody, "upper_body_hands"))
	switch req.VisibleBody {
	case "full_body", "head_shoulders", "upper_body", "upper_body_hands", "upper_no_hands", "upper_with_hands":
	default:
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "visible_body 仅支持 full_body / head_shoulders / upper_body / upper_body_hands / upper_no_hands / upper_with_hands")
		return
	}
	req.Framing = normalizeLivingFraming(req.Framing, req.VisibleBody, h.resolveAvatarFraming(r.Context(), req.AvatarID))

	// 2. 校验 8 语种混读与泰语 MMS 非商业测试提示
	hasThai := strings.Contains(strings.ToLower(req.Script), "[th]")
	for _, lang := range req.Languages {
		l := strings.ToLower(strings.TrimSpace(lang))
		if l == "" {
			continue
		}
		if !allowedFullDriveLangs[l] {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "不支持的语种编码: "+l+"（仅支持 zh/en/ja/ko/fr/ru/th/ar）")
			return
		}
		if l == "th" {
			hasThai = true
		}
	}
	thaiNotice := ""
	if hasThai {
		thaiNotice = "检测到泰语（th）混读：泰语将使用独立 MMS 音色通道，仅限非商业测试场景使用"
	}

	if req.AvatarID == "" && req.RoleID == "" && req.ImageAssetID == "" && strings.TrimSpace(req.ImageURL) == "" {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "第 1 步形象缺失：请选择公共主播、我的角色或提供人像链接")
		return
	}
	if strings.TrimSpace(req.Script) == "" && req.AudioAssetID == "" && strings.TrimSpace(req.AudioURL) == "" && strings.TrimSpace(req.TTSTaskID) == "" {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "第 2 步口播缺失：请填写口播文案、上传音频、提供音频直链或 TTS 任务号")
		return
	}

	// 3. Local-First 默认决策路由：默认或指定 local 时 100% 走本机 Wan2.2-S2V-14B / Ditto；仅当显式选定外部渠道或 auto 且已配置时代理云端。
	req.DriverEngine = normalizeLivingAvatarEngine(req.DriverEngine)
	if req.DriverEngine == livingEngineH3Ref2VA {
		req.DriverEngine = livingEngineWan22S2V
	}
	chChoice := normalizeAvatarChannelType(req.ChannelType)
	if chChoice != "" && chChoice != "local" && chChoice != "auto" && chChoice != "main" && chChoice != "relay" {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "channel_type 仅支持 local / main / relay / auto")
		return
	}
	var extChan *channelSecret
	var hasExternal bool
	if chChoice == "main" || chChoice == "relay" || chChoice == "auto" {
		extChan, hasExternal = h.resolveActiveExternalChannel(r.Context(), claims.WorkspaceID, chChoice)
		if !hasExternal && (chChoice == "main" || chChoice == "relay") {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "所选外部全驱渠道尚未配置 API Key，请先在全驱渠道设置中填写或切换回本地免费引擎")
			return
		}
	}
	engine := "local_full_drive"
	engineLabel := livingAvatarEngineLabel(req.DriverEngine)
	remoteID := "fd_local_" + uuid.NewString()[:12]
	routedChannel := "local"
	if hasExternal {
		engine = "avatar_api"
		engineLabel = fmt.Sprintf("全驱数字人云端 API（%s·%s: %s）", channelDisplayName(extChan.ChannelType), extChan.Protocol, extChan.BaseURL)
		routedChannel = extChan.ChannelType
		remoteID = ""
	}

	snapshot := map[string]any{
		"avatar_id": req.AvatarID, "role_id": req.RoleID, "image_asset_id": req.ImageAssetID,
		"image_url": req.ImageURL, "audio_source": req.AudioSource, "script": req.Script,
		"voice_id": req.VoiceID, "voice_source": req.VoiceSource, "dialect": req.Dialect,
		"audio_asset_id": req.AudioAssetID, "audio_url": req.AudioURL, "tts_task_id": req.TTSTaskID,
		"resolution": req.Resolution, "motion_mode": req.MotionMode, "visible_body": req.VisibleBody,
		"framing": req.Framing, "motion_template_id": req.MotionTemplateID, "performance_prompt": req.PerformancePrompt,
		"ai_auto_motion": req.AIAutoMotion, "languages": req.Languages,
		"timeline_actions": req.TimelineActions, "driver_engine": req.DriverEngine,
		"channel_type": routedChannel, "engine": engine, "engine_label": engineLabel,
	}
	task, err := h.createTaskRecord(r.Context(), &queue.Task{
		WorkspaceID: claims.WorkspaceID, UserID: claims.UserID,
		Module: "digital_human", SubMode: "full_drive", Engine: engine,
		PricingKey: "digital_human_fulldrive", PricingQuantity: 1,
		Title: "全驱数字人 · " + strings.ToUpper(req.Resolution), Status: queue.StatusQueued,
		Stage: "已提交全驱数字人任务", ParamsSnapshot: snapshot,
	})
	if err != nil {
		common.WriteTaskCreateError(w, err)
		return
	}

	if hasExternal {
		// 同步向外部渠道提交以立即拿到云端 remote_task_id 返回前端反查
		extRemoteID, submitResp, extErr := h.submitExternalFullDrive(r.Context(), claims, extChan, req)
		if extErr != nil {
			h.updateTaskProgress(r.Context(), claims.WorkspaceID, task.ID, queue.StatusFailed, 0, 0, 0, "外部全驱提交失败", extErr.Error(), "", nil)
			common.Error(w, http.StatusBadGateway, common.CodeUpstream, "提交外部全驱数字人渠道失败: "+extErr.Error())
			return
		}
		remoteID = extRemoteID
		h.setTaskRemoteID(r.Context(), task.ID, remoteID)
		h.updateTaskProgress(r.Context(), claims.WorkspaceID, task.ID, queue.StatusRunning, 15, 0, 0, "外部全驱云端渲染中", "", "", map[string]any{
			"remote_task_id": remoteID, "channel_type": extChan.ChannelType, "submit_response": submitResp,
		})
		go h.runExternalFullDrivePoller(claims, task.ID, remoteID, extChan, req)
	} else {
		h.setTaskRemoteID(r.Context(), task.ID, remoteID)
		go h.runLocalFullDriveWorker(claims, task.ID, remoteID, req, engineLabel)
	}

	common.OK(w, map[string]any{
		"task_id":         task.ID,
		"remote_task_id":  remoteID,
		"status":          queue.StatusQueued,
		"engine":          engine,
		"driver_engine":   req.DriverEngine,
		"engine_label":    engineLabel,
		"channel_type":    routedChannel,
		"resolution":      req.Resolution,
		"thai_mms_notice": thaiNotice,
		"params_snapshot": snapshot,
	})
}
