package handlers_avatar_audio

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/security"
)

// musicPollInterval 为 YuE2 异步队列状态轮询间隔（测试可覆盖以加快单元测试）。
var musicPollInterval = 2 * time.Second

type musicGenerateReq struct {
	Title               string   `json:"title"`
	Style               string   `json:"style"`
	ActualStyle         string   `json:"actual_style"`
	Lyrics              string   `json:"lyrics"`
	Instrumental        bool     `json:"instrumental"`
	DurationSec         int      `json:"duration_sec"`
	PrecisionMode       string   `json:"precision_mode"` // int8 | fp16
	ChunkDecode         bool     `json:"chunk_decode"`
	CoT                 string   `json:"cot"`
	ABC                 string   `json:"abc"`
	Seed                *int64   `json:"seed"`
	CFGScale            *float64 `json:"cfg_scale"`
	Temperature         *float64 `json:"temperature"`
	TopP                *float64 `json:"top_p"`
	OutputFormat        string   `json:"output_format"` // mp3 | flac | wav
	VoiceSource         string   `json:"voice_source"`  // auto | shared | system | temp
	VoiceID             string   `json:"voice_id"`
	VoiceName           string   `json:"voice_name"`
	VoiceGender         string   `json:"voice_gender"`
	TempAudioAssetID    string   `json:"temp_audio_asset_id"`
	VoiceDiffusionSteps int      `json:"voice_diffusion_steps"`
}

func resolveMusicActualStyle(req musicGenerateReq) string {
	raw := strings.TrimSpace(defaultStr(req.ActualStyle, req.Style))
	if req.Instrumental {
		return formatInstrumentalGenStyle(sanitizeInstrumentalStyle(raw))
	}
	if cleaned := stripStyleMarkdownSingleLine(raw); cleaned != "" {
		return cleaned
	}
	return raw
}

