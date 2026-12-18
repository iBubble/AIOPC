package handlers_admin

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

var resValidCharKinds = map[string]bool{"pose": true, "outfit": true, "portrait": true}

func resCharImageURL(imgPath string) string {
	p := strings.TrimSpace(imgPath)
	if p == "" {
		return ""
	}
	return resNormStaticURL(p)
}

func resLoadCharactersFallback(d *common.Deps) []map[string]any {
	files := []struct{ sub, file, kind string }{
		{"characters", "portraits.json", "portrait"},
		{"characters", "outfits.json", "outfit"},
		{"characters", "poses.json", "pose"},
		{"catalog", "pose_structures.json", "pose"},
	}
	out := make([]map[string]any, 0)
	seen := map[string]bool{}
	for _, f := range files {
		p := resResolveAssetFile(d, f.sub, f.file)
		if p == "" {
			continue
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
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
			id := resStr(m["id"])
			if id == "" || seen[f.kind+":"+id] {
				continue
			}
			seen[f.kind+":"+id] = true
			imgPath := resStr(m["image_path"])
			out = append(out, map[string]any{
				"id": id, "kind": f.kind, "code": resStr(m["code"]), "name": resStr(m["name"]),
				"category": resStr(m["category"]), "view_angle": resFirstStr(m, "view_angle", "angle"),
				"color_tone": resStr(m["color_tone"]), "region": resStr(m["region"]),
				"hairstyle": resStr(m["hairstyle"]), "gender": resStr(m["gender"]),
				"image_path": imgPath, "image_url": resCharImageURL(imgPath),
				"svg_path": resStr(m["svg_path"]), "prompt_zh": resFirstStr(m, "prompt_zh", "prompt"),
				"prompt_en": resStr(m["prompt_en"]), "is_public": true, "tags": []string{},
			})
		}
	}
	return out
}

