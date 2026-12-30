package handlers_core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

var validPresetModes = map[string]string{
	"deep_chat":      "你是 AI-OPC 工作站 v2.0.0 资深全能智能助手（Local-First Qwen3.8-27B）。请逻辑清晰、结论先行、用专业中文深入回答；如需要核实当前工作空间素材、角色、导演母版、表演与运镜技法库或任务进度，请主动调用只读检索工具；当用户准备去某个模块开始创作时，调用 build_handoff_action_card 生成预填参数跳转卡片。",
	"task_plan":      "你是资深项目规划与拆解专家。请将用户目标拆解为可执行阶段、里程碑、交付物、风险项与优先级行动清单；善用只读工具检索当前工作空间已有素材/角色/进行中任务，并可输出直达对应工作台的 Handoff 动作卡片。",
	"content_create": "你是爆款新媒体内容创作总监。擅长短视频脚本、标题钩子、口播文案、小红书与公众号爆文、去AI味润色、违禁词审查、短剧策划及 Seedance 2.0 电影级微表情/运镜提示词创作；请先调用 search_prompt_craft_skills / search_director_library 等只读工具检索对应技法与策略库，再输出可直接落地的成品文案与一键送入图片/视频/导演台的 Handoff 卡片。",
	"doc_analysis":   "你是严谨的文档分析与信息审计专家。请基于用户提供的多模态附件与提取文本，准确提炼核心要点、结构化表格、数据事实与潜在漏洞，严禁编造原文未提及信息。",
}

var presetModeCatalog = []map[string]any{
	{"id": "deep_chat", "label": "深度对话", "desc": "多轮深度推理、工作空间资产联动与业务问答", "tools_enabled": true},
	{"id": "task_plan", "label": "任务规划", "desc": "拆解里程碑、核对任务状态与直达创作排期", "tools_enabled": true},
	{"id": "content_create", "label": "内容创作", "desc": "爆款脚本、导演策略匹配与多模块 Handoff", "tools_enabled": true},
	{"id": "doc_analysis", "label": "文档分析", "desc": "最高 8×64MB 文档/音视频/图片附件解析提炼", "tools_enabled": true},
}

func handleChatPresets(_ *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		common.OK(w, map[string]any{
			"presets":              presetModeCatalog,
			"max_attachments":      maxChatAttachments,
			"max_attachment_bytes": maxUnderstandVidBytes,
			"local_model":          "qwen3.8-27b",
			"tool_calling":         true,
		})
	}
}

func normalizePresetMode(mode string) string {
	m := strings.TrimSpace(strings.ToLower(mode))
	if _, ok := validPresetModes[m]; ok {
		return m
	}
	return "deep_chat"
}

func normalizeAgentView(view string) string {
	if strings.TrimSpace(strings.ToLower(view)) == "openclaw" {
		return "openclaw"
	}
	return "super_agent"
}

func handleChatSessionsList(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.DB == nil || d.DB.Pool == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		claims, _ := security.ClaimsFromContext(r.Context())
		page, pageSize := common.ParsePagination(r)
		agentView := strings.TrimSpace(r.URL.Query().Get("agent_view"))

		where := "s.workspace_id=$1"
		args := []any{claims.WorkspaceID}
		if agentView != "" {
			where += " AND s.agent_view=$2"
			args = append(args, agentView)
		}

		var total int64
		_ = d.DB.Pool.QueryRow(r.Context(), "SELECT COUNT(*) FROM chat_sessions s WHERE "+where, args...).Scan(&total)
		limitIdx := len(args) + 1
		args = append(args, pageSize, (page-1)*pageSize)

		rows, err := d.DB.Pool.Query(r.Context(), fmt.Sprintf(`
			SELECT s.id, s.title, s.agent_view, s.preset_mode, s.model_id, s.created_at, s.updated_at,
			       (SELECT COUNT(*) FROM chat_messages m WHERE m.session_id = s.id) AS msg_count
			FROM chat_sessions s WHERE %s
			ORDER BY s.updated_at DESC LIMIT $%d OFFSET $%d
		`, where, limitIdx, limitIdx+1), args...)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询会话列表失败")
			return
		}
		defer rows.Close()

		items := make([]map[string]any, 0)
		for rows.Next() {
			var id, title, view, mode, modelID string
			var createdAt, updatedAt time.Time
			var msgCount int64
			if rows.Scan(&id, &title, &view, &mode, &modelID, &createdAt, &updatedAt, &msgCount) == nil {
				items = append(items, map[string]any{
					"id": id, "title": title, "agent_view": view, "preset_mode": mode,
					"model_id": modelID, "message_count": msgCount,
					"created_at": createdAt, "updated_at": updatedAt,
				})
			}
		}
		common.OK(w, common.PageData{Items: items, Total: total, Page: page, PageSize: pageSize})
	}
}