// handleMusicGenerate POST /music/generate：真实对接 :29109 YuE2-3B 异步任务队列，后台协程轮询并 SSE 广播，支持音色选择与取消复用。
func (h *Handler) handleMusicGenerate(w http.ResponseWriter, r *http.Request) {
	claims, ok := requireClaims(w, r)
	if !ok {
		return
	}
	var req musicGenerateReq
	if err := common.DecodeJSON(r, &req); err != nil {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体 JSON 格式非法")
		return
	}
	req.Style = strings.TrimSpace(req.Style)
	req.Lyrics = strings.TrimSpace(req.Lyrics)
	if req.Style == "" && req.Lyrics == "" {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请至少提供曲风定调（style）或结构化歌词（lyrics）")
		return
	}
	if req.DurationSec <= 0 {
		req.DurationSec = 60
	}
	if req.DurationSec < 15 || req.DurationSec > 360 {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "音乐生成时长需在 15–360 秒范围内（推荐 30/60/120/180/300 秒）")
		return
	}
	outFmt := strings.ToLower(strings.TrimSpace(req.OutputFormat))
	if outFmt == "" {
		outFmt = "mp3"
	}
	if outFmt != "mp3" && outFmt != "flac" && outFmt != "wav" {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "output_format 仅支持 mp3 / flac / wav")
		return
	}
	req.CoT = normalizeMusicCoT(req.CoT)
	req.VoiceID = strings.TrimSpace(req.VoiceID)
	req.TempAudioAssetID = strings.TrimSpace(req.TempAudioAssetID)
	req.VoiceSource = normalizeMusicVoiceSource(req.VoiceSource)
	if req.VoiceSource == "" {
		if req.TempAudioAssetID != "" && !req.Instrumental {
			req.VoiceSource = "temp"
		} else if req.VoiceID != "" && !req.Instrumental {
			rm := h.resolveVoiceMeta(r.Context(), claims.WorkspaceID, req.VoiceID)
			req.VoiceSource = defaultStr(rm.LibraryCategory, "shared")
		}
	}
	if req.Instrumental {
		req.VoiceSource, req.VoiceID, req.VoiceName, req.VoiceGender, req.TempAudioAssetID = "", "", "", "", ""
	} else {
		switch req.VoiceSource {
		case "":
		case "shared", "system":
			if req.VoiceID == "" {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请选择目标音色（voice_id）")
				return
			}
			vm := h.resolveVoiceMeta(r.Context(), claims.WorkspaceID, req.VoiceID)
			req.VoiceName = defaultStr(req.VoiceName, defaultStr(vm.Name, req.VoiceID))
			req.VoiceGender = defaultStr(req.VoiceGender, vm.Gender)
		case "temp":
			if req.TempAudioAssetID == "" {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "临时参考音色模式下请先上传 3–20 秒人声参考音频")
				return
			}
			a, aErr := h.loadAsset(r.Context(), claims.WorkspaceID, req.TempAudioAssetID)
			if aErr != nil {
				common.Error(w, http.StatusNotFound, common.CodeNotFound, aErr.Error())
				return
			}
			dur := a.DurationSec
			if dur <= 0 {
				dur = h.probeDurationSec(r.Context(), a.AbsPath, nil)
			}
			if dur > 0 && (dur < 3.0 || dur > 20.05) {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, fmt.Sprintf("临时参考音频时长为 %.1f 秒，必须在 3–20 秒范围内", dur))
				return
			}
			req.VoiceName = defaultStr(req.VoiceName, strings.TrimSpace(a.Filename))
		default:
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "voice_source 仅支持 auto / shared / system / temp")
			return
		}
	}

	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = "AI 音乐创作_" + time.Now().Format("150405")
	}

	actualStyle := resolveMusicActualStyle(req)
	req.ActualStyle = actualStyle
	maxNewTokens := calcMusicMaxNewTokens(req.DurationSec)
	snapshot := map[string]any{
		"title": title, "style": req.Style, "actual_style": actualStyle,
		"lyrics": req.Lyrics, "instrumental": req.Instrumental,
		"duration_sec": req.DurationSec, "max_new_tokens": maxNewTokens,
		"precision_mode": defaultStr(req.PrecisionMode, "int8"),
		"chunk_decode":   req.ChunkDecode, "cot": req.CoT, "output_format": outFmt,
	}
	if req.VoiceSource != "" {
		snapshot["voice_source"] = req.VoiceSource
		snapshot["voice_id"] = req.VoiceID
		snapshot["voice_name"] = req.VoiceName
		snapshot["voice_gender"] = req.VoiceGender
		if req.TempAudioAssetID != "" {
			snapshot["temp_audio_asset_id"] = req.TempAudioAssetID
		}
	}
	if req.Seed != nil {
		snapshot["seed"] = *req.Seed
	}
	task, err := h.createTaskRecord(r.Context(), &queue.Task{
		WorkspaceID:     claims.WorkspaceID,
		UserID:          claims.UserID,
		Module:          "music",
		SubMode:         "yue2_generate",
		Engine:          "srvor_local",
		PricingKey:      "music",
		PricingQuantity: 1,
		Title:           title,
		Status:          queue.StatusQueued,
		Stage:           "已提交至 YuE2-3B 音乐生成队列",
		ParamsSnapshot:  snapshot,
	})
	if err != nil {
		common.WriteTaskCreateError(w, err)
		return
	}

	workerCtx, workerCancel := context.WithTimeout(context.Background(), 35*time.Minute)
	if h.d != nil && h.d.Queue != nil {
		h.d.Queue.RegisterWorkspaceCancel(claims.WorkspaceID, task.ID, workerCancel)
	}
	go h.runMusicGenerateWorker(workerCtx, workerCancel, claims, task.ID, title, req, outFmt)

	common.OK(w, map[string]any{
		"task_id":         task.ID,
		"status":          task.Status,
		"title":           title,
		"actual_style":    actualStyle,
		"output_format":   outFmt,
		"params_snapshot": snapshot,
	})
}

