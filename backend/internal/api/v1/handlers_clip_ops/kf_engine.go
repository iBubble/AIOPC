package handlers_clip_ops

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/srvor"
	"github.com/ai-opc/opc-server/internal/sse"
)

type kfChannelConfig struct {
	ID              string
	WorkspaceID     string
	CorpID          string
	OpenKfID        string
	Secret          string
	CallbackToken   string
	EncodingAESKey  string
	AutoReply       bool
	ReplyDelayMS    int
	ContextWindow   int
	FallbackReply   string
	SystemPrompt    string
	LLMModel        string
	Temperature     float64
	WeChatOpenAppID string
	SyncCursor      string
	LastSyncAt      *time.Time
}

type kfRuleItem struct {
	ID        string   `json:"id"`
	Priority  int      `json:"priority"`
	MatchMode string   `json:"match_mode"` // any | all | exact | prefix
	Keywords  []string `json:"keywords"`
	ReplyText string   `json:"reply_text"`
	Enabled   bool     `json:"enabled"`
}

// kfHandoffRule 定义「建议转人工条件规则」结构（对齐说明书 p.17-19 原版四大场景）。
type kfHandoffRule struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Keywords    []string `json:"keywords"`
	Action      string   `json:"action"` // suggest_handoff | auto_handoff
	Enabled     bool     `json:"enabled"`
}

func loadKFChannel(ctx context.Context, d *common.Deps, workspaceID string) (*kfChannelConfig, error) {
	cfg := &kfChannelConfig{
		WorkspaceID:   workspaceID,
		ContextWindow: 10,
		ReplyDelayMS:  1500,
		FallbackReply: "您好，人工客服正在为您接入，请稍候。",
		LLMModel:      "qwen3.8-27b",
		Temperature:   0.3,
	}
	if d == nil || d.DB == nil || d.DB.Pool == nil {
		return cfg, nil
	}
	var secEnc, tokEnc, aesEnc string
	err := d.DB.Pool.QueryRow(ctx, `
		SELECT id, corp_id, open_kfid, secret_encrypted, callback_token_encrypted, encoding_aes_key_encrypted,
		       auto_reply_enabled, reply_delay_ms, context_window, fallback_reply, system_prompt,
		       llm_model, temperature, wechat_open_appid, COALESCE(sync_cursor, ''), last_sync_at
		FROM wechat_kf_channels WHERE workspace_id=$1
	`, workspaceID).Scan(
		&cfg.ID, &cfg.CorpID, &cfg.OpenKfID, &secEnc, &tokEnc, &aesEnc,
		&cfg.AutoReply, &cfg.ReplyDelayMS, &cfg.ContextWindow, &cfg.FallbackReply,
		&cfg.SystemPrompt, &cfg.LLMModel, &cfg.Temperature, &cfg.WeChatOpenAppID,
		&cfg.SyncCursor, &cfg.LastSyncAt,
	)
	if err != nil {
		return cfg, err
	}
	if d.Cipher != nil {
		cfg.Secret, _ = d.Cipher.Decrypt(secEnc)
		cfg.CallbackToken, _ = d.Cipher.Decrypt(tokEnc)
		cfg.EncodingAESKey, _ = d.Cipher.Decrypt(aesEnc)
	}
	if cfg.ContextWindow < 2 || cfg.ContextWindow > 50 {
		cfg.ContextWindow = 10
	}
	return cfg, nil
}

// matchKFRules 按 priority 升序执行 4 种模式关键词匹配（any / all / exact / prefix）。
func matchKFRules(rules []kfRuleItem, message string) (kfRuleItem, bool) {
	text := strings.ToLower(strings.TrimSpace(message))
	if text == "" {
		return kfRuleItem{}, false
	}
	for _, rule := range rules {
		if !rule.Enabled || len(rule.Keywords) == 0 {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(rule.MatchMode)) {
		case "exact":
			for _, kw := range rule.Keywords {
				if k := strings.ToLower(strings.TrimSpace(kw)); k != "" && text == k {
					return rule, true
				}
			}
		case "prefix":
			for _, kw := range rule.Keywords {
				if k := strings.ToLower(strings.TrimSpace(kw)); k != "" && strings.HasPrefix(text, k) {
					return rule, true
				}
			}
		case "all":
			matchedAll := true
			validCount := 0
			for _, kw := range rule.Keywords {
				if k := strings.ToLower(strings.TrimSpace(kw)); k != "" {
					validCount++
					if !strings.Contains(text, k) {
						matchedAll = false
						break
					}
				}
			}
			if validCount > 0 && matchedAll {
				return rule, true
			}
		default: // any
			for _, kw := range rule.Keywords {
				if k := strings.ToLower(strings.TrimSpace(kw)); k != "" && strings.Contains(text, k) {
					return rule, true
				}
			}
		}
	}
	return kfRuleItem{}, false
}

