package handlers_admin

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
)

type resBatchActionReq struct {
	IDs    []string `json:"ids"`
	Action string   `json:"action"`
	Note   string   `json:"note"`
}

func resParseCatalogBatchReq(w http.ResponseWriter, r *http.Request, d *common.Deps, validActions map[string]bool) ([]string, resBatchActionReq, bool) {
	var req resBatchActionReq
	if err := common.DecodeJSON(r, &req); err != nil {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
		return nil, req, false
	}
	ids, msg := resNormalizeBatchIDs(req.IDs)
	if msg != "" {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, msg)
		return nil, req, false
	}
	req.Action = strings.ToLower(strings.TrimSpace(req.Action))
	if !validActions[req.Action] {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "不支持的批量操作类型: "+req.Action)
		return nil, req, false
	}
	if !resRequireDB(w, d) {
		return nil, req, false
	}
	return ids, req, true
}

func resExecBatchReturningIDs(ctx context.Context, d *common.Deps, query string, args ...any) ([]string, error) {
	rows, err := d.DB.Pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	affected := make([]string, 0)
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			affected = append(affected, id)
		}
	}
	return affected, rows.Err()
}

func resRespondCatalogBatch(w http.ResponseWriter, r *http.Request, d *common.Deps, auditAction, resourceType, summaryPrefix string, requested, affected []string, action string, extra map[string]any) {
	missing := resDiffNotFound(requested, affected)
	detail := map[string]any{
		"action":         action,
		"affected_count": len(affected),
		"ids":            resLimitAuditIDs(affected),
	}
	for k, v := range extra {
		detail[k] = v
	}
	resRecordAudit(r.Context(), d, r, auditAction, resourceType, fmt.Sprintf("batch(%d)", len(affected)),
		fmt.Sprintf("%s（%d 项）", summaryPrefix, len(affected)), detail)
	common.OK(w, map[string]any{
		"action":         action,
		"affected_ids":   affected,
		"affected_count": len(affected),
		"not_found_ids":  missing,
	})
}

func resHandleBatchCharacters(d *common.Deps) http.HandlerFunc {
	valid := map[string]bool{"delete": true, "set_public": true, "set_private": true}
	return func(w http.ResponseWriter, r *http.Request) {
		ids, req, ok := resParseCatalogBatchReq(w, r, d, valid)
		if !ok {
			return
		}
		var query string
		var summary string
		switch req.Action {
		case "delete":
			query = `DELETE FROM character_catalog WHERE id = ANY($1) RETURNING id`
			summary = "批量删除角色资产"
		case "set_public":
			query = `UPDATE character_catalog SET is_public=TRUE, workspace_id=NULL WHERE id = ANY($1) RETURNING id`
			summary = "批量设为公开角色资产"
		case "set_private":
			query = `UPDATE character_catalog SET is_public=FALSE WHERE id = ANY($1) RETURNING id`
			summary = "批量设为私有角色资产"
		}
		affected, err := resExecBatchReturningIDs(r.Context(), d, query, ids)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, summary+"失败")
			return
		}
		resRespondCatalogBatch(w, r, d, "assets.character.batch_"+req.Action, "character_catalog",
			summary, ids, affected, req.Action, nil)
	}
}

func resHandleBatchMotions(d *common.Deps) http.HandlerFunc {
	valid := map[string]bool{"approve": true, "reject": true, "delete": true}
	return func(w http.ResponseWriter, r *http.Request) {
		ids, req, ok := resParseCatalogBatchReq(w, r, d, valid)
		if !ok {
			return
		}
		var affected []string
		var err error
		var summary string
		if req.Action == "delete" {
			summary = "批量删除动作白模"
			affected, err = resExecBatchReturningIDs(r.Context(), d,
				`DELETE FROM motion_templates WHERE id = ANY($1) RETURNING id`, ids)
		} else {
			revStatus := "approved"
			summary = "批量审核通过动作白模"
			if req.Action == "reject" {
				revStatus = "rejected"
				summary = "批量驳回动作白模"
			}
			now := time.Now()
			affected, err = resExecBatchReturningIDs(r.Context(), d, `
				UPDATE motion_templates
				SET review_status=$2,
				    meta = COALESCE(meta, '{}'::jsonb) || jsonb_build_object('reviewed_at', $3::text, 'review_note', $4::text),
				    updated_at=$5
				WHERE id = ANY($1)
				RETURNING id
			`, ids, revStatus, now.Format(time.RFC3339), strings.TrimSpace(req.Note), now)
		}
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, summary+"失败")
			return
		}
		resRespondCatalogBatch(w, r, d, "assets.motion.batch_"+req.Action, "motion_template",
			summary, ids, affected, req.Action, map[string]any{"note": strings.TrimSpace(req.Note)})
	}
}

