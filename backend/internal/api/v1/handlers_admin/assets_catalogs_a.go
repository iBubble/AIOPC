package handlers_admin

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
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

type resGovAuditEntry struct {
	ID               string         `json:"id"`
	OperatorUserID   string         `json:"operator_user_id"`
	OperatorUsername string         `json:"operator_username"`
	Action           string         `json:"action"`
	ResourceType     string         `json:"resource_type"`
	ResourceID       string         `json:"resource_id"`
	Summary          string         `json:"summary"`
	Detail           map[string]any `json:"detail"`
	ClientIP         string         `json:"client_ip"`
	CreatedAt        time.Time      `json:"created_at"`
}

var (
	resMemGovAuditMu sync.RWMutex
	resMemGovAudits  []resGovAuditEntry
)

func resRecordCatalogGovAudit(ctx context.Context, d *common.Deps, r *http.Request, action, resourceType, resourceID, summary string, detail map[string]any) {
	resRecordAudit(ctx, d, r, action, resourceType, resourceID, summary, detail)
	if resHasDB(d) {
		return
	}
	opID, opName := coreOperatorFromRequest(ctx, r)
	if detail == nil {
		detail = map[string]any{}
	}
	resMemGovAuditMu.Lock()
	resMemGovAudits = append([]resGovAuditEntry{{
		ID: "aud_" + uuid.NewString()[:12], OperatorUserID: opID, OperatorUsername: opName,
		Action: action, ResourceType: resourceType, ResourceID: resourceID,
		Summary: summary, Detail: detail, ClientIP: resClientIP(r), CreatedAt: time.Now(),
	}}, resMemGovAudits...)
	if len(resMemGovAudits) > 200 {
		resMemGovAudits = resMemGovAudits[:200]
	}
	resMemGovAuditMu.Unlock()
}

