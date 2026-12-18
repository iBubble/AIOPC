package handlers_admin

import (
	"encoding/json"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

var resValidPromptModalities = map[string]bool{
	"t2i":           true,
	"i2i":           true,
	"video":         true,
	"digital_human": true,
	"music":         true,
}

type resPromptUpsertReq struct {
	Modality        string         `json:"modality"`
	Title           string         `json:"title"`
	Category        string         `json:"category"`
	SubCategory     string         `json:"sub_category"`
	Engine          string         `json:"engine"`
	AspectRatio     string         `json:"aspect_ratio"`
	PromptZH        string         `json:"prompt_zh"`
	PromptEN        string         `json:"prompt_en"`
	Style           string         `json:"style"`
	Lyrics          string         `json:"lyrics"`
	DurationPreset  any            `json:"duration_preset"`
	Mood            string         `json:"mood"`
	Genre           string         `json:"genre"`
	NegativePrompt  string         `json:"negative_prompt"`
	RecommendedLora any            `json:"recommended_lora"`
	Tags            []string       `json:"tags"`
	WorkspaceID     *string        `json:"workspace_id"`
	IsPublic        *bool          `json:"is_public"`
	Enabled         *bool          `json:"enabled"`
	SortOrder       *int           `json:"sort_order"`
	Meta            map[string]any `json:"meta"`
}

func resMergePromptMeta(base map[string]any, req resPromptUpsertReq) (loraStr string, merged map[string]any) {
	merged = map[string]any{}
	for k, v := range base {
		merged[k] = v
	}
	for k, v := range req.Meta {
		merged[k] = v
	}
	switch v := req.RecommendedLora.(type) {
	case string:
		loraStr = strings.TrimSpace(v)
	case map[string]any:
		loraStr = resFirstStr(v, "name", "id")
		merged["recommended_lora_detail"] = v
	}
	if req.SubCategory != "" {
		merged["sub_category"] = strings.TrimSpace(req.SubCategory)
	}
	if req.Engine != "" {
		merged["engine"] = strings.TrimSpace(req.Engine)
	}
	if req.AspectRatio != "" {
		merged["aspect_ratio"] = strings.TrimSpace(req.AspectRatio)
	}
	if req.Style != "" {
		merged["style"] = strings.TrimSpace(req.Style)
	}
	if req.Lyrics != "" {
		merged["lyrics"] = req.Lyrics
	}
	if req.DurationPreset != nil {
		merged["duration_preset"] = req.DurationPreset
	}
	if req.Mood != "" {
		merged["mood"] = strings.TrimSpace(req.Mood)
	}
	if req.Genre != "" {
		merged["genre"] = strings.TrimSpace(req.Genre)
	}
	if req.Enabled != nil {
		merged["enabled"] = *req.Enabled
	}
	if req.SortOrder != nil {
		merged["sort_order"] = *req.SortOrder
	}
	merged["updated_at"] = time.Now().Format(time.RFC3339)
	return loraStr, merged
}

func resFormatPromptItem(id, wsID, mod, title, cat, pzh, pen, neg, lora string, tags []string, meta map[string]any, createdAt time.Time) map[string]any {
	if tags == nil {
		tags = []string{}
	}
	if meta == nil {
		meta = map[string]any{}
	}
	subCat := resFirstStr(meta, "sub_category")
	if subCat == "" {
		subCat = cat
	}
	enabled := true
	if b, ok := meta["enabled"].(bool); ok {
		enabled = b
	}
	out := map[string]any{
		"id":               id,
		"workspace_id":     wsID,
		"modality":         mod,
		"title":            title,
		"category":         cat,
		"sub_category":     subCat,
		"prompt_zh":        pzh,
		"prompt_en":        pen,
		"negative_prompt":  neg,
		"recommended_lora": lora,
		"tags":             tags,
		"is_public":        wsID == "",
		"enabled":          enabled,
		"meta":             meta,
		"created_at":       createdAt,
	}
	for _, k := range []string{"engine", "aspect_ratio", "style", "lyrics", "duration_preset", "mood", "genre", "sort_order", "updated_at"} {
		if v, exists := meta[k]; exists {
			out[k] = v
		}
	}
	return out
}

func resLoadPromptsFallback(d *common.Deps) []map[string]any {
	path := resResolveAssetFile(d, "catalog", "prompt_library.json")
	if path == "" {
		return nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var root struct {
		Categories map[string][]map[string]any `json:"categories"`
		Prompts    []map[string]any            `json:"prompts"`
		Items      []map[string]any            `json:"items"`
	}
	list := make([]map[string]any, 0)
	if json.Unmarshal(raw, &root) == nil {
		for mod, arr := range root.Categories {
			for _, it := range arr {
				if resStr(it["modality"]) == "" {
					it["modality"] = mod
				}
				list = append(list, it)
			}
		}
		list = append(list, root.Prompts...)
		list = append(list, root.Items...)
	}
	for _, it := range list {
		if resStr(it["category"]) == "" {
			it["category"] = resStr(it["sub_category"])
		}
		it["is_public"] = true
		if _, ok := it["enabled"]; !ok {
			it["enabled"] = true
		}
	}
	sort.Slice(list, func(i, j int) bool { return resStr(list[i]["id"]) < resStr(list[j]["id"]) })
	return list
}

func resHandleListPrompts(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		modality := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("modality")))
		category := strings.TrimSpace(r.URL.Query().Get("category"))
		if category == "" {
			category = strings.TrimSpace(r.URL.Query().Get("sub_category"))
		}
		q := strings.TrimSpace(r.URL.Query().Get("q"))
		page, size := resParsePagination(r)
		modCounts := map[string]int{}

		if !resHasDB(d) {
			all := resLoadPromptsFallback(d)
			lowerQ := strings.ToLower(q)
			filtered := make([]map[string]any, 0)
			for _, it := range all {
				m := strings.ToLower(resStr(it["modality"]))
				c := resFirstStr(it, "sub_category", "category")
				if category != "" && c != category && resStr(it["category"]) != category {
					continue
				}
				if lowerQ != "" {
					hay := strings.ToLower(resStr(it["title"]) + " " + resStr(it["prompt_zh"]) + " " + resStr(it["prompt_en"]) + " " + resStr(it["style"]))
					if !strings.Contains(hay, lowerQ) {
						continue
					}
				}
				modCounts[m]++
				if modality != "" && m != modality {
					continue
				}
				filtered = append(filtered, it)
			}
			paged, total := resSlicePage(filtered, page, size)
			common.OK(w, map[string]any{
				"items": paged, "total": total, "page": page, "page_size": size, "modality_counts": modCounts,
			})
			return
		}

		likeQ := ""
		if q != "" {
			likeQ = "%" + q + "%"
		}
		cntRows, err := d.DB.Pool.Query(r.Context(), `
			SELECT LOWER(modality), COUNT(*)
			FROM prompt_templates
			WHERE ($1='' OR category=$1 OR COALESCE(meta->>'sub_category','')=$1)
			  AND ($2='' OR title ILIKE $2 OR prompt_zh ILIKE $2 OR prompt_en ILIKE $2 OR COALESCE(meta->>'style','') ILIKE $2)
			GROUP BY LOWER(modality)
		`, category, likeQ)
		if err == nil {
			for cntRows.Next() {
				var m string
				var cnt int
				if cntRows.Scan(&m, &cnt) == nil {
					modCounts[m] = cnt
				}
			}
			cntRows.Close()
		}

		var total int64
		_ = d.DB.Pool.QueryRow(r.Context(), `
			SELECT COUNT(*)
			FROM prompt_templates
			WHERE ($1='' OR LOWER(modality)=$1)
			  AND ($2='' OR category=$2 OR COALESCE(meta->>'sub_category','')=$2)
			  AND ($3='' OR title ILIKE $3 OR prompt_zh ILIKE $3 OR prompt_en ILIKE $3 OR COALESCE(meta->>'style','') ILIKE $3)
		`, modality, category, likeQ).Scan(&total)

		rows, err := d.DB.Pool.Query(r.Context(), `
			SELECT id, COALESCE(workspace_id,''), modality, title, category, prompt_zh, prompt_en,
			       negative_prompt, recommended_lora, tags, meta, created_at
			FROM prompt_templates
			WHERE ($1='' OR LOWER(modality)=$1)
			  AND ($2='' OR category=$2 OR COALESCE(meta->>'sub_category','')=$2)
			  AND ($3='' OR title ILIKE $3 OR prompt_zh ILIKE $3 OR prompt_en ILIKE $3 OR COALESCE(meta->>'style','') ILIKE $3)
			ORDER BY (workspace_id IS NULL) DESC, created_at DESC
			LIMIT $4 OFFSET $5
		`, modality, category, likeQ, size, (page-1)*size)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询大师提示词列表失败")
			return
		}
		defer rows.Close()

		items := make([]map[string]any, 0)
		for rows.Next() {
			var id, wsID, mod, title, cat, pzh, pen, neg, lora string
			var tagsRaw, metaRaw []byte
			var createdAt time.Time
			if rows.Scan(&id, &wsID, &mod, &title, &cat, &pzh, &pen, &neg, &lora, &tagsRaw, &metaRaw, &createdAt) == nil {
				tags := resJSONOr(tagsRaw, []string{})
				meta := resJSONOr(metaRaw, map[string]any{})
				items = append(items, resFormatPromptItem(id, wsID, mod, title, cat, pzh, pen, neg, lora, tags, meta, createdAt))
			}
		}
		common.OK(w, map[string]any{
			"items": items, "total": total, "page": page, "page_size": size, "modality_counts": modCounts,
		})
	}
}

