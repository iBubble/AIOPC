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
	ID                 string                     `json:"id"`
	WorkspaceID        string                     `json:"workspace_id,omitempty"`
	ScriptKind         string                     `json:"script_kind"`
	Title              string                     `json:"title"`
	Category           string                     `json:"category"`
	ProductionTemplate string                     `json:"production_template"`
	CreativeStrategy   string                     `json:"creative_strategy"`
	TotalDurationSec   int                        `json:"total_duration_sec"`
	SegmentDurationSec int                        `json:"segment_duration_sec"`
	AspectRatio        string                     `json:"aspect_ratio"`
	H3Mode             string                     `json:"h3_mode"`
	HookStrategy       string                     `json:"hook_strategy"`
	CreativeThesis     string                     `json:"creative_thesis,omitempty"`
	Assumptions        []string                   `json:"assumptions,omitempty"`
	DirectorBrief      map[string]any             `json:"director_brief,omitempty"`
	StoryBeats         []any                      `json:"story_beats,omitempty"`
	AssetBible         map[string]any             `json:"asset_bible"`
	Segments           []map[string]any           `json:"segments"`
	ContinuityLedger   []string                   `json:"continuity_ledger,omitempty"`
	GenerationOrder    []string                   `json:"generation_order,omitempty"`
	QualityChecks      []string                   `json:"quality_checks"`
	SourceLedger       []DirectorSourceLedgerItem `json:"source_ledger"`
	ValidationReport   *DirectorValidationReport  `json:"validation_report,omitempty"`
	QC                 map[string]any             `json:"qc,omitempty"`
	RawMarkdown        string                     `json:"raw_markdown"`
	Tags               []string                   `json:"tags,omitempty"`
	ModelUsed          string                     `json:"model_used,omitempty"`
	DirectorPayload    map[string]any             `json:"director_submit_payload,omitempty"`
	CreatedAt          time.Time                  `json:"created_at"`
}

type directorGenerateReq struct {
	Title              string                     `json:"title"`
	Category           string                     `json:"category"`
	ProductionTemplate string                     `json:"production_template"`
	TemplateID         string                     `json:"template_id"`
	TemplateIDCamel    string                     `json:"templateId"`
	CreativeStrategy   string                     `json:"creative_strategy"`
	CreativeProfileID  string                     `json:"creative_profile_id"`
	CreativeProfileCml string                     `json:"creativeProfileId"`
	CreativeBrief      string                     `json:"creative_brief"`
	Brief              string                     `json:"brief"`
	Requirement        string                     `json:"requirement"`
	CommunicationGoal  string                     `json:"communication_goal"`
	CoreGoal           string                     `json:"core_goal"`
	Purpose            string                     `json:"purpose"`
	TargetAudience     string                     `json:"target_audience"`
	Audience           string                     `json:"audience"`
	TotalDurationSec   int                        `json:"total_duration_sec"`
	TotalDuration      int                        `json:"totalDuration"`
	SegmentDurationSec int                        `json:"segment_duration_sec"`
	SegmentDuration    int                        `json:"segmentDuration"`
	AspectRatio        string                     `json:"aspect_ratio"`
	AspectRatioCamel   string                     `json:"aspectRatio"`
	H3Mode             string                     `json:"h3_mode"`
	Mode               string                     `json:"mode"`
	Constraints        string                     `json:"constraints"`
	DialogueLimit      string                     `json:"dialogue_limit"`
	DialoguePolicy     string                     `json:"dialogue_policy"`
	Dialogue           string                     `json:"dialogue"`
	SourceLedger       []DirectorSourceLedgerItem `json:"source_ledger"`
	SourceLedgerCamel  []DirectorSourceLedgerItem `json:"sourceLedger"`
	EmotionArcID       string                     `json:"emotion_arc_id"`
	CameraCraftID      string                     `json:"camera_craft_id"`
	CraftIDs           []string                   `json:"craft_ids"`
	ThreeAxis          map[string]int             `json:"three_axis"`
	UseDeepSeek        bool                       `json:"use_deepseek"`
	StrictValidation   bool                       `json:"strict_validation"`
}

