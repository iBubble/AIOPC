package handlers_visual

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/ai-opc/opc-server/internal/srvor"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// RegisterGridStoryboardRoutes 注册 6/9/18/25 宫格分镜整图规划、生成、单格重绘与素材库识格调词路由。
func RegisterGridStoryboardRoutes(r chi.Router, d *common.Deps) {
	r.Group(func(pr chi.Router) {
		pr.Use(security.AuthMiddleware(d.Sessions))
		pr.Post("/images/grid-storyboard/plan", handleGridStoryboardPlan(d))
		pr.Post("/images/grid-storyboard/generate", handleGridStoryboardGenerate(d))
		pr.Get("/images/grid-storyboard/library", handleGridStoryboardLibrary(d))
		pr.Post("/images/grid-storyboard/{asset_id}/regenerate-cell", handleGridStoryboardRegenerateCell(d))
		pr.Patch("/images/grid-storyboard/{asset_id}/shots", handleGridStoryboardUpdateShots(d))
		pr.Post("/videos/grid-storyboard/inspect-asset", handleGridStoryboardInspectAsset(d))
	})
}

type gridStoryboardShotMeta struct {
	Index          int    `json:"index"`
	AssetID        string `json:"asset_id,omitempty"`
	URL            string `json:"url,omitempty"`
	Title          string `json:"title"`
	ShotSize       string `json:"shot_size"`
	CameraMovement string `json:"camera_movement"`
	DurationSec    int    `json:"duration_sec"`
	VisualPrompt   string `json:"visual_prompt"`
	MotionPrompt   string `json:"motion_prompt"`
}

type gridPlanRequest struct {
	Title       string                   `json:"title"`
	StoryPrompt string                   `json:"story_prompt"`
	GridCount   int                      `json:"grid_count"`
	AspectRatio string                   `json:"aspect_ratio"`
	StyleNotes  string                   `json:"style_notes"`
	SeedShots   []gridStoryboardShotMeta `json:"seed_shots"`
}

type gridGenerateRequest struct {
	Title             string                   `json:"title"`
	StoryPrompt       string                   `json:"story_prompt"`
	StyleBible        string                   `json:"style_bible"`
	GridCount         int                      `json:"grid_count"`
	AspectRatio       string                   `json:"aspect_ratio"`
	LayoutMode        string                   `json:"layout_mode"` // seamless | annotated
	ConsistencyAnchor *bool                    `json:"consistency_anchor"`
	ReferenceAssetIDs []string                 `json:"reference_asset_ids"`
	LoRAID            string                   `json:"lora_id"`
	LoRAScale         *float64                 `json:"lora_scale"`
	Shots             []gridStoryboardShotMeta `json:"shots"`
	Sync              bool                     `json:"sync"`
}

type memGridAssetRecord struct {
	ID          string
	WorkspaceID string
	UserID      string
	AssetType   string
	SourceTag   string
	Filename    string
	MimeType    string
	FileSize    int64
	AbsPath     string
	Width       int
	Height      int
	URL         string
	Meta        map[string]any
	CreatedAt   time.Time
}

var memGridMetaStore = struct {
	sync.RWMutex
	order []string
	items map[string]*memGridAssetRecord
}{items: map[string]*memGridAssetRecord{}}

func sanitizeGridMotionPrompt(raw string) string {
	s := gridShotTagPattern.ReplaceAllString(raw, " ")
	s = gridH3LabelPattern.ReplaceAllString(s, " ")
	s = gridTimecodePattern.ReplaceAllString(s, "moment")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.TrimSpace(strings.Join(strings.Fields(s), " "))
}

func normalizeGridShotDurationMap(gridCount int) map[int]int {
	_, _, _, longShots, _ := gridLayoutSpec(gridCount)
	m := make(map[int]int, gridCount)
	for i := 1; i <= gridCount; i++ {
		m[i] = 1
	}
	for _, ls := range longShots {
		if ls >= 1 && ls <= gridCount {
			m[ls] = 2
		}
	}
	return m
}

