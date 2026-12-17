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
	Title         string   `json:"title"`
	Style         string   `json:"style"`
	ActualStyle   string   `json:"actual_style"`
	Lyrics        string   `json:"lyrics"`
	Instrumental  bool     `json:"instrumental"`
	DurationSec   int      `json:"duration_sec"`
	PrecisionMode string   `json:"precision_mode"` // int8 | fp16
	ChunkDecode   bool     `json:"chunk_decode"`
	CoT           string   `json:"cot"`
	ABC           string   `json:"abc"`
	Seed          *int64   `json:"seed"`
	CFGScale      *float64 `json:"cfg_scale"`
	Temperature   *float64 `json:"temperature"`
	TopP          *float64 `json:"top_p"`
	OutputFormat  string   `json:"output_format"` // mp3 | flac | wav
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

// handleMusicGenerate POST /music/generate：真实对接 :29109 YuE2-3B 异步任务队列，后台协程轮询并 SSE 广播，支持联动取消与一键复用。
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
	if req.Seed != nil {
		snapshot["seed"] = *req.Seed
	}
	task, err := h.createTaskRecord(r.Context(), &queue.Task{
		WorkspaceID:    claims.WorkspaceID,
		UserID:         claims.UserID,
		Module:         "music",
		SubMode:        "yue2_generate",
		Engine:         "srvor_local",
		Title:          title,
		Status:         queue.StatusQueued,
		Stage:          "已提交至 YuE2-3B 音乐生成队列",
		ParamsSnapshot: snapshot,
	})
	if err != nil {
		common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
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

// runMusicGenerateWorker 异步提交 YuE2 任务、轮询状态并 SSE 推送，支持纯音乐强制净化、声学质检二次零人声兜底与联动取消。
func (h *Handler) runMusicGenerateWorker(ctx context.Context, cancel context.CancelFunc, claims *security.Claims, taskID, title string, req musicGenerateReq, outFmt string) {
	defer h.recoverWorkerPanic(claims.WorkspaceID, taskID, "音乐生成")
	if h.d != nil && h.d.Queue != nil {
		defer h.d.Queue.UnregisterCancel(taskID)
	}
	defer cancel()

	req.CoT = normalizeMusicCoT(req.CoT)
	maxNewTokens := calcMusicMaxNewTokens(req.DurationSec)

	var coreTags, actualStyle, lyricsForModel string
	if req.Instrumental {
		coreTags = sanitizeInstrumentalStyle(defaultStr(req.ActualStyle, req.Style))
		if coreTags != "" {
			coreTags = h.refineInstrumentalStyleWithLLM(ctx, coreTags)
		}
		actualStyle = formatInstrumentalGenStyle(coreTags)
		// 纯音乐模式无条件强制覆写歌词为 [Instrumental]，绝不携带用户残留歌词
		lyricsForModel = "[Instrumental]"
	} else {
		actualStyle = resolveMusicActualStyle(req)
		lyricsForModel = req.Lyrics
	}

	payload := map[string]any{
		"model":           "YuE2-3B",
		"style":           actualStyle,
		"lyrics":          lyricsForModel,
		"instrumental":    req.Instrumental,
		"cot":             req.CoT,
		"response_format": outFmt,
		"max_new_tokens":  maxNewTokens,
	}
	if pm := strings.TrimSpace(req.PrecisionMode); pm != "" {
		payload["precision_mode"] = pm
	}
	if req.ChunkDecode {
		payload["chunk_decode"] = true
	}
	if req.ABC != "" {
		payload["abc"] = req.ABC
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

	audioBytes, remoteID, snap, terminated := h.runSingleYuE2Attempt(ctx, claims, taskID, payload, outFmt, 8, 84, "", true)
	if terminated {
		return
	}

	chosenAudio, chosenRemoteID, chosenSnap, chosenStyle := audioBytes, remoteID, snap, actualStyle
	var chosenRMS float64
	hasRMS := false
	retried := false

	// 纯音乐声学质检：分离人声轨计算 RMS dBFS，若超过 -26 dBFS 则自动更换 seed 与超强纯器乐约束重跑 1 次择优入库。
	if req.Instrumental && h.d != nil && h.d.SRVOR != nil {
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusRunning, 86, 0, 0, "正在进行纯音乐零人声声学质检", "", "", nil)
		if rms1, ok := h.measureVocalRMSdBFS(ctx, audioBytes, outFmt); ok {
			chosenRMS, hasRMS = rms1, true
			if rms1 > vocalRMSThresholdDBFS {
				h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusRunning, 88, 0, 0, "检测到疑似人声残留，正在以超强纯器乐约束自动重生成", "", "", nil)
				retryPayload := make(map[string]any, len(payload)+1)
				for k, v := range payload {
					retryPayload[k] = v
				}
				retryStyle := formatInstrumentalRetryStyle(coreTags)
				retrySeed := (time.Now().UnixNano() % 900000) + 10000
				if req.Seed != nil {
					retrySeed = *req.Seed + 7919
				}
				retryPayload["style"] = retryStyle
				retryPayload["lyrics"] = ""
				retryPayload["seed"] = retrySeed

				audio2, remote2, snap2, term2 := h.runSingleYuE2Attempt(ctx, claims, taskID, retryPayload, outFmt, 89, 95, "零人声二次净化 · ", false)
				if term2 {
					return
				}
				if len(audio2) > 0 {
					retried = true
					if rms2, ok2 := h.measureVocalRMSdBFS(ctx, audio2, outFmt); ok2 {
						if rms2 < rms1 {
							chosenAudio, chosenRemoteID, chosenSnap, chosenStyle = audio2, remote2, snap2, retryStyle
							chosenRMS, hasRMS = rms2, true
						}
					} else {
						chosenAudio, chosenRemoteID, chosenSnap, chosenStyle = audio2, remote2, snap2, retryStyle
						hasRMS = false
					}
				}
			}
		}
	}

	h.finalizeMusicTask(claims, taskID, title, chosenRemoteID, chosenStyle, req.Instrumental, outFmt, maxNewTokens, req.CoT, chosenSnap, chosenAudio, chosenRMS, hasRMS, retried)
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
	if !fatalOnFail {
		initStatus = queue.StatusRunning
	}
	h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, initStatus, progressStart, 0, 0, stagePrefix+"YuE2 队列等待中", "", "", map[string]any{"remote_task_id": remoteID})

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
			case "queued":
				h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, initStatus, progressStart+1, 0, 0, stagePrefix+"YuE2 排队中", "", "", nil)
			case "running":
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

