package handlers_clip_ops

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/srvor"
)

func resolveCallbackChannel(ctx context.Context, d *common.Deps, r *http.Request) (*kfChannelConfig, error) {
	wsID := strings.TrimSpace(r.URL.Query().Get("workspace_id"))
	if wsID != "" {
		return loadKFChannel(ctx, d, wsID)
	}
	if d == nil || d.DB == nil || d.DB.Pool == nil {
		return &kfChannelConfig{ContextWindow: 10, FallbackReply: "您好，人工客服正在为您接入，请稍候。"}, nil
	}
	corpID := strings.TrimSpace(r.URL.Query().Get("corp_id"))
	var foundWS string
	var err error
	if corpID != "" {
		err = d.DB.Pool.QueryRow(ctx, `SELECT workspace_id FROM wechat_kf_channels WHERE corp_id=$1 LIMIT 1`, corpID).Scan(&foundWS)
	} else {
		err = d.DB.Pool.QueryRow(ctx, `SELECT workspace_id FROM wechat_kf_channels ORDER BY updated_at DESC LIMIT 1`).Scan(&foundWS)
	}
	if err != nil {
		return &kfChannelConfig{ContextWindow: 10, FallbackReply: "您好，人工客服正在为您接入，请稍候。"}, err
	}
	return loadKFChannel(ctx, d, foundWS)
}

// handleWeChatCallbackVerify 处理企业微信 GET URL 验证回调（支持官方 AES 加密验签与明文联调模式）。
func handleWeChatCallbackVerify(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		msgSig := strings.TrimSpace(q.Get("msg_signature"))
		if msgSig == "" {
			msgSig = strings.TrimSpace(q.Get("signature"))
		}
		ts := strings.TrimSpace(q.Get("timestamp"))
		nonce := strings.TrimSpace(q.Get("nonce"))
		echostr := strings.TrimSpace(q.Get("echostr"))
		if echostr == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少 echostr 参数")
			return
		}
		cfg, _ := resolveCallbackChannel(r.Context(), d, r)
		// 明文联调模式（未配置回调 Token/AESKey 或显式 plaintext=1）
		if q.Get("plaintext") == "1" || (cfg.CallbackToken == "" && cfg.EncodingAESKey == "") {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(echostr))
			return
		}
		if cfg.CallbackToken != "" && !verifyWeChatSignature(cfg.CallbackToken, ts, nonce, echostr, msgSig) {
			common.Error(w, http.StatusForbidden, common.CodeForbidden, "企业微信回调签名校验失败")
			return
		}
		plainEcho := echostr
		if cfg.EncodingAESKey != "" {
			plainBytes, _, err := decryptWeChatAES(cfg.EncodingAESKey, echostr, cfg.CorpID)
			if err != nil {
				common.Error(w, http.StatusForbidden, common.CodeForbidden, "企业微信 echostr AES 解密失败: "+err.Error())
				return
			}
			plainEcho = string(plainBytes)
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(plainEcho))
	}
}

// handleWeChatCallbackEvent 处理企业微信 POST 客户消息回调（免用户 JWT，支持 AES-CBC 加密与明文联调）。
func handleWeChatCallbackEvent(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(io.LimitReader(r.Body, 4*1024*1024))
		if err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "读取回调请求体失败")
			return
		}
		cfg, _ := resolveCallbackChannel(r.Context(), d, r)
		q := r.URL.Query()
		msgSig := strings.TrimSpace(q.Get("msg_signature"))
		ts := strings.TrimSpace(q.Get("timestamp"))
		nonce := strings.TrimSpace(q.Get("nonce"))

		var externalUserID, customerName, content, msgType string
		encryptedMode := false

		trimmed := strings.TrimSpace(string(body))
		if strings.HasPrefix(trimmed, "{") {
			var jp struct {
				ExternalUserID string `json:"external_user_id"`
				CustomerName   string `json:"customer_name"`
				Content        string `json:"content"`
				MsgType        string `json:"msg_type"`
			}
			if err := json.Unmarshal(body, &jp); err != nil {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "解析明文 JSON 回调失败")
				return
			}
			externalUserID, customerName, content, msgType = jp.ExternalUserID, jp.CustomerName, jp.Content, jp.MsgType
		} else {
			var outer WeChatCallbackXML
			if err := xml.Unmarshal(body, &outer); err != nil {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "解析企业微信 XML 回调失败")
				return
			}
			inner := outer
			if outer.Encrypt != "" {
				encryptedMode = true
				if cfg.CallbackToken != "" && !verifyWeChatSignature(cfg.CallbackToken, ts, nonce, outer.Encrypt, msgSig) {
					common.Error(w, http.StatusForbidden, common.CodeForbidden, "回调消息签名验证失败")
					return
				}
				plainBytes, _, err := decryptWeChatAES(cfg.EncodingAESKey, outer.Encrypt, cfg.CorpID)
				if err != nil {
					common.Error(w, http.StatusForbidden, common.CodeForbidden, "回调消息 AES 解密失败: "+err.Error())
					return
				}
				if err := xml.Unmarshal(plainBytes, &inner); err != nil {
					common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "解析解密后的内部 XML 失败")
					return
				}
			}
			externalUserID = inner.FromUserName
			customerName = inner.FromUserName
			content = inner.Content
			msgType = inner.MsgType
			if content == "" && inner.Event != "" {
				content = "[事件通知:" + inner.Event + "]"
			}
		}

		if externalUserID == "" {
			externalUserID = "wx_guest_" + strconv.FormatInt(time.Now().Unix(), 10)
		}
		if msgType == "" {
			msgType = "text"
		}

		replyText, replySource, convID := processInboundKFMessage(r.Context(), d, cfg, externalUserID, customerName, msgType, content, string(body))

		if strings.HasPrefix(trimmed, "{") {
			common.OK(w, map[string]any{
				"conversation_id": convID, "reply": replyText, "source": replySource,
			})
			return
		}
		if replyText == "" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("success"))
			return
		}
		plainReply := `<xml><ToUserName><![CDATA[` + externalUserID + `]]></ToUserName><FromUserName><![CDATA[` + cfg.CorpID + `]]></FromUserName><CreateTime>` +
			strconv.FormatInt(time.Now().Unix(), 10) + `</CreateTime><MsgType><![CDATA[text]]></MsgType><Content><![CDATA[` + replyText + `]]></Content></xml>`
		if encryptedMode && cfg.EncodingAESKey != "" && cfg.CallbackToken != "" {
			enc, err := encryptWeChatAES(cfg.EncodingAESKey, []byte(plainReply), cfg.CorpID)
			if err == nil {
				nowTS := strconv.FormatInt(time.Now().Unix(), 10)
				if nonce == "" {
					nonce = "opc"
				}
				sig := computeWeChatSignature(cfg.CallbackToken, nowTS, nonce, enc)
				outXML, _ := xml.Marshal(WeChatEncryptedReplyXML{
					Encrypt: cdataStr{Value: enc}, MsgSignature: cdataStr{Value: sig},
					TimeStamp: nowTS, Nonce: cdataStr{Value: nonce},
				})
				w.Header().Set("Content-Type", "application/xml; charset=utf-8")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write(outXML)
				return
			}
		}
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(plainReply))
	}
}

