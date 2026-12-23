package handlers_admin

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

var resValidVoiceSources = map[string]bool{
	"system":           true,
	"srvor_voiceclone": true,
	"xtts_local":       true,
	"volc_v3":          true,
	"cloud_clone":      true,
}

func resIsPublicStaticPath(raw string) bool {
	s := strings.TrimSpace(raw)
	if s == "" {
		return false
	}
	lower := strings.ToLower(s)
	return strings.HasPrefix(lower, "http://") ||
		strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(s, "/output/") ||
		strings.HasPrefix(s, "output/") ||
		strings.HasPrefix(s, "/api/")
}

func resFormatVoiceItem(id, wsID, name, src, dialect, lang, remoteID, assetID, samplePath string, dur float64, authOK bool, cloneSt string, meta map[string]any, createdAt, updatedAt time.Time) map[string]any {
	if meta == nil {
		meta = map[string]any{}
	}
	sampleURL := resStr(meta["sample_url"])
	if strings.Contains(sampleURL, "/media/s/") {
		sampleURL = ""
	}
	if sampleURL == "" {
		switch {
		case samplePath != "" && resIsPublicStaticPath(samplePath):
			sampleURL = resNormStaticURL(samplePath)
		case assetID != "":
			sampleURL = fmt.Sprintf("/api/v1/assets/%s/download?inline=1", url.PathEscape(assetID))
		default:
			sampleURL = fmt.Sprintf("/api/v1/voices/%s/sample", url.PathEscape(id))
		}
	}
	return map[string]any{
		"id": id, "workspace_id": wsID, "name": name, "source": src, "dialect": dialect,
		"language": lang, "gender": resStr(meta["gender"]), "remote_voice_id": remoteID,
		"sample_asset_id": assetID, "sample_path": samplePath, "sample_url": sampleURL,
		"duration_sec": dur, "authorized_confirmed": authOK, "clone_status": cloneSt,
		"description": resFirstStr(meta, "description", "style_tag"),
		"is_system":   wsID == "", "is_public": wsID == "",
		"meta": meta, "created_at": createdAt, "updated_at": updatedAt,
	}
}

