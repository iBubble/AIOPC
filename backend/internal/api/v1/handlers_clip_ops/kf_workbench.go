package handlers_clip_ops

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/go-chi/chi/v5"
)

func mapKFMessageSourceShort(dbSource string) string {
	switch dbSource {
	case "rule_reply":
		return "rule"
	case "ai_agent":
		return "ai"
	case "human_agent":
		return "human"
	default:
		return dbSource
	}
}

func handleListKFConversations(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		page, size := common.ParsePagination(r)
		offset := (page - 1) * size
		filter := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("filter")))

		where := `WHERE workspace_id=$1`
		switch filter {
		case "unread":
			where += ` AND unread_count > 0`
		case "human":
			where += ` AND status = 'human'`
		}
		var total int64
		_ = d.DB.Pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM kf_conversations `+where, claims.WorkspaceID).Scan(&total)

		rows, err := d.DB.Pool.Query(r.Context(), `
			SELECT id, external_user_id, customer_name, status, unread_count, handover_note,
			       last_message_preview, last_message_at, created_at
			FROM kf_conversations `+where+` ORDER BY last_message_at DESC LIMIT $2 OFFSET $3
		`, claims.WorkspaceID, size, offset)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询会话列表失败")
			return
		}
		defer rows.Close()

		items := make([]map[string]any, 0)
		for rows.Next() {
			var id, extUID, name, status, note, preview string
			var unread int
			var lastAt, createdAt time.Time
			if rows.Scan(&id, &extUID, &name, &status, &unread, &note, &preview, &lastAt, &createdAt) == nil {
				items = append(items, map[string]any{
					"id": id, "external_user_id": extUID, "customer_name": name,
					"status": status, "unread_count": unread,
					"handover_note": note, "handoff_note": note,
					"last_message_preview": preview, "last_message_at": lastAt, "created_at": createdAt,
				})
			}
		}
		common.OK(w, common.PageData{Items: items, Total: total, Page: page, PageSize: size})
	}
}

func handleListKFMessages(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		convID := chi.URLParam(r, "id")
		var status, note string
		if err := d.DB.Pool.QueryRow(r.Context(), `
			SELECT status, handover_note FROM kf_conversations WHERE id=$1 AND workspace_id=$2
		`, convID, claims.WorkspaceID).Scan(&status, &note); err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "客户会话不存在")
			return
		}
		_, _ = d.DB.Pool.Exec(r.Context(), `UPDATE kf_conversations SET unread_count=0, updated_at=NOW() WHERE id=$1`, convID)

		rows, err := d.DB.Pool.Query(r.Context(), `
			SELECT id, direction, source, msg_type, content, COALESCE(raw_payload, '{}'::jsonb), COALESCE(external_msg_id, ''), created_at
			FROM kf_messages WHERE conversation_id=$1 ORDER BY created_at ASC LIMIT 200
		`, convID)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询消息记录失败")
			return
		}
		defer rows.Close()

		items := make([]map[string]any, 0)
		for rows.Next() {
			var id, dir, src, mtype, content, extMsgID string
			var rawBytes []byte
			var createdAt time.Time
			if rows.Scan(&id, &dir, &src, &mtype, &content, &rawBytes, &extMsgID, &createdAt) == nil {
				meta := map[string]any{}
				if len(rawBytes) > 0 {
					_ = json.Unmarshal(rawBytes, &meta)
				}
				msgStatus := strFromAny(meta["status"])
				if msgStatus == "" {
					if dir == "inbound" {
						msgStatus = "received"
					} else {
						msgStatus = "accepted"
					}
				}
				items = append(items, map[string]any{
					"id": id, "direction": dir, "source": mapKFMessageSourceShort(src),
					"db_source": src, "msg_type": mtype, "content": content,
					"status": msgStatus, "error": strFromAny(meta["error"]),
					"external_msg_id": extMsgID, "created_at": createdAt,
				})
			}
		}
		common.OK(w, map[string]any{
			"conversation_id": convID, "status": status,
			"handover_note": note, "handoff_note": note, "items": items,
		})
	}
}

func handleSendKFHumanReply(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		convID := chi.URLParam(r, "id")
		var extUID string
		if err := d.DB.Pool.QueryRow(r.Context(), `
			SELECT external_user_id FROM kf_conversations WHERE id=$1 AND workspace_id=$2
		`, convID, claims.WorkspaceID).Scan(&extUID); err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "客户会话不存在")
			return
		}
		var req struct {
			Content string `json:"content"`
			MsgType string `json:"msg_type"`
		}
		if err := common.DecodeJSON(r, &req); err != nil || strings.TrimSpace(req.Content) == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "人工回复内容不能为空")
			return
		}
		if req.MsgType == "" {
			req.MsgType = "text"
		}
		cfg, _ := loadKFChannel(r.Context(), d, claims.WorkspaceID)
		payload, sendErr := deliverKFOutboundText(r.Context(), d, cfg, convID, extUID, "human_agent", "human", req.Content, map[string]any{
			"operator_user_id": claims.UserID,
			"msg_type":         req.MsgType,
		})
		if payload == nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "保存人工回复记录失败")
			return
		}
		if sendErr != nil {
			common.WriteJSON(w, http.StatusBadGateway, common.Envelope{
				Code:    common.CodeUpstream,
				Data:    payload,
				Message: "发送至企业微信客服失败: " + sendErr.Error(),
			})
			return
		}
		common.OK(w, payload)
	}
}

func handleKFTakeover(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		convID := chi.URLParam(r, "id")
		var req struct {
			Action       string  `json:"action"` // takeover | release
			Status       string  `json:"status"` // 兼容直接传 human | ai
			HandoverNote *string `json:"handover_note"`
			HandoffNote  *string `json:"handoff_note"`
			Note         *string `json:"note"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		newStatus := "human"
		if strings.ToLower(strings.TrimSpace(req.Action)) == "release" || strings.ToLower(strings.TrimSpace(req.Status)) == "ai" {
			newStatus = "ai"
		}
		var chosenNote *string
		switch {
		case req.HandoffNote != nil:
			chosenNote = req.HandoffNote
		case req.HandoverNote != nil:
			chosenNote = req.HandoverNote
		case req.Note != nil:
			chosenNote = req.Note
		}
		var finalNote string
		var err error
		if chosenNote != nil {
			err = d.DB.Pool.QueryRow(r.Context(), `
				UPDATE kf_conversations SET status=$3, handover_note=$4, updated_at=NOW()
				WHERE id=$1 AND workspace_id=$2
				RETURNING handover_note
			`, convID, claims.WorkspaceID, newStatus, strings.TrimSpace(*chosenNote)).Scan(&finalNote)
		} else {
			err = d.DB.Pool.QueryRow(r.Context(), `
				UPDATE kf_conversations SET status=$3, updated_at=NOW()
				WHERE id=$1 AND workspace_id=$2
				RETURNING handover_note
			`, convID, claims.WorkspaceID, newStatus).Scan(&finalNote)
		}
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "客户会话不存在")
			return
		}
		publishKFMessageSSE(r.Context(), d, claims.WorkspaceID, map[string]any{
			"conversation_id": convID, "event": "takeover_changed",
			"status": newStatus, "handover_note": finalNote, "handoff_note": finalNote,
		})
		common.OK(w, map[string]any{
			"conversation_id": convID, "status": newStatus,
			"handover_note": finalNote, "handoff_note": finalNote,
		})
	}
}