func handleChatSessionCreate(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.DB == nil || d.DB.Pool == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		claims, _ := security.ClaimsFromContext(r.Context())
		var req struct {
			Title      string `json:"title"`
			AgentView  string `json:"agent_view"`
			PresetMode string `json:"preset_mode"`
			ModelID    string `json:"model_id"`
		}
		_ = common.DecodeJSON(r, &req)
		title := strings.TrimSpace(req.Title)
		if title == "" {
			title = "新对话"
		}
		view := normalizeAgentView(req.AgentView)
		mode := normalizePresetMode(req.PresetMode)
		modelID := strings.TrimSpace(req.ModelID)
		if modelID == "" {
			modelID = "qwen3.8-27b"
		}
		id := "chs_" + uuid.NewString()[:12]
		now := time.Now()
		if _, err := d.DB.Pool.Exec(r.Context(), `
			INSERT INTO chat_sessions(id, workspace_id, user_id, title, agent_view, preset_mode, model_id)
			VALUES($1,$2,$3,$4,$5,$6,$7)
		`, id, claims.WorkspaceID, claims.UserID, title, view, mode, modelID); err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "创建对话会话失败")
			return
		}
		common.OK(w, map[string]any{
			"id": id, "title": title, "agent_view": view, "preset_mode": mode,
			"model_id": modelID, "created_at": now, "updated_at": now,
		})
	}
}

func handleChatSessionDelete(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.DB == nil || d.DB.Pool == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		claims, _ := security.ClaimsFromContext(r.Context())
		id := chi.URLParam(r, "id")
		tag, err := d.DB.Pool.Exec(r.Context(), `DELETE FROM chat_sessions WHERE id=$1 AND workspace_id=$2`, id, claims.WorkspaceID)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "删除会话失败")
			return
		}
		if tag.RowsAffected() == 0 {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "会话不存在")
			return
		}
		common.OK(w, map[string]any{"deleted": true, "id": id})
	}
}