func fallbackPlanGridShots(storyPrompt, styleNotes string, gridCount int, seeds []gridStoryboardShotMeta) (string, []gridStoryboardShotMeta) {
	durMap := normalizeGridShotDurationMap(gridCount)
	baseStory := strings.TrimSpace(storyPrompt)
	if baseStory == "" {
		baseStory = "Cinematic storytelling sequence with clear subject action and lighting continuity"
	}
	clauses := strings.FieldsFunc(baseStory, func(r rune) bool {
		return r == '。' || r == '；' || r == '\n' || r == '.' || r == ';'
	})
	cleanClauses := make([]string, 0, len(clauses))
	for _, c := range clauses {
		if t := strings.TrimSpace(c); t != "" {
			cleanClauses = append(cleanClauses, t)
		}
	}
	if len(cleanClauses) == 0 {
		cleanClauses = []string{baseStory}
	}
	shotSizes := []string{"远景", "全景", "中景", "近景", "特写"}
	camMoves := []string{"缓慢推进", "平滑横摇", "跟拍移动", "轻微升镜", "定机稳拍"}
	motionTemplates := []string{
		"Slow smooth camera push in as the subject performs a clear natural movement.",
		"Gentle tracking pan following the main subject across the illuminated scene.",
		"Steady medium close-up capturing subtle expressive gesture and ambient motion.",
		"Subtle upward tilt revealing environmental depth while maintaining subject focus.",
		"Controlled pull-back framing the culminating posture and atmospheric lighting.",
	}
	styleBible := strings.TrimSpace(styleNotes)
	if styleBible == "" {
		styleBible = "统一主角外貌特征、服装材质、场景陈设与自然电影光影色调，确保跨镜头视觉连续。"
	}
	shots := make([]gridStoryboardShotMeta, 0, gridCount)
	for i := 1; i <= gridCount; i++ {
		if i-1 < len(seeds) && strings.TrimSpace(seeds[i-1].VisualPrompt) != "" {
			s := seeds[i-1]
			s.Index = i
			s.DurationSec = durMap[i]
			if strings.TrimSpace(s.Title) == "" {
				s.Title = fmt.Sprintf("第 %02d 镜", i)
			}
			if strings.TrimSpace(s.ShotSize) == "" {
				s.ShotSize = shotSizes[(i-1)%len(shotSizes)]
			}
			if strings.TrimSpace(s.CameraMovement) == "" {
				s.CameraMovement = camMoves[(i-1)%len(camMoves)]
			}
			s.MotionPrompt = sanitizeGridMotionPrompt(s.MotionPrompt)
			if s.MotionPrompt == "" {
				s.MotionPrompt = motionTemplates[(i-1)%len(motionTemplates)]
			}
			shots = append(shots, s)
			continue
		}
		clause := cleanClauses[(i-1)%len(cleanClauses)]
		sz := shotSizes[(i-1)%len(shotSizes)]
		cm := camMoves[(i-1)%len(camMoves)]
		vis := fmt.Sprintf("第%02d/%d镜（%s · %s）：%s。%s", i, gridCount, sz, cm, clause, styleBible)
		mot := motionTemplates[(i-1)%len(motionTemplates)]
		shots = append(shots, gridStoryboardShotMeta{
			Index:          i,
			Title:          fmt.Sprintf("镜%02d · %s", i, truncateRunes(clause, 14)),
			ShotSize:       sz,
			CameraMovement: cm,
			DurationSec:    durMap[i],
			VisualPrompt:   vis,
			MotionPrompt:   mot,
		})
	}
	return styleBible, shots
}

