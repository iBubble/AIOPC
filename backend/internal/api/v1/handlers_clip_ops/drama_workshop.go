package handlers_clip_ops

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/srvor"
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
			UseExternal      bool   `json:"use_external"`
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
		if req.SourceAssetID != "" {
			if _, aErr := loadAsset(r.Context(), d, claims.WorkspaceID, req.SourceAssetID); aErr != nil {
				common.Error(w, http.StatusNotFound, common.CodeNotFound, "源短剧视频素材不存在或无权访问")
				return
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
		task, err := d.Queue.Create(r.Context(), &queue.Task{
			WorkspaceID: claims.WorkspaceID, UserID: claims.UserID,
			Module: "drama", SubMode: inputType, Engine: "srvor_local",
			PricingKey: "drama", PricingQuantity: 1,
			Title: "短剧拆解: " + title, Stage: "排队等待短剧抽帧与多模态理解",
			ParamsSnapshot: map[string]any{
				"drama_project_id": projID, "title": title, "input_type": inputType,
				"source_asset_id": req.SourceAssetID, "source_url": req.SourceURL,
				"target_segment_sec": req.TargetSegmentSec,
				"model": req.Model, "use_external": req.UseExternal,
			},
		})
		if err != nil {
			common.WriteTaskCreateError(w, err)
			return
		}
		_, err = d.DB.Pool.Exec(r.Context(), `
			INSERT INTO drama_projects(id, workspace_id, user_id, title, input_type, source_asset_id, source_url, target_segment_sec, status)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,'queued')
		`, projID, claims.WorkspaceID, claims.UserID, title, inputType, srcAssetPtr, req.SourceURL, req.TargetSegmentSec)
		if err != nil {
			_ = d.Queue.Cancel(r.Context(), claims.WorkspaceID, task.ID)
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "创建短剧拆解项目失败")
			return
		}
		go executeDramaDecompose(d, claims.WorkspaceID, claims.UserID, projID, task.ID, title, inputType, req.SourceAssetID, req.SourceURL, req.TargetSegmentSec, req.Model, req.UseExternal)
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
			       target_segment_sec, status, COALESCE(jsonb_array_length(storyboard), 0),
			       started_at, finished_at, COALESCE(active_duration_ms, 0), created_at, updated_at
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
			var startedAt, finishedAt *time.Time
			var activeDurMs int64
			var creAt, updAt time.Time
			if rows.Scan(&id, &title, &inType, &srcID, &srcURL, &segSec, &status, &shotCount, &startedAt, &finishedAt, &activeDurMs, &creAt, &updAt) == nil {
				items = append(items, map[string]any{
					"id": id, "title": title, "input_type": inType, "source_asset_id": srcID,
					"source_url": srcURL, "target_segment_sec": segSec, "status": status,
					"shot_count": shotCount, "started_at": startedAt, "finished_at": finishedAt,
					"generation_duration_ms": activeDurMs, "created_at": creAt, "updated_at": updAt,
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
		var title, inType, srcID, srcURL, status, histID string
		var segSec int
		var thinkRaw, bibleRaw, sbRaw []byte
		var creAt, updAt time.Time
		err := d.DB.Pool.QueryRow(r.Context(), `
			SELECT d.title, d.input_type, COALESCE(d.source_asset_id,''), d.source_url, d.target_segment_sec,
			       d.status, d.director_thinking, d.character_bible, d.storyboard, d.created_at, d.updated_at,
			       COALESCE((SELECT h.id FROM history_reports h WHERE h.ref_id=d.id AND h.workspace_id=d.workspace_id ORDER BY h.created_at DESC LIMIT 1), '')
			FROM drama_projects d WHERE d.id=$1 AND d.workspace_id=$2
		`, id, claims.WorkspaceID).Scan(&title, &inType, &srcID, &srcURL, &segSec, &status, &thinkRaw, &bibleRaw, &sbRaw, &creAt, &updAt, &histID)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "短剧拆解项目不存在")
			return
		}
		parsed := dramaDecomposeJSON{
			DirectorThinking: unmarshalJSONOr(thinkRaw, map[string]any{}),
			CharacterBible:   unmarshalJSONOr(bibleRaw, []map[string]any{}),
			Storyboard:       unmarshalJSONOr(sbRaw, []map[string]any{}),
		}
		if len(parsed.CharacterBible) > 0 || len(parsed.Storyboard) > 0 || len(parsed.DirectorThinking) > 0 {
			normalizeDramaDecomposePayload(&parsed, title, segSec)
		}
		common.OK(w, map[string]any{
			"id": id, "title": title, "input_type": inType, "source_asset_id": srcID,
			"source_url": srcURL, "target_segment_sec": segSec, "status": status,
			"history_report_id": histID,
			"director_thinking": parsed.DirectorThinking,
			"character_bible":   parsed.CharacterBible,
			"storyboard":        parsed.Storyboard,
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

func generateDramaViewAsset(ctx context.Context, d *common.Deps, workspaceID, userID, projID, srcAssetID, charName, angle, prompt string) (string, string) {
	if d == nil || d.SRVOR == nil || d.Storage == nil || strings.TrimSpace(prompt) == "" {
		return "", ""
	}
	res, err := d.SRVOR.GenerateZImage(ctx, srvor.ZImageRequest{Prompt: prompt, Size: "768x1024", NumInferenceSteps: 9})
	if err != nil || res == nil || len(res.Data) == 0 || strings.TrimSpace(res.Data[0].B64JSON) == "" {
		return "", ""
	}
	rawB64 := strings.TrimSpace(res.Data[0].B64JSON)
	if idx := strings.Index(rawB64, ","); idx >= 0 {
		rawB64 = rawB64[idx+1:]
	}
	imgBytes, err := base64.StdEncoding.DecodeString(rawB64)
	if err != nil || len(imgBytes) == 0 {
		return "", ""
	}
	fname := fmt.Sprintf("drama_%s_%s.png", charName, angle)
	ast, err := registerAssetFromBytes(ctx, d, workspaceID, userID, "image", "drama_character_bible", fname, "image/png", projID, imgBytes, map[string]any{
		"drama_project_id": projID, "character_name": charName, "view_angle": angle,
	})
	if err != nil || ast == nil {
		return "", ""
	}
	if srcAssetID != "" {
		recordAssetLineageEdge(ctx, d, workspaceID, srcAssetID, ast.ID, "drama_character_3view", "", map[string]any{
			"drama_project_id": projID, "character_name": charName, "angle": angle,
		})
	}
	return ast.ID, assetDownloadURL(ast.ID)
}

func matchDramaCharSelection(idx int, ch map[string]any, wantIDs map[string]bool, wantIdx map[int]bool) bool {
	if len(wantIDs) == 0 && len(wantIdx) == 0 {
		return true
	}
	if wantIdx[idx] {
		return true
	}
	id := strFromAny(ch["id"])
	name := strFromAny(ch["name"])
	return (id != "" && wantIDs[id]) || (name != "" && wantIDs[name])
}

func handleImportDramaCharacters(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		projID := strings.TrimSpace(chi.URLParam(r, "id"))
		var projTitle, srcAssetID string
		var bibleRaw []byte
		err := d.DB.Pool.QueryRow(r.Context(), `
			SELECT title, COALESCE(source_asset_id,''), character_bible FROM drama_projects WHERE id=$1 AND workspace_id=$2
		`, projID, claims.WorkspaceID).Scan(&projTitle, &srcAssetID, &bibleRaw)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "短剧拆解项目不存在")
			return
		}
		var req struct {
			CharacterIDs     []string `json:"character_ids"`
			CharacterIndices []int    `json:"character_indices"`
			GenerateImages   bool     `json:"generate_images"`
		}
		_ = common.DecodeJSON(r, &req)
		bible := unmarshalJSONOr(bibleRaw, []map[string]any{})
		if len(bible) == 0 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "当前短剧项目暂无可导入的角色圣经")
			return
		}
		wantIDs, wantIdx := map[string]bool{}, map[int]bool{}
		for _, cid := range req.CharacterIDs {
			if s := strings.TrimSpace(cid); s != "" {
				wantIDs[s] = true
			}
		}
		for _, idx := range req.CharacterIndices {
			wantIdx[idx] = true
		}
		imported := make([]map[string]any, 0)
		for i, ch := range bible {
			if !matchDramaCharSelection(i, ch, wantIDs, wantIdx) {
				continue
			}
			name := defaultClipStr(strFromAny(ch["name"]), fmt.Sprintf("短剧角色_%d", i+1))
			role := defaultClipStr(strFromAny(ch["role"]), "短剧角色")
			overall := defaultClipStr(strFromAny(ch["overall_prompt"]), strFromAny(ch["appearance"]))
			frontP := defaultClipStr(strFromAny(ch["front_view_prompt"]), strFromAny(ch["front_prompt"]))
			sideP := defaultClipStr(strFromAny(ch["side_view_prompt"]), strFromAny(ch["side_prompt"]))
			backP := defaultClipStr(strFromAny(ch["back_view_prompt"]), strFromAny(ch["back_prompt"]))
			variants := make([]map[string]any, 0, 3)
			primaryImgURL := ""
			for _, v := range []struct{ code, lbl, prm string }{
				{"front", "正面视图", frontP}, {"side", "侧面视图", sideP}, {"back", "背面视图", backP},
			} {
				var astID, imgURL string
				if req.GenerateImages {
					astID, imgURL = generateDramaViewAsset(r.Context(), d, claims.WorkspaceID, claims.UserID, projID, srcAssetID, name, v.code, v.prm)
					if primaryImgURL == "" && imgURL != "" {
						primaryImgURL = imgURL
					}
				}
				variants = append(variants, map[string]any{"angle": v.code, "label": v.lbl, "prompt": v.prm, "asset_id": astID, "image_path": imgURL})
			}
			charID := newID("chr")
			meta := map[string]any{"drama_project_id": projID, "drama_title": projTitle, "role": role, "appearance": strFromAny(ch["appearance"]), "costume_props": strFromAny(ch["costume_props"]), "front_view_prompt": frontP, "side_view_prompt": sideP, "back_view_prompt": backP}
			tags := []string{"短剧复刻", role, projTitle}
			if _, iErr := d.DB.Pool.Exec(r.Context(), `
				INSERT INTO character_catalog(id, workspace_id, kind, code, name, category, view_angle, image_path, prompt_zh, tags, meta, is_public, source_type, angle_variants, group_tag, nsfw_flag)
				VALUES($1,$2,'portrait',$3,$4,'短剧三视图角色','三视图',$5,$6,$7::jsonb,$8::jsonb,FALSE,'drama_bible',$9::jsonb,$10,FALSE)
			`, charID, claims.WorkspaceID, "drm_"+projID, name, primaryImgURL, defaultClipStr(overall, frontP), marshalJSON(tags, "[]"), marshalJSON(meta, "{}"), marshalJSON(variants, "[]"), "drama_"+projID); iErr != nil {
				continue
			}
			bible[i]["imported_character_id"] = charID
			imported = append(imported, map[string]any{"id": charID, "name": name, "role": role, "image_path": primaryImgURL, "angle_variants": variants})
		}
		_, _ = d.DB.Pool.Exec(r.Context(), `UPDATE drama_projects SET character_bible=$2::jsonb, updated_at=NOW() WHERE id=$1 AND workspace_id=$3`, projID, marshalJSON(bible, "[]"), claims.WorkspaceID)
		common.OK(w, map[string]any{"drama_project_id": projID, "imported_count": len(imported), "characters": imported})
	}
}