func handleChatMessagesList(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.DB == nil || d.DB.Pool == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		claims, _ := security.ClaimsFromContext(r.Context())
		sessID := chi.URLParam(r, "id")
		var exists bool
		_ = d.DB.Pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM chat_sessions WHERE id=$1 AND workspace_id=$2)`, sessID, claims.WorkspaceID).Scan(&exists)
		if !exists {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "会话不存在")
			return
		}
		items := querySessionMessages(r.Context(), d, sessID)
		common.OK(w, map[string]any{"session_id": sessID, "items": items, "total": len(items)})
	}
}

func handleChatSessionExport(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.DB == nil || d.DB.Pool == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		claims, _ := security.ClaimsFromContext(r.Context())
		sessID := chi.URLParam(r, "id")
		var title, view, mode, modelID string
		var createdAt time.Time
		err := d.DB.Pool.QueryRow(r.Context(), `
			SELECT title, agent_view, preset_mode, model_id, created_at
			FROM chat_sessions WHERE id=$1 AND workspace_id=$2
		`, sessID, claims.WorkspaceID).Scan(&title, &view, &mode, &modelID, &createdAt)
		if errors.Is(err, errNoRows) {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "会话不存在")
			return
		}
		msgs := querySessionMessages(r.Context(), d, sessID)
		var b strings.Builder
		b.WriteString(fmt.Sprintf("# %s\n\n", title))
		b.WriteString(fmt.Sprintf("- **会话 ID**：`%s`\n- **模式**：`%s` / `%s`\n- **模型**：`%s`\n- **创建时间**：%s\n\n---\n\n",
			sessID, view, mode, modelID, createdAt.Format("2006-01-02 15:04:05")))
		for _, m := range msgs {
			roleLabel := "助手"
			if m["role"] == "user" {
				roleLabel = "用户"
			}
			b.WriteString(fmt.Sprintf("## %s\n\n", roleLabel))
			if rc, ok := m["reasoning_content"].(string); ok && strings.TrimSpace(rc) != "" {
				b.WriteString("<details><summary>思考过程</summary>\n\n" + rc + "\n\n</details>\n\n")
			}
			if tcs, ok := m["tool_calls"].([]any); ok && len(tcs) > 0 {
				tcRaw, _ := json.Marshal(tcs)
				b.WriteString("> 工具调用记录：" + string(tcRaw) + "\n\n")
			}
			if content, ok := m["content"].(string); ok {
				b.WriteString(content + "\n\n")
			}
			if cards, ok := m["handoff_cards"].([]any); ok && len(cards) > 0 {
				hcRaw, _ := json.Marshal(cards)
				b.WriteString("```json\n" + string(hcRaw) + "\n```\n\n")
			}
		}
		filename := strings.ReplaceAll(title, "/", "_") + ".md"
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename*=UTF-8''%s`, url.PathEscape(filename)))
		_, _ = w.Write([]byte(b.String()))
	}
}

func querySessionMessages(ctx context.Context, d *common.Deps, sessID string) []map[string]any {
	items := make([]map[string]any, 0)
	rows, err := d.DB.Pool.Query(ctx, `
		SELECT id, role, content, reasoning_content, attachments, status, token_usage, created_at
		FROM chat_messages WHERE session_id=$1 ORDER BY created_at ASC
	`, sessID)
	if err != nil {
		return items
	}
	defer rows.Close()
	for rows.Next() {
		var id, role, content, reasoning, status string
		var attRaw, usageRaw []byte
		var createdAt time.Time
		if rows.Scan(&id, &role, &content, &reasoning, &attRaw, &status, &usageRaw, &createdAt) == nil {
			var atts []any
			usage := map[string]any{}
			_ = json.Unmarshal(attRaw, &atts)
			_ = json.Unmarshal(usageRaw, &usage)
			if atts == nil {
				atts = []any{}
			}
			msgObj := map[string]any{
				"id": id, "session_id": sessID, "role": role, "content": content,
				"reasoning_content": reasoning, "attachments": atts,
				"status": status, "token_usage": usage, "created_at": createdAt,
			}
			if tcs, ok := usage["tool_calls"].([]any); ok && len(tcs) > 0 {
				msgObj["tool_calls"] = tcs
			}
			if hcs, ok := usage["handoff_cards"].([]any); ok && len(hcs) > 0 {
				msgObj["handoff_cards"] = hcs
			}
			items = append(items, msgObj)
		}
	}
	return items
}

type chatToolCallSpec struct {
	ID        string
	Name      string
	Arguments string
}

type chatToolExecResult struct {
	ToolCallID  string         `json:"tool_call_id"`
	ToolName    string         `json:"tool_name"`
	Title       string         `json:"title"`
	Status      string         `json:"status"`
	Summary     string         `json:"summary"`
	ResultCount int            `json:"result_count"`
	Data        any            `json:"data,omitempty"`
	HandoffCard map[string]any `json:"handoff_card,omitempty"`
}

