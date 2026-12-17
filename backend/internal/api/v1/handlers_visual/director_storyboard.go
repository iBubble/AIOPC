package handlers_visual

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/srvor"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type directorScriptRecord struct {
	ID                 string           `json:"id"`
	WorkspaceID        string           `json:"workspace_id,omitempty"`
	ScriptKind         string           `json:"script_kind"`
	Title              string           `json:"title"`
	Category           string           `json:"category"`
	ProductionTemplate string           `json:"production_template"`
	CreativeStrategy   string           `json:"creative_strategy"`
	TotalDurationSec   int              `json:"total_duration_sec"`
	SegmentDurationSec int              `json:"segment_duration_sec"`
	AspectRatio        string           `json:"aspect_ratio"`
	H3Mode             string           `json:"h3_mode"`
	HookStrategy       string           `json:"hook_strategy"`
	StoryBeats         []any            `json:"story_beats,omitempty"`
	AssetBible         map[string]any   `json:"asset_bible"`
	Segments           []map[string]any `json:"segments"`
	RawMarkdown        string           `json:"raw_markdown"`
	Tags               []string         `json:"tags,omitempty"`
	ModelUsed          string           `json:"model_used,omitempty"`
	DirectorPayload    map[string]any   `json:"director_submit_payload,omitempty"`
	CreatedAt          time.Time        `json:"created_at"`
}

var memDirectorScripts = struct {
	sync.RWMutex
	items map[string]*directorScriptRecord
}{items: map[string]*directorScriptRecord{}}

