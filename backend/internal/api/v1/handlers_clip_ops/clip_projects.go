package handlers_clip_ops

import (
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
)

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
			       p.aspect_ratio, p.resolution, p.status, p.source_assets, p.created_at, p.updated_at,
			       (SELECT COUNT(*) FROM clip_candidates c WHERE c.project_id = p.id) AS cand_count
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
			var id, name, mode, structure, tplID, ratio, res, status string
			var srcRaw []byte
			var createdAt, updatedAt time.Time
			var candCount int
			if err := rows.Scan(&id, &name, &mode, &structure, &tplID, &ratio, &res, &status, &srcRaw, &createdAt, &updatedAt, &candCount); err != nil {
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
				"asset_count":       len(srcAssets),
				"candidate_count":   candCount,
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
		}
		asrPayload := map[string]any{}
		if strings.TrimSpace(req.SRTContent) != "" {
			cues := parseSRT(req.SRTContent)
			asrPayload = map[string]any{"source": "imported_srt", "cues": cues, "cue_count": len(cues)}
		}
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
				template_id, aspect_ratio, resolution, status, source_assets, asr_transcript, render_config)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,'draft',$10::jsonb,$11::jsonb,$12::jsonb)
		`, projID, claims.WorkspaceID, claims.UserID, req.Name, mode, structure, req.TemplateID,
			req.AspectRatio, req.Resolution, marshalJSON(req.SourceAssets, "[]"),
			marshalJSON(asrPayload, "{}"), marshalJSON(req.RenderConfig, "{}"))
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
		})
	}
}
