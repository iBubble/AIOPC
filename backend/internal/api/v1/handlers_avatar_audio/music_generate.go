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
	Lyrics        string   `json:"lyrics"`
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
	if req.CoT == "" {
		req.CoT = "full"
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = "AI 音乐创作_" + time.Now().Format("150405")
	}

	snapshot := map[string]any{
		"title": title, "style": req.Style, "lyrics": req.Lyrics,
		"duration_sec": req.DurationSec, "precision_mode": defaultStr(req.PrecisionMode, "int8"),
		"chunk_decode": req.ChunkDecode, "cot": req.CoT, "output_format": outFmt,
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
		if req.CoT == "" {
			req.CoT = "full"
		}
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

// runMusicGenerateWorker 异步提交 YuE2 任务、轮询状态并 SSE 推送，支持用户取消联动调 /cancel 与音频拉取入库。
func (h *Handler) runMusicGenerateWorker(ctx context.Context, cancel context.CancelFunc, claims *security.Claims, taskID, title string, req musicGenerateReq, outFmt string) {
	defer h.recoverWorkerPanic(claims.WorkspaceID, taskID, "音乐生成")
	if h.d != nil && h.d.Queue != nil {
		defer h.d.Queue.UnregisterCancel(taskID)
	}
	defer cancel()

	payload := map[string]any{
		"model":           "YuE2-3B",
		"style":           req.Style,
		"lyrics":          req.Lyrics,
		"cot":             req.CoT,
		"response_format": outFmt,
		"max_new_tokens":  req.DurationSec * 50,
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

	created, err := h.d.SRVOR.CreateMusicTask(ctx, payload)
	if err != nil {
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 0, 0, 0, "提交 YuE2 失败", err.Error(), "", nil)
		return
	}
	remoteID := toString(created["id"])
	if remoteID == "" {
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 0, 0, 0, "YuE2 未返回任务号", "上游响应缺少 id 字段", "", nil)
		return
	}
	h.setTaskRemoteID(context.Background(), taskID, remoteID)
	h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusQueued, 8, 0, 0, "YuE2 队列等待中", "", "", map[string]any{"remote_task_id": remoteID})

	ticker := time.NewTicker(musicPollInterval)
	defer ticker.Stop()

	var lastSnap map[string]any
	progress := 12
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
			return
		case <-ticker.C:
			snap, err := h.d.SRVOR.GetMusicTask(ctx, remoteID)
			if err != nil {
				consecutiveErrs++
				if consecutiveErrs >= 15 {
					h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, progress, 0, 0, "YuE2 状态查询连续失败", err.Error(), "", map[string]any{"remote_task_id": remoteID})
					return
				}
				continue
			}
			consecutiveErrs = 0
			lastSnap = snap
			st := strings.ToLower(toString(snap["status"]))
			stage := defaultStr(toString(snap["stage"]), "YuE2-3B 音乐合成中")
			switch st {
			case "queued":
				h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusQueued, 10, 0, 0, "YuE2 排队中", "", "", nil)
			case "running":
				if progress < 88 {
					progress += 6
				}
				h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusRunning, progress, 0, 0, stage, "", "", nil)
			case "canceled", "cancelled":
				h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusCancelled, progress, 0, 0, "上游音乐任务已取消", "", "", nil)
				return
			case "failed":
				errMsg := defaultStr(toString(snap["error"]), "YuE2 生成失败")
				h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, progress, 0, 0, "音乐生成失败", errMsg, "", nil)
				return
			case "completed":
				h.finalizeMusicTask(ctx, claims, taskID, title, remoteID, req.Style, outFmt, lastSnap)
				return
			}
		}
	}
}

func (h *Handler) finalizeMusicTask(ctx context.Context, claims *security.Claims, taskID, title, remoteID, style, outFmt string, snap map[string]any) {
	h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusRunning, 92, 0, 0, "正在拉取并归档音频成品", "", "", nil)
	content, err := h.d.SRVOR.GetMusicTaskContent(ctx, remoteID, outFmt)
	if err != nil {
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 92, 0, 0, "拉取成品音频失败", err.Error(), "", nil)
		return
	}
	var audioBytes []byte
	if content.IsBinary {
		audioBytes = content.BinaryData
	} else if b64 := toString(content.JSONPayload["audio_b64"]); b64 != "" {
		audioBytes, _ = base64.StdEncoding.DecodeString(b64)
	}
	if len(audioBytes) == 0 {
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 92, 0, 0, "音频内容为空", "上游返回空音频流", "", nil)
		return
	}
	filename := fmt.Sprintf("%s.%s", sanitizeFilename(title), outFmt)
	asset, err := h.saveMediaAsset(context.Background(), claims, "audio", "music", filename, mimeForAudioExt(outFmt), audioBytes, map[string]any{
		"remote_task_id": remoteID, "actual_style": style, "model": "YuE2-3B",
	})
	if err != nil {
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 95, 0, 0, "归档音乐资产失败", err.Error(), "", nil)
		return
	}
	resPayload := map[string]any{
		"remote_task_id": remoteID, "asset_id": asset.ID, "audio_url": asset.PublicURL,
		"duration_sec": asset.DurationSec, "actual_style": style, "format": outFmt,
		"abc": snap["abc"], "engine": "YuE2-3B",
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