func resHandleBatchVoices(d *common.Deps) http.HandlerFunc {
	valid := map[string]bool{"delete": true}
	return func(w http.ResponseWriter, r *http.Request) {
		ids, req, ok := resParseCatalogBatchReq(w, r, d, valid)
		if !ok {
			return
		}
		affected, err := resExecBatchReturningIDs(r.Context(), d,
			`DELETE FROM voice_profiles WHERE id = ANY($1) RETURNING id`, ids)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "批量删除共享音色失败")
			return
		}
		resRespondCatalogBatch(w, r, d, "assets.voice.batch_delete", "voice_profile",
			"批量删除共享音色", ids, affected, req.Action, nil)
	}
}

func resHandleBatchAvatars(d *common.Deps) http.HandlerFunc {
	valid := map[string]bool{"delete": true, "set_public": true, "set_private": true}
	return func(w http.ResponseWriter, r *http.Request) {
		ids, req, ok := resParseCatalogBatchReq(w, r, d, valid)
		if !ok {
			return
		}
		var query string
		var summary string
		switch req.Action {
		case "delete":
			query = `DELETE FROM avatar_custom_roles WHERE id = ANY($1) RETURNING id`
			summary = "批量删除数字人主播"
		case "set_public":
			query = `UPDATE avatar_custom_roles SET is_public=TRUE, workspace_id=NULL, updated_at=NOW() WHERE id = ANY($1) RETURNING id`
			summary = "批量设为公共数字人主播"
		case "set_private":
			query = `UPDATE avatar_custom_roles SET is_public=FALSE, updated_at=NOW() WHERE id = ANY($1) RETURNING id`
			summary = "批量设为工作空间私有主播"
		}
		affected, err := resExecBatchReturningIDs(r.Context(), d, query, ids)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, summary+"失败")
			return
		}
		resRespondCatalogBatch(w, r, d, "assets.avatar.batch_"+req.Action, "avatar_custom_role",
			summary, ids, affected, req.Action, nil)
	}
}

func resHandleBatchTalkingTemplates(d *common.Deps) http.HandlerFunc {
	valid := map[string]bool{"enable": true, "disable": true, "delete": true}
	return func(w http.ResponseWriter, r *http.Request) {
		ids, req, ok := resParseCatalogBatchReq(w, r, d, valid)
		if !ok {
			return
		}
		var affected []string
		var err error
		var summary string
		if req.Action == "delete" {
			summary = "批量删除口播动效模板"
			affected, err = resExecBatchReturningIDs(r.Context(), d,
				`DELETE FROM talking_templates WHERE id = ANY($1) RETURNING id`, ids)
		} else {
			enabled := req.Action == "enable"
			summary = "批量启用口播动效模板"
			if !enabled {
				summary = "批量停用口播动效模板"
			}
			affected, err = resExecBatchReturningIDs(r.Context(), d, `
				UPDATE talking_templates
				SET layout_spec = jsonb_set(COALESCE(layout_spec, '{}'::jsonb), '{enabled}', to_jsonb($2::boolean), true)
				WHERE id = ANY($1)
				RETURNING id
			`, ids, enabled)
		}
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, summary+"失败")
			return
		}
		resRespondCatalogBatch(w, r, d, "assets.talking_template.batch_"+req.Action, "talking_template",
			summary, ids, affected, req.Action, nil)
	}
}
