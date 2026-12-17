package handlers_visual

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/srvor"
	"github.com/go-chi/chi/v5"
)

func runKeyframe2KCompare(ctx context.Context, d *common.Deps, wsID, userID, taskID, srcVideoAbs string) *savedAsset {
	outDir, err := d.Storage.SafePath(filepath.Join("exports", wsID, "kf_"+taskID))
	if err != nil {
		return nil
	}
	framesRes, err := d.Media.ExtractFrames(ctx, map[string]any{
		"input_path": srcVideoAbs, "output_dir": outDir, "mode": "keyframe", "max_frames": 1, "image_format": "png",
	})
	if err != nil {
		return nil
	}
	rawFrames, _ := framesRes["frames"].([]any)
	if len(rawFrames) == 0 {
		return nil
	}
	fm, _ := rawFrames[0].(map[string]any)
	fp, _ := fm["path"].(string)
	kfBytes, err := os.ReadFile(fp)
	if err != nil || len(kfBytes) == 0 {
		return nil
	}
	upResp, err := d.SRVOR.UpscaleImage2K(ctx, srvor.FilePart{Filename: "keyframe.png", Data: kfBytes}, "")
	if err != nil {
		return nil
	}
	upBytes, err := extractFirstImageBytes(ctx, upResp)
	if err != nil {
		return nil
	}
	saved, err := saveAndRegisterAsset(ctx, d, wsID, userID, "image", "upscale_2k_compare",
		fmt.Sprintf("kf2k_%s.png", taskID[len(taskID)-6:]), "image/png", taskID, "keyframe_2k", upBytes, nil)
	if err != nil {
		return nil
	}
	return saved
}

