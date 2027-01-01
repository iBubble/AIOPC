package handlers_clip_ops

import (
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/go-chi/chi/v5"
)

func assetDownloadURL(assetID string) string {
	id := strings.TrimSpace(assetID)
	if id == "" {
		return ""
	}
	return "/api/v1/assets/" + id + "/download?inline=1"
}

type clipSourceAssetReq struct {
	AssetID   string   `json:"asset_id"`
	Role      string   `json:"role"` // primary | demo | broll
	Label     string   `json:"label,omitempty"`
	Keywords  []string `json:"keywords,omitempty"`
	Order     int      `json:"order,omitempty"`
	MediaPath string   `json:"media_path,omitempty"`
}

func handleListClipProjects(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		page, size := common.ParsePagination(r)
		offset := (page - 1) * size
		statusFilter := strings.TrimSpace(r.URL.Query().Get("status"))

		var total int64
		countSQL := `SELECT COUNT(*) FROM clip_projects WHERE workspace_id=$1`
		args := []any{claims.WorkspaceID}
		if statusFilter != "" {
			countSQL += ` AND status=$2`
			args = append(args, statusFilter)
		}
		if err := d.DB.Pool.QueryRow(r.Context(), countSQL, args...).Scan(&total); err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询剪辑工程总数失败")
			return
		}

		listSQL := `
			SELECT p.id, p.name, p.processing_mode, p.content_structure, p.template_id,
			       p.aspect_ratio, p.resolution, p.status, p.source_assets, p.render_config,
			       COALESCE(p.project_meta, '{}'::jsonb), COALESCE(p.export_history, '[]'::jsonb),
			       p.started_at, p.finished_at, COALESCE(p.active_duration_ms, 0),
			       p.created_at, p.updated_at,
			       (SELECT COUNT(*) FROM clip_candidates c WHERE c.project_id = p.id) AS cand_count,
			       COALESCE(NULLIF(p.render_config->>'output_asset_id',''),
			         (SELECT m.id FROM media_assets m WHERE m.project_id = p.id AND m.source_tag='clip_output' AND m.asset_type='video' AND COALESCE(m.meta->>'variant','packaged') <> 'clean_master' AND m.deleted_at IS NULL ORDER BY m.created_at DESC LIMIT 1), '') AS out_asset_id,
			       COALESCE(NULLIF(p.render_config->>'clean_asset_id',''),
			         (SELECT m.id FROM media_assets m WHERE m.project_id = p.id AND m.source_tag='clip_output' AND m.asset_type='video' AND m.meta->>'variant'='clean_master' AND m.deleted_at IS NULL ORDER BY m.created_at DESC LIMIT 1), '') AS clean_asset_id,
			       COALESCE(NULLIF(p.render_config->>'srt_asset_id',''),
			         (SELECT m.id FROM media_assets m WHERE m.project_id = p.id AND m.source_tag='clip_output' AND m.asset_type='subtitle' AND m.deleted_at IS NULL ORDER BY m.created_at DESC LIMIT 1), '') AS srt_asset_id
			FROM clip_projects p
			WHERE p.workspace_id=$1
		`
		listArgs := []any{claims.WorkspaceID}
		if statusFilter != "" {
			listSQL += ` AND p.status=$2 ORDER BY p.created_at DESC LIMIT $3 OFFSET $4`
			listArgs = append(listArgs, statusFilter, size, offset)
		} else {
			listSQL += ` ORDER BY p.created_at DESC LIMIT $2 OFFSET $3`
			listArgs = append(listArgs, size, offset)
		}
		rows, err := d.DB.Pool.Query(r.Context(), listSQL, listArgs...)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询剪辑工程列表失败")
			return
		}
		defer rows.Close()

		items := make([]map[string]any, 0)
		for rows.Next() {
			var id, name, mode, structure, tplID, ratio, res, status, outID, cleanID, srtID string
			var srcRaw, cfgRaw, metaRaw, expRaw []byte
			var startedAt, finishedAt *time.Time
			var activeDurMs int64
			var createdAt, updatedAt time.Time
			var candCount int
			if err := rows.Scan(&id, &name, &mode, &structure, &tplID, &ratio, &res, &status, &srcRaw, &cfgRaw, &metaRaw, &expRaw, &startedAt, &finishedAt, &activeDurMs, &createdAt, &updatedAt, &candCount, &outID, &cleanID, &srtID); err != nil {
				continue
			}
			srcAssets := unmarshalJSONOr(srcRaw, []map[string]any{})
			items = append(items, map[string]any{
				"id":                id,
				"name":              name,
				"processing_mode":   mode,
				"content_structure": structure,
				"template_id":       tplID,
				"aspect_ratio":      ratio,
				"resolution":        res,
				"status":            status,
				"source_assets":     srcAssets,
				"render_config":     unmarshalJSONOr(cfgRaw, map[string]any{}),
				"project_meta":      unmarshalJSONOr(metaRaw, map[string]any{}),
				"export_history":    unmarshalJSONOr(expRaw, []map[string]any{}),
				"asset_count":       len(srcAssets),
				"candidate_count":   candCount,
				"output_asset_id":   outID,
				"output_url":        assetDownloadURL(outID),
				"clean_asset_id":    cleanID,
				"clean_url":         assetDownloadURL(cleanID),
				"srt_asset_id":      srtID,
				"srt_url":           assetDownloadURL(srtID),
				"started_at":        startedAt,
				"finished_at":       finishedAt,
				"generation_duration_ms": activeDurMs,
				"created_at":        createdAt,
				"updated_at":        updatedAt,
			})
		}
		common.OK(w, common.PageData{Items: items, Total: total, Page: page, PageSize: size})
	}
}

