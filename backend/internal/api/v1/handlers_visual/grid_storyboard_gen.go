package handlers_visual

import (
	"context"
	"fmt"
	"net/http"
	"os"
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
	Index              int    `json:"index"`
	AssetID            string `json:"asset_id,omitempty"`
	URL                string `json:"url,omitempty"`
	Title              string `json:"title"`
	StoryBeat          string `json:"story_beat,omitempty"`
	ShotSize           string `json:"shot_size"`
	CameraMovement     string `json:"camera_movement"`
	DurationSec        int    `json:"duration_sec"`
	ContinuousWithPrev *bool  `json:"continuous_with_prev,omitempty"`
	HasProtagonist     *bool  `json:"has_protagonist,omitempty"`
	ActiveRefIndices   []int  `json:"active_ref_indices,omitempty"`
	SceneZone          string `json:"scene_zone,omitempty"`
	VisualPrompt       string `json:"visual_prompt"`
	MotionPrompt       string `json:"motion_prompt"`
}

type gridPlanRequest struct {
	Title             string                   `json:"title"`
	StoryPrompt       string                   `json:"story_prompt"`
	GridCount         int                      `json:"grid_count"`
	AspectRatio       string                   `json:"aspect_ratio"`
	StyleNotes        string                   `json:"style_notes"`
	ArtStyle          string                   `json:"art_style,omitempty"`
	ReferenceAssetIDs []string                 `json:"reference_asset_ids,omitempty"`
	SeedShots         []gridStoryboardShotMeta `json:"seed_shots"`
}

