package handlers_visual

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/ai-opc/opc-server/internal/sse"
	"github.com/google/uuid"
)

// mentionPattern 匹配前端 AtMentionComposer 插入的结构化资产引用令牌。
var mentionPattern = regexp.MustCompile(`@\[(character|asset|motion|voice):([^|\]]+)\|([^\]]+)\]`)

// mentionRef 表示从提示词中解析出的一条 @ 资产引用。
type mentionRef struct {
	Type  string `json:"type"`
	ID    string `json:"id"`
	Label string `json:"label"`
}

// savedAsset 描述落盘并注册到 media_assets 表后的媒体资产摘要。
type savedAsset struct {
	ID                   string     `json:"id"`
	AssetType            string     `json:"asset_type"`
	SourceTag            string     `json:"source_tag"`
	Filename             string     `json:"filename"`
	MimeType             string     `json:"mime_type"`
	FileSize             int64      `json:"file_size"`
	StoragePath          string     `json:"storage_path"`
	AbsPath              string     `json:"-"`
	Width                int        `json:"width"`
	Height               int        `json:"height"`
	DurationSec          float64    `json:"duration_sec,omitempty"`
	FPS                  float64    `json:"fps,omitempty"`
	SignedURL            string     `json:"url"`
	ProjectID            string     `json:"project_id,omitempty"`
	CategorySlot         string     `json:"category_slot,omitempty"`
	GenerationStartedAt  *time.Time `json:"started_at,omitempty"`
	GenerationFinishedAt *time.Time `json:"finished_at,omitempty"`
	GenerationDurationMs int64      `json:"generation_duration_ms,omitempty"`
}

func mustClaims(w http.ResponseWriter, r *http.Request) (*security.Claims, bool) {
	claims, ok := security.ClaimsFromContext(r.Context())
	if !ok || claims == nil {
		common.Error(w, http.StatusUnauthorized, common.CodeUnauthorized, "未登录或访问令牌无效")
		return nil, false
	}
	return claims, true
}

func hasDB(d *common.Deps) bool {
	return d != nil && d.DB != nil && d.DB.Pool != nil
}

// createAsyncTask 统一创建异步任务；当数据库未初始化（如纯单元测试）时自动回退内存任务对象并推送 SSE。
func createAsyncTask(ctx context.Context, d *common.Deps, t *queue.Task) (*queue.Task, error) {
	if t.ID == "" {
		t.ID = "tsk_" + uuid.NewString()[:12]
	}
	if t.Status == "" {
		t.Status = queue.StatusQueued
	}
	if t.Engine == "" {
		t.Engine = "srvor_local"
	}
	if hasDB(d) && d.Queue != nil {
		return d.Queue.Create(ctx, t)
	}
	now := time.Now()
	t.CreatedAt, t.UpdatedAt = now, now
	saveMemTaskMeta(t.WorkspaceID, t.ID, t.UserID, t.SubMode, t.Status, t.Title, t.OutputAssetID, t.ParamsSnapshot)
	publishTaskSSE(ctx, d, t.WorkspaceID, t.ID, "task.created", t)
	return t, nil
}

// updateTaskProgress 统一更新任务进度并广播 SSE。
func updateTaskProgress(ctx context.Context, d *common.Deps, wsID, taskID, status string, progress, segIdx, segTotal int, stage, errMsg, outputAssetID string, result map[string]any) {
	if hasDB(d) && d.Queue != nil {
		if err := d.Queue.UpdateProgress(ctx, wsID, taskID, status, progress, segIdx, segTotal, stage, errMsg, outputAssetID, result); err != nil {
			slog.Warn("更新任务进度失败", "task_id", taskID, "status", status, "err", err)
		}
		return
	}
	updateMemTaskMetaStatus(wsID, taskID, status, outputAssetID)
	evType := "task.progress"
	switch status {
	case queue.StatusCompleted:
		evType = "task.completed"
	case queue.StatusFailed:
		evType = "task.failed"
	case queue.StatusCancelled:
		evType = "task.cancelled"
	}
	if len(result) > 0 {
		saveMemTaskResultPayload(wsID, taskID, result)
	}
	payload := map[string]any{
		"id": taskID, "task_id": taskID, "status": status, "progress": progress,
		"seg_idx": segIdx, "seg_total": segTotal, "stage": stage,
		"error_message": errMsg, "output_asset_id": outputAssetID,
		"result_payload": result, "updated_at": time.Now(),
	}
	if outputAssetID != "" {
		payload["output_url"] = fmt.Sprintf("/api/v1/assets/%s/download?inline=1", outputAssetID)
	}
	publishTaskSSE(ctx, d, wsID, taskID, evType, payload)
}

func publishTaskSSE(ctx context.Context, d *common.Deps, wsID, taskID, evType string, payload any) {
	if d == nil || d.SSE == nil {
		return
	}
	ev := sse.Event{Type: evType, Data: payload}
	_ = d.SSE.Publish(ctx, sse.WorkspaceChannel(wsID), ev)
	if taskID != "" {
		_ = d.SSE.Publish(ctx, sse.TaskChannel(taskID), ev)
	}
}

// launchTaskRunner 在独立协程中安全执行异步任务，注册取消句柄并统一捕获 panic。
func launchTaskRunner(d *common.Deps, wsID, taskID string, timeout time.Duration, fn func(ctx context.Context) error) {
	if timeout <= 0 {
		timeout = 30 * time.Minute
	}
	bgCtx, cancel := context.WithTimeout(context.Background(), timeout)
	if d != nil && d.Queue != nil {
		d.Queue.RegisterWorkspaceCancel(wsID, taskID, cancel)
	}
	go func() {
		defer func() {
			if r := recover(); r != nil {
				slog.Error("异步视觉任务发生异常崩溃", "task_id", taskID, "panic", r)
				failCtx, failCancel := context.WithTimeout(context.Background(), 10*time.Second)
				updateTaskProgress(failCtx, d, wsID, taskID, queue.StatusFailed, 0, 0, 0, "任务内部异常", fmt.Sprintf("内部异常: %v", r), "", nil)
				failCancel()
			}
			if d != nil && d.Queue != nil {
				d.Queue.UnregisterCancel(taskID)
			}
			cancel()
		}()
		if err := fn(bgCtx); err != nil {
			if d != nil && d.Queue != nil && d.Queue.IsShuttingDown() {
				slog.Info("服务优雅停机中，保留任务中间态供重启自动恢复", "task_id", taskID)
				return
			}
			failCtx, failCancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer failCancel()
			if errors.Is(err, context.Canceled) {
				updateTaskProgress(failCtx, d, wsID, taskID, queue.StatusCancelled, 0, 0, 0, "任务已取消", "", "", nil)
				return
			}
			slog.Error("异步视觉任务执行失败", "task_id", taskID, "err", err)
			updateTaskProgress(failCtx, d, wsID, taskID, queue.StatusFailed, 0, 0, 0, "执行失败", err.Error(), "", nil)
		}
	}()
}
