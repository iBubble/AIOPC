package handlers_avatar_audio

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// fullDrivePollInterval 为外部全驱云端任务后台轮询间隔（测试可覆盖）。
var fullDrivePollInterval = 3 * time.Second

// submitExternalFullDrive 真实代理提交外部全驱渠道（主站/中转站），自动为本地上传人像/公共主播/音频签发 HMAC 公网直链。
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
	if imageURL == "" && req.AvatarID != "" {
		if fn, _, data, err := h.resolveAvatarImage(ctx, claims.WorkspaceID, "", req.AvatarID, ""); err == nil && len(data) > 0 {
			if a, sErr := h.saveMediaAsset(ctx, claims, "image", "digital_human", ensureExt(fn, ".png"), "image/png", data, map[string]any{"usage": "full_drive_public_avatar", "avatar_id": req.AvatarID}); sErr == nil && a.PublicURL != "" {
				imageURL = a.PublicURL
			}
		}
	}
	audioURL := strings.TrimSpace(req.AudioURL)
	var audioAssetAbs, audioAssetMime string
	if audioURL == "" && req.AudioAssetID != "" {
		if a, err := h.loadAsset(ctx, claims.WorkspaceID, req.AudioAssetID); err == nil {
			audioURL = a.PublicURL
			audioAssetAbs = a.AbsPath
			audioAssetMime = a.MimeType
		}
	}

	// chuangxiang_v2 协议（默认）：POST /v1/videos (model="chuangxiang-Video-2.0")
	if normalizeAvatarChannelProtocol(ch.Protocol) != "legacy_avatar" {
		audioVal := audioURL
		if !isPublicExternalURL(audioVal, true) {
			audioVal = ""
		}
		if audioVal == "" && strings.TrimSpace(req.TTSTaskID) == "" {
			if audioAssetAbs != "" {
				if rawAudio, rErr := os.ReadFile(audioAssetAbs); rErr == nil && len(rawAudio) > 0 && len(rawAudio) <= 24<<20 {
					mime := defaultStr(audioAssetMime, "audio/wav")
					audioVal = "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(rawAudio)
				}
			} else if strings.TrimSpace(req.Script) != "" {
				primaryLang := "zh"
				if len(req.Languages) > 0 && req.Languages[0] != "" {
					primaryLang = req.Languages[0]
				}
				if synth, sErr := h.synthesizeVoiceAudio(ctx, claims, synthAudioParams{
					VoiceSource: defaultStr(req.VoiceSource, "system"), VoiceID: req.VoiceID,
					Dialect: req.Dialect, Language: primaryLang, Text: req.Script, OutputFormat: "wav",
				}); sErr == nil && synth != nil && synth.Asset != nil {
					if isPublicExternalURL(synth.Asset.PublicURL, true) {
						audioVal = synth.Asset.PublicURL
					} else if rawAudio, rErr := os.ReadFile(synth.Asset.AbsPath); rErr == nil && len(rawAudio) > 0 && len(rawAudio) <= 24<<20 {
						audioVal = "data:audio/wav;base64," + base64.StdEncoding.EncodeToString(rawAudio)
					}
				}
			}
		}
		return h.submitChuangxiangVideo(ctx, ch, req, imageURL, audioVal)
	}

	// legacy_avatar 兼容协议：POST /v1/avatar/tasks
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
	endpoint := strings.TrimRight(ch.BaseURL, "/") + "/v1/avatar/tasks"
	resp, err := h.d.SRVOR.ExternalJSONCall(ctx, http.MethodPost, endpoint, ch.APIKey, nil, payload)
	if err != nil {
		return "", nil, errors.New(redactChannelSecret(err.Error(), ch.APIKey))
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

// runExternalFullDrivePoller 外部全驱云端任务后台轮询协程：周期查询远端进度，完成时下载成片并归档写入 output_asset_id。
func (h *Handler) runExternalFullDrivePoller(claims *security.Claims, taskID, remoteID string, ch *channelSecret, req fullDriveSubmitReq) {
	defer h.recoverWorkerPanic(claims.WorkspaceID, taskID, "外部全驱云端轮询")
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Minute)
	if h.d != nil && h.d.Queue != nil {
		h.d.Queue.RegisterWorkspaceCancel(claims.WorkspaceID, taskID, cancel)
		defer h.d.Queue.UnregisterCancel(taskID)
	}
	defer cancel()

	ticker := time.NewTicker(fullDrivePollInterval)
	defer ticker.Stop()

	progress := 18
	consecutiveErrs := 0
	for {
		select {
		case <-ctx.Done():
			status := queue.StatusCancelled
			stage := "外部全驱任务已取消"
			errMsg := ""
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				status, stage, errMsg = queue.StatusFailed, "外部全驱云端渲染超时", "超过 45 分钟等待上限"
			}
			h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, status, progress, 0, 0, stage, errMsg, "", map[string]any{"remote_task_id": remoteID})
			return
		case <-ticker.C:
			extResp, err := h.queryExternalFullDriveTask(ctx, ch, remoteID)
			if err != nil {
				consecutiveErrs++
				if consecutiveErrs >= 15 {
					h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, progress, 0, 0, "外部全驱状态轮询连续失败", redactChannelSecret(err.Error(), ch.APIKey), "", map[string]any{"remote_task_id": remoteID})
					return
				}
				continue
			}
			consecutiveErrs = 0
			st, remoteErr, remotePct := parseExternalTaskState(extResp)
			switch st {
			case "completed", "succeeded", "success", "done":
				asset, videoURL, archErr := h.archiveExternalFullDriveResult(ctx, claims, taskID, remoteID, extResp)
				resPayload := map[string]any{
					"remote_task_id": remoteID, "channel_type": ch.ChannelType,
					"resolution": req.Resolution, "remote_data": extResp,
				}
				if archErr != nil {
					h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 92, 0, 0, "外部全驱成片归档失败", archErr.Error(), "", resPayload)
					return
				}
				outID := ""
				if asset != nil {
					outID = asset.ID
					resPayload["asset_id"] = asset.ID
					resPayload["video_url"] = asset.PublicURL
					resPayload["duration_sec"] = asset.DurationSec
				} else if videoURL != "" {
					resPayload["video_url"] = videoURL
				}
				h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusCompleted, 100, 0, 0, "外部全驱云端渲染完成并已归档", "", outID, resPayload)
				return
			case "failed", "error":
				h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, progress, 0, 0, "外部全驱云端渲染失败", defaultStr(remoteErr, "远端返回失败状态"), "", map[string]any{
					"remote_task_id": remoteID, "remote_data": extResp,
				})
				return
			case "cancelled", "canceled":
				h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusCancelled, progress, 0, 0, "外部全驱云端任务已取消", "", "", map[string]any{
					"remote_task_id": remoteID, "remote_data": extResp,
				})
				return
			case "queued", "pending", "submitted", "waiting", "in_queue":
				h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusQueued, progress, 0, 0, "外部全驱云端排队等待中", "", "", map[string]any{
					"remote_task_id": remoteID, "channel_type": ch.ChannelType, "remote_data": extResp,
				})
			default:
				if remotePct > progress && remotePct < 95 {
					progress = remotePct
				} else if progress < 88 {
					progress += 5
				}
				h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusRunning, progress, 0, 0, "外部全驱云端渲染中", "", "", map[string]any{
					"remote_task_id": remoteID, "channel_type": ch.ChannelType, "remote_data": extResp,
				})
			}
		}
	}
}