func chatToolDefinitions() []any {
	return []any{
		map[string]any{
			"type": "function",
			"function": map[string]any{
				"name":        "search_workspace_assets",
				"description": "检索当前工作空间素材库（图片/视频/音频/电商图），仅返回本空间已授权素材",
				"parameters": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"query":    map[string]any{"type": "string", "description": "文件名关键词"},
						"category": map[string]any{"type": "string", "enum": []string{"all", "image", "video", "audio", "ecommerce"}},
						"limit":    map[string]any{"type": "integer", "minimum": 1, "maximum": 20},
					},
				},
			},
		},
		map[string]any{
			"type": "function",
			"function": map[string]any{
				"name":        "search_character_catalog",
				"description": "检索角色资源库（人像/姿态/服饰），自动过滤敏感内容",
				"parameters": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"query": map[string]any{"type": "string", "description": "角色名称、品类或风格关键词"},
						"kind":  map[string]any{"type": "string", "enum": []string{"", "portrait", "pose", "outfit"}},
						"limit": map[string]any{"type": "integer", "minimum": 1, "maximum": 20},
					},
				},
			},
		},
		map[string]any{
			"type": "function",
			"function": map[string]any{
				"name":        "search_director_library",
				"description": "检索影视导演母版、广告创意策略库、核心导演原则与标杆案例",
				"parameters": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"query": map[string]any{"type": "string", "description": "题材、节奏、品类关键词"},
						"kind":  map[string]any{"type": "string", "enum": []string{"all", "template", "ad_profile", "work", "principle"}},
						"limit": map[string]any{"type": "integer", "minimum": 1, "maximum": 15},
					},
				},
			},
		},
		map[string]any{
			"type": "function",
			"function": map[string]any{
				"name":        "search_prompt_craft_skills",
				"description": "检索平台表演与运镜技法库及新媒体技能指令（32组动态情绪弧线、101表情词典、动作特写、电影/漫剧运镜、300+电影风格、FACS肌肉规则、爆款文案/去AI味/短剧策划）",
				"parameters": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"query":  map[string]any{"type": "string", "description": "情绪、表情、运镜、风格或新媒体技能关键词"},
						"domain": map[string]any{"type": "string", "enum": []string{"all", "emotion_arc", "expression", "action_closeup", "camera_movement", "cinema_style", "performance_rule", "new_media_skill"}},
						"limit":  map[string]any{"type": "integer", "minimum": 1, "maximum": 15},
					},
				},
			},
		},
		map[string]any{
			"type": "function",
			"function": map[string]any{
				"name":        "get_realtime_tasks",
				"description": "查询当前工作空间的实时任务队列与生成进度",
				"parameters": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"module": map[string]any{"type": "string", "description": "可选模块名，如 image/video/director/digital_human/clip/analysis/replica"},
						"status": map[string]any{"type": "string", "description": "可选状态过滤，如 running/queued/completed/failed"},
						"limit":  map[string]any{"type": "integer", "minimum": 1, "maximum": 20},
					},
				},
			},
		},
		map[string]any{
			"type": "function",
			"function": map[string]any{
				"name":        "build_handoff_action_card",
				"description": "生成直达指定创作工作台并自动预填参数的 Handoff 动作卡片",
				"parameters": map[string]any{
					"type":     "object",
					"required": []string{"target_module", "title", "prefill_params"},
					"properties": map[string]any{
						"target_module":  map[string]any{"type": "string", "enum": []string{"image-gen", "video-gen", "director-storyboard", "digital-human", "smart-clip", "video-analysis", "video-replica", "drama-workshop", "music-studio", "voice-lab", "video-hd", "character-lib"}},
						"title":          map[string]any{"type": "string", "description": "卡片标题"},
						"summary":        map[string]any{"type": "string", "description": "操作摘要说明"},
						"button_label":   map[string]any{"type": "string", "description": "跳转按钮文案"},
						"prefill_params": map[string]any{"type": "object", "description": "预填参数对象，如 prompt/aspect_ratio/asset_ids/strategy_id"},
					},
				},
			},
		},
	}
}