func resQueryCatalogGovAudits(ctx context.Context, d *common.Deps, resourceTypes []string, actionFilter, q string, limit, offset int) ([]resGovAuditEntry, int64) {
	if limit <= 0 {
		limit = 20
	}
	if !resHasDB(d) {
		resMemGovAuditMu.RLock()
		defer resMemGovAuditMu.RUnlock()
		typeSet := map[string]bool{}
		for _, rt := range resourceTypes {
			typeSet[rt] = true
		}
		lowQ := strings.ToLower(strings.TrimSpace(q))
		matched := make([]resGovAuditEntry, 0, len(resMemGovAudits))
		for _, it := range resMemGovAudits {
			if len(typeSet) > 0 && !typeSet[it.ResourceType] {
				continue
			}
			if actionFilter != "" && it.Action != actionFilter {
				continue
			}
			if lowQ != "" && !strings.Contains(strings.ToLower(it.Summary+" "+it.ResourceID+" "+it.Action+" "+it.OperatorUsername), lowQ) {
				continue
			}
			matched = append(matched, it)
		}
		total := int64(len(matched))
		if offset >= len(matched) {
			return []resGovAuditEntry{}, total
		}
		end := min(len(matched), offset+limit)
		return matched[offset:end], total
	}
	likeQ := ""
	if strings.TrimSpace(q) != "" {
		likeQ = "%" + strings.TrimSpace(q) + "%"
	}
	var total int64
	_ = d.DB.Pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM admin_audit_logs
		WHERE (cardinality($1::text[])=0 OR resource_type = ANY($1::text[]))
		  AND ($2='' OR action=$2)
		  AND ($3='' OR summary ILIKE $3 OR resource_id ILIKE $3 OR action ILIKE $3 OR operator_username ILIKE $3)
	`, resourceTypes, actionFilter, likeQ).Scan(&total)
	rows, err := d.DB.Pool.Query(ctx, `
		SELECT id, operator_user_id, operator_username, action, resource_type, resource_id, summary, detail, client_ip, created_at
		FROM admin_audit_logs
		WHERE (cardinality($1::text[])=0 OR resource_type = ANY($1::text[]))
		  AND ($2='' OR action=$2)
		  AND ($3='' OR summary ILIKE $3 OR resource_id ILIKE $3 OR action ILIKE $3 OR operator_username ILIKE $3)
		ORDER BY created_at DESC LIMIT $4 OFFSET $5
	`, resourceTypes, actionFilter, likeQ, limit, offset)
	if err != nil {
		return []resGovAuditEntry{}, 0
	}
	defer rows.Close()
	out := make([]resGovAuditEntry, 0, limit)
	for rows.Next() {
		var it resGovAuditEntry
		var detailRaw []byte
		if rows.Scan(&it.ID, &it.OperatorUserID, &it.OperatorUsername, &it.Action, &it.ResourceType,
			&it.ResourceID, &it.Summary, &detailRaw, &it.ClientIP, &it.CreatedAt) == nil {
			it.Detail = resJSONOr(detailRaw, map[string]any{})
			out = append(out, it)
		}
	}
	return out, total
}

type resRefGalleryMeta struct {
	ID         string   `json:"id"`
	LegacyID   string   `json:"legacy_id,omitempty"`
	RawID      string   `json:"raw_id"`
	Type       string   `json:"type"`
	Kind       string   `json:"kind"`
	Code       string   `json:"code"`
	Name       string   `json:"name"`
	Category   string   `json:"category"`
	Group      string   `json:"group"`
	Color      string   `json:"color"`
	Hair       string   `json:"hair"`
	Section    string   `json:"section"`
	Angle      string   `json:"angle"`
	Tags       []string `json:"tags"`
	RawNSFW    bool     `json:"raw_nsfw_flag"`
	SearchText string   `json:"-"`
}

type resRefGalleryCache struct {
	counts map[string]int
	items  []resRefGalleryMeta
	byID   map[string]resRefGalleryMeta
}

var (
	resRefIdxMu    sync.RWMutex
	resRefIdxPath  string
	resRefIdxMtime int64
	resRefIdxSize  int64
	resRefIdxVal   *resRefGalleryCache
)

func resLoadRefGalleryIndex(d *common.Deps) (*resRefGalleryCache, error) {
	idxPath := strings.TrimSpace(os.Getenv("OPC_REFERENCE_GALLERY_INDEX"))
	if idxPath == "" {
		idxPath = resResolveAssetFile(d, "catalog", "reference_gallery_index.json")
	}
	if idxPath == "" {
		return nil, fmt.Errorf("未找到 reference_gallery_index.json")
	}
	st, err := os.Stat(idxPath)
	if err != nil {
		return nil, fmt.Errorf("读取参考图库索引失败: %w", err)
	}
	mtime, size := st.ModTime().UnixNano(), st.Size()
	resRefIdxMu.RLock()
	if resRefIdxVal != nil && resRefIdxPath == idxPath && resRefIdxMtime == mtime && resRefIdxSize == size {
		val := resRefIdxVal
		resRefIdxMu.RUnlock()
		return val, nil
	}
	resRefIdxMu.RUnlock()

	raw, err := os.ReadFile(idxPath)
	if err != nil {
		return nil, err
	}
	var parsed struct {
		Counts   map[string]int   `json:"counts"`
		Faces    []map[string]any `json:"faces"`
		Poses    []map[string]any `json:"poses"`
		Costumes []map[string]any `json:"costumes"`
	}
	if err := json.Unmarshal(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf")), &parsed); err != nil {
		return nil, fmt.Errorf("解析 reference_gallery_index.json 失败: %w", err)
	}
	total := len(parsed.Faces) + len(parsed.Poses) + len(parsed.Costumes)
	items := make([]resRefGalleryMeta, 0, total)
	byID := make(map[string]resRefGalleryMeta, total*2)
	addMeta := func(m resRefGalleryMeta) {
		items = append(items, m)
		byID[m.ID] = m
		if m.LegacyID != "" {
			byID[m.LegacyID] = m
		}
		if m.RawID != "" {
			byID[m.RawID] = m
		}
	}
	extractTags := func(v any) []string {
		arr, _ := v.([]any)
		out := make([]string, 0, len(arr))
		for _, item := range arr {
			if s := resStr(item); s != "" {
				out = append(out, s)
			}
		}
		return out
	}
	for _, m := range parsed.Faces {
		nsfw, _ := m["nsfw_flag"].(bool)
		tags := extractTags(m["tags"])
		it := resRefGalleryMeta{
			ID: resStr(m["id"]), RawID: resStr(m["raw_id"]), Type: "face", Kind: "portrait",
			Code: resStr(m["code"]), Name: resStr(m["name"]),
			Category: resFirstStr(m, "section_label", "category"), Section: resStr(m["section"]),
			Hair: resFirstStr(m, "hair_label", "hair"), Angle: "reference", Tags: tags, RawNSFW: nsfw,
		}
		it.SearchText = strings.ToLower(strings.Join([]string{it.ID, it.RawID, it.Code, it.Name, it.Category, it.Hair, strings.Join(tags, " ")}, " "))
		addMeta(it)
	}
	for _, m := range parsed.Poses {
		nsfw, _ := m["nsfw_flag"].(bool)
		tags := extractTags(m["tags"])
		ang := resFirstStr(m, "default_angle")
		if ang == "" {
			ang = "front"
		}
		it := resRefGalleryMeta{
			ID: resStr(m["id"]), LegacyID: resStr(m["legacy_id"]), RawID: resStr(m["raw_id"]), Type: "pose", Kind: "pose",
			Code: resStr(m["code"]), Name: resStr(m["name"]), Category: resStr(m["category"]),
			Group: resFirstStr(m, "group_label", "series_label", "group"), Angle: ang, Tags: tags, RawNSFW: nsfw,
		}
		it.SearchText = strings.ToLower(strings.Join([]string{it.ID, it.LegacyID, it.RawID, it.Code, it.Name, resStr(m["name_en"]), it.Category, it.Group, strings.Join(tags, " ")}, " "))
		addMeta(it)
	}
	for _, m := range parsed.Costumes {
		nsfw, _ := m["nsfw_flag"].(bool)
		tags := extractTags(m["tags"])
		it := resRefGalleryMeta{
			ID: resStr(m["id"]), RawID: resStr(m["raw_id"]), Type: "costume", Kind: "outfit",
			Code: resStr(m["code"]), Name: resStr(m["name"]),
			Category: resFirstStr(m, "category_label", "category"), Group: resFirstStr(m, "group_label", "group"),
			Color: resFirstStr(m, "color_label", "color"), Angle: "reference", Tags: tags, RawNSFW: nsfw,
		}
		it.SearchText = strings.ToLower(strings.Join([]string{it.ID, it.RawID, it.Code, it.Name, it.Category, it.Group, it.Color, resStr(m["main"]), strings.Join(tags, " ")}, " "))
		addMeta(it)
	}
	cache := &resRefGalleryCache{counts: parsed.Counts, items: items, byID: byID}
	resRefIdxMu.Lock()
	resRefIdxPath, resRefIdxMtime, resRefIdxSize, resRefIdxVal = idxPath, mtime, size, cache
	resRefIdxMu.Unlock()
	return cache, nil
}
func resRefGalleryProxyURL(id, angle, variant string) string {
	v := url.Values{}
	v.Set("id", id)
	if angle != "" {
		v.Set("angle", angle)
	}
	v.Set("variant", variant)
	v.Set("inline", "1")
	return "/api/v1/characters/gallery/image?" + v.Encode()
}

func resHandleListReferenceGallery(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		idx, err := resLoadRefGalleryIndex(d)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		q := r.URL.Query()
		typ := strings.ToLower(strings.TrimSpace(q.Get("type")))
		if typ == "" {
			typ = "all"
		}
		nsfwF := strings.ToLower(strings.TrimSpace(q.Get("nsfw")))
		enF := strings.ToLower(strings.TrimSpace(q.Get("enabled")))
		catF := strings.ToLower(strings.TrimSpace(q.Get("category")))
		kw := strings.ToLower(strings.TrimSpace(q.Get("q")))
		page, size := resParsePagination(r)

		settings := common.LoadReferenceGallerySettings(r.Context(), d)
		ovs := common.LoadReferenceGalleryOverrides(r.Context(), d)
		filtered := make([]map[string]any, 0, 128)
		for _, it := range idx.items {
			if typ != "all" && it.Type != typ {
				continue
			}
			en, nsfw, updatedAt := true, it.RawNSFW, ""
			if ov, ok := ovs[it.ID]; ok {
				if ov.Enabled != nil {
					en = *ov.Enabled
				}
				if ov.NsfwFlag != nil {
					nsfw = *ov.NsfwFlag
				}
				updatedAt = ov.UpdatedAt
			}
			if (nsfwF == "1" || nsfwF == "true" || nsfwF == "nsfw") && !nsfw {
				continue
			}
			if (nsfwF == "0" || nsfwF == "false" || nsfwF == "safe") && nsfw {
				continue
			}
			if (enF == "1" || enF == "true") && !en {
				continue
			}
			if (enF == "0" || enF == "false") && en {
				continue
			}
			if catF != "" && !strings.Contains(strings.ToLower(it.Category+" "+it.Group+" "+it.Color+" "+it.Hair), catF) {
				continue
			}
			if kw != "" && !strings.Contains(it.SearchText, kw) {
				continue
			}
			filtered = append(filtered, map[string]any{
				"id": it.ID, "raw_id": it.RawID, "type": it.Type, "kind": it.Kind, "code": it.Code,
				"name": it.Name, "category": it.Category, "group": it.Group, "color": it.Color, "hair": it.Hair,
				"section": it.Section, "tags": it.Tags, "enabled": en, "nsfw_flag": nsfw, "raw_nsfw_flag": it.RawNSFW,
				"updated_at":      updatedAt,
				"proxy_thumb_url": resRefGalleryProxyURL(it.ID, it.Angle, "thumb"),
				"proxy_image_url": resRefGalleryProxyURL(it.ID, it.Angle, "full"),
			})
		}
		paged, total := resSlicePage(filtered, page, size)
		common.OK(w, map[string]any{
			"items": paged, "total": total, "page": page, "page_size": size,
			"settings": settings, "counts": idx.counts,
		})
	}
}

func resHandleGovernReferenceGalleryItem(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rawID := strings.TrimSpace(chi.URLParam(r, "id"))
		if rawID == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少参考图条目 ID")
			return
		}
		var req struct {
			Enabled  *bool  `json:"enabled"`
			NsfwFlag *bool  `json:"nsfw_flag"`
			Reason   string `json:"reason"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		if req.Enabled == nil && req.NsfwFlag == nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请至少提供 enabled 或 nsfw_flag 参数")
			return
		}
		idx, err := resLoadRefGalleryIndex(d)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		meta, ok := idx.byID[rawID]
		if !ok {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "参考图条目不存在")
			return
		}
		ov, err := common.UpsertReferenceGalleryOverride(r.Context(), d, meta.ID, req.Enabled, req.NsfwFlag)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "更新参考图治理状态失败")
			return
		}
		effEn, effNSFW := true, meta.RawNSFW
		if ov.Enabled != nil {
			effEn = *ov.Enabled
		}
		if ov.NsfwFlag != nil {
			effNSFW = *ov.NsfwFlag
		}
		resRecordCatalogGovAudit(r.Context(), d, r, "assets.reference_gallery.update", "reference_gallery_item", meta.ID,
			"治理参考图条目: "+meta.Name, map[string]any{"enabled": effEn, "nsfw_flag": effNSFW, "reason": strings.TrimSpace(req.Reason)})
		common.OK(w, map[string]any{
			"id": meta.ID, "raw_id": meta.RawID, "type": meta.Type, "name": meta.Name,
			"enabled": effEn, "nsfw_flag": effNSFW, "raw_nsfw_flag": meta.RawNSFW, "updated_at": ov.UpdatedAt,
		})
	}
}
func resHandleBatchReferenceGallery(d *common.Deps) http.HandlerFunc {
	valid := map[string]bool{"enable": true, "disable": true, "mark_sensitive": true, "unmark_sensitive": true}
	return func(w http.ResponseWriter, r *http.Request) {
		var req resBatchActionReq
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		ids, msg := resNormalizeBatchIDs(req.IDs)
		if msg != "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, msg)
			return
		}
		action := strings.ToLower(strings.TrimSpace(req.Action))
		if !valid[action] {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "不支持的参考库批量操作: "+action)
			return
		}
		idx, err := resLoadRefGalleryIndex(d)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		foundIDs := make([]string, 0, len(ids))
		missing := make([]string, 0)
		for _, id := range ids {
			if meta, ok := idx.byID[id]; ok {
				foundIDs = append(foundIDs, meta.ID)
			} else {
				missing = append(missing, id)
			}
		}
		if len(foundIDs) > 0 {
			var enPtr, nsfwPtr *bool
			bTrue, bFalse := true, false
			switch action {
			case "enable":
				enPtr = &bTrue
			case "disable":
				enPtr = &bFalse
			case "mark_sensitive":
				nsfwPtr = &bTrue
			case "unmark_sensitive":
				nsfwPtr = &bFalse
			}
			if _, err := common.UpsertReferenceGalleryOverridesBatch(r.Context(), d, foundIDs, enPtr, nsfwPtr); err != nil {
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, "批量更新参考库状态失败")
				return
			}
		}
		resRecordCatalogGovAudit(r.Context(), d, r, "assets.reference_gallery.batch_"+action, "reference_gallery_item",
			fmt.Sprintf("batch(%d)", len(foundIDs)), fmt.Sprintf("批量治理参考图库（%s，%d 项）", action, len(foundIDs)),
			map[string]any{"action": action, "ids": resLimitAuditIDs(foundIDs), "note": strings.TrimSpace(req.Note)})
		common.OK(w, map[string]any{
			"action": action, "affected_ids": foundIDs, "affected_count": len(foundIDs), "not_found_ids": missing,
		})
	}
}