// generateKFReply 执行标准三级客服回复链路：优先级关键词话术 -> AI 大脑(含历史上下文) -> 失败兜底回复。
func generateKFReply(
	ctx context.Context, d *common.Deps, cfg *kfChannelConfig, rules []kfRuleItem,
	history []srvor.ChatMessage, userText string,
) (replyText, source, shortSource, matchedRuleID string) {
	if rule, ok := matchKFRules(rules, userText); ok {
		return rule.ReplyText, "rule_reply", "rule", rule.ID
	}

	sysPrompt := strings.TrimSpace(cfg.SystemPrompt)
	if sysPrompt == "" {
		sysPrompt = "你是专业友善的企业微信智能客服助理，请基于上下文简明准确地回复客户咨询。"
	}
	msgs := make([]srvor.ChatMessage, 0, len(history)+2)
	msgs = append(msgs, srvor.ChatMessage{Role: "system", Content: sysPrompt})
	maxHist := cfg.ContextWindow
	if maxHist < 2 {
		maxHist = 2
	}
	if maxHist > 50 {
		maxHist = 50
	}
	if len(history) > maxHist {
		history = history[len(history)-maxHist:]
	}
	msgs = append(msgs, history...)
	msgs = append(msgs, srvor.ChatMessage{Role: "user", Content: userText})

	if ans, _, err := runLLMChat(ctx, d, cfg.WorkspaceID, "kf_llm", cfg.LLMModel, msgs, cfg.Temperature, 1024); err == nil && ans != "" {
		return ans, "ai_agent", "ai", ""
	}
	fallback := strings.TrimSpace(cfg.FallbackReply)
	if fallback == "" {
		fallback = "您好，人工客服正在为您接入，请稍候。"
	}
	return fallback, "ai_agent", "ai", ""
}

func loadKFRules(ctx context.Context, d *common.Deps, workspaceID string) []kfRuleItem {
	rules := make([]kfRuleItem, 0)
	if d == nil || d.DB == nil || d.DB.Pool == nil {
		return rules
	}
	rows, err := d.DB.Pool.Query(ctx, `
		SELECT id, priority, match_mode, keywords, reply_text, enabled
		FROM kf_reply_rules WHERE workspace_id=$1 ORDER BY priority ASC, created_at ASC
	`, workspaceID)
	if err != nil {
		return rules
	}
	defer rows.Close()
	for rows.Next() {
		var r kfRuleItem
		var kwRaw []byte
		if rows.Scan(&r.ID, &r.Priority, &r.MatchMode, &kwRaw, &r.ReplyText, &r.Enabled) == nil {
			_ = json.Unmarshal(kwRaw, &r.Keywords)
			rules = append(rules, r)
		}
	}
	return rules
}

func publishKFMessageSSE(ctx context.Context, d *common.Deps, workspaceID string, payload map[string]any) {
	if d == nil || d.SSE == nil || workspaceID == "" {
		return
	}
	_ = d.SSE.Publish(ctx, sse.WorkspaceChannel(workspaceID), sse.Event{
		Type: "kf.message",
		Data: payload,
	})
}