var memDirectorScripts = struct {
	sync.RWMutex
	items map[string]*directorScriptRecord
}{items: map[string]*directorScriptRecord{}}

func normalizeDirectorReqFields(d *common.Deps, req *directorGenerateReq, lib *directorLibraryV2File) (*directorProdTemplate, directorAdProfile) {
	if req.CreativeBrief == "" {
		req.CreativeBrief = fallbackStr(req.Brief, req.Requirement)
	}
	if req.ProductionTemplate == "" {
		req.ProductionTemplate = fallbackStr(req.TemplateID, req.TemplateIDCamel)
	}
	if req.CreativeStrategy == "" {
		req.CreativeStrategy = fallbackStr(req.CreativeProfileID, req.CreativeProfileCml)
	}
	if req.CommunicationGoal == "" {
		req.CommunicationGoal = fallbackStr(req.CoreGoal, req.Purpose)
	}
	if req.TargetAudience == "" {
		req.TargetAudience = req.Audience
	}
	if req.TotalDurationSec <= 0 {
		req.TotalDurationSec = req.TotalDuration
	}
	if req.SegmentDurationSec <= 0 {
		req.SegmentDurationSec = req.SegmentDuration
	}
	if req.AspectRatio == "" {
		req.AspectRatio = req.AspectRatioCamel
	}
	if req.H3Mode == "" {
		req.H3Mode = req.Mode
	}
	if req.DialogueLimit == "" {
		req.DialogueLimit = fallbackStr(req.DialoguePolicy, req.Dialogue)
	}
	if req.Constraints == "" {
		req.Constraints = req.DialogueLimit
	} else if req.DialogueLimit != "" && !strings.Contains(req.Constraints, req.DialogueLimit) {
		req.Constraints = req.Constraints + "；" + req.DialogueLimit
	}
	if len(req.SourceLedger) == 0 && len(req.SourceLedgerCamel) > 0 {
		req.SourceLedger = req.SourceLedgerCamel
	}
	tpl := resolveDirectorProdTemplate(lib, req.ProductionTemplate)
	if tpl != nil {
		if req.ProductionTemplate == "" || directorProdTemplateAliases[strings.ToLower(req.ProductionTemplate)] != "" {
			req.ProductionTemplate = tpl.ID
		}
		if req.Category == "" {
			req.Category = tpl.Category
		}
		if req.CreativeStrategy == "" && tpl.DefaultCreativeProfileID != "" {
			req.CreativeStrategy = tpl.DefaultCreativeProfileID
		}
		if req.TotalDurationSec <= 0 {
			req.TotalDurationSec = toInt(tpl.DefaultSpec["totalDuration"])
		}
		if req.SegmentDurationSec <= 0 {
			req.SegmentDurationSec = toInt(tpl.DefaultSpec["segmentDuration"])
		}
		if req.AspectRatio == "" {
			req.AspectRatio = firstNonEmptyStr(tpl.DefaultSpec, "aspectRatio")
		}
		if req.H3Mode == "" {
			req.H3Mode = firstNonEmptyStr(tpl.DefaultSpec, "mode")
		}
	}
	return tpl, resolveDirectorAdProfile(d, lib, req.CreativeStrategy)
}

