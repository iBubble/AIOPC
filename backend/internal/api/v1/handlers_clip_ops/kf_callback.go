package handlers_clip_ops

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/srvor"
)

var (
	// 使用 64 分片固定互斥锁池替代无界 map，防止高并发长周期运行内存泄漏。
	kfSyncShards      [64]sync.Mutex
	kfCallbackTestMu  sync.RWMutex
	kfCallbackTestCfg *kfChannelConfig
)

func setKFCallbackTestChannelForTest(cfg *kfChannelConfig) func() {
	kfCallbackTestMu.Lock()
	prev := kfCallbackTestCfg
	kfCallbackTestCfg = cfg
	kfCallbackTestMu.Unlock()
	return func() {
		kfCallbackTestMu.Lock()
		kfCallbackTestCfg = prev
		kfCallbackTestMu.Unlock()
	}
}

func acquireKFSyncLock(key string) func() {
	sum := sha256.Sum256([]byte(key))
	mu := &kfSyncShards[sum[0]&63]
	mu.Lock()
	return mu.Unlock
}

func resolveCallbackChannelByOpenKf(ctx context.Context, d *common.Deps, openKfID string) (*kfChannelConfig, bool) {
	if d == nil || d.DB == nil || d.DB.Pool == nil || strings.TrimSpace(openKfID) == "" {
		return nil, false
	}
	var foundWS string
	if err := d.DB.Pool.QueryRow(ctx, `SELECT workspace_id FROM wechat_kf_channels WHERE open_kfid=$1 LIMIT 1`, strings.TrimSpace(openKfID)).Scan(&foundWS); err == nil && foundWS != "" {
		cfg, loadErr := loadKFChannel(ctx, d, foundWS)
		return cfg, loadErr == nil
	}
	return nil, false
}