func resLoadVoicesFallback(d *common.Deps) []map[string]any {
	p := resResolveAssetFile(d, "catalog", "preset_voices.json")
	if p == "" {
		return nil
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	var wrap struct {
		Items  []map[string]any `json:"items"`
		Voices []map[string]any `json:"voices"`
	}
	var list []map[string]any
	if json.Unmarshal(raw, &wrap) == nil {
		if len(wrap.Items) > 0 {
			list = wrap.Items
		} else {
			list = wrap.Voices
		}
	}
	if len(list) == 0 {
		_ = json.Unmarshal(raw, &list)
	}
	for _, it := range list {
		if resStr(it["source"]) == "" {
			it["source"] = "system"
		}
		it["is_system"] = true
		it["is_public"] = true
	}
	return list
}

func resHandleListVoices(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		source := strings.TrimSpace(r.URL.Query().Get("source"))
		dialect := strings.TrimSpace(r.URL.Query().Get("dialect"))
		q := strings.TrimSpace(r.URL.Query().Get("q"))
		page, size := resParsePagination(r)

		if !resHasDB(d) {
			all := resLoadVoicesFallback(d)
			lowerQ := strings.ToLower(q)
			filtered := make([]map[string]any, 0)
			for _, it := range all {
				if source != "" && resStr(it["source"]) != source {
					continue
				}
				if dialect != "" && resStr(it["dialect"]) != dialect {
					continue
				}
				if lowerQ != "" && !strings.Contains(strings.ToLower(resStr(it["name"])+" "+resStr(it["dialect"])+" "+resStr(it["description"])), lowerQ) {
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
			SELECT COUNT(*) FROM voice_profiles
			WHERE ($1='' OR source=$1) AND ($2='' OR dialect=$2)
			  AND ($3='' OR name ILIKE $3 OR dialect ILIKE $3 OR remote_voice_id ILIKE $3)
		`, source, dialect, likeQ).Scan(&total)

		rows, err := d.DB.Pool.Query(r.Context(), `
			SELECT vp.id, COALESCE(vp.workspace_id,''), vp.name, vp.source, vp.dialect, vp.language,
			       vp.remote_voice_id, COALESCE(vp.sample_asset_id,''),
			       COALESCE(NULLIF(vp.sample_path,''), COALESCE(ma.storage_path,'')),
			       vp.duration_sec, vp.authorized_confirmed, vp.clone_status, vp.meta, vp.created_at, vp.updated_at
			FROM voice_profiles vp
			LEFT JOIN media_assets ma ON ma.id = vp.sample_asset_id
			WHERE ($1='' OR vp.source=$1) AND ($2='' OR vp.dialect=$2)
			  AND ($3='' OR vp.name ILIKE $3 OR vp.dialect ILIKE $3 OR vp.remote_voice_id ILIKE $3)
			ORDER BY (vp.workspace_id IS NULL) DESC, vp.created_at DESC
			LIMIT $4 OFFSET $5
		`, source, dialect, likeQ, size, (page-1)*size)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询共享音色库失败")
			return
		}
		defer rows.Close()

		items := make([]map[string]any, 0)
		for rows.Next() {
			var id, wsID, name, src, dial, lang, rID, aID, sPath, cSt string
			var dur float64
			var authOK bool
			var metaRaw []byte
			var createdAt, updatedAt time.Time
			if rows.Scan(&id, &wsID, &name, &src, &dial, &lang, &rID, &aID, &sPath, &dur, &authOK, &cSt, &metaRaw, &createdAt, &updatedAt) == nil {
				items = append(items, resFormatVoiceItem(id, wsID, name, src, dial, lang, rID, aID, sPath, dur, authOK, cSt, resJSONOr(metaRaw, map[string]any{}), createdAt, updatedAt))
			}
		}
		common.OK(w, common.PageData{Items: items, Total: total, Page: page, PageSize: size})
	}
}

func resHandleCreateVoice(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Name                string         `json:"name"`
			Source              string         `json:"source"`
			Dialect             string         `json:"dialect"`
			Language            string         `json:"language"`
			Gender              string         `json:"gender"`
			RemoteVoiceID       string         `json:"remote_voice_id"`
			SamplePath          string         `json:"sample_path"`
			SampleURL           string         `json:"sample_url"`
			DurationSec         float64        `json:"duration_sec"`
			AuthorizedConfirmed *bool          `json:"authorized_confirmed"`
			CloneStatus         string         `json:"clone_status"`
			Description         string         `json:"description"`
			IsPublic            *bool          `json:"is_public"`
			WorkspaceID         string         `json:"workspace_id"`
			Meta                map[string]any `json:"meta"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		name := strings.TrimSpace(req.Name)
		if name == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "音色名称 name 不能为空")
			return
		}
		src := strings.TrimSpace(req.Source)
		if src == "" {
			src = "system"
		}
		if !resValidVoiceSources[src] {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "不支持的音色来源 source: "+src)
			return
		}
		if !resRequireDB(w, d) {
			return
		}
		dialect := strings.TrimSpace(req.Dialect)
		if dialect == "" {
			dialect = "standard"
		}
		lang := strings.TrimSpace(req.Language)
		if lang == "" {
			lang = "zh"
		}
		cSt := strings.TrimSpace(req.CloneStatus)
		if cSt == "" {
			cSt = "ready"
		}
		authOK := true
		if req.AuthorizedConfirmed != nil {
			authOK = *req.AuthorizedConfirmed
		}
		meta := map[string]any{}
		for k, v := range req.Meta {
			meta[k] = v
		}
		if req.Gender != "" {
			meta["gender"] = strings.TrimSpace(req.Gender)
		}
		if req.Description != "" {
			meta["description"] = strings.TrimSpace(req.Description)
		}
		if req.SampleURL != "" {
			meta["sample_url"] = strings.TrimSpace(req.SampleURL)
		}
		var wsPtr any
		wsID := ""
		if req.IsPublic != nil && !*req.IsPublic && strings.TrimSpace(req.WorkspaceID) != "" {
			wsID = strings.TrimSpace(req.WorkspaceID)
			wsPtr = wsID
		}
		id := "vc_" + uuid.NewString()[:12]
		now := time.Now()
		_, err := d.DB.Pool.Exec(r.Context(), `
			INSERT INTO voice_profiles(
				id, workspace_id, name, source, dialect, language, remote_voice_id, sample_path,
				duration_sec, authorized_confirmed, clone_status, meta, created_at, updated_at
			) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12::jsonb,$13,$13)
		`, id, wsPtr, name, src, dialect, lang, strings.TrimSpace(req.RemoteVoiceID), strings.TrimSpace(req.SamplePath),
			req.DurationSec, authOK, cSt, resMarshalJSON(meta, "{}"), now)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "新增共享音色失败")
			return
		}
		resRecordAudit(r.Context(), d, r, "assets.voice.create", "voice_profile", id, "新增共享音色: "+name, map[string]any{"source": src, "dialect": dialect})
		common.OK(w, resFormatVoiceItem(id, wsID, name, src, dialect, lang, req.RemoteVoiceID, "", req.SamplePath, req.DurationSec, authOK, cSt, meta, now, now))
	}
}