func handleCreateClipProject(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		var req struct {
			Name             string               `json:"name"`
			ProcessingMode   string               `json:"processing_mode"`
			ContentStructure string               `json:"content_structure"`
			TemplateID       string               `json:"template_id"`
			AspectRatio      string               `json:"aspect_ratio"`
			Resolution       string               `json:"resolution"`
			SourceAssets     []clipSourceAssetReq `json:"source_assets"`
			SRTContent       string               `json:"srt_content"`
			SRTAssetID       string               `json:"srt_asset_id"`
			RenderConfig     map[string]any       `json:"render_config"`
			ProjectMeta      map[string]any       `json:"project_meta"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		req.Name = strings.TrimSpace(req.Name)
		if req.Name == "" || len([]rune(req.Name)) > 200 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "工程名称不能为空且不超过 200 字")
			return
		}
		if len(req.SourceAssets) > 100 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "单个剪辑工程最多允许导入 100 个素材")
			return
		}
		mode, okMode := normalizeClipMode(req.ProcessingMode)
		if !okMode {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "不支持的剪辑处理模式，仅支持 single_replay/multi_replay/multi_asset")
			return
		}
		structure, okStruct := normalizeContentStructure(req.ContentStructure)
		if !okStruct {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "不支持的内容结构枚举")
			return
		}
		if req.SRTContent == "" && req.RenderConfig != nil {
			if s, ok := req.RenderConfig["srt_content"].(string); ok && strings.TrimSpace(s) != "" {
				req.SRTContent = s
			}
		}
		if len(req.SRTContent) > 5*1024*1024 {
			common.Error(w, http.StatusRequestEntityTooLarge, common.CodePayloadTooBig, "导入的 SRT 校对字幕不能超过 5MB")
			return
		}
		if req.SRTContent == "" && strings.TrimSpace(req.SRTAssetID) != "" {
			if ast, err := loadAsset(r.Context(), d, claims.WorkspaceID, req.SRTAssetID); err == nil && ast.AbsPath != "" {
				if raw, err := os.ReadFile(ast.AbsPath); err == nil && len(raw) <= 5*1024*1024 {
					req.SRTContent = string(raw)
				}
			}
		}

		assetIDs := make([]string, 0, len(req.SourceAssets)+1)
		for i := range req.SourceAssets {
			role := strings.TrimSpace(req.SourceAssets[i].Role)
			if role == "" {
				if i == 0 {
					role = "primary"
				} else {
					role = "demo"
				}
			}
			req.SourceAssets[i].Role = role
			if req.SourceAssets[i].Order == 0 {
				req.SourceAssets[i].Order = i + 1
			}
			if aid := strings.TrimSpace(req.SourceAssets[i].AssetID); aid != "" {
				req.SourceAssets[i].AssetID = aid
				assetIDs = append(assetIDs, aid)
			}
		}
		if aid := strings.TrimSpace(req.SRTAssetID); aid != "" {
			assetIDs = append(assetIDs, aid)
		}
		if err := verifyWorkspaceAssetIDs(r.Context(), d, claims.WorkspaceID, assetIDs); err != nil {
			common.Error(w, http.StatusForbidden, common.CodeForbidden, err.Error())
			return
		}
		asrPayload := map[string]any{}
		if strings.TrimSpace(req.SRTContent) != "" {
			cues, risks := scanRiskWordsForCues(parseSRT(req.SRTContent), nil)
			asrPayload = map[string]any{
				"source": "imported_srt", "cues": cues, "cue_count": len(cues),
				"risk_summary": map[string]any{"total_risks": len(risks), "words": risks},
			}
		}
		if req.ProjectMeta == nil {
			req.ProjectMeta = map[string]any{}
		}
		req.ProjectMeta["max_assets"] = 100
		req.ProjectMeta["asset_count"] = len(req.SourceAssets)
		if req.TemplateID == "" {
			req.TemplateID = "glass_star_orbit"
		}
		if req.AspectRatio == "" {
			req.AspectRatio = "16:9"
		}
		if req.Resolution == "" {
			req.Resolution = "1080p"
		}

		projID := newID("clp")
		_, err := d.DB.Pool.Exec(r.Context(), `
			INSERT INTO clip_projects(id, workspace_id, user_id, name, processing_mode, content_structure,
				template_id, aspect_ratio, resolution, status, source_assets, asr_transcript, render_config, project_meta, export_history)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,'draft',$10::jsonb,$11::jsonb,$12::jsonb,$13::jsonb,'[]'::jsonb)
		`, projID, claims.WorkspaceID, claims.UserID, req.Name, mode, structure, req.TemplateID,
			req.AspectRatio, req.Resolution, marshalJSON(req.SourceAssets, "[]"),
			marshalJSON(asrPayload, "{}"), marshalJSON(req.RenderConfig, "{}"), marshalJSON(req.ProjectMeta, "{}"))
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "创建剪辑工程失败")
			return
		}
		common.OK(w, map[string]any{
			"id":                projID,
			"name":              req.Name,
			"processing_mode":   mode,
			"content_structure": structure,
			"template_id":       req.TemplateID,
			"aspect_ratio":      req.AspectRatio,
			"resolution":        req.Resolution,
			"status":            "draft",
			"source_assets":     req.SourceAssets,
			"asr_transcript":    asrPayload,
			"render_config":     req.RenderConfig,
			"project_meta":      req.ProjectMeta,
			"export_history":    []any{},
		})
	}
}

// handlePatchClipProject PATCH /clips/projects/{id}：更新剪辑工程设置、render_config 与 project_meta。
func handlePatchClipProject(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		projID := strings.TrimSpace(chi.URLParam(r, "id"))
		var req struct {
			Name         *string        `json:"name"`
			TemplateID   *string        `json:"template_id"`
			AspectRatio  *string        `json:"aspect_ratio"`
			Resolution   *string        `json:"resolution"`
			RenderConfig map[string]any `json:"render_config"`
			ProjectMeta  map[string]any `json:"project_meta"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		if req.Name != nil && (strings.TrimSpace(*req.Name) == "" || len([]rune(strings.TrimSpace(*req.Name))) > 200) {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "工程名称不能为空且不超过 200 字")
			return
		}
		tag, err := d.DB.Pool.Exec(r.Context(), `
			UPDATE clip_projects
			SET name = COALESCE(NULLIF(TRIM($3), ''), name),
			    template_id = COALESCE(NULLIF(TRIM($4), ''), template_id),
			    aspect_ratio = COALESCE(NULLIF(TRIM($5), ''), aspect_ratio),
			    resolution = COALESCE(NULLIF(TRIM($6), ''), resolution),
			    render_config = COALESCE(render_config, '{}'::jsonb) || $7::jsonb,
			    project_meta = COALESCE(project_meta, '{}'::jsonb) || $8::jsonb,
			    updated_at = NOW()
			WHERE id=$1 AND workspace_id=$2
		`, projID, claims.WorkspaceID, req.Name, req.TemplateID, req.AspectRatio, req.Resolution,
			marshalJSON(req.RenderConfig, "{}"), marshalJSON(req.ProjectMeta, "{}"))
		if err != nil || tag.RowsAffected() == 0 {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "剪辑工程不存在")
			return
		}
		common.OK(w, map[string]any{"id": projID, "updated": true})
	}
}