func defaultKFHandoffRules() []kfHandoffRule {
	return []kfHandoffRule{
		{
			ID: "ho_refund_contract", Title: "退款、赔付与合同承诺", Action: "suggest_handoff", Enabled: true,
			Description: "涉及退款退货、违约赔付、发票与正式合同承诺时建议由人工客服确认",
			Keywords:    []string{"退款", "退货", "赔付", "赔偿", "合同", "发票", "违约"},
		},
		{
			ID: "ho_special_discount", Title: "特殊价格和超权限折扣", Action: "suggest_handoff", Enabled: true,
			Description: "涉及超权限折扣、底价特批、代理返点或大额商务报价时建议转人工",
			Keywords:    []string{"折扣", "优惠价", "底价", "特批", "代理价", "返点"},
		},
		{
			ID: "ho_complaint_emotion", Title: "持续负面情绪或投诉升级", Action: "auto_handoff", Enabled: true,
			Description: "客户表达强烈不满、投诉维权或明确要求人工接待时建议或自动转接人工",
			Keywords:    []string{"投诉", "举报", "差评", "骗子", "欺诈", "消协", "转人工"},
		},
		{
			ID: "ho_inventory_policy", Title: "模型无法确认的库存、物流或政策", Action: "suggest_handoff", Enabled: true,
			Description: "涉及实时库存、加急物流或最新未公告政策时由工作人员核实",
			Keywords:    []string{"库存", "物流", "加急发货", "定制政策", "线下签约"},
		},
	}
}

func loadKFHandoffRules(ctx context.Context, d *common.Deps, workspaceID string) ([]kfHandoffRule, bool) {
	if d == nil || d.DB == nil || d.DB.Pool == nil || strings.TrimSpace(workspaceID) == "" {
		return defaultKFHandoffRules(), true
	}
	var raw []byte
	err := d.DB.Pool.QueryRow(ctx, `
		SELECT COALESCE(settings->'kf_handoff_rules', 'null'::jsonb)
		FROM workspaces WHERE id=$1
	`, workspaceID).Scan(&raw)
	if err != nil || len(raw) == 0 || string(raw) == "null" {
		return defaultKFHandoffRules(), true
	}
	var items []kfHandoffRule
	if err := json.Unmarshal(raw, &items); err != nil {
		return defaultKFHandoffRules(), true
	}
	return items, false
}

func saveKFHandoffRules(ctx context.Context, d *common.Deps, workspaceID string, rules []kfHandoffRule) error {
	if d == nil || d.DB == nil || d.DB.Pool == nil {
		return nil
	}
	_, err := d.DB.Pool.Exec(ctx, `
		UPDATE workspaces
		SET settings = jsonb_set(COALESCE(settings, '{}'::jsonb), '{kf_handoff_rules}', $2::jsonb, true),
		    updated_at = NOW()
		WHERE id=$1
	`, workspaceID, marshalJSON(rules, "[]"))
	return err
}

func matchKFHandoffRules(rules []kfHandoffRule, message string) (kfHandoffRule, bool) {
	text := strings.ToLower(strings.TrimSpace(message))
	if text == "" {
		return kfHandoffRule{}, false
	}
	for _, r := range rules {
		if !r.Enabled || len(r.Keywords) == 0 {
			continue
		}
		for _, kw := range r.Keywords {
			if k := strings.ToLower(strings.TrimSpace(kw)); k != "" && strings.Contains(text, k) {
				return r, true
			}
		}
	}
	return kfHandoffRule{}, false
}

