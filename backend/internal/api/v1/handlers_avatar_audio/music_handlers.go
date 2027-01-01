package handlers_avatar_audio

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/srvor"
	"github.com/go-chi/chi/v5"
)

// handleMusicPolishStyle POST /music/polish-style：调用 Qwen3.8-27B 仅整理曲风定调文本，严禁修改用户歌词。
func (h *Handler) handleMusicPolishStyle(w http.ResponseWriter, r *http.Request) {
	claims, ok := requireClaims(w, r)
	if !ok {
		return
	}
	var req struct {
		Style        string `json:"style"`
		Lyrics       string `json:"lyrics"`
		GenreHint    string `json:"genre_hint"`
		Mood         string `json:"mood"`
		Instrumental bool   `json:"instrumental"`
	}
	if err := common.DecodeJSON(r, &req); err != nil {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体 JSON 格式非法")
		return
	}
	origStyle := strings.TrimSpace(req.Style)
	if origStyle == "" {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请先填写曲风定调文本（style）再进行整理")
		return
	}
	if h.d == nil || h.d.SRVOR == nil {
		common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "本地 Qwen3.8 模型客户端未就绪")
		return
	}
	if !common.PrecheckSyncPoints(w, r, h.d, claims, "music_polish", 1) {
		return
	}
	userPrompt := fmt.Sprintf("原始曲风定调：%s", origStyle)
	if strings.TrimSpace(req.GenreHint) != "" {
		userPrompt += fmt.Sprintf("\n流派偏好：%s", strings.TrimSpace(req.GenreHint))
	}
	if strings.TrimSpace(req.Mood) != "" {
		userPrompt += fmt.Sprintf("\n情绪氛围：%s", strings.TrimSpace(req.Mood))
	}
	sysPrompt := "你是资深音乐制作人与 YuE2-3B 风格提示词专家。请将用户输入整理为适合 YuE2-3B 的单行紧凑英文（或简短中英）逗号分隔风格标签，涵盖流派、节奏 BPM、核心乐器、编配氛围、人声质感与混音质感。严禁输出任何 Markdown（严禁使用 **粗体**、# 标题、列表符号、代码块或多段落说明书），严禁生成、改写或输出任何歌词，仅直接返回单行逗号分隔标签文本。" + musicFolkTranslationRulesPrompt
	if req.Instrumental {
		userPrompt += "\n模式要求：纯器乐无人声（Instrumental Only），严禁出现任何人声、女声、男声、唱腔或合唱描述。"
		sysPrompt = "你是资深配乐制作人与 YuE2-3B 纯器乐提示词专家。当前为纯音乐无人声模式，请将用户输入整理为单行紧凑纯英文逗号分隔器乐标签（包含流派、节奏 BPM、核心主奏乐器、编配层次与混音空间感）。严格要求：1) 必须以 \"instrumental, purely instrumental, no vocals, no singing, background music, \" 开头；2) 严禁出现任何 vocal、vocals、voice、singer、singing、choir、rap、humming、人声、女声、男声、气声、唱腔、独唱、合唱字样；3) 严禁输出任何 Markdown（严禁 **、#、列表符号、换行或多段落说明书）；4) 严禁生成或输出任何歌词，仅返回单行标签。" + musicFolkTranslationRulesPrompt
	}
	temp := 0.3
	resp, err := h.d.SRVOR.ChatCompletions(r.Context(), srvor.ChatRequest{
		Model: "qwen3.8-27b",
		Messages: []srvor.ChatMessage{
			{Role: "system", Content: sysPrompt},
			{Role: "user", Content: userPrompt},
		},
		Temperature:     &temp,
		MaxTokens:       1024,
		DisableThinking: true,
	}, false)
	if err != nil {
		common.Error(w, http.StatusBadGateway, common.CodeUpstream, "调用 Qwen3.8 整理曲风失败: "+err.Error())
		return
	}
	polished := origStyle
	if txt := extractLLMText(resp); txt != "" {
		polished = txt
	}
	correctionApplied := false
	if issues := findMusicInstrumentViolations(origStyle, polished); len(issues) > 0 {
		fixTemp := 0.1
		fixPrompt := fmt.Sprintf("上次输出存在以下民乐/乐器译名违例：\n- %s\n请仅修正违例译名，保持其余标签不变并输出单行逗号分隔标签。原输入：%s", strings.Join(issues, "\n- "), origStyle)
		if resp2, err2 := h.d.SRVOR.ChatCompletions(r.Context(), srvor.ChatRequest{
			Model: "qwen3.8-27b",
			Messages: []srvor.ChatMessage{
				{Role: "system", Content: sysPrompt},
				{Role: "user", Content: userPrompt},
				{Role: "assistant", Content: polished},
				{Role: "user", Content: fixPrompt},
			},
			Temperature:     &fixTemp,
			MaxTokens:       1024,
			DisableThinking: true,
		}, false); err2 == nil {
			if txt2 := extractLLMText(resp2); txt2 != "" {
				polished = txt2
				correctionApplied = true
			}
		}
		if len(findMusicInstrumentViolations(origStyle, polished)) > 0 {
			common.Error(w, http.StatusUnprocessableEntity, common.CodeBadRequest, "本地模型遗漏或替换了指定乐器，原曲风已保留，请手动调整")
			return
		}
	}
	if req.Instrumental {
		polished = formatInstrumentalPolishStyle(polished)
	} else {
		if single := stripStyleMarkdownSingleLine(polished); single != "" {
			polished = single
		}
	}
	_ = common.CommitSyncPoints(r.Context(), h.d, claims, "music_polish", "AI 润色曲风", 1)
	common.OK(w, map[string]any{
		"original_style":           origStyle,
		"polished_style":           polished,
		"instrumental":             req.Instrumental,
		"lyrics_untouched":         true,
		"preview_only":             true,
		"instrument_guard_checked": true,
		"correction_applied":       correctionApplied,
	})
}