func (h *Handler) registerAvatarAudioRetryHandlers() {
	if h == nil || h.d == nil || h.d.Queue == nil {
		return
	}
	h.registerDigitalHumanRetryHandler()
	h.d.Queue.RegisterRetryHandler("music", func(task *queue.Task) error {
		var req musicGenerateReq
		raw, _ := json.Marshal(task.ParamsSnapshot)
		_ = json.Unmarshal(raw, &req)
		if strings.TrimSpace(req.Style) == "" && strings.TrimSpace(req.Lyrics) == "" {
			return fmt.Errorf("缺少曲风或歌词快照，请使用「复用参数」重新生成")
		}
		if req.DurationSec < 15 || req.DurationSec > 360 {
			req.DurationSec = 60
		}
		outFmt := strings.ToLower(strings.TrimSpace(req.OutputFormat))
		if outFmt != "mp3" && outFmt != "flac" && outFmt != "wav" {
			outFmt = "mp3"
		}
		req.CoT = normalizeMusicCoT(req.CoT)
		title := strings.TrimSpace(req.Title)
		if title == "" {
			title = task.Title
		}
		claims := &security.Claims{UserID: task.UserID, WorkspaceID: task.WorkspaceID}
		workerCtx, workerCancel := context.WithTimeout(context.Background(), 35*time.Minute)
		h.d.Queue.RegisterWorkspaceCancel(task.WorkspaceID, task.ID, workerCancel)
		go h.runMusicGenerateWorker(workerCtx, workerCancel, claims, task.ID, title, req, outFmt)
		return nil
	})
}