func resHandleListCharacters(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		kind := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("kind")))
		category := strings.TrimSpace(r.URL.Query().Get("category"))
		scope := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("scope")))
		q := strings.TrimSpace(r.URL.Query().Get("q"))
		page, size := resParsePagination(r)

		if !resHasDB(d) {
			all := resLoadCharactersFallback(d)
			lowerQ := strings.ToLower(q)
			filtered := make([]map[string]any, 0)
			for _, it := range all {
				if kind != "" && resStr(it["kind"]) != kind {
					continue
				}
				if category != "" && resStr(it["category"]) != category {
					continue
				}
				if scope == "private" {
					continue
				}
				if lowerQ != "" {
					hay := strings.ToLower(resStr(it["name"]) + " " + resStr(it["code"]) + " " + resStr(it["category"]) + " " + resStr(it["prompt_zh"]))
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
			SELECT COUNT(*) FROM character_catalog
			WHERE ($1='' OR kind=$1)
			  AND ($2='' OR category=$2)
			  AND ($3='' OR ($3='public' AND is_public=TRUE) OR ($3='private' AND is_public=FALSE))
			  AND ($4='' OR name ILIKE $4 OR code ILIKE $4 OR category ILIKE $4 OR prompt_zh ILIKE $4)
		`, kind, category, scope, likeQ).Scan(&total)

		rows, err := d.DB.Pool.Query(r.Context(), `
			SELECT id, COALESCE(workspace_id,''), kind, code, name, category, view_angle, color_tone,
			       region, hairstyle, gender, image_path, svg_path, prompt_zh, prompt_en, tags, is_public, created_at
			FROM character_catalog
			WHERE ($1='' OR kind=$1)
			  AND ($2='' OR category=$2)
			  AND ($3='' OR ($3='public' AND is_public=TRUE) OR ($3='private' AND is_public=FALSE))
			  AND ($4='' OR name ILIKE $4 OR code ILIKE $4 OR category ILIKE $4 OR prompt_zh ILIKE $4)
			ORDER BY is_public DESC, created_at DESC
			LIMIT $5 OFFSET $6
		`, kind, category, scope, likeQ, size, (page-1)*size)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询角色资源库失败")
			return
		}
		defer rows.Close()

		items := make([]map[string]any, 0)
		for rows.Next() {
			var id, wsID, kd, code, name, cat, angle, tone, reg, hair, gender, imgP, svgP, pzh, pen string
			var tagsRaw []byte
			var isPub bool
			var createdAt time.Time
			if rows.Scan(&id, &wsID, &kd, &code, &name, &cat, &angle, &tone, &reg, &hair, &gender,
				&imgP, &svgP, &pzh, &pen, &tagsRaw, &isPub, &createdAt) == nil {
				items = append(items, map[string]any{
					"id": id, "workspace_id": wsID, "kind": kd, "code": code, "name": name,
					"category": cat, "view_angle": angle, "color_tone": tone, "region": reg,
					"hairstyle": hair, "gender": gender, "image_path": imgP, "image_url": resCharImageURL(imgP),
					"svg_path": svgP, "prompt_zh": pzh, "prompt_en": pen,
					"tags": resJSONOr(tagsRaw, []string{}), "is_public": isPub, "created_at": createdAt,
				})
			}
		}
		common.OK(w, common.PageData{Items: items, Total: total, Page: page, PageSize: size})
	}
}

func resHandleCreateCharacter(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Kind        string   `json:"kind"`
			Code        string   `json:"code"`
			Name        string   `json:"name"`
			Category    string   `json:"category"`
			ViewAngle   string   `json:"view_angle"`
			ColorTone   string   `json:"color_tone"`
			Region      string   `json:"region"`
			Hairstyle   string   `json:"hairstyle"`
			Gender      string   `json:"gender"`
			ImagePath   string   `json:"image_path"`
			SVGPath     string   `json:"svg_path"`
			PromptZH    string   `json:"prompt_zh"`
			PromptEN    string   `json:"prompt_en"`
			Tags        []string `json:"tags"`
			IsPublic    *bool    `json:"is_public"`
			WorkspaceID string   `json:"workspace_id"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		kind := strings.ToLower(strings.TrimSpace(req.Kind))
		if !resValidCharKinds[kind] {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "kind 必须为 pose / outfit / portrait")
			return
		}
		name := strings.TrimSpace(req.Name)
		if name == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "角色资产名称 name 不能为空")
			return
		}
		if !resRequireDB(w, d) {
			return
		}
		isPub := true
		if req.IsPublic != nil {
			isPub = *req.IsPublic
		}
		var wsPtr any
		wsID := ""
		if !isPub && strings.TrimSpace(req.WorkspaceID) != "" {
			wsID = strings.TrimSpace(req.WorkspaceID)
			wsPtr = wsID
		}
		id := "chr_" + uuid.NewString()[:12]
		now := time.Now()
		_, err := d.DB.Pool.Exec(r.Context(), `
			INSERT INTO character_catalog(
				id, workspace_id, kind, code, name, category, view_angle, color_tone,
				region, hairstyle, gender, image_path, svg_path, prompt_zh, prompt_en, tags, is_public, created_at
			) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16::jsonb,$17,$18)
		`, id, wsPtr, kind, strings.TrimSpace(req.Code), name, strings.TrimSpace(req.Category),
			strings.TrimSpace(req.ViewAngle), strings.TrimSpace(req.ColorTone), strings.TrimSpace(req.Region),
			strings.TrimSpace(req.Hairstyle), strings.TrimSpace(req.Gender), strings.TrimSpace(req.ImagePath),
			strings.TrimSpace(req.SVGPath), req.PromptZH, req.PromptEN, resMarshalJSON(req.Tags, "[]"), isPub, now)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "新增角色资产失败")
			return
		}
		resRecordAudit(r.Context(), d, r, "assets.character.create", "character_catalog", id, "新增角色资产: "+name, map[string]any{"kind": kind})
		common.OK(w, map[string]any{
			"id": id, "workspace_id": wsID, "kind": kind, "code": req.Code, "name": name,
			"category": req.Category, "view_angle": req.ViewAngle, "color_tone": req.ColorTone,
			"region": req.Region, "hairstyle": req.Hairstyle, "gender": req.Gender,
			"image_path": req.ImagePath, "image_url": resCharImageURL(req.ImagePath), "svg_path": req.SVGPath,
			"prompt_zh": req.PromptZH, "prompt_en": req.PromptEN, "tags": req.Tags, "is_public": isPub, "created_at": now,
		})
	}
}