func planGridShotsInternal(ctx context.Context, d *common.Deps, wsID string, req gridPlanRequest) (string, string, []gridStoryboardShotMeta, bool) {
	gridCount := req.GridCount
	if _, _, _, _, ok := gridLayoutSpec(gridCount); !ok {
		gridCount = 9
	}
	cleanStory, _, _ := resolvePromptMentions(ctx, d, wsID, req.StoryPrompt)
	fallbackBible, fallbackShots := fallbackPlanGridShots(cleanStory, req.StyleNotes, gridCount, req.SeedShots)
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = truncateRunes(cleanStory, 24)
		if title == "" {
			title = fmt.Sprintf("%d宫格分镜方案", gridCount)
		}
	}
	if d == nil || d.SRVOR == nil || strings.TrimSpace(cleanStory) == "" {
		return title, fallbackBible, fallbackShots, true
	}

	cols, rows, totalSec, longShots, _ := gridLayoutSpec(gridCount)
	seedJSON, _ := json.Marshal(req.SeedShots)
	userMsg := strings.Join([]string{
		fmt.Sprintf("请把用户的剧情/整体分镜需求精准拆分为严格 %d 个分镜镜头（%d×%d 宫格，建议视频总时长 %d 秒，2秒重点镜头编号：%v，其余为1秒单动作镜头）。", gridCount, cols, rows, totalSec, longShots),
		`严格输出单一合法 JSON 对象：{"title":"方案标题","style_bible":"全片人物服装与光线色调锚定描述","shots":[{"index":1,"title":"镜01简题","shot_size":"远景|全景|中景|近景|特写","camera_movement":"推镜|拉镜|摇镜|跟拍|定机","duration_sec":2,"visual_prompt":"高清静帧出图画面提示词","motion_prompt":"Single-line English video motion prompt for this shot without brackets or timecodes"}]}` + "\n规则：",
		fmt.Sprintf("1. shots 数组长度必须严格等于 %d，index 从 1 连续到 %d；", gridCount, gridCount),
		"2. visual_prompt 必须包含统一人物外貌/服装/环境/光影锚定，适合单张静态图像生成；",
		"3. motion_prompt 必须是清晰的单行英文视频运镜与人物动作词，严禁包含 [Shot]、00:00 时间码或换行，用于控制视频生成及首尾帧动作；",
		"剧情需求：" + cleanStory,
		"补充风格要求：" + strings.TrimSpace(req.StyleNotes),
		fmt.Sprintf("画面比例：%s；已有参考种子镜头：%s", fallbackStr(req.AspectRatio, "16:9"), string(seedJSON)),
	}, "\n")
	temp := 0.35
	resp, err := d.SRVOR.ChatCompletions(ctx, srvor.ChatRequest{
		Messages: []srvor.ChatMessage{
			{Role: "system", Content: "你是专业影视分镜导演与提示词架构师，只输出严格符合 schema 的合法 JSON，绝不输出解释文字或思考过程。"},
			{Role: "user", Content: userMsg},
		},
		Temperature:     &temp,
		MaxTokens:       8192,
		DisableThinking: true,
	}, false)
	if err != nil {
		return title, fallbackBible, fallbackShots, true
	}
	raw := extractChatReplyText(resp)
	var parsed struct {
		Title      string                   `json:"title"`
		StyleBible string                   `json:"style_bible"`
		Shots      []gridStoryboardShotMeta `json:"shots"`
	}
	if json.Unmarshal([]byte(extractJSONObject(raw)), &parsed) != nil || len(parsed.Shots) == 0 {
		return title, fallbackBible, fallbackShots, true
	}
	if strings.TrimSpace(parsed.Title) != "" {
		title = strings.TrimSpace(parsed.Title)
	}
	bible := fallbackStr(parsed.StyleBible, fallbackBible)
	durMap := normalizeGridShotDurationMap(gridCount)
	out := make([]gridStoryboardShotMeta, gridCount)
	copy(out, fallbackShots)
	for i := 0; i < len(parsed.Shots) && i < gridCount; i++ {
		ps := parsed.Shots[i]
		idx := i + 1
		if ps.Index >= 1 && ps.Index <= gridCount && strings.TrimSpace(ps.VisualPrompt) != "" {
			idx = ps.Index
		}
		target := out[idx-1]
		target.Index = idx
		if d := ps.DurationSec; d == 1 || d == 2 {
			target.DurationSec = d
		} else {
			target.DurationSec = durMap[idx]
		}
		if t := strings.TrimSpace(ps.Title); t != "" {
			target.Title = t
		}
		if sz := strings.TrimSpace(ps.ShotSize); sz != "" {
			target.ShotSize = sz
		}
		if cm := strings.TrimSpace(ps.CameraMovement); cm != "" {
			target.CameraMovement = cm
		}
		if vp := strings.TrimSpace(ps.VisualPrompt); vp != "" {
			target.VisualPrompt = vp
		}
		if mp := sanitizeGridMotionPrompt(ps.MotionPrompt); mp != "" {
			target.MotionPrompt = mp
		}
		out[idx-1] = target
	}
	return title, bible, out, false
}