func resHandleDeleteVoice(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSpace(chi.URLParam(r, "id"))
		if id == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少音色 ID")
			return
		}
		if !resRequireDB(w, d) {
			return
		}
		tag, err := d.DB.Pool.Exec(r.Context(), `DELETE FROM voice_profiles WHERE id=$1`, id)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "删除共享音色失败")
			return
		}
		if tag.RowsAffected() == 0 {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "共享音色不存在")
			return
		}
		resRecordAudit(r.Context(), d, r, "assets.voice.delete", "voice_profile", id, "删除共享音色: "+id, nil)
		common.OK(w, map[string]any{"deleted": true, "id": id})
	}
}

func resHandleUpdateVoice(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSpace(chi.URLParam(r, "id"))
		if id == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少音色 ID")
			return
		}
		var req struct {
			Name                *string        `json:"name"`
			Source              *string        `json:"source"`
			Dialect             *string        `json:"dialect"`
			Language            *string        `json:"language"`
			Gender              *string        `json:"gender"`
			RemoteVoiceID       *string        `json:"remote_voice_id"`
			SamplePath          *string        `json:"sample_path"`
			SampleURL           *string        `json:"sample_url"`
			DurationSec         *float64       `json:"duration_sec"`
			AuthorizedConfirmed *bool          `json:"authorized_confirmed"`
			CloneStatus         *string        `json:"clone_status"`
			Description         *string        `json:"description"`
			IsPublic            *bool          `json:"is_public"`
			WorkspaceID         *string        `json:"workspace_id"`
			Meta                map[string]any `json:"meta"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		if req.Name != nil && strings.TrimSpace(*req.Name) == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "音色名称 name 不能为空")
			return
		}
		if req.Source != nil && !resValidVoiceSources[strings.TrimSpace(*req.Source)] {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "不支持的音色来源 source")
			return
		}
		if !resRequireDB(w, d) {
			return
		}
		var wsID, name, src, dial, lang, rID, aID, sPath, cSt string
		var dur float64
		var authOK bool
		var metaRaw []byte
		var createdAt time.Time
		err := d.DB.Pool.QueryRow(r.Context(), `
			SELECT COALESCE(workspace_id,''), name, source, dialect, language, remote_voice_id,
			       COALESCE(sample_asset_id,''), sample_path, duration_sec, authorized_confirmed, clone_status, meta, created_at
			FROM voice_profiles WHERE id=$1
		`, id).Scan(&wsID, &name, &src, &dial, &lang, &rID, &aID, &sPath, &dur, &authOK, &cSt, &metaRaw, &createdAt)
		if err != nil {
			if resIsNoRows(err) {
				common.Error(w, http.StatusNotFound, common.CodeNotFound, "共享音色不存在")
				return
			}
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询共享音色失败")
			return
		}
		meta := resJSONOr(metaRaw, map[string]any{})
		for dst, ptr := range map[*string]*string{
			&name: req.Name, &src: req.Source, &dial: req.Dialect, &lang: req.Language,
			&rID: req.RemoteVoiceID, &sPath: req.SamplePath, &cSt: req.CloneStatus,
		} {
			if ptr != nil {
				*dst = strings.TrimSpace(*ptr)
			}
		}
		if req.DurationSec != nil {
			dur = *req.DurationSec
		}
		if req.AuthorizedConfirmed != nil {
			authOK = *req.AuthorizedConfirmed
		}
		for k, v := range req.Meta {
			meta[k] = v
		}
		if req.Gender != nil {
			meta["gender"] = strings.TrimSpace(*req.Gender)
		}
		if req.Description != nil {
			meta["description"] = strings.TrimSpace(*req.Description)
		}
		if req.SampleURL != nil {
			meta["sample_url"] = strings.TrimSpace(*req.SampleURL)
		}
		if req.IsPublic != nil {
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
			UPDATE voice_profiles
			SET workspace_id=$2, name=$3, source=$4, dialect=$5, language=$6, remote_voice_id=$7,
			    sample_path=$8, duration_sec=$9, authorized_confirmed=$10, clone_status=$11, meta=$12::jsonb, updated_at=$13
			WHERE id=$1
		`, id, wsPtr, name, src, dial, lang, rID, sPath, dur, authOK, cSt, resMarshalJSON(meta, "{}"), now)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "更新共享音色失败")
			return
		}
		resRecordAudit(r.Context(), d, r, "assets.voice.update", "voice_profile", id, "更新共享音色: "+name, map[string]any{"source": src})
		common.OK(w, resFormatVoiceItem(id, wsID, name, src, dial, lang, rID, aID, sPath, dur, authOK, cSt, meta, createdAt, now))
	}
}

