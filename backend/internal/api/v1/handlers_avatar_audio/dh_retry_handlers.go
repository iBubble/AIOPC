package handlers_avatar_audio

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/security"
)

// registerDigitalHumanRetryHandler 注册模块 08 数字人全 6 大模式的原地断点重试处理器（复用原 task.ID 与 params_snapshot）。
func (h *Handler) registerDigitalHumanRetryHandler() {
	if h == nil || h.d == nil || h.d.Queue == nil {
		return
	}
	h.d.Queue.RegisterRetryHandler("digital_human", func(task *queue.Task) error {
		ctx := context.Background()
		claims := &security.Claims{UserID: task.UserID, WorkspaceID: task.WorkspaceID}
		rawSnap, _ := json.Marshal(task.ParamsSnapshot)
		resume := task.RetryMode != queue.RetryModeRestart

		switch strings.ToLower(strings.TrimSpace(task.SubMode)) {
		case "text_avatar", "":
			var req textAvatarReq
			_ = json.Unmarshal(rawSnap, &req)
			req.Script = defaultStr(req.Script, req.Text)
			if req.Script == "" {
				return fmt.Errorf("缺少口播台词快照，无法原地重试")
			}
			imgFn, imgAbs, imgBytes, err := h.resolveAvatarImage(ctx, task.WorkspaceID, req.ImageAssetID, req.AvatarID, req.RoleID)
			if err != nil {
				return err
			}
			req.DriverEngine = normalizeLivingAvatarEngine(req.DriverEngine)
			req.Resolution = normalizeLivingGenRes(req.Resolution, "512p")
			if req.AspectRatio == "" {
				req.AspectRatio = "9:16"
			}
			targetDur := req.DurationSec
			if targetDur <= 0 {
				targetDur, _ = recommendDurationByText(req.Script)
			}
			go h.runTextAvatarWorker(claims, task.ID, req, imgFn, imgAbs, imgBytes, nil, targetDur)
			return nil

		case "long_audio":
			var req longAudioReq
			_ = json.Unmarshal(rawSnap, &req)
			_, imgAbs, imgBytes, err := h.resolveAvatarImage(ctx, task.WorkspaceID, req.ImageAssetID, req.AvatarID, req.RoleID)
			if err != nil {
				return err
			}
			audioAsset, err := h.loadAsset(ctx, task.WorkspaceID, req.AudioAssetID)
			if err != nil {
				return err
			}
			if req.SegmentSec < 3.0 || req.SegmentSec > 15.0 {
				req.SegmentSec = 7.0
			}
			lipsyncMode := "strong"
			if strings.EqualFold(req.Quality, "balanced") || strings.EqualFold(req.Quality, "fast") {
				lipsyncMode = "light"
			}
			wDim, hDim := 0, 0
			if req.AspectRatio != "" {
				wDim, hDim = aspectToDims(req.AspectRatio)
			}
			go h.runLongAudioTaskWorkerWithResume(claims, task.ID, req, imgAbs, imgBytes, audioAsset.AbsPath, lipsyncMode, wDim, hDim, resume)
			return nil

		case "video_avatar_video_motion", "video_avatar_first_frame_segmented", "video_avatar":
			var req videoAvatarReq
			_ = json.Unmarshal(rawSnap, &req)
			if req.DriveMode == "" {
				if strings.Contains(task.SubMode, "first_frame") {
					req.DriveMode = "first_frame_segmented"
				} else {
					req.DriveMode = "video_motion"
				}
			}
			if req.LipsyncMode == "" {
				req.LipsyncMode = "strong"
			}
			videoAsset, err := h.loadAsset(ctx, task.WorkspaceID, req.VideoAssetID)
			if err != nil {
				return err
			}
			var audioAsset *assetInfo
			if req.AudioAssetID != "" {
				if a, aErr := h.loadAsset(ctx, task.WorkspaceID, req.AudioAssetID); aErr == nil {
					audioAsset = a
				}
			}
			if audioAsset == nil && strings.TrimSpace(req.Script) == "" {
				return fmt.Errorf("缺少原配音或口播文案快照，无法原地重试")
			}
			go h.runVideoAvatarWorkerWithResume(claims, task.ID, req, videoAsset, audioAsset, resume)
			return nil

		case "faceless_dubbing":
			var req facelessDubbingReq
			_ = json.Unmarshal(rawSnap, &req)
			videoAsset, err := h.loadAsset(ctx, task.WorkspaceID, req.VideoAssetID)
			if err != nil {
				return err
			}
			var audioAsset *assetInfo
			if req.AudioAssetID != "" {
				if a, aErr := h.loadAsset(ctx, task.WorkspaceID, req.AudioAssetID); aErr == nil {
					audioAsset = a
				}
			}
			if audioAsset == nil && strings.TrimSpace(req.Script) == "" {
				return fmt.Errorf("缺少解说配音或解说词快照，无法原地重试")
			}
			go h.runFacelessDubbingWorker(claims, task.ID, req, videoAsset, audioAsset)
			return nil

		case "hd_fixed":
			var req hdFixedReq
			_ = json.Unmarshal(rawSnap, &req)
			req.SideImageAssetID = defaultStr(req.SideImageAssetID, req.AuxFaceAssetID)
			req.AuxFaceAssetID = req.SideImageAssetID
			mainFn, mainAbs, mainBytes, err := h.resolveAvatarImage(ctx, task.WorkspaceID, req.MainImageAssetID, req.AvatarID, "")
			if err != nil {
				return err
			}
			var sideFn string
			var sideBytes []byte
			if req.SideImageAssetID != "" {
				if sa, sErr := h.loadAsset(ctx, task.WorkspaceID, req.SideImageAssetID); sErr == nil {
					if b, rErr := os.ReadFile(sa.AbsPath); rErr == nil {
						sideFn, sideBytes = sa.Filename, b
					}
				}
			}
			var audioAsset *assetInfo
			var audioDur float64
			if req.AudioAssetID != "" {
				audioAsset, err = h.loadAsset(ctx, task.WorkspaceID, req.AudioAssetID)
				if err != nil {
					return err
				}
				audioDur = audioAsset.DurationSec
				if audioDur <= 0 {
					audioDur = h.probeDurationSec(ctx, audioAsset.AbsPath, nil)
				}
			} else if strings.TrimSpace(req.Script) != "" {
				_, audioDur = recommendDurationByText(req.Script)
			} else {
				return fmt.Errorf("缺少口播音频或台词快照，无法原地重试")
			}
			if audioDur < 3.0 {
				audioDur = 3.0
			}
			if audioDur > 12.0 {
				audioDur = 12.0
			}
			alignedFrames, alignedSec := alignFrames24FPS(audioDur)
			if req.SamplingMode == "" {
				req.SamplingMode = "spatial_tile"
			}
			if req.AspectRatio == "" {
				req.AspectRatio = "2:3"
			}
			req.DriverEngine = normalizeLivingAvatarEngine(req.DriverEngine)
			req.Resolution = normalizeLivingGenRes(req.Resolution, "720p")
			wDim, hDim := aspectToDims(req.AspectRatio)
			go h.runHDFixedWorker(claims, task.ID, req, mainFn, mainAbs, mainBytes, sideFn, sideBytes, audioAsset, alignedFrames, alignedSec, wDim, hDim)
			return nil

		case "full_drive":
			var req fullDriveSubmitReq
			_ = json.Unmarshal(rawSnap, &req)
			if req.Resolution == "" {
				req.Resolution = "1080p"
			}
			if req.VisibleBody == "" {
				req.VisibleBody = "upper_body_hands"
			}
			if req.MotionMode == "" {
				req.MotionMode = "auto"
			}
			chChoice := normalizeAvatarChannelType(req.ChannelType)
			var extChan *channelSecret
			var hasExternal bool
			if chChoice == "main" || chChoice == "relay" || chChoice == "auto" {
				extChan, hasExternal = h.resolveActiveExternalChannel(ctx, task.WorkspaceID, chChoice)
			}
			if hasExternal {
				extRemoteID, submitResp, extErr := h.submitExternalFullDrive(ctx, claims, extChan, req)
				if extErr != nil {
					return extErr
				}
				h.setTaskRemoteID(ctx, task.ID, extRemoteID)
				h.updateTaskProgress(ctx, task.WorkspaceID, task.ID, queue.StatusRunning, 15, 0, 0, "外部全驱云端重试渲染中", "", "", map[string]any{
					"remote_task_id": extRemoteID, "channel_type": extChan.ChannelType, "submit_response": submitResp,
				})
				go h.runExternalFullDrivePoller(claims, task.ID, extRemoteID, extChan, req)
				return nil
			}
			req.DriverEngine = normalizeLivingAvatarEngine(req.DriverEngine)
			remoteID := defaultStr(task.RemoteTaskID, "fd_local_"+task.ID)
			engineLabel := defaultStr(toString(task.ParamsSnapshot["engine_label"]), livingAvatarEngineLabel(req.DriverEngine))
			go h.runLocalFullDriveWorkerWithResume(claims, task.ID, remoteID, req, engineLabel, resume)
			return nil

		default:
			return fmt.Errorf("未知的数字人子模式: %s", task.SubMode)
		}
	})
}
