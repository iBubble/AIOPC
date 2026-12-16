package handlers_clip_ops

import (
	"net/http"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
)

type directorPackRecord struct {
	ID           string           `json:"id"`
	Name         string           `json:"name"`
	Description  string           `json:"description"`
	WorkflowID   string           `json:"workflow_id"`
	CommonParams map[string]any   `json:"common_params"`
	Segments     []map[string]any `json:"segments"`
	AssetRefs    []map[string]any `json:"asset_refs"`
	CreatedAt    time.Time        `json:"created_at"`
	UpdatedAt    time.Time        `json:"updated_at"`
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

		where := `WHERE workspace_id=$1`
		args := []any{claims.WorkspaceID}
		if q != "" {
			args = append(args, "%"+q+"%")
			where += ` AND (name ILIKE $2 OR description ILIKE $2 OR segments::text ILIKE $2)`
		}
		var total int64
		_ = d.DB.Pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM director_packs `+where, args...).Scan(&total)

		listArgs := append(args, size, offset)
		rows, err := d.DB.Pool.Query(r.Context(), `
			SELECT id, name, description, workflow_id, common_params, segments, asset_refs, created_at, updated_at
			FROM director_packs `+where+` ORDER BY updated_at DESC LIMIT $`+strFromAny(len(args)+1)+` OFFSET $`+strFromAny(len(args)+2), listArgs...)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询导演包列表失败")
			return
		}
		defer rows.Close()

		items := make([]directorPackRecord, 0)
		for rows.Next() {
			var rec directorPackRecord
			var cpRaw, segRaw, refRaw []byte
			if rows.Scan(&rec.ID, &rec.Name, &rec.Description, &rec.WorkflowID, &cpRaw, &segRaw, &refRaw, &rec.CreatedAt, &rec.UpdatedAt) == nil {
				rec.CommonParams = unmarshalJSONOr(cpRaw, map[string]any{})
				rec.Segments = unmarshalJSONOr(segRaw, []map[string]any{})
				rec.AssetRefs = unmarshalJSONOr(refRaw, []map[string]any{})
				items = append(items, rec)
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
		common.OK(w, map[string]any{
			"id": packID, "name": req.Name, "workflow_id": req.WorkflowID,
			"segment_count": len(req.Segments), "asset_ref_count": len(req.AssetRefs),
		})
	}
}