func buildDirectorPrompts(req directorGenerateReq, lib *directorLibraryV2File, tpl *directorProdTemplate, prof directorAdProfile, segCount int) (string, string) {
	principles := builtinPrinciples5
	if lib != nil && len(lib.Principles) > 0 {
		principles = lib.Principles
	}
	tplBlock := "制作母版：通用影视分镜母版"
	var tplChecks []string
	if tpl != nil {
		tplChecks = tpl.QualityChecks
		tplBlock = fmt.Sprintf("制作母版：%s (%s)\n母版目标：%s\n导演策略正文：%s\n必备输入要素：%s\n母版指令参考：%s\n交付质检清单：%s",
			tpl.Title, tpl.ID, tpl.Purpose, tpl.DirectingStrategy,
			strings.Join(tpl.RequiredInputs, "、"), tpl.MasterPrompt, strings.Join(tpl.QualityChecks, "；"))
	}
	profBlock := fmt.Sprintf("广告创意策略：%s (%s)\n策略摘要：%s\n叙事节拍(beatStrategy)：%s\n镜头语言(shotLanguage)：%s\n机位运镜(cameraLanguage)：%s\n声音剪辑(soundEdit)：%s\n真值合规边界(claimPolicy)：%s",
		prof.Title, prof.ID, prof.Summary, prof.BeatStrategy, prof.ShotLanguage, prof.CameraLanguage, prof.SoundEdit, prof.ClaimPolicy)
	_ = tplChecks

	sysPrompt := fmt.Sprintf(`你是顶级商业广告与影视分镜导演（AI FILM DIRECTOR）。请严格输出一个合法 JSON 对象，字段必须完整包含：
{
  "title": "项目名称",
  "creative_thesis": "核心导演命题",
  "hook_strategy": "前3秒黄金钩子策略",
  "assumptions": ["对缺失信息的合理假设"],
  "source_ledger": [{"id":"SRC-01","role":"来源角色","origin":"来源出处","status":"user-provided","allowed_use":"允许使用范围","risk":""}],
  "director_brief": {"communication_goal":"传播目标","audience_response":"目标受众反应","genre_contract":"类型契约","point_of_view":"视角","emotional_curve":"情绪曲线","delivery_boundary":"后期文字与Logo交付边界"},
  "story_beats": [{"segment_id":"SEG-01","start_s":0,"end_s":%d,"beat":"节拍名","before":"事件前","event":"核心事件","change":"状态变化","after":"事件后","goal":"单段达成目标"}],
  "asset_bible": {"characters":"角色设定","scenes":"场景规范","props":"道具锁定","lighting":"视觉与布光","sound_rules":"声音规则"},
  "segments": [{
    "index": 1, "id": "SEG-01", "purpose": "本段叙事目的", "duration_s": %d, "time_range": "00:00-%02d:%02d",
    "entry_state": "起始状态", "exit_state": "结束状态", "hero_frame_prompt": "无文字关键帧英文提示词",
    "shots": [{"start_s":0,"end_s":%d,"narrative_purpose":"叙事目的","composition":"构图","camera":"机位与运镜","action":"可观察准备/接触/结果动作","audio":"拟音与声场"}],
    "shot_size": "景别", "camera_movement": "运镜", "action": "动作描述", "dialogue": "对白或旁白", "audio_bgm": "环境声与配乐",
    "audio_edit": "声音与剪辑说明", "negative_constraints": ["负面约束"], "retry_instruction": "单变量重试建议",
    "prompt_zh": "中文视频提示词", "video_prompt": "Complete English MiniMax-H3 video+audio prompt"
  }],
  "continuity_ledger": ["跨段人物/服装/道具/光向交接规则"],
  "generation_order": ["SEG-01"],
  "quality_checks": ["交付质检项"]
}

导演五项核心原则：%s
%s
%s

硬性结构规则：
1. story_beats 与 segments 必须严格等于 %d 项，第 N 项对应 SEG-0N。
2. story_beats 的 start_s/end_s 用整片累计秒数；每个 segment.shots[] 必须从段内 0.000 秒重新计时至 %.3f 秒，连续覆盖无重叠无留空。
3. 每段 duration_s 严格 <= 10 秒；video_prompt 必须符合 MiniMax-H3 %s 格式：%s [Shot 1] 不带时间，后续 [Shot N] At MM:SS.mmm,，对白用 <d>[Language] 原文</d>，禁止在 overall_soundscape/non_diegetic_music 之后追加 [Shot N]。
4. 表演与镜头约束：用具体可观察的眼/眉/唇/呼吸/手势微表情驱动情绪因果链（触发→掩饰→微表情泄漏→余韵），明确双人关系轴线与手部不穿模/五官稳定负面约束。
5. study-only / unknown / blocked 来源不得进入生成资产，标题/Logo/法规文字默认留待后期。严禁输出 JSON 之外的任何额外文字。`,
		req.SegmentDurationSec, req.SegmentDurationSec, req.SegmentDurationSec/60, req.SegmentDurationSec%60, req.SegmentDurationSec,
		strings.Join(principles, "；"), tplBlock, profBlock, segCount, float64(req.SegmentDurationSec), H3ModeLabel(req.H3Mode), h3ModeInstructionText(req.H3Mode, float64(req.SegmentDurationSec)))

	normLedger, _ := NormalizeDirectorSourceLedger(req.SourceLedger)
	ledgerJSON, _ := json.Marshal(normLedger)
	userPrompt := fmt.Sprintf("项目名称：%s\n分类：%s\n制作模板：%s\n创意策略：%s\n创意需求：%s\n传播目标：%s\n目标观众：%s\n总时长：%d秒（共 %d 段 × %d 秒）\n画幅：%s\nH3模式：%s\n对白限制与来源授权：%s\n用户来源台账：%s",
		req.Title, req.Category, req.ProductionTemplate, prof.ID, req.CreativeBrief,
		req.CommunicationGoal, req.TargetAudience, req.TotalDurationSec, segCount, req.SegmentDurationSec,
		req.AspectRatio, req.H3Mode, req.Constraints, string(ledgerJSON))
	return sysPrompt, userPrompt
}