func (h *Handler) finalizeMusicTask(claims *security.Claims, taskID, title, remoteID, actualStyle string, instrumental bool, outFmt string, maxNewTokens int, cot string, snap map[string]any, audioBytes []byte, vocalRMS float64, hasRMS, retried bool) {
	h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusRunning, 96, 0, 0, "正在归档音乐成品资产", "", "", nil)
	meta := map[string]any{
		"remote_task_id": remoteID, "actual_style": actualStyle, "instrumental": instrumental,
		"model": "YuE2-3B", "max_new_tokens": maxNewTokens, "cot": cot,
	}
	if instrumental {
		meta["instrumental_retried"] = retried
		if hasRMS {
			meta["vocal_rms_db"] = vocalRMS
			meta["instrumental_verified"] = vocalRMS <= vocalRMSThresholdDBFS
		}
	}
	filename := fmt.Sprintf("%s.%s", sanitizeFilename(title), outFmt)
	asset, err := h.saveMediaAsset(context.Background(), claims, "audio", "music", filename, mimeForAudioExt(outFmt), audioBytes, meta)
	if err != nil {
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 96, 0, 0, "归档音乐资产失败", err.Error(), "", nil)
		return
	}
	resPayload := map[string]any{
		"remote_task_id": remoteID, "asset_id": asset.ID, "audio_url": asset.PublicURL,
		"duration_sec": asset.DurationSec, "actual_style": actualStyle, "instrumental": instrumental,
		"format": outFmt, "abc": snap["abc"], "engine": "YuE2-3B",
		"max_new_tokens": maxNewTokens, "cot": cot,
	}
	if instrumental {
		resPayload["instrumental_retried"] = retried
		if hasRMS {
			resPayload["vocal_rms_db"] = vocalRMS
			resPayload["instrumental_verified"] = vocalRMS <= vocalRMSThresholdDBFS
		}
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