func (h *Handler) queryExternalFullDriveTask(ctx context.Context, ch *channelSecret, remoteID string) (map[string]any, error) {
	if !isValidExternalTaskID(remoteID) {
		return nil, errors.New("外部任务编号格式非法")
	}
	baseURL := strings.TrimRight(ch.BaseURL, "/")
	proto := strings.ToLower(strings.TrimSpace(ch.Protocol))
	if proto == "legacy_avatar" {
		resp, err := h.d.SRVOR.ExternalJSONCall(ctx, http.MethodGet, baseURL+"/v1/avatar/tasks/"+remoteID, ch.APIKey, nil, nil)
		if err != nil {
			return nil, errors.New(redactChannelSecret(err.Error(), ch.APIKey))
		}
		return resp, nil
	}
	resp, err := h.queryChuangxiangVideoStatus(ctx, ch, remoteID)
	if err == nil {
		return resp, nil
	}
	var cxErr *chuangxiangHTTPError
	if proto == "" && errors.As(err, &cxErr) && cxErr.StatusCode == http.StatusNotFound {
		legacyResp, legacyErr := h.d.SRVOR.ExternalJSONCall(ctx, http.MethodGet, baseURL+"/v1/avatar/tasks/"+remoteID, ch.APIKey, nil, nil)
		if legacyErr == nil {
			return legacyResp, nil
		}
		return nil, errors.New(redactChannelSecret(legacyErr.Error(), ch.APIKey))
	}
	return nil, err
}