func resolveCallbackChannel(ctx context.Context, d *common.Deps, r *http.Request) (*kfChannelConfig, error) {
	if d == nil || d.DB == nil || d.DB.Pool == nil {
		kfCallbackTestMu.RLock()
		testCfg := kfCallbackTestCfg
		kfCallbackTestMu.RUnlock()
		if testCfg != nil {
			cp := *testCfg
			return &cp, nil
		}
		return &kfChannelConfig{ContextWindow: 10, FallbackReply: "您好，人工客服正在为您接入，请稍候。"}, nil
	}
	wsID := strings.TrimSpace(r.URL.Query().Get("workspace_id"))
	if wsID != "" {
		return loadKFChannel(ctx, d, wsID)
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

func requiresEncryptedCallback(cfg *kfChannelConfig) bool {
	return cfg != nil && (strings.TrimSpace(cfg.CallbackToken) != "" || strings.TrimSpace(cfg.EncodingAESKey) != "")
}

// handleWeChatCallbackVerify 处理企业微信 GET URL 验证回调（配置回调密钥后强制验签解密，未配置时支持联调明文）。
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
		cfg, resolveErr := resolveCallbackChannel(r.Context(), d, r)
		if resolveErr != nil && (strings.TrimSpace(q.Get("workspace_id")) != "" || strings.TrimSpace(q.Get("corp_id")) != "") {
			common.Error(w, http.StatusForbidden, common.CodeForbidden, "未找到匹配的企业微信回调渠道配置")
			return
		}
		if !requiresEncryptedCallback(cfg) {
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
		cfg, resolveErr := resolveCallbackChannel(r.Context(), d, r)
		q := r.URL.Query()
		if resolveErr != nil && (strings.TrimSpace(q.Get("workspace_id")) != "" || strings.TrimSpace(q.Get("corp_id")) != "") {
			common.Error(w, http.StatusForbidden, common.CodeForbidden, "未找到匹配的企业微信回调渠道配置")
			return
		}
		strictEncrypt := requiresEncryptedCallback(cfg)
		msgSig := strings.TrimSpace(q.Get("msg_signature"))
		if msgSig == "" {
			msgSig = strings.TrimSpace(q.Get("signature"))
		}
		ts := strings.TrimSpace(q.Get("timestamp"))
		nonce := strings.TrimSpace(q.Get("nonce"))

		var externalUserID, customerName, content, msgType string
		encryptedMode := false

		trimmed := strings.TrimSpace(string(body))
		if strings.HasPrefix(trimmed, "{") {
			if strictEncrypt {
				common.Error(w, http.StatusForbidden, common.CodeForbidden, "已配置企业微信回调验签/加密凭据，禁止明文 JSON 回调绕过")
				return
			}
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
			if strictEncrypt && strings.TrimSpace(outer.Encrypt) == "" {
				common.Error(w, http.StatusForbidden, common.CodeForbidden, "已配置企业微信回调验签/加密凭据，回调必须携带 Encrypt 密文")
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
			if strings.EqualFold(strings.TrimSpace(inner.Event), "kf_msg_or_event") {
				targetKfID := strings.TrimSpace(inner.OpenKfID)
				if targetKfID != "" && (cfg.OpenKfID == "" || (strings.TrimSpace(q.Get("workspace_id")) == "" && cfg.OpenKfID != targetKfID)) {
					if matchedCfg, ok := resolveCallbackChannelByOpenKf(r.Context(), d, targetKfID); ok && (cfg.CorpID == "" || matchedCfg.CorpID == cfg.CorpID) {
						cfg = matchedCfg
					}
				}
				if targetKfID == "" {
					targetKfID = cfg.OpenKfID
				}
				// 企微要求 5 秒内同步确认，先立即返回 200 success，后台加锁异步拉取 sync_msg
				w.Header().Set("Content-Type", "text/plain; charset=utf-8")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte("success"))
				if cfg.OpenKfID == "" || targetKfID == "" || cfg.OpenKfID == targetKfID {
					cbToken := strings.TrimSpace(inner.Token)
					cfgCopy := *cfg
					go func() {
						bgCtx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
						defer cancel()
						if _, syncErr := syncAndProcessWecomKF(bgCtx, d, &cfgCopy, cbToken, targetKfID); syncErr != nil {
							slog.Warn("后台同步企微客服消息失败", "workspace_id", cfgCopy.WorkspaceID, "open_kfid", targetKfID, "error", syncErr)
						}
					}()
				}
				return
			}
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
				INSERT INTO kf_messages(id, workspace_id, conversation_id, direction, source, msg_type, content, raw_payload)
				VALUES($1,$2,$3,'inbound','customer',$4,$5,$6::jsonb)
			`, inMsgID, cfg.WorkspaceID, convID, msgType, content, marshalJSON(map[string]any{"raw": raw, "status": "received"}, "{}"))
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
			INSERT INTO kf_messages(id, workspace_id, conversation_id, direction, source, msg_type, content, raw_payload)
			VALUES($1,$2,$3,'outbound',$4,'text',$5,$6::jsonb)
		`, outMsgID, cfg.WorkspaceID, convID, dbSource, replyText, marshalJSON(map[string]any{"matched_rule_id": matchedID, "status": "accepted"}, "{}"))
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

type wecomSyncSummary struct {
	Fetched     int      `json:"fetched"`
	Stored      int      `json:"stored"`
	Duplicates  int      `json:"duplicates"`
	Scheduled   int      `json:"scheduled"`
	Cursor      string   `json:"cursor"`
	Pages       int      `json:"pages"`
	DebounceIDs []string `json:"debounce_ids,omitempty"`
}

const kfMemDedupMaxEntries = 4096

var (
	kfMemDedupMu    sync.Mutex
	kfMemDedupMap   = map[string]struct{}{}
	kfMemDedupOrder []string
)

// syncAndProcessWecomKF 加锁分页调用企微 kf/sync_msg，推进 sync_cursor 与 last_sync_at，按 external_msg_id 去重并触发防抖自动回复。
func syncAndProcessWecomKF(ctx context.Context, d *common.Deps, cfg *kfChannelConfig, callbackToken, openKfID string) (*wecomSyncSummary, error) {
	if cfg == nil {
		return &wecomSyncSummary{}, nil
	}
	targetKfID := strings.TrimSpace(openKfID)
	if targetKfID == "" {
		targetKfID = strings.TrimSpace(cfg.OpenKfID)
	}
	unlock := acquireKFSyncLock(cfg.WorkspaceID + ":" + targetKfID)
	defer unlock()

	liveCfg := cfg
	if d != nil && d.DB != nil && d.DB.Pool != nil && cfg.WorkspaceID != "" {
		if loaded, err := loadKFChannel(ctx, d, cfg.WorkspaceID); err == nil && loaded.ID != "" {
			liveCfg = loaded
			if targetKfID == "" {
				targetKfID = loaded.OpenKfID
			}
		}
	}
	if strings.TrimSpace(liveCfg.CorpID) == "" || strings.TrimSpace(liveCfg.Secret) == "" {
		return &wecomSyncSummary{}, nil
	}

	client := NewWecomKFClient(d, "")
	cursor := strings.TrimSpace(liveCfg.SyncCursor)
	summary := &wecomSyncSummary{Cursor: cursor}

	for page := 0; page < 20; page++ {
		res, err := client.SyncMsg(ctx, liveCfg.CorpID, liveCfg.Secret, WecomSyncMsgRequest{
			Cursor:      cursor,
			Token:       callbackToken,
			OpenKfID:    targetKfID,
			Limit:       1000,
			VoiceFormat: 0,
		})
		if err != nil {
			return summary, err
		}
		summary.Pages++
		summary.Fetched += len(res.MsgList)

		for _, rawMsg := range res.MsgList {
			nm := normalizeWecomSyncMessage(rawMsg)
			if nm.MsgType == "event" && strFromAny(nm.RawPayload["event_type"]) == "msg_send_fail" {
				if failID := strFromAny(nm.RawPayload["fail_msgid"]); failID != "" && d != nil && d.DB != nil && d.DB.Pool != nil {
					_, _ = d.DB.Pool.Exec(ctx, `
						UPDATE kf_messages
						SET raw_payload = jsonb_set(COALESCE(raw_payload, '{}'::jsonb), '{status}', '"failed"'::jsonb, true)
						WHERE workspace_id=$1 AND external_msg_id=$2
					`, liveCfg.WorkspaceID, failID)
				}
			}
			if nm.ExternalUserID == "" || nm.OpenKfID == "" {
				continue
			}
			convID, msgID, convStatus, duplicate, pErr := persistWecomSyncMessage(ctx, d, liveCfg.WorkspaceID, nm)
			if pErr != nil {
				slog.Warn("落库企微同步消息失败", "external_msg_id", nm.ExternalMsgID, "error", pErr)
				continue
			}
			if duplicate {
				summary.Duplicates++
				continue
			}
			summary.Stored++
			if nm.Direction == "inbound" && nm.Source == "customer" && nm.MsgType == "text" && nm.Content != "" {
				if convStatus != "human" && convStatus != "closed" && (liveCfg.ID == "" || liveCfg.AutoReply) {
					debID := scheduleKFDebouncedReply(d, liveCfg, convID, nm.ExternalUserID, msgID, nm.Content, true)
					summary.Scheduled++
					summary.DebounceIDs = append(summary.DebounceIDs, debID)
				}
			}
		}

		prevCursor := cursor
		nextCur := strings.TrimSpace(res.NextCursor)
		if nextCur != "" {
			cursor = nextCur
			summary.Cursor = nextCur
		}
		if d != nil && d.DB != nil && d.DB.Pool != nil && liveCfg.WorkspaceID != "" {
			if nextCur != "" {
				_, _ = d.DB.Pool.Exec(ctx, `
					UPDATE wechat_kf_channels SET sync_cursor=$2, last_sync_at=NOW(), updated_at=NOW()
					WHERE workspace_id=$1
				`, liveCfg.WorkspaceID, nextCur)
			} else {
				_, _ = d.DB.Pool.Exec(ctx, `
					UPDATE wechat_kf_channels SET last_sync_at=NOW(), updated_at=NOW() WHERE workspace_id=$1
				`, liveCfg.WorkspaceID)
			}
		}
		if !bool(res.HasMore) || nextCur == "" || nextCur == prevCursor {
			break
		}
	}
	return summary, nil
}

func persistWecomSyncMessage(ctx context.Context, d *common.Deps, workspaceID string, nm normalizedWecomMsg) (convID, msgID, convStatus string, duplicate bool, err error) {
	convID = newID("kfc")
	msgID = newID("kfm")
	convStatus = "ai"
	preview := nm.Content
	if preview == "" {
		preview = "[" + nm.MsgType + "]"
	}

	if d == nil || d.DB == nil || d.DB.Pool == nil || workspaceID == "" {
		sum := sha256.Sum256([]byte(workspaceID + ":" + nm.ExternalUserID))
		convID = "kfc_" + hex.EncodeToString(sum[:6])
		if nm.ExternalMsgID != "" {
			key := workspaceID + ":" + nm.ExternalMsgID
			kfMemDedupMu.Lock()
			_, exists := kfMemDedupMap[key]
			if !exists {
				for len(kfMemDedupOrder) >= kfMemDedupMaxEntries {
					evict := kfMemDedupOrder[0]
					kfMemDedupOrder = kfMemDedupOrder[1:]
					delete(kfMemDedupMap, evict)
				}
				kfMemDedupMap[key] = struct{}{}
				kfMemDedupOrder = append(kfMemDedupOrder, key)
			}
			kfMemDedupMu.Unlock()
			if exists {
				return convID, "", convStatus, true, nil
			}
		}
		return convID, msgID, convStatus, false, nil
	}

	err = d.DB.Pool.QueryRow(ctx, `
		INSERT INTO kf_conversations(id, workspace_id, external_user_id, customer_name, status, unread_count, last_message_preview, last_message_at)
		VALUES($1,$2,$3,$4,'ai',0,$5,$6)
		ON CONFLICT (workspace_id, external_user_id)
		DO UPDATE SET updated_at = NOW()
		RETURNING id, status
	`, convID, workspaceID, nm.ExternalUserID, nm.ExternalUserID, preview, nm.SendTime).Scan(&convID, &convStatus)
	if err != nil {
		return "", "", "", false, err
	}

	tag, err := d.DB.Pool.Exec(ctx, `
		INSERT INTO kf_messages(id, workspace_id, conversation_id, external_msg_id, direction, source, msg_type, content, raw_payload, created_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9::jsonb,$10)
		ON CONFLICT (workspace_id, external_msg_id)
		WHERE workspace_id <> '' AND external_msg_id <> ''
		DO NOTHING
	`, msgID, workspaceID, convID, nm.ExternalMsgID, nm.Direction, nm.Source, nm.MsgType, nm.Content, marshalJSON(nm.RawPayload, "{}"), nm.SendTime)
	if err != nil {
		return convID, "", convStatus, false, err
	}
	if tag.RowsAffected() == 0 {
		return convID, "", convStatus, true, nil
	}

	inc := 0
	if nm.Direction == "inbound" {
		inc = 1
	}
	_, _ = d.DB.Pool.Exec(ctx, `
		UPDATE kf_conversations
		SET unread_count = unread_count + $2,
		    last_message_preview = $3,
		    last_message_at = GREATEST(last_message_at, $4),
		    updated_at = NOW()
		WHERE id = $1
	`, convID, inc, preview, nm.SendTime)

	publishKFMessageSSE(ctx, d, workspaceID, map[string]any{
		"id":              msgID,
		"conversation_id": convID,
		"direction":       nm.Direction,
		"source":          mapKFMessageSourceShort(nm.Source),
		"db_source":       nm.Source,
		"msg_type":        nm.MsgType,
		"content":         nm.Content,
		"status":          strFromAny(nm.RawPayload["status"]),
		"external_msg_id": nm.ExternalMsgID,
		"created_at":      nm.SendTime,
	})
	return convID, msgID, convStatus, false, nil
}