func handleDirectorScriptGenerate(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		var req directorGenerateReq
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		lib, _ := loadDirectorLibraryV2(d)
		tpl, prof := normalizeDirectorReqFields(d, &req, lib)
		if prof.ID != "" {
			req.CreativeStrategy = prof.ID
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
		if req.TotalDurationSec < req.SegmentDurationSec && req.TotalDurationSec >= 4 {
			req.SegmentDurationSec = req.TotalDurationSec
		}
		if req.AspectRatio == "" {
			req.AspectRatio = "9:16"
		}
		req.H3Mode = NormalizeH3Mode(fallbackStr(req.H3Mode, H3ModeT2VA))
		segCount := max(1, (req.TotalDurationSec+req.SegmentDurationSec-1)/req.SegmentDurationSec)
		if !common.PrecheckSyncPoints(w, r, d, claims, "director", 1) {
			return
		}
		var tplChecks []string
		if tpl != nil {
			tplChecks = tpl.QualityChecks
		}
		sysPrompt, userPrompt := buildDirectorPrompts(req, lib, tpl, prof, segCount)
		craftGuide := common.BuildPromptCraftGuidanceBlock(r.Context(), d, req.EmotionArcID, req.CameraCraftID, req.CraftIDs, req.ThreeAxis)
		if craftGuide == "" {
			craftGuide = common.BuildImplicitFACSCraftGuidance(r.Context(), d, req.CreativeBrief+" "+req.Constraints)
		}
		if craftGuide != "" {
			userPrompt += "\n\n【附加表演与运镜技法约束】\n" + craftGuide
		}
		rec, err := runDirectorGenerateAndRepair(r.Context(), d, claims.WorkspaceID, req, sysPrompt, userPrompt, segCount, tplChecks)
		if err != nil {
			status := http.StatusUnprocessableEntity
			code := common.CodeBadRequest
			if strings.HasPrefix(err.Error(), "AI 导演分镜生成失败") {
				status = http.StatusBadGateway
				code = common.CodeUpstream
			}
			common.Error(w, status, code, err.Error())
			return
		}
		rec.DirectorPayload = buildDirectorSubmitPayload(rec)
		if err := persistDirectorScript(r.Context(), d, rec); err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		_ = common.CommitSyncPoints(r.Context(), d, claims, "director", truncateRunes(rec.Title, 40), 1)
		common.OK(w, rec)
	}
}