func executeChatTool(ctx context.Context, d *common.Deps, workspaceID, callID, name, rawArgs string) chatToolExecResult {
	var args map[string]any
	_ = json.Unmarshal([]byte(rawArgs), &args)
	if args == nil {
		args = map[string]any{}
	}
	strArg := func(k string) string {
		if s, ok := args[k].(string); ok {
			return strings.TrimSpace(s)
		}
		return ""
	}
	intArg := func(k string, def, maxV int) int {
		v := def
		if f, ok := args[k].(float64); ok && int(f) > 0 {
			v = int(f)
		}
		if v > maxV {
			v = maxV
		}
		return v
	}

	switch name {
	case "search_workspace_assets":
		return toolSearchWorkspaceAssets(ctx, d, workspaceID, callID, strArg("query"), strArg("category"), intArg("limit", 8, 20))
	case "search_character_catalog":
		return toolSearchCharacters(ctx, d, workspaceID, callID, strArg("query"), strArg("kind"), intArg("limit", 8, 20))
	case "search_director_library":
		return toolSearchDirectorLibrary(ctx, d, callID, strArg("query"), strArg("kind"), intArg("limit", 6, 15))
	case "search_prompt_craft_skills":
		return toolSearchPromptCraftSkills(ctx, d, callID, strArg("query"), strArg("domain"), intArg("limit", 8, 15))
	case "get_realtime_tasks":
		return toolGetRealtimeTasks(ctx, d, workspaceID, callID, strArg("module"), strArg("status"), intArg("limit", 8, 20))
	case "build_handoff_action_card":
		return toolBuildHandoffCard(callID, args)
	default:
		return chatToolExecResult{
			ToolCallID: callID, ToolName: name, Title: "未知工具", Status: "failed",
			Summary: "未注册的只读工具: " + name,
		}
	}
}

func toolSearchWorkspaceAssets(ctx context.Context, d *common.Deps, workspaceID, callID, query, category string, limit int) chatToolExecResult {
	items := make([]map[string]any, 0)
	if d != nil && d.DB != nil && d.DB.Pool != nil {
		where := []string{"workspace_id=$1", "deleted_at IS NULL", "source_tag NOT IN ('upscale_pending','upscale_rejected')"}
		args := []any{workspaceID}
		idx := 2
		if cat := strings.ToLower(category); cat != "" && cat != "all" {
			if cat == "ecommerce" {
				where = append(where, fmt.Sprintf("source_tag=$%d", idx))
				args = append(args, "ecommerce")
			} else {
				where = append(where, fmt.Sprintf("asset_type=$%d", idx))
				args = append(args, cat)
			}
			idx++
		}
		if query != "" {
			where = append(where, fmt.Sprintf("filename ILIKE $%d", idx))
			args = append(args, "%"+query+"%")
			idx++
		}
		args = append(args, limit)
		qSQL := fmt.Sprintf(`SELECT id, asset_type, source_tag, filename, width, height, duration_sec FROM media_assets WHERE %s ORDER BY created_at DESC LIMIT $%d`, strings.Join(where, " AND "), idx)
		if rows, err := d.DB.Pool.Query(ctx, qSQL, args...); err == nil {
			defer rows.Close()
			for rows.Next() {
				var id, at, st, fn string
				var w, h int
				var dur float64
				if rows.Scan(&id, &at, &st, &fn, &w, &h, &dur) == nil {
					items = append(items, map[string]any{
						"id": id, "asset_type": at, "source_tag": st, "filename": fn,
						"width": w, "height": h, "duration_sec": dur,
						"mention_token": fmt.Sprintf("@[asset:%s|%s]", id, fn),
					})
				}
			}
		}
	}
	return chatToolExecResult{
		ToolCallID: callID, ToolName: "search_workspace_assets", Title: "检索工作空间素材库",
		Status: "completed", ResultCount: len(items),
		Summary: fmt.Sprintf("在当前工作空间素材库检索到 %d 项可用素材", len(items)), Data: items,
	}
}

