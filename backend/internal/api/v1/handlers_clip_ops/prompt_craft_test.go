package handlers_clip_ops

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestPromptCraftCatalogAndMasterCategories(t *testing.T) {
	deps, tok := buildTestDeps(t, "", "")
	r := chi.NewRouter()
	RegisterRoutes(r, deps)

	// 1. 全量技法检索与 7 大域分布统计
	reqAll := httptest.NewRequest(http.MethodGet, "/prompt-library/craft?page=1&page_size=24", nil)
	reqAll.Header.Set("Authorization", "Bearer "+tok)
	recAll := httptest.NewRecorder()
	r.ServeHTTP(recAll, reqAll)
	if recAll.Code != http.StatusOK {
		t.Fatalf("GET /prompt-library/craft 期望 200，实际 %d: %s", recAll.Code, recAll.Body.String())
	}
	var resAll struct {
		Data struct {
			Items        []map[string]any `json:"items"`
			Total        int              `json:"total"`
			DomainCounts map[string]int   `json:"domain_counts"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recAll.Body.Bytes(), &resAll); err != nil {
		t.Fatalf("解析响应失败: %v", err)
	}
	if resAll.Data.Total < 500 || resAll.Data.DomainCounts["emotion_arc"] != 32 || resAll.Data.DomainCounts["expression"] != 101 {
		t.Fatalf("技法库数量不符合预期: total=%d counts=%+v", resAll.Data.Total, resAll.Data.DomainCounts)
	}

	// 2. 按 domain + module + 关键词过滤
	reqFilter := httptest.NewRequest(http.MethodGet, "/prompt-library/craft?domain=expression&module=digital-human&q=Smile", nil)
	reqFilter.Header.Set("Authorization", "Bearer "+tok)
	recFilter := httptest.NewRecorder()
	r.ServeHTTP(recFilter, reqFilter)
	if recFilter.Code != http.StatusOK {
		t.Fatalf("过滤技法失败: %d", recFilter.Code)
	}
	var resFilter struct {
		Data struct {
			Items []map[string]any `json:"items"`
			Total int              `json:"total"`
		} `json:"data"`
	}
	_ = json.Unmarshal(recFilter.Body.Bytes(), &resFilter)
	if resFilter.Data.Total == 0 || len(resFilter.Data.Items) == 0 {
		t.Fatalf("Smile 过滤未命中结果")
	}

	// 3. 单条详情及 404 校验
	reqDet := httptest.NewRequest(http.MethodGet, "/prompt-library/craft/craft_arc_001", nil)
	reqDet.Header.Set("Authorization", "Bearer "+tok)
	recDet := httptest.NewRecorder()
	r.ServeHTTP(recDet, reqDet)
	if recDet.Code != http.StatusOK {
		t.Fatalf("GET /prompt-library/craft/craft_arc_001 期望 200，实际 %d", recDet.Code)
	}
	req404 := httptest.NewRequest(http.MethodGet, "/prompt-library/craft/not_exist_id", nil)
	req404.Header.Set("Authorization", "Bearer "+tok)
	rec404 := httptest.NewRecorder()
	r.ServeHTTP(rec404, req404)
	if rec404.Code != http.StatusNotFound {
		t.Fatalf("不存在技法期望 404，实际 %d", rec404.Code)
	}

	// 4. 大师提示词库扩充至 >=140 条并返回 categories_by_modality
	reqPrm := httptest.NewRequest(http.MethodGet, "/prompt-library/prompts?page=1&page_size=20", nil)
	reqPrm.Header.Set("Authorization", "Bearer "+tok)
	recPrm := httptest.NewRecorder()
	r.ServeHTTP(recPrm, reqPrm)
	if recPrm.Code != http.StatusOK {
		t.Fatalf("GET /prompt-library/prompts 失败: %d", recPrm.Code)
	}
	var prmRes struct {
		Data struct {
			Total                int                       `json:"total"`
			CategoriesByModality map[string]map[string]int `json:"categories_by_modality"`
		} `json:"data"`
	}
	_ = json.Unmarshal(recPrm.Body.Bytes(), &prmRes)
	if prmRes.Data.Total < 140 || prmRes.Data.CategoriesByModality["t2i"]["东方美学电影"] < 9 || prmRes.Data.CategoriesByModality["video"]["微表情表演"] == 0 {
		t.Fatalf("大师提示词扩展分类验证失败: total=%d cats=%+v", prmRes.Data.Total, prmRes.Data.CategoriesByModality)
	}
}