// runMusicGenerateWorker 异步提交 YuE2 任务、轮询状态并 SSE 推送；纯音乐模式走两阶段 plan → ABC 人声声部静音化 → 外置 abc 生成，从底层 100% 锁死零人声。
func (h *Handler) runMusicGenerateWorker(ctx context.Context, cancel context.CancelFunc, claims *security.Claims, taskID, title string, req musicGenerateReq, outFmt string) {
	defer h.recoverWorkerPanic(claims.WorkspaceID, taskID, "音乐生成")
	if h.d != nil && h.d.Queue != nil {
		defer h.d.Queue.UnregisterCancel(taskID)
	}
	defer cancel()

	effectiveCoT := normalizeMusicCoT(req.CoT)
	maxNewTokens := calcMusicMaxNewTokens(req.DurationSec)

	var coreTags, actualStyle, lyricsForModel string
	abcForModel := strings.TrimSpace(req.ABC)
	abcVocalStripped := false

	if req.Instrumental {
		coreTags = sanitizeInstrumentalStyle(defaultStr(req.ActualStyle, req.Style))
		if coreTags != "" {
			coreTags = h.refineInstrumentalStyleWithLLM(ctx, coreTags)
		}
		actualStyle = formatInstrumentalGenStyle(coreTags)
		// 纯音乐模式无条件强制覆写歌词为 [Instrumental]，绝不携带用户残留歌词
		lyricsForModel = "[Instrumental]"

		// 两阶段纯器乐 ABC 锁定：若用户未手传 abc 则调用 /v1/music/plan 预规划乐谱，再对人声声部全小节静音并移交旋律至器乐声部
		if abcForModel == "" && h.d != nil && h.d.SRVOR != nil {
			h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusRunning, 15, 0, 0, "正在规划纯器乐 ABC 乐谱并锁定无人声声部", "", "", nil)
			planPayload := map[string]any{
				"model":  "YuE2-3B",
				"style":  actualStyle,
				"lyrics": "[Instrumental]",
				"cot":    "full",
			}
			if req.Seed != nil {
				planPayload["seed"] = *req.Seed
			}
			planResp, planErr := h.d.SRVOR.PlanMusic(ctx, planPayload)
			if ctx.Err() != nil {
				if errors.Is(ctx.Err(), context.DeadlineExceeded) {
					h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 15, 0, 0, "纯器乐乐谱规划超时", "任务执行超时", "", nil)
				} else {
					h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusCancelled, 15, 0, 0, "已取消纯器乐乐谱规划", "", "", nil)
				}
				return
			}
			if planErr == nil {
				if planned := strings.TrimSpace(toString(planResp["abc"])); planned != "" {
					abcForModel = convertABCToPureInstrumental(planned)
					abcVocalStripped = true
				}
			}
		} else if abcForModel != "" {
			abcForModel = convertABCToPureInstrumental(abcForModel)
			abcVocalStripped = true
		}

		// 上游 yue2/protocol.py 规定传入外置 abc 时 cot 不可为 "off"，强制对齐为 "full"
		if abcForModel != "" {
			effectiveCoT = "full"
		}
	} else {
		actualStyle = resolveMusicActualStyle(req)
		if isMusicCustomVoiceActive(req) && strings.TrimSpace(req.VoiceGender) != "" {
			actualStyle = applyMusicVoiceGenderHint(actualStyle, req.VoiceGender)
		}
		lyricsForModel = req.Lyrics
	}
	if h.hasDB() && actualStyle != "" {
		_, _ = h.d.DB.Pool.Exec(context.Background(), `UPDATE generation_tasks SET params_snapshot = jsonb_set(COALESCE(params_snapshot,'{}'::jsonb), '{actual_style}', to_jsonb($1::text), true) WHERE id=$2 AND workspace_id=$3`, actualStyle, taskID, claims.WorkspaceID)
	}

	payload := map[string]any{
		"model":           "YuE2-3B",
		"style":           actualStyle,
		"lyrics":          lyricsForModel,
		"instrumental":    req.Instrumental,
		"cot":             effectiveCoT,
		"response_format": outFmt,
		"max_new_tokens":  maxNewTokens,
	}
	if pm := strings.TrimSpace(req.PrecisionMode); pm != "" {
		payload["precision_mode"] = pm
	}
	if req.ChunkDecode {
		payload["chunk_decode"] = true
	}
	if abcForModel != "" {
		payload["abc"] = abcForModel
	}
	if req.Seed != nil {
		payload["seed"] = *req.Seed
	}
	if req.CFGScale != nil {
		payload["cfg_scale"] = *req.CFGScale
	}
	if req.Temperature != nil {
		payload["temperature"] = *req.Temperature
	}
	if req.TopP != nil {
		payload["top_p"] = *req.TopP
	}

	startPct := 8
	if abcVocalStripped {
		startPct = 22
	}
	hasCustomVoice := isMusicCustomVoiceActive(req)
	progressCap := 92
	if hasCustomVoice {
		progressCap = 74
	}
	audioBytes, remoteID, snap, terminated := h.runSingleYuE2Attempt(ctx, claims, taskID, payload, outFmt, startPct, progressCap, "", true)
	if terminated {
		return
	}

	voiceApplied := false
	appliedRemoteID := ""
	if hasCustomVoice {
		converted, convRemoteID, convErr := h.convertMusicAudioWithVoice(ctx, claims, taskID, req, req.VoiceName, outFmt, audioBytes)
		if convErr != nil {
			h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 80, 0, 0, "音色歌声转换失败", convErr.Error(), "", nil)
			return
		}
		audioBytes = converted
		voiceApplied = true
		appliedRemoteID = convRemoteID
	}

	h.finalizeMusicTask(claims, taskID, title, remoteID, actualStyle, req, outFmt, maxNewTokens, effectiveCoT, abcForModel, abcVocalStripped, voiceApplied, appliedRemoteID, snap, audioBytes)
}