func handleGridStoryboardPlan(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		var req gridPlanRequest
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		if _, _, _, _, ok := gridLayoutSpec(req.GridCount); !ok {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "grid_count 仅支持 6 / 9 / 18 / 25")
			return
		}
		if strings.TrimSpace(req.StoryPrompt) == "" && len(req.SeedShots) == 0 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请输入剧情描述或整体分镜提示词")
			return
		}
		title, bible, shots, usedFallback := planGridShotsInternal(r.Context(), d, claims.WorkspaceID, req)
		cols, rows, recDur, _, _ := gridLayoutSpec(req.GridCount)
		common.OK(w, map[string]any{
			"title":                    title,
			"style_bible":              bible,
			"grid_count":               req.GridCount,
			"cols":                     cols,
			"rows":                     rows,
			"recommended_duration_sec": recDur,
			"used_fallback":            usedFallback,
			"shots":                    shots,
		})
	}
}

func generateSingleGridCellImage(
	ctx context.Context, d *common.Deps, prompt, size string,
	userRefs []srvor.FilePart, anchorPart *srvor.FilePart,
	t2iLora *srvor.LoRAConfig, i2iLora *srvor.LoRAConfig,
) ([]byte, error) {
	refs := make([]srvor.FilePart, 0, 4)
	for _, r := range userRefs {
		if len(r.Data) > 0 && len(refs) < 4 {
			refs = append(refs, r)
		}
	}
	if anchorPart != nil && len(anchorPart.Data) > 0 && len(refs) < 4 {
		refs = append(refs, *anchorPart)
	}
	if len(refs) > 0 {
		editPrompt := prompt
		if anchorPart != nil && len(anchorPart.Data) > 0 {
			editPrompt = "保持与参考图一致的主角外貌特征、服装质感、环境与光影基调，切换构图与动作呈现当前镜头：" + prompt
		}
		resp, err := d.SRVOR.EditQwenImage(ctx, srvor.QwenEditRequest{
			Prompt: editPrompt,
			Images: refs,
			Size:   size,
			N:      1,
			LoRA:   i2iLora,
		})
		if err != nil {
			return nil, err
		}
		return extractFirstImageBytes(ctx, resp)
	}
	return generateSingleImage(ctx, d, prompt, size, "srvor_local", nil, t2iLora, nil)
}