func resHandleUpdateReferenceGallerySettings(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Enabled       *bool `json:"enabled"`
			HideSensitive *bool `json:"hide_sensitive"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		if req.Enabled == nil && req.HideSensitive == nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请至少提供 enabled 或 hide_sensitive")
			return
		}
		cur := common.LoadReferenceGallerySettings(r.Context(), d)
		if req.Enabled != nil {
			cur.Enabled = *req.Enabled
		}
		if req.HideSensitive != nil {
			cur.HideSensitive = *req.HideSensitive
		}
		if err := common.SaveReferenceGallerySettings(r.Context(), d, cur); err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "保存参考图库开关配置失败")
			return
		}
		resRecordCatalogGovAudit(r.Context(), d, r, "settings.reference_gallery.update", "system_settings", "reference_gallery",
			fmt.Sprintf("更新参考图库全局开关 (enabled=%v, hide_sensitive=%v)", cur.Enabled, cur.HideSensitive),
			map[string]any{"enabled": cur.Enabled, "hide_sensitive": cur.HideSensitive})
		common.OK(w, cur)
	}
}
func resLoadDirectorLibraryV2(d *common.Deps) (map[string]any, error) {
	p := resResolveAssetFile(d, "catalog", "director_library_v2.json")
	if p == "" {
		return nil, fmt.Errorf("未找到 director_library_v2.json")
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	var doc map[string]any
	if err := json.Unmarshal(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf")), &doc); err != nil {
		return nil, err
	}
	return doc, nil
}

func resHandleListDirectorStrategiesAdmin(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		doc, err := resLoadDirectorLibraryV2(d)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		kw := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
		filterMaps := func(raw any) []map[string]any {
			arr, _ := raw.([]any)
			out := make([]map[string]any, 0, len(arr))
			for _, item := range arr {
				m, ok := item.(map[string]any)
				if !ok {
					continue
				}
				if kw != "" {
					hay := strings.ToLower(resFirstStr(m, "id", "title") + " " + resFirstStr(m, "summary", "purpose") + " " + resStr(m["category"]))
					if !strings.Contains(hay, kw) {
						continue
					}
				}
				out = append(out, m)
			}
			return out
		}
		adProfiles := filterMaps(doc["adProfiles"])
		templates := filterMaps(doc["templates"])
		works := filterMaps(doc["works"])
		audits, auditTotal := resQueryCatalogGovAudits(r.Context(), d,
			[]string{"director_strategy", "director_script", "director_pack"}, "", kw, 30, 0)
		common.OK(w, map[string]any{
			"principles":  doc["principles"],
			"ad_profiles": adProfiles,
			"templates":   templates,
			"works":       works,
			"counts":      doc["counts"],
			"audit_logs":  audits,
			"audit_total": auditTotal,
		})
	}
}

func resHandleAuditDirectorStrategy(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSpace(chi.URLParam(r, "id"))
		if id == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少导演策略或母版 ID")
			return
		}
		var req struct {
			Status string `json:"status"`
			Note   string `json:"note"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		doc, err := resLoadDirectorLibraryV2(d)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		matchedTitle := ""
		for _, key := range []string{"adProfiles", "templates", "works", "referenceTemplates"} {
			arr, _ := doc[key].([]any)
			for _, item := range arr {
				if m, ok := item.(map[string]any); ok && resStr(m["id"]) == id {
					matchedTitle = resFirstStr(m, "title", "id")
					break
				}
			}
			if matchedTitle != "" {
				break
			}
		}
		if matchedTitle == "" {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "导演策略或母版不存在")
			return
		}
		status := strings.TrimSpace(req.Status)
		if status == "" {
			status = "verified"
		}
		resRecordCatalogGovAudit(r.Context(), d, r, "assets.director_strategy.audit", "director_strategy", id,
			"审计导演策略/母版: "+matchedTitle+" ("+status+")",
			map[string]any{"status": status, "note": strings.TrimSpace(req.Note), "title": matchedTitle})
		common.OK(w, map[string]any{"id": id, "title": matchedTitle, "status": status, "audited": true})
	}
}

