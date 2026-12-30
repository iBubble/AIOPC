package handlers_clip_ops

import (
	"net/http"
	"strings"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/go-chi/chi/v5"
)

func handleListPromptCraft(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := requireClaims(w, r); !ok {
			return
		}
		page, size := common.ParsePagination(r)
		res := common.SearchPromptCraftItems(r.Context(), d, common.PromptCraftFilter{
			Domain:          r.URL.Query().Get("domain"),
			Category:        fallbackClipStr(r.URL.Query().Get("category"), r.URL.Query().Get("sub_category")),
			Module:          r.URL.Query().Get("module"),
			Query:           r.URL.Query().Get("q"),
			IncludeDisabled: false,
			Page:            page,
			PageSize:        size,
		})
		common.OK(w, res)
	}
}

func handleGetPromptCraft(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := requireClaims(w, r); !ok {
			return
		}
		id := strings.TrimSpace(chi.URLParam(r, "id"))
		item, ok := common.FindPromptCraftByID(r.Context(), d, id)
		if !ok || !item.Enabled {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "技法提示词不存在或已停用")
			return
		}
		common.OK(w, item)
	}
}

func fallbackClipStr(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return strings.TrimSpace(a)
	}
	return strings.TrimSpace(b)
}
