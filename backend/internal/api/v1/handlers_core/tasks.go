package handlers_core

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/go-chi/chi/v5"
)

func handleTasksList(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.DB == nil || d.DB.Pool == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		claims, _ := security.ClaimsFromContext(r.Context())
		page, pageSize := common.ParsePagination(r)
		module := strings.TrimSpace(r.URL.Query().Get("module"))
		status := strings.TrimSpace(r.URL.Query().Get("status"))

		where := []string{"workspace_id=$1"}
		args := []any{claims.WorkspaceID}
		idx := 2
		if module != "" {
			where = append(where, fmt.Sprintf("module=$%d", idx))
			args = append(args, module)
			idx++
		}
		if status != "" {
			where = append(where, fmt.Sprintf("status=$%d", idx))
			args = append(args, status)
			idx++
		}
		cond := strings.Join(where, " AND ")

		var total int64
		_ = d.DB.Pool.QueryRow(r.Context(), "SELECT COUNT(*) FROM generation_tasks WHERE "+cond, args...).Scan(&total)
		args = append(args, pageSize, (page-1)*pageSize)
		rows, err := d.DB.Pool.Query(r.Context(), fmt.Sprintf(`
			SELECT id, module, sub_mode, engine, title, status, progress, seg_idx, seg_total,
			       stage, error_message, params_snapshot, result_payload, COALESCE(output_asset_id,''),
			       watermark_confirmed, created_at, updated_at
			FROM generation_tasks WHERE %s ORDER BY created_at DESC LIMIT $%d OFFSET $%d
		`, cond, idx, idx+1), args...)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询任务列表失败")
			return
		}
		defer rows.Close()

		items := make([]map[string]any, 0)
		for rows.Next() {
			var id, mod, sub, eng, title, st, stage, errMsg, outID string
			var prog, segIdx, segTotal int
			var wm bool
			var paramsRaw, resRaw []byte
			var createdAt, updatedAt time.Time
			if rows.Scan(&id, &mod, &sub, &eng, &title, &st, &prog, &segIdx, &segTotal, &stage, &errMsg, &paramsRaw, &resRaw, &outID, &wm, &createdAt, &updatedAt) == nil {
				params, result := map[string]any{}, map[string]any{}
				_ = json.Unmarshal(paramsRaw, &params)
				_ = json.Unmarshal(resRaw, &result)
				item := map[string]any{
					"id": id, "task_id": id, "module": mod, "sub_mode": sub, "engine": eng,
					"title": title, "status": st, "progress": prog, "seg_idx": segIdx, "seg_total": segTotal,
					"stage": stage, "error_message": errMsg,
					"params_snapshot": sanitizeSnapshot(params),
					"result_payload":  sanitizeResultPayload(result, outID),
					"output_asset_id": outID, "watermark_confirmed": wm,
					"created_at": createdAt, "updated_at": updatedAt,
				}
				if outID != "" {
					item["output_url"] = fmt.Sprintf("/api/v1/assets/%s/download?inline=1", outID)
				}
				items = append(items, item)
			}
		}
		common.OK(w, common.PageData{Items: items, Total: total, Page: page, PageSize: pageSize})
	}
}

