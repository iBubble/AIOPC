package handlers_visual

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type characterItem struct {
	ID            string           `json:"id"`
	WorkspaceID   string           `json:"workspace_id,omitempty"`
	Kind          string           `json:"kind"` // pose | outfit | portrait
	Code          string           `json:"code"`
	Name          string           `json:"name"`
	Category      string           `json:"category"`
	ViewAngle     string           `json:"view_angle,omitempty"`
	ColorTone     string           `json:"color_tone,omitempty"`
	Region        string           `json:"region,omitempty"`
	Hairstyle     string           `json:"hairstyle,omitempty"`
	Gender        string           `json:"gender,omitempty"`
	ImagePath     string           `json:"image_path,omitempty"`
	SVGPath       string           `json:"svg_path,omitempty"`
	PromptZH      string           `json:"prompt_zh,omitempty"`
	PromptEN      string           `json:"prompt_en,omitempty"`
	Tags          []string         `json:"tags,omitempty"`
	Meta          map[string]any   `json:"meta,omitempty"`
	SourceType    string           `json:"source_type,omitempty"`
	AngleVariants []map[string]any `json:"angle_variants,omitempty"`
	ColorTag      string           `json:"color_tag,omitempty"`
	GroupTag      string           `json:"group_tag,omitempty"`
	NsfwFlag      bool             `json:"nsfw_flag,omitempty"`
	IsPublic      bool             `json:"is_public"`
}

var memPrivateChars = struct {
	sync.RWMutex
	items map[string]characterItem
}{items: map[string]characterItem{}}

// loadSeedCharacterItems 扫描同步 assets/characters/{portraits,outfits,poses}.json 及 assets/catalog/pose_structures.json。
func loadSeedCharacterItems(d *common.Deps) []characterItem {
	root := resolveAssetsRoot(d)
	out := make([]characterItem, 0, 80)
	seen := map[string]bool{}

	loadCharFile := func(relFile, kind string) {
		raw, err := os.ReadFile(filepath.Join(root, relFile))
		if err != nil {
			return
		}
		var wrap struct {
			Items []map[string]any `json:"items"`
			Poses []map[string]any `json:"poses"`
		}
		var list []map[string]any
		if json.Unmarshal(raw, &wrap) == nil {
			if len(wrap.Items) > 0 {
				list = wrap.Items
			} else if len(wrap.Poses) > 0 {
				list = wrap.Poses
			}
		}
		if len(list) == 0 {
			_ = json.Unmarshal(raw, &list)
		}
		for _, m := range list {
			id := firstNonEmptyStr(m, "id")
			if id == "" || seen[kind+":"+id] {
				continue
			}
			seen[kind+":"+id] = true
			out = append(out, characterItem{
				ID:        id,
				Kind:      kind,
				Code:      firstNonEmptyStr(m, "code"),
				Name:      firstNonEmptyStr(m, "name"),
				Category:  firstNonEmptyStr(m, "category"),
				ViewAngle: firstNonEmptyStr(m, "view_angle", "angle"),
				ColorTone: firstNonEmptyStr(m, "color_tone"),
				Region:    firstNonEmptyStr(m, "region"),
				Hairstyle: firstNonEmptyStr(m, "hairstyle"),
				Gender:    firstNonEmptyStr(m, "gender"),
				ImagePath: firstNonEmptyStr(m, "image_path"),
				SVGPath:   firstNonEmptyStr(m, "svg_path"),
				PromptZH:  firstNonEmptyStr(m, "prompt_zh", "prompt"),
				PromptEN:  firstNonEmptyStr(m, "prompt_en"),
				Meta:      m,
				IsPublic:  true,
			})
		}
	}

	loadCharFile(filepath.Join("characters", "portraits.json"), "portrait")
	loadCharFile(filepath.Join("characters", "outfits.json"), "outfit")
	loadCharFile(filepath.Join("characters", "poses.json"), "pose")
	loadCharFile(filepath.Join("catalog", "pose_structures.json"), "pose")
	return out
}

