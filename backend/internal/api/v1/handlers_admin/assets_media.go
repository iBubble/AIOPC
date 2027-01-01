package handlers_admin

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

func resHandleListMediaAssets(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		page, size := resParsePagination(r)
		if !resHasDB(d) {
			common.OK(w, common.PageData{Items: []map[string]any{}, Total: 0, Page: page, PageSize: size})
			return
		}
		assetType := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("asset_type")))
		if assetType == "" {
			assetType = strings.ToLower(strings.TrimSpace(r.URL.Query().Get("category")))
		}
		sourceTag := strings.TrimSpace(r.URL.Query().Get("source_tag"))
		if sourceTag == "" {
			sourceTag = strings.TrimSpace(r.URL.Query().Get("source"))
		}
		wsID := strings.TrimSpace(r.URL.Query().Get("workspace_id"))
		libScope := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("library_scope")))
		moduleFilter := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("module")))
		q := strings.TrimSpace(r.URL.Query().Get("q"))
		likeQ := ""
		if q != "" {
			likeQ = "%" + q + "%"
		}

		extraConds := ""
		if libScope == "material" {
			extraConds += " AND " + resMaterialScopeExpr
		} else if libScope == "output" {
			extraConds += " AND NOT " + resMaterialScopeExpr
		}

		var total int64
		var rows pgx.Rows
		var err error

		// 快路径：无模块与关键词筛选时，单表先分页取当页 N 条再做小集合关联，避免全表扫与 TOAST 解压
		if moduleFilter == "" && likeQ == "" {
			baseWhere := `
				ma.deleted_at IS NULL
				AND ($1='' OR ma.asset_type=$1)
				AND ($2='' OR ma.source_tag=$2)
				AND ($3='' OR ma.workspace_id=$3)
			` + extraConds
			if err := d.DB.Pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM media_assets ma WHERE `+baseWhere,
				assetType, sourceTag, wsID).Scan(&total); err != nil {
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, "统计全站媒体素材总数失败")
				return
			}
			fastSQL := `
				WITH paged AS (
					SELECT ma.id, ma.workspace_id, ma.user_id, ma.asset_type, ma.source_tag, ma.filename,
					       ma.mime_type, ma.file_size, ma.thumbnail_path, ma.width, ma.height, ma.duration_sec,
					       ma.project_id, ma.category_slot, ma.created_at,
					       CASE WHEN ma.source_tag IN ('clip_output','white_model') THEN '' ELSE COALESCE(ma.meta->>'task_id','') END AS meta_task_id,
					       ` + resCompactMediaMetaSQL + ` AS compact_meta
					FROM media_assets ma
					WHERE ` + baseWhere + `
					ORDER BY ma.created_at DESC
					LIMIT $4 OFFSET $5
				),
				gt_by_out AS (
					SELECT output_asset_id, COUNT(*) AS ref_cnt, (ARRAY_AGG(id ORDER BY created_at DESC))[1] AS id
					FROM generation_tasks
					WHERE output_asset_id = ANY(SELECT id FROM paged)
					GROUP BY output_asset_id
				),
				ep_ref AS (
					SELECT master_asset_id, COUNT(*) AS ref_cnt
					FROM ecommerce_projects
					WHERE master_asset_id = ANY(SELECT id FROM paged)
					GROUP BY master_asset_id
				)
				SELECT ma.id, ma.workspace_id, ma.user_id, COALESCE(u.username,''),
				       ma.asset_type, ma.source_tag, ma.filename, ma.mime_type, ma.file_size,
				       ma.thumbnail_path, ma.width, ma.height, ma.duration_sec, ma.category_slot, ma.created_at,
				       ma.compact_meta,
				       COALESCE(gt.id,''), COALESCE(gt.module,''), COALESCE(gt.sub_mode,''), COALESCE(gt.engine,''), COALESCE(gt.title,''),
				       ` + resCompactTaskParamsSQL + `,
				       COALESCE(ep.product_name,''), COALESCE(ep.core_selling_points,''), COALESCE(ep.slots, '[]'::jsonb),
				       COALESCE(go.ref_cnt, 0) + COALESCE(er.ref_cnt, 0) AS ref_count,
				       gt.started_at, gt.finished_at, gt.active_started_at, COALESCE(gt.active_duration_ms, 0), COALESCE(gt.status, '')
				FROM paged ma
				LEFT JOIN users u ON u.id = ma.user_id
				LEFT JOIN gt_by_out go ON go.output_asset_id = ma.id
				LEFT JOIN ep_ref er ON er.master_asset_id = ma.id
				LEFT JOIN generation_tasks gt ON gt.id = COALESCE(go.id, NULLIF(ma.project_id,''), NULLIF(ma.meta_task_id,''))
				LEFT JOIN ecommerce_projects ep ON ma.source_tag='ecommerce' AND ma.project_id <> '' AND ep.id = ma.project_id
				ORDER BY ma.created_at DESC
			`
			rows, err = d.DB.Pool.Query(r.Context(), fastSQL, assetType, sourceTag, wsID, size, (page-1)*size)
		} else {
			if modCond := resBuildModuleFilterSQL(moduleFilter); modCond != "" {
				extraConds += " AND " + modCond
			}
			searchCTE := `
				WITH gt_by_out AS (
					SELECT output_asset_id, COUNT(*) AS ref_cnt, (ARRAY_AGG(id ORDER BY created_at DESC))[1] AS id
					FROM generation_tasks
					WHERE output_asset_id IS NOT NULL AND output_asset_id <> ''
					GROUP BY output_asset_id
				),
				ep_ref AS (
					SELECT master_asset_id, COUNT(*) AS ref_cnt
					FROM ecommerce_projects
					WHERE master_asset_id IS NOT NULL AND master_asset_id <> ''
					GROUP BY master_asset_id
				)
			`
			searchFrom := `
				FROM media_assets ma
				LEFT JOIN users u ON u.id = ma.user_id
				LEFT JOIN gt_by_out go ON go.output_asset_id = ma.id
				LEFT JOIN ep_ref er ON er.master_asset_id = ma.id
				LEFT JOIN generation_tasks gt ON gt.id = COALESCE(
					go.id,
					NULLIF(ma.project_id,''),
					CASE WHEN ma.source_tag NOT IN ('clip_output','white_model') THEN NULLIF(COALESCE(ma.meta->>'task_id',''),'') END
				)
				LEFT JOIN ecommerce_projects ep ON ma.source_tag='ecommerce' AND ma.project_id <> '' AND ep.id = ma.project_id
				WHERE ma.deleted_at IS NULL
				  AND ($1='' OR ma.asset_type=$1)
				  AND ($2='' OR ma.source_tag=$2)
				  AND ($3='' OR ma.workspace_id=$3)
				  AND ($4='' OR ma.filename ILIKE $4 OR ma.id ILIKE $4 OR COALESCE(u.username,'') ILIKE $4
				       OR COALESCE(gt.title,'') ILIKE $4
				       OR (ma.source_tag NOT IN ('clip_output','white_model') AND COALESCE(ma.meta->>'prompt','') ILIKE $4)
				       OR COALESCE(gt.params_snapshot->>'prompt','') ILIKE $4
				       OR COALESCE(gt.params_snapshot->>'text','') ILIKE $4
				       OR COALESCE(gt.params_snapshot->>'style','') ILIKE $4
				       OR COALESCE(ep.product_name,'') ILIKE $4)
			` + extraConds

			if err := d.DB.Pool.QueryRow(r.Context(), searchCTE+`SELECT COUNT(*) `+searchFrom,
				assetType, sourceTag, wsID, likeQ).Scan(&total); err != nil {
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, "统计全站媒体素材总数失败")
				return
			}
			searchListSQL := searchCTE + `
				SELECT ma.id, ma.workspace_id, ma.user_id, COALESCE(u.username,''),
				       ma.asset_type, ma.source_tag, ma.filename, ma.mime_type, ma.file_size,
				       ma.thumbnail_path, ma.width, ma.height, ma.duration_sec, ma.category_slot, ma.created_at,
				       ` + resCompactMediaMetaSQL + `,
				       COALESCE(gt.id,''), COALESCE(gt.module,''), COALESCE(gt.sub_mode,''), COALESCE(gt.engine,''), COALESCE(gt.title,''),
				       ` + resCompactTaskParamsSQL + `,
				       COALESCE(ep.product_name,''), COALESCE(ep.core_selling_points,''), COALESCE(ep.slots, '[]'::jsonb),
				       COALESCE(go.ref_cnt, 0) + COALESCE(er.ref_cnt, 0) AS ref_count,
				       gt.started_at, gt.finished_at, gt.active_started_at, COALESCE(gt.active_duration_ms, 0), COALESCE(gt.status, '')
			` + searchFrom + `
				ORDER BY ma.created_at DESC
				LIMIT $5 OFFSET $6
			`
			rows, err = d.DB.Pool.Query(r.Context(), searchListSQL, assetType, sourceTag, wsID, likeQ, size, (page-1)*size)
		}
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询全站媒体素材失败")
			return
		}
		defer rows.Close()

		now := time.Now()
		items := make([]map[string]any, 0)
		for rows.Next() {
			var id, wID, uID, uName, aType, sTag, fn, mime, thumbPath, catSlot string
			var fSize, refCount, taskActiveDurMs int64
			var width, height int
			var dur float64
			var createdAt time.Time
			var taskStartedAt, taskFinishedAt, taskActiveStartedAt *time.Time
			var metaRaw, paramsRaw, ecomSlotsRaw []byte
			var taskID, taskMod, taskSub, taskEngine, taskTitle, taskStatus, ecomProduct, ecomSelling string
			if rows.Scan(&id, &wID, &uID, &uName, &aType, &sTag, &fn, &mime, &fSize,
				&thumbPath, &width, &height, &dur, &catSlot, &createdAt, &metaRaw,
				&taskID, &taskMod, &taskSub, &taskEngine, &taskTitle, &paramsRaw,
				&ecomProduct, &ecomSelling, &ecomSlotsRaw, &refCount,
				&taskStartedAt, &taskFinishedAt, &taskActiveStartedAt, &taskActiveDurMs, &taskStatus) == nil {
				metaMap := resJSONOr(metaRaw, map[string]any{})
				paramsMap := resJSONOr(paramsRaw, map[string]any{})
				ecomSlots := resJSONOr(ecomSlotsRaw, []map[string]any{})
				modCode, modLabel, subLabel := resClassifyMediaModule(sTag, catSlot, taskMod, taskSub, metaMap)
				promptText, negPrompt := resExtractOutputPrompt(sTag, modCode, taskTitle, metaMap, paramsMap, ecomProduct, ecomSelling, ecomSlots)
				scope := "output"
				if resIsMaterialAsset(sTag, metaMap) {
					scope = "material"
				}
				thumbURL := ""
				if thumbPath != "" || aType == "image" || aType == "video" {
					thumbURL = fmt.Sprintf("/api/v1/assets/%s/download?thumb=1&inline=1", id)
				}
				genStart, genFinish, genDurMs := resResolveMediaTiming(metaMap, taskStatus, taskStartedAt, taskFinishedAt, taskActiveStartedAt, taskActiveDurMs, now)
				rowItem := map[string]any{
					"id": id, "workspace_id": wID, "user_id": uID, "username": uName,
					"asset_type": aType, "source_tag": sTag, "filename": fn, "mime_type": mime,
					"file_size": fSize, "width": width, "height": height, "duration_sec": dur,
					"url":           fmt.Sprintf("/api/v1/assets/%s/download?inline=1", id),
					"thumbnail_url": thumbURL, "ref_count": refCount, "created_at": createdAt,
					"library_scope": scope, "module": modCode, "module_label": modLabel,
					"sub_mode": taskSub, "sub_mode_label": subLabel, "engine": taskEngine,
					"task_id": taskID, "task_title": taskTitle,
					"prompt": promptText, "negative_prompt": negPrompt,
				}
				if genStart != nil {
					rowItem["started_at"] = genStart
				}
				if genFinish != nil {
					rowItem["finished_at"] = genFinish
				}
				if genDurMs != nil {
					rowItem["generation_duration_ms"] = *genDurMs
				}
				items = append(items, rowItem)
			}
		}
		common.OK(w, common.PageData{Items: items, Total: total, Page: page, PageSize: size})
	}
}

func resResolveMediaTiming(
	meta map[string]any, taskStatus string,
	taskStart, taskFinish, taskActiveStart *time.Time, taskActiveDurMs int64, now time.Time,
) (*time.Time, *time.Time, *int64) {
	parseMetaTS := func(keys ...string) *time.Time {
		for _, k := range keys {
			if s := resStr(meta[k]); s != "" {
				for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
					if t, err := time.Parse(layout, s); err == nil {
						return &t
					}
				}
			}
		}
		return nil
	}
	started := parseMetaTS("generation_started_at", "started_at")
	if started == nil {
		started = taskStart
	}
	finished := parseMetaTS("generation_finished_at", "finished_at")
	if finished == nil {
		finished = taskFinish
	}
	var durPtr *int64
	if raw, ok := meta["generation_duration_ms"]; ok && raw != nil {
		var parsed int64
		var valid bool
		switch x := raw.(type) {
		case float64:
			parsed, valid = int64(x), x >= 0
		case int64:
			parsed, valid = x, x >= 0
		case json.Number:
			if v, err := x.Int64(); err == nil && v >= 0 {
				parsed, valid = v, true
			}
		case string:
			if v, err := strconv.ParseInt(strings.TrimSpace(x), 10, 64); err == nil && v >= 0 {
				parsed, valid = v, true
			}
		}
		if valid {
			durPtr = &parsed
		}
	}
	if durPtr == nil && (taskStatus != "" || taskActiveDurMs > 0 || taskStart != nil) {
		dMs := queue.ComputeGenerationDurationMs(taskStatus, taskActiveDurMs, taskActiveStart, now)
		if dMs > 0 || taskStart != nil {
			durPtr = &dMs
		}
	}
	return started, finished, durPtr
}

func resCheckMediaReferences(ctx context.Context, d *common.Deps, assetID string) map[string]int64 {
	queries := map[string]string{
		"generation_tasks":    `SELECT COUNT(*) FROM generation_tasks WHERE output_asset_id=$1`,
		"ecommerce_projects":  `SELECT COUNT(*) FROM ecommerce_projects WHERE master_asset_id=$1`,
		"avatar_custom_roles": `SELECT COUNT(*) FROM avatar_custom_roles WHERE asset_id=$1`,
		"voice_profiles":      `SELECT COUNT(*) FROM voice_profiles WHERE sample_asset_id=$1`,
		"motion_templates":    `SELECT COUNT(*) FROM motion_templates WHERE source_video_asset_id=$1 OR output_asset_id=$1`,
		"character_catalog":   `SELECT COUNT(*) FROM character_catalog WHERE meta->>'asset_id'=$1 OR image_path LIKE '%/api/v1/assets/' || $1 || '/%'`,
	}
	refs := map[string]int64{}
	for name, sqlStr := range queries {
		var cnt int64
		if d.DB.Pool.QueryRow(ctx, sqlStr, assetID).Scan(&cnt) == nil && cnt > 0 {
			refs[name] = cnt
		}
	}
	return refs
}

func resHandleDeleteMediaAsset(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSpace(chi.URLParam(r, "id"))
		if id == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少媒体素材 ID")
			return
		}
		if !resRequireDB(w, d) {
			return
		}

		force := r.URL.Query().Get("force") == "1" || strings.EqualFold(r.URL.Query().Get("force"), "true")
		cascadeOutput := r.URL.Query().Get("cascade_output") == "1" || strings.EqualFold(r.URL.Query().Get("cascade_output"), "true")
		outcome, err := resDeleteMediaAssetCascade(r.Context(), d, id, force || cascadeOutput, cascadeOutput)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "删除媒体素材失败")
			return
		}
		if !outcome.Found {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "媒体素材不存在或已被删除")
			return
		}
		if outcome.Blocked {
			common.WriteJSON(w, http.StatusConflict, common.Envelope{
				Code:    common.CodeConflict,
				Data:    map[string]any{"asset_id": id, "references": outcome.BlockedRefs},
				Message: "该媒体素材正被生成任务或业务项目引用，如需强制清理请传入 force=1",
			})
			return
		}

		resRecordAudit(r.Context(), d, r, "assets.media.delete", "media_asset", id, "清理全站媒体素材: "+id, map[string]any{
			"workspace_id": outcome.WorkspaceID, "force": force || cascadeOutput, "cascade_output": cascadeOutput,
			"freed_bytes": outcome.FileSize, "cascade": outcome.Cascade,
		})
		common.OK(w, map[string]any{"deleted": true, "id": id, "freed_bytes": outcome.FileSize, "cascade": outcome.Cascade})
	}
}