func resHandleDeleteCharacter(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSpace(chi.URLParam(r, "id"))
		if id == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少角色资产 ID")
			return
		}
		if !resRequireDB(w, d) {
			return
		}
		tag, err := d.DB.Pool.Exec(r.Context(), `DELETE FROM character_catalog WHERE id=$1`, id)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "删除角色资产失败")
			return
		}
		if tag.RowsAffected() == 0 {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "角色资产不存在")
			return
		}
		resRecordAudit(r.Context(), d, r, "assets.character.delete", "character_catalog", id, "删除角色资产: "+id, nil)
		common.OK(w, map[string]any{"deleted": true, "id": id})
	}
}

func resHandleUpdateCharacter(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSpace(chi.URLParam(r, "id"))
		if id == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少角色资产 ID")
			return
		}
		var req struct {
			Kind        *string  `json:"kind"`
			Code        *string  `json:"code"`
			Name        *string  `json:"name"`
			Category    *string  `json:"category"`
			ViewAngle   *string  `json:"view_angle"`
			ColorTone   *string  `json:"color_tone"`
			Region      *string  `json:"region"`
			Hairstyle   *string  `json:"hairstyle"`
			Gender      *string  `json:"gender"`
			ImagePath   *string  `json:"image_path"`
			SVGPath     *string  `json:"svg_path"`
			PromptZH    *string  `json:"prompt_zh"`
			PromptEN    *string  `json:"prompt_en"`
			Tags        []string `json:"tags"`
			IsPublic    *bool    `json:"is_public"`
			WorkspaceID *string  `json:"workspace_id"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		if req.Kind != nil && !resValidCharKinds[strings.ToLower(strings.TrimSpace(*req.Kind))] {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "kind 必须为 pose / outfit / portrait")
			return
		}
		if req.Name != nil && strings.TrimSpace(*req.Name) == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "角色资产名称 name 不能为空")
			return
		}
		if !resRequireDB(w, d) {
			return
		}
		var wsID, kd, code, name, cat, angle, tone, reg, hair, gender, imgP, svgP, pzh, pen string
		var tagsRaw []byte
		var isPub bool
		var createdAt time.Time
		err := d.DB.Pool.QueryRow(r.Context(), `
			SELECT COALESCE(workspace_id,''), kind, code, name, category, view_angle, color_tone,
			       region, hairstyle, gender, image_path, svg_path, prompt_zh, prompt_en, tags, is_public, created_at
			FROM character_catalog WHERE id=$1
		`, id).Scan(&wsID, &kd, &code, &name, &cat, &angle, &tone, &reg, &hair, &gender, &imgP, &svgP, &pzh, &pen, &tagsRaw, &isPub, &createdAt)
		if err != nil {
			if resIsNoRows(err) {
				common.Error(w, http.StatusNotFound, common.CodeNotFound, "角色资产不存在")
				return
			}
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询角色资产失败")
			return
		}
		tags := resJSONOr(tagsRaw, []string{})
		if req.Kind != nil {
			kd = strings.ToLower(strings.TrimSpace(*req.Kind))
		}
		for dst, ptr := range map[*string]*string{
			&code: req.Code, &name: req.Name, &cat: req.Category, &angle: req.ViewAngle,
			&tone: req.ColorTone, &reg: req.Region, &hair: req.Hairstyle, &gender: req.Gender,
			&imgP: req.ImagePath, &svgP: req.SVGPath, &pzh: req.PromptZH, &pen: req.PromptEN,
		} {
			if ptr != nil {
				*dst = strings.TrimSpace(*ptr)
			}
		}
		if req.Tags != nil {
			tags = req.Tags
		}
		if req.IsPublic != nil {
			isPub = *req.IsPublic
			if isPub {
				wsID = ""
			}
		}
		if !isPub && req.WorkspaceID != nil {
			wsID = strings.TrimSpace(*req.WorkspaceID)
		}
		var wsPtr any
		if wsID != "" {
			wsPtr = wsID
		}
		_, err = d.DB.Pool.Exec(r.Context(), `
			UPDATE character_catalog
			SET workspace_id=$2, kind=$3, code=$4, name=$5, category=$6, view_angle=$7, color_tone=$8,
			    region=$9, hairstyle=$10, gender=$11, image_path=$12, svg_path=$13,
			    prompt_zh=$14, prompt_en=$15, tags=$16::jsonb, is_public=$17
			WHERE id=$1
		`, id, wsPtr, kd, code, name, cat, angle, tone, reg, hair, gender, imgP, svgP, pzh, pen, resMarshalJSON(tags, "[]"), isPub)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "更新角色资产失败")
			return
		}
		resRecordAudit(r.Context(), d, r, "assets.character.update", "character_catalog", id, "更新角色资产: "+name, map[string]any{"kind": kd, "is_public": isPub})
		common.OK(w, map[string]any{
			"id": id, "workspace_id": wsID, "kind": kd, "code": code, "name": name,
			"category": cat, "view_angle": angle, "color_tone": tone, "region": reg,
			"hairstyle": hair, "gender": gender, "image_path": imgP, "image_url": resCharImageURL(imgP),
			"svg_path": svgP, "prompt_zh": pzh, "prompt_en": pen, "tags": tags, "is_public": isPub, "created_at": createdAt,
		})
	}
}

var (
	resValidMotionTypes    = map[string]bool{"white_model": true, "depth": true}
	resValidReviewStatuses = map[string]bool{"pending_review": true, "approved": true, "rejected": true}
)

func resFormatMotionItem(id, wsID, name, tType, sType, outAssetID string, longSide, winSec int, status string, chk, meta map[string]any, createdAt, updatedAt time.Time) map[string]any {
	if chk == nil {
		chk = map[string]any{}
	}
	if meta == nil {
		meta = map[string]any{}
	}
	isPub := wsID == "" || sType == "open_dataset" || sType == "builtin"
	if b, ok := meta["is_public"].(bool); ok && wsID == "" {
		isPub = b
	}
	videoURL := ""
	thumbURL := ""
	if outAssetID != "" {
		videoURL = fmt.Sprintf("/api/v1/assets/%s/download?inline=1", outAssetID)
		thumbURL = fmt.Sprintf("/api/v1/assets/%s/download?thumb=1&inline=1", outAssetID)
	}
	if videoURL == "" {
		videoURL = resNormStaticURL(resFirstStr(meta, "video_url", "video_path"))
	}
	if thumbURL == "" {
		thumbURL = resNormStaticURL(resFirstStr(meta, "thumbnail_url", "thumbnail_path"))
	}
	previewURL := resNormStaticURL(resStr(meta["preview_url"]))
	if previewURL == "" {
		previewURL = videoURL
	}
	var durSec any = float64(winSec)
	if v, ok := meta["duration_sec"]; ok && v != nil {
		durSec = v
	}
	return map[string]any{
		"id": id, "workspace_id": wsID, "name": name, "template_type": tType, "source_type": sType,
		"long_side": longSide, "window_sec": winSec, "review_status": status, "is_public": isPub,
		"preview_url": previewURL, "video_url": videoURL, "thumbnail_url": thumbURL,
		"category": resStr(meta["category"]), "duration_sec": durSec,
		"description":      resFirstStr(meta, "description", "prompt_hint"),
		"review_checklist": chk, "meta": meta, "created_at": createdAt, "updated_at": updatedAt,
	}
}

func resLoadMotionsFallback(d *common.Deps) []map[string]any {
	p := resResolveAssetFile(d, "catalog", "motion_templates.json")
	if p == "" {
		return nil
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	var wrap struct {
		Templates []map[string]any `json:"templates"`
	}
	if json.Unmarshal(raw, &wrap) != nil {
		return nil
	}
	for _, it := range wrap.Templates {
		it["is_public"] = true
		if vp := resFirstStr(it, "video_url", "video_path"); vp != "" {
			it["video_url"] = resNormStaticURL(vp)
			it["preview_url"] = it["video_url"]
		}
		if tp := resFirstStr(it, "thumbnail_url", "thumbnail_path"); tp != "" {
			it["thumbnail_url"] = resNormStaticURL(tp)
		}
	}
	return wrap.Templates
}

func resHandleListMotions(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tType := strings.TrimSpace(r.URL.Query().Get("template_type"))
		status := strings.TrimSpace(r.URL.Query().Get("review_status"))
		q := strings.TrimSpace(r.URL.Query().Get("q"))
		page, size := resParsePagination(r)

		if !resHasDB(d) {
			all := resLoadMotionsFallback(d)
			lowerQ := strings.ToLower(q)
			filtered := make([]map[string]any, 0)
			for _, it := range all {
				if tType != "" && resStr(it["template_type"]) != tType {
					continue
				}
				if status != "" && resStr(it["review_status"]) != status {
					continue
				}
				if lowerQ != "" && !strings.Contains(strings.ToLower(resStr(it["name"])+" "+resStr(it["category"])+" "+resStr(it["description"])), lowerQ) {
					continue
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
			SELECT COUNT(*) FROM motion_templates
			WHERE ($1='' OR template_type=$1) AND ($2='' OR review_status=$2)
			  AND ($3='' OR name ILIKE $3 OR COALESCE(meta->>'category','') ILIKE $3 OR COALESCE(meta->>'description','') ILIKE $3)
		`, tType, status, likeQ).Scan(&total)

		rows, err := d.DB.Pool.Query(r.Context(), `
			SELECT id, COALESCE(workspace_id,''), name, template_type, source_type, COALESCE(output_asset_id,''),
			       long_side, window_sec, review_status, review_checklist, meta, created_at, updated_at
			FROM motion_templates
			WHERE ($1='' OR template_type=$1) AND ($2='' OR review_status=$2)
			  AND ($3='' OR name ILIKE $3 OR COALESCE(meta->>'category','') ILIKE $3 OR COALESCE(meta->>'description','') ILIKE $3)
			ORDER BY (workspace_id IS NULL) DESC, updated_at DESC
			LIMIT $4 OFFSET $5
		`, tType, status, likeQ, size, (page-1)*size)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询动作白模库失败")
			return
		}
		defer rows.Close()

		items := make([]map[string]any, 0)
		for rows.Next() {
			var id, wsID, name, tt, st, outID, rev string
			var ls, ws int
			var chkRaw, metaRaw []byte
			var createdAt, updatedAt time.Time
			if rows.Scan(&id, &wsID, &name, &tt, &st, &outID, &ls, &ws, &rev, &chkRaw, &metaRaw, &createdAt, &updatedAt) == nil {
				items = append(items, resFormatMotionItem(id, wsID, name, tt, st, outID, ls, ws, rev,
					resJSONOr(chkRaw, map[string]any{}), resJSONOr(metaRaw, map[string]any{}), createdAt, updatedAt))
			}
		}
		common.OK(w, common.PageData{Items: items, Total: total, Page: page, PageSize: size})
	}
}