func handleListCharacters(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		q := r.URL.Query()
		kind := strings.ToLower(strings.TrimSpace(q.Get("kind")))
		keyword := strings.ToLower(strings.TrimSpace(q.Get("q")))
		viewAngle := strings.TrimSpace(q.Get("view_angle"))
		category := strings.TrimSpace(q.Get("category"))
		colorTone := strings.TrimSpace(q.Get("color_tone"))
		region := strings.TrimSpace(q.Get("region"))
		hairstyle := strings.TrimSpace(q.Get("hairstyle"))
		gender := strings.TrimSpace(q.Get("gender"))
		scope := strings.ToLower(strings.TrimSpace(q.Get("scope"))) // all | public | private
		page, size := common.ParsePagination(r)

		all := make([]characterItem, 0, 100)
		seen := map[string]bool{}

		// 1. 读取数据库条目（工作空间私有 + 公共）
		if hasDB(d) {
			rows, err := d.DB.Pool.Query(r.Context(), `
				SELECT id, COALESCE(workspace_id,''), kind, code, name, category, view_angle, color_tone,
				       region, hairstyle, gender, image_path, svg_path, prompt_zh, prompt_en, tags, meta, is_public,
				       COALESCE(source_type,'local'), COALESCE(angle_variants,'[]'::jsonb), COALESCE(color_tag,''), COALESCE(group_tag,''), COALESCE(nsfw_flag,FALSE)
				FROM character_catalog
				WHERE workspace_id IS NULL OR workspace_id=$1
				ORDER BY is_public ASC, created_at DESC
			`, claims.WorkspaceID)
			if err == nil {
				for rows.Next() {
					var it characterItem
					var tagsRaw, metaRaw, varRaw []byte
					if rows.Scan(&it.ID, &it.WorkspaceID, &it.Kind, &it.Code, &it.Name, &it.Category, &it.ViewAngle, &it.ColorTone,
						&it.Region, &it.Hairstyle, &it.Gender, &it.ImagePath, &it.SVGPath, &it.PromptZH, &it.PromptEN, &tagsRaw, &metaRaw, &it.IsPublic,
						&it.SourceType, &varRaw, &it.ColorTag, &it.GroupTag, &it.NsfwFlag) == nil {
						_ = json.Unmarshal(tagsRaw, &it.Tags)
						_ = json.Unmarshal(metaRaw, &it.Meta)
						_ = json.Unmarshal(varRaw, &it.AngleVariants)
						seen[it.Kind+":"+it.ID] = true
						all = append(all, it)
					}
				}
				rows.Close()
			}
		} else {
			memPrivateChars.RLock()
			for _, it := range memPrivateChars.items {
				if it.WorkspaceID == claims.WorkspaceID {
					seen[it.Kind+":"+it.ID] = true
					all = append(all, it)
				}
			}
			memPrivateChars.RUnlock()
		}

		// 2. 合并磁盘资产种子文件（确保实时同步最新 PNG 与 pose_structures）
		for _, seed := range loadSeedCharacterItems(d) {
			if !seen[seed.Kind+":"+seed.ID] {
				seen[seed.Kind+":"+seed.ID] = true
				all = append(all, seed)
			}
		}

		// 3. 多维过滤与 Facet 统计
		filtered := make([]characterItem, 0, len(all))
		facetAngles, facetCats, facetColors, facetRegions, facetHairs := map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}
		for _, it := range all {
			if kind != "" && it.Kind != kind {
				continue
			}
			if it.ViewAngle != "" {
				facetAngles[it.ViewAngle] = true
			}
			if it.Category != "" {
				facetCats[it.Category] = true
			}
			if it.ColorTone != "" {
				facetColors[it.ColorTone] = true
			}
			if it.Region != "" {
				facetRegions[it.Region] = true
			}
			if it.Hairstyle != "" {
				facetHairs[it.Hairstyle] = true
			}
			if scope == "public" && !it.IsPublic {
				continue
			}
			if scope == "private" && it.IsPublic {
				continue
			}
			if viewAngle != "" && !matchCharacterFacet(it.ViewAngle, viewAngle) {
				continue
			}
			if category != "" && !matchCharacterFacet(it.Category, category) {
				continue
			}
			if colorTone != "" && !matchCharacterFacet(it.ColorTone, colorTone) {
				continue
			}
			if region != "" && !matchCharacterFacet(it.Region, region) {
				continue
			}
			if hairstyle != "" && !matchCharacterFacet(it.Hairstyle, hairstyle) {
				continue
			}
			if gender != "" && !matchCharacterFacet(it.Gender, gender) {
				continue
			}
			if keyword != "" {
				hay := strings.ToLower(strings.Join([]string{it.Name, it.Code, it.Category, it.ColorTone, it.Region, it.Hairstyle, it.PromptZH}, " "))
				if !strings.Contains(hay, keyword) {
					continue
				}
			}
			filtered = append(filtered, it)
		}

		total := len(filtered)
		start := (page - 1) * size
		if start > total {
			start = total
		}
		end := min(total, start+size)
		common.OK(w, map[string]any{
			"items":     filtered[start:end],
			"total":     total,
			"page":      page,
			"page_size": size,
			"facets": map[string][]string{
				"view_angles": sortedKeys(facetAngles),
				"categories":  sortedKeys(facetCats),
				"color_tones": sortedKeys(facetColors),
				"regions":     sortedKeys(facetRegions),
				"hairstyles":  sortedKeys(facetHairs),
			},
		})
	}
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func handleCreateCharacter(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		var req struct {
			Kind      string   `json:"kind"` // pose | outfit | portrait
			Code      string   `json:"code"`
			Name      string   `json:"name"`
			Category  string   `json:"category"`
			ViewAngle string   `json:"view_angle"`
			ColorTone string   `json:"color_tone"`
			Region    string   `json:"region"`
			Hairstyle string   `json:"hairstyle"`
			Gender    string   `json:"gender"`
			AssetID   string   `json:"asset_id"`
			ImagePath string   `json:"image_path"`
			PromptZH  string   `json:"prompt_zh"`
			PromptEN  string   `json:"prompt_en"`
			Tags      []string `json:"tags"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		kind := strings.ToLower(strings.TrimSpace(req.Kind))
		if kind != "pose" && kind != "outfit" && kind != "portrait" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "kind 必须为 pose / outfit / portrait")
			return
		}
		if strings.TrimSpace(req.Name) == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "角色资产名称 name 不能为空")
			return
		}
		imgPath := strings.TrimSpace(req.ImagePath)
		if imgPath == "" && strings.TrimSpace(req.AssetID) != "" {
			aid := strings.TrimSpace(req.AssetID)
			if _, _, _, err := resolveAssetRecord(r.Context(), d, claims.WorkspaceID, aid); err == nil {
				imgPath = "/api/v1/assets/" + aid + "/download?inline=1"
			}
		}
		item := characterItem{
			ID: "chr_" + uuid.NewString()[:12], WorkspaceID: claims.WorkspaceID, Kind: kind,
			Code: strings.TrimSpace(req.Code), Name: strings.TrimSpace(req.Name), Category: req.Category,
			ViewAngle: req.ViewAngle, ColorTone: req.ColorTone, Region: req.Region, Hairstyle: req.Hairstyle,
			Gender: req.Gender, ImagePath: imgPath, PromptZH: req.PromptZH, PromptEN: req.PromptEN,
			Tags: req.Tags, IsPublic: false,
		}
		if hasDB(d) {
			tagsB, _ := json.Marshal(item.Tags)
			metaB, _ := json.Marshal(map[string]any{"asset_id": req.AssetID})
			if _, err := d.DB.Pool.Exec(r.Context(), `
				INSERT INTO character_catalog(id, workspace_id, kind, code, name, category, view_angle, color_tone, region, hairstyle, gender, image_path, prompt_zh, prompt_en, tags, meta, is_public)
				VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15::jsonb,$16::jsonb,FALSE)
			`, item.ID, item.WorkspaceID, item.Kind, item.Code, item.Name, item.Category, item.ViewAngle, item.ColorTone,
				item.Region, item.Hairstyle, item.Gender, item.ImagePath, item.PromptZH, item.PromptEN, string(tagsB), string(metaB)); err != nil {
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
				return
			}
		} else {
			memPrivateChars.Lock()
			memPrivateChars.items[item.ID] = item
			memPrivateChars.Unlock()
		}
		common.OK(w, item)
	}
}

func handleDeleteCharacter(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		id := strings.TrimSpace(chi.URLParam(r, "id"))
		if hasDB(d) {
			tag, err := d.DB.Pool.Exec(r.Context(), `
				DELETE FROM character_catalog WHERE id=$1 AND workspace_id=$2 AND is_public=FALSE
			`, id, claims.WorkspaceID)
			if err != nil {
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
				return
			}
			if tag.RowsAffected() == 0 {
				common.Error(w, http.StatusForbidden, common.CodeForbidden, "只能删除当前工作空间自建的私有角色资产（或资产不存在）")
				return
			}
		} else {
			memPrivateChars.Lock()
			it, exists := memPrivateChars.items[id]
			if !exists || it.WorkspaceID != claims.WorkspaceID {
				memPrivateChars.Unlock()
				common.Error(w, http.StatusForbidden, common.CodeForbidden, "只能删除当前工作空间自建的私有角色资产（或资产不存在）")
				return
			}
			delete(memPrivateChars.items, id)
			memPrivateChars.Unlock()
		}
		common.OK(w, map[string]any{"deleted": true, "id": id})
	}
}

var characterFacetSynonyms = map[string][]string{
	"female":   {"female", "女", "女性", "女生", "小姐姐", "女士"},
	"女":        {"female", "女", "女性", "女生"},
	"女性":       {"female", "女", "女性", "女生"},
	"male":     {"male", "男", "男性", "男生", "男士"},
	"男":        {"male", "男", "男性", "男生"},
	"男性":       {"male", "男", "男性", "男生"},
	"黑白灰":      {"黑", "白", "灰", "银", "无彩", "black", "white", "ivory", "grey", "silver"},
	"黑白":       {"黑", "白", "灰", "black", "white", "grey"},
	"大地暖棕":     {"棕", "驼", "卡其", "米", "咖", "大地", "暖棕", "燕麦", "奶油", "brown", "khaki", "beige", "cream"},
	"大地色":      {"棕", "驼", "卡其", "米", "咖", "大地", "brown", "khaki", "beige"},
	"莫兰迪":      {"莫兰迪", "雾霾", "灰蓝", "粉灰", "冷灰", "浅蓝", "浅绿", "淡紫", "薄荷", "lavender", "mint", "grey", "beige"},
	"冷色":       {"蓝", "青", "绿", "紫", "冷", "银", "薄荷", "藏蓝", "blue", "navy", "mint", "green", "olive", "purple", "lavender", "silver"},
	"暖色":       {"红", "橙", "黄", "粉", "金", "暖", "棕", "酒红", "red", "burgundy", "pink", "orange", "yellow", "gold", "brown"},
	"低饱和":      {"浅", "灰", "米", "淡", "莫兰迪", "柔和", "奶油", "象牙", "ivory", "cream", "beige", "grey", "lavender", "mint", "khaki"},
	"高饱和":      {"亮", "红", "宝蓝", "翠绿", "明黄", "鲜", "red", "blue", "green", "yellow", "orange", "purple", "gold"},
	"正面":       {"front", "正面", "正视"},
	"front":    {"front", "正面", "正视"},
	"斜侧":       {"diagonal", "diag", "斜侧", "四分之三", "3/4"},
	"diagonal": {"diagonal", "diag", "斜侧", "四分之三"},
	"侧面":       {"side", "侧面", "侧视", "四分之三"},
	"side":     {"side", "侧面", "侧视"},
	"俯视":       {"high", "俯视", "高角度"},
	"high":     {"high", "俯视", "高角度"},
	"仰视":       {"low", "仰视", "低角度"},
	"low":      {"low", "仰视", "低角度"},
	"背面":       {"back", "背面", "后背"},
	"全身":       {"full", "全身", "full_std", "full_sexy", "标准全身", "性感全身"},
	"半身":       {"half", "upper", "半身", "上半身"},
	"正面特写":     {"front", "closeup", "特写", "正"},
	"短发":       {"short", "短发", "齐耳", "波波", "寸头", "短发干练"},
	"中发":       {"medium", "中发", "及肩", "锁骨发"},
	"中长发":      {"semilong", "中长发", "中长"},
	"长发":       {"long", "长发", "长直", "长卷", "大波浪"},
	"长直发":      {"long", "semilong", "长发", "中长发", "长直", "直发", "黑长直"},
	"长卷发":      {"long", "semilong", "长发", "中长发", "卷发", "波浪", "大波浪", "长卷"},
	"丸子头":      {"丸子", "盘发", "高马尾", "扎发"},
	"春":        {"spring", "春", "春季"},
	"夏":        {"summer", "夏", "夏季"},
	"秋":        {"autumn", "秋", "秋季"},
	"冬":        {"winter", "冬", "冬季"},
	"内衣":       {"lingerie", "inner", "内衣"},
	"泳装":       {"swimwear", "swim", "泳装", "泳衣"},
	"派对":       {"party", "派对", "礼服"},
	"性感":       {"sexy", "full_sexy", "性感", "性感全身"},
	"脸部":       {"face", "脸部"},
	"造型":       {"styling", "造型"},
}

// saveGalleryPrivateCharacter 将 4,070 参考图库选定条目收藏并写入工作空间私有 character_catalog（兼容无库降级）。
func saveGalleryPrivateCharacter(
	ctx context.Context,
	d *common.Deps,
	item characterItem,
	assetID string,
) (characterItem, error) {
	item.ID = "chr_" + uuid.NewString()[:12]
	item.IsPublic = false
	if item.SourceType == "" {
		item.SourceType = "reference_gallery"
	}
	if item.Meta == nil {
		item.Meta = map[string]any{}
	}
	if assetID != "" {
		item.Meta["asset_id"] = assetID
	}
	if hasDB(d) {
		tagsB, _ := json.Marshal(item.Tags)
		metaB, _ := json.Marshal(item.Meta)
		varB, _ := json.Marshal(item.AngleVariants)
		if len(item.AngleVariants) == 0 {
			varB = []byte("[]")
		}
		if _, err := d.DB.Pool.Exec(ctx, `
			INSERT INTO character_catalog(
				id, workspace_id, kind, code, name, category, view_angle, color_tone, region, hairstyle, gender,
				image_path, prompt_zh, prompt_en, tags, meta, is_public, source_type, angle_variants, color_tag, group_tag, nsfw_flag
			) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15::jsonb,$16::jsonb,FALSE,$17,$18::jsonb,$19,$20,$21)
		`, item.ID, item.WorkspaceID, item.Kind, item.Code, item.Name, item.Category, item.ViewAngle, item.ColorTone,
			item.Region, item.Hairstyle, item.Gender, item.ImagePath, item.PromptZH, item.PromptEN, string(tagsB), string(metaB),
			item.SourceType, string(varB), item.ColorTag, item.GroupTag, item.NsfwFlag); err != nil {
			return item, err
		}
		return item, nil
	}
	memPrivateChars.Lock()
	memPrivateChars.items[item.ID] = item
	memPrivateChars.Unlock()
	return item, nil
}

// matchCharacterFacet 支持角色库胶囊筛选的模糊包含匹配与常见同义词映射，避免中英文或复合色系不完全相等导致 0 结果。
func matchCharacterFacet(actual, query string) bool {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return true
	}
	a := strings.ToLower(strings.TrimSpace(actual))
	if a == "" {
		return false
	}
	if a == q || strings.Contains(a, q) || strings.Contains(q, a) {
		return true
	}
	if syns, ok := characterFacetSynonyms[q]; ok {
		for _, tok := range syns {
			if strings.Contains(a, strings.ToLower(tok)) {
				return true
			}
		}
	}
	return false
}