func resFormatAvatarItem(id, wsID, name, sceneDesc, assetID, imgPath, pubURL string, isPub bool, meta map[string]any, createdAt, updatedAt time.Time) map[string]any {
	if meta == nil {
		meta = map[string]any{}
	}
	imgURL := strings.TrimSpace(pubURL)
	if assetID != "" && (imgURL == "" || strings.Contains(imgURL, "/media/s/")) {
		imgURL = fmt.Sprintf("/api/v1/assets/%s/download?inline=1", url.PathEscape(assetID))
	} else if imgURL == "" && imgPath != "" && resIsPublicStaticPath(imgPath) {
		imgURL = resNormStaticURL(imgPath)
	}
	scene := sceneDesc
	if scene == "" {
		scene = resStr(meta["scene"])
	}
	return map[string]any{
		"id": id, "workspace_id": wsID, "code": resStr(meta["code"]), "name": name,
		"role_tag": resStr(meta["role_tag"]), "scene": scene, "scene_desc": sceneDesc,
		"gender": resStr(meta["gender"]), "recommended_voice": resStr(meta["recommended_voice"]),
		"framing": resStr(meta["framing"]), "asset_id": assetID, "image_path": imgPath,
		"public_image_url": pubURL, "image_url": imgURL, "is_public": isPub,
		"is_custom": !isPub && wsID != "", "meta": meta, "created_at": createdAt, "updated_at": updatedAt,
	}
}

func resLoadAvatarsFallback(d *common.Deps) []map[string]any {
	p := resResolveAssetFile(d, "characters", "avatars.json")
	if p == "" {
		return nil
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	var wrap struct {
		Items []map[string]any `json:"items"`
	}
	if json.Unmarshal(raw, &wrap) != nil {
		return nil
	}
	for _, it := range wrap.Items {
		it["is_public"] = true
		it["is_custom"] = false
		if sc := resStr(it["scene"]); sc != "" && resStr(it["scene_desc"]) == "" {
			it["scene_desc"] = sc
		}
		if ip := resStr(it["image_path"]); ip != "" {
			it["image_url"] = resNormStaticURL(ip)
		}
	}
	return wrap.Items
}

func resHandleListAvatars(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scope := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("scope")))
		q := strings.TrimSpace(r.URL.Query().Get("q"))
		page, size := resParsePagination(r)

		if !resHasDB(d) {
			all := resLoadAvatarsFallback(d)
			lowerQ := strings.ToLower(q)
			filtered := make([]map[string]any, 0)
			for _, it := range all {
				if scope == "private" {
					continue
				}
				if lowerQ != "" && !strings.Contains(strings.ToLower(resStr(it["name"])+" "+resStr(it["role_tag"])+" "+resStr(it["scene_desc"])), lowerQ) {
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
			SELECT COUNT(*) FROM avatar_custom_roles
			WHERE ($1='' OR ($1='public' AND is_public=TRUE) OR ($1='private' AND is_public=FALSE))
			  AND ($2='' OR name ILIKE $2 OR scene_desc ILIKE $2 OR COALESCE(meta->>'role_tag','') ILIKE $2)
		`, scope, likeQ).Scan(&total)

		rows, err := d.DB.Pool.Query(r.Context(), `
			SELECT id, COALESCE(workspace_id,''), name, scene_desc, COALESCE(asset_id,''),
			       image_path, public_image_url, is_public, meta, created_at, updated_at
			FROM avatar_custom_roles
			WHERE ($1='' OR ($1='public' AND is_public=TRUE) OR ($1='private' AND is_public=FALSE))
			  AND ($2='' OR name ILIKE $2 OR scene_desc ILIKE $2 OR COALESCE(meta->>'role_tag','') ILIKE $2)
			ORDER BY is_public DESC, created_at DESC
			LIMIT $3 OFFSET $4
		`, scope, likeQ, size, (page-1)*size)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询数字人主播库失败")
			return
		}
		defer rows.Close()

		items := make([]map[string]any, 0)
		for rows.Next() {
			var id, wsID, name, sc, aID, imgP, pubURL string
			var isPub bool
			var metaRaw []byte
			var createdAt, updatedAt time.Time
			if rows.Scan(&id, &wsID, &name, &sc, &aID, &imgP, &pubURL, &isPub, &metaRaw, &createdAt, &updatedAt) == nil {
				items = append(items, resFormatAvatarItem(id, wsID, name, sc, aID, imgP, pubURL, isPub, resJSONOr(metaRaw, map[string]any{}), createdAt, updatedAt))
			}
		}
		common.OK(w, common.PageData{Items: items, Total: total, Page: page, PageSize: size})
	}
}

func resHandleCreateAvatar(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Code             string         `json:"code"`
			Name             string         `json:"name"`
			RoleTag          string         `json:"role_tag"`
			Scene            string         `json:"scene"`
			SceneDesc        string         `json:"scene_desc"`
			Gender           string         `json:"gender"`
			RecommendedVoice string         `json:"recommended_voice"`
			Framing          string         `json:"framing"`
			ImagePath        string         `json:"image_path"`
			PublicImageURL   string         `json:"public_image_url"`
			IsPublic         *bool          `json:"is_public"`
			WorkspaceID      string         `json:"workspace_id"`
			Meta             map[string]any `json:"meta"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		name := strings.TrimSpace(req.Name)
		if name == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "数字人主播名称 name 不能为空")
			return
		}
		if !resRequireDB(w, d) {
			return
		}
		sceneDesc := strings.TrimSpace(req.SceneDesc)
		if sceneDesc == "" {
			sceneDesc = strings.TrimSpace(req.Scene)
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
		meta := map[string]any{}
		for k, v := range req.Meta {
			meta[k] = v
		}
		for k, val := range map[string]string{
			"code": req.Code, "role_tag": req.RoleTag, "gender": req.Gender,
			"recommended_voice": req.RecommendedVoice, "framing": req.Framing, "scene": sceneDesc,
		} {
			if strings.TrimSpace(val) != "" {
				meta[k] = strings.TrimSpace(val)
			}
		}
		id := "avt_" + uuid.NewString()[:12]
		now := time.Now()
		_, err := d.DB.Pool.Exec(r.Context(), `
			INSERT INTO avatar_custom_roles(
				id, workspace_id, name, scene_desc, image_path, public_image_url, is_public, meta, created_at, updated_at
			) VALUES($1,$2,$3,$4,$5,$6,$7,$8::jsonb,$9,$9)
		`, id, wsPtr, name, sceneDesc, strings.TrimSpace(req.ImagePath), strings.TrimSpace(req.PublicImageURL), isPub, resMarshalJSON(meta, "{}"), now)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "新增数字人主播失败")
			return
		}
		resRecordAudit(r.Context(), d, r, "assets.avatar.create", "avatar_custom_role", id, "新增数字人主播: "+name, map[string]any{"is_public": isPub})
		common.OK(w, resFormatAvatarItem(id, wsID, name, sceneDesc, "", req.ImagePath, req.PublicImageURL, isPub, meta, now, now))
	}
}

