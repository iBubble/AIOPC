package handlers_avatar_audio

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// submitExternalFullDrive 真实代理提交外部全驱渠道（主站/中转站），自动为本地上传人像/音频签发 HMAC 公网直链。
func (h *Handler) submitExternalFullDrive(ctx context.Context, claims *security.Claims, ch *channelSecret, req fullDriveSubmitReq) (string, map[string]any, error) {
	imageURL := strings.TrimSpace(req.ImageURL)
	if imageURL == "" && req.ImageAssetID != "" {
		if a, err := h.loadAsset(ctx, claims.WorkspaceID, req.ImageAssetID); err == nil {
			imageURL = a.PublicURL
		}
	}
	if imageURL == "" && req.RoleID != "" && h.hasDB() {
		var pubURL, imgPath string
		if err := h.d.DB.Pool.QueryRow(ctx, `SELECT public_image_url, image_path FROM avatar_custom_roles WHERE id=$1 AND workspace_id=$2`, req.RoleID, claims.WorkspaceID).Scan(&pubURL, &imgPath); err == nil {
			if imgPath != "" {
				imageURL = h.signURL(imgPath, "role.png", 24*time.Hour)
			}
			if imageURL == "" {
				imageURL = pubURL
			}
		}
	}
	audioURL := strings.TrimSpace(req.AudioURL)
	if audioURL == "" && req.AudioAssetID != "" {
		if a, err := h.loadAsset(ctx, claims.WorkspaceID, req.AudioAssetID); err == nil {
			audioURL = a.PublicURL
		}
	}

	payload := map[string]any{
		"avatar_id":        req.AvatarID,
		"image_url":        imageURL,
		"audio_url":        audioURL,
		"script":           req.Script,
		"tts_task_id":      req.TTSTaskID,
		"resolution":       req.Resolution,
		"motion_mode":      req.MotionMode,
		"visible_body":     req.VisibleBody,
		"ai_auto_motion":   req.AIAutoMotion,
		"timeline_actions": req.TimelineActions,
		"languages":        req.Languages,
	}
	endpoint := ch.BaseURL + "/v1/avatar/tasks"
	resp, err := h.d.SRVOR.ExternalJSONCall(ctx, http.MethodPost, endpoint, ch.APIKey, nil, payload)
	if err != nil {
		return "", nil, err
	}
	remoteID := defaultStr(toString(resp["task_id"]), toString(resp["id"]))
	if remoteID == "" {
		if dataMap, ok := resp["data"].(map[string]any); ok {
			remoteID = defaultStr(toString(dataMap["task_id"]), toString(dataMap["id"]))
		}
	}
	if remoteID == "" {
		remoteID = "ext_" + uuid.NewString()[:12]
	}
	return remoteID, resp, nil
}

// runLocalFullDriveWorker 未配置外部 Key 时的 KUNGONG 本地全驱管线：VoiceClone/CosyVoice3 + Ditto LivePortrait + Media Worker 分辨率增强。
func (h *Handler) runLocalFullDriveWorker(claims *security.Claims, taskID, remoteID string, req fullDriveSubmitReq, engineLabel string) {
	defer h.recoverWorkerPanic(claims.WorkspaceID, taskID, "本地全驱数字人")
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Minute)
	if h.d != nil && h.d.Queue != nil {
		h.d.Queue.RegisterWorkspaceCancel(claims.WorkspaceID, taskID, cancel)
		defer h.d.Queue.UnregisterCancel(taskID)
	}
	defer cancel()

	// 1. 解析形象人像
	_, imgAbsPath, imgBytes, err := h.resolveAvatarImage(ctx, claims.WorkspaceID, req.ImageAssetID, req.AvatarID, req.RoleID)
	if err != nil {
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 5, 0, 0, "加载主播形象失败", err.Error(), "", nil)
		return
	}

	// 2. 准备口播音频（优先已有音频，否则走 VoiceClone/CosyVoice3 合成）
	audioPath := ""
	if req.AudioAssetID != "" {
		a, aErr := h.loadAsset(ctx, claims.WorkspaceID, req.AudioAssetID)
		if aErr != nil {
			h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 10, 0, 0, "加载口播音频失败", aErr.Error(), "", nil)
			return
		}
		audioPath = a.AbsPath
	} else {
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusRunning, 10, 0, 0, "正在通过 KUNGONG 语音引擎合成全驱配音", "", "", nil)
		primaryLang := "zh"
		if len(req.Languages) > 0 && req.Languages[0] != "" {
			primaryLang = req.Languages[0]
		}
		synth, sErr := h.synthesizeVoiceAudio(ctx, claims, synthAudioParams{
			VoiceSource: defaultStr(req.VoiceSource, "system"), VoiceID: req.VoiceID,
			Dialect: req.Dialect, Language: primaryLang, Text: req.Script, OutputFormat: "wav",
		})
		if sErr != nil {
			h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 12, 0, 0, "合成全驱配音失败", sErr.Error(), "", nil)
			return
		}
		audioPath = synth.Asset.AbsPath
	}

	// 3. 映射 720p/1080p/2k 目标增强档位并执行分段 Ditto LivePortrait + Media Worker 分辨率增强
	upscaleTarget := "1080p"
	switch req.Resolution {
	case "720p":
		upscaleTarget = "720p"
	case "2k":
		upscaleTarget = "4k"
	}
	motionHint := fmt.Sprintf("visible_body=%s, motion_mode=%s", req.VisibleBody, req.MotionMode)
	asset, segTotal, err := h.runLongAudioPipeline(ctx, claims, taskID, longAudioPipelineOpts{
		ImagePath: imgAbsPath, ImageBytes: imgBytes, AudioPath: audioPath,
		SegmentSec: 7.0, PerformancePrompt: motionHint, FixedCamera: false,
		LipsyncMode: "strong", FPS: 24.0, TargetUpscaleRes: upscaleTarget,
		EngineLabel: "kungong_local_full_drive",
	})
	if err != nil {
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 50, 0, segTotal, "本地全驱管线执行失败", err.Error(), "", nil)
		return
	}
	h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusCompleted, 100, segTotal, segTotal, "KUNGONG 本地全驱数字人生成完成", "", asset.ID, map[string]any{
		"remote_task_id": remoteID, "asset_id": asset.ID, "video_url": asset.PublicURL,
		"engine": "kungong_local_full_drive", "engine_label": engineLabel,
		"resolution": req.Resolution, "upscale_applied": upscaleTarget, "seg_total": segTotal,
	})
}

