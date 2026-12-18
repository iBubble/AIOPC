package handlers_avatar_audio

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// handlePublicAvatars GET /digital-human/public-avatars：加载 assets/characters/avatars.json 全部 16 位高清主播形象。
func (h *Handler) handlePublicAvatars(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireClaims(w, r); !ok {
		return
	}
	items := h.loadPublicAvatarsList(r.Context())
	result := make([]map[string]any, 0, len(items))
	for _, item := range items {
		cp := make(map[string]any, len(item)+2)
		for k, v := range item {
			cp[k] = v
		}
		cp["is_public"] = true
		if imgPath := toString(cp["image_path"]); imgPath != "" {
			if abs, ok := h.resolveProjectOrStorePath(imgPath); ok {
				cp["image_ready"] = true
				// 公共预览图若位于 LocalStore 内则签发直链，否则给出标准化静态资源路径
				if h.d != nil && h.d.Storage != nil {
					if rel, err := filepath.Rel(filepath.Dir(abs), abs); err == nil && rel != "" {
						cp["preview_url"] = "/" + strings.TrimLeft(filepath.ToSlash(imgPath), "/")
					}
				}
			}
		}
		result = append(result, cp)
	}
	common.OK(w, map[string]any{
		"items":  result,
		"total":  len(result),
		"source": "assets/characters/avatars.json",
	})
}

// handleListCustomRoles GET /digital-human/custom-roles：获取当前工作空间「我的角色」列表并自动续签 HMAC 公网图链。
func (h *Handler) handleListCustomRoles(w http.ResponseWriter, r *http.Request) {
	claims, ok := requireClaims(w, r)
	if !ok {
		return
	}
	items := []map[string]any{}
	if h.hasDB() {
		rows, err := h.d.DB.Pool.Query(r.Context(), `
			SELECT id, name, scene_desc, COALESCE(asset_id,''), image_path, public_image_url, meta, created_at
			FROM avatar_custom_roles
			WHERE workspace_id=$1 AND is_public=FALSE
			ORDER BY created_at DESC
		`, claims.WorkspaceID)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询我的角色失败: "+err.Error())
			return
		}
		defer rows.Close()
		for rows.Next() {
			var id, name, scene, assetID, imgPath, pubURL string
			var metaRaw []byte
			var createdAt time.Time
			if err := rows.Scan(&id, &name, &scene, &assetID, &imgPath, &pubURL, &metaRaw, &createdAt); err != nil {
				continue
			}
			// 本地上传角色自动续签最新 24h HMAC 公网直链，供外部全驱渠道随时拉取
			if imgPath != "" && h.d != nil && h.d.Storage != nil {
				if fresh := h.signURL(imgPath, filepath.Base(imgPath), 24*time.Hour); fresh != "" {
					pubURL = fresh
				}
			}
			var meta map[string]any
			_ = json.Unmarshal(metaRaw, &meta)
			items = append(items, map[string]any{
				"id": id, "name": name, "scene_desc": scene, "asset_id": assetID,
				"image_path": imgPath, "public_image_url": pubURL, "is_public": false,
				"meta": nonNilMap(meta), "created_at": createdAt,
			})
		}
	}
	common.OK(w, map[string]any{"items": items, "total": len(items)})
}

// handleCreateCustomRole POST /digital-human/custom-roles：上传本地照片自动生成 HMAC 公网直链 /media/s/{token}/{filename}。
func (h *Handler) handleCreateCustomRole(w http.ResponseWriter, r *http.Request) {
	claims, ok := requireClaims(w, r)
	if !ok {
		return
	}
	var name, sceneDesc, assetID, publicImageURL, relPath string
	var imgAsset *assetInfo

	if isMultipart(r) {
		fn, data, found, err := readUploadedFile(r, []string{"image", "photo", "file"}, maxRoleImageSize)
		if err != nil {
			status, code := http.StatusBadRequest, common.CodeBadRequest
			if isPayloadTooLargeErr(err) {
				status, code = http.StatusRequestEntityTooLarge, common.CodePayloadTooBig
			}
			common.Error(w, status, code, err.Error())
			return
		}
		if found {
			imgAsset, err = h.saveMediaAsset(r.Context(), claims, "image", "digital_human", fn, "image/png", data, map[string]any{"usage": "avatar_custom_role"})
			if err != nil {
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
				return
			}
			assetID = imgAsset.ID
			relPath = imgAsset.StoragePath
			publicImageURL = h.signURL(relPath, imgAsset.Filename, 24*time.Hour)
		}
		name = strings.TrimSpace(r.FormValue("name"))
		sceneDesc = strings.TrimSpace(r.FormValue("scene_desc"))
		if assetID == "" {
			assetID = strings.TrimSpace(r.FormValue("asset_id"))
		}
		if publicImageURL == "" {
			publicImageURL = strings.TrimSpace(r.FormValue("public_image_url"))
		}
	} else {
		var req struct {
			Name           string `json:"name"`
			SceneDesc      string `json:"scene_desc"`
			AssetID        string `json:"asset_id"`
			PublicImageURL string `json:"public_image_url"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体 JSON 格式非法")
			return
		}
		name, sceneDesc = strings.TrimSpace(req.Name), strings.TrimSpace(req.SceneDesc)
		assetID, publicImageURL = strings.TrimSpace(req.AssetID), strings.TrimSpace(req.PublicImageURL)
	}

	if name == "" {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请填写自定义角色名称（name）")
		return
	}
	if imgAsset == nil && assetID != "" {
		a, err := h.loadAsset(r.Context(), claims.WorkspaceID, assetID)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, err.Error())
			return
		}
		relPath = a.StoragePath
		publicImageURL = h.signURL(relPath, a.Filename, 24*time.Hour)
	}
	if publicImageURL == "" && relPath == "" {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请上传本地人像照片（≤16MiB）、提供 asset_id 或公网图片直链")
		return
	}

	roleID := "role_" + uuid.NewString()[:12]
	if h.hasDB() {
		var assetPtr any
		if assetID != "" {
			assetPtr = assetID
		}
		_, err := h.d.DB.Pool.Exec(r.Context(), `
			INSERT INTO avatar_custom_roles(id, workspace_id, name, scene_desc, asset_id, image_path, public_image_url, is_public)
			VALUES($1,$2,$3,$4,$5,$6,$7,FALSE)
		`, roleID, claims.WorkspaceID, name, sceneDesc, assetPtr, relPath, publicImageURL)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "保存自定义角色失败: "+err.Error())
			return
		}
	}
	common.OK(w, map[string]any{
		"id": roleID, "name": name, "scene_desc": sceneDesc, "asset_id": assetID,
		"image_path": relPath, "public_image_url": publicImageURL, "is_public": false,
	})
}

// handleDeleteCustomRole DELETE /digital-human/custom-roles/{id}：删除当前工作空间内的自定义角色。
func (h *Handler) handleDeleteCustomRole(w http.ResponseWriter, r *http.Request) {
	claims, ok := requireClaims(w, r)
	if !ok {
		return
	}
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if id == "" {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少角色 ID")
		return
	}
	if h.hasDB() {
		tag, err := h.d.DB.Pool.Exec(r.Context(), `
			DELETE FROM avatar_custom_roles WHERE id=$1 AND workspace_id=$2 AND is_public=FALSE
		`, id, claims.WorkspaceID)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "删除自定义角色失败: "+err.Error())
			return
		}
		if tag.RowsAffected() == 0 {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "自定义角色不存在或无权删除公共形象")
			return
		}
	}
	common.OK(w, map[string]any{"deleted": true, "id": id})
}