func resHandleDeleteAvatar(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSpace(chi.URLParam(r, "id"))
		if id == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少数字人主播 ID")
			return
		}
		if !resRequireDB(w, d) {
			return
		}
		tag, err := d.DB.Pool.Exec(r.Context(), `DELETE FROM avatar_custom_roles WHERE id=$1`, id)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "删除数字人主播失败")
			return
		}
		if tag.RowsAffected() == 0 {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "数字人主播不存在")
			return
		}
		resRecordAudit(r.Context(), d, r, "assets.avatar.delete", "avatar_custom_role", id, "删除数字人主播: "+id, nil)
		common.OK(w, map[string]any{"deleted": true, "id": id})
	}
}

func resHandleUpdateAvatar(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSpace(chi.URLParam(r, "id"))
		if id == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少数字人主播 ID")
			return
		}
		var req struct {
			Code             *string        `json:"code"`
			Name             *string        `json:"name"`
			RoleTag          *string        `json:"role_tag"`
			Scene            *string        `json:"scene"`
			SceneDesc        *string        `json:"scene_desc"`
			Gender           *string        `json:"gender"`
			RecommendedVoice *string        `json:"recommended_voice"`
			Framing          *string        `json:"framing"`
			ImagePath        *string        `json:"image_path"`
			PublicImageURL   *string        `json:"public_image_url"`
			IsPublic         *bool          `json:"is_public"`
			WorkspaceID      *string        `json:"workspace_id"`
			Meta             map[string]any `json:"meta"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		if req.Name != nil && strings.TrimSpace(*req.Name) == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "数字人主播名称 name 不能为空")
			return
		}
		if !resRequireDB(w, d) {
			return
		}
		var wsID, name, sc, aID, imgP, pubURL string
		var isPub bool
		var metaRaw []byte
		var createdAt time.Time
		err := d.DB.Pool.QueryRow(r.Context(), `
			SELECT COALESCE(workspace_id,''), name, scene_desc, COALESCE(asset_id,''), image_path, public_image_url, is_public, meta, created_at
			FROM avatar_custom_roles WHERE id=$1
		`, id).Scan(&wsID, &name, &sc, &aID, &imgP, &pubURL, &isPub, &metaRaw, &createdAt)
		if err != nil {
			if resIsNoRows(err) {
				common.Error(w, http.StatusNotFound, common.CodeNotFound, "数字人主播不存在")
				return
			}
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询数字人主播失败")
			return
		}
		meta := resJSONOr(metaRaw, map[string]any{})
		if req.Name != nil {
			name = strings.TrimSpace(*req.Name)
		}
		if req.SceneDesc != nil {
			sc = strings.TrimSpace(*req.SceneDesc)
		} else if req.Scene != nil {
			sc = strings.TrimSpace(*req.Scene)
		}
		if req.ImagePath != nil {
			imgP = strings.TrimSpace(*req.ImagePath)
		}
		if req.PublicImageURL != nil {
			pubURL = strings.TrimSpace(*req.PublicImageURL)
		}
		for k, v := range req.Meta {
			meta[k] = v
		}
		for k, ptr := range map[string]*string{
			"code": req.Code, "role_tag": req.RoleTag, "gender": req.Gender,
			"recommended_voice": req.RecommendedVoice, "framing": req.Framing, "scene": req.Scene,
		} {
			if ptr != nil {
				meta[k] = strings.TrimSpace(*ptr)
			}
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
		now := time.Now()
		_, err = d.DB.Pool.Exec(r.Context(), `
			UPDATE avatar_custom_roles
			SET workspace_id=$2, name=$3, scene_desc=$4, image_path=$5, public_image_url=$6, is_public=$7, meta=$8::jsonb, updated_at=$9
			WHERE id=$1
		`, id, wsPtr, name, sc, imgP, pubURL, isPub, resMarshalJSON(meta, "{}"), now)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "更新数字人主播失败")
			return
		}
		resRecordAudit(r.Context(), d, r, "assets.avatar.update", "avatar_custom_role", id, "更新数字人主播: "+name, map[string]any{"is_public": isPub})
		common.OK(w, resFormatAvatarItem(id, wsID, name, sc, aID, imgP, pubURL, isPub, meta, createdAt, now))
	}
}

func resFormatTalkingTemplateItem(id, code, name, cat, ratio string, fps int, prevURL, desc string, spec map[string]any, builtin bool, createdAt time.Time) map[string]any {
	if spec == nil {
		spec = map[string]any{}
	}
	enabled := true
	if b, ok := spec["enabled"].(bool); ok {
		enabled = b
	}
	supportsRmbg := false
	if b, ok := spec["supports_rmbg"].(bool); ok {
		supportsRmbg = b
	}
	out := map[string]any{
		"id": id, "code": code, "name": name, "category": cat, "aspect_ratio": ratio,
		"target_fps": fps, "preview_url": prevURL, "description": desc,
		"supports_rmbg": supportsRmbg, "enabled": enabled, "is_builtin": builtin,
		"layout_spec": spec, "created_at": createdAt,
	}
	for _, k := range []string{"tags", "sample_title", "sample_points", "demo_url", "sort_order"} {
		if v, exists := spec[k]; exists {
			out[k] = v
		}
	}
	return out
}

func resLoadTalkingFallback(d *common.Deps) []map[string]any {
	p := resResolveAssetFile(d, "templates", "talking_templates.json")
	if p == "" {
		return nil
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	var wrap struct {
		Templates []map[string]any `json:"templates"`
		Items     []map[string]any `json:"items"`
	}
	var list []map[string]any
	if json.Unmarshal(raw, &wrap) == nil {
		if len(wrap.Templates) > 0 {
			list = wrap.Templates
		} else {
			list = wrap.Items
		}
	}
	for _, it := range list {
		if _, ok := it["enabled"]; !ok {
			it["enabled"] = true
		}
	}
	return list
}

func resHandleListTalkingTemplates(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cat := strings.TrimSpace(r.URL.Query().Get("category"))
		ratio := strings.TrimSpace(r.URL.Query().Get("aspect_ratio"))
		q := strings.TrimSpace(r.URL.Query().Get("q"))
		page, size := resParsePagination(r)

		if !resHasDB(d) {
			all := resLoadTalkingFallback(d)
			lowerQ := strings.ToLower(q)
			filtered := make([]map[string]any, 0)
			for _, it := range all {
				if cat != "" && resStr(it["category"]) != cat {
					continue
				}
				if ratio != "" && resStr(it["aspect_ratio"]) != ratio {
					continue
				}
				if lowerQ != "" && !strings.Contains(strings.ToLower(resStr(it["name"])+" "+resStr(it["code"])+" "+resStr(it["description"])), lowerQ) {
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
			SELECT COUNT(*) FROM talking_templates
			WHERE ($1='' OR category=$1) AND ($2='' OR aspect_ratio=$2)
			  AND ($3='' OR name ILIKE $3 OR code ILIKE $3 OR description ILIKE $3)
		`, cat, ratio, likeQ).Scan(&total)

		rows, err := d.DB.Pool.Query(r.Context(), `
			SELECT id, code, name, category, aspect_ratio, target_fps, preview_url, description, layout_spec, is_builtin, created_at
			FROM talking_templates
			WHERE ($1='' OR category=$1) AND ($2='' OR aspect_ratio=$2)
			  AND ($3='' OR name ILIKE $3 OR code ILIKE $3 OR description ILIKE $3)
			ORDER BY is_builtin DESC, created_at DESC
			LIMIT $4 OFFSET $5
		`, cat, ratio, likeQ, size, (page-1)*size)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询口播动效模板失败")
			return
		}
		defer rows.Close()

		items := make([]map[string]any, 0)
		for rows.Next() {
			var id, code, name, c, ar, prev, desc string
			var fps int
			var specRaw []byte
			var builtin bool
			var createdAt time.Time
			if rows.Scan(&id, &code, &name, &c, &ar, &fps, &prev, &desc, &specRaw, &builtin, &createdAt) == nil {
				items = append(items, resFormatTalkingTemplateItem(id, code, name, c, ar, fps, prev, desc, resJSONOr(specRaw, map[string]any{}), builtin, createdAt))
			}
		}
		common.OK(w, common.PageData{Items: items, Total: total, Page: page, PageSize: size})
	}
}

