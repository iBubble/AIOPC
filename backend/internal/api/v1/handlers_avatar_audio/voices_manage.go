package handlers_avatar_audio

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/go-chi/chi/v5"
)

// handleDeleteVoice DELETE /voices/{id}：删除当前工作空间音色并同步清理上游 :29110 声纹与本地样本。
func (h *Handler) handleDeleteVoice(w http.ResponseWriter, r *http.Request) {
	claims, ok := requireClaims(w, r)
	if !ok {
		return
	}
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if id == "" {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少音色 ID")
		return
	}
	ctx := r.Context()
	remoteID := ""
	sampleAssetID := ""

	if h.hasDB() {
		var wsID string
		err := h.d.DB.Pool.QueryRow(ctx, `
			SELECT COALESCE(workspace_id,''), remote_voice_id, COALESCE(sample_asset_id,'')
			FROM voice_profiles WHERE id=$1
		`, id).Scan(&wsID, &remoteID, &sampleAssetID)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "未找到指定音色档案")
			return
		}
		if wsID == "" || wsID != claims.WorkspaceID {
			common.Error(w, http.StatusForbidden, common.CodeForbidden, "系统内置音色或他人工作空间音色不允许删除")
			return
		}
		if _, err := h.d.DB.Pool.Exec(ctx, `DELETE FROM voice_profiles WHERE id=$1 AND workspace_id=$2`, id, claims.WorkspaceID); err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "删除音色记录失败: "+err.Error())
			return
		}
		if sampleAssetID != "" {
			_, _ = h.d.DB.Pool.Exec(ctx, `UPDATE media_assets SET deleted_at=NOW() WHERE id=$1 AND workspace_id=$2`, sampleAssetID, claims.WorkspaceID)
		}
	} else {
		remoteID = id
	}

	remoteDeleted := false
	if remoteID != "" && h.d != nil && h.d.SRVOR != nil {
		delCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		if _, err := h.d.SRVOR.DeleteVoice(delCtx, remoteID); err == nil {
			remoteDeleted = true
		}
		cancel()
	}

	common.OK(w, map[string]any{
		"deleted":        true,
		"id":             id,
		"remote_deleted": remoteDeleted,
	})
}

// handleListDialects GET /voices/dialects：对接 :29110/v1/dialects 返回 19 种中文普通话/方言通道。
func (h *Handler) handleListDialects(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireClaims(w, r); !ok {
		return
	}
	if h.d != nil && h.d.SRVOR != nil {
		qCtx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		res, err := h.d.SRVOR.ListDialects(qCtx)
		cancel()
		if err == nil && len(res) > 0 {
			out := map[string]any{
				"srvor_online":     true,
				"cosyvoice_online": res["cosyvoice_online"],
				"dialects":         res["dialects"],
				"items":            res["dialects"],
				"raw":              res,
			}
			if res["dialects"] == nil {
				out["dialects"] = builtinDialects
				out["items"] = builtinDialects
			}
			common.OK(w, out)
			return
		}
	}

	common.OK(w, map[string]any{
		"srvor_online":     false,
		"cosyvoice_online": false,
		"dialects":         builtinDialects,
		"items":            builtinDialects,
		"total":            len(builtinDialects),
	})
}