// handleDeleteClipProject DELETE /clips/projects/{id}：按工作空间隔离级联安全删除剪辑工程及其候选切片与版本快照。
func handleDeleteClipProject(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		projID := strings.TrimSpace(chi.URLParam(r, "id"))
		if projID == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少剪辑工程 ID")
			return
		}
		tx, err := d.DB.Pool.Begin(r.Context())
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "开启删除事务失败")
			return
		}
		defer func() { _ = tx.Rollback(r.Context()) }()

		var exists bool
		_ = tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM clip_projects WHERE id=$1 AND workspace_id=$2)`, projID, claims.WorkspaceID).Scan(&exists)
		if !exists {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "剪辑工程不存在")
			return
		}
		_, _ = tx.Exec(r.Context(), `UPDATE publish_analytics SET clip_project_id=NULL WHERE clip_project_id=$1 AND workspace_id=$2`, projID, claims.WorkspaceID)
		_, _ = tx.Exec(r.Context(), `DELETE FROM clip_versions WHERE project_id=$1`, projID)
		_, _ = tx.Exec(r.Context(), `DELETE FROM clip_candidates WHERE project_id=$1`, projID)
		tag, err := tx.Exec(r.Context(), `DELETE FROM clip_projects WHERE id=$1 AND workspace_id=$2`, projID, claims.WorkspaceID)
		if err != nil || tag.RowsAffected() == 0 {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "删除剪辑工程失败")
			return
		}
		if err := tx.Commit(r.Context()); err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "提交删除事务失败")
			return
		}
		common.OK(w, map[string]any{"id": projID, "deleted": true})
	}
}
