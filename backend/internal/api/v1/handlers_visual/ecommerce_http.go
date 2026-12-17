package handlers_visual

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/storage"
	"github.com/go-chi/chi/v5"
)

func handleListEcommerceProjects(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		page, size := common.ParsePagination(r)
		if !hasDB(d) {
			memEcomStore.RLock()
			list := make([]*ecommerceProjectView, 0)
			for _, p := range memEcomStore.items {
				if p.WorkspaceID == claims.WorkspaceID {
					list = append(list, p)
				}
			}
			memEcomStore.RUnlock()
			sort.Slice(list, func(i, j int) bool { return list[i].CreatedAt.After(list[j].CreatedAt) })
			common.OK(w, common.PageData{Items: list, Total: int64(len(list)), Page: page, PageSize: size})
			return
		}
		var total int64
		_ = d.DB.Pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM ecommerce_projects WHERE workspace_id=$1`, claims.WorkspaceID).Scan(&total)
		rows, err := d.DB.Pool.Query(r.Context(), `
			SELECT id, workspace_id, master_asset_id, product_name, platform_template, delivery_tier,
			       status, slots, created_at, updated_at
			FROM ecommerce_projects
			WHERE workspace_id=$1
			ORDER BY created_at DESC LIMIT $2 OFFSET $3
		`, claims.WorkspaceID, size, (page-1)*size)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		defer rows.Close()
		items := make([]ecommerceProjectView, 0)
		for rows.Next() {
			var p ecommerceProjectView
			var masterPtr *string
			var slotsRaw []byte
			if err := rows.Scan(&p.ID, &p.WorkspaceID, &masterPtr, &p.ProductName, &p.PlatformTemplate, &p.DeliveryTier, &p.Status, &slotsRaw, &p.CreatedAt, &p.UpdatedAt); err == nil {
				if masterPtr != nil {
					p.MasterAssetID = *masterPtr
				}
				_ = json.Unmarshal(slotsRaw, &p.Slots)
				p.CategoryProgress = summarizeCategoryProgress(p.Slots)
				items = append(items, p)
			}
		}
		common.OK(w, common.PageData{Items: items, Total: total, Page: page, PageSize: size})
	}
}

func handleGetEcommerceProject(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		proj, err := loadEcommerceProject(r.Context(), d, claims.WorkspaceID, chi.URLParam(r, "id"))
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "电商套图项目不存在")
			return
		}
		common.OK(w, proj)
	}
}

func handleRetryEcommerceFailed(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		proj, err := loadEcommerceProject(r.Context(), d, claims.WorkspaceID, chi.URLParam(r, "id"))
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "电商套图项目不存在")
			return
		}
		failedCount := 0
		for _, s := range proj.Slots {
			if s.Status == queue.StatusFailed {
				failedCount++
			}
		}
		if failedCount == 0 {
			common.OK(w, map[string]any{"project_id": proj.ID, "retried_count": 0, "message": "当前项目没有失败子项"})
			return
		}
		masterPart, _, err := loadAssetFilePart(r.Context(), d, claims.WorkspaceID, proj.MasterAssetID)
		if err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "加载商品母图失败: "+err.Error())
			return
		}
		task, err := createAsyncTask(r.Context(), d, &queue.Task{
			WorkspaceID: claims.WorkspaceID,
			UserID:      claims.UserID,
			Module:      "ecommerce",
			SubMode:     "retry_failed",
			Engine:      "srvor_local",
			Title:       fmt.Sprintf("电商套图重绘失败项 · %s (%d张)", proj.ProductName, failedCount),
			SegTotal:    failedCount,
			Stage:       "正在重试失败子图",
		})
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		launchEcommerceSlots(d, claims.WorkspaceID, claims.UserID, task.ID, proj, masterPart, true)
		common.OK(w, map[string]any{"project_id": proj.ID, "task_id": task.ID, "retried_count": failedCount})
	}
}

func handleDownloadEcommerceZIP(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		proj, err := loadEcommerceProject(r.Context(), d, claims.WorkspaceID, chi.URLParam(r, "id"))
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "电商套图项目不存在")
			return
		}
		entries := make([]storage.ZipEntry, 0, len(proj.Slots)+1)
		if proj.MasterAssetID != "" {
			if abs, fname, _, err := resolveAssetRecord(r.Context(), d, claims.WorkspaceID, proj.MasterAssetID); err == nil {
				entries = append(entries, storage.ZipEntry{Category: "00_商品母图", Name: fname, AbsPath: abs})
			}
		}
		for _, slot := range proj.Slots {
			if slot.Status != queue.StatusCompleted || slot.AssetID == "" {
				continue
			}
			if abs, fname, _, err := resolveAssetRecord(r.Context(), d, claims.WorkspaceID, slot.AssetID); err == nil {
				entries = append(entries, storage.ZipEntry{
					Category: slot.DirName,
					Name:     fmt.Sprintf("%02d_%s_%s", slot.Index, slot.Title, fname),
					AbsPath:  abs,
				})
			}
		}
		if len(entries) == 0 {
			common.Error(w, http.StatusConflict, common.CodeConflict, "当前项目暂无可打包下载的已完成图片")
			return
		}
		zipName := fmt.Sprintf("ecommerce_%s_%s.zip", proj.ProductName, proj.ID)
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename*=UTF-8''%s", url.PathEscape(zipName)))
		_ = d.Storage.StreamCategoryZIP(w, entries)
	}
}

func handleDeleteEcommerceProject(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		id := strings.TrimSpace(chi.URLParam(r, "id"))
		if id == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "项目 ID 不能为空")
			return
		}
		if !hasDB(d) {
			memEcomStore.Lock()
			proj, exists := memEcomStore.items[id]
			if !exists || proj.WorkspaceID != claims.WorkspaceID {
				memEcomStore.Unlock()
				common.Error(w, http.StatusNotFound, common.CodeNotFound, "电商套图项目不存在或无权删除")
				return
			}
			delete(memEcomStore.items, id)
			memEcomStore.Unlock()
			common.OK(w, map[string]any{"deleted": true, "id": id})
			return
		}
		tag, err := d.DB.Pool.Exec(r.Context(), `DELETE FROM ecommerce_projects WHERE id=$1 AND workspace_id=$2`, id, claims.WorkspaceID)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "删除电商套图项目失败")
			return
		}
		if tag.RowsAffected() == 0 {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "电商套图项目不存在或无权删除")
			return
		}
		common.OK(w, map[string]any{"deleted": true, "id": id})
	}
}