// runSingleYuE2Attempt 执行单次 YuE2 提交、轮询与成品音频拉取；当 terminated=true 时说明任务已终态（失败或取消）。
func (h *Handler) runSingleYuE2Attempt(ctx context.Context, claims *security.Claims, taskID string, payload map[string]any, outFmt string, progressStart, progressCap int, stagePrefix string, fatalOnFail bool) ([]byte, string, map[string]any, bool) {
	created, err := h.d.SRVOR.CreateMusicTask(ctx, payload)
	if err != nil {
		if fatalOnFail {
			h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, progressStart, 0, 0, "提交 YuE2 失败", err.Error(), "", nil)
			return nil, "", nil, true
		}
		return nil, "", nil, false
	}
	remoteID := toString(created["id"])
	if remoteID == "" {
		if fatalOnFail {
			h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, progressStart, 0, 0, "YuE2 未返回任务号", "上游响应缺少 id 字段", "", nil)
			return nil, "", nil, true
		}
		return nil, "", nil, false
	}
	h.setTaskRemoteID(context.Background(), taskID, remoteID)
	initStatus := queue.StatusQueued
	if strings.EqualFold(toString(created["status"]), "running") {
		initStatus = queue.StatusRunning
	}
	initPos := max(toInt(created["queue_position"]), toInt(created["position"]))
	initAhead := max(toInt(created["queue_ahead"]), initPos)
	initStage := stagePrefix + "YuE2 队列等待中"
	if initStatus == queue.StatusQueued && initAhead > 0 {
		initStage = stagePrefix + fmt.Sprintf("YuE2 排队中（前方 %d 个任务）", initAhead)
	} else if initStatus == queue.StatusRunning {
		initStage = stagePrefix + "YuE2-3B 音乐合成中"
	}
	h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, initStatus, progressStart, 0, 0, initStage, "", "", map[string]any{"remote_task_id": remoteID})

	ticker := time.NewTicker(musicPollInterval)
	defer ticker.Stop()

	progress := progressStart + 2
	consecutiveErrs := 0
	for {
		select {
		case <-ctx.Done():
			cCtx, cCancel := context.WithTimeout(context.Background(), 8*time.Second)
			_, _ = h.d.SRVOR.CancelMusicTask(cCtx, remoteID)
			cCancel()
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, progress, 0, 0, "YuE2 音乐生成超时", "任务执行超时，已中止上游排队", "", map[string]any{"remote_task_id": remoteID})
			} else {
				h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusCancelled, progress, 0, 0, "已联动取消 YuE2 任务", "", "", map[string]any{"remote_task_id": remoteID})
			}
			return nil, remoteID, nil, true
		case <-ticker.C:
			snap, err := h.d.SRVOR.GetMusicTask(ctx, remoteID)
			if err != nil {
				consecutiveErrs++
				if consecutiveErrs >= 15 {
					if fatalOnFail {
						h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, progress, 0, 0, "YuE2 状态查询连续失败", err.Error(), "", map[string]any{"remote_task_id": remoteID})
						return nil, remoteID, nil, true
					}
					return nil, remoteID, nil, false
				}
				continue
			}
			consecutiveErrs = 0
			st := strings.ToLower(toString(snap["status"]))
			stage := stagePrefix + defaultStr(toString(snap["stage"]), "YuE2-3B 音乐合成中")
			switch st {
			case "queued", "pending", "waiting":
				pos := max(toInt(snap["queue_position"]), toInt(snap["position"]))
				ahead := max(toInt(snap["queue_ahead"]), pos)
				qStage := stagePrefix + "YuE2 排队中"
				if ahead > 0 {
					qStage = stagePrefix + fmt.Sprintf("YuE2 排队中（前方 %d 个任务）", ahead)
				}
				h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusQueued, progressStart+1, 0, 0, qStage, "", "", nil)
			case "running", "in_progress", "processing":
				if progress < progressCap {
					progress += 4
					if progress > progressCap {
						progress = progressCap
					}
				}
				h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusRunning, progress, 0, 0, stage, "", "", nil)
			case "canceled", "cancelled":
				if fatalOnFail {
					h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusCancelled, progress, 0, 0, "上游音乐任务已取消", "", "", nil)
					return nil, remoteID, nil, true
				}
				return nil, remoteID, nil, false
			case "failed":
				if fatalOnFail {
					errMsg := defaultStr(toString(snap["error"]), "YuE2 生成失败")
					h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, progress, 0, 0, "音乐生成失败", errMsg, "", nil)
					return nil, remoteID, nil, true
				}
				return nil, remoteID, nil, false
			case "completed":
				h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusRunning, progressCap, 0, 0, stagePrefix+"正在拉取音频流", "", "", nil)
				content, err := h.d.SRVOR.GetMusicTaskContent(ctx, remoteID, outFmt)
				if err != nil {
					if fatalOnFail {
						h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, progressCap, 0, 0, "拉取成品音频失败", err.Error(), "", nil)
						return nil, remoteID, nil, true
					}
					return nil, remoteID, nil, false
				}
				var audioBytes []byte
				if content.IsBinary {
					audioBytes = content.BinaryData
				} else if b64 := toString(content.JSONPayload["audio_b64"]); b64 != "" {
					audioBytes, _ = base64.StdEncoding.DecodeString(b64)
				}
				if len(audioBytes) == 0 {
					if fatalOnFail {
						h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, progressCap, 0, 0, "音频内容为空", "上游返回空音频流", "", nil)
						return nil, remoteID, nil, true
					}
					return nil, remoteID, nil, false
				}
				return audioBytes, remoteID, snap, false
			}
		}
	}
}