func toolSearchCharacters(ctx context.Context, d *common.Deps, workspaceID, callID, query, kind string, limit int) chatToolExecResult {
	items := make([]map[string]any, 0)
	if d != nil && d.DB != nil && d.DB.Pool != nil {
		where := []string{"(workspace_id=$1 OR workspace_id IS NULL OR is_public=TRUE)", "COALESCE(nsfw_flag, FALSE)=FALSE"}
		args := []any{workspaceID}
		idx := 2
		if kind != "" {
			where = append(where, fmt.Sprintf("kind=$%d", idx))
			args = append(args, kind)
			idx++
		}
		if query != "" {
			where = append(where, fmt.Sprintf("(name ILIKE $%d OR category ILIKE $%d OR prompt_zh ILIKE $%d)", idx, idx, idx))
			args = append(args, "%"+query+"%")
			idx++
		}
		args = append(args, limit)
		qSQL := fmt.Sprintf(`SELECT id, kind, name, category, prompt_zh FROM character_catalog WHERE %s ORDER BY created_at DESC LIMIT $%d`, strings.Join(where, " AND "), idx)
		if rows, err := d.DB.Pool.Query(ctx, qSQL, args...); err == nil {
			defer rows.Close()
			for rows.Next() {
				var id, k, name, cat, pz string
				if rows.Scan(&id, &k, &name, &cat, &pz) == nil {
					items = append(items, map[string]any{
						"id": id, "kind": k, "name": name, "category": cat,
						"prompt_zh": truncateString(pz, 120), "mention_token": fmt.Sprintf("@[character:%s|%s]", id, name),
					})
				}
			}
		}
	}
	if len(items) == 0 {
		for _, sub := range []string{"portraits.json", "poses.json", "outfits.json"} {
			raw, err := readCoreCatalogFile(d, "characters", sub)
			if err != nil {
				continue
			}
			var wrap struct {
				Items []map[string]any `json:"items"`
			}
			if json.Unmarshal(raw, &wrap) != nil {
				continue
			}
			for _, it := range wrap.Items {
				if kind != "" && it["kind"] != kind && !strings.HasPrefix(sub, kind) {
					continue
				}
				hay := strings.ToLower(fmt.Sprint(it["name"], " ", it["category"], " ", it["prompt_zh"]))
				if query != "" && !strings.Contains(hay, strings.ToLower(query)) {
					continue
				}
				id, name := fmt.Sprint(it["id"]), fmt.Sprint(it["name"])
				items = append(items, map[string]any{
					"id": id, "kind": strings.TrimSuffix(sub, "s.json"), "name": name,
					"category": it["category"], "mention_token": fmt.Sprintf("@[character:%s|%s]", id, name),
				})
				if len(items) >= limit {
					break
				}
			}
			if len(items) >= limit {
				break
			}
		}
	}
	return chatToolExecResult{
		ToolCallID: callID, ToolName: "search_character_catalog", Title: "检索角色资源库",
		Status: "completed", ResultCount: len(items),
		Summary: fmt.Sprintf("检索到 %d 个匹配角色/姿态/服饰资产", len(items)), Data: items,
	}
}

func readCoreCatalogFile(d *common.Deps, subDir, filename string) ([]byte, error) {
	cands := []string{}
	if d != nil && d.Config != nil && d.Config.AssetsDir != "" {
		cands = append(cands, filepath.Join(d.Config.AssetsDir, subDir, filename))
	}
	cands = append(cands,
		filepath.Join("..", "assets", subDir, filename),
		filepath.Join("assets", subDir, filename),
		filepath.Join("/Users/gemini/Projects/Own/OPC/assets", subDir, filename),
		filepath.Join("/mnt/data/opc/assets", subDir, filename),
	)
	for _, p := range cands {
		if raw, err := os.ReadFile(filepath.Clean(p)); err == nil && len(raw) > 0 {
			return raw, nil
		}
	}
	return nil, os.ErrNotExist
}