func handleTaskDetail(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.DB == nil || d.DB.Pool == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		claims, _ := security.ClaimsFromContext(r.Context())
		taskID := chi.URLParam(r, "id")
		var mod, sub, eng, remoteID, title, st, stage, errMsg, outID string
		var prog, segIdx, segTotal int
		var wm bool
		var paramsRaw, resRaw []byte
		var createdAt, updatedAt time.Time
		err := d.DB.Pool.QueryRow(r.Context(), `
			SELECT module, sub_mode, engine, remote_task_id, title, status, progress, seg_idx, seg_total,
			       stage, error_message, params_snapshot, result_payload, COALESCE(output_asset_id,''),
			       watermark_confirmed, created_at, updated_at
			FROM generation_tasks WHERE id=$1 AND workspace_id=$2
		`, taskID, claims.WorkspaceID).Scan(
			&mod, &sub, &eng, &remoteID, &title, &st, &prog, &segIdx, &segTotal,
			&stage, &errMsg, &paramsRaw, &resRaw, &outID, &wm, &createdAt, &updatedAt,
		)
		if errors.Is(err, errNoRows) {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "任务不存在")
			return
		}
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询任务详情失败")
			return
		}
		params, result := map[string]any{}, map[string]any{}
		_ = json.Unmarshal(paramsRaw, &params)
		_ = json.Unmarshal(resRaw, &result)

		segments := make([]map[string]any, 0)
		sRows, err := d.DB.Pool.Query(r.Context(), `
			SELECT id, seg_index, status, start_sec, end_sec, prompt, COALESCE(output_asset_id,''), error_message
			FROM task_segments WHERE task_id=$1 ORDER BY seg_index ASC
		`, taskID)
		if err == nil {
			defer sRows.Close()
			for sRows.Next() {
				var sid, sst, sprm, sout, serr string
				var sidx int
				var startS, endS float64
				if sRows.Scan(&sid, &sidx, &sst, &startS, &endS, &sprm, &sout, &serr) == nil {
					segments = append(segments, map[string]any{
						"id": sid, "index": sidx, "status": sst, "start_sec": startS, "end_sec": endS,
						"prompt": sprm, "output_asset_id": sout, "error_message": serr,
					})
				}
			}
		}
		resp := map[string]any{
			"id": taskID, "task_id": taskID, "module": mod, "sub_mode": sub, "engine": eng,
			"remote_task_id": remoteID, "title": title, "status": st, "progress": prog,
			"seg_idx": segIdx, "seg_total": segTotal, "stage": stage, "error_message": errMsg,
			"params_snapshot": sanitizeSnapshot(params), "result_payload": sanitizeResultPayload(result, outID),
			"output_asset_id": outID, "watermark_confirmed": wm, "segments": segments,
			"created_at": createdAt, "updated_at": updatedAt,
		}
		if outID != "" {
			resp["output_url"] = fmt.Sprintf("/api/v1/assets/%s/download?inline=1", outID)
		}
		common.OK(w, resp)
	}
}

func handleTaskCancel(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, _ := security.ClaimsFromContext(r.Context())
		taskID := chi.URLParam(r, "id")
		if err := d.Queue.Cancel(r.Context(), claims.WorkspaceID, taskID); err != nil {
			if errors.Is(err, queue.ErrTaskNotFoundOrForbidden) {
				common.Error(w, http.StatusForbidden, common.CodeForbidden, err.Error())
				return
			}
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		common.OK(w, map[string]any{"task_id": taskID, "status": queue.StatusCancelled})
	}
}

func handleTaskDelete(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.DB == nil || d.DB.Pool == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		claims, _ := security.ClaimsFromContext(r.Context())
		taskID := strings.TrimSpace(chi.URLParam(r, "id"))
		if taskID == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "任务 ID 不能为空")
			return
		}
		var status, outAssetID string
		err := d.DB.Pool.QueryRow(r.Context(), `
			SELECT status, COALESCE(output_asset_id,'')
			FROM generation_tasks WHERE id=$1 AND workspace_id=$2
		`, taskID, claims.WorkspaceID).Scan(&status, &outAssetID)
		if errors.Is(err, errNoRows) {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "任务不存在或无权删除")
			return
		}
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询任务信息失败")
			return
		}
		if status == queue.StatusQueued || status == queue.StatusRunning || status == queue.StatusSegmented {
			if d.Queue != nil {
				_ = d.Queue.Cancel(r.Context(), claims.WorkspaceID, taskID)
			}
		}
		_, _ = d.DB.Pool.Exec(r.Context(), `DELETE FROM task_segments WHERE task_id=$1`, taskID)
		tag, err := d.DB.Pool.Exec(r.Context(), `DELETE FROM generation_tasks WHERE id=$1 AND workspace_id=$2`, taskID, claims.WorkspaceID)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "删除任务记录失败")
			return
		}
		if tag.RowsAffected() == 0 {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "任务不存在或已被删除")
			return
		}

		delAsset := r.URL.Query().Get("delete_asset") == "1" || strings.EqualFold(r.URL.Query().Get("delete_asset"), "true")
		assetDeleted := false
		assetKeptReason := ""
		if delAsset && outAssetID != "" {
			refs := checkAssetReferences(r.Context(), d, outAssetID)
			if len(refs) > 0 {
				assetKeptReason = "referenced"
			} else {
				var relPath, thumbPath string
				var fileSize int64
				qErr := d.DB.Pool.QueryRow(r.Context(), `
					SELECT storage_path, thumbnail_path, file_size FROM media_assets
					WHERE id=$1 AND workspace_id=$2 AND deleted_at IS NULL
				`, outAssetID, claims.WorkspaceID).Scan(&relPath, &thumbPath, &fileSize)
				if qErr == nil {
					if _, uErr := d.DB.Pool.Exec(r.Context(), `UPDATE media_assets SET deleted_at=NOW(), updated_at=NOW() WHERE id=$1 AND workspace_id=$2`, outAssetID, claims.WorkspaceID); uErr == nil {
						_, _ = d.DB.Pool.Exec(r.Context(), `UPDATE workspaces SET storage_used_bytes=GREATEST(storage_used_bytes-$2, 0), updated_at=NOW() WHERE id=$1`, claims.WorkspaceID, fileSize)
						if d.Storage != nil {
							if absPath, sErr := d.Storage.SafePath(relPath); sErr == nil {
								_ = os.Remove(absPath)
							}
							if thumbPath != "" {
								if absThumb, sErr := d.Storage.SafePath(thumbPath); sErr == nil {
									_ = os.Remove(absThumb)
								}
							}
						}
						assetDeleted = true
					}
				}
			}
		}
		resp := map[string]any{"deleted": true, "id": taskID, "asset_deleted": assetDeleted}
		if assetKeptReason != "" {
			resp["asset_kept_reason"] = assetKeptReason
		}
		common.OK(w, resp)
	}
}