func (h *Handler) finalizeMusicTask(claims *security.Claims, taskID, title, remoteID, actualStyle string, req musicGenerateReq, outFmt string, maxNewTokens int, cot, strippedABC string, abcVocalStripped, voiceApplied bool, appliedRemoteID string, snap map[string]any, audioBytes []byte) {
	h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusRunning, 96, 0, 0, "正在归档音乐成品资产", "", "", nil)
	meta := map[string]any{
		"remote_task_id": remoteID, "actual_style": actualStyle, "instrumental": req.Instrumental,
		"model": "YuE2-3B", "max_new_tokens": maxNewTokens, "cot": cot,
	}
	if abcVocalStripped {
		meta["abc_vocal_stripped"] = true
		meta["instrumental_verified"] = true
	}
	if voiceApplied {
		meta["voice_applied"] = true
		meta["voice_source"] = req.VoiceSource
		meta["voice_id"] = req.VoiceID
		meta["voice_name"] = req.VoiceName
		meta["remote_voice_id"] = appliedRemoteID
	}
	filename := fmt.Sprintf("%s.%s", sanitizeFilename(title), outFmt)
	asset, err := h.saveMediaAsset(context.Background(), claims, "audio", "music", filename, mimeForAudioExt(outFmt), audioBytes, meta)
	if err != nil {
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 96, 0, 0, "归档音乐资产失败", err.Error(), "", nil)
		return
	}
	abcOut := snap["abc"]
	if abcVocalStripped && strippedABC != "" {
		abcOut = strippedABC
	}
	resPayload := map[string]any{
		"remote_task_id": remoteID, "asset_id": asset.ID, "audio_url": asset.PublicURL,
		"duration_sec": asset.DurationSec, "actual_style": actualStyle, "instrumental": req.Instrumental,
		"format": outFmt, "abc": abcOut, "engine": "YuE2-3B",
		"max_new_tokens": maxNewTokens, "cot": cot,
	}
	if abcVocalStripped {
		resPayload["abc_vocal_stripped"] = true
		resPayload["instrumental_verified"] = true
	}
	if voiceApplied {
		resPayload["voice_applied"] = true
		resPayload["voice_source"] = req.VoiceSource
		resPayload["voice_id"] = req.VoiceID
		resPayload["voice_name"] = req.VoiceName
		resPayload["remote_voice_id"] = appliedRemoteID
	}
	h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusCompleted, 100, 0, 0, "音乐生成完成并已入库", "", asset.ID, resPayload)
}

func sanitizeFilename(name string) string {
	r := strings.NewReplacer("/", "_", "\\", "_", "..", "_", " ", "_", ":", "_")
	s := strings.TrimSpace(r.Replace(name))
	if s == "" {
		return "music"
	}
	return s
}