// handleGetFullDriveTask GET /digital-human/full-drive/tasks/{remote_id}：按云端任务号或本地任务号反查状态与成品。
func (h *Handler) handleGetFullDriveTask(w http.ResponseWriter, r *http.Request) {
	claims, ok := requireClaims(w, r)
	if !ok {
		return
	}
	remoteID := strings.TrimSpace(chi.URLParam(r, "remote_id"))
	if remoteID == "" {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请提供任务编号 remote_id")
		return
	}
	ctx := r.Context()
	var taskID, engine, status, stage, errMsg, outAssetID string
	var progress int
	var snapRaw, resRaw []byte

	if h.hasDB() {
		err := h.d.DB.Pool.QueryRow(ctx, `
			SELECT id, engine, status, progress, stage, error_message, COALESCE(output_asset_id,''), params_snapshot, result_payload
			FROM generation_tasks
			WHERE workspace_id=$1 AND (remote_task_id=$2 OR id=$2)
			ORDER BY created_at DESC LIMIT 1
		`, claims.WorkspaceID, remoteID).Scan(&taskID, &engine, &status, &progress, &stage, &errMsg, &outAssetID, &snapRaw, &resRaw)
		if err != nil {
			// 若本地未记录，尝试用已配置外部渠道直接反查用户粘贴的历史云端任务号
			if ch, ok := h.resolveActiveExternalChannel(ctx, claims.WorkspaceID, ""); ok {
				extResp, extErr := h.d.SRVOR.ExternalJSONCall(ctx, http.MethodGet, ch.BaseURL+"/v1/avatar/tasks/"+remoteID, ch.APIKey, nil, nil)
				if extErr == nil {
					common.OK(w, map[string]any{
						"remote_task_id": remoteID, "engine": "avatar_api",
						"channel_type": ch.ChannelType, "remote_data": extResp,
					})
					return
				}
			}
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "未找到对应的全驱数字人任务记录: "+remoteID)
			return
		}
	} else {
		common.OK(w, map[string]any{"remote_task_id": remoteID, "status": queue.StatusQueued, "engine": "kungong_local_full_drive"})
		return
	}

	var snap, res map[string]any
	_ = json.Unmarshal(snapRaw, &snap)
	_ = json.Unmarshal(resRaw, &res)

	// 外部云端未终态任务实时同步远端进度
	if engine == "avatar_api" && status != queue.StatusCompleted && status != queue.StatusFailed && status != queue.StatusCancelled {
		if ch, ok := h.resolveActiveExternalChannel(ctx, claims.WorkspaceID, toString(snap["channel_type"])); ok {
			if extResp, extErr := h.d.SRVOR.ExternalJSONCall(ctx, http.MethodGet, ch.BaseURL+"/v1/avatar/tasks/"+remoteID, ch.APIKey, nil, nil); extErr == nil {
				if res == nil {
					res = map[string]any{}
				}
				res["remote_data"] = extResp
				if st := strings.ToLower(toString(extResp["status"])); st == "completed" || st == "succeeded" {
					status, progress, stage = queue.StatusCompleted, 100, "外部全驱云端渲染完成"
				} else if st == "failed" {
					status, stage, errMsg = queue.StatusFailed, "外部全驱云端渲染失败", toString(extResp["error"])
				}
				h.updateTaskProgress(ctx, claims.WorkspaceID, taskID, status, progress, 0, 0, stage, errMsg, outAssetID, res)
			}
		}
	}

	videoURL := toString(res["video_url"])
	if videoURL == "" && outAssetID != "" {
		if a, err := h.loadAsset(ctx, claims.WorkspaceID, outAssetID); err == nil {
			videoURL = a.PublicURL
		}
	}
	common.OK(w, map[string]any{
		"task_id": taskID, "remote_task_id": remoteID, "engine": engine,
		"engine_label": snap["engine_label"], "status": status, "progress": progress,
		"stage": stage, "error_message": errMsg, "output_asset_id": outAssetID,
		"video_url": videoURL, "result": nonNilMap(res), "params_snapshot": nonNilMap(snap),
	})
}