func resHandleCreatePrompt(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req resPromptUpsertReq
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		mod := strings.ToLower(strings.TrimSpace(req.Modality))
		if !resValidPromptModalities[mod] {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "modality 必须为 t2i / i2i / video / digital_human / music")
			return
		}
		title := strings.TrimSpace(req.Title)
		if title == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "提示词标题 title 不能为空")
			return
		}
		if !resRequireDB(w, d) {
			return
		}
		cat := strings.TrimSpace(req.Category)
		if cat == "" {
			cat = strings.TrimSpace(req.SubCategory)
		}
		if cat == "" {
			cat = "通用"
		}
		loraStr, mergedMeta := resMergePromptMeta(nil, req)
		var wsPtr any
		wsID := ""
		if req.IsPublic != nil && !*req.IsPublic && req.WorkspaceID != nil && strings.TrimSpace(*req.WorkspaceID) != "" {
			wsID = strings.TrimSpace(*req.WorkspaceID)
			wsPtr = wsID
		}
		id := "prm_" + uuid.NewString()[:12]
		now := time.Now()
		_, err := d.DB.Pool.Exec(r.Context(), `
			INSERT INTO prompt_templates(id, workspace_id, modality, title, category, prompt_zh, prompt_en, negative_prompt, recommended_lora, tags, meta, created_at)
			VALUES($1, $2, $3, $4, $5, $6, $7, $8, $9, $10::jsonb, $11::jsonb, $12)
		`, id, wsPtr, mod, title, cat, req.PromptZH, req.PromptEN, req.NegativePrompt, loraStr,
			resMarshalJSON(req.Tags, "[]"), resMarshalJSON(mergedMeta, "{}"), now)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "新增大师提示词失败")
			return
		}
		resRecordAudit(r.Context(), d, r, "prompts.template.create", "prompt_template", id, "新增大师提示词: "+title, map[string]any{"modality": mod, "category": cat})
		common.OK(w, resFormatPromptItem(id, wsID, mod, title, cat, req.PromptZH, req.PromptEN, req.NegativePrompt, loraStr, req.Tags, mergedMeta, now))
	}
}

