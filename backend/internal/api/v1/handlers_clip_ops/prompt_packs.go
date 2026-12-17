package handlers_clip_ops

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/go-chi/chi/v5"
)

type directorPackRecord struct {
	ID           string           `json:"id"`
	Name         string           `json:"name"`
	Description  string           `json:"description"`
	WorkflowID   string           `json:"workflow_id"`
	CommonParams map[string]any   `json:"common_params"`
	Segments     []map[string]any `json:"segments"`
	AssetRefs    []map[string]any `json:"asset_refs"`
	IsPublic     bool             `json:"is_public"`
	Deletable    bool             `json:"deletable"`
	CreatedAt    time.Time        `json:"created_at"`
	UpdatedAt    time.Time        `json:"updated_at"`
}

func loadDiskPublicDirectorPacks(d *common.Deps) []directorPackRecord {
	p := resolveAssetFilePath(d, "catalog", "director_packs.json")
	raw, err := os.ReadFile(p)
	if err != nil || len(raw) == 0 {
		return nil
	}
	var wrap struct {
		Items []directorPackRecord `json:"items"`
		Packs []directorPackRecord `json:"packs"`
	}
	var list []directorPackRecord
	if json.Unmarshal(raw, &wrap) == nil {
		if len(wrap.Items) > 0 {
			list = wrap.Items
		} else if len(wrap.Packs) > 0 {
			list = wrap.Packs
		}
	}
	if len(list) == 0 {
		_ = json.Unmarshal(raw, &list)
	}
	for i := range list {
		list[i].IsPublic = true
		list[i].Deletable = false
		if list[i].CommonParams == nil {
			list[i].CommonParams = map[string]any{}
		}
		if list[i].Segments == nil {
			list[i].Segments = []map[string]any{}
		}
		if list[i].AssetRefs == nil {
			list[i].AssetRefs = []map[string]any{}
		}
	}
	return list
}