func parseExternalTaskState(resp map[string]any) (status, errMsg string, pct int) {
	src := resp
	if d, ok := resp["data"].(map[string]any); ok {
		if toString(d["status"]) != "" {
			src = d
		}
	}
	status = strings.ToLower(strings.TrimSpace(toString(src["status"])))
	if eObj, ok := src["error"].(map[string]any); ok {
		errMsg = defaultStr(toString(eObj["message"]), toString(eObj["msg"]))
	}
	if errMsg == "" {
		errMsg = defaultStr(toString(src["error"]), toString(src["error_message"]))
	}
	if errMsg == "" {
		errMsg = toString(src["message"])
	}
	pct = toInt(src["progress"])
	return status, errMsg, pct
}

func extractExternalVideoURL(resp map[string]any) string {
	candidates := []map[string]any{resp}
	if d, ok := resp["data"].(map[string]any); ok {
		candidates = append(candidates, d)
	}
	if r, ok := resp["result"].(map[string]any); ok {
		candidates = append(candidates, r)
	}
	if o, ok := resp["output"].(map[string]any); ok {
		candidates = append(candidates, o)
	}
	for _, m := range candidates {
		for _, k := range []string{"video_url", "output_url", "result_url", "download_url", "url"} {
			if u := strings.TrimSpace(toString(m[k])); strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") {
				return u
			}
		}
	}
	return ""
}