func runDirectorGenerateAndRepair(
	ctx context.Context, d *common.Deps, wsID string, req directorGenerateReq,
	sysPrompt, userPrompt string, segCount int, tplChecks []string,
) (*directorScriptRecord, error) {
	initialMaxTokens := 6144
	if segCount >= 4 {
		initialMaxTokens = 8192
	}
	raw1, modelUsed, trunc1, usedTok1, err := callDirectorLLMWithRetry(ctx, d, wsID, sysPrompt, userPrompt, initialMaxTokens)
	if err != nil {
		return nil, fmt.Errorf("AI 导演分镜生成失败: %w", err)
	}
	rec1 := parseDirectorScriptJSON(raw1, wsID, req.Title, req.Category, req.ProductionTemplate, req.CreativeStrategy, req.TotalDurationSec, req.SegmentDurationSec, req.AspectRatio, req.H3Mode, modelUsed)
	rep1 := ValidateAndNormalizeDirectorRecord(rec1, segCount, req.SegmentDurationSec, req.H3Mode, req.CreativeBrief, tplChecks, req.SourceLedger)
	rep1.TruncationRetried = trunc1
	rep1.MaxTokensUsed = usedTok1
	if rep1.Valid {
		return rec1, nil
	}

	errSummary := strings.Join(rep1.Errors, "\n")
	if len(rec1.Segments) == 0 {
		errSummary = "未解析到有效的 JSON segments 数组；" + errSummary
	}
	repairUserPrompt := fmt.Sprintf("%s\n\n上一版输出未通过本地结构校验：\n%s\n\n请完整修复上述所有问题，确保 story_beats 与 segments 严格为 %d 项，每段 shots 从段内 0.000 秒连续覆盖至 %.3f 秒（不得使用累计时间），每段 video_prompt 符合 MiniMax-H3 %s 格式。只输出一个合法 JSON 对象。\n\n待修复输出：\n%s",
		userPrompt, errSummary, segCount, float64(req.SegmentDurationSec), H3ModeLabel(req.H3Mode), truncateRunes(raw1, 16000))

	raw2, model2, trunc2, usedTok2, err2 := callDirectorLLMWithRetry(ctx, d, wsID, sysPrompt, repairUserPrompt, max(initialMaxTokens, usedTok1))
	if err2 != nil {
		if len(rec1.Segments) > 0 && !req.StrictValidation {
			rep1.RepairAttempted = true
			return rec1, nil
		}
		return nil, fmt.Errorf("AI 导演分镜二次自修调用失败: %w", err2)
	}
	rec2 := parseDirectorScriptJSON(raw2, wsID, req.Title, req.Category, req.ProductionTemplate, req.CreativeStrategy, req.TotalDurationSec, req.SegmentDurationSec, req.AspectRatio, req.H3Mode, model2)
	rep2 := ValidateAndNormalizeDirectorRecord(rec2, segCount, req.SegmentDurationSec, req.H3Mode, req.CreativeBrief, tplChecks, req.SourceLedger)
	rep2.RepairAttempted = true
	rep2.RepairSucceeded = rep2.Valid
	rep2.TruncationRetried = trunc1 || trunc2
	rep2.MaxTokensUsed = max(usedTok1, usedTok2)
	if rep2.Valid {
		return rec2, nil
	}
	if len(rec2.Segments) == 0 && len(rec1.Segments) > 0 {
		rep1.RepairAttempted = true
		rep1.RepairSucceeded = false
		rep1.TruncationRetried = trunc1 || trunc2
		rep1.MaxTokensUsed = max(usedTok1, usedTok2)
		if req.StrictValidation {
			return nil, fmt.Errorf("导演分镜二次校验仍未通过: %s", strings.Join(rep1.Errors, "；"))
		}
		return rec1, nil
	}
	if len(rec2.Segments) == 0 || req.StrictValidation {
		return nil, fmt.Errorf("导演分镜二次校验仍未通过: %s", strings.Join(rep2.Errors, "；"))
	}
	return rec2, nil
}

// callDirectorLLM 保持签名兼容；默认走本机 Qwen3.8-27B（关闭思考链），仅当显式配置 director_m4 时切换。
func callDirectorLLM(ctx context.Context, d *common.Deps, wsID, sysPrompt, userPrompt string, useDeepSeek bool) (string, string, error) {
	_ = useDeepSeek
	content, modelUsed, _, _, err := callDirectorLLMWithRetry(ctx, d, wsID, sysPrompt, userPrompt, 6144)
	return content, modelUsed, err
}