// handleVideoHDConfirm 实现强制无水印人工验收门禁：仅当 watermark_free=true 时方转为 completed、归类素材库「视频高清处理」并解锁正式下载。
func handleVideoHDConfirm(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		taskID := strings.TrimSpace(chi.URLParam(r, "task_id"))
		var req struct {
			WatermarkFree *bool  `json:"watermark_free"`
			Note          string `json:"note"`
		}
		if err := common.DecodeJSON(r, &req); err != nil || req.WatermarkFree == nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "必须显式提交布尔字段 watermark_free (true/false)")
			return
		}

		var curStatus, outAssetID, relPath, filename string
		if hasDB(d) {
			var outPtr *string
			err := d.DB.Pool.QueryRow(r.Context(), `
				SELECT status, output_asset_id FROM generation_tasks
				WHERE id=$1 AND workspace_id=$2 AND module='upscale'
			`, taskID, claims.WorkspaceID).Scan(&curStatus, &outPtr)
			if err != nil {
				common.Error(w, http.StatusNotFound, common.CodeNotFound, "未找到对应的视频高清处理任务")
				return
			}
			if outPtr != nil {
				outAssetID = *outPtr
			}
			if outAssetID != "" {
				_ = d.DB.Pool.QueryRow(r.Context(), `
					SELECT storage_path, filename FROM media_assets WHERE id=$1 AND workspace_id=$2
				`, outAssetID, claims.WorkspaceID).Scan(&relPath, &filename)
			}
		} else {
			memHDStore.RLock()
			rec, found := memHDStore.items[taskID]
			memHDStore.RUnlock()
			if !found || rec.WorkspaceID != claims.WorkspaceID {
				common.Error(w, http.StatusNotFound, common.CodeNotFound, "未找到对应的视频高清处理任务")
				return
			}
			curStatus, outAssetID, relPath, filename = rec.Status, rec.OutputAssetID, rec.OutputRelPath, rec.OutputFilename
		}

		if curStatus != queue.StatusPendingReview && curStatus != queue.StatusCompleted {
			common.Error(w, http.StatusConflict, common.CodeConflict, fmt.Sprintf("当前任务状态为 %s，仅 pending_review 阶段可执行人工无水印确认", curStatus))
			return
		}

		// 报告存在水印 -> 拒绝解锁下载，标记 failed
		if !*req.WatermarkFree {
			reason := "人工回放验收报告存在水印，已拦截下载与入库"
			if strings.TrimSpace(req.Note) != "" {
				reason += "：" + strings.TrimSpace(req.Note)
			}
			if hasDB(d) {
				_, _ = d.DB.Pool.Exec(r.Context(), `
					UPDATE generation_tasks SET watermark_confirmed=FALSE, updated_at=NOW() WHERE id=$1
				`, taskID)
				if outAssetID != "" {
					_, _ = d.DB.Pool.Exec(r.Context(), `
						UPDATE media_assets SET source_tag='upscale_rejected', deleted_at=NOW(), updated_at=NOW()
						WHERE id=$1 AND workspace_id=$2 AND source_tag='upscale_pending'
					`, outAssetID, claims.WorkspaceID)
				}
			} else {
				memHDStore.Lock()
				if rec := memHDStore.items[taskID]; rec != nil {
					rec.Status = queue.StatusFailed
					rec.WatermarkFree = false
					rec.ReviewNote = req.Note
				}
				memHDStore.Unlock()
			}
			updateTaskProgress(r.Context(), d, claims.WorkspaceID, taskID, queue.StatusFailed, 100, 2, 2, "验收未通过（报告有水印）", reason, outAssetID, map[string]any{
				"watermark_free": false, "download_unlocked": false, "note": req.Note,
				"guidance": "已自动隔离该含水印成片并禁止入库与下载，请检查源素材或切换处理档位后点击「断点重试」重新增强",
			})
			common.OK(w, map[string]any{
				"task_id": taskID, "status": queue.StatusFailed,
				"watermark_free": false, "download_unlocked": false, "message": reason,
				"guidance": "已隔离该待验收成片，请重新提交增强任务或更换无水印源片",
			})
			return
		}

		// 确认无水印 -> 转为 completed、归类至素材库「视频高清处理」(source_tag='upscale_hd') 并解锁正式下载直链
		if hasDB(d) {
			_, _ = d.DB.Pool.Exec(r.Context(), `
				UPDATE generation_tasks SET watermark_confirmed=TRUE, status='completed', finished_at=NOW(), updated_at=NOW() WHERE id=$1
			`, taskID)
			if outAssetID != "" {
				_, _ = d.DB.Pool.Exec(r.Context(), `
					UPDATE media_assets
					SET source_tag='upscale_hd', meta=meta || '{"watermark_confirmed":true,"library_category":"视频高清处理"}'::jsonb, updated_at=NOW()
					WHERE id=$1 AND workspace_id=$2
				`, outAssetID, claims.WorkspaceID)
			}
		} else {
			memHDStore.Lock()
			if rec := memHDStore.items[taskID]; rec != nil {
				rec.Status = queue.StatusCompleted
				rec.WatermarkFree = true
				rec.ReviewNote = req.Note
			}
			memHDStore.Unlock()
			memAssetIndex.Lock()
			if entry, exists := memAssetIndex.items[outAssetID]; exists {
				entry.SourceTag = "upscale_hd"
				memAssetIndex.items[outAssetID] = entry
			}
			memAssetIndex.Unlock()
		}

		downloadURL := ""
		if d.Storage != nil && relPath != "" {
			downloadURL, _, _, _ = d.Storage.SignPublicURL(relPath, filename, 24*time.Hour)
		}
		updateTaskProgress(r.Context(), d, claims.WorkspaceID, taskID, queue.StatusCompleted, 100, 2, 2,
			"已确认无水印，归类至素材库「视频高清处理」并解锁下载", "", outAssetID, map[string]any{
				"watermark_free": true, "download_unlocked": true, "download_url": downloadURL, "source_tag": "upscale_hd",
			})
		common.OK(w, map[string]any{
			"task_id":           taskID,
			"status":            queue.StatusCompleted,
			"output_asset_id":   outAssetID,
			"source_tag":        "upscale_hd",
			"library_category":  "视频高清处理",
			"watermark_free":    true,
			"download_unlocked": true,
			"download_url":      downloadURL,
		})
	}
}
