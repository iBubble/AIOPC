package handlers_clip_ops

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/go-chi/chi/v5"
)

type directorPackRecord struct {
	ID               string           `json:"id"`
	Name             string           `json:"name"`
	Description      string           `json:"description"`
	WorkflowID       string           `json:"workflow_id"`
	CommonParams     map[string]any   `json:"common_params"`
	Segments         []map[string]any `json:"segments"`
	AssetRefs        []map[string]any `json:"asset_refs"`
	SchemaVersion    string           `json:"schema_version"`
	LatestRevisionNo int              `json:"latest_revision_no,omitempty"`
	RevisionCount    int              `json:"revision_count,omitempty"`
	IsPublic         bool             `json:"is_public"`
	Deletable        bool             `json:"deletable"`
	CreatedAt        time.Time        `json:"created_at"`
	UpdatedAt        time.Time        `json:"updated_at"`
}

func loadDiskPublicDirectorPacks(d *common.Deps) []directorPackRecord {
	p := resolveAssetFilePath(d, "catalog", "director_packs.json")
	list, ok := loadCachedCatalog(p, func(raw []byte) ([]directorPackRecord, bool) {
		var wrap struct {
			Items []directorPackRecord `json:"items"`
			Packs []directorPackRecord `json:"packs"`
		}
		var parsed []directorPackRecord
		if json.Unmarshal(raw, &wrap) == nil {
			if len(wrap.Items) > 0 {
				parsed = wrap.Items
			} else if len(wrap.Packs) > 0 {
				parsed = wrap.Packs
			}
		}
		if len(parsed) == 0 {
			_ = json.Unmarshal(raw, &parsed)
		}
		if len(parsed) == 0 {
			return nil, false
		}
		for i := range parsed {
			parsed[i].IsPublic = true
			parsed[i].Deletable = false
			if parsed[i].CommonParams == nil {
				parsed[i].CommonParams = map[string]any{}
			}
			if parsed[i].Segments == nil {
				parsed[i].Segments = []map[string]any{}
			}
			if parsed[i].AssetRefs == nil {
				parsed[i].AssetRefs = []map[string]any{}
			}
		}
		return parsed, true
	})
	if !ok {
		return nil
	}
	return append([]directorPackRecord(nil), list...)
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

		where := `WHERE (d.workspace_id IS NULL OR d.workspace_id=$1)`
		args := []any{claims.WorkspaceID}
		if q != "" {
			args = append(args, "%"+q+"%")
			where += ` AND (d.name ILIKE $2 OR d.description ILIKE $2 OR d.segments::text ILIKE $2)`
		}
		var total int64
		_ = d.DB.Pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM director_packs d `+where, args...).Scan(&total)

		listArgs := append(args, size, offset)
		// 使用聚合左连接一次性带回修订版统计，彻底消除逐条 N+1 查询
		rows, err := d.DB.Pool.Query(r.Context(), `
			SELECT d.id, COALESCE(d.workspace_id,''), d.name, d.description, d.workflow_id,
			       d.common_params, d.segments, d.asset_refs, d.created_at, d.updated_at,
			       COALESCE(rev.latest_no, 0), COALESCE(rev.rev_cnt, 0)
			FROM director_packs d
			LEFT JOIN (
				SELECT pack_id, MAX(revision_no) AS latest_no, COUNT(*) AS rev_cnt
				FROM director_pack_revisions
				WHERE workspace_id=$1 OR workspace_id=''
				GROUP BY pack_id
			) rev ON rev.pack_id = d.id AND d.workspace_id IS NOT NULL AND d.workspace_id <> ''
			`+where+` ORDER BY (d.workspace_id IS NULL) ASC, d.updated_at DESC LIMIT $`+strFromAny(len(args)+1)+` OFFSET $`+strFromAny(len(args)+2), listArgs...)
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
			if rows.Scan(&rec.ID, &wsID, &rec.Name, &rec.Description, &rec.WorkflowID, &cpRaw, &segRaw, &refRaw, &rec.CreatedAt, &rec.UpdatedAt, &rec.LatestRevisionNo, &rec.RevisionCount) == nil {
				rec.CommonParams = unmarshalJSONOr(cpRaw, map[string]any{})
				rec.Segments = unmarshalJSONOr(segRaw, []map[string]any{})
				rec.AssetRefs = unmarshalJSONOr(refRaw, []map[string]any{})
				rec.SchemaVersion = "opc-director-pack-v2"
				rec.IsPublic = wsID == ""
				rec.Deletable = wsID != "" && wsID == claims.WorkspaceID
				if rec.IsPublic {
					rec.LatestRevisionNo = 0
					rec.RevisionCount = 0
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
			Changelog    string           `json:"changelog"`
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
		isCreate := packID == ""
		if isCreate {
			packID = newID("dpk")
		}
		tag, err := d.DB.Pool.Exec(r.Context(), `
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
		if tag.RowsAffected() == 0 {
			var ownerWS string
			if qErr := d.DB.Pool.QueryRow(r.Context(), `SELECT COALESCE(workspace_id,'') FROM director_packs WHERE id=$1`, packID).Scan(&ownerWS); qErr == nil {
				common.Error(w, http.StatusForbidden, common.CodeForbidden, "无权覆盖平台公共导演包或他人工作空间导演包")
				return
			}
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "导演包不存在或无权操作")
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
		changelog := strings.TrimSpace(req.Changelog)
		if changelog == "" {
			if isCreate {
				changelog = "创建初始导演包快照"
			} else {
				changelog = "更新导演包参数与分镜配置"
			}
		}
		revNo, sumHex := recordDirectorPackRevision(r.Context(), d, packID, claims.WorkspaceID, claims.UserID, map[string]any{
			"id": packID, "name": req.Name, "description": req.Description, "workflow_id": req.WorkflowID,
			"common_params": req.CommonParams, "segments": req.Segments, "asset_refs": req.AssetRefs,
			"compat_meta": map[string]any{"schema_version": "opc-director-pack-v2", "min_app_version": "v2.0.0", "cross_machine_portable": true},
		}, changelog)
		common.OK(w, map[string]any{
			"id": packID, "name": req.Name, "description": req.Description,
			"workflow_id": req.WorkflowID, "common_params": req.CommonParams,
			"segments": req.Segments, "asset_refs": req.AssetRefs,
			"segment_count": len(req.Segments), "asset_ref_count": len(req.AssetRefs),
			"schema_version": "opc-director-pack-v2", "revision_no": revNo, "checksum_sha256": sumHex,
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

func recordDirectorPackRevision(ctx context.Context, d *common.Deps, packID, workspaceID, userID string, payload map[string]any, changelog string) (int, string) {
	if d == nil || d.DB == nil || d.DB.Pool == nil {
		return 1, ""
	}
	payloadStr := marshalJSON(payload, "{}")
	sum := sha256.Sum256([]byte(payloadStr))
	sumHex := hex.EncodeToString(sum[:])
	var nextRev int
	_ = d.DB.Pool.QueryRow(ctx, `SELECT COALESCE(MAX(revision_no), 0) + 1 FROM director_pack_revisions WHERE pack_id=$1`, packID).Scan(&nextRev)
	if nextRev <= 0 {
		nextRev = 1
	}
	_, _ = d.DB.Pool.Exec(ctx, `
		INSERT INTO director_pack_revisions(id, pack_id, workspace_id, revision_no, schema_version, checksum_sha256, payload, changelog, created_by)
		VALUES($1,$2,$3,$4,'opc-director-pack-v2',$5,$6::jsonb,$7,$8)
	`, newID("dprev"), packID, workspaceID, nextRev, sumHex, payloadStr, changelog, userID)
	return nextRev, sumHex
}

// HandleListPromptPackRevisions GET /prompt-library/packs/{id}/revisions：查询导演包修订快照历史。
func HandleListPromptPackRevisions(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		packID := strings.TrimSpace(chi.URLParam(r, "id"))
		var exists bool
		_ = d.DB.Pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM director_packs WHERE id=$1 AND (workspace_id=$2 OR workspace_id IS NULL))`, packID, claims.WorkspaceID).Scan(&exists)
		if !exists {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "导演包不存在或无权访问")
			return
		}
		rows, err := d.DB.Pool.Query(r.Context(), `
			SELECT id, revision_no, schema_version, checksum_sha256, payload, changelog, created_by, created_at
			FROM director_pack_revisions WHERE pack_id=$1 AND (workspace_id=$2 OR workspace_id='')
			ORDER BY revision_no DESC LIMIT 50
		`, packID, claims.WorkspaceID)
		if err != nil {
			common.OK(w, map[string]any{"pack_id": packID, "items": []any{}, "total": 0})
			return
		}
		defer rows.Close()
		items := make([]map[string]any, 0)
		for rows.Next() {
			var id, ver, sha, logMsg, by string
			var revNo int
			var payRaw []byte
			var ca time.Time
			if rows.Scan(&id, &revNo, &ver, &sha, &payRaw, &logMsg, &by, &ca) == nil {
				items = append(items, map[string]any{
					"id": id, "pack_id": packID, "revision_no": revNo, "schema_version": ver,
					"checksum_sha256": sha, "payload": unmarshalJSONOr(payRaw, map[string]any{}),
					"changelog": logMsg, "created_by": by, "created_at": ca,
				})
			}
		}
		common.OK(w, map[string]any{"pack_id": packID, "items": items, "total": len(items)})
	}
}

// HandleRollbackPromptPackRevision POST /prompt-library/packs/{id}/revisions/{rev_id}/rollback：回滚导演包至历史快照并生成新修订记录。
func HandleRollbackPromptPackRevision(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		packID := strings.TrimSpace(chi.URLParam(r, "id"))
		revID := strings.TrimSpace(chi.URLParam(r, "rev_id"))
		var revNo int
		var payRaw []byte
		err := d.DB.Pool.QueryRow(r.Context(), `
			SELECT r.revision_no, r.payload FROM director_pack_revisions r
			JOIN director_packs p ON p.id = r.pack_id
			WHERE r.id=$1 AND r.pack_id=$2 AND p.workspace_id=$3
		`, revID, packID, claims.WorkspaceID).Scan(&revNo, &payRaw)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "指定的导演包修订快照不存在或无权操作")
			return
		}
		pay := unmarshalJSONOr(payRaw, map[string]any{})
		name := strFromAny(pay["name"])
		desc := strFromAny(pay["description"])
		wfID := strFromAny(pay["workflow_id"])
		if wfID == "" {
			wfID = "DIRECTOR_TESTED8"
		}
		if _, err := d.DB.Pool.Exec(r.Context(), `
			UPDATE director_packs SET name=COALESCE(NULLIF($3,''), name), description=$4, workflow_id=$5,
			    common_params=$6::jsonb, segments=$7::jsonb, asset_refs=$8::jsonb, updated_at=NOW()
			WHERE id=$1 AND workspace_id=$2
		`, packID, claims.WorkspaceID, name, desc, wfID, marshalJSON(pay["common_params"], "{}"), marshalJSON(pay["segments"], "[]"), marshalJSON(pay["asset_refs"], "[]")); err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "回滚导演包失败")
			return
		}
		newRev, sumHex := recordDirectorPackRevision(r.Context(), d, packID, claims.WorkspaceID, claims.UserID, pay, fmt.Sprintf("从修订版 r%d 回滚恢复", revNo))
		common.OK(w, map[string]any{"restored": true, "pack_id": packID, "from_revision_no": revNo, "new_revision_no": newRev, "checksum_sha256": sumHex})
	}
}