func resHandleCreateTalkingTemplate(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Code         string         `json:"code"`
			Name         string         `json:"name"`
			Category     string         `json:"category"`
			AspectRatio  string         `json:"aspect_ratio"`
			TargetFPS    int            `json:"target_fps"`
			PreviewURL   string         `json:"preview_url"`
			DemoURL      string         `json:"demo_url"`
			Description  string         `json:"description"`
			SupportsRmbg *bool          `json:"supports_rmbg"`
			Tags         []string       `json:"tags"`
			SampleTitle  string         `json:"sample_title"`
			SamplePoints []any          `json:"sample_points"`
			Enabled      *bool          `json:"enabled"`
			SortOrder    *int           `json:"sort_order"`
			IsBuiltin    *bool          `json:"is_builtin"`
			LayoutSpec   map[string]any `json:"layout_spec"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		name := strings.TrimSpace(req.Name)
		if name == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "口播动效模板名称 name 不能为空")
			return
		}
		if !resRequireDB(w, d) {
			return
		}
		code := strings.TrimSpace(req.Code)
		if code == "" {
			code = "tpl_" + uuid.NewString()[:8]
		}
		cat := strings.TrimSpace(req.Category)
		if cat == "" {
			cat = "full_motion"
		}
		ratio := strings.TrimSpace(req.AspectRatio)
		if ratio == "" {
			ratio = "16:9"
		}
		fps := req.TargetFPS
		if fps <= 0 {
			fps = 30
		}
		builtin := false
		if req.IsBuiltin != nil {
			builtin = *req.IsBuiltin
		}
		spec := map[string]any{}
		for k, v := range req.LayoutSpec {
			spec[k] = v
		}
		if req.SupportsRmbg != nil {
			spec["supports_rmbg"] = *req.SupportsRmbg
		}
		if req.Tags != nil {
			spec["tags"] = req.Tags
		}
		if req.SampleTitle != "" {
			spec["sample_title"] = req.SampleTitle
		}
		if req.SamplePoints != nil {
			spec["sample_points"] = req.SamplePoints
		}
		if req.DemoURL != "" {
			spec["demo_url"] = strings.TrimSpace(req.DemoURL)
		}
		enabled := true
		if req.Enabled != nil {
			enabled = *req.Enabled
		}
		spec["enabled"] = enabled
		if req.SortOrder != nil {
			spec["sort_order"] = *req.SortOrder
		}
		id := "tpl_" + uuid.NewString()[:12]
		now := time.Now()
		_, err := d.DB.Pool.Exec(r.Context(), `
			INSERT INTO talking_templates(id, code, name, category, aspect_ratio, target_fps, preview_url, description, layout_spec, is_builtin, created_at)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9::jsonb,$10,$11)
		`, id, code, name, cat, ratio, fps, strings.TrimSpace(req.PreviewURL), req.Description, resMarshalJSON(spec, "{}"), builtin, now)
		if err != nil {
			if resIsUniqueErr(err) {
				common.Error(w, http.StatusConflict, common.CodeConflict, "口播动效模板编码 code 已存在")
				return
			}
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "新增口播动效模板失败")
			return
		}
		resRecordAudit(r.Context(), d, r, "assets.talking_template.create", "talking_template", id, "新增口播动效模板: "+name, map[string]any{"code": code, "category": cat})
		common.OK(w, resFormatTalkingTemplateItem(id, code, name, cat, ratio, fps, req.PreviewURL, req.Description, spec, builtin, now))
	}
}

func resHandleDeleteTalkingTemplate(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSpace(chi.URLParam(r, "id"))
		if id == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少口播模板 ID")
			return
		}
		if !resRequireDB(w, d) {
			return
		}
		tag, err := d.DB.Pool.Exec(r.Context(), `DELETE FROM talking_templates WHERE id=$1`, id)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "删除口播动效模板失败")
			return
		}
		if tag.RowsAffected() == 0 {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "口播动效模板不存在")
			return
		}
		resRecordAudit(r.Context(), d, r, "assets.talking_template.delete", "talking_template", id, "删除口播动效模板: "+id, nil)
		common.OK(w, map[string]any{"deleted": true, "id": id})
	}
}

func resHandleUpdateTalkingTemplate(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSpace(chi.URLParam(r, "id"))
		if id == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少口播模板 ID")
			return
		}
		var req struct {
			Code         *string        `json:"code"`
			Name         *string        `json:"name"`
			Category     *string        `json:"category"`
			AspectRatio  *string        `json:"aspect_ratio"`
			TargetFPS    *int           `json:"target_fps"`
			PreviewURL   *string        `json:"preview_url"`
			DemoURL      *string        `json:"demo_url"`
			Description  *string        `json:"description"`
			SupportsRmbg *bool          `json:"supports_rmbg"`
			Tags         []string       `json:"tags"`
			SampleTitle  *string        `json:"sample_title"`
			SamplePoints []any          `json:"sample_points"`
			Enabled      *bool          `json:"enabled"`
			SortOrder    *int           `json:"sort_order"`
			IsBuiltin    *bool          `json:"is_builtin"`
			LayoutSpec   map[string]any `json:"layout_spec"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		if req.Name != nil && strings.TrimSpace(*req.Name) == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "口播动效模板名称 name 不能为空")
			return
		}
		if req.Code != nil && strings.TrimSpace(*req.Code) == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "口播动效模板编码 code 不能为空")
			return
		}
		if !resRequireDB(w, d) {
			return
		}
		var code, name, cat, ratio, prev, desc string
		var fps int
		var specRaw []byte
		var builtin bool
		var createdAt time.Time
		err := d.DB.Pool.QueryRow(r.Context(), `
			SELECT code, name, category, aspect_ratio, target_fps, preview_url, description, layout_spec, is_builtin, created_at
			FROM talking_templates WHERE id=$1
		`, id).Scan(&code, &name, &cat, &ratio, &fps, &prev, &desc, &specRaw, &builtin, &createdAt)
		if err != nil {
			if resIsNoRows(err) {
				common.Error(w, http.StatusNotFound, common.CodeNotFound, "口播动效模板不存在")
				return
			}
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询口播动效模板失败")
			return
		}
		spec := resJSONOr(specRaw, map[string]any{})
		for dst, ptr := range map[*string]*string{
			&code: req.Code, &name: req.Name, &cat: req.Category, &ratio: req.AspectRatio, &prev: req.PreviewURL,
		} {
			if ptr != nil {
				*dst = strings.TrimSpace(*ptr)
			}
		}
		if req.Description != nil {
			desc = *req.Description
		}
		if req.TargetFPS != nil && *req.TargetFPS > 0 {
			fps = *req.TargetFPS
		}
		if req.IsBuiltin != nil {
			builtin = *req.IsBuiltin
		}
		for k, v := range req.LayoutSpec {
			spec[k] = v
		}
		if req.SupportsRmbg != nil {
			spec["supports_rmbg"] = *req.SupportsRmbg
		}
		if req.Tags != nil {
			spec["tags"] = req.Tags
		}
		if req.SampleTitle != nil {
			spec["sample_title"] = *req.SampleTitle
		}
		if req.SamplePoints != nil {
			spec["sample_points"] = req.SamplePoints
		}
		if req.DemoURL != nil {
			spec["demo_url"] = strings.TrimSpace(*req.DemoURL)
		}
		if req.Enabled != nil {
			spec["enabled"] = *req.Enabled
		}
		if req.SortOrder != nil {
			spec["sort_order"] = *req.SortOrder
		}
		_, err = d.DB.Pool.Exec(r.Context(), `
			UPDATE talking_templates
			SET code=$2, name=$3, category=$4, aspect_ratio=$5, target_fps=$6, preview_url=$7,
			    description=$8, layout_spec=$9::jsonb, is_builtin=$10
			WHERE id=$1
		`, id, code, name, cat, ratio, fps, prev, desc, resMarshalJSON(spec, "{}"), builtin)
		if err != nil {
			if resIsUniqueErr(err) {
				common.Error(w, http.StatusConflict, common.CodeConflict, "口播动效模板编码 code 已存在")
				return
			}
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "更新口播动效模板失败")
			return
		}
		resRecordAudit(r.Context(), d, r, "assets.talking_template.update", "talking_template", id, "更新口播动效模板: "+name, map[string]any{"code": code})
		common.OK(w, resFormatTalkingTemplateItem(id, code, name, cat, ratio, fps, prev, desc, spec, builtin, createdAt))
	}
}