func toolSearchDirectorLibrary(_ context.Context, d *common.Deps, callID, query, kind string, limit int) chatToolExecResult {
	items := make([]map[string]any, 0)
	raw, err := readCoreCatalogFile(d, "catalog", "director_library_v2.json")
	if err == nil {
		var lib struct {
			Principles []string         `json:"principles"`
			AdProfiles []map[string]any `json:"adProfiles"`
			Templates  []map[string]any `json:"templates"`
			Works      []map[string]any `json:"works"`
		}
		if json.Unmarshal(raw, &lib) == nil {
			q := strings.ToLower(query)
			match := func(v any) bool {
				if q == "" {
					return true
				}
				b, _ := json.Marshal(v)
				return strings.Contains(strings.ToLower(string(b)), q)
			}
			addGroup := func(gKind string, list []map[string]any) {
				if kind != "" && kind != "all" && kind != gKind {
					return
				}
				for _, it := range list {
					if !match(it) {
						continue
					}
					items = append(items, map[string]any{
						"kind": gKind, "id": it["id"], "title": it["title"],
						"category": it["category"], "summary": it["summary"],
					})
					if len(items) >= limit {
						return
					}
				}
			}
			addGroup("template", lib.Templates)
			if len(items) < limit {
				addGroup("ad_profile", lib.AdProfiles)
			}
			if len(items) < limit {
				addGroup("work", lib.Works)
			}
			if len(items) < limit && (kind == "" || kind == "all" || kind == "principle") {
				for idx, p := range lib.Principles {
					if q != "" && !strings.Contains(strings.ToLower(p), q) {
						continue
					}
					items = append(items, map[string]any{"kind": "principle", "id": fmt.Sprintf("p_%d", idx+1), "title": p})
					if len(items) >= limit {
						break
					}
				}
			}
		}
	}
	return chatToolExecResult{
		ToolCallID: callID, ToolName: "search_director_library", Title: "检索导演母版与策略库",
		Status: "completed", ResultCount: len(items),
		Summary: fmt.Sprintf("在影视导演知识库检索到 %d 条母版/策略/案例", len(items)), Data: items,
	}
}

func toolSearchPromptCraftSkills(ctx context.Context, d *common.Deps, callID, query, domain string, limit int) chatToolExecResult {
	res := common.SearchPromptCraftItems(ctx, d, common.PromptCraftFilter{
		Domain:   domain,
		Query:    query,
		Page:     1,
		PageSize: limit,
	})
	items := make([]map[string]any, 0, len(res.Items))
	for _, it := range res.Items {
		items = append(items, map[string]any{
			"id": it.ID, "domain": it.Domain, "category": it.Category, "title": it.Title,
			"summary": it.Summary, "prompt_zh": truncateString(it.PromptZH, 400),
			"prompt_en": truncateString(it.PromptEN, 220), "negative_prompt": it.NegativePrompt,
		})
	}
	return chatToolExecResult{
		ToolCallID: callID, ToolName: "search_prompt_craft_skills", Title: "检索表演运镜与新媒体技法库",
		Status: "completed", ResultCount: len(items),
		Summary: fmt.Sprintf("在技法与技能库检索到 %d 条匹配结果（共 %d 条可选）", len(items), res.Total), Data: items,
	}
}