// handleMusicGenerateLyrics POST /music/generate-lyrics：调用 Qwen3.8-27B 一键生成或润色带 [Intro]/[Verse]/[Chorus]/[Bridge]/[Outro] 标签的结构化歌词。
func (h *Handler) handleMusicGenerateLyrics(w http.ResponseWriter, r *http.Request) {
	claims, ok := requireClaims(w, r)
	if !ok {
		return
	}
	var req struct {
		Title          string `json:"title"`
		Style          string `json:"style"`
		Theme          string `json:"theme"`
		Language       string `json:"language"`
		DurationSec    int    `json:"duration_sec"`
		ExistingLyrics string `json:"existing_lyrics"`
		Mode           string `json:"mode"` // generate | rewrite
	}
	if err := common.DecodeJSON(r, &req); err != nil {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体 JSON 格式非法")
		return
	}
	if h.d == nil || h.d.SRVOR == nil {
		common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "本地 Qwen3.8 模型客户端未就绪")
		return
	}
	if !common.PrecheckSyncPoints(w, r, h.d, claims, "music_lyrics", 1) {
		return
	}

	lang := strings.ToLower(strings.TrimSpace(req.Language))
	langLabel := "中文（标准现代流行汉语）"
	switch lang {
	case "", "zh", "zh-cn":
		lang = "zh"
	case "en":
		langLabel = "英文（地道自然英语歌词）"
	case "bilingual":
		langLabel = "中英双语（中文主歌与流畅英文副歌或双语自然穿插）"
	case "yue":
		langLabel = "粤语（地道香港流行粤语用词与押韵）"
	default:
		lang = "zh"
	}

	durSec := req.DurationSec
	if durSec <= 0 {
		durSec = 120
	}
	if durSec < 30 {
		durSec = 30
	}
	if durSec > 300 {
		durSec = 300
	}

	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode != "rewrite" {
		mode = "generate"
	}

	structureGuide := "标准完整版（约 18–26 行），包含：[Intro]、[Verse]、[Pre-Chorus]、[Chorus]、[Verse]、[Chorus]、[Bridge]、[Outro]"
	if durSec <= 60 {
		structureGuide = "精炼短曲版（约 8–12 行），包含：[Intro]、[Verse]、[Chorus]、[Outro]"
	} else if durSec > 180 {
		structureGuide = "加长叙事版（约 28–40 行），包含：[Intro]、[Verse 1]、[Pre-Chorus]、[Chorus]、[Verse 2]、[Pre-Chorus]、[Chorus]、[Bridge]、[Instrumental]、[Chorus]、[Outro]"
	}

	titleIn := strings.TrimSpace(req.Title)
	styleIn := strings.TrimSpace(req.Style)
	themeIn := strings.TrimSpace(req.Theme)
	existingIn := strings.TrimSpace(req.ExistingLyrics)

	var ub strings.Builder
	if mode == "rewrite" && existingIn != "" {
		ub.WriteString("任务模式：基于用户现有歌词进行结构化润色、补齐段落标签并扩写优化韵律与意象。\n")
		ub.WriteString("现有歌词草稿：\n" + existingIn + "\n\n")
	} else {
		ub.WriteString("任务模式：原创生成完整可演唱的结构化歌词。\n")
	}
	if themeIn != "" {
		ub.WriteString("创作主题/灵感：" + themeIn + "\n")
	} else if titleIn == "" && styleIn == "" && existingIn == "" {
		ub.WriteString("创作主题/灵感：都市夜晚的微光与追梦勇气（通用原创流行主题）\n")
	}
	if titleIn != "" {
		ub.WriteString("已有歌曲标题：" + titleIn + "\n")
	}
	if styleIn != "" {
		ub.WriteString("已有曲风定调：" + styleIn + "\n")
	}
	ub.WriteString(fmt.Sprintf("演唱语种：%s\n目标时长：%d 秒\n推荐段落结构：%s\n", langLabel, durSec, structureGuide))
	ub.WriteString("请严格仅输出纯 JSON 对象，绝不添加任何 Markdown 围栏外的解释说明。")

	temp := 0.75
	resp, err := h.d.SRVOR.ChatCompletions(r.Context(), srvor.ChatRequest{
		Model: "qwen3.8-27b",
		Messages: []srvor.ChatMessage{
			{
				Role: "system",
				Content: "你是顶级华语与国际流行词曲创作人，深谙 YuE2-3B 结构化音乐生成规范。" +
					"你必须严格仅输出一个合法的 JSON 对象，格式为：" +
					`{"title":"建议歌名","lyrics":"完整带[Intro]/[Verse]/[Chorus]/[Bridge]/[Outro]结构标签的歌词文本（段落间用空行分隔）","suggested_style":"建议英文+中文曲风标签（含流派、BPM、主奏乐器、人声质感）"}` +
					"。禁止输出任何思考过程或 JSON 之外的解释文字。",
			},
			{Role: "user", Content: ub.String()},
		},
		Temperature:     &temp,
		MaxTokens:       4096,
		DisableThinking: true,
	}, false)
	if err != nil {
		common.Error(w, http.StatusBadGateway, common.CodeUpstream, "调用 Qwen3.8 生成歌词失败: "+err.Error())
		return
	}

	rawText := extractLLMText(resp)
	outTitle, outLyrics, outStyle := parseGeneratedLyricsOutput(rawText, titleIn, styleIn)
	if strings.TrimSpace(outLyrics) == "" {
		common.Error(w, http.StatusBadGateway, common.CodeUpstream, "AI 未能返回有效歌词内容，请重试")
		return
	}
	_ = common.CommitSyncPoints(r.Context(), h.d, claims, "music_lyrics", outTitle, 1)
	common.OK(w, map[string]any{
		"title":           outTitle,
		"lyrics":          outLyrics,
		"suggested_style": outStyle,
		"language":        lang,
		"duration_sec":    durSec,
		"mode":            mode,
	})
}