type gridGenerateRequest struct {
	Title              string                   `json:"title"`
	StoryPrompt        string                   `json:"story_prompt"`
	StyleBible         string                   `json:"style_bible"`
	ArtStyle           string                   `json:"art_style,omitempty"`
	VisualLock         *gridVisualLock          `json:"visual_lock,omitempty"`
	GridCount          int                      `json:"grid_count"`
	AspectRatio        string                   `json:"aspect_ratio"`
	LayoutMode         string                   `json:"layout_mode"` // seamless | annotated
	ConsistencyAnchor  *bool                    `json:"consistency_anchor"`
	ReferenceAssetIDs  []string                 `json:"reference_asset_ids"`
	PlannedRefAssetIDs []string                 `json:"planned_ref_asset_ids,omitempty"`
	LoRAID             string                   `json:"lora_id"`
	LoRAScale          *float64                 `json:"lora_scale"`
	Shots              []gridStoryboardShotMeta `json:"shots"`
	Sync               bool                     `json:"sync"`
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
	UpdatedAt   time.Time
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

func clampGridShotDuration(d, fallback int) int {
	if d >= 1 && d <= 10 {
		return d
	}
	if fallback >= 1 && fallback <= 10 {
		return fallback
	}
	return 4
}

func sumGridShotDurations(shots []gridStoryboardShotMeta) int {
	total := 0
	for _, s := range shots {
		total += clampGridShotDuration(s.DurationSec, 4)
	}
	return total
}

func normalizeGridShotDurationMap(gridCount int) map[int]int {
	_, _, _, longShots, _ := gridLayoutSpec(gridCount)
	baseDur, longDur := 4, 5
	if gridCount > 9 {
		baseDur, longDur = 3, 4
	}
	m := make(map[int]int, gridCount)
	for i := 1; i <= gridCount; i++ {
		m[i] = baseDur
	}
	for _, ls := range longShots {
		if ls >= 1 && ls <= gridCount {
			m[ls] = longDur
		}
	}
	return m
}

func storyBeatForShotIndex(index, gridCount int) string {
	narrativeBeats := []string{
		"起·环境建置", "起·触发事件", "承·行动展开", "承·空间推进",
		"转·发现线索", "转·视角切换", "高潮·情绪核心", "高潮·动作高点", "合·余韵收尾",
	}
	if gridCount <= 1 || index >= gridCount {
		return narrativeBeats[len(narrativeBeats)-1]
	}
	if index <= 1 {
		return narrativeBeats[0]
	}
	pos := ((index - 1) * (len(narrativeBeats) - 1)) / (gridCount - 1)
	if pos >= len(narrativeBeats) {
		pos = len(narrativeBeats) - 1
	}
	return narrativeBeats[pos]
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
	shotSizes := []string{"大远景", "特写", "近景微距", "全景", "低角特写", "侧面中景", "过肩视角", "近景情绪", "远景收束"}
	camMoves := []string{"缓慢推进", "定机捕捉", "跟拍转场", "低位横摇", "焦点切换", "俯拍跟拍", "后拉揭示", "微微上仰", "缓慢拉远"}
	motionTemplates := []string{
		"Slow steady push-in establishing the opening scene as the protagonist pauses before the story begins.",
		"Intimate close-up tracking an unexpected trigger shifting the character's attention forward.",
		"Smooth forward tracking glide following the character turning and stepping out into new space.",
		"Wide lateral dolly crossing wet pavement reflections as the journey accelerates cleanly.",
		"Sharp macro focus rack revealing a crucial visual clue as ambient light changes tone.",
		"Controlled over-the-shoulder push entering a contrasting threshold with shifting atmosphere.",
		"Expressive medium hold capturing rising emotional tension and decisive gesture.",
		"Dynamic reaction movement as key props or glances exchange at the narrative climax.",
		"Gradual receding pull-back letting the resolved silhouette blend calmly into the closing horizon.",
	}
	styleBible := strings.TrimSpace(styleNotes)
	if styleBible == "" {
		styleBible = "统一主角外貌特征、服装质感、场景陈设与自然电影光影色调，确保跨镜头剧情与视觉连续。"
	}
	shots := make([]gridStoryboardShotMeta, 0, gridCount)
	for i := 1; i <= gridCount; i++ {
		beat := storyBeatForShotIndex(i, gridCount)
		if i-1 < len(seeds) && strings.TrimSpace(seeds[i-1].VisualPrompt) != "" {
			s := seeds[i-1]
			s.Index = i
			s.DurationSec = clampGridShotDuration(s.DurationSec, durMap[i])
			if i == 1 {
				f := false
				s.ContinuousWithPrev = &f
			} else if s.ContinuousWithPrev == nil {
				c := s.ShotSize != "微距" && (s.HasProtagonist == nil || *s.HasProtagonist)
				s.ContinuousWithPrev = &c
			} else {
				v := *s.ContinuousWithPrev
				s.ContinuousWithPrev = &v
			}
			if strings.TrimSpace(s.Title) == "" {
				s.Title = fmt.Sprintf("第 %02d 镜", i)
			}
			if strings.TrimSpace(s.StoryBeat) == "" {
				s.StoryBeat = beat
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
		clauseIdx := ((i - 1) * len(cleanClauses)) / gridCount
		clause := cleanClauses[clauseIdx%len(cleanClauses)]
		sz := shotSizes[(i-1)%len(shotSizes)]
		cm := camMoves[(i-1)%len(camMoves)]
		vis := fmt.Sprintf("【%s·%s·%s】紧承前一拍剧情推进，聚焦此刻新动作与场景变化：%s。", beat, sz, cm, clause)
		mot := motionTemplates[(i-1)%len(motionTemplates)]
		cont := i > 1 && sz != "微距" && sz != "大远景"
		shots = append(shots, gridStoryboardShotMeta{
			Index:              i,
			Title:              fmt.Sprintf("镜%02d · %s", i, truncateRunes(clause, 12)),
			StoryBeat:          beat,
			ShotSize:           sz,
			CameraMovement:     cm,
			DurationSec:        durMap[i],
			ContinuousWithPrev: &cont,
			VisualPrompt:       vis,
			MotionPrompt:       mot,
		})
	}
	return styleBible, shots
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
		title, bible, visualLock, shots, usedFallback, repaired := planGridShotsInternal(r.Context(), d, claims.WorkspaceID, req)
		cols, rows, recDur, _, _ := gridLayoutSpec(req.GridCount)
		if dSum := sumGridShotDurations(shots); dSum > 0 {
			recDur = dSum
		}
		common.OK(w, map[string]any{
			"title":                    title,
			"style_bible":              bible,
			"visual_lock":              visualLock,
			"grid_count":               req.GridCount,
			"cols":                     cols,
			"rows":                     rows,
			"recommended_duration_sec": recDur,
			"used_fallback":            usedFallback,
			"repaired":                 repaired,
			"shots":                    shots,
		})
	}
}

type gridCellGenOptions struct {
	VisualLock          gridVisualLock
	StyleBible          string
	SceneAnchor         *srvor.FilePart
	PropAnchor          *srvor.FilePart
	ActiveRefIndices    []int
	IsPureEnvOrProp     bool
	KeepOriginalOutfit  bool
	MultiCharacter      bool
	RefCharacterSummary string
	RetryFeedback       string
	GridCount           int
}

func resolveGridQwenEditSteps(refCount int, isRetry bool, gridCount int) int {
	if refCount >= 4 || isRetry || gridCount > 9 {
		return 20
	}
	if refCount == 3 {
		return 24
	}
	return 28
}

func generateSingleGridCellImage(
	ctx context.Context, d *common.Deps, prompt, atmosphereTail, size string, seedPtr *int64,
	userRefs []srvor.FilePart, anchorPart *srvor.FilePart,
	t2iLora *srvor.LoRAConfig, i2iLora *srvor.LoRAConfig,
) ([]byte, error) {
	return generateSingleGridCellImageWithOptions(ctx, d, prompt, atmosphereTail, size, seedPtr, userRefs, anchorPart, t2iLora, i2iLora, gridCellGenOptions{})
}

func generateSingleGridCellImageWithOptions(
	ctx context.Context, d *common.Deps, prompt, atmosphereTail, size string, seedPtr *int64,
	userRefs []srvor.FilePart, anchorPart *srvor.FilePart,
	t2iLora *srvor.LoRAConfig, i2iLora *srvor.LoRAConfig, opts gridCellGenOptions,
) ([]byte, error) {
	lockSummary := formatVisualLockForShot(opts.VisualLock, opts.StyleBible, opts.IsPureEnvOrProp)
	if lockSummary == "" {
		lockSummary = strings.TrimSpace(atmosphereTail)
	}
	if opts.IsPureEnvOrProp {
		if opts.PropAnchor != nil && len(opts.PropAnchor.Data) > 0 && shotMentionsCanonicalProp(prompt, opts.VisualLock) {
			pureRefs := []srvor.FilePart{*opts.PropAnchor}
			sceneHint := ""
			if opts.SceneAnchor != nil && len(opts.SceneAnchor.Data) > 0 {
				pureRefs = append(pureRefs, *opts.SceneAnchor)
				sceneHint = "，最后一张输入图2为无人场景材质光影参考"
			}
			activeForProp := resolveShotActiveRefIndices(gridStoryboardShotMeta{VisualPrompt: prompt}, opts.VisualLock, len(opts.VisualLock.Characters), opts.MultiCharacter)
			editPrompt := fmt.Sprintf("【纯道具造型特写重拍：严格 100%% 复刻输入图1全片道具造型参考板中的该道具真实长度、弧度、护手/刀柄/套筒结构，彻底禁止出现任何人物、人脸或全身像%s】%s", sceneHint, strings.TrimSpace(prompt))
			if lockSummary != "" {
				editPrompt += "（视觉约束：" + lockSummary + "）"
			}
			negPrompt := buildGridConsistencyNegativeGuardWithOptions(ctx, d, opts.VisualLock, true, false)
			if wNeg := buildWeaponExclusionNegative(opts.VisualLock, activeForProp); wNeg != "" {
				negPrompt += "，" + wNeg
			}
			effSize := resolveCellSizeForGridEdit(size, len(pureRefs))
			steps := resolveGridQwenEditSteps(len(pureRefs), strings.TrimSpace(opts.RetryFeedback) != "", opts.GridCount)
			resp, err := d.SRVOR.EditQwenImage(ctx, srvor.QwenEditRequest{
				Prompt:            editPrompt,
				Images:            pureRefs,
				Size:              effSize,
				N:                 1,
				Seed:              seedPtr,
				NumInferenceSteps: &steps,
				NegativePrompt:    negPrompt,
				LoRA:              i2iLora,
			})
			if err != nil {
				return nil, err
			}
			return extractFirstImageBytes(ctx, resp)
		}
		t2iPrompt := strings.TrimSpace(prompt)
		if lockSummary != "" && !strings.Contains(t2iPrompt, lockSummary) {
			t2iPrompt = fmt.Sprintf("%s（纯环境空镜或局部道具微距，严禁出现主角或无关人物；%s）", t2iPrompt, lockSummary)
		} else {
			t2iPrompt += "（纯环境空镜或局部道具微距，严禁出现主角或无关人物）"
		}
		return generateSingleImage(ctx, d, t2iPrompt, size, "srvor_local", seedPtr, t2iLora, nil)
	}

	type refSlotMap struct {
		inputIdx int
		origIdx  int
	}
	validUserRefs := make([]srvor.FilePart, 0, len(userRefs))
	for _, r := range userRefs {
		if len(r.Data) > 0 {
			validUserRefs = append(validUserRefs, r)
		}
	}
	hasSceneAvail := opts.SceneAnchor != nil && len(opts.SceneAnchor.Data) > 0
	hasPropAvail := opts.PropAnchor != nil && len(opts.PropAnchor.Data) > 0
	activeIndices := cleanActiveRefIndices(opts.ActiveRefIndices, len(validUserRefs))
	targetOrder := activeIndices
	if len(targetOrder) == 0 || !opts.MultiCharacter {
		targetOrder = make([]int, 0, len(validUserRefs))
		for i := 1; i <= len(validUserRefs); i++ {
			targetOrder = append(targetOrder, i)
		}
	}
	maxUserRefs := 4
	if hasSceneAvail {
		maxUserRefs = 3
	}
	refs := make([]srvor.FilePart, 0, 4)
	slotMap := make([]refSlotMap, 0, maxUserRefs)
	for _, origIdx := range targetOrder {
		if origIdx < 1 || origIdx > len(validUserRefs) || len(slotMap) >= maxUserRefs {
			continue
		}
		refs = append(refs, validUserRefs[origIdx-1])
		slotMap = append(slotMap, refSlotMap{inputIdx: len(refs), origIdx: origIdx})
	}
	userRefCount := len(slotMap)
	hasMasterAnchor := false
	if userRefCount == 0 && anchorPart != nil && len(anchorPart.Data) > 0 && len(refs) < 4 {
		refs = append(refs, *anchorPart)
		hasMasterAnchor = true
	}
	sceneSlot := 0
	if userRefCount > 0 && hasSceneAvail && len(refs) < 4 {
		refs = append(refs, *opts.SceneAnchor)
		sceneSlot = len(refs)
	}
	propSlot := 0
	if hasPropAvail && len(refs) < 4 {
		refs = append(refs, *opts.PropAnchor)
		propSlot = len(refs)
	}
	hasSceneAnchor := sceneSlot > 0

	if len(refs) > 0 {
		if len(activeIndices) > 0 {
			lockSummary = formatVisualLockForActiveRefs(opts.VisualLock, opts.StyleBible, false, activeIndices)
		}
		retryHead := ""
		if fb := strings.TrimSpace(opts.RetryFeedback); fb != "" {
			retryHead = fmt.Sprintf("【纠错重绘最高优先级：%s】", fb)
		}
		actionHead := retryHead + "【全新分镜动态重拍：严格优先按以下本镜全新景别、机位与人物动态动作构图，彻底打破参考图原有站姿/蹲姿，严禁照搬旧姿势或画面多余静态杂物】" + strings.TrimSpace(prompt)
		charSummary := strings.TrimSpace(opts.RefCharacterSummary)
		if charSummary == "" {
			charSummary = buildRefCharacterRoleSummary(opts.VisualLock, nil)
		}
		outfitClause := ""
		if opts.KeepOriginalOutfit {
			outfitClause = "与原本服装款式颜色"
		}
		var anchorTail string
		switch {
		case opts.MultiCharacter && len(slotMap) == 1 && len(opts.VisualLock.Characters) >= 2:
			origIdx := slotMap[0].origIdx
			var bound gridCharacterBinding
			for _, ch := range opts.VisualLock.Characters {
				if ch.RefIndex == origIdx {
					bound = ch
					break
				}
			}
			charLabel := fallbackStr(strings.TrimSpace(bound.Name), fmt.Sprintf("图%d角色", origIdx))
			if strings.TrimSpace(bound.Design) != "" {
				charLabel += "（" + truncateRunes(bound.Design, 48) + "）"
			}
			propClause := "不手持武器道具"
			if isConcreteGridProp(bound.Prop) {
				propClause = fmt.Sprintf("唯一专属道具为「%s」", strings.TrimSpace(bound.Prop))
			}
			anchorTail = fmt.Sprintf("；【单角色独立锁死重拍：输入图1对应本镜唯一出镜角色%s，100%%锁死该人物真实性别、五官脸型、发色发型%s与%s（严禁出现另一角色外形或对方武器）", charLabel, outfitClause, propClause)
			if sceneSlot > 0 {
				anchorTail += fmt.Sprintf("；输入图%d无人空镜参考图锁定连续主场景材质与统一光影", sceneSlot)
			}
			if propSlot > 0 {
				anchorTail += fmt.Sprintf("；输入图%d全片核心道具参考板严格复刻上述专属道具尺寸比例与结构，绝不换造型", propSlot)
			}
			anchorTail += "】"
		case opts.MultiCharacter && len(slotMap) >= 2:
			var bindings []string
			for _, sm := range slotMap {
				var bound gridCharacterBinding
				for _, ch := range opts.VisualLock.Characters {
					if ch.RefIndex == sm.origIdx {
						bound = ch
						break
					}
				}
				lbl := fallbackStr(strings.TrimSpace(bound.Name), fmt.Sprintf("原图%d角色", sm.origIdx))
				bStr := fmt.Sprintf("输入图%d=%s（%s", sm.inputIdx, lbl, truncateRunes(fallbackStr(bound.Design, lbl), 34))
				if isConcreteGridProp(bound.Prop) {
					bStr += "，双手唯一专属道具=" + strings.TrimSpace(bound.Prop)
				}
				bStr += "）"
				bindings = append(bindings, bStr)
			}
			anchorTail = fmt.Sprintf("；【多图多人各自锁死分工：%s。同框画面须左右分立并清晰呈现各自双手所持专属道具，严禁融合成同一人、严禁两人同持相同枪械、严禁武器互换", strings.Join(bindings, "；"))
			if sceneSlot > 0 {
				anchorTail += fmt.Sprintf("；输入图%d无人空镜参考图仅锁定连续主场景材质、唯一电影画风与统一光影", sceneSlot)
			}
			if propSlot > 0 {
				anchorTail += fmt.Sprintf("；输入图%d全片核心道具参考板给出全部道具规范外观，必须100%%复刻每件武器长度与造型细节", propSlot)
			}
			anchorTail += "】"
		case opts.MultiCharacter && hasMasterAnchor:
			anchorTail = "；【多人定妆基准重拍：100%继承定妆照中每一位角色的独立五官发色穿搭与专属武器道具分工（严禁角色融合、同脸同发色或道具互换），仅改变本镜景别、机位与全新动态动作】"
			if charSummary != "" {
				anchorTail += "（角色分工：" + charSummary + "）"
			}
		case opts.MultiCharacter && userRefCount == 1:
			anchorTail = "；【多人互动重拍：图1仅锁定对应角色的真实性别、五官发色；另一名角色按全片视觉锁与专属武器道具独立塑造区分明显的外貌穿搭，两人清晰分离同框对峙/交锋，严禁单人双持或融合成同一人】"
			if charSummary != "" {
				anchorTail += "（角色分工：" + charSummary + "）"
			}
			if sceneSlot > 0 {
				anchorTail += fmt.Sprintf("；输入图%d无人空镜参考图锁定连续主场景材质与统一光影", sceneSlot)
			}
			if propSlot > 0 {
				anchorTail += fmt.Sprintf("；输入图%d道具参考板锁定全片道具外观", propSlot)
			}
		case hasSceneAnchor && opts.KeepOriginalOutfit:
			anchorTail = "；【双图分工锁死：图1仅锁定同一主角的真实性别、五官脸型、发色发型与原本服装款式颜色（严禁换脸或改衣，忽略图1站姿与旧背景）；最后一张无人空镜参考图仅锁定连续主场景材质、唯一电影画风与统一光影色调，两项无缝融合】"
		case hasSceneAnchor:
			anchorTail = "；【双图分工锁死：图1仅锁定同一主角的真实性别、五官脸型与发色发型（严禁变性换脸，忽略图1旧姿态与旧背景）；最后一张无人空镜参考图仅锁定连续主场景材质、唯一电影画风与统一光影色调，服装按本镜与视觉锁统一执行】"
		case hasMasterAnchor:
			anchorTail = "；【定妆基准重拍：100%继承定妆照主角五官发色穿搭、唯一画风与连续主场景，仅彻底改变本镜景别、机位与全新动态动作】"
		case opts.KeepOriginalOutfit:
			anchorTail = "；【主角原服重拍：100%锁死图1同一主角的性别、五官、发色发型与原本服装款式颜色（严禁换脸改衣），彻底忽略图1旧姿态与无关背景，自然融入本镜主场景与全新动态动作】"
		default:
			anchorTail = "；【主角重拍：100%锁死图1同一主角的性别、五官与发色发型（严禁变性换脸），彻底忽略图1旧姿态与无关背景，融入本镜统一主场景与剧情服装】"
		}
		editPrompt := actionHead + anchorTail
		if lockSummary != "" {
			editPrompt += "（视觉约束：" + lockSummary + "）"
		}
		negPrompt := buildGridConsistencyNegativeGuardWithOptions(ctx, d, opts.VisualLock, false, opts.MultiCharacter)
		if wNeg := buildWeaponExclusionNegative(opts.VisualLock, activeIndices); wNeg != "" {
			negPrompt += "，" + wNeg
		}
		negPrompt += "，照搬参考图站姿，照搬参考图原姿态，重复上一镜动作构图，重复起跑蹲姿"
		if !strings.Contains(prompt+" "+opts.VisualLock.KeyProps, "草帽") {
			negPrompt += "，无关散落草帽杂物"
		}
		effSize := resolveCellSizeForGridEdit(size, len(refs))
		steps := resolveGridQwenEditSteps(len(refs), strings.TrimSpace(opts.RetryFeedback) != "", opts.GridCount)
		resp, err := d.SRVOR.EditQwenImage(ctx, srvor.QwenEditRequest{
			Prompt:            editPrompt,
			Images:            refs,
			Size:              effSize,
			N:                 1,
			Seed:              seedPtr,
			NumInferenceSteps: &steps,
			NegativePrompt:    negPrompt,
			LoRA:              i2iLora,
		})
		if err != nil {
			return nil, err
		}
		return extractFirstImageBytes(ctx, resp)
	}

	t2iPrompt := strings.TrimSpace(prompt)
	if lockSummary != "" && !strings.Contains(t2iPrompt, lockSummary) {
		t2iPrompt = fmt.Sprintf("%s（全片视觉硬锁：%s）", t2iPrompt, lockSummary)
	}
	return generateSingleImage(ctx, d, t2iPrompt, size, "srvor_local", seedPtr, t2iLora, nil)
}

func executeGridStoryboardGenerate(
	ctx context.Context, d *common.Deps, wsID, userID, taskID, title, storyPrompt, styleBible string,
	visualLock gridVisualLock, gridCount int, ratio, layoutMode string, anchorMode bool,
	userRefs []srvor.FilePart, refAssetIDs []string, t2iLora *srvor.LoRAConfig, i2iLora *srvor.LoRAConfig,
	shots []gridStoryboardShotMeta,
) (map[string]any, error) {
	return executeGridStoryboardGenerateWithResume(ctx, d, wsID, userID, taskID, title, storyPrompt, styleBible, visualLock, gridCount, ratio, layoutMode, anchorMode, userRefs, refAssetIDs, t2iLora, i2iLora, shots, false)
}

// resolveSceneAnchorIDForResume 从断点载荷校验 scene_anchor_asset_id：仅当标记为纯无人空镜且未与任何已生成人物单格复用同一资产时才允许复用。
func resolveSceneAnchorIDForResume(payload map[string]any, existingShots map[int]gridStoryboardShotMeta) string {
	if len(payload) == 0 {
		return ""
	}
	sceneID, _ := payload["scene_anchor_asset_id"].(string)
	isEmptyFlag, _ := payload["scene_anchor_is_empty"].(bool)
	if strings.TrimSpace(sceneID) == "" || !isEmptyFlag {
		return ""
	}
	for _, ex := range existingShots {
		if ex.AssetID != "" && ex.AssetID == sceneID {
			return ""
		}
	}
	return sceneID
}

func executeGridStoryboardGenerateWithResume(
	ctx context.Context, d *common.Deps, wsID, userID, taskID, title, storyPrompt, styleBible string,
	visualLock gridVisualLock, gridCount int, ratio, layoutMode string, anchorMode bool,
	userRefs []srvor.FilePart, refAssetIDs []string, t2iLora *srvor.LoRAConfig, i2iLora *srvor.LoRAConfig,
	shots []gridStoryboardShotMeta, resume bool,
) (map[string]any, error) {
	gridProjectID := "gs_" + uuid.NewString()[:10]
	existingShots := map[int]gridStoryboardShotMeta{}
	var masterAnchorAssetID, sceneAnchorAssetID, propAnchorAssetID string
	var masterAnchor, sceneAnchor, propAnchor *srvor.FilePart
	sceneAnchorIsEmpty := false
	if resume {
		existingShots = loadExistingGridShots(ctx, d, wsID, taskID)
		if payload := loadTaskResultPayload(ctx, d, wsID, taskID); len(payload) > 0 {
			if gp, _ := payload["grid_project_id"].(string); gp != "" {
				gridProjectID = gp
			}
			masterAnchorAssetID, _ = payload["master_anchor_asset_id"].(string)
			if masterAnchorAssetID != "" {
				if fp, _, err := loadAssetFilePart(ctx, d, wsID, masterAnchorAssetID); err == nil && len(fp.Data) > 0 {
					masterAnchor = &fp
				}
			}
			if sceneAnchorAssetID = resolveSceneAnchorIDForResume(payload, existingShots); sceneAnchorAssetID != "" {
				if fp, _, err := loadAssetFilePart(ctx, d, wsID, sceneAnchorAssetID); err == nil && len(fp.Data) > 0 {
					sceneAnchor = &fp
					sceneAnchorIsEmpty = true
				}
			}
			if pid, _ := payload["prop_anchor_asset_id"].(string); pid != "" {
				if fp, _, err := loadAssetFilePart(ctx, d, wsID, pid); err == nil && len(fp.Data) > 0 {
					propAnchorAssetID = pid
					propAnchor = &fp
				}
			}
		}
	}
	cellSize := resolveCellSizeForGrid(gridCount, ratio)
	cols, rows, recDur, _, _ := gridLayoutSpec(gridCount)
	if dSum := sumGridShotDurations(shots); dSum > 0 {
		recDur = dSum
	}
	updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, 3, 0, gridCount, "准备生成宫格分镜序列", "", "", nil)
	genStart := time.Now()
	var priorDurationMs int64
	if hasDB(d) {
		var taskStartedAt *time.Time
		var activeDurMs int64
		if qErr := d.DB.Pool.QueryRow(ctx, `SELECT started_at, COALESCE(active_duration_ms, 0) FROM generation_tasks WHERE id=$1 AND workspace_id=$2`, taskID, wsID).Scan(&taskStartedAt, &activeDurMs); qErr == nil {
			if taskStartedAt != nil && !taskStartedAt.IsZero() && activeDurMs == 0 {
				// 首次运行（无中断累计数）保留首次 started_at 作为展示开始时间，而本次实际生成由 genStart 计
				_ = taskStartedAt
			}
			priorDurationMs = activeDurMs
		}
	}

	cellBytes := make([][]byte, 0, gridCount)
	savedShots := make([]gridStoryboardShotMeta, 0, gridCount)
	baseSeed := time.Now().UnixNano() % 1000000
	if baseSeed < 0 {
		baseSeed = -baseSeed
	}
	var refIdentities []*gridRefIdentity
	if len(userRefs) >= 2 && len(visualLock.Characters) < 2 {
		if refDataURLs := loadPlanRefImageDataURLs(ctx, d, wsID, refAssetIDs, nil); len(refDataURLs) > 0 {
			refIdentities = inspectRefIdentitiesWithVLM(ctx, d, refDataURLs)
		}
	}
	multiChar := len(visualLock.Characters) >= 2 || isMultiCharacterGridStory(storyPrompt, refIdentities, len(userRefs))
	refCharSummary := buildRefCharacterRoleSummary(visualLock, refIdentities)
	atmosphereTail := truncateRunes(extractAtmosphereStyleOnly(styleBible), 60)

	// 无用户参考图且启用强一致锚定时，先生成唯一主视觉定妆基准图（锁定人物五官发色穿搭 + 连续主场景 + 画风）
	if anchorMode && len(userRefs) == 0 && masterAnchor == nil {
		updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, 5, 0, gridCount, "正在生成全片人物、画风与场景一致性定妆基准图", "", "", map[string]any{
			"grid_count":      gridCount,
			"grid_project_id": gridProjectID,
			"visual_lock":     visualLock,
			"multi_character": multiChar,
		})
		anchorPrompt := buildMasterAnchorPromptWithMode(visualLock, styleBible, storyPrompt, multiChar)
		anchorSeed := baseSeed + 37
		anchorBytes, aErr := generateSingleImage(ctx, d, anchorPrompt, cellSize, "srvor_local", &anchorSeed, t2iLora, nil)
		if aErr != nil {
			return nil, fmt.Errorf("生成一致性定妆基准图失败: %w", aErr)
		}
		anchorMeta := map[string]any{
			"kind":            "grid_storyboard_anchor",
			"grid_project_id": gridProjectID,
			"visual_lock":     visualLock,
			"prompt":          anchorPrompt,
		}
		anchorAsset, sErr := saveAndRegisterAsset(ctx, d, wsID, userID, "image", "grid_storyboard_anchor",
			fmt.Sprintf("%s_master_anchor.png", gridProjectID), "image/png",
			gridProjectID, "master_anchor", anchorBytes, anchorMeta)
		if sErr != nil {
			return nil, fmt.Errorf("保存一致性定妆基准图失败: %w", sErr)
		}
		masterAnchorAssetID = anchorAsset.ID
		masterAnchor = &srvor.FilePart{Filename: "master_anchor.png", Data: anchorBytes}
		updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, 7, 0, gridCount, "已完成定妆基准图，准备绘制分镜宫格", "", anchorAsset.ID, map[string]any{
			"grid_count":             gridCount,
			"grid_project_id":        gridProjectID,
			"master_anchor_asset_id": masterAnchorAssetID,
			"visual_lock":            visualLock,
		})
	}

	// 带用户参考图且启用强一致锚定时，先生成纯无人空镜主场景参考板（仅锁场景/画风/光影，彻底杜绝人物姿态坍缩）
	if anchorMode && len(userRefs) > 0 && sceneAnchor == nil {
		updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, 6, 0, gridCount, "正在生成全片纯空镜主场景环境锚定板", "", "", map[string]any{
			"grid_count":      gridCount,
			"grid_project_id": gridProjectID,
			"visual_lock":     visualLock,
			"shots":           savedShots,
		})
		scenePrompt := buildEmptySceneAnchorPrompt(visualLock, styleBible)
		sceneSeed := baseSeed + 73
		sceneBytes, sErr := generateSingleImage(ctx, d, scenePrompt, cellSize, "srvor_local", &sceneSeed, t2iLora, nil)
		if sErr == nil && len(sceneBytes) > 0 {
			sceneMeta := map[string]any{
				"kind":            "grid_storyboard_anchor",
				"anchor_role":     "empty_scene",
				"grid_project_id": gridProjectID,
				"visual_lock":     visualLock,
				"prompt":          scenePrompt,
			}
			if sa, regErr := saveAndRegisterAsset(ctx, d, wsID, userID, "image", "grid_storyboard_anchor",
				fmt.Sprintf("%s_empty_scene_anchor.png", gridProjectID), "image/png",
				gridProjectID, "empty_scene_anchor", sceneBytes, sceneMeta); regErr == nil {
				sceneAnchorAssetID = sa.ID
				sceneAnchor = &srvor.FilePart{Filename: "empty_scene_anchor.png", Data: sceneBytes}
				sceneAnchorIsEmpty = true
			}
		}
	}

	// 若全片存在核心武器/道具且启用强一致锚定，先生成纯无人物道具造型固定参考板（锁定每件道具长度、护手与结构）
	if anchorMode && hasCanonicalProps(visualLock) && propAnchor == nil {
		updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, 7, 0, gridCount, "正在生成全片道具造型固定参考板", "", "", map[string]any{
			"grid_count":      gridCount,
			"grid_project_id": gridProjectID,
			"visual_lock":     visualLock,
			"shots":           savedShots,
		})
		propPrompt := buildPropSheetAnchorPrompt(visualLock, styleBible)
		propSeed := baseSeed + 109
		propBytes, pErr := generateSingleImage(ctx, d, propPrompt, cellSize, "srvor_local", &propSeed, t2iLora, nil)
		if pErr == nil && len(propBytes) > 0 {
			propMeta := map[string]any{
				"kind":            "grid_storyboard_anchor",
				"anchor_role":     "prop_sheet",
				"grid_project_id": gridProjectID,
				"visual_lock":     visualLock,
				"prompt":          propPrompt,
			}
			if pa, regErr := saveAndRegisterAsset(ctx, d, wsID, userID, "image", "grid_storyboard_anchor",
				fmt.Sprintf("%s_prop_sheet_anchor.png", gridProjectID), "image/png",
				gridProjectID, "prop_sheet_anchor", propBytes, propMeta); regErr == nil {
				propAnchorAssetID = pa.ID
				propAnchor = &srvor.FilePart{Filename: "prop_sheet_anchor.png", Data: propBytes}
			}
		}
	}

	for i := 0; i < gridCount; i++ {
		shot := shots[i]
		shot.Index = i + 1
		shot.MotionPrompt = sanitizeGridMotionPrompt(shot.MotionPrompt)
		isPureEnv := !shotNeedsProtagonistAnchor(shot)
		if resume {
			if prev, ok := existingShots[shot.Index]; ok && prev.AssetID != "" {
				if absPath, _, _, rErr := resolveAssetRecord(ctx, d, wsID, prev.AssetID); rErr == nil {
					if raw, fErr := os.ReadFile(absPath); fErr == nil && len(raw) > 0 {
						shot.AssetID = prev.AssetID
						shot.URL = prev.URL
						cellBytes = append(cellBytes, raw)
						savedShots = append(savedShots, shot)
						updateTaskProgress(ctx, d, wsID, taskID, queue.StatusSegmented, 8+((i+1)*80)/gridCount, i+1, gridCount,
							fmt.Sprintf("已复用第 %d/%d 格断点成图", i+1, gridCount), "", prev.AssetID, map[string]any{
								"grid_count": gridCount, "grid_project_id": gridProjectID, "master_anchor_asset_id": masterAnchorAssetID, "scene_anchor_asset_id": sceneAnchorAssetID, "scene_anchor_is_empty": sceneAnchorIsEmpty, "prop_anchor_asset_id": propAnchorAssetID, "shots": savedShots,
							})
						continue
					}
				}
			}
		}

		stage := fmt.Sprintf("正在绘制第 %d/%d 格（%s）", i+1, gridCount, truncateRunes(shot.Title, 14))
		updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, 8+(i*80)/gridCount, i+1, gridCount, stage, "", "", map[string]any{
			"grid_count":             gridCount,
			"grid_project_id":        gridProjectID,
			"master_anchor_asset_id": masterAnchorAssetID,
			"scene_anchor_asset_id":  sceneAnchorAssetID,
			"scene_anchor_is_empty":  sceneAnchorIsEmpty,
			"prop_anchor_asset_id":   propAnchorAssetID,
			"shots":                  savedShots,
		})

		shotSeed := baseSeed + int64(i)*7919 + 101
		var shotAnchor, shotSceneAnchor, shotPropAnchor *srvor.FilePart
		if anchorMode {
			shotPropAnchor = propAnchor
			if !isPureEnv {
				shotAnchor = masterAnchor
				shotSceneAnchor = sceneAnchor
			} else {
				shotSceneAnchor = sceneAnchor
			}
		}
		activeIndices := resolveShotActiveRefIndices(shot, visualLock, len(userRefs), multiChar)
		if multiChar && len(activeIndices) > 0 {
			shot.ActiveRefIndices = activeIndices
		}
		cellOpts := gridCellGenOptions{
			VisualLock:          visualLock,
			StyleBible:          styleBible,
			SceneAnchor:         shotSceneAnchor,
			PropAnchor:          shotPropAnchor,
			ActiveRefIndices:    activeIndices,
			IsPureEnvOrProp:     isPureEnv,
			KeepOriginalOutfit:  userRequestsKeepOriginalOutfit(storyPrompt),
			MultiCharacter:      multiChar,
			RefCharacterSummary: refCharSummary,
			GridCount:           gridCount,
		}
		basePct := 8 + (i*80)/gridCount
		cellCtx := attachVisualInferQueueHook(ctx, d, wsID, taskID, queue.StatusRunning, basePct, i+1, gridCount, stage)
		raw, err := generateSingleGridCellImageWithOptions(cellCtx, d, shot.VisualPrompt, atmosphereTail, cellSize, &shotSeed, userRefs, shotAnchor, t2iLora, i2iLora, cellOpts)
		if err != nil {
			return nil, fmt.Errorf("第 %d/%d 格图像生成失败: %w", i+1, gridCount, err)
		}
		if multiChar && hasCanonicalProps(visualLock) && !isPureEnv {
			if okProp, issue := verifyGridCellCharacterPropsWithVLM(ctx, d, raw, shot, visualLock, activeIndices); !okProp && issue != "" {
				retryStage := fmt.Sprintf("第 %d/%d 格道具/角色偏差纠错重绘中（%s）", i+1, gridCount, truncateRunes(issue, 16))
				retryPct := min(88, 8+((i*2+1)*40)/max(1, gridCount))
				updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, retryPct, i+1, gridCount, retryStage, "", "", map[string]any{
					"grid_count":             gridCount,
					"grid_project_id":        gridProjectID,
					"master_anchor_asset_id": masterAnchorAssetID,
					"scene_anchor_asset_id":  sceneAnchorAssetID,
					"scene_anchor_is_empty":  sceneAnchorIsEmpty,
					"prop_anchor_asset_id":   propAnchorAssetID,
					"retrying_shot_index":    i + 1,
					"retry_reason":           truncateRunes(issue, 60),
					"shots":                  savedShots,
				})
				retrySeed := shotSeed + 31337
				cellOpts.RetryFeedback = issue
				retryCtx := attachVisualInferQueueHook(ctx, d, wsID, taskID, queue.StatusRunning, retryPct, i+1, gridCount, retryStage)
				if retryRaw, rErr := generateSingleGridCellImageWithOptions(retryCtx, d, shot.VisualPrompt, atmosphereTail, cellSize, &retrySeed, userRefs, shotAnchor, t2iLora, i2iLora, cellOpts); rErr == nil && len(retryRaw) > 0 {
					raw = retryRaw
				}
			}
		}
		cellMeta := map[string]any{
			"kind": "grid_storyboard_cell", "grid_project_id": gridProjectID, "shot_index": shot.Index,
			"story_beat": shot.StoryBeat, "grid_count": gridCount, "visual_prompt": shot.VisualPrompt, "motion_prompt": shot.MotionPrompt,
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
		updateTaskProgress(ctx, d, wsID, taskID, queue.StatusSegmented, 8+((i+1)*80)/gridCount, i+1, gridCount,
			fmt.Sprintf("已完成第 %d/%d 格分镜", i+1, gridCount), "", cellAsset.ID, map[string]any{
				"grid_count": gridCount, "grid_project_id": gridProjectID, "master_anchor_asset_id": masterAnchorAssetID, "scene_anchor_asset_id": sceneAnchorAssetID, "scene_anchor_is_empty": sceneAnchorIsEmpty, "prop_anchor_asset_id": propAnchorAssetID, "shots": savedShots,
			})
	}

	updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, 92, gridCount, gridCount, "正在无损拼接宫格分镜整图", "", "", nil)
	sheetPNG, sheetW, sheetH, err := stitchGridStoryboardPNG(cellBytes, gridCount, ratio, layoutMode)
	if err != nil {
		return nil, fmt.Errorf("宫格分镜整图拼接失败: %w", err)
	}
	genEnd := time.Now()
	genStartedAt := genStart
	if hasDB(d) {
		var dbStarted *time.Time
		var dbActiveDur int64
		if qErr := d.DB.Pool.QueryRow(ctx, `SELECT started_at, COALESCE(active_duration_ms, 0) FROM generation_tasks WHERE id=$1 AND workspace_id=$2`, taskID, wsID).Scan(&dbStarted, &dbActiveDur); qErr == nil {
			if dbStarted != nil && !dbStarted.IsZero() {
				genStartedAt = *dbStarted
			}
			priorDurationMs = dbActiveDur
		}
	}
	genDurMs := priorDurationMs + max(int64(1), genEnd.Sub(genStart).Milliseconds())
	sheetMeta := map[string]any{
		"kind":                     "grid_storyboard_sheet",
		"grid_project_id":          gridProjectID,
		"task_id":                  taskID,
		"title":                    title,
		"story_prompt":             storyPrompt,
		"style_bible":              styleBible,
		"art_style":                visualLock.ArtStyle,
		"visual_lock":              visualLock,
		"multi_character":          multiChar,
		"reference_asset_ids":      refAssetIDs,
		"master_anchor_asset_id":   masterAnchorAssetID,
		"scene_anchor_asset_id":    sceneAnchorAssetID,
		"scene_anchor_is_empty":    sceneAnchorIsEmpty,
		"prop_anchor_asset_id":     propAnchorAssetID,
		"grid_count":               gridCount,
		"cols":                     cols,
		"rows":                     rows,
		"aspect_ratio":             ratio,
		"layout_mode":              layoutMode,
		"consistency_anchor":       anchorMode,
		"recommended_duration_sec": recDur,
		"shots":                    savedShots,
		"generation_started_at":    genStartedAt,
		"generation_finished_at":   genEnd,
		"generation_duration_ms":   genDurMs,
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
		"art_style":                visualLock.ArtStyle,
		"visual_lock":              visualLock,
		"multi_character":          multiChar,
		"reference_asset_ids":      refAssetIDs,
		"master_anchor_asset_id":   masterAnchorAssetID,
		"scene_anchor_asset_id":    sceneAnchorAssetID,
		"scene_anchor_is_empty":    sceneAnchorIsEmpty,
		"prop_anchor_asset_id":     propAnchorAssetID,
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

func sameAssetIDSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	ma := make(map[string]int, len(a))
	for _, x := range a {
		if t := strings.TrimSpace(x); t != "" {
			ma[t]++
		}
	}
	for _, y := range b {
		if t := strings.TrimSpace(y); t != "" {
			if ma[t] == 0 {
				return false
			}
			ma[t]--
		}
	}
	for _, cnt := range ma {
		if cnt != 0 {
			return false
		}
	}
	return true
}