func executeGridStoryboardGenerate(
	ctx context.Context, d *common.Deps, wsID, userID, taskID, title, storyPrompt, styleBible string,
	gridCount int, ratio, layoutMode string, anchorMode bool,
	userRefs []srvor.FilePart, t2iLora *srvor.LoRAConfig, i2iLora *srvor.LoRAConfig,
	shots []gridStoryboardShotMeta,
) (map[string]any, error) {
	gridProjectID := "gs_" + uuid.NewString()[:10]
	cellSize := resolveCellSizeForGrid(gridCount, ratio)
	cols, rows, recDur, _, _ := gridLayoutSpec(gridCount)
	updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, 5, 0, gridCount, "准备生成宫格分镜序列", "", "", nil)

	cellBytes := make([][]byte, 0, gridCount)
	savedShots := make([]gridStoryboardShotMeta, 0, gridCount)
	var anchorPart *srvor.FilePart

	for i := 0; i < gridCount; i++ {
		shot := shots[i]
		shot.Index = i + 1
		shot.MotionPrompt = sanitizeGridMotionPrompt(shot.MotionPrompt)
		stage := fmt.Sprintf("正在绘制第 %d/%d 格（%s）", i+1, gridCount, truncateRunes(shot.Title, 14))
		updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, 8+(i*80)/gridCount, i+1, gridCount, stage, "", "", map[string]any{
			"grid_count": gridCount,
			"shots":      savedShots,
		})

		raw, err := generateSingleGridCellImage(ctx, d, shot.VisualPrompt, cellSize, userRefs, anchorPart, t2iLora, i2iLora)
		if err != nil {
			return nil, fmt.Errorf("第 %d/%d 格图像生成失败: %w", i+1, gridCount, err)
		}
		if i == 0 && anchorMode {
			anchorPart = &srvor.FilePart{Filename: "shot_01_anchor.png", Data: raw}
		}
		cellMeta := map[string]any{
			"kind": "grid_storyboard_cell", "grid_project_id": gridProjectID, "shot_index": shot.Index,
			"grid_count": gridCount, "visual_prompt": shot.VisualPrompt, "motion_prompt": shot.MotionPrompt,
		}
		cellAsset, sErr := saveAndRegisterAsset(ctx, d, wsID, userID, "image", "grid_storyboard_cell",
			fmt.Sprintf("%s_shot_%02d.png", gridProjectID, shot.Index), "image/png",
			gridProjectID, fmt.Sprintf("shot_%02d", shot.Index), raw, cellMeta)
		if sErr != nil {
			return nil, fmt.Errorf("保存第 %d 格分镜图失败: %w", shot.Index, sErr)
		}
		recordGridMetaEntry(d, wsID, userID, cellAsset, cellMeta)
		shot.AssetID = cellAsset.ID
		shot.URL = cellAsset.SignedURL
		cellBytes = append(cellBytes, raw)
		savedShots = append(savedShots, shot)
	}

	updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, 92, gridCount, gridCount, "正在无损拼接宫格分镜整图", "", "", nil)
	sheetPNG, sheetW, sheetH, err := stitchGridStoryboardPNG(cellBytes, gridCount, ratio, layoutMode)
	if err != nil {
		return nil, fmt.Errorf("宫格分镜整图拼接失败: %w", err)
	}
	sheetMeta := map[string]any{
		"kind":                     "grid_storyboard_sheet",
		"grid_project_id":          gridProjectID,
		"task_id":                  taskID,
		"title":                    title,
		"story_prompt":             storyPrompt,
		"style_bible":              styleBible,
		"grid_count":               gridCount,
		"cols":                     cols,
		"rows":                     rows,
		"aspect_ratio":             ratio,
		"layout_mode":              layoutMode,
		"consistency_anchor":       anchorMode,
		"recommended_duration_sec": recDur,
		"shots":                    savedShots,
	}
	sheetName := fmt.Sprintf("storyboard_%dgrid_%s.png", gridCount, gridProjectID[3:])
	sheetAsset, err := saveAndRegisterAsset(ctx, d, wsID, userID, "image", "grid_storyboard", sheetName, "image/png", gridProjectID, "sheet", sheetPNG, sheetMeta)
	if err != nil {
		return nil, fmt.Errorf("入库宫格分镜整图失败: %w", err)
	}
	sheetAsset.Width, sheetAsset.Height = sheetW, sheetH
	recordGridMetaEntry(d, wsID, userID, sheetAsset, sheetMeta)

	payload := map[string]any{
		"sheet_asset":              sheetAsset,
		"grid_project_id":          gridProjectID,
		"title":                    title,
		"story_prompt":             storyPrompt,
		"style_bible":              styleBible,
		"grid_count":               gridCount,
		"cols":                     cols,
		"rows":                     rows,
		"aspect_ratio":             ratio,
		"layout_mode":              layoutMode,
		"recommended_duration_sec": recDur,
		"shots":                    savedShots,
	}
	updateTaskProgress(ctx, d, wsID, taskID, queue.StatusCompleted, 100, gridCount, gridCount, "宫格分镜整图已生成", "", sheetAsset.ID, payload)
	return payload, nil
}

