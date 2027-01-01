package handlers_admin

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/go-chi/chi/v5"
)

func resUpdatePromptCraft(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSpace(chi.URLParam(r, "id"))
		if id == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少技法 ID")
			return
		}
		var req struct {
			Domain            *string        `json:"domain"`
			Category          *string        `json:"category"`
			SubCategory       *string        `json:"sub_category"`
			Title             *string        `json:"title"`
			Summary           *string        `json:"summary"`
			PromptZH          *string        `json:"prompt_zh"`
			PromptEN          *string        `json:"prompt_en"`
			NegativePrompt    *string        `json:"negative_prompt"`
			ApplicableModules []string       `json:"applicable_modules"`
			Tags              []string       `json:"tags"`
			Meta              map[string]any `json:"meta"`
			Enabled           *bool          `json:"enabled"`
			SortOrder         *int           `json:"sort_order"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		if req.Domain != nil {
			if _, ok := common.ValidPromptCraftDomains[strings.ToLower(strings.TrimSpace(*req.Domain))]; !ok {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "非法的技能域 domain")
				return
			}
		}
		if req.Title != nil && strings.TrimSpace(*req.Title) == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "技法标题 title 不能为空")
			return
		}
		if !resRequireDB(w, d) {
			return
		}
		cur, found := common.FindPromptCraftByID(r.Context(), d, id)
		if !found {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "技法条目不存在")
			return
		}
		if req.Domain != nil {
			cur.Domain = strings.ToLower(strings.TrimSpace(*req.Domain))
		}
		if req.Category != nil {
			cur.Category = strings.TrimSpace(*req.Category)
		}
		if req.SubCategory != nil {
			cur.SubCategory = strings.TrimSpace(*req.SubCategory)
		}
		if req.Title != nil {
			cur.Title = strings.TrimSpace(*req.Title)
		}
		if req.Summary != nil {
			cur.Summary = *req.Summary
		}
		if req.PromptZH != nil {
			cur.PromptZH = *req.PromptZH
		}
		if req.PromptEN != nil {
			cur.PromptEN = *req.PromptEN
		}
		if req.NegativePrompt != nil {
			cur.NegativePrompt = *req.NegativePrompt
		}
		if req.ApplicableModules != nil {
			cur.ApplicableModules = req.ApplicableModules
		}
		if req.Tags != nil {
			cur.Tags = req.Tags
		}
		if req.Meta != nil {
			cur.Meta = req.Meta
		}
		if req.Enabled != nil {
			cur.Enabled = *req.Enabled
		}
		if req.SortOrder != nil {
			cur.SortOrder = *req.SortOrder
		}
		if cur.Meta == nil {
			cur.Meta = map[string]any{}
		}
		cur.Meta["user_edited"] = true
		now := time.Now()
		_, err := d.DB.Pool.Exec(r.Context(), `
			INSERT INTO prompt_craft_items(
				id, workspace_id, domain, category, sub_category, title, summary,
				prompt_zh, prompt_en, negative_prompt, applicable_modules, tags, meta, enabled, sort_order, created_at, updated_at
			)
			VALUES($1, NULL, $2, $3, $4, $5, $6, $7, $8, $9, $10::jsonb, $11::jsonb, $12::jsonb, $13, $14, $15, $15)
			ON CONFLICT (id) DO UPDATE SET
				domain=EXCLUDED.domain, category=EXCLUDED.category, sub_category=EXCLUDED.sub_category,
				title=EXCLUDED.title, summary=EXCLUDED.summary, prompt_zh=EXCLUDED.prompt_zh,
				prompt_en=EXCLUDED.prompt_en, negative_prompt=EXCLUDED.negative_prompt,
				applicable_modules=EXCLUDED.applicable_modules, tags=EXCLUDED.tags,
				meta=EXCLUDED.meta, enabled=EXCLUDED.enabled, sort_order=EXCLUDED.sort_order, updated_at=EXCLUDED.updated_at
		`, id, cur.Domain, cur.Category, cur.SubCategory, cur.Title, cur.Summary,
			cur.PromptZH, cur.PromptEN, cur.NegativePrompt,
			resMarshalJSON(cur.ApplicableModules, "[]"), resMarshalJSON(cur.Tags, "[]"), resMarshalJSON(cur.Meta, "{}"),
			cur.Enabled, cur.SortOrder, now)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "更新技法条目失败")
			return
		}
		cur.UpdatedAt = &now
		resRecordAudit(r.Context(), d, r, "prompts.craft.update", "prompt_craft_item", id, "更新技法词条: "+cur.Title, map[string]any{"domain": cur.Domain})
		common.OK(w, cur)
	}
}

func resDeletePromptCraft(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSpace(chi.URLParam(r, "id"))
		if id == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少技法 ID")
			return
		}
		if !resRequireDB(w, d) {
			return
		}
		tag, err := d.DB.Pool.Exec(r.Context(), `DELETE FROM prompt_craft_items WHERE id=$1`, id)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "删除技法条目失败")
			return
		}
		if tag.RowsAffected() == 0 {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "技法条目不存在")
			return
		}
		resRecordAudit(r.Context(), d, r, "prompts.craft.delete", "prompt_craft_item", id, "删除技法词条: "+id, nil)
		common.OK(w, map[string]any{"deleted": true, "id": id})
	}
}

func resBatchPromptCraft(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Action string   `json:"action"` // enable | disable | delete
			IDs    []string `json:"ids"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		act := strings.ToLower(strings.TrimSpace(req.Action))
		if act != "enable" && act != "disable" && act != "delete" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "action 仅支持 enable / disable / delete")
			return
		}
		if len(req.IDs) == 0 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请至少选择 1 条技法记录")
			return
		}
		if !resRequireDB(w, d) {
			return
		}
		var affected int64
		var err error
		if act == "delete" {
			tag, e := d.DB.Pool.Exec(r.Context(), `DELETE FROM prompt_craft_items WHERE id = ANY($1)`, req.IDs)
			affected, err = tag.RowsAffected(), e
		} else {
			enabled := act == "enable"
			tag, e := d.DB.Pool.Exec(r.Context(), `UPDATE prompt_craft_items SET enabled=$2, updated_at=NOW() WHERE id = ANY($1)`, req.IDs, enabled)
			affected, err = tag.RowsAffected(), e
		}
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "批量操作技法条目失败")
			return
		}
		rawIDs, _ := json.Marshal(req.IDs)
		resRecordAudit(r.Context(), d, r, "prompts.craft.batch", "prompt_craft_item", act, "批量"+act+"技法词条", map[string]any{"count": affected, "ids": string(rawIDs)})
		common.OK(w, map[string]any{"action": act, "affected": affected})
	}
}