// deliverKFOutboundText 持久化出站消息并调用企微 kf/send_msg 真实投递，记录 accepted/failed 回执。
func deliverKFOutboundText(
	ctx context.Context, d *common.Deps, cfg *kfChannelConfig,
	convID, extUID, dbSource, shortSource, content string, meta map[string]any,
) (map[string]any, error) {
	safeContent := cleanAndTruncateWecomText(content, wecomMaxTextBytes)
	msgID := newID("kfm")
	now := time.Now()
	if meta == nil {
		meta = map[string]any{}
	}
	meta["status"] = "sending"

	if d != nil && d.DB != nil && d.DB.Pool != nil {
		_, err := d.DB.Pool.Exec(ctx, `
			INSERT INTO kf_messages(id, workspace_id, conversation_id, direction, source, msg_type, content, raw_payload, created_at)
			VALUES($1,$2,$3,'outbound',$4,'text',$5,$6::jsonb,$7)
		`, msgID, cfg.WorkspaceID, convID, dbSource, safeContent, marshalJSON(meta, "{}"), now)
		if err != nil {
			return nil, err
		}
	}

	status := "accepted"
	errMsg := ""
	wxMsgID := ""
	var sendErr error

	if cfg.CorpID == "" || cfg.Secret == "" || cfg.OpenKfID == "" {
		status = "failed"
		errMsg = "企业微信渠道凭证未配置完整（缺少 CorpID / Secret / OpenKfID），无法发送给企微客户"
		sendErr = &WecomAPIError{ErrCode: 40000, ErrMsg: errMsg}
	} else {
		client := NewWecomKFClient(d, "")
		res, err := client.SendTextMsg(ctx, cfg.CorpID, cfg.Secret, extUID, cfg.OpenKfID, safeContent, sanitizeWecomMsgID(strings.TrimPrefix(msgID, "kfm_")))
		if err != nil {
			status = "failed"
			errMsg = err.Error()
			sendErr = err
		} else if res != nil {
			wxMsgID = strings.TrimSpace(res.MsgID)
		}
	}

	meta["status"] = status
	meta["error"] = errMsg
	if wxMsgID != "" {
		meta["msgid"] = wxMsgID
	}

	if d != nil && d.DB != nil && d.DB.Pool != nil {
		_, _ = d.DB.Pool.Exec(ctx, `
			UPDATE kf_messages SET external_msg_id=$2, raw_payload=$3::jsonb WHERE id=$1
		`, msgID, wxMsgID, marshalJSON(meta, "{}"))
		if status == "accepted" {
			_, _ = d.DB.Pool.Exec(ctx, `
				UPDATE kf_conversations
				SET last_message_preview=$2, last_message_at=NOW(), unread_count=0, updated_at=NOW()
				WHERE id=$1
			`, convID, safeContent)
		}
	}

	payload := map[string]any{
		"id":              msgID,
		"conversation_id": convID,
		"direction":       "outbound",
		"source":          shortSource,
		"db_source":       dbSource,
		"msg_type":        "text",
		"content":         safeContent,
		"status":          status,
		"error":           errMsg,
		"external_msg_id": wxMsgID,
		"created_at":      now,
	}
	publishKFMessageSSE(ctx, d, cfg.WorkspaceID, payload)
	return payload, sendErr
}