func callDirectorLLMWithRetry(ctx context.Context, d *common.Deps, wsID, sysPrompt, userPrompt string, initialMaxTokens int) (string, string, bool, int, error) {
	if initialMaxTokens < 4096 {
		initialMaxTokens = 6144
	}
	temp := 0.45
	retried := false
	maxTokens := initialMaxTokens

	for attempt := 0; attempt < 2; attempt++ {
		chatReq := srvor.ChatRequest{
			Messages: []srvor.ChatMessage{
				{Role: "system", Content: sysPrompt},
				{Role: "user", Content: userPrompt},
			},
			Temperature:     &temp,
			MaxTokens:       maxTokens,
			DisableThinking: true,
		}
		if prov, found, err := loadExternalProvider(ctx, d, wsID, "director_m4"); err == nil && found && prov.APIKey != "" {
			if prov.ModelID == "" {
				prov.ModelID = "MiniMax-M4"
			}
			chatReq.Model = prov.ModelID
			var sb strings.Builder
			finishReason := ""
			if err := d.SRVOR.ExternalChatStream(ctx, *prov, chatReq, func(delta srvor.ChatStreamDelta) error {
				sb.WriteString(delta.Content)
				if delta.FinishReason != "" {
					finishReason = strings.ToLower(strings.TrimSpace(delta.FinishReason))
				}
				return nil
			}); err == nil && strings.TrimSpace(sb.String()) != "" {
				if (finishReason == "length" || finishReason == "max_tokens") && attempt == 0 {
					retried = true
					maxTokens = min(131072, max(maxTokens*2, 16384))
					continue
				}
				return sb.String(), prov.ModelID, retried, maxTokens, nil
			}
		}
		modelID := "qwen3.8-27b"
		chatReq.Model = modelID
		resp, err := d.SRVOR.ChatCompletions(ctx, chatReq, false)
		if err != nil {
			return "", "", retried, maxTokens, err
		}
		if len(resp.Choices) == 0 {
			return "", modelID, retried, maxTokens, fmt.Errorf("大模型未返回有效分镜内容")
		}
		finishReason := strings.ToLower(strings.TrimSpace(resp.Choices[0].FinishReason))
		if (finishReason == "length" || finishReason == "max_tokens") && attempt == 0 {
			retried = true
			maxTokens = min(32768, max(maxTokens*2, 12288))
			continue
		}
		return extractChatReplyText(resp), modelID, retried, maxTokens, nil
	}
	return "", "qwen3.8-27b", retried, maxTokens, fmt.Errorf("大模型输出多次被截断")
}

func firstNonNilSlice(m map[string]any, keys ...string) []any {
	for _, k := range keys {
		if arr, ok := m[k].([]any); ok && len(arr) > 0 {
			return arr
		}
	}
	return nil
}

func toStringSlice(v any) []string {
	arr, ok := v.([]any)
	if !ok {
		if ss, ok2 := v.([]string); ok2 {
			return ss
		}
		return nil
	}
	out := make([]string, 0, len(arr))
	for _, it := range arr {
		if s, ok := it.(string); ok && strings.TrimSpace(s) != "" {
			out = append(out, strings.TrimSpace(s))
		}
	}
	return out
}

func parseSourceLedgerSlice(v any) []DirectorSourceLedgerItem {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]DirectorSourceLedgerItem, 0, len(arr))
	for _, it := range arr {
		m, ok := it.(map[string]any)
		if !ok {
			continue
		}
		out = append(out, DirectorSourceLedgerItem{
			ID:         firstNonEmptyStr(m, "id"),
			Role:       firstNonEmptyStr(m, "role"),
			Origin:     firstNonEmptyStr(m, "origin"),
			Status:     firstNonEmptyStr(m, "status"),
			AllowedUse: firstNonEmptyStr(m, "allowed_use", "allowedUse"),
			Risk:       firstNonEmptyStr(m, "risk"),
		})
	}
	return out
}