func parseGeneratedLyricsOutput(raw, fallbackTitle, fallbackStyle string) (title, lyrics, suggestedStyle string) {
	cleaned := strings.TrimSpace(raw)
	// 1. 剥离 ```json ... ``` 或 ``` ... ``` 代码块围栏
	jsonCandidate := cleaned
	if idx := strings.Index(jsonCandidate, "```json"); idx >= 0 {
		jsonCandidate = jsonCandidate[idx+len("```json"):]
		if end := strings.Index(jsonCandidate, "```"); end >= 0 {
			jsonCandidate = jsonCandidate[:end]
		}
	} else if idx := strings.Index(jsonCandidate, "```"); idx >= 0 {
		jsonCandidate = jsonCandidate[idx+len("```"):]
		if end := strings.Index(jsonCandidate, "```"); end >= 0 {
			jsonCandidate = jsonCandidate[:end]
		}
	}
	jsonCandidate = strings.TrimSpace(jsonCandidate)
	if start := strings.IndexByte(jsonCandidate, '{'); start >= 0 {
		if end := strings.LastIndexByte(jsonCandidate, '}'); end > start {
			var parsed struct {
				Title          string `json:"title"`
				Lyrics         string `json:"lyrics"`
				SuggestedStyle string `json:"suggested_style"`
				Style          string `json:"style"`
			}
			if json.Unmarshal([]byte(jsonCandidate[start:end+1]), &parsed) == nil && strings.TrimSpace(parsed.Lyrics) != "" {
				title = strings.TrimSpace(parsed.Title)
				lyrics = strings.TrimSpace(parsed.Lyrics)
				suggestedStyle = defaultStr(parsed.SuggestedStyle, parsed.Style)
			}
		}
	}

	// 2. 容错兜底：若模型直接返回纯文本歌词而非 JSON，则干净剥离围栏并确保具备结构标签
	if lyrics == "" {
		plain := strings.TrimSpace(jsonCandidate)
		plain = strings.ReplaceAll(plain, `\n`, "\n")
		lyrics = strings.TrimSpace(plain)
	}
	if lyrics != "" {
		lyrics = strings.ReplaceAll(lyrics, "\r\n", "\n")
		lower := strings.ToLower(lyrics)
		hasVerse := strings.Contains(lower, "[verse")
		hasChorus := strings.Contains(lower, "[chorus")
		if !hasVerse && !hasChorus {
			lines := strings.Split(lyrics, "\n")
			nonEmpty := make([]string, 0, len(lines))
			for _, l := range lines {
				if s := strings.TrimSpace(l); s != "" {
					nonEmpty = append(nonEmpty, s)
				}
			}
			if len(nonEmpty) >= 4 {
				mid := len(nonEmpty) / 2
				lyrics = "[Verse]\n" + strings.Join(nonEmpty[:mid], "\n") + "\n\n[Chorus]\n" + strings.Join(nonEmpty[mid:], "\n")
			} else if len(nonEmpty) > 0 {
				lyrics = "[Verse]\n" + strings.Join(nonEmpty, "\n") + "\n\n[Chorus]\n" + strings.Join(nonEmpty, "\n")
			}
		}
	}
	if title == "" {
		title = defaultStr(fallbackTitle, "原创音乐作品")
	}
	if suggestedStyle == "" {
		suggestedStyle = defaultStr(fallbackStyle, "pop, atmospheric synth, warm expressive vocals, 110 BPM, 流行质感")
	}
	return title, lyrics, suggestedStyle
}