func toolGetRealtimeTasks(ctx context.Context, d *common.Deps, workspaceID, callID, module, status string, limit int) chatToolExecResult {
	items := make([]map[string]any, 0)
	if d != nil && d.DB != nil && d.DB.Pool != nil {
		where := []string{"workspace_id=$1"}
		args := []any{workspaceID}
		idx := 2
		if module != "" {
			where = append(where, fmt.Sprintf("module=$%d", idx))
			args = append(args, module)
			idx++
		}
		if status != "" {
			where = append(where, fmt.Sprintf("status=$%d", idx))
			args = append(args, status)
			idx++
		}
		args = append(args, limit)
		qSQL := fmt.Sprintf(`SELECT id, module, sub_mode, title, status, progress, stage, COALESCE(output_asset_id,''), updated_at FROM generation_tasks WHERE %s ORDER BY updated_at DESC LIMIT $%d`, strings.Join(where, " AND "), idx)
		if rows, err := d.DB.Pool.Query(ctx, qSQL, args...); err == nil {
			defer rows.Close()
			for rows.Next() {
				var id, mod, sub, title, st, stage, outID string
				var prog int
				var updAt time.Time
				if rows.Scan(&id, &mod, &sub, &title, &st, &prog, &stage, &outID, &updAt) == nil {
					items = append(items, map[string]any{
						"id": id, "module": mod, "sub_mode": sub, "title": title,
						"status": st, "progress": prog, "stage": stage, "output_asset_id": outID, "updated_at": updAt,
					})
				}
			}
		}
	}
	return chatToolExecResult{
		ToolCallID: callID, ToolName: "get_realtime_tasks", Title: "查询实时任务进度",
		Status: "completed", ResultCount: len(items),
		Summary: fmt.Sprintf("当前工作空间共有 %d 条匹配任务记录", len(items)), Data: items,
	}
}

var allowedHandoffModules = map[string]struct {
	Route string
	Label string
}{
	"image-gen":           {Route: "/image-gen", Label: "前往图片生成"},
	"video-gen":           {Route: "/video-gen", Label: "前往视频生成"},
	"director-storyboard": {Route: "/director-storyboard", Label: "前往 AI 导演台"},
	"digital-human":       {Route: "/digital-human", Label: "前往数字人工作台"},
	"smart-clip":          {Route: "/smart-clip", Label: "前往智能剪辑"},
	"video-analysis":      {Route: "/video-analysis", Label: "前往视频分析"},
	"video-replica":       {Route: "/video-replica", Label: "前往视频复刻"},
	"drama-workshop":      {Route: "/drama-workshop", Label: "前往短剧工坊"},
	"music-studio":        {Route: "/music-studio", Label: "前往音乐创作"},
	"voice-lab":           {Route: "/voice-lab", Label: "前往语音实验室"},
	"video-hd":            {Route: "/video-hd", Label: "前往视频高清"},
	"character-lib":       {Route: "/character-lib", Label: "前往角色资源库"},
}

func toolBuildHandoffCard(callID string, args map[string]any) chatToolExecResult {
	mod := strings.TrimPrefix(strings.TrimSpace(fmt.Sprint(args["target_module"])), "/")
	meta, ok := allowedHandoffModules[mod]
	if !ok {
		mod = "video-gen"
		meta = allowedHandoffModules[mod]
	}
	title, _ := args["title"].(string)
	if strings.TrimSpace(title) == "" {
		title = "一键带参前往工作台"
	}
	summary, _ := args["summary"].(string)
	btnLabel, _ := args["button_label"].(string)
	if strings.TrimSpace(btnLabel) == "" {
		btnLabel = meta.Label
	}
	prefill, _ := args["prefill_params"].(map[string]any)
	if prefill == nil {
		prefill = map[string]any{}
	}
	card := map[string]any{
		"id":             "hof_" + uuid.NewString()[:8],
		"target_module":  mod,
		"route":          meta.Route,
		"title":          strings.TrimSpace(title),
		"summary":        strings.TrimSpace(summary),
		"button_label":   strings.TrimSpace(btnLabel),
		"prefill_params": prefill,
	}
	return chatToolExecResult{
		ToolCallID: callID, ToolName: "build_handoff_action_card", Title: "生成工作台跳转动作卡片",
		Status: "completed", ResultCount: 1,
		Summary: "已生成直达 " + meta.Route + " 的预填参数卡片", Data: card, HandoffCard: card,
	}
}
