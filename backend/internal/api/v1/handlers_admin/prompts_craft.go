package handlers_admin

import (
	"net/http"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/google/uuid"
)

type resCraftUpsertReq struct {
	Domain            string         `json:"domain"`
	Category          string         `json:"category"`
	SubCategory       string         `json:"sub_category"`
	Title             string         `json:"title"`
	Summary           string         `json:"summary"`
	PromptZH          string         `json:"prompt_zh"`
	PromptEN          string         `json:"prompt_en"`
	NegativePrompt    string         `json:"negative_prompt"`
	ApplicableModules []string       `json:"applicable_modules"`
	Tags              []string       `json:"tags"`
	Meta              map[string]any `json:"meta"`
	Enabled           *bool          `json:"enabled"`
	SortOrder         *int           `json:"sort_order"`
}

func resListPromptCraft(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		page, size := resParsePagination(r)
		res := common.SearchPromptCraftItems(r.Context(), d, common.PromptCraftFilter{
			Domain:          r.URL.Query().Get("domain"),
			Category:        resFirstStr(map[string]any{"a": r.URL.Query().Get("category"), "b": r.URL.Query().Get("sub_category")}, "a", "b"),
			Module:          r.URL.Query().Get("module"),
			Query:           r.URL.Query().Get("q"),
			EnabledFilter:   r.URL.Query().Get("enabled"),
			IncludeDisabled: true,
			Page:            page,
			PageSize:        size,
		})
		common.OK(w, res)
	}
}

func resCreatePromptCraft(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req resCraftUpsertReq
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		dom := strings.ToLower(strings.TrimSpace(req.Domain))
		if _, ok := common.ValidPromptCraftDomains[dom]; !ok {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "非法的技能域 domain")
			return
		}
		title := strings.TrimSpace(req.Title)
		if title == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "技法标题 title 不能为空")
			return
		}
		if !resRequireDB(w, d) {
			return
		}
		cat := strings.TrimSpace(req.Category)
		if cat == "" {
			cat = "通用"
		}
		subCat := strings.TrimSpace(req.SubCategory)
		if subCat == "" {
			subCat = cat
		}
		enabled := true
		if req.Enabled != nil {
			enabled = *req.Enabled
		}
		sortOrder := 100
		if req.SortOrder != nil {
			sortOrder = *req.SortOrder
		}
		mods := req.ApplicableModules
		if mods == nil {
			mods = []string{}
		}
		tags := req.Tags
		if tags == nil {
			tags = []string{}
		}
		meta := req.Meta
		if meta == nil {
			meta = map[string]any{}
		}
		id := "craft_" + uuid.NewString()[:12]
		now := time.Now()
		_, err := d.DB.Pool.Exec(r.Context(), `
			INSERT INTO prompt_craft_items(
				id, workspace_id, domain, category, sub_category, title, summary,
				prompt_zh, prompt_en, negative_prompt, applicable_modules, tags, meta, enabled, sort_order, created_at, updated_at
			)
			VALUES($1, NULL, $2, $3, $4, $5, $6, $7, $8, $9, $10::jsonb, $11::jsonb, $12::jsonb, $13, $14, $15, $15)
		`, id, dom, cat, subCat, title, req.Summary, req.PromptZH, req.PromptEN, req.NegativePrompt,
			resMarshalJSON(mods, "[]"), resMarshalJSON(tags, "[]"), resMarshalJSON(meta, "{}"), enabled, sortOrder, now)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "新增表演/运镜技法失败")
			return
		}
		resRecordAudit(r.Context(), d, r, "prompts.craft.create", "prompt_craft_item", id, "新增技法词条: "+title, map[string]any{"domain": dom, "category": cat})
		common.OK(w, common.PromptCraftItem{
			ID: id, Domain: dom, Category: cat, SubCategory: subCat, Title: title,
			Summary: req.Summary, PromptZH: req.PromptZH, PromptEN: req.PromptEN, NegativePrompt: req.NegativePrompt,
			ApplicableModules: mods, Tags: tags, Meta: meta, Enabled: enabled, SortOrder: sortOrder,
			CreatedAt: &now, UpdatedAt: &now,
		})
	}
}