func resHandleListCatalogAudits(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		page, size := resParsePagination(r)
		offset := (page - 1) * size
		rt := strings.TrimSpace(r.URL.Query().Get("resource_type"))
		action := strings.TrimSpace(r.URL.Query().Get("action"))
		q := strings.TrimSpace(r.URL.Query().Get("q"))
		var types []string
		if rt != "" && rt != "all" {
			types = []string{rt}
		} else {
			types = []string{
				"reference_gallery_item", "character_catalog",
				"talking_template", "director_strategy", "director_script", "director_pack", "system_settings",
			}
		}
		items, total := resQueryCatalogGovAudits(r.Context(), d, types, action, q, size, offset)
		common.OK(w, common.PageData{Items: items, Total: total, Page: page, PageSize: size})
	}
}

var resOfficialTalking19 = []struct{ id, name, category, renderer, pack string }{
	{"glass-orbit-presenter", "流光环绕口播", "full_motion", "glass-orbit", "glass-orbit-presenter"},
	{"stage-performance", "纵深舞台", "adu_scene", "adu-scene", "stage-performance"},
	{"editorial-performance", "杂志分屏", "adu_scene", "adu-scene", "editorial-performance"},
	{"kinetic-performance", "节拍字效舞台", "adu_scene", "adu-scene", "kinetic-performance"},
	{"paper-balance", "纸面天平", "adu_scene", "adu-scene", "paper-balance"},
	{"classic-performance", "原片节奏", "adu_scene", "adu-scene", "classic-performance"},
	{"paper-ball-performance", "纸面聚合", "adu_scene", "adu-scene", "paper-ball-performance"},
	{"stage-breakdown", "三步拆解舞台", "adu_scene", "adu-scene", "stage-performance"},
	{"editorial-notebook", "图解手记", "adu_scene", "adu-scene", "editorial-performance"},
	{"paper-calendar", "纸页日历", "adu_scene", "adu-scene", "paper-ball-performance"},
	{"kinetic-focus", "镜头聚焦", "adu_scene", "adu-scene", "kinetic-performance"},
	{"continuous-container", "观点收纳盒", "adu_scene", "adu-scene", "continuous-performance"},
	{"podcast-wave", "播客声波", "infographic", "source-scene", "podcast-wave"},
	{"podcast-spectrum", "播客频谱", "infographic", "source-scene", "podcast-spectrum"},
	{"presenter-flow", "制作流程图", "infographic", "source-scene", "presenter-flow"},
	{"presenter-numbers", "数字拆解", "infographic", "source-scene", "presenter-numbers"},
	{"liquid-prism", "液态玻璃 · 棱镜卡", "liquid_glass", "source-scene", "liquid-prism"},
	{"liquid-dock", "液态玻璃 · 悬浮胶囊", "liquid_glass", "source-scene", "liquid-dock"},
	{"translate-zh", "多语言译中", "translate", "translate-zh", "translate-zh"},
}