// handleMusicTranscribe POST /music/transcribe：对接 :29109/v1/music/transcribe (SheetSage2) 扒谱返回和弦与旋律 ABC 乐谱。
func (h *Handler) handleMusicTranscribe(w http.ResponseWriter, r *http.Request) {
	claims, ok := requireClaims(w, r)
	if !ok {
		return
	}
	var filename, audioAssetID string
	var melodyOnly bool
	var audioBytes []byte

	if isMultipart(r) {
		fn, data, found, err := readUploadedFile(r, []string{"audio", "file", "song"}, maxAudioBytes)
		if err != nil {
			status, code := http.StatusBadRequest, common.CodeBadRequest
			if isPayloadTooLargeErr(err) {
				status, code = http.StatusRequestEntityTooLarge, common.CodePayloadTooBig
			}
			common.Error(w, status, code, err.Error())
			return
		}
		if found {
			filename, audioBytes = fn, data
		}
		audioAssetID = strings.TrimSpace(r.FormValue("audio_asset_id"))
		melodyOnly = strings.EqualFold(strings.TrimSpace(r.FormValue("melody_only")), "true")
	} else {
		var req struct {
			AudioAssetID string `json:"audio_asset_id"`
			MelodyOnly   bool   `json:"melody_only"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体 JSON 格式非法")
			return
		}
		audioAssetID, melodyOnly = strings.TrimSpace(req.AudioAssetID), req.MelodyOnly
	}

	if len(audioBytes) == 0 && audioAssetID != "" {
		a, err := h.loadAsset(r.Context(), claims.WorkspaceID, audioAssetID)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, err.Error())
			return
		}
		b, err := os.ReadFile(a.AbsPath)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "读取待扒谱音频失败")
			return
		}
		filename, audioBytes = a.Filename, b
	}
	if len(audioBytes) == 0 {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请上传音频文件或提供 audio_asset_id")
		return
	}

	if h.d == nil || h.d.SRVOR == nil {
		common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "SheetSage2 音频扒谱客户端未就绪")
		return
	}
	if !common.PrecheckSyncPoints(w, r, h.d, claims, "music_transcribe", 1) {
		return
	}
	res, err := h.d.SRVOR.TranscribeMusic(r.Context(), srvor.FilePart{Filename: filename, Data: audioBytes}, melodyOnly)
	if err != nil {
		common.Error(w, http.StatusBadGateway, common.CodeUpstream, "SheetSage2 音频扒谱失败: "+err.Error())
		return
	}
	bpmVal := res["bpm"]
	if bpmVal == nil {
		bpmVal = res["tempo"]
	}
	_ = common.CommitSyncPoints(r.Context(), h.d, claims, "music_transcribe", filename, 1)
	common.OK(w, map[string]any{
		"engine":         "SheetSage2",
		"melody_only":    melodyOnly,
		"bpm":            bpmVal,
		"tempo":          bpmVal,
		"key":            res["key"],
		"time_signature": res["time_signature"],
		"abc":            res["abc"],
		"chords":         res["chords"],
		"melody":         res["melody"],
		"result":         res,
	})
}

// handleMusicBackendStatus GET /music/backend-status：调 :29109/healthz 与 /v1/music/status，按角色返回脱敏摘要或完整详情。
func (h *Handler) handleMusicBackendStatus(w http.ResponseWriter, r *http.Request) {
	claims, ok := requireClaims(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	health := h.fetchMusicHealthz(ctx)
	statusMap, statusErr := map[string]any{}, error(nil)
	if h.d != nil && h.d.SRVOR != nil {
		statusMap, statusErr = h.d.SRVOR.MusicStatus(ctx)
	}
	online := (health != nil && health["ok"] == true) || statusErr == nil
	runningCount := toInt(statusMap["running_count"])
	queuedCount := toInt(statusMap["queued_count"])
	busy := runningCount > 0 || queuedCount > 0

	summary := "音乐创作引擎就绪（空闲）"
	if !online {
		summary = "音乐创作引擎暂不可达，请稍后重试"
	} else if busy {
		summary = fmt.Sprintf("音乐引擎运行中：当前 %d 个生成中，%d 个排队中", runningCount, queuedCount)
	}

	// 普通用户返回脱敏队列摘要，严禁暴露底层设备号或内部节点详情
	if !strings.EqualFold(claims.Role, "admin") {
		common.OK(w, map[string]any{
			"online":           online,
			"yue2_online":      online,
			"sheetsage_online": online,
			"busy":             busy,
			"running_count":    runningCount,
			"queued_count":     queuedCount,
			"summary":          summary,
			"role_view":        "creator_sanitized",
			"is_admin":         false,
		})
		return
	}

	// 管理员返回完整设备与模型加载状态及队列详情，同时平铺顶层字段对齐前端视图
	device := ""
	yue2Loaded := false
	sheetsageLoaded := false
	vaeLoaded := false
	modelName := "YuE2-3B"
	if health != nil {
		device = toString(health["device"])
		yue2Loaded, _ = health["yue2_loaded"].(bool)
		sheetsageLoaded, _ = health["sheetsage_loaded"].(bool)
		vaeLoaded, _ = health["vae_loaded"].(bool)
		if m := toString(health["model"]); m != "" {
			modelName = m
		}
	}
	common.OK(w, map[string]any{
		"online":           online,
		"yue2_online":      online,
		"sheetsage_online": online && (sheetsageLoaded || health == nil),
		"busy":             busy,
		"running_count":    runningCount,
		"queued_count":     queuedCount,
		"device":           device,
		"yue2_loaded":      yue2Loaded,
		"sheetsage_loaded": sheetsageLoaded,
		"vae_loaded":       vaeLoaded,
		"model":            modelName,
		"summary":          summary,
		"role_view":        "admin_detail",
		"is_admin":         true,
		"healthz":          health,
		"queue_detail":     statusMap,
	})
}

func (h *Handler) fetchMusicHealthz(ctx context.Context) map[string]any {
	if h.d == nil || h.d.Config == nil || strings.TrimSpace(h.d.Config.SRVOR.MusicURL) == "" {
		return nil
	}
	u := strings.TrimRight(h.d.Config.SRVOR.MusicURL, "/") + "/healthz"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil
	}
	resp, err := h.extHTTP.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var out map[string]any
	if json.Unmarshal(raw, &out) != nil {
		return nil
	}
	return out
}

func resolveMusicTaskActualStyle(params, result map[string]any) string {
	return defaultStr(toString(result["actual_style"]), defaultStr(toString(params["actual_style"]), toString(params["style"])))
}

// handleListMusicTasks GET /music/tasks：音乐创作任务列表（显式平铺 actual_style 字段供队列展示实际使用曲风）。
func (h *Handler) handleListMusicTasks(w http.ResponseWriter, r *http.Request) {
	claims, ok := requireClaims(w, r)
	if !ok {
		return
	}
	page, pageSize := common.ParsePagination(r)
	if !h.hasDB() {
		common.OK(w, map[string]any{"items": []map[string]any{}, "total": 0, "page": page, "page_size": pageSize})
		return
	}
	var total int64
	_ = h.d.DB.Pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM generation_tasks WHERE workspace_id=$1 AND module='music'`, claims.WorkspaceID).Scan(&total)
	rows, err := h.d.DB.Pool.Query(r.Context(), `
		SELECT id, module, sub_mode, engine, title, status, progress, stage, error_message,
		       params_snapshot, result_payload, COALESCE(output_asset_id,''),
		       started_at, finished_at, active_started_at, COALESCE(active_duration_ms, 0),
		       created_at, updated_at
		FROM generation_tasks WHERE workspace_id=$1 AND module='music'
		ORDER BY created_at DESC LIMIT $2 OFFSET $3
	`, claims.WorkspaceID, pageSize, (page-1)*pageSize)
	if err != nil {
		common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询音乐任务列表失败")
		return
	}
	defer rows.Close()
	now := time.Now()
	items := make([]map[string]any, 0)
	for rows.Next() {
		var id, mod, sub, eng, title, st, stage, errMsg, outID string
		var prog int
		var paramsRaw, resRaw []byte
		var startedAt, finishedAt, activeStartedAt *time.Time
		var activeDurMs int64
		var createdAt, updatedAt time.Time
		if rows.Scan(&id, &mod, &sub, &eng, &title, &st, &prog, &stage, &errMsg, &paramsRaw, &resRaw, &outID, &startedAt, &finishedAt, &activeStartedAt, &activeDurMs, &createdAt, &updatedAt) == nil {
			params, result := map[string]any{}, map[string]any{}
			_ = json.Unmarshal(paramsRaw, &params)
			_ = json.Unmarshal(resRaw, &result)
			actualStyle := resolveMusicTaskActualStyle(params, result)
			item := map[string]any{
				"id": id, "task_id": id, "module": mod, "sub_mode": sub, "engine": eng,
				"title": title, "status": st, "progress": prog, "stage": stage, "error_message": errMsg,
				"actual_style": actualStyle, "params_snapshot": nonNilMap(params),
				"result_payload": common.SanitizeResultPayload(result, outID), "output_asset_id": outID,
				"started_at": startedAt, "finished_at": finishedAt,
				"active_started_at": activeStartedAt, "active_duration_ms": activeDurMs,
				"generation_duration_ms": queue.ComputeGenerationDurationMs(st, activeDurMs, activeStartedAt, now),
				"created_at": createdAt, "updated_at": updatedAt,
			}
			if outID != "" {
				item["audio_url"] = fmt.Sprintf("/api/v1/assets/%s/download?inline=1", outID)
			}
			items = append(items, item)
		}
	}
	common.OK(w, map[string]any{"items": items, "total": total, "page": page, "page_size": pageSize})
}

// handleGetMusicTaskDetail GET /music/tasks/{id}：音乐任务详情（显式返回 actual_style 与最新产物地址）。
func (h *Handler) handleGetMusicTaskDetail(w http.ResponseWriter, r *http.Request) {
	claims, ok := requireClaims(w, r)
	if !ok {
		return
	}
	taskID := strings.TrimSpace(chi.URLParam(r, "id"))
	if taskID == "" {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少任务 id")
		return
	}
	if !h.hasDB() {
		common.Error(w, http.StatusNotFound, common.CodeNotFound, "未找到音乐任务: "+taskID)
		return
	}
	var mod, sub, eng, title, st, stage, errMsg, outID string
	var prog int
	var paramsRaw, resRaw []byte
	var startedAt, finishedAt, activeStartedAt *time.Time
	var activeDurMs int64
	var createdAt, updatedAt time.Time
	err := h.d.DB.Pool.QueryRow(r.Context(), `
		SELECT module, sub_mode, engine, title, status, progress, stage, error_message,
		       params_snapshot, result_payload, COALESCE(output_asset_id,''),
		       started_at, finished_at, active_started_at, COALESCE(active_duration_ms, 0),
		       created_at, updated_at
		FROM generation_tasks WHERE id=$1 AND workspace_id=$2 AND module='music'
	`, taskID, claims.WorkspaceID).Scan(&mod, &sub, &eng, &title, &st, &prog, &stage, &errMsg, &paramsRaw, &resRaw, &outID, &startedAt, &finishedAt, &activeStartedAt, &activeDurMs, &createdAt, &updatedAt)
	if err != nil {
		common.Error(w, http.StatusNotFound, common.CodeNotFound, "未找到音乐任务")
		return
	}
	params, result := map[string]any{}, map[string]any{}
	_ = json.Unmarshal(paramsRaw, &params)
	_ = json.Unmarshal(resRaw, &result)
	actualStyle := resolveMusicTaskActualStyle(params, result)
	item := map[string]any{
		"id": taskID, "task_id": taskID, "module": mod, "sub_mode": sub, "engine": eng,
		"title": title, "status": st, "progress": prog, "stage": stage, "error_message": errMsg,
		"actual_style": actualStyle, "params_snapshot": nonNilMap(params),
		"result_payload": common.SanitizeResultPayload(result, outID), "output_asset_id": outID,
		"started_at": startedAt, "finished_at": finishedAt,
		"active_started_at": activeStartedAt, "active_duration_ms": activeDurMs,
		"generation_duration_ms": queue.ComputeGenerationDurationMs(st, activeDurMs, activeStartedAt, time.Now()),
		"created_at": createdAt, "updated_at": updatedAt,
	}
	if outID != "" {
		item["audio_url"] = fmt.Sprintf("/api/v1/assets/%s/download?inline=1", outID)
	}
	common.OK(w, item)
}