func (h *Handler) archiveExternalFullDriveResult(ctx context.Context, claims *security.Claims, taskID, remoteID string, extResp map[string]any) (*assetInfo, string, error) {
	videoURL := extractExternalVideoURL(extResp)
	if videoURL == "" {
		return nil, "", errors.New("外部全驱任务已完成，但响应中未返回成片 video_url")
	}
	if !isPublicExternalURL(videoURL, false) {
		if !allowInsecureVolcBaseURLForTest.Load() || isForbiddenMetadataURL(videoURL) {
			return nil, videoURL, errors.New("外部全驱返回的成片下载地址非公网地址（SSRF 防护拦截）")
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, videoURL, nil)
	if err != nil {
		return nil, videoURL, fmt.Errorf("构造外部成片下载请求失败: %w", err)
	}
	resp, err := h.extHTTP.Do(req)
	if err != nil {
		return nil, videoURL, fmt.Errorf("下载外部全驱成片失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return nil, videoURL, fmt.Errorf("下载外部全驱成片返回 HTTP %d（禁止重定向或异常状态）", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 512<<20))
	if err != nil || len(data) == 0 {
		return nil, videoURL, fmt.Errorf("读取外部全驱成片字节流失败: %v", err)
	}
	asset, err := h.saveMediaAsset(context.Background(), claims, "video", "digital_human", "full_drive_"+taskID+".mp4", "video/mp4", data, map[string]any{
		"mode": "full_drive", "engine": "avatar_api", "remote_task_id": remoteID, "source_video_url": videoURL,
	})
	if err != nil {
		return nil, videoURL, err
	}
	return asset, asset.PublicURL, nil
}

// runLocalFullDriveWorker 未配置外部 Key 时的本地全驱管线：VoiceClone/CosyVoice3 + Ditto LivePortrait + Media Worker 分辨率增强。
func (h *Handler) runLocalFullDriveWorker(claims *security.Claims, taskID, remoteID string, req fullDriveSubmitReq, engineLabel string) {
	h.runLocalFullDriveWorkerWithResume(claims, taskID, remoteID, req, engineLabel, false)
}

func (h *Handler) runLocalFullDriveWorkerWithResume(claims *security.Claims, taskID, remoteID string, req fullDriveSubmitReq, engineLabel string, resume bool) {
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

	// 2. 准备口播音频（完整支持 audio_asset_id / tts_task_id / audio_url / script 四种来源）
	audioPath := ""
	var tmpAudioDir string
	if req.AudioAssetID != "" {
		a, aErr := h.loadAsset(ctx, claims.WorkspaceID, req.AudioAssetID)
		if aErr != nil {
			h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 10, 0, 0, "加载口播音频失败", aErr.Error(), "", nil)
			return
		}
		audioPath = a.AbsPath
	} else if strings.TrimSpace(req.TTSTaskID) != "" && h.hasDB() {
		var outID string
		if qErr := h.d.DB.Pool.QueryRow(ctx, `SELECT COALESCE(output_asset_id,'') FROM generation_tasks WHERE id=$1 AND workspace_id=$2`, strings.TrimSpace(req.TTSTaskID), claims.WorkspaceID).Scan(&outID); qErr == nil && outID != "" {
			if a, aErr := h.loadAsset(ctx, claims.WorkspaceID, outID); aErr == nil {
				audioPath = a.AbsPath
			}
		}
	} else if u := strings.TrimSpace(req.AudioURL); u != "" && isPublicExternalURL(u, false) {
		if dir, dErr := h.allocTempWorkDir("fd_audio"); dErr == nil {
			tmpAudioDir = dir
			defer os.RemoveAll(tmpAudioDir)
			if dlReq, rErr := http.NewRequestWithContext(ctx, http.MethodGet, u, nil); rErr == nil {
				if dlResp, doErr := h.extHTTP.Do(dlReq); doErr == nil {
					raw, readErr := io.ReadAll(io.LimitReader(dlResp.Body, 100<<20))
					_ = dlResp.Body.Close()
					if readErr == nil && dlResp.StatusCode >= 200 && dlResp.StatusCode < 300 && len(raw) > 0 {
						p := filepath.Join(tmpAudioDir, "source_audio.wav")
						if os.WriteFile(p, raw, 0o600) == nil {
							audioPath = p
						}
					}
				}
			}
		}
	}
	if audioPath == "" {
		if strings.TrimSpace(req.Script) == "" {
			h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 10, 0, 0, "缺少有效口播音频或文案", "无法从 audio_asset_id / tts_task_id / audio_url 加载音频且 script 为空", "", nil)
			return
		}
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusRunning, 10, 0, 0, "正在通过本地语音引擎合成全驱配音", "", "", nil)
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

	// 3. 映射 720p/1080p/2k 活体渲染档位并执行 Wan2.2-S2V-14B（或 Ditto 6DoF）活体半身/全身手势渲染 + Media Worker 分辨率增强
	genRes, upscaleTarget := resolveLivingAvatarResolution(req.Resolution)
	driverEng := normalizeLivingAvatarEngine(req.DriverEngine)
	if driverEng == livingEngineH3Ref2VA {
		driverEng = livingEngineWan22S2V
	}
	framing := normalizeLivingFraming(req.Framing, req.VisibleBody, h.resolveAvatarFraming(ctx, req.AvatarID))
	sortedTimeline := normalizeTimelineActions(req.TimelineActions)
	asset, segTotal, effEng, err := h.runLivingAvatarLongPipeline(ctx, claims, taskID, longAudioPipelineOpts{
		ImagePath: imgAbsPath, ImageBytes: imgBytes, AudioPath: audioPath,
		SegmentSec: 30.0, FPS: 16.0,
		DriverEngine: driverEng, Resolution: genRes, TargetUpscaleRes: upscaleTarget,
		Framing: framing, MotionTemplateID: req.MotionTemplateID,
		PerformancePrompt: req.PerformancePrompt, EngineLabel: livingAvatarEngineLabel(driverEng),
		TimelineActions: sortedTimeline, VisibleBody: req.VisibleBody,
		MotionMode: req.MotionMode, AIAutoMotion: req.AIAutoMotion, Resume: resume,
	})
	if err != nil {
		if h.d != nil && h.d.Queue != nil && h.d.Queue.IsShuttingDown() {
			return
		}
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 50, 0, segTotal, "本地全驱管线执行失败", err.Error(), "", nil)
		return
	}
	finalEngLabel := livingAvatarEngineLabel(effEng)
	h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusCompleted, 100, segTotal, segTotal, "本地全驱数字人生成完成", "", asset.ID, map[string]any{
		"remote_task_id": remoteID, "asset_id": asset.ID, "video_url": asset.PublicURL,
		"engine": "local_full_drive", "driver_engine": effEng, "engine_label": finalEngLabel,
		"resolution": req.Resolution, "gen_resolution": genRes, "upscale_applied": upscaleTarget,
		"framing": framing, "motion_template_id": req.MotionTemplateID,
		"seg_total": segTotal, "timeline_actions_applied": len(sortedTimeline),
		"duration_sec": asset.DurationSec,
	})
}

