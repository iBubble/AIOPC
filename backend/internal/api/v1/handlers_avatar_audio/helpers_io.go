package handlers_avatar_audio

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/ai-opc/opc-server/internal/srvor"
	"github.com/ai-opc/opc-server/internal/sse"
	"github.com/ai-opc/opc-server/internal/storage"
	"github.com/google/uuid"
)

// persistAssetRecord 探测文件物理属性并持久化至 media_assets 表。
func (h *Handler) persistAssetRecord(
	ctx context.Context, claims *security.Claims, assetType, sourceTag, filename, mimeType, rel, abs string,
	size int64, sha string, meta map[string]any,
) (*assetInfo, error) {
	info := &assetInfo{
		ID:          "ast_" + uuid.NewString()[:12],
		AssetType:   assetType,
		SourceTag:   sourceTag,
		Filename:    filepath.Base(filename),
		MimeType:    mimeType,
		FileSize:    size,
		StoragePath: rel,
		AbsPath:     abs,
		PublicURL:   h.signURL(rel, filepath.Base(filename), 6*time.Hour),
	}
	probedLocal := false
	if (assetType == "image" || strings.HasPrefix(strings.ToLower(mimeType), "image/")) && abs != "" {
		if w, h, ok := storage.ProbeImageDimensions(abs); ok {
			info.Width, info.Height = w, h
			probedLocal = true
		}
	}
	if !probedLocal && h.d.Media != nil && abs != "" {
		probeCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
		if p, err := h.d.Media.Probe(probeCtx, abs); err == nil {
			info.Width = toInt(p["width"])
			info.Height = toInt(p["height"])
			info.DurationSec = toFloat(p["duration_sec"])
			info.FPS = toFloat(p["fps"])
		}
		cancel()
	}
	if info.DurationSec <= 0 && assetType == "audio" && abs != "" {
		info.DurationSec = parseWAVDurationFile(abs)
	}
	if meta == nil {
		meta = map[string]any{}
	}
	metaBytes, _ := json.Marshal(meta)
	if h.hasDB() {
		_, err := h.d.DB.Pool.Exec(ctx, `
			INSERT INTO media_assets(id, workspace_id, user_id, asset_type, source_tag, filename, mime_type, file_size, storage_path, width, height, duration_sec, fps, checksum_sha256, meta)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15::jsonb)
		`, info.ID, claims.WorkspaceID, claims.UserID, info.AssetType, info.SourceTag, info.Filename,
			info.MimeType, info.FileSize, info.StoragePath, info.Width, info.Height, info.DurationSec, info.FPS, sha, string(metaBytes))
		if err != nil {
			return nil, fmt.Errorf("登记媒体资产记录失败: %w", err)
		}
	}
	return info, nil
}

// registerExistingFileAsset 将已写入磁盘的外部/侧车输出文件归档入库至 LocalStore 与 media_assets。
func (h *Handler) registerExistingFileAsset(
	ctx context.Context, claims *security.Claims, assetType, sourceTag, srcAbsPath, origFilename, mimeType string,
	meta map[string]any,
) (*assetInfo, error) {
	f, err := os.Open(srcAbsPath)
	if err != nil {
		return nil, fmt.Errorf("打开产出媒体文件失败: %w", err)
	}
	defer f.Close()
	if origFilename == "" {
		origFilename = filepath.Base(srcAbsPath)
	}
	rel, abs, size, sha, err := h.d.Storage.SaveBytes(claims.WorkspaceID, sourceTag, origFilename, f)
	if err != nil {
		return nil, fmt.Errorf("归档产出媒体文件失败: %w", err)
	}
	return h.persistAssetRecord(ctx, claims, assetType, sourceTag, origFilename, mimeType, rel, abs, size, sha, meta)
}

// allocTempWorkDir 为异步长任务在存储区内分配隔离临时工作目录。
func (h *Handler) allocTempWorkDir(prefix string) (string, error) {
	dir, err := os.MkdirTemp("", "opc-"+prefix+"-*")
	if err != nil {
		return "", fmt.Errorf("创建临时工作目录失败: %w", err)
	}
	return dir, nil
}

// isMultipart 判断请求是否为 multipart/form-data。
func isMultipart(r *http.Request) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type"))), "multipart/")
}

// readUploadedFile 从 multipart 表单按候选字段名读取文件并校验大小上限。
func readUploadedFile(r *http.Request, fieldNames []string, maxBytes int64) (string, []byte, bool, error) {
	if r.MultipartForm == nil {
		if err := r.ParseMultipartForm(32 << 20); err != nil {
			return "", nil, false, fmt.Errorf("解析表单上传失败: %w", err)
		}
	}
	for _, name := range fieldNames {
		fhs := r.MultipartForm.File[name]
		if len(fhs) == 0 {
			continue
		}
		fh := fhs[0]
		if maxBytes > 0 && fh.Size > maxBytes {
			return "", nil, true, fmt.Errorf("文件 %s 大小超过上限 (%d MB)", fh.Filename, maxBytes/(1<<20))
		}
		f, err := fh.Open()
		if err != nil {
			return "", nil, true, err
		}
		defer f.Close()
		limit := maxBytes
		if limit <= 0 {
			limit = 160 << 20
		}
		data, err := io.ReadAll(io.LimitReader(f, limit+1))
		if err != nil {
			return "", nil, true, err
		}
		if int64(len(data)) > limit {
			return "", nil, true, fmt.Errorf("文件 %s 超出允许大小上限 (%d MB)", fh.Filename, limit/(1<<20))
		}
		return fh.Filename, data, true, nil
	}
	return "", nil, false, nil
}