func hydrateDirectorRecordFromRaw(rec *directorScriptRecord) {
	if rec == nil || strings.TrimSpace(rec.RawMarkdown) == "" {
		return
	}
	var obj map[string]any
	if json.Unmarshal([]byte(extractJSONObject(rec.RawMarkdown)), &obj) != nil || obj == nil {
		return
	}
	if len(rec.StoryBeats) == 0 {
		rec.StoryBeats = firstNonNilSlice(obj, "story_beats", "storyBeats")
	}
	if rec.CreativeThesis == "" {
		rec.CreativeThesis = firstNonEmptyStr(obj, "creative_thesis", "creativeThesis")
	}
	if len(rec.Assumptions) == 0 {
		rec.Assumptions = toStringSlice(obj["assumptions"])
	}
	if rec.DirectorBrief == nil {
		if m, ok := obj["director_brief"].(map[string]any); ok {
			rec.DirectorBrief = m
		} else if m, ok := obj["directorBrief"].(map[string]any); ok {
			rec.DirectorBrief = m
		}
	}
	if len(rec.ContinuityLedger) == 0 {
		if ss := toStringSlice(obj["continuity_ledger"]); len(ss) > 0 {
			rec.ContinuityLedger = ss
		} else {
			rec.ContinuityLedger = toStringSlice(obj["continuityLedger"])
		}
	}
	if len(rec.GenerationOrder) == 0 {
		if ss := toStringSlice(obj["generation_order"]); len(ss) > 0 {
			rec.GenerationOrder = ss
		} else {
			rec.GenerationOrder = toStringSlice(obj["generationOrder"])
		}
	}
	if rec.QC == nil {
		if m, ok := obj["qc"].(map[string]any); ok {
			rec.QC = m
		}
	}
}

func parseDirectorScriptJSON(raw, wsID, title, cat, tpl, strat string, totalSec, segSec int, ratio, h3Mode, modelUsed string) *directorScriptRecord {
	var obj map[string]any
	_ = json.Unmarshal([]byte(extractJSONObject(raw)), &obj)
	if obj == nil {
		obj = map[string]any{}
	}
	parsedTitle := firstNonEmptyStr(obj, "title")
	if parsedTitle == "" {
		parsedTitle = title
	}
	if parsedTitle == "" {
		parsedTitle = "AI 导演分镜方案"
	}
	bible, _ := obj["asset_bible"].(map[string]any)
	if bible == nil {
		bible, _ = obj["assetBible"].(map[string]any)
	}
	if bible == nil {
		bible = map[string]any{}
	}
	rawSegs := firstNonNilSlice(obj, "segments")
	segs := make([]map[string]any, 0, len(rawSegs))
	for _, rs := range rawSegs {
		if m, ok := rs.(map[string]any); ok {
			segs = append(segs, m)
		}
	}
	qcMap, _ := obj["qc"].(map[string]any)
	var checks []string
	if qcMap != nil {
		checks = toStringSlice(qcMap["checks"])
	}
	checks = mergeUniqueStrings(toStringSlice(obj["quality_checks"]), toStringSlice(obj["qualityChecks"]), checks)
	ledger := parseSourceLedgerSlice(obj["source_ledger"])
	if len(ledger) == 0 {
		ledger = parseSourceLedgerSlice(obj["sourceLedger"])
	}
	rec := &directorScriptRecord{
		ID:                 "dsc_" + uuid.NewString()[:12],
		WorkspaceID:        wsID,
		ScriptKind:         "generated",
		Title:              parsedTitle,
		Category:           cat,
		ProductionTemplate: tpl,
		CreativeStrategy:   strat,
		TotalDurationSec:   totalSec,
		SegmentDurationSec: segSec,
		AspectRatio:        ratio,
		H3Mode:             h3Mode,
		HookStrategy:       firstNonEmptyStr(obj, "hook_strategy", "hookStrategy", "creative_thesis", "creativeThesis"),
		StoryBeats:         firstNonNilSlice(obj, "story_beats", "storyBeats"),
		AssetBible:         bible,
		Segments:           segs,
		QualityChecks:      checks,
		SourceLedger:       ledger,
		QC:                 qcMap,
		RawMarkdown:        strings.TrimSpace(raw),
		ModelUsed:          modelUsed,
		CreatedAt:          time.Now(),
	}
	hydrateDirectorRecordFromRaw(rec)
	return rec
}