func resHandleUpdateMotion(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSpace(chi.URLParam(r, "id"))
		if id == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少动作模板 ID")
			return
		}
		var req struct {
			Name         *string        `json:"name"`
			TemplateType *string        `json:"template_type"`
			SourceType   *string        `json:"source_type"`
			LongSide     *int           `json:"long_side"`
			WindowSec    *int           `json:"window_sec"`
			ReviewStatus *string        `json:"review_status"`
			Category     *string        `json:"category"`
			Description  *string        `json:"description"`
			IsPublic     *bool          `json:"is_public"`
			WorkspaceID  *string        `json:"workspace_id"`
			Meta         map[string]any `json:"meta"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		if req.Name != nil && strings.TrimSpace(*req.Name) == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "动作模板名称 name 不能为空")
			return
		}
		if req.TemplateType != nil && !resValidMotionTypes[strings.TrimSpace(*req.TemplateType)] {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "template_type 必须为 white_model / depth")
			return
		}
		if req.ReviewStatus != nil && !resValidReviewStatuses[strings.TrimSpace(*req.ReviewStatus)] {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "review_status 必须为 pending_review / approved / rejected")
			return
		}
		if req.LongSide != nil && *req.LongSide != 512 && *req.LongSide != 768 && *req.LongSide != 1024 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "long_side 仅支持 512 / 768 / 1024")
			return
		}
		if req.WindowSec != nil && (*req.WindowSec <= 0 || *req.WindowSec > 30) {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "window_sec 取值需在 1..30 秒")
			return
		}
		if !resRequireDB(w, d) {
			return
		}
		var wsID, name, tt, st, outID, rev string
		var ls, ws int
		var chkRaw, metaRaw []byte
		var createdAt time.Time
		err := d.DB.Pool.QueryRow(r.Context(), `
			SELECT COALESCE(workspace_id,''), name, template_type, source_type, COALESCE(output_asset_id,''),
			       long_side, window_sec, review_status, review_checklist, meta, created_at
			FROM motion_templates WHERE id=$1
		`, id).Scan(&wsID, &name, &tt, &st, &outID, &ls, &ws, &rev, &chkRaw, &metaRaw, &createdAt)
		if err != nil {
			if resIsNoRows(err) {
				common.Error(w, http.StatusNotFound, common.CodeNotFound, "动作白模不存在")
				return
			}
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询动作白模失败")
			return
		}
		chk := resJSONOr(chkRaw, map[string]any{})
		meta := resJSONOr(metaRaw, map[string]any{})
		if req.Name != nil {
			name = strings.TrimSpace(*req.Name)
		}
		if req.TemplateType != nil {
			tt = strings.TrimSpace(*req.TemplateType)
		}
		if req.SourceType != nil && strings.TrimSpace(*req.SourceType) != "" {
			st = strings.TrimSpace(*req.SourceType)
		}
		if req.LongSide != nil {
			ls = *req.LongSide
		}
		if req.WindowSec != nil {
			ws = *req.WindowSec
		}
		if req.ReviewStatus != nil {
			rev = strings.TrimSpace(*req.ReviewStatus)
		}
		for k, v := range req.Meta {
			meta[k] = v
		}
		if req.Category != nil {
			meta["category"] = strings.TrimSpace(*req.Category)
		}
		if req.Description != nil {
			meta["description"] = strings.TrimSpace(*req.Description)
		}
		if req.IsPublic != nil {
			meta["is_public"] = *req.IsPublic
			if *req.IsPublic {
				wsID = ""
			} else if req.WorkspaceID != nil && strings.TrimSpace(*req.WorkspaceID) != "" {
				wsID = strings.TrimSpace(*req.WorkspaceID)
			}
		}
		var wsPtr any
		if wsID != "" {
			wsPtr = wsID
		}
		now := time.Now()
		_, err = d.DB.Pool.Exec(r.Context(), `
			UPDATE motion_templates
			SET workspace_id=$2, name=$3, template_type=$4, source_type=$5, long_side=$6, window_sec=$7,
			    review_status=$8, meta=$9::jsonb, updated_at=$10
			WHERE id=$1
		`, id, wsPtr, name, tt, st, ls, ws, rev, resMarshalJSON(meta, "{}"), now)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "更新动作白模失败")
			return
		}
		resRecordAudit(r.Context(), d, r, "assets.motion.update", "motion_template", id, "更新动作白模: "+name, map[string]any{"template_type": tt, "review_status": rev})
		common.OK(w, resFormatMotionItem(id, wsID, name, tt, st, outID, ls, ws, rev, chk, meta, createdAt, now))
	}
}

func resHandleReviewMotion(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSpace(chi.URLParam(r, "id"))
		if id == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少动作模板 ID")
			return
		}
		var req struct {
			ReviewStatus string         `json:"review_status"`
			Note         string         `json:"note"`
			Checklist    map[string]any `json:"checklist"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		rev := strings.TrimSpace(req.ReviewStatus)
		if rev != "approved" && rev != "rejected" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "review_status 必须为 approved 或 rejected")
			return
		}
		if !resRequireDB(w, d) {
			return
		}
		var wsID, name, tt, st, outID string
		var ls, ws int
		var chkRaw, metaRaw []byte
		var createdAt time.Time
		err := d.DB.Pool.QueryRow(r.Context(), `
			SELECT COALESCE(workspace_id,''), name, template_type, source_type, COALESCE(output_asset_id,''),
			       long_side, window_sec, review_checklist, meta, created_at
			FROM motion_templates WHERE id=$1
		`, id).Scan(&wsID, &name, &tt, &st, &outID, &ls, &ws, &chkRaw, &metaRaw, &createdAt)
		if err != nil {
			if resIsNoRows(err) {
				common.Error(w, http.StatusNotFound, common.CodeNotFound, "动作白模不存在")
				return
			}
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询动作白模失败")
			return
		}
		chk := resJSONOr(chkRaw, map[string]any{})
		if req.Checklist != nil {
			chk = req.Checklist
		}
		meta := resJSONOr(metaRaw, map[string]any{})
		meta["review_note"] = strings.TrimSpace(req.Note)
		meta["reviewed_at"] = time.Now().Format(time.RFC3339)

		now := time.Now()
		_, err = d.DB.Pool.Exec(r.Context(), `
			UPDATE motion_templates
			SET review_status=$2, review_checklist=$3::jsonb, meta=$4::jsonb, updated_at=$5
			WHERE id=$1
		`, id, rev, resMarshalJSON(chk, "{}"), resMarshalJSON(meta, "{}"), now)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "审核动作白模失败")
			return
		}
		resRecordAudit(r.Context(), d, r, "assets.motion.review", "motion_template", id, "审核动作白模: "+name+" -> "+rev, map[string]any{"review_status": rev, "note": req.Note})
		common.OK(w, resFormatMotionItem(id, wsID, name, tt, st, outID, ls, ws, rev, chk, meta, createdAt, now))
	}
}

func resHandleDeleteMotion(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSpace(chi.URLParam(r, "id"))
		if id == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少动作模板 ID")
			return
		}
		if !resRequireDB(w, d) {
			return
		}
		tag, err := d.DB.Pool.Exec(r.Context(), `DELETE FROM motion_templates WHERE id=$1`, id)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "删除动作白模失败")
			return
		}
		if tag.RowsAffected() == 0 {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "动作白模不存在")
			return
		}
		resRecordAudit(r.Context(), d, r, "assets.motion.delete", "motion_template", id, "删除动作白模: "+id, nil)
		common.OK(w, map[string]any{"deleted": true, "id": id})
	}
}