func handleListPromptPacks(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		page, size := common.ParsePagination(r)
		offset := (page - 1) * size
		q := strings.TrimSpace(r.URL.Query().Get("q"))

		where := `WHERE (workspace_id IS NULL OR workspace_id=$1)`
		args := []any{claims.WorkspaceID}
		if q != "" {
			args = append(args, "%"+q+"%")
			where += ` AND (name ILIKE $2 OR description ILIKE $2 OR segments::text ILIKE $2)`
		}
		var total int64
		_ = d.DB.Pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM director_packs `+where, args...).Scan(&total)

		listArgs := append(args, size, offset)
		rows, err := d.DB.Pool.Query(r.Context(), `
			SELECT id, COALESCE(workspace_id,''), name, description, workflow_id, common_params, segments, asset_refs, created_at, updated_at
			FROM director_packs `+where+` ORDER BY (workspace_id IS NULL) ASC, updated_at DESC LIMIT $`+strFromAny(len(args)+1)+` OFFSET $`+strFromAny(len(args)+2), listArgs...)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询导演包列表失败")
			return
		}
		defer rows.Close()

		items := make([]directorPackRecord, 0)
		seenIDs := map[string]bool{}
		hasPublicInDB := false
		for rows.Next() {
			var rec directorPackRecord
			var wsID string
			var cpRaw, segRaw, refRaw []byte
			if rows.Scan(&rec.ID, &wsID, &rec.Name, &rec.Description, &rec.WorkflowID, &cpRaw, &segRaw, &refRaw, &rec.CreatedAt, &rec.UpdatedAt) == nil {
				rec.CommonParams = unmarshalJSONOr(cpRaw, map[string]any{})
				rec.Segments = unmarshalJSONOr(segRaw, []map[string]any{})
				rec.AssetRefs = unmarshalJSONOr(refRaw, []map[string]any{})
				rec.IsPublic = wsID == ""
				rec.Deletable = wsID != "" && wsID == claims.WorkspaceID
				if rec.IsPublic {
					hasPublicInDB = true
				}
				seenIDs[rec.ID] = true
				items = append(items, rec)
			}
		}
		// 若数据库尚未写入公共示范包且当前在第一页，补充磁盘预置 assets/catalog/director_packs.json
		if !hasPublicInDB && page == 1 {
			lowerQ := strings.ToLower(q)
			for _, dp := range loadDiskPublicDirectorPacks(d) {
				if seenIDs[dp.ID] {
					continue
				}
				if lowerQ != "" && !strings.Contains(strings.ToLower(dp.Name+" "+dp.Description), lowerQ) {
					continue
				}
				items = append(items, dp)
				total++
			}
		}
		common.OK(w, common.PageData{Items: items, Total: total, Page: page, PageSize: size})
	}
}

func handleSavePromptPack(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		var req struct {
			ID           string           `json:"id"`
			Name         string           `json:"name"`
			Description  string           `json:"description"`
			WorkflowID   string           `json:"workflow_id"`
			CommonParams map[string]any   `json:"common_params"`
			Segments     []map[string]any `json:"segments"`
			AssetRefs    []map[string]any `json:"asset_refs"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		req.Name = strings.TrimSpace(req.Name)
		if req.Name == "" || len([]rune(req.Name)) > 120 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "导演包名称不能为空且长度不得超过 120 字")
			return
		}
		if strings.TrimSpace(req.WorkflowID) == "" {
			req.WorkflowID = "DIRECTOR_TESTED8"
		}

		packID := strings.TrimSpace(req.ID)
		if packID == "" {
			packID = newID("dpk")
		}
		_, err := d.DB.Pool.Exec(r.Context(), `
			INSERT INTO director_packs(id, workspace_id, user_id, name, description, workflow_id, common_params, segments, asset_refs)
			VALUES($1,$2,$3,$4,$5,$6,$7::jsonb,$8::jsonb,$9::jsonb)
			ON CONFLICT (id) DO UPDATE SET
				name=EXCLUDED.name, description=EXCLUDED.description, workflow_id=EXCLUDED.workflow_id,
				common_params=EXCLUDED.common_params, segments=EXCLUDED.segments, asset_refs=EXCLUDED.asset_refs,
				updated_at=NOW()
			WHERE director_packs.workspace_id=$2
		`, packID, claims.WorkspaceID, claims.UserID, req.Name, req.Description, req.WorkflowID,
			marshalJSON(req.CommonParams, "{}"), marshalJSON(req.Segments, "[]"), marshalJSON(req.AssetRefs, "[]"))
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "保存导演包失败")
			return
		}
		if req.CommonParams == nil {
			req.CommonParams = map[string]any{}
		}
		if req.Segments == nil {
			req.Segments = []map[string]any{}
		}
		if req.AssetRefs == nil {
			req.AssetRefs = []map[string]any{}
		}
		common.OK(w, map[string]any{
			"id": packID, "name": req.Name, "description": req.Description,
			"workflow_id": req.WorkflowID, "common_params": req.CommonParams,
			"segments": req.Segments, "asset_refs": req.AssetRefs,
			"segment_count": len(req.Segments), "asset_ref_count": len(req.AssetRefs),
			"is_public": false, "deletable": true,
		})
	}
}

// handleDeletePromptPack DELETE /prompt-library/packs/{id}：删除当前工作空间导演包，严禁删除平台预置公共示范包。
func handleDeletePromptPack(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		packID := strings.TrimSpace(chi.URLParam(r, "id"))
		if packID == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少导演包 ID")
			return
		}
		var wsID string
		err := d.DB.Pool.QueryRow(r.Context(), `SELECT COALESCE(workspace_id,'') FROM director_packs WHERE id=$1`, packID).Scan(&wsID)
		if err != nil {
			// 也检查是否命中磁盘预置示范包
			for _, dp := range loadDiskPublicDirectorPacks(d) {
				if dp.ID == packID {
					common.Error(w, http.StatusForbidden, common.CodeForbidden, "平台预置示范导演包不允许删除")
					return
				}
			}
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "导演包不存在")
			return
		}
		if wsID == "" || wsID != claims.WorkspaceID {
			common.Error(w, http.StatusForbidden, common.CodeForbidden, "平台预置示范导演包或他人工作空间导演包不允许删除")
			return
		}
		tag, err := d.DB.Pool.Exec(r.Context(), `DELETE FROM director_packs WHERE id=$1 AND workspace_id=$2`, packID, claims.WorkspaceID)
		if err != nil || tag.RowsAffected() == 0 {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "导演包不存在")
			return
		}
		common.OK(w, map[string]any{"id": packID, "deleted": true})
	}
}
