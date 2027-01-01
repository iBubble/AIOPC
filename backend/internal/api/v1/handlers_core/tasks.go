package handlers_core

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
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
			       watermark_confirmed, started_at, finished_at, active_started_at, COALESCE(active_duration_ms, 0),
			       created_at, updated_at
			FROM generation_tasks WHERE %s ORDER BY created_at DESC LIMIT $%d OFFSET $%d
		`, cond, idx, idx+1), args...)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询任务列表失败")
			return
		}
		defer rows.Close()

		now := time.Now()
		items := make([]map[string]any, 0)
		for rows.Next() {
			var id, mod, sub, eng, title, st, stage, errMsg, outID string
			var prog, segIdx, segTotal int
			var wm bool
			var paramsRaw, resRaw []byte
			var startedAt, finishedAt, activeStartedAt *time.Time
			var activeDurMs int64
			var createdAt, updatedAt time.Time
			if rows.Scan(&id, &mod, &sub, &eng, &title, &st, &prog, &segIdx, &segTotal, &stage, &errMsg, &paramsRaw, &resRaw, &outID, &wm, &startedAt, &finishedAt, &activeStartedAt, &activeDurMs, &createdAt, &updatedAt) == nil {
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
					"started_at": startedAt, "finished_at": finishedAt,
					"active_started_at": activeStartedAt, "active_duration_ms": activeDurMs,
					"generation_duration_ms": queue.ComputeGenerationDurationMs(st, activeDurMs, activeStartedAt, now),
					"created_at": createdAt, "updated_at": updatedAt,
				}
				if outID != "" {
					item["output_url"] = fmt.Sprintf("/api/v1/assets/%s/download?inline=1", outID)
				}
				items = append(items, item)
			}
		}
		attachCheckpointsBatch(r.Context(), d, items)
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
		var startedAt, finishedAt, activeStartedAt *time.Time
		var activeDurMs int64
		var createdAt, updatedAt time.Time
		err := d.DB.Pool.QueryRow(r.Context(), `
			SELECT module, sub_mode, engine, remote_task_id, title, status, progress, seg_idx, seg_total,
			       stage, error_message, params_snapshot, result_payload, COALESCE(output_asset_id,''),
			       watermark_confirmed, started_at, finished_at, active_started_at, COALESCE(active_duration_ms, 0),
			       created_at, updated_at
			FROM generation_tasks WHERE id=$1 AND workspace_id=$2
		`, taskID, claims.WorkspaceID).Scan(
			&mod, &sub, &eng, &remoteID, &title, &st, &prog, &segIdx, &segTotal,
			&stage, &errMsg, &paramsRaw, &resRaw, &outID, &wm,
			&startedAt, &finishedAt, &activeStartedAt, &activeDurMs, &createdAt, &updatedAt,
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
			"checkpoint": buildCheckpointSummary(
				mod, sub, st, prog, segIdx, segTotal, outID, result, segments,
				d != nil && d.Queue != nil && d.Queue.HasRetryHandler(mod),
			),
			"started_at":             startedAt,
			"finished_at":            finishedAt,
			"active_started_at":      activeStartedAt,
			"active_duration_ms":     activeDurMs,
			"generation_duration_ms": queue.ComputeGenerationDurationMs(st, activeDurMs, activeStartedAt, time.Now()),
			"created_at":             createdAt, "updated_at": updatedAt,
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
		taskID := strings.TrimSpace(chi.URLParam(r, "id"))
		if taskID == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "任务 ID 不能为空")
			return
		}
		assetID := strings.TrimSpace(r.URL.Query().Get("asset_id"))
		assetIndexRaw := strings.TrimSpace(r.URL.Query().Get("asset_index"))
		assetIndex := -1
		if assetIndexRaw != "" {
			parsed, err := strconv.Atoi(assetIndexRaw)
			if err != nil || parsed < 0 {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "asset_index 必须为非负整数")
				return
			}
			assetIndex = parsed
		}
		if d.DB == nil || d.DB.Pool == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		delAsset := r.URL.Query().Get("delete_asset") == "1" || strings.EqualFold(r.URL.Query().Get("delete_asset"), "true")
		if assetID != "" || assetIndexRaw != "" {
			handleTaskOutputAssetDelete(d, w, r, taskID, assetID, assetIndex, delAsset)
			return
		}

		claims, _ := security.ClaimsFromContext(r.Context())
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

		assetDeleted, assetKeptReason := false, ""
		if delAsset && outAssetID != "" {
			assetDeleted, assetKeptReason = deleteSingleWorkspaceAsset(r.Context(), d, claims.WorkspaceID, outAssetID)
		}
		resp := map[string]any{"deleted": true, "task_deleted": true, "id": taskID, "asset_deleted": assetDeleted}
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
		retryMode, modeErr := parseRetryMode(r)
		if modeErr != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, modeErr.Error())
			return
		}
		claims, _ := security.ClaimsFromContext(r.Context())
		taskID := chi.URLParam(r, "id")
		var mod, sub, eng, title, status, outID string
		var prog, segIdx, segTotal int
		var paramsRaw, resRaw []byte
		err := d.DB.Pool.QueryRow(r.Context(), `
			SELECT module, sub_mode, engine, title, status,
			       COALESCE(progress,0), COALESCE(seg_idx,0), COALESCE(seg_total,0),
			       COALESCE(output_asset_id,''), params_snapshot, result_payload
			FROM generation_tasks WHERE id=$1 AND workspace_id=$2
		`, taskID, claims.WorkspaceID).Scan(&mod, &sub, &eng, &title, &status, &prog, &segIdx, &segTotal, &outID, &paramsRaw, &resRaw)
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
		if d.Queue == nil || !d.Queue.HasRetryHandler(mod) {
			msg := "该模块任务暂不支持原地断点重试，请点击「复用参数」重新提交"
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, msg)
			return
		}
		params, result := map[string]any{}, map[string]any{}
		_ = json.Unmarshal(paramsRaw, &params)
		_ = json.Unmarshal(resRaw, &result)
		if params == nil {
			params = map[string]any{}
		}
		params["_retry_mode"] = retryMode

		pricingKey, retryQty := extractBillingSpec(params, mod)
		retryRefID := fmt.Sprintf("%s:%s:%d", taskID, retryMode, time.Now().UnixNano())
		var retryCharged int64
		if d.Points != nil {
			var cErr error
			retryCharged, _, cErr = d.Points.ChargeForTaskWithQty(r.Context(), claims.UserID, claims.WorkspaceID, pricingKey, retryRefID, title, retryQty)
			if cErr != nil {
				common.WriteTaskCreateError(w, cErr)
				return
			}
			params["_billing"] = map[string]any{
				"pricing_key":   pricingKey,
				"quantity":      retryQty,
				"charge_ref_id": retryRefID,
			}
		}
		if bRaw, mErr := json.Marshal(params); mErr == nil {
			_, _ = d.DB.Pool.Exec(r.Context(), `UPDATE generation_tasks SET params_snapshot=$2::jsonb, updated_at=NOW() WHERE id=$1`, taskID, string(bRaw))
		}

		queueStage := "正在从断点继续生成"
		nextProg, nextSegIdx, nextSegTotal, nextOutID := prog, segIdx, segTotal, outID
		if retryMode == queue.RetryModeRestart {
			queueStage = "已重置为排队重新生成"
			nextProg, nextSegIdx, nextSegTotal, nextOutID = 0, 0, 0, ""
			result = map[string]any{}
			if mod == "replica" && sub == "original_replace" {
				_, _ = d.DB.Pool.Exec(r.Context(), `
					UPDATE task_segments SET status='queued', output_asset_id=NULL, error_message='', updated_at=NOW()
					WHERE task_id=$1
				`, taskID)
			} else {
				_, _ = d.DB.Pool.Exec(r.Context(), `DELETE FROM task_segments WHERE task_id=$1`, taskID)
			}
			_, _ = d.DB.Pool.Exec(r.Context(), `
				UPDATE generation_tasks
				SET output_asset_id=NULL, result_payload='{}'::jsonb,
				    started_at=NULL, finished_at=NULL, active_started_at=NULL, active_duration_ms=0,
				    updated_at=NOW()
				WHERE id=$1 AND workspace_id=$2
			`, taskID, claims.WorkspaceID)
		} else {
			for _, k := range []string{"auto_resume_pending", "interrupted", "interrupted_reason", "recoverable_fault", "auto_resume_stage"} {
				delete(result, k)
			}
			_, _ = d.DB.Pool.Exec(r.Context(), `UPDATE task_segments SET status='queued', error_message='', updated_at=NOW() WHERE task_id=$1 AND status='failed'`, taskID)
			_, _ = d.DB.Pool.Exec(r.Context(), `
				UPDATE generation_tasks
				SET result_payload = COALESCE(result_payload,'{}'::jsonb)
				    - 'auto_resume_pending' - 'interrupted' - 'interrupted_reason' - 'recoverable_fault' - 'auto_resume_stage',
				    updated_at=NOW()
				WHERE id=$1 AND workspace_id=$2
			`, taskID, claims.WorkspaceID)
		}
		_ = d.Queue.UpdateProgress(r.Context(), claims.WorkspaceID, taskID, queue.StatusQueued, nextProg, nextSegIdx, nextSegTotal, queueStage, "", nextOutID, nil)

		dispatched, dispatchErr := d.Queue.DispatchRetry(&queue.Task{
			ID:             taskID,
			WorkspaceID:    claims.WorkspaceID,
			UserID:         claims.UserID,
			Module:         mod,
			SubMode:        sub,
			Engine:         eng,
			Title:          title,
			Status:         queue.StatusQueued,
			Progress:       nextProg,
			SegIdx:         nextSegIdx,
			SegTotal:       nextSegTotal,
			OutputAssetID:  nextOutID,
			RetryMode:      retryMode,
			ParamsSnapshot: params,
			ResultPayload:  result,
		})
		if dispatchErr != nil {
			if retryCharged > 0 && d.Points != nil {
				_, _ = d.Points.RefundForTask(r.Context(), claims.UserID, claims.WorkspaceID, retryRefID, "断点重试启动失败自动退还积分")
			}
			_ = d.Queue.UpdateProgress(r.Context(), claims.WorkspaceID, taskID, queue.StatusFailed, nextProg, nextSegIdx, nextSegTotal, "断点重试启动失败", dispatchErr.Error(), nextOutID, nil)
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "断点重试启动失败: "+dispatchErr.Error())
			return
		}
		if !dispatched {
			if retryCharged > 0 && d.Points != nil {
				_, _ = d.Points.RefundForTask(r.Context(), claims.UserID, claims.WorkspaceID, retryRefID, "该模块暂不支持原地重试自动退还积分")
			}
			msg := "该模块任务暂不支持原地断点重试，请点击「复用参数」重新提交"
			_ = d.Queue.UpdateProgress(r.Context(), claims.WorkspaceID, taskID, queue.StatusFailed, nextProg, nextSegIdx, nextSegTotal, "暂不支持原地重试", msg, nextOutID, nil)
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, msg)
			return
		}
		common.OK(w, map[string]any{"task_id": taskID, "status": queue.StatusQueued, "mode": retryMode, "retried": true, "dispatched": true})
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

// sanitizeResultPayload 委托公共净化器递归清除宿主机物理路径并重写已过期/临时 /media/s/ 签名直链。
func sanitizeResultPayload(in map[string]any, outputAssetID string) map[string]any {
	return common.SanitizeResultPayload(in, outputAssetID)
}

func extractBillingSpec(params map[string]any, fallbackMod string) (string, int) {
	key := strings.TrimSpace(fallbackMod)
	qty := 1
	if params != nil {
		if b, ok := params["_billing"].(map[string]any); ok {
			if pk, ok := b["pricing_key"].(string); ok && strings.TrimSpace(pk) != "" {
				key = strings.TrimSpace(pk)
			}
			switch q := b["quantity"].(type) {
			case float64:
				if int(q) > 0 {
					qty = int(q)
				}
			case int:
				if q > 0 {
					qty = q
				}
			}
		}
	}
	return key, qty
}