func handleTaskRetry(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.DB == nil || d.DB.Pool == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		claims, _ := security.ClaimsFromContext(r.Context())
		taskID := chi.URLParam(r, "id")
		var mod, sub, eng, title, status string
		var paramsRaw, resRaw []byte
		err := d.DB.Pool.QueryRow(r.Context(), `
			SELECT module, sub_mode, engine, title, status, params_snapshot, result_payload
			FROM generation_tasks WHERE id=$1 AND workspace_id=$2
		`, taskID, claims.WorkspaceID).Scan(&mod, &sub, &eng, &title, &status, &paramsRaw, &resRaw)
		if errors.Is(err, errNoRows) {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "任务不存在")
			return
		}
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询任务信息失败")
			return
		}
		if status != queue.StatusFailed && status != queue.StatusCancelled {
			common.Error(w, http.StatusConflict, common.CodeConflict, "仅失败或已取消的任务支持断点重试")
			return
		}
		params, result := map[string]any{}, map[string]any{}
		_ = json.Unmarshal(paramsRaw, &params)
		_ = json.Unmarshal(resRaw, &result)

		_, _ = d.DB.Pool.Exec(r.Context(), `UPDATE task_segments SET status='queued', error_message='', updated_at=NOW() WHERE task_id=$1 AND status='failed'`, taskID)
		_ = d.Queue.UpdateProgress(r.Context(), claims.WorkspaceID, taskID, queue.StatusQueued, 0, 0, 0, "已重置为排队待重试", "", "", nil)

		dispatched, dispatchErr := d.Queue.DispatchRetry(&queue.Task{
			ID:             taskID,
			WorkspaceID:    claims.WorkspaceID,
			UserID:         claims.UserID,
			Module:         mod,
			SubMode:        sub,
			Engine:         eng,
			Title:          title,
			Status:         queue.StatusQueued,
			ParamsSnapshot: params,
			ResultPayload:  result,
		})
		if dispatchErr != nil {
			_ = d.Queue.UpdateProgress(r.Context(), claims.WorkspaceID, taskID, queue.StatusFailed, 0, 0, 0, "断点重试启动失败", dispatchErr.Error(), "", nil)
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "断点重试启动失败: "+dispatchErr.Error())
			return
		}
		if !dispatched {
			msg := "该模块任务暂不支持原地断点重试，请点击「复用参数」重新提交"
			_ = d.Queue.UpdateProgress(r.Context(), claims.WorkspaceID, taskID, queue.StatusFailed, 0, 0, 0, "暂不支持原地重试", msg, "", nil)
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, msg)
			return
		}
		common.OK(w, map[string]any{"task_id": taskID, "status": queue.StatusQueued, "retried": true, "dispatched": true})
	}
}