func buildDirectorSubmitPayload(rec *directorScriptRecord) map[string]any {
	modeMap := map[string]string{"t2va": "t2v", "i2va": "i2v", "fl2va": "fl2v", "l2va": "fl2v", "ref2va": "r2v"}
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
		prompt := firstNonEmptyStr(s, "video_prompt", "videoPrompt", "prompt_en", "prompt_zh")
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

func marshalDirectorJSONOr(v any, fallback string) string {
	if v == nil {
		return fallback
	}
	b, err := json.Marshal(v)
	if err != nil || len(b) == 0 || string(b) == "null" {
		return fallback
	}
	return string(b)
}

func persistDirectorScript(ctx context.Context, d *common.Deps, rec *directorScriptRecord) error {
	if !hasDB(d) {
		memDirectorScripts.Lock()
		memDirectorScripts.items[rec.ID] = rec
		memDirectorScripts.Unlock()
		return nil
	}
	_, err := d.DB.Pool.Exec(ctx, `
		INSERT INTO director_scripts(
			id, workspace_id, script_kind, title, category, production_template, creative_strategy,
			total_duration_sec, segment_duration_sec, aspect_ratio, h3_mode, hook_strategy,
			asset_bible, segments, raw_markdown, tags, quality_checks, source_ledger, validation_report
		) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13::jsonb,$14::jsonb,$15,$16::jsonb,$17::jsonb,$18::jsonb,$19::jsonb)
	`, rec.ID, rec.WorkspaceID, rec.ScriptKind, rec.Title, rec.Category, rec.ProductionTemplate, rec.CreativeStrategy,
		rec.TotalDurationSec, rec.SegmentDurationSec, rec.AspectRatio, rec.H3Mode, rec.HookStrategy,
		marshalDirectorJSONOr(rec.AssetBible, "{}"), marshalDirectorJSONOr(rec.Segments, "[]"), rec.RawMarkdown,
		marshalDirectorJSONOr(rec.Tags, "[]"), marshalDirectorJSONOr(rec.QualityChecks, "[]"),
		marshalDirectorJSONOr(rec.SourceLedger, "[]"), marshalDirectorJSONOr(rec.ValidationReport, "{}"))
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
			       asset_bible, segments, raw_markdown,
			       COALESCE(quality_checks, '[]'::jsonb), COALESCE(source_ledger, '[]'::jsonb),
			       COALESCE(validation_report, '{}'::jsonb), created_at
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
			var bibleRaw, segsRaw, qcRaw, ledgerRaw, valRaw []byte
			if err := rows.Scan(&rec.ID, &rec.ScriptKind, &rec.Title, &rec.Category, &rec.ProductionTemplate, &rec.CreativeStrategy,
				&rec.TotalDurationSec, &rec.SegmentDurationSec, &rec.AspectRatio, &rec.H3Mode, &rec.HookStrategy,
				&bibleRaw, &segsRaw, &rec.RawMarkdown, &qcRaw, &ledgerRaw, &valRaw, &rec.CreatedAt); err == nil {
				_ = json.Unmarshal(bibleRaw, &rec.AssetBible)
				_ = json.Unmarshal(segsRaw, &rec.Segments)
				decodeDirectorScriptExtraCols(&rec, qcRaw, ledgerRaw, valRaw)
				hydrateDirectorRecordFromRaw(&rec)
				rec.DirectorPayload = buildDirectorSubmitPayload(&rec)
				items = append(items, rec)
			}
		}
		common.OK(w, common.PageData{Items: items, Total: total, Page: page, PageSize: size})
	}
}

func decodeDirectorScriptExtraCols(rec *directorScriptRecord, qcRaw, ledgerRaw, valRaw []byte) {
	if len(qcRaw) > 0 {
		_ = json.Unmarshal(qcRaw, &rec.QualityChecks)
	}
	if rec.QualityChecks == nil {
		rec.QualityChecks = []string{}
	}
	if len(ledgerRaw) > 0 {
		_ = json.Unmarshal(ledgerRaw, &rec.SourceLedger)
	}
	if rec.SourceLedger == nil {
		rec.SourceLedger = []DirectorSourceLedgerItem{}
	}
	if len(valRaw) > 2 {
		var vr DirectorValidationReport
		if json.Unmarshal(valRaw, &vr) == nil {
			rec.ValidationReport = &vr
		}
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
