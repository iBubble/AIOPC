package handlers_admin

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/go-chi/chi/v5"
)

func resLoadDirectorPacksFallback(d *common.Deps) []map[string]any {
	path := resResolveAssetFile(d, "catalog", "director_packs.json")
	if path == "" {
		return nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var wrap struct {
		Items []map[string]any `json:"items"`
		Packs []map[string]any `json:"packs"`
	}
	var list []map[string]any
	if json.Unmarshal(raw, &wrap) == nil {
		if len(wrap.Items) > 0 {
			list = wrap.Items
		} else {
			list = wrap.Packs
		}
	}
	if len(list) == 0 {
		_ = json.Unmarshal(raw, &list)
	}
	for _, it := range list {
		it["is_public"] = true
		it["is_builtin"] = true
	}
	return list
}

func resHandleListPromptPacks(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := strings.TrimSpace(r.URL.Query().Get("q"))
		page, size := resParsePagination(r)

		if !resHasDB(d) {
			all := resLoadDirectorPacksFallback(d)
			lowerQ := strings.ToLower(q)
			filtered := make([]map[string]any, 0, len(all))
			for _, it := range all {
				if lowerQ != "" {
					hay := strings.ToLower(resStr(it["name"]) + " " + resStr(it["description"]) + " " + resStr(it["workflow_id"]))
					if !strings.Contains(hay, lowerQ) {
						continue
					}
				}
				filtered = append(filtered, it)
			}
			paged, total := resSlicePage(filtered, page, size)
			common.OK(w, common.PageData{Items: paged, Total: total, Page: page, PageSize: size})
			return
		}

		likeQ := ""
		if q != "" {
			likeQ = "%" + q + "%"
		}
		var total int64
		_ = d.DB.Pool.QueryRow(r.Context(), `
			SELECT COUNT(*) FROM director_packs
			WHERE ($1='' OR name ILIKE $1 OR description ILIKE $1 OR workflow_id ILIKE $1)
		`, likeQ).Scan(&total)

		rows, err := d.DB.Pool.Query(r.Context(), `
			SELECT id, COALESCE(workspace_id,''), name, description, workflow_id,
			       common_params, segments, asset_refs, created_at, updated_at
			FROM director_packs
			WHERE ($1='' OR name ILIKE $1 OR description ILIKE $1 OR workflow_id ILIKE $1)
			ORDER BY (workspace_id IS NULL) DESC, updated_at DESC
			LIMIT $2 OFFSET $3
		`, likeQ, size, (page-1)*size)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询导演包列表失败")
			return
		}
		defer rows.Close()

		items := make([]map[string]any, 0)
		for rows.Next() {
			var id, wsID, name, desc, wfID string
			var cpRaw, segRaw, refRaw []byte
			var createdAt, updatedAt time.Time
			if rows.Scan(&id, &wsID, &name, &desc, &wfID, &cpRaw, &segRaw, &refRaw, &createdAt, &updatedAt) == nil {
				items = append(items, map[string]any{
					"id": id, "workspace_id": wsID, "name": name, "description": desc,
					"workflow_id":   wfID,
					"common_params": resJSONOr(cpRaw, map[string]any{}),
					"segments":      resJSONOr(segRaw, []any{}),
					"asset_refs":    resJSONOr(refRaw, []any{}),
					"is_public":     wsID == "",
					"created_at":    createdAt,
					"updated_at":    updatedAt,
				})
			}
		}
		common.OK(w, common.PageData{Items: items, Total: total, Page: page, PageSize: size})
	}
}