func resHandleListTalkingOverview(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cat := strings.TrimSpace(r.URL.Query().Get("category"))
		kw := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
		list := make([]map[string]any, 0, 48)
		seen := map[string]bool{}
		for _, t := range resOfficialTalking19 {
			seen[t.id] = true
			list = append(list, map[string]any{
				"id": t.id, "code": t.id, "name": t.name, "category": t.category,
				"renderer": t.renderer, "pack": t.pack, "is_official": true, "template_group": "official",
				"cover_url":              fmt.Sprintf("/output/templates/previews_v2/%s@1.0.0-a.jpg", t.id),
				"preview_vertical_url":   fmt.Sprintf("/output/templates/previews_v2/%s@1.0.0-a.mp4", t.id),
				"preview_horizontal_url": fmt.Sprintf("/output/templates/previews_v2/%s@1.0.0-b.mp4", t.id),
			})
		}
		for _, ext := range resLoadTalkingFallback(d) {
			id := resFirstStr(ext, "id", "code")
			if id == "" || seen[id] {
				continue
			}
			seen[id] = true
			ext["is_official"] = false
			ext["template_group"] = "custom"
			list = append(list, ext)
		}
		filtered := make([]map[string]any, 0, len(list))
		for _, it := range list {
			if cat != "" && cat != "all" && resStr(it["category"]) != cat {
				continue
			}
			if kw != "" && !strings.Contains(strings.ToLower(resStr(it["id"])+" "+resStr(it["name"])+" "+resStr(it["renderer"])+" "+resStr(it["pack"])), kw) {
				continue
			}
			filtered = append(filtered, it)
		}
		audits, auditTotal := resQueryCatalogGovAudits(r.Context(), d, []string{"talking_template"}, "", kw, 30, 0)
		common.OK(w, map[string]any{
			"items": filtered, "total": len(filtered), "official_count": len(resOfficialTalking19),
			"audit_logs": audits, "audit_total": auditTotal,
		})
	}
}

func resHandleAuditTalkingTemplate(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSpace(chi.URLParam(r, "id"))
		if id == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少口播模板 ID")
			return
		}
		var req struct {
			Status string `json:"status"`
			Note   string `json:"note"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		status := strings.TrimSpace(req.Status)
		if status == "" {
			status = "verified"
		}
		resRecordCatalogGovAudit(r.Context(), d, r, "assets.talking_template.audit", "talking_template", id,
			"审计口播模板: "+id+" ("+status+")",
			map[string]any{"status": status, "note": strings.TrimSpace(req.Note)})
		common.OK(w, map[string]any{"id": id, "status": status, "audited": true})
	}
}