func handleTaskReview(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.DB == nil || d.DB.Pool == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		claims, _ := security.ClaimsFromContext(r.Context())
		taskID := chi.URLParam(r, "id")
		var req struct {
			Approved      bool   `json:"approved"`
			WatermarkFree bool   `json:"watermark_free"`
			Note          string `json:"note"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		var outID string
		err := d.DB.Pool.QueryRow(r.Context(), `SELECT COALESCE(output_asset_id,'') FROM generation_tasks WHERE id=$1 AND workspace_id=$2`, taskID, claims.WorkspaceID).Scan(&outID)
		if errors.Is(err, errNoRows) {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "任务不存在")
			return
		}
		nextStatus := queue.StatusCompleted
		stage := "人工验收通过"
		if !req.Approved {
			nextStatus = queue.StatusFailed
			stage = "人工验收未通过"
		}
		_, _ = d.DB.Pool.Exec(r.Context(), `UPDATE generation_tasks SET watermark_confirmed=$2, updated_at=NOW() WHERE id=$1`, taskID, req.WatermarkFree)
		_ = d.Queue.UpdateProgress(r.Context(), claims.WorkspaceID, taskID, nextStatus, 100, 0, 0, stage, req.Note, outID, map[string]any{
			"review_approved": req.Approved, "watermark_free": req.WatermarkFree, "review_note": req.Note,
		})
		common.OK(w, map[string]any{"task_id": taskID, "status": nextStatus, "watermark_confirmed": req.WatermarkFree})
	}
}

func handleTaskReuse(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.DB == nil || d.DB.Pool == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		claims, _ := security.ClaimsFromContext(r.Context())
		taskID := chi.URLParam(r, "id")
		var mod, sub string
		var raw []byte
		err := d.DB.Pool.QueryRow(r.Context(), `SELECT module, sub_mode, params_snapshot FROM generation_tasks WHERE id=$1 AND workspace_id=$2`, taskID, claims.WorkspaceID).Scan(&mod, &sub, &raw)
		if errors.Is(err, errNoRows) {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "任务不存在")
			return
		}
		params := map[string]any{}
		_ = json.Unmarshal(raw, &params)
		clean := sanitizeSnapshot(params)
		resp := map[string]any{
			"task_id": taskID, "module": mod, "sub_mode": sub, "params_snapshot": clean,
		}
		for k, v := range clean {
			if _, exists := resp[k]; !exists {
				resp[k] = v
			}
		}
		common.OK(w, resp)
	}
}

func sanitizeSnapshot(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		low := strings.ToLower(k)
		if low == "abs_path" || low == "abspath" {
			continue
		}
		if strings.Contains(low, "key") || strings.Contains(low, "secret") || strings.Contains(low, "token") || strings.Contains(low, "password") {
			out[k] = "****"
			continue
		}
		if m, ok := v.(map[string]any); ok {
			out[k] = sanitizeSnapshot(m)
		} else {
			out[k] = v
		}
	}
	return out
}

// sanitizeResultPayload 递归清除历史库中可能残留的宿主机物理路径 abs_path 字段，并将已过期的 /media/s/ 签名直链重写为永久鉴权下载接口。
func sanitizeResultPayload(in map[string]any, outputAssetID string) map[string]any {
	if len(in) == 0 {
		return map[string]any{}
	}
	cleaned, ok := stripAbsPathAny(in).(map[string]any)
	if !ok {
		return map[string]any{}
	}
	assetID := strings.TrimSpace(outputAssetID)
	if assetID == "" {
		if v, exists := cleaned["output_asset_id"].(string); exists && strings.TrimSpace(v) != "" {
			assetID = strings.TrimSpace(v)
		} else if v, exists := cleaned["asset_id"].(string); exists && strings.TrimSpace(v) != "" {
			assetID = strings.TrimSpace(v)
		}
	}
	if assetID != "" {
		permURL := fmt.Sprintf("/api/v1/assets/%s/download?inline=1", assetID)
		for _, k := range []string{"video_url", "output_url", "media_url", "image_url", "url"} {
			if raw, exists := cleaned[k].(string); exists && strings.Contains(raw, "/media/s/") {
				cleaned[k] = permURL
			}
		}
	}
	if audID, exists := cleaned["audio_asset_id"].(string); exists && strings.TrimSpace(audID) != "" {
		if raw, ok := cleaned["audio_url"].(string); ok && strings.Contains(raw, "/media/s/") {
			cleaned["audio_url"] = fmt.Sprintf("/api/v1/assets/%s/download?inline=1", strings.TrimSpace(audID))
		}
	}
	return cleaned
}

func stripAbsPathAny(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			if k == "abs_path" || k == "AbsPath" {
				continue
			}
			out[k] = stripAbsPathAny(val)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = stripAbsPathAny(item)
		}
		return out
	default:
		return v
	}
}