func resHandleUpdatePromptPack(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSpace(chi.URLParam(r, "id"))
		if id == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少导演包 ID")
			return
		}
		var req struct {
			Name         *string        `json:"name"`
			Description  *string        `json:"description"`
			WorkflowID   *string        `json:"workflow_id"`
			CommonParams map[string]any `json:"common_params"`
			Segments     []any          `json:"segments"`
			AssetRefs    []any          `json:"asset_refs"`
			IsPublic     *bool          `json:"is_public"`
			WorkspaceID  *string        `json:"workspace_id"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		if req.Name != nil {
			trimmed := strings.TrimSpace(*req.Name)
			if trimmed == "" || len([]rune(trimmed)) > 120 {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "导演包名称不能为空且不得超过 120 字符")
				return
			}
		}
		if !resRequireDB(w, d) {
			return
		}
		var wsID, name, desc, wfID string
		var cpRaw, segRaw, refRaw []byte
		var createdAt time.Time
		err := d.DB.Pool.QueryRow(r.Context(), `
			SELECT COALESCE(workspace_id,''), name, description, workflow_id, common_params, segments, asset_refs, created_at
			FROM director_packs WHERE id=$1
		`, id).Scan(&wsID, &name, &desc, &wfID, &cpRaw, &segRaw, &refRaw, &createdAt)
		if err != nil {
			if resIsNoRows(err) {
				common.Error(w, http.StatusNotFound, common.CodeNotFound, "导演包不存在")
				return
			}
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询导演包失败")
			return
		}
		cp := resJSONOr(cpRaw, map[string]any{})
		segs := resJSONOr(segRaw, []any{})
		refs := resJSONOr(refRaw, []any{})
		if req.Name != nil {
			name = strings.TrimSpace(*req.Name)
		}
		if req.Description != nil {
			desc = *req.Description
		}
		if req.WorkflowID != nil && strings.TrimSpace(*req.WorkflowID) != "" {
			wfID = strings.TrimSpace(*req.WorkflowID)
		}
		if req.CommonParams != nil {
			cp = req.CommonParams
		}
		if req.Segments != nil {
			segs = req.Segments
		}
		if req.AssetRefs != nil {
			refs = req.AssetRefs
		}
		if req.IsPublic != nil {
			if *req.IsPublic {
				wsID = ""
			} else if req.WorkspaceID != nil && strings.TrimSpace(*req.WorkspaceID) != "" {
				wsID = strings.TrimSpace(*req.WorkspaceID)
			} else if wsID == "" {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "将公共导演包设为私有时请提供 workspace_id")
				return
			}
		} else if req.WorkspaceID != nil {
			wsID = strings.TrimSpace(*req.WorkspaceID)
		}

		var wsPtr any
		if wsID != "" {
			wsPtr = wsID
		}
		_, err = d.DB.Pool.Exec(r.Context(), `
			UPDATE director_packs
			SET workspace_id=$2, name=$3, description=$4, workflow_id=$5,
			    common_params=$6::jsonb, segments=$7::jsonb, asset_refs=$8::jsonb, updated_at=NOW()
			WHERE id=$1
		`, id, wsPtr, name, desc, wfID, resMarshalJSON(cp, "{}"), resMarshalJSON(segs, "[]"), resMarshalJSON(refs, "[]"))
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "更新导演包失败")
			return
		}
		resRecordAudit(r.Context(), d, r, "prompts.pack.update", "director_pack", id, "更新导演包: "+name, map[string]any{"is_public": wsID == ""})
		common.OK(w, map[string]any{
			"id": id, "workspace_id": wsID, "name": name, "description": desc,
			"workflow_id": wfID, "common_params": cp, "segments": segs, "asset_refs": refs,
			"is_public": wsID == "", "created_at": createdAt, "updated_at": time.Now(),
		})
	}
}

func resHandleDeletePromptPack(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSpace(chi.URLParam(r, "id"))
		if id == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少导演包 ID")
			return
		}
		if !resRequireDB(w, d) {
			return
		}
		tag, err := d.DB.Pool.Exec(r.Context(), `DELETE FROM director_packs WHERE id=$1`, id)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "删除导演包失败")
			return
		}
		if tag.RowsAffected() == 0 {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "导演包不存在")
			return
		}
		resRecordAudit(r.Context(), d, r, "prompts.pack.delete", "director_pack", id, "删除导演包: "+id, nil)
		common.OK(w, map[string]any{"deleted": true, "id": id})
	}
}