// handleGetFullDriveTask GET /digital-human/full-drive/tasks/{remote_id}：按云端任务号或本地任务号反查状态与成品。
func (h *Handler) handleGetFullDriveTask(w http.ResponseWriter, r *http.Request) {
	claims, ok := requireClaims(w, r)
	if !ok {
		return
	}
	remoteID := strings.TrimSpace(chi.URLParam(r, "remote_id"))
	if !isValidExternalTaskID(remoteID) {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请提供合法的任务编号 remote_id")
		return
	}
	ctx := r.Context()
	reqChannelType := normalizeAvatarChannelType(r.URL.Query().Get("channel_type"))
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
			if ch, ok := h.resolveActiveExternalChannel(ctx, claims.WorkspaceID, reqChannelType); ok {
				extResp, extErr := h.queryExternalFullDriveTask(ctx, ch, remoteID)
				if extErr == nil {
					st, rErr, rPct := parseExternalTaskState(extResp)
					common.OK(w, map[string]any{
						"remote_task_id": remoteID, "engine": "avatar_api",
						"channel_type": ch.ChannelType, "protocol": ch.Protocol,
						"status": st, "progress": rPct, "error_message": rErr,
						"video_url": extractExternalVideoURL(extResp), "remote_data": extResp,
					})
					return
				}
			}
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "未找到对应的全驱数字人任务记录: "+remoteID)
			return
		}
	} else {
		if reqChannelType == "main" || reqChannelType == "relay" {
			if ch, ok := h.resolveActiveExternalChannel(ctx, claims.WorkspaceID, reqChannelType); ok {
				extResp, extErr := h.queryExternalFullDriveTask(ctx, ch, remoteID)
				if extErr != nil {
					common.Error(w, http.StatusBadGateway, common.CodeUpstream, extErr.Error())
					return
				}
				st, rErr, rPct := parseExternalTaskState(extResp)
				common.OK(w, map[string]any{
					"remote_task_id": remoteID, "engine": "avatar_api",
					"channel_type": ch.ChannelType, "protocol": ch.Protocol,
					"status": st, "progress": rPct, "error_message": rErr,
					"video_url": extractExternalVideoURL(extResp), "remote_data": extResp,
				})
				return
			}
		}
		common.OK(w, map[string]any{"remote_task_id": remoteID, "status": queue.StatusQueued, "engine": "local_full_drive"})
		return
	}

	var snap, res map[string]any
	_ = json.Unmarshal(snapRaw, &snap)
	_ = json.Unmarshal(resRaw, &res)

	// 外部云端未终态任务（或已完成但尚未归档 output_asset_id）实时同步远端进度并归档成片
	if engine == "avatar_api" && ((status != queue.StatusCompleted && status != queue.StatusFailed && status != queue.StatusCancelled) || (status == queue.StatusCompleted && outAssetID == "")) {
		pref := defaultStr(reqChannelType, toString(snap["channel_type"]))
		if ch, ok := h.resolveActiveExternalChannel(ctx, claims.WorkspaceID, pref); ok {
			if extResp, extErr := h.queryExternalFullDriveTask(ctx, ch, remoteID); extErr == nil {
				if res == nil {
					res = map[string]any{}
				}
				res["remote_data"] = extResp
				st, remoteErr, remotePct := parseExternalTaskState(extResp)
				if st == "completed" || st == "succeeded" || st == "success" || st == "done" {
					if outAssetID == "" {
						if asset, vidURL, archErr := h.archiveExternalFullDriveResult(ctx, claims, taskID, remoteID, extResp); archErr == nil && asset != nil {
							outAssetID = asset.ID
							res["asset_id"] = asset.ID
							res["video_url"] = asset.PublicURL
							res["duration_sec"] = asset.DurationSec
						} else if vidURL != "" {
							res["video_url"] = vidURL
						}
					}
					status, progress, stage = queue.StatusCompleted, 100, "外部全驱云端渲染完成并已归档"
				} else if st == "failed" || st == "error" {
					status, stage, errMsg = queue.StatusFailed, "外部全驱云端渲染失败", defaultStr(remoteErr, "远端返回失败状态")
				} else if remotePct > progress && remotePct < 95 {
					progress = remotePct
				}
				h.updateTaskProgress(ctx, claims.WorkspaceID, taskID, status, progress, 0, 0, stage, errMsg, outAssetID, res)
			}
		}
	}

	res = common.SanitizeResultPayload(res, outAssetID)

	videoURL := toString(res["video_url"])
	if (videoURL == "" || strings.Contains(videoURL, "/media/s/")) && outAssetID != "" {
		videoURL = fmt.Sprintf("/api/v1/assets/%s/download?inline=1", outAssetID)
	}
	common.OK(w, map[string]any{
		"task_id": taskID, "remote_task_id": remoteID, "engine": engine,
		"engine_label": snap["engine_label"], "status": status, "progress": progress,
		"stage": stage, "error_message": errMsg, "output_asset_id": outAssetID,
		"video_url": videoURL, "result": nonNilMap(res), "params_snapshot": nonNilMap(snap),
	})
}