func handleGridStoryboardGenerate(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		var req gridGenerateRequest
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		if _, _, _, _, ok := gridLayoutSpec(req.GridCount); !ok {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "grid_count 仅支持 6 / 9 / 18 / 25")
			return
		}
		mentionRes := resolvePromptMentionsDetailed(r.Context(), d, claims.WorkspaceID, req.StoryPrompt, nil)
		allRefs := make([]srvor.FilePart, 0, len(req.ReferenceAssetIDs)+len(mentionRes.Images))
		seenIDs := map[string]bool{}
		for _, aid := range req.ReferenceAssetIDs {
			aid = strings.TrimSpace(aid)
			if aid == "" || seenIDs[aid] {
				continue
			}
			seenIDs[aid] = true
			if fp, _, err := loadRefAssetOrCharacter(r.Context(), d, claims.WorkspaceID, aid); err == nil && len(fp.Data) > 0 {
				allRefs = append(allRefs, fp)
			}
		}
		for _, m := range mentionRes.Images {
			if m.FilePart == nil || len(m.FilePart.Data) == 0 || (m.ID != "" && seenIDs[m.ID]) {
				continue
			}
			if m.ID != "" {
				seenIDs[m.ID] = true
			}
			allRefs = append(allRefs, *m.FilePart)
		}
		ratio := fallbackStr(req.AspectRatio, "16:9")
		layoutMode := fallbackStr(req.LayoutMode, "seamless")
		anchorMode := req.ConsistencyAnchor == nil || *req.ConsistencyAnchor

		shots := req.Shots
		title := strings.TrimSpace(req.Title)
		bible := strings.TrimSpace(req.StyleBible)
		if len(shots) != req.GridCount {
			pTitle, pBible, pShots, _ := planGridShotsInternal(r.Context(), d, claims.WorkspaceID, gridPlanRequest{
				Title: title, StoryPrompt: req.StoryPrompt, GridCount: req.GridCount, AspectRatio: ratio, StyleNotes: bible, SeedShots: shots,
			})
			if title == "" {
				title = pTitle
			}
			if bible == "" {
				bible = pBible
			}
			shots = pShots
		}
		if title == "" {
			title = fmt.Sprintf("%d宫格分镜整图", req.GridCount)
		}
		var t2iLora, i2iLora *srvor.LoRAConfig
		if lk := strings.TrimSpace(req.LoRAID); lk != "" {
			t2iLora, _, _ = resolveLoRAConfig(d, lk, "t2i", req.LoRAScale)
			i2iLora, _, _ = resolveLoRAConfig(d, lk, "i2i", req.LoRAScale)
		}
		task, err := createAsyncTask(r.Context(), d, &queue.Task{
			WorkspaceID: claims.WorkspaceID, UserID: claims.UserID,
			Module: "image", SubMode: "grid_storyboard", Engine: "srvor_local",
			PricingKey: "image", PricingQuantity: req.GridCount,
			Title:    fmt.Sprintf("宫格分镜 %d格 · %s", req.GridCount, truncateRunes(title, 28)),
			SegTotal: req.GridCount, Stage: "排队生成宫格分镜整图",
			ParamsSnapshot: map[string]any{
				"title": title, "story_prompt": req.StoryPrompt, "grid_count": req.GridCount,
				"aspect_ratio": ratio, "layout_mode": layoutMode, "consistency_anchor": anchorMode,
			},
		})
		if err != nil {
			common.WriteTaskCreateError(w, err)
			return
		}
		runFn := func(ctx context.Context) (map[string]any, error) {
			return executeGridStoryboardGenerate(ctx, d, claims.WorkspaceID, claims.UserID, task.ID, title, req.StoryPrompt, bible, req.GridCount, ratio, layoutMode, anchorMode, allRefs, t2iLora, i2iLora, shots)
		}
		if req.Sync {
			out, err := runFn(r.Context())
			if err != nil {
				updateTaskProgress(r.Context(), d, claims.WorkspaceID, task.ID, queue.StatusFailed, 0, 0, req.GridCount, "宫格生成失败", err.Error(), "", nil)
				common.Error(w, http.StatusBadGateway, common.CodeUpstream, err.Error())
				return
			}
			out["task_id"] = task.ID
			out["status"] = queue.StatusCompleted
			common.OK(w, out)
			return
		}
		launchTaskRunner(d, claims.WorkspaceID, task.ID, 30*time.Minute, func(ctx context.Context) error {
			_, err := runFn(ctx)
			return err
		})
		common.OK(w, map[string]any{"task_id": task.ID, "status": task.Status, "grid_count": req.GridCount, "title": title, "shots": shots})
	}
}
