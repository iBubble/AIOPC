package handlers_admin

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

var resValidScriptKinds = map[string]bool{
	"template":       true,
	"benchmark_work": true,
	"generated":      true,
}

func resLoadDirectorScriptsFallback(d *common.Deps) []map[string]any {
	path := resResolveAssetFile(d, "catalog", "director_scripts.json")
	if path == "" {
		return nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var cat struct {
		Scripts []map[string]any `json:"scripts"`
	}
	if json.Unmarshal(raw, &cat) != nil {
		return nil
	}
	for _, sc := range cat.Scripts {
		sc["script_kind"] = "template"
		sc["is_public"] = true
		if sc["total_duration_sec"] == nil && sc["duration_s"] != nil {
			sc["total_duration_sec"] = sc["duration_s"]
		}
	}
	return cat.Scripts
}

func resHandleListDirectorScripts(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		kind := strings.TrimSpace(r.URL.Query().Get("script_kind"))
		category := strings.TrimSpace(r.URL.Query().Get("category"))
		q := strings.TrimSpace(r.URL.Query().Get("q"))
		page, size := resParsePagination(r)

		if !resHasDB(d) {
			all := resLoadDirectorScriptsFallback(d)
			lowerQ := strings.ToLower(q)
			filtered := make([]map[string]any, 0, len(all))
			for _, it := range all {
				if kind != "" && resStr(it["script_kind"]) != kind {
					continue
				}
				if category != "" && resStr(it["category"]) != category {
					continue
				}
				if lowerQ != "" {
					hay := strings.ToLower(resStr(it["title"]) + " " + resStr(it["category"]) + " " + resStr(it["hook_strategy"]))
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
			SELECT COUNT(*) FROM director_scripts
			WHERE ($1='' OR script_kind=$1)
			  AND ($2='' OR category=$2)
			  AND ($3='' OR title ILIKE $3 OR category ILIKE $3 OR hook_strategy ILIKE $3)
		`, kind, category, likeQ).Scan(&total)

		rows, err := d.DB.Pool.Query(r.Context(), `
			SELECT id, COALESCE(workspace_id,''), script_kind, title, category, production_template,
			       creative_strategy, total_duration_sec, segment_duration_sec, aspect_ratio, h3_mode,
			       hook_strategy, asset_bible, segments, raw_markdown, tags, created_at, updated_at
			FROM director_scripts
			WHERE ($1='' OR script_kind=$1)
			  AND ($2='' OR category=$2)
			  AND ($3='' OR title ILIKE $3 OR category ILIKE $3 OR hook_strategy ILIKE $3)
			ORDER BY (workspace_id IS NULL) DESC, updated_at DESC
			LIMIT $4 OFFSET $5
		`, kind, category, likeQ, size, (page-1)*size)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询导演分镜模板失败")
			return
		}
		defer rows.Close()

		items := make([]map[string]any, 0)
		for rows.Next() {
			var id, wsID, sk, title, cat, prodTpl, strat, ratio, h3, hook, md string
			var totalDur, segDur int
			var bibleRaw, segsRaw, tagsRaw []byte
			var createdAt, updatedAt time.Time
			if rows.Scan(&id, &wsID, &sk, &title, &cat, &prodTpl, &strat, &totalDur, &segDur, &ratio, &h3, &hook,
				&bibleRaw, &segsRaw, &md, &tagsRaw, &createdAt, &updatedAt) == nil {
				items = append(items, map[string]any{
					"id": id, "workspace_id": wsID, "script_kind": sk, "title": title,
					"category": cat, "production_template": prodTpl, "creative_strategy": strat,
					"total_duration_sec": totalDur, "segment_duration_sec": segDur,
					"aspect_ratio": ratio, "h3_mode": h3, "hook_strategy": hook,
					"asset_bible":  resJSONOr(bibleRaw, map[string]any{}),
					"segments":     resJSONOr(segsRaw, []any{}),
					"raw_markdown": md,
					"tags":         resJSONOr(tagsRaw, []string{}),
					"is_public":    wsID == "",
					"created_at":   createdAt, "updated_at": updatedAt,
				})
			}
		}
		common.OK(w, common.PageData{Items: items, Total: total, Page: page, PageSize: size})
	}
}

func resHandleCreateDirectorScript(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			WorkspaceID        *string        `json:"workspace_id"`
			IsPublic           *bool          `json:"is_public"`
			ScriptKind         string         `json:"script_kind"`
			Title              string         `json:"title"`
			Category           string         `json:"category"`
			ProductionTemplate string         `json:"production_template"`
			CreativeStrategy   string         `json:"creative_strategy"`
			TotalDurationSec   int            `json:"total_duration_sec"`
			SegmentDurationSec int            `json:"segment_duration_sec"`
			AspectRatio        string         `json:"aspect_ratio"`
			H3Mode             string         `json:"h3_mode"`
			HookStrategy       string         `json:"hook_strategy"`
			AssetBible         map[string]any `json:"asset_bible"`
			Segments           []any          `json:"segments"`
			RawMarkdown        string         `json:"raw_markdown"`
			Tags               []string       `json:"tags"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		title := strings.TrimSpace(req.Title)
		if title == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "分镜剧本标题 title 不能为空")
			return
		}
		sk := strings.TrimSpace(req.ScriptKind)
		if sk == "" {
			sk = "template"
		}
		if !resValidScriptKinds[sk] {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "script_kind 必须为 template / benchmark_work / generated")
			return
		}
		if req.SegmentDurationSec < 0 || req.SegmentDurationSec > 30 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "segment_duration_sec 取值范围需在 1..30 秒")
			return
		}
		if !resRequireDB(w, d) {
			return
		}
		totalDur := req.TotalDurationSec
		if totalDur <= 0 {
			totalDur = 20
		}
		segDur := req.SegmentDurationSec
		if segDur <= 0 {
			segDur = 10
		}
		ratio := strings.TrimSpace(req.AspectRatio)
		if ratio == "" {
			ratio = "9:16"
		}
		h3 := strings.TrimSpace(req.H3Mode)
		if h3 == "" {
			h3 = "t2va"
		}
		var wsPtr any
		wsID := ""
		if req.IsPublic != nil && !*req.IsPublic && req.WorkspaceID != nil && strings.TrimSpace(*req.WorkspaceID) != "" {
			wsID = strings.TrimSpace(*req.WorkspaceID)
			wsPtr = wsID
		}
		id := "dir_" + uuid.NewString()[:12]
		now := time.Now()
		_, err := d.DB.Pool.Exec(r.Context(), `
			INSERT INTO director_scripts(
				id, workspace_id, script_kind, title, category, production_template, creative_strategy,
				total_duration_sec, segment_duration_sec, aspect_ratio, h3_mode, hook_strategy,
				asset_bible, segments, raw_markdown, tags, created_at, updated_at
			) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13::jsonb,$14::jsonb,$15,$16::jsonb,$17,$17)
		`, id, wsPtr, sk, title, strings.TrimSpace(req.Category), strings.TrimSpace(req.ProductionTemplate),
			strings.TrimSpace(req.CreativeStrategy), totalDur, segDur, ratio, h3, req.HookStrategy,
			resMarshalJSON(req.AssetBible, "{}"), resMarshalJSON(req.Segments, "[]"), req.RawMarkdown,
			resMarshalJSON(req.Tags, "[]"), now)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "新增导演分镜模板失败")
			return
		}
		resRecordAudit(r.Context(), d, r, "prompts.script.create", "director_script", id, "新增分镜模板: "+title, map[string]any{"script_kind": sk})
		common.OK(w, map[string]any{
			"id": id, "workspace_id": wsID, "script_kind": sk, "title": title,
			"category": req.Category, "production_template": req.ProductionTemplate, "creative_strategy": req.CreativeStrategy,
			"total_duration_sec": totalDur, "segment_duration_sec": segDur, "aspect_ratio": ratio, "h3_mode": h3,
			"hook_strategy": req.HookStrategy, "asset_bible": req.AssetBible, "segments": req.Segments,
			"raw_markdown": req.RawMarkdown, "tags": req.Tags, "is_public": wsID == "", "created_at": now, "updated_at": now,
		})
	}
}