// createTaskRecord 创建异步任务，兼容无数据库单元测试降级。
func (h *Handler) createTaskRecord(ctx context.Context, t *queue.Task) (*queue.Task, error) {
	if t.ID == "" {
		t.ID = "tsk_" + uuid.NewString()[:12]
	}
	if h.d != nil && h.d.Queue != nil && h.hasDB() {
		return h.d.Queue.Create(ctx, t)
	}
	if t.Status == "" {
		t.Status = queue.StatusQueued
	}
	now := time.Now()
	t.CreatedAt, t.UpdatedAt = now, now
	return t, nil
}

// updateTaskProgress 更新异步任务状态并广播 SSE 事件。
func (h *Handler) updateTaskProgress(
	ctx context.Context, wsID, taskID, status string, progress, segIdx, segTotal int,
	stage, errMsg, outAssetID string, result map[string]any,
) {
	if h.d != nil && h.d.Queue != nil && h.hasDB() {
		if err := h.d.Queue.UpdateProgress(ctx, wsID, taskID, status, progress, segIdx, segTotal, stage, errMsg, outAssetID, result); err != nil {
			slog.Warn("更新数字人/音频任务进度失败", "task_id", taskID, "status", status, "err", err)
		}
		return
	}
	if h.d != nil && h.d.SSE != nil && wsID != "" {
		_ = h.d.SSE.Publish(ctx, sse.WorkspaceChannel(wsID), sse.Event{
			Type: "task_progress",
			Data: map[string]any{
				"task_id": taskID, "status": status, "progress": progress,
				"seg_idx": segIdx, "seg_total": segTotal, "stage": stage,
				"error_message": errMsg, "output_asset_id": outAssetID, "result": result,
			},
		})
	}
}

// setTaskRemoteID 写入外部或上游队列任务号（供反查和联动取消）。
func (h *Handler) setTaskRemoteID(ctx context.Context, taskID, remoteID string) {
	if h.hasDB() && remoteID != "" {
		_, _ = h.d.DB.Pool.Exec(ctx, `UPDATE generation_tasks SET remote_task_id=$2, updated_at=NOW() WHERE id=$1`, taskID, remoteID)
	}
}

// upsertTaskSegment 写入或更新 task_segments 分段执行状态。
func (h *Handler) upsertTaskSegment(ctx context.Context, taskID string, segIdx int, status string, startSec, endSec float64, outAssetID, errMsg string, meta map[string]any) {
	if !h.hasDB() {
		return
	}
	segID := fmt.Sprintf("seg_%s_%04d", strings.TrimPrefix(taskID, "tsk_"), segIdx)
	metaBytes, _ := json.Marshal(nonNilMap(meta))
	var outPtr any
	if outAssetID != "" {
		outPtr = outAssetID
	}
	_, _ = h.d.DB.Pool.Exec(ctx, `
		INSERT INTO task_segments(id, task_id, seg_index, status, start_sec, end_sec, output_asset_id, error_message, meta)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9::jsonb)
		ON CONFLICT (task_id, seg_index)
		DO UPDATE SET status=EXCLUDED.status, start_sec=EXCLUDED.start_sec, end_sec=EXCLUDED.end_sec,
		              output_asset_id=COALESCE(EXCLUDED.output_asset_id, task_segments.output_asset_id),
		              error_message=EXCLUDED.error_message, meta=EXCLUDED.meta, updated_at=NOW()
	`, segID, taskID, segIdx, status, startSec, endSec, outPtr, errMsg, string(metaBytes))
}

func sha256Hex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func nonNilMap(in map[string]any) map[string]any {
	if in == nil {
		return map[string]any{}
	}
	return in
}

func toInt(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	default:
		return 0
	}
}

func toFloat(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case float32:
		return float64(n)
	case int:
		return float64(n)
	case int64:
		return float64(n)
	default:
		return 0
	}
}

func toString(v any) string {
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s)
	}
	return ""
}

func isPayloadTooLargeErr(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "超过上限") || strings.Contains(msg, "超出允许大小上限") || errors.Is(err, http.ErrContentLength)
}

var thinkBlockRe = regexp.MustCompile(`(?s)<think>.*?</think>`)

// extractLLMText 提取 Qwen3.8/DeepSeek 有效回答，自动剥离 <think> 标签并在 Content 为空时兜底 ReasoningContent。
func extractLLMText(resp *srvor.ChatResponse) string {
	if resp == nil || len(resp.Choices) == 0 {
		return ""
	}
	msg := resp.Choices[0].Message
	clean := strings.TrimSpace(thinkBlockRe.ReplaceAllString(msg.Content, ""))
	if clean != "" {
		return clean
	}
	return strings.TrimSpace(thinkBlockRe.ReplaceAllString(msg.ReasoningContent, ""))
}

// recoverWorkerPanic 统一捕获数字人/音乐后台协程 panic 并置任务为 failed，防止任务永久卡死在 running。
func (h *Handler) recoverWorkerPanic(wsID, taskID, workerName string) {
	if r := recover(); r != nil {
		slog.Error("异步数字人/音频任务发生异常崩溃", "worker", workerName, "task_id", taskID, "panic", r)
		failCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		h.updateTaskProgress(failCtx, wsID, taskID, queue.StatusFailed, 0, 0, 0, workerName+"内部异常", fmt.Sprintf("任务内部异常: %v", r), "", nil)
	}
}