type kfPendingReplyRecord struct {
	ID             string    `json:"id"`
	SessionKey     string    `json:"session_key"`
	WorkspaceID    string    `json:"workspace_id"`
	ConversationID string    `json:"conversation_id"`
	InboundMsgID   string    `json:"inbound_msg_id"`
	Content        string    `json:"content"`
	Status         string    `json:"status"` // pending | superseded | dispatching | sent | failed | skipped
	SupersededBy   string    `json:"superseded_by,omitempty"`
	OutboundMsgID  string    `json:"outbound_msg_id,omitempty"`
	Generation     uint64    `json:"generation"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type kfDebounceSlot struct {
	generation   uint64
	timer        *time.Timer
	activeID     string
	pendingTexts []string
	lastActive   time.Time
}

const (
	kfDebounceSlotMax   = 512
	kfDebounceRecordMax = 500
)

var (
	kfDebounceMu      sync.Mutex
	kfDebounceSlots   = map[string]*kfDebounceSlot{}
	kfDebounceRecords = map[string]*kfPendingReplyRecord{}
	kfDebounceOrder   []string
)

// pruneKFDebounceMemoryLocked 清理空闲/过期防抖槽位并限制内存记录总数。
func pruneKFDebounceMemoryLocked(now time.Time) {
	for k, s := range kfDebounceSlots {
		if s == nil || (s.timer == nil && s.activeID == "" && now.Sub(s.lastActive) > 10*time.Minute) {
			delete(kfDebounceSlots, k)
		}
	}
	for len(kfDebounceSlots) > kfDebounceSlotMax {
		var oldestKey string
		var oldestAt time.Time
		for k, s := range kfDebounceSlots {
			if s.timer != nil {
				continue
			}
			if oldestKey == "" || s.lastActive.Before(oldestAt) {
				oldestKey = k
				oldestAt = s.lastActive
			}
		}
		if oldestKey == "" {
			break
		}
		delete(kfDebounceSlots, oldestKey)
	}
}

func getKFDebounceRecord(recordID string) (kfPendingReplyRecord, bool) {
	kfDebounceMu.Lock()
	defer kfDebounceMu.Unlock()
	rec, ok := kfDebounceRecords[recordID]
	if !ok || rec == nil {
		return kfPendingReplyRecord{}, false
	}
	return *rec, true
}

func markInboundMessageSuperseded(d *common.Deps, inboundMsgID, supersededByMsgID string) {
	if d == nil || d.DB == nil || d.DB.Pool == nil || inboundMsgID == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, _ = d.DB.Pool.Exec(ctx, `
		UPDATE kf_messages
		SET raw_payload = jsonb_set(
			jsonb_set(COALESCE(raw_payload, '{}'::jsonb), '{debounce_status}', '"superseded"'::jsonb, true),
			'{superseded_by}', to_jsonb($2::text), true
		)
		WHERE id=$1
	`, inboundMsgID, supersededByMsgID)
}

// scheduleKFDebouncedReply 按 reply_delay_ms 执行同会话防抖合并，窗口内旧待发记录标为 superseded 取消。
func scheduleKFDebouncedReply(
	d *common.Deps, cfg *kfChannelConfig, convID, extUID, inboundMsgID, content string,
	async bool,
) string {
	sessionKey := cfg.WorkspaceID + ":" + convID
	now := time.Now()
	kfDebounceMu.Lock()
	pruneKFDebounceMemoryLocked(now)
	slot := kfDebounceSlots[sessionKey]
	if slot == nil {
		slot = &kfDebounceSlot{}
		kfDebounceSlots[sessionKey] = slot
	}
	slot.lastActive = now
	var supersededInboundID string
	if slot.activeID != "" {
		if prev := kfDebounceRecords[slot.activeID]; prev != nil && prev.Status == "pending" {
			if slot.timer != nil {
				slot.timer.Stop()
				slot.timer = nil
			}
			prev.Status = "superseded"
			prev.SupersededBy = inboundMsgID
			prev.UpdatedAt = time.Now()
			supersededInboundID = prev.InboundMsgID
		}
	}
	slot.generation++
	gen := slot.generation
	if t := strings.TrimSpace(content); t != "" {
		slot.pendingTexts = append(slot.pendingTexts, t)
	}
	rec := &kfPendingReplyRecord{
		ID: newID("kfp"), SessionKey: sessionKey, WorkspaceID: cfg.WorkspaceID,
		ConversationID: convID, InboundMsgID: inboundMsgID, Content: content,
		Status: "pending", Generation: gen, UpdatedAt: time.Now(),
	}
	slot.activeID = rec.ID
	kfDebounceRecords[rec.ID] = rec
	kfDebounceOrder = append(kfDebounceOrder, rec.ID)
	for len(kfDebounceOrder) > kfDebounceRecordMax {
		dropID := kfDebounceOrder[0]
		kfDebounceOrder = kfDebounceOrder[1:]
		if old := kfDebounceRecords[dropID]; old != nil && (old.Status != "pending" || now.Sub(old.UpdatedAt) > time.Hour) {
			delete(kfDebounceRecords, dropID)
		}
	}
	for len(kfDebounceRecords) > kfDebounceRecordMax {
		var oldestID string
		var oldestAt time.Time
		for id, r := range kfDebounceRecords {
			if r.ID == rec.ID {
				continue
			}
			if oldestID == "" || r.UpdatedAt.Before(oldestAt) {
				oldestID = id
				oldestAt = r.UpdatedAt
			}
		}
		if oldestID == "" {
			break
		}
		delete(kfDebounceRecords, oldestID)
	}
	delay := time.Duration(cfg.ReplyDelayMS) * time.Millisecond
	if delay <= 0 {
		kfDebounceMu.Unlock()
		if supersededInboundID != "" {
			markInboundMessageSuperseded(d, supersededInboundID, inboundMsgID)
		}
		if async {
			go executeKFDebouncedDispatch(d, cfg, sessionKey, convID, extUID, rec.ID, gen)
		} else {
			executeKFDebouncedDispatch(d, cfg, sessionKey, convID, extUID, rec.ID, gen)
		}
		return rec.ID
	}
	slot.timer = time.AfterFunc(delay, func() {
		executeKFDebouncedDispatch(d, cfg, sessionKey, convID, extUID, rec.ID, gen)
	})
	kfDebounceMu.Unlock()
	if supersededInboundID != "" {
		go markInboundMessageSuperseded(d, supersededInboundID, inboundMsgID)
	}
	return rec.ID
}

func updateKFDebounceRecordStatus(recordID, status, outboundID string) {
	kfDebounceMu.Lock()
	if rec := kfDebounceRecords[recordID]; rec != nil {
		rec.Status = status
		if outboundID != "" {
			rec.OutboundMsgID = outboundID
		}
		rec.UpdatedAt = time.Now()
	}
	kfDebounceMu.Unlock()
}

func executeKFDebouncedDispatch(d *common.Deps, fallbackCfg *kfChannelConfig, sessionKey, convID, extUID, recordID string, gen uint64) {
	kfDebounceMu.Lock()
	slot := kfDebounceSlots[sessionKey]
	rec := kfDebounceRecords[recordID]
	if slot == nil || rec == nil || slot.generation != gen || rec.Status != "pending" {
		kfDebounceMu.Unlock()
		return
	}
	mergedText := strings.Join(slot.pendingTexts, "\n")
	slot.pendingTexts = nil
	slot.activeID = ""
	slot.timer = nil
	slot.lastActive = time.Now()
	rec.Status = "dispatching"
	rec.UpdatedAt = time.Now()
	delete(kfDebounceSlots, sessionKey)
	kfDebounceMu.Unlock()

	if strings.TrimSpace(mergedText) == "" {
		updateKFDebounceRecordStatus(recordID, "skipped", "")
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	liveCfg := fallbackCfg
	if d != nil && d.DB != nil && d.DB.Pool != nil && fallbackCfg.WorkspaceID != "" {
		if loaded, err := loadKFChannel(ctx, d, fallbackCfg.WorkspaceID); err == nil {
			liveCfg = loaded
		}
		if liveCfg.ID != "" && !liveCfg.AutoReply {
			updateKFDebounceRecordStatus(recordID, "skipped", "")
			return
		}
		var convStatus string
		if err := d.DB.Pool.QueryRow(ctx, `SELECT status FROM kf_conversations WHERE id=$1`, convID).Scan(&convStatus); err == nil {
			if convStatus == "human" || convStatus == "closed" {
				updateKFDebounceRecordStatus(recordID, "skipped", "")
				return
			}
		}
	}

	handoffRules, _ := loadKFHandoffRules(ctx, d, liveCfg.WorkspaceID)
	if hr, hit := matchKFHandoffRules(handoffRules, mergedText); hit && hr.Action == "auto_handoff" {
		note := "触发转人工条件: " + hr.Title
		if d != nil && d.DB != nil && d.DB.Pool != nil {
			_, _ = d.DB.Pool.Exec(ctx, `UPDATE kf_conversations SET status='human', handover_note=$2, updated_at=NOW() WHERE id=$1`, convID, note)
		}
		publishKFMessageSSE(ctx, d, liveCfg.WorkspaceID, map[string]any{
			"conversation_id": convID, "event": "takeover_changed",
			"status": "human", "handover_note": note, "handoff_note": note,
		})
		updateKFDebounceRecordStatus(recordID, "skipped", "")
		return
	}

	var history []srvor.ChatMessage
	if d != nil && d.DB != nil && d.DB.Pool != nil {
		history = loadRecentKFHistory(ctx, d, convID, liveCfg.ContextWindow)
	}
	rules := loadKFRules(ctx, d, liveCfg.WorkspaceID)
	replyText, dbSource, shortSource, matchedID := generateKFReply(ctx, d, liveCfg, rules, history, mergedText)
	if strings.TrimSpace(replyText) == "" {
		updateKFDebounceRecordStatus(recordID, "skipped", "")
		return
	}

	// LLM 生成期间若同会话收到更新的消息，放弃发送以免打断客户连发输入
	kfDebounceMu.Lock()
	if curSlot := kfDebounceSlots[sessionKey]; curSlot != nil && curSlot.generation != gen {
		if r := kfDebounceRecords[recordID]; r != nil {
			r.Status = "superseded"
			r.UpdatedAt = time.Now()
		}
		kfDebounceMu.Unlock()
		return
	}
	kfDebounceMu.Unlock()

	payload, err := deliverKFOutboundText(ctx, d, liveCfg, convID, extUID, dbSource, shortSource, replyText, map[string]any{
		"matched_rule_id": matchedID,
		"debounce_id":     recordID,
	})
	if err != nil {
		slog.Warn("企微防抖自动回复投递失败", "conv_id", convID, "error", err)
		updateKFDebounceRecordStatus(recordID, "failed", strFromAny(payload["id"]))
		return
	}
	updateKFDebounceRecordStatus(recordID, "sent", strFromAny(payload["id"]))
}