func resHandleDeleteDirectorScript(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSpace(chi.URLParam(r, "id"))
		if id == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少分镜模板 ID")
			return
		}
		if !resRequireDB(w, d) {
			return
		}
		tag, err := d.DB.Pool.Exec(r.Context(), `DELETE FROM director_scripts WHERE id=$1`, id)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "删除导演分镜模板失败")
			return
		}
		if tag.RowsAffected() == 0 {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "导演分镜模板不存在")
			return
		}
		resRecordAudit(r.Context(), d, r, "prompts.script.delete", "director_script", id, "删除分镜模板: "+id, nil)
		common.OK(w, map[string]any{"deleted": true, "id": id})
	}
}

func resHandleUpdateDirectorScript(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSpace(chi.URLParam(r, "id"))
		if id == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少分镜模板 ID")
			return
		}
		var req struct {
			WorkspaceID        *string        `json:"workspace_id"`
			IsPublic           *bool          `json:"is_public"`
			ScriptKind         *string        `json:"script_kind"`
			Title              *string        `json:"title"`
			Category           *string        `json:"category"`
			ProductionTemplate *string        `json:"production_template"`
			CreativeStrategy   *string        `json:"creative_strategy"`
			TotalDurationSec   *int           `json:"total_duration_sec"`
			SegmentDurationSec *int           `json:"segment_duration_sec"`
			AspectRatio        *string        `json:"aspect_ratio"`
			H3Mode             *string        `json:"h3_mode"`
			HookStrategy       *string        `json:"hook_strategy"`
			AssetBible         map[string]any `json:"asset_bible"`
			Segments           []any          `json:"segments"`
			RawMarkdown        *string        `json:"raw_markdown"`
			Tags               []string       `json:"tags"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		if req.Title != nil && strings.TrimSpace(*req.Title) == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "分镜剧本标题 title 不能为空")
			return
		}
		if req.ScriptKind != nil && !resValidScriptKinds[strings.TrimSpace(*req.ScriptKind)] {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "script_kind 必须为 template / benchmark_work / generated")
			return
		}
		if req.SegmentDurationSec != nil && (*req.SegmentDurationSec <= 0 || *req.SegmentDurationSec > 30) {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "segment_duration_sec 取值范围需在 1..30 秒")
			return
		}
		if !resRequireDB(w, d) {
			return
		}
		var wsID, sk, title, cat, prodTpl, strat, ratio, h3, hook, md string
		var totalDur, segDur int
		var bibleRaw, segsRaw, tagsRaw []byte
		var createdAt time.Time
		err := d.DB.Pool.QueryRow(r.Context(), `
			SELECT COALESCE(workspace_id,''), script_kind, title, category, production_template, creative_strategy,
			       total_duration_sec, segment_duration_sec, aspect_ratio, h3_mode, hook_strategy,
			       asset_bible, segments, raw_markdown, tags, created_at
			FROM director_scripts WHERE id=$1
		`, id).Scan(&wsID, &sk, &title, &cat, &prodTpl, &strat, &totalDur, &segDur, &ratio, &h3, &hook,
			&bibleRaw, &segsRaw, &md, &tagsRaw, &createdAt)
		if err != nil {
			if resIsNoRows(err) {
				common.Error(w, http.StatusNotFound, common.CodeNotFound, "导演分镜模板不存在")
				return
			}
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询导演分镜模板失败")
			return
		}
		bible := resJSONOr(bibleRaw, map[string]any{})
		segs := resJSONOr(segsRaw, []any{})
		tags := resJSONOr(tagsRaw, []string{})
		if req.ScriptKind != nil {
			sk = strings.TrimSpace(*req.ScriptKind)
		}
		if req.Title != nil {
			title = strings.TrimSpace(*req.Title)
		}
		if req.Category != nil {
			cat = strings.TrimSpace(*req.Category)
		}
		if req.ProductionTemplate != nil {
			prodTpl = strings.TrimSpace(*req.ProductionTemplate)
		}
		if req.CreativeStrategy != nil {
			strat = strings.TrimSpace(*req.CreativeStrategy)
		}
		if req.TotalDurationSec != nil && *req.TotalDurationSec > 0 {
			totalDur = *req.TotalDurationSec
		}
		if req.SegmentDurationSec != nil {
			segDur = *req.SegmentDurationSec
		}
		if req.AspectRatio != nil && strings.TrimSpace(*req.AspectRatio) != "" {
			ratio = strings.TrimSpace(*req.AspectRatio)
		}
		if req.H3Mode != nil && strings.TrimSpace(*req.H3Mode) != "" {
			h3 = strings.TrimSpace(*req.H3Mode)
		}
		if req.HookStrategy != nil {
			hook = *req.HookStrategy
		}
		if req.AssetBible != nil {
			bible = req.AssetBible
		}
		if req.Segments != nil {
			segs = req.Segments
		}
		if req.RawMarkdown != nil {
			md = *req.RawMarkdown
		}
		if req.Tags != nil {
			tags = req.Tags
		}
		if req.IsPublic != nil {
			if *req.IsPublic {
				wsID = ""
			} else if req.WorkspaceID != nil && strings.TrimSpace(*req.WorkspaceID) != "" {
				wsID = strings.TrimSpace(*req.WorkspaceID)
			}
		} else if req.WorkspaceID != nil {
			wsID = strings.TrimSpace(*req.WorkspaceID)
		}
		var wsPtr any
		if wsID != "" {
			wsPtr = wsID
		}
		_, err = d.DB.Pool.Exec(r.Context(), `
			UPDATE director_scripts
			SET workspace_id=$2, script_kind=$3, title=$4, category=$5, production_template=$6, creative_strategy=$7,
			    total_duration_sec=$8, segment_duration_sec=$9, aspect_ratio=$10, h3_mode=$11, hook_strategy=$12,
			    asset_bible=$13::jsonb, segments=$14::jsonb, raw_markdown=$15, tags=$16::jsonb, updated_at=NOW()
			WHERE id=$1
		`, id, wsPtr, sk, title, cat, prodTpl, strat, totalDur, segDur, ratio, h3, hook,
			resMarshalJSON(bible, "{}"), resMarshalJSON(segs, "[]"), md, resMarshalJSON(tags, "[]"))
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "更新导演分镜模板失败")
			return
		}
		resRecordAudit(r.Context(), d, r, "prompts.script.update", "director_script", id, "更新分镜模板: "+title, map[string]any{"script_kind": sk})
		common.OK(w, map[string]any{
			"id": id, "workspace_id": wsID, "script_kind": sk, "title": title,
			"category": cat, "production_template": prodTpl, "creative_strategy": strat,
			"total_duration_sec": totalDur, "segment_duration_sec": segDur, "aspect_ratio": ratio,
			"h3_mode": h3, "hook_strategy": hook, "asset_bible": bible, "segments": segs,
			"raw_markdown": md, "tags": tags, "is_public": wsID == "", "created_at": createdAt, "updated_at": time.Now(),
		})
	}
}