func handleDirectorScriptGenerate(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		var req struct {
			Title              string `json:"title"`
			Category           string `json:"category"`
			ProductionTemplate string `json:"production_template"`
			CreativeStrategy   string `json:"creative_strategy"`
			CreativeBrief      string `json:"creative_brief"`
			CommunicationGoal  string `json:"communication_goal"`
			TargetAudience     string `json:"target_audience"`
			Audience           string `json:"audience"`
			TotalDurationSec   int    `json:"total_duration_sec"`
			SegmentDurationSec int    `json:"segment_duration_sec"`
			AspectRatio        string `json:"aspect_ratio"`
			H3Mode             string `json:"h3_mode"` // t2va | i2va | fl2va
			Constraints        string `json:"constraints"`
			DialogueLimit      string `json:"dialogue_limit"`
			UseDeepSeek        bool   `json:"use_deepseek"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		if req.TargetAudience == "" {
			req.TargetAudience = req.Audience
		}
		if req.Constraints == "" {
			req.Constraints = req.DialogueLimit
		} else if req.DialogueLimit != "" {
			req.Constraints = req.Constraints + "；" + req.DialogueLimit
		}
		if strings.TrimSpace(req.CreativeBrief) == "" && strings.TrimSpace(req.Title) == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "项目标题 title 与创意需求 creative_brief 不能同时为空")
			return
		}
		if req.TotalDurationSec <= 0 {
			req.TotalDurationSec = 20
		}
		if req.SegmentDurationSec <= 0 || req.SegmentDurationSec > 10 {
			req.SegmentDurationSec = 10
		}
		if req.AspectRatio == "" {
			req.AspectRatio = "9:16"
		}
		if req.H3Mode == "" {
			req.H3Mode = "t2va"
		}
		segCount := max(1, (req.TotalDurationSec+req.SegmentDurationSec-1)/req.SegmentDurationSec)

		sysPrompt := `你是顶级商业广告与影视分镜导演（AI FILM DIRECTOR）。请严格输出一个合法 JSON 对象，字段必须完整包含：
{
  "title": "项目名称",
  "hook_strategy": "前3秒黄金钩子策略",
  "story_beats": [{"beat": "节拍名", "time_range": "00:00-00:10", "goal": "单段达成目标"}],
  "asset_bible": {"characters": "角色设定", "scenes": "场景规范", "props": "道具锁定", "lighting": "视觉与布光", "sound_rules": "声音规则"},
  "segments": [{"index": 1, "time_range": "00:00-00:10", "duration_s": 10, "start_state": "起始状态", "end_state": "结束状态", "shot_size": "景别", "camera_movement": "运镜", "action": "动作描述", "dialogue": "对白或旁白", "audio_bgm": "环境声与配乐", "prompt_zh": "中文视频提示词", "prompt_en": "Detailed English MiniMax-H3 video+audio prompt"}]
}
严禁输出 JSON 之外的任何额外文字。单段 duration_s 严格 <= 10 秒。`

		userPrompt := fmt.Sprintf("项目名称：%s\n分类：%s\n制作模板：%s\n创意策略：%s\n创意需求：%s\n传播目标：%s\n目标观众：%s\n总时长：%d秒（共 %d 段 × %d 秒）\n画幅：%s\nH3模式：%s\n对白限制与来源授权：%s",
			req.Title, req.Category, req.ProductionTemplate, req.CreativeStrategy, req.CreativeBrief,
			req.CommunicationGoal, req.TargetAudience, req.TotalDurationSec, segCount, req.SegmentDurationSec,
			req.AspectRatio, req.H3Mode, req.Constraints)

		rawContent, modelUsed, err := callDirectorLLM(r.Context(), d, claims.WorkspaceID, sysPrompt, userPrompt, req.UseDeepSeek)
		if err != nil {
			common.Error(w, http.StatusBadGateway, common.CodeUpstream, "AI 导演分镜生成失败: "+err.Error())
			return
		}

		rec := parseDirectorScriptJSON(rawContent, claims.WorkspaceID, req.Title, req.Category, req.ProductionTemplate, req.CreativeStrategy, req.TotalDurationSec, req.SegmentDurationSec, req.AspectRatio, req.H3Mode, modelUsed)
		rec.DirectorPayload = buildDirectorSubmitPayload(rec)

		if err := persistDirectorScript(r.Context(), d, rec); err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		common.OK(w, rec)
	}
}

// callDirectorLLM 优先使用用户配置的 director_m4 (MiniMax-M4) 外部密钥，未配置时默认无缝走本地 Qwen3.8-27B / DeepSeek-R1-70B。
func callDirectorLLM(ctx context.Context, d *common.Deps, wsID, sysPrompt, userPrompt string, useDeepSeek bool) (string, string, error) {
	temp := 0.45
	chatReq := srvor.ChatRequest{
		Messages: []srvor.ChatMessage{
			{Role: "system", Content: sysPrompt},
			{Role: "user", Content: userPrompt},
		},
		Temperature:     &temp,
		MaxTokens:       6144,
		DisableThinking: !useDeepSeek, // Qwen3.8 结构化分镜默认关闭隐式思考链，耗时由 >80s 降至 4-8s
	}
	if prov, found, err := loadExternalProvider(ctx, d, wsID, "director_m4"); err == nil && found && prov.APIKey != "" {
		if prov.ModelID == "" {
			prov.ModelID = "MiniMax-M4"
		}
		chatReq.Model = prov.ModelID
		var sb strings.Builder
		if err := d.SRVOR.ExternalChatStream(ctx, *prov, chatReq, func(delta srvor.ChatStreamDelta) error {
			sb.WriteString(delta.Content)
			return nil
		}); err == nil && strings.TrimSpace(sb.String()) != "" {
			return sb.String(), prov.ModelID, nil
		}
	}
	modelID := "qwen3.8-27b"
	if useDeepSeek {
		modelID = "deepseek-r1-distill-llama-70b"
	}
	chatReq.Model = modelID
	resp, err := d.SRVOR.ChatCompletions(ctx, chatReq, useDeepSeek)
	if err != nil {
		return "", "", err
	}
	if len(resp.Choices) == 0 {
		return "", modelID, fmt.Errorf("大模型未返回有效分镜内容")
	}
	return extractChatReplyText(resp), modelID, nil
}

func parseDirectorScriptJSON(raw, wsID, title, cat, tpl, strat string, totalSec, segSec int, ratio, h3Mode, modelUsed string) *directorScriptRecord {
	var parsed struct {
		Title        string           `json:"title"`
		HookStrategy string           `json:"hook_strategy"`
		StoryBeats   []any            `json:"story_beats"`
		AssetBible   map[string]any   `json:"asset_bible"`
		Segments     []map[string]any `json:"segments"`
	}
	_ = json.Unmarshal([]byte(extractJSONObject(raw)), &parsed)
	if strings.TrimSpace(parsed.Title) == "" {
		parsed.Title = title
	}
	if parsed.Title == "" {
		parsed.Title = "AI 导演分镜方案"
	}
	if parsed.AssetBible == nil {
		parsed.AssetBible = map[string]any{}
	}
	if parsed.Segments == nil {
		parsed.Segments = []map[string]any{}
	}
	return &directorScriptRecord{
		ID:                 "dsc_" + uuid.NewString()[:12],
		WorkspaceID:        wsID,
		ScriptKind:         "generated",
		Title:              parsed.Title,
		Category:           cat,
		ProductionTemplate: tpl,
		CreativeStrategy:   strat,
		TotalDurationSec:   totalSec,
		SegmentDurationSec: segSec,
		AspectRatio:        ratio,
		H3Mode:             h3Mode,
		HookStrategy:       parsed.HookStrategy,
		StoryBeats:         parsed.StoryBeats,
		AssetBible:         parsed.AssetBible,
		Segments:           parsed.Segments,
		RawMarkdown:        strings.TrimSpace(raw),
		ModelUsed:          modelUsed,
		CreatedAt:          time.Now(),
	}
}

func buildDirectorSubmitPayload(rec *directorScriptRecord) map[string]any {
	modeMap := map[string]string{"t2va": "t2v", "i2va": "i2v", "fl2va": "fl2v", "ref2va": "r2v"}
	mode := modeMap[strings.ToLower(rec.H3Mode)]
	if mode == "" {
		mode = "t2v"
	}
	segs := make([]map[string]any, 0, len(rec.Segments))
	for i, s := range rec.Segments {
		dur := toInt(s["duration_s"])
		if dur <= 0 || dur > 10 {
			dur = min(10, max(5, rec.SegmentDurationSec))
		}
		prompt := firstNonEmptyStr(s, "prompt_en", "prompt_zh")
		segs = append(segs, map[string]any{
			"index":            i + 1,
			"mode":             mode,
			"duration_sec":     dur,
			"prompt":           prompt,
			"chain_last_frame": i > 0,
		})
	}
	return map[string]any{
		"title":       rec.Title,
		"workflow_id": "DIRECTOR_TESTED8",
		"common_params": map[string]any{
			"aspect_ratio": rec.AspectRatio, "fps": 24, "sound_mode": "generate",
		},
		"segments": segs,
	}
}

func persistDirectorScript(ctx context.Context, d *common.Deps, rec *directorScriptRecord) error {
	if !hasDB(d) {
		memDirectorScripts.Lock()
		memDirectorScripts.items[rec.ID] = rec
		memDirectorScripts.Unlock()
		return nil
	}
	bibleB, _ := json.Marshal(rec.AssetBible)
	segsB, _ := json.Marshal(rec.Segments)
	tagsB, _ := json.Marshal(rec.Tags)
	_, err := d.DB.Pool.Exec(ctx, `
		INSERT INTO director_scripts(
			id, workspace_id, script_kind, title, category, production_template, creative_strategy,
			total_duration_sec, segment_duration_sec, aspect_ratio, h3_mode, hook_strategy,
			asset_bible, segments, raw_markdown, tags
		) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13::jsonb,$14::jsonb,$15,$16::jsonb)
	`, rec.ID, rec.WorkspaceID, rec.ScriptKind, rec.Title, rec.Category, rec.ProductionTemplate, rec.CreativeStrategy,
		rec.TotalDurationSec, rec.SegmentDurationSec, rec.AspectRatio, rec.H3Mode, rec.HookStrategy,
		string(bibleB), string(segsB), rec.RawMarkdown, string(tagsB))
	return err
}

func handleListDirectorScripts(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		page, size := common.ParsePagination(r)
		if !hasDB(d) {
			memDirectorScripts.RLock()
			list := make([]*directorScriptRecord, 0)
			for _, it := range memDirectorScripts.items {
				if it.WorkspaceID == claims.WorkspaceID {
					list = append(list, it)
				}
			}
			memDirectorScripts.RUnlock()
			common.OK(w, common.PageData{Items: list, Total: int64(len(list)), Page: page, PageSize: size})
			return
		}
		var total int64
		_ = d.DB.Pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM director_scripts WHERE workspace_id=$1`, claims.WorkspaceID).Scan(&total)
		rows, err := d.DB.Pool.Query(r.Context(), `
			SELECT id, script_kind, title, category, production_template, creative_strategy,
			       total_duration_sec, segment_duration_sec, aspect_ratio, h3_mode, hook_strategy,
			       asset_bible, segments, created_at
			FROM director_scripts WHERE workspace_id=$1 ORDER BY created_at DESC LIMIT $2 OFFSET $3
		`, claims.WorkspaceID, size, (page-1)*size)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		defer rows.Close()
		items := make([]directorScriptRecord, 0)
		for rows.Next() {
			var rec directorScriptRecord
			var bibleRaw, segsRaw []byte
			if err := rows.Scan(&rec.ID, &rec.ScriptKind, &rec.Title, &rec.Category, &rec.ProductionTemplate, &rec.CreativeStrategy,
				&rec.TotalDurationSec, &rec.SegmentDurationSec, &rec.AspectRatio, &rec.H3Mode, &rec.HookStrategy, &bibleRaw, &segsRaw, &rec.CreatedAt); err == nil {
				_ = json.Unmarshal(bibleRaw, &rec.AssetBible)
				_ = json.Unmarshal(segsRaw, &rec.Segments)
				rec.DirectorPayload = buildDirectorSubmitPayload(&rec)
				items = append(items, rec)
			}
		}
		common.OK(w, common.PageData{Items: items, Total: total, Page: page, PageSize: size})
	}
}

func handleExportDirectorScript(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		id := strings.TrimSpace(chi.URLParam(r, "id"))
		rec, err := findDirectorScriptByID(r.Context(), d, claims.WorkspaceID, id)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "未找到指定导演分镜脚本")
			return
		}
		rec.DirectorPayload = buildDirectorSubmitPayload(rec)
		if r.URL.Query().Get("download") == "1" {
			fname := fmt.Sprintf("director_script_%s.json", rec.ID)
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename*=UTF-8''%s", url.PathEscape(fname)))
			enc := json.NewEncoder(w)
			enc.SetIndent("", "  ")
			_ = enc.Encode(rec)
			return
		}
		common.OK(w, rec)
	}
}