func resHandleDeletePrompt(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSpace(chi.URLParam(r, "id"))
		if id == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少提示词 ID")
			return
		}
		if !resRequireDB(w, d) {
			return
		}
		tag, err := d.DB.Pool.Exec(r.Context(), `DELETE FROM prompt_templates WHERE id=$1`, id)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "删除大师提示词失败")
			return
		}
		if tag.RowsAffected() == 0 {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "大师提示词不存在")
			return
		}
		resRecordAudit(r.Context(), d, r, "prompts.template.delete", "prompt_template", id, "删除大师提示词: "+id, nil)
		common.OK(w, map[string]any{"deleted": true, "id": id})
	}
}

func resHandleUpdatePrompt(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSpace(chi.URLParam(r, "id"))
		if id == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少提示词 ID")
			return
		}
		var req struct {
			Modality        *string        `json:"modality"`
			Title           *string        `json:"title"`
			Category        *string        `json:"category"`
			SubCategory     *string        `json:"sub_category"`
			Engine          *string        `json:"engine"`
			AspectRatio     *string        `json:"aspect_ratio"`
			PromptZH        *string        `json:"prompt_zh"`
			PromptEN        *string        `json:"prompt_en"`
			Style           *string        `json:"style"`
			Lyrics          *string        `json:"lyrics"`
			DurationPreset  any            `json:"duration_preset"`
			Mood            *string        `json:"mood"`
			Genre           *string        `json:"genre"`
			NegativePrompt  *string        `json:"negative_prompt"`
			RecommendedLora any            `json:"recommended_lora"`
			Tags            []string       `json:"tags"`
			IsPublic        *bool          `json:"is_public"`
			WorkspaceID     *string        `json:"workspace_id"`
			Enabled         *bool          `json:"enabled"`
			SortOrder       *int           `json:"sort_order"`
			Meta            map[string]any `json:"meta"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		if req.Modality != nil {
			m := strings.ToLower(strings.TrimSpace(*req.Modality))
			if !resValidPromptModalities[m] {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "modality 必须为 t2i / i2i / video / digital_human / music")
				return
			}
		}
		if req.Title != nil && strings.TrimSpace(*req.Title) == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "提示词标题 title 不能为空")
			return
		}
		if !resRequireDB(w, d) {
			return
		}
		var wsID, mod, title, cat, pzh, pen, neg, lora string
		var tagsRaw, metaRaw []byte
		var createdAt time.Time
		err := d.DB.Pool.QueryRow(r.Context(), `
			SELECT COALESCE(workspace_id,''), modality, title, category, prompt_zh, prompt_en, negative_prompt, recommended_lora, tags, meta, created_at
			FROM prompt_templates WHERE id=$1
		`, id).Scan(&wsID, &mod, &title, &cat, &pzh, &pen, &neg, &lora, &tagsRaw, &metaRaw, &createdAt)
		if err != nil {
			if resIsNoRows(err) {
				common.Error(w, http.StatusNotFound, common.CodeNotFound, "大师提示词不存在")
				return
			}
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询大师提示词失败")
			return
		}
		tags := resJSONOr(tagsRaw, []string{})
		meta := resJSONOr(metaRaw, map[string]any{})
		if req.Modality != nil {
			mod = strings.ToLower(strings.TrimSpace(*req.Modality))
		}
		if req.Title != nil {
			title = strings.TrimSpace(*req.Title)
		}
		if req.Category != nil {
			cat = strings.TrimSpace(*req.Category)
		}
		if req.SubCategory != nil {
			meta["sub_category"] = strings.TrimSpace(*req.SubCategory)
		}
		if req.PromptZH != nil {
			pzh = *req.PromptZH
		}
		if req.PromptEN != nil {
			pen = *req.PromptEN
		}
		if req.NegativePrompt != nil {
			neg = *req.NegativePrompt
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
		}
		upReq := resPromptUpsertReq{
			DurationPreset: req.DurationPreset, RecommendedLora: req.RecommendedLora,
			Enabled: req.Enabled, SortOrder: req.SortOrder, Meta: req.Meta,
		}
		for k, ptr := range map[string]*string{
			"engine": req.Engine, "aspect_ratio": req.AspectRatio, "style": req.Style,
			"lyrics": req.Lyrics, "mood": req.Mood, "genre": req.Genre,
		} {
			if ptr != nil {
				meta[k] = strings.TrimSpace(*ptr)
			}
		}
		newLora, mergedMeta := resMergePromptMeta(meta, upReq)
		if req.RecommendedLora != nil {
			lora = newLora
		}
		var wsPtr any
		if wsID != "" {
			wsPtr = wsID
		}
		_, err = d.DB.Pool.Exec(r.Context(), `
			UPDATE prompt_templates
			SET workspace_id=$2, modality=$3, title=$4, category=$5, prompt_zh=$6, prompt_en=$7,
			    negative_prompt=$8, recommended_lora=$9, tags=$10::jsonb, meta=$11::jsonb
			WHERE id=$1
		`, id, wsPtr, mod, title, cat, pzh, pen, neg, lora, resMarshalJSON(tags, "[]"), resMarshalJSON(mergedMeta, "{}"))
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "更新大师提示词失败")
			return
		}
		resRecordAudit(r.Context(), d, r, "prompts.template.update", "prompt_template", id, "更新大师提示词: "+title, map[string]any{"modality": mod})
		common.OK(w, resFormatPromptItem(id, wsID, mod, title, cat, pzh, pen, neg, lora, tags, mergedMeta, createdAt))
	}
}