func processInboundKFMessage(ctx context.Context, d *common.Deps, cfg *kfChannelConfig, extUID, custName, msgType, content, raw string) (string, string, string) {
	convID := newID("kfc")
	convStatus := "ai"
	history := make([]srvor.ChatMessage, 0)

	if d != nil && d.DB != nil && d.DB.Pool != nil && cfg.WorkspaceID != "" {
		err := d.DB.Pool.QueryRow(ctx, `
			INSERT INTO kf_conversations(id, workspace_id, external_user_id, customer_name, status, unread_count, last_message_preview, last_message_at)
			VALUES($1,$2,$3,$4,'ai',1,$5,NOW())
			ON CONFLICT (workspace_id, external_user_id)
			DO UPDATE SET unread_count = kf_conversations.unread_count + 1,
			              last_message_preview = EXCLUDED.last_message_preview,
			              last_message_at = NOW(), updated_at = NOW()
			RETURNING id, status
		`, convID, cfg.WorkspaceID, extUID, custName, content).Scan(&convID, &convStatus)
		if err == nil {
			inMsgID := newID("kfm")
			_, _ = d.DB.Pool.Exec(ctx, `
				INSERT INTO kf_messages(id, conversation_id, direction, source, msg_type, content, raw_payload)
				VALUES($1,$2,'inbound','customer',$3,$4,$5::jsonb)
			`, inMsgID, convID, msgType, content, marshalJSON(map[string]any{"raw": raw}, "{}"))
			publishKFMessageSSE(ctx, d, cfg.WorkspaceID, map[string]any{
				"conversation_id": convID, "message_id": inMsgID, "direction": "inbound",
				"source": "customer", "content": content, "created_at": time.Now(),
			})
			history = loadRecentKFHistory(ctx, d, convID, cfg.ContextWindow)
		}
	}

	if convStatus == "human" || convStatus == "closed" {
		return "", "human_takeover", convID
	}
	if cfg.ID != "" && !cfg.AutoReply {
		return "", "auto_reply_disabled", convID
	}
	rules := loadKFRules(ctx, d, cfg.WorkspaceID)
	replyText, dbSource, shortSource, matchedID := generateKFReply(ctx, d, cfg, rules, history, content)
	if d != nil && d.DB != nil && d.DB.Pool != nil && cfg.WorkspaceID != "" && replyText != "" {
		outMsgID := newID("kfm")
		_, _ = d.DB.Pool.Exec(ctx, `
			INSERT INTO kf_messages(id, conversation_id, direction, source, msg_type, content, raw_payload)
			VALUES($1,$2,'outbound',$3,'text',$4,$5::jsonb)
		`, outMsgID, convID, dbSource, replyText, marshalJSON(map[string]any{"matched_rule_id": matchedID}, "{}"))
		_, _ = d.DB.Pool.Exec(ctx, `UPDATE kf_conversations SET last_message_preview=$2, last_message_at=NOW(), updated_at=NOW() WHERE id=$1`, convID, replyText)
		publishKFMessageSSE(ctx, d, cfg.WorkspaceID, map[string]any{
			"conversation_id": convID, "message_id": outMsgID, "direction": "outbound",
			"source": shortSource, "db_source": dbSource, "content": replyText, "created_at": time.Now(),
		})
	}
	return replyText, shortSource, convID
}

func loadRecentKFHistory(ctx context.Context, d *common.Deps, convID string, limit int) []srvor.ChatMessage {
	if limit <= 0 {
		limit = 10
	}
	rows, err := d.DB.Pool.Query(ctx, `
		SELECT direction, content FROM kf_messages
		WHERE conversation_id=$1 ORDER BY created_at DESC LIMIT $2
	`, convID, limit)
	if err != nil {
		return nil
	}
	defer rows.Close()
	rev := make([]srvor.ChatMessage, 0, limit)
	for rows.Next() {
		var dir, text string
		if rows.Scan(&dir, &text) == nil {
			role := "user"
			if dir == "outbound" {
				role = "assistant"
			}
			rev = append(rev, srvor.ChatMessage{Role: role, Content: text})
		}
	}
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	return rev
}
