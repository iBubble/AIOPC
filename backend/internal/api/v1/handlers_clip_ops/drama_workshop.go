package handlers_clip_ops

import (
	"net/http"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/go-chi/chi/v5"
)

func handleDramaDecompose(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		var req struct {
			Title            string `json:"title"`
			InputType        string `json:"input_type"` // local_video | video_url
			SourceAssetID    string `json:"source_asset_id"`
			SourceURL        string `json:"source_url"`
			TargetSegmentSec int    `json:"target_segment_sec"` // 3..30
			Model            string `json:"model"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		req.SourceAssetID = strings.TrimSpace(req.SourceAssetID)
		req.SourceURL = strings.TrimSpace(req.SourceURL)
		if req.SourceAssetID == "" && req.SourceURL == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请上传本地短剧(source_asset_id)或粘贴短剧视频链接(source_url)")
			return
		}
		inputType := strings.TrimSpace(req.InputType)
		if inputType == "" {
			if req.SourceURL != "" && req.SourceAssetID == "" {
				inputType = "video_url"
			} else {
				inputType = "local_video"
			}
		}
		if inputType == "video_url" {
			if _, vErr := validateSafePublicURL(r.Context(), req.SourceURL); vErr != nil {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, vErr.Error())
				return
			}
		}
		if req.TargetSegmentSec == 0 {
			req.TargetSegmentSec = 10
		}
		if req.TargetSegmentSec < 3 || req.TargetSegmentSec > 30 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "目标单段时长 target_segment_sec 必须在 3-30 秒范围内")
			return
		}
		title := strings.TrimSpace(req.Title)
		if title == "" {
			title = "短剧导演级拆解_" + time.Now().Format("0102_1504")
		}

		projID := newID("drm")
		var srcAssetPtr any
		if req.SourceAssetID != "" {
			srcAssetPtr = req.SourceAssetID
		}
		_, err := d.DB.Pool.Exec(r.Context(), `
			INSERT INTO drama_projects(id, workspace_id, user_id, title, input_type, source_asset_id, source_url, target_segment_sec, status)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,'queued')
		`, projID, claims.WorkspaceID, claims.UserID, title, inputType, srcAssetPtr, req.SourceURL, req.TargetSegmentSec)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "创建短剧拆解项目失败")
			return
		}

		task, err := d.Queue.Create(r.Context(), &queue.Task{
			WorkspaceID: claims.WorkspaceID, UserID: claims.UserID,
			Module: "drama", SubMode: inputType, Engine: "srvor_local",
			Title: "短剧拆解: " + title, Stage: "排队等待短剧抽帧与多模态理解",
			ParamsSnapshot: map[string]any{
				"drama_project_id": projID, "input_type": inputType,
				"source_asset_id": req.SourceAssetID, "source_url": req.SourceURL,
				"target_segment_sec": req.TargetSegmentSec,
			},
		})
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		go executeDramaDecompose(d, claims.WorkspaceID, claims.UserID, projID, task.ID, title, inputType, req.SourceAssetID, req.SourceURL, req.TargetSegmentSec, req.Model)
		common.OK(w, map[string]any{
			"id": projID, "project_id": projID, "task_id": task.ID,
			"title": title, "target_segment_sec": req.TargetSegmentSec, "status": "queued",
		})
	}
}

func handleListDramaProjects(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		page, size := common.ParsePagination(r)
		offset := (page - 1) * size
		var total int64
		_ = d.DB.Pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM drama_projects WHERE workspace_id=$1`, claims.WorkspaceID).Scan(&total)

		rows, err := d.DB.Pool.Query(r.Context(), `
			SELECT id, title, input_type, COALESCE(source_asset_id,''), source_url,
			       target_segment_sec, status, COALESCE(jsonb_array_length(storyboard), 0), created_at, updated_at
			FROM drama_projects WHERE workspace_id=$1 ORDER BY created_at DESC LIMIT $2 OFFSET $3
		`, claims.WorkspaceID, size, offset)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询短剧拆解列表失败")
			return
		}
		defer rows.Close()
		items := make([]map[string]any, 0)
		for rows.Next() {
			var id, title, inType, srcID, srcURL, status string
			var segSec, shotCount int
			var creAt, updAt time.Time
			if rows.Scan(&id, &title, &inType, &srcID, &srcURL, &segSec, &status, &shotCount, &creAt, &updAt) == nil {
				items = append(items, map[string]any{
					"id": id, "title": title, "input_type": inType, "source_asset_id": srcID,
					"source_url": srcURL, "target_segment_sec": segSec, "status": status,
					"shot_count": shotCount, "created_at": creAt, "updated_at": updAt,
				})
			}
		}
		common.OK(w, common.PageData{Items: items, Total: total, Page: page, PageSize: size})
	}
}

func handleGetDramaProject(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		id := chi.URLParam(r, "id")
		var title, inType, srcID, srcURL, status string
		var segSec int
		var thinkRaw, bibleRaw, sbRaw []byte
		var creAt, updAt time.Time
		err := d.DB.Pool.QueryRow(r.Context(), `
			SELECT title, input_type, COALESCE(source_asset_id,''), source_url, target_segment_sec,
			       status, director_thinking, character_bible, storyboard, created_at, updated_at
			FROM drama_projects WHERE id=$1 AND workspace_id=$2
		`, id, claims.WorkspaceID).Scan(&title, &inType, &srcID, &srcURL, &segSec, &status, &thinkRaw, &bibleRaw, &sbRaw, &creAt, &updAt)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "短剧拆解项目不存在")
			return
		}
		common.OK(w, map[string]any{
			"id": id, "title": title, "input_type": inType, "source_asset_id": srcID,
			"source_url": srcURL, "target_segment_sec": segSec, "status": status,
			"director_thinking": unmarshalJSONOr(thinkRaw, map[string]any{}),
			"character_bible":   unmarshalJSONOr(bibleRaw, []map[string]any{}),
			"storyboard":        unmarshalJSONOr(sbRaw, []map[string]any{}),
			"created_at":        creAt, "updated_at": updAt,
		})
	}
}

// handleDeleteDramaProject DELETE /drama/projects/{id}：按工作空间隔离安全删除短剧拆解项目。
func handleDeleteDramaProject(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		id := strings.TrimSpace(chi.URLParam(r, "id"))
		if id == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少短剧项目 ID")
			return
		}
		tag, err := d.DB.Pool.Exec(r.Context(), `DELETE FROM drama_projects WHERE id=$1 AND workspace_id=$2`, id, claims.WorkspaceID)
		if err != nil || tag.RowsAffected() == 0 {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "短剧拆解项目不存在")
			return
		}
		common.OK(w, map[string]any{"id": id, "deleted": true})
	}
}