func resolveGridRefsForGenerate(ctx context.Context, d *common.Deps, wsID, storyPrompt string, refAssetIDs []string) ([]srvor.FilePart, []string) {
	mentionRes := resolvePromptMentionsDetailed(ctx, d, wsID, storyPrompt, nil)
	allRefs := make([]srvor.FilePart, 0, len(refAssetIDs)+len(mentionRes.Images))
	resolvedIDs := make([]string, 0, len(refAssetIDs)+len(mentionRes.Images))
	seenIDs := map[string]bool{}
	for _, aid := range refAssetIDs {
		aid = strings.TrimSpace(aid)
		if aid == "" || seenIDs[aid] {
			continue
		}
		seenIDs[aid] = true
		if fp, _, err := loadRefAssetOrCharacter(ctx, d, wsID, aid); err == nil && len(fp.Data) > 0 {
			allRefs = append(allRefs, fp)
			resolvedIDs = append(resolvedIDs, aid)
		}
	}
	for _, m := range mentionRes.Images {
		if m.FilePart == nil || len(m.FilePart.Data) == 0 || (m.ID != "" && seenIDs[m.ID]) {
			continue
		}
		if m.ID != "" {
			seenIDs[m.ID] = true
			resolvedIDs = append(resolvedIDs, m.ID)
		}
		allRefs = append(allRefs, *m.FilePart)
	}
	return allRefs, resolvedIDs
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
		allRefs, resolvedRefIDs := resolveGridRefsForGenerate(r.Context(), d, claims.WorkspaceID, req.StoryPrompt, req.ReferenceAssetIDs)
		ratio := fallbackStr(req.AspectRatio, "16:9")
		layoutMode := fallbackStr(req.LayoutMode, "seamless")
		anchorMode := true
		if len(allRefs) > 0 {
			// 用户已明确选入人物/场景参考图时，强制启用全套双锚点强一致链路防止丢失 scene_anchor
			anchorMode = true
		} else if req.ConsistencyAnchor != nil {
			anchorMode = *req.ConsistencyAnchor
		}

		shots := req.Shots
		title := strings.TrimSpace(req.Title)
		bible := strings.TrimSpace(req.StyleBible)
		var visualLock gridVisualLock
		if req.VisualLock != nil {
			visualLock = *req.VisualLock
		}
		needsPlan := len(shots) != req.GridCount
		if !needsPlan && strings.TrimSpace(req.StoryPrompt) != "" {
			if divOK, _ := validateGridPlanDiversity(shots); !divOK {
				needsPlan = true
			}
		}
		if !needsPlan && len(allRefs) > 0 && strings.TrimSpace(req.StoryPrompt) != "" {
			if len(req.PlannedRefAssetIDs) > 0 && !sameAssetIDSet(req.PlannedRefAssetIDs, resolvedRefIDs) {
				needsPlan = true
				bible = ""
				visualLock = gridVisualLock{}
			} else if refDataURLs := loadPlanRefImageDataURLs(r.Context(), d, claims.WorkspaceID, resolvedRefIDs, nil); len(refDataURLs) > 0 {
				if refIDs := inspectRefIdentitiesWithVLM(r.Context(), d, refDataURLs); len(refIDs) > 0 {
					multiCharPlan := len(visualLock.Characters) >= 2 || isMultiCharacterGridStory(req.StoryPrompt, refIDs, len(resolvedRefIDs))
					if conflict, _ := shotsConflictWithMultiRefIdentities(shots, req.StoryPrompt+" "+bible, visualLock, refIDs, multiCharPlan); conflict {
						needsPlan = true
						bible = ""
						visualLock = gridVisualLock{}
					}
				}
			}
		}
		if needsPlan {
			pTitle, pBible, pLock, pShots, _, _ := planGridShotsInternal(r.Context(), d, claims.WorkspaceID, gridPlanRequest{
				Title: title, StoryPrompt: req.StoryPrompt, GridCount: req.GridCount, AspectRatio: ratio, StyleNotes: bible, ArtStyle: req.ArtStyle, ReferenceAssetIDs: resolvedRefIDs, SeedShots: shots,
			})
			if title == "" {
				title = pTitle
			}
			if bible == "" {
				bible = pBible
			}
			if req.VisualLock == nil || visualLock.ArtStyle == "" {
				visualLock = pLock
			}
			shots = pShots
		}
		visualLock, bible = normalizeVisualLock(visualLock, bible, req.ArtStyle, req.StoryPrompt, bible)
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
				"title": title, "story_prompt": req.StoryPrompt, "style_bible": bible,
				"art_style": visualLock.ArtStyle, "visual_lock": visualLock,
				"grid_count": req.GridCount, "aspect_ratio": ratio, "layout_mode": layoutMode,
				"consistency_anchor": anchorMode, "reference_asset_ids": resolvedRefIDs,
				"lora_id": req.LoRAID, "lora_scale": req.LoRAScale, "shots": shots,
			},
		})
		if err != nil {
			common.WriteTaskCreateError(w, err)
			return
		}
		runFn := func(ctx context.Context) (map[string]any, error) {
			return executeGridStoryboardGenerate(ctx, d, claims.WorkspaceID, claims.UserID, task.ID, title, req.StoryPrompt, bible, visualLock, req.GridCount, ratio, layoutMode, anchorMode, allRefs, resolvedRefIDs, t2iLora, i2iLora, shots)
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
		launchTaskRunner(d, claims.WorkspaceID, task.ID, scaledMultiSegmentTimeout(len(shots), 6*time.Minute, 45*time.Minute, 4*time.Hour), func(ctx context.Context) error {
			_, err := runFn(ctx)
			return err
		})
		common.OK(w, map[string]any{"task_id": task.ID, "status": task.Status, "grid_count": req.GridCount, "title": title, "visual_lock": visualLock, "shots": shots})
	}
}
