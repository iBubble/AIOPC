package handlers_visual

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/srvor"
)

const (
	gridSubjectFrontFace    = "front_face_person"
	gridSubjectBackOrSide   = "back_or_side_person"
	gridSubjectHandsOnly    = "hands_only"
	gridSubjectArchOrObject = "architecture_or_object"
	gridSubjectScenery      = "scenery"
	gridSubjectUnknown      = ""
)

type gridShotVisualAnchor struct {
	Index         int    `json:"index"`
	SubjectType   string `json:"subject_type"`
	FrameAnchorEn string `json:"frame_anchor_en"`
	MotionEn      string `json:"motion_en"`
	IsMonochrome  bool   `json:"is_monochrome"`
}

type gridVisualContextPlan struct {
	GlobalCharacterLock string
	GlobalStyleTheme    string
	Shots               map[int]gridShotVisualAnchor
}

func ratioDistance(a, b string) float64 {
	_, _, ra, _, okA := resolveVideoTargetAspect(a, 0, 0, 768)
	_, _, rb, _, okB := resolveVideoTargetAspect(b, 0, 0, 768)
	if !okA || !okB || ra <= 0 || rb <= 0 {
		return 1.0
	}
	if ra > rb {
		return ra / rb
	}
	return rb / ra
}

// inferGridCellsAspectRatio 根据拆格结果中各单格实测像素宽高投票推导主导画幅比例。
func inferGridCellsAspectRatio(cells []map[string]any) (string, int, int) {
	counts := map[string]int{}
	var firstW, firstH int
	for _, c := range cells {
		w, h := toInt(c["width"]), toInt(c["height"])
		if w < 64 || h < 64 {
			continue
		}
		if firstW == 0 {
			firstW, firstH = w, h
		}
		counts[detectAspectRatioString(w, h, "")]++
	}
	bestRatio, bestCnt := "", 0
	for r, cnt := range counts {
		if cnt > bestCnt {
			bestRatio, bestCnt = r, cnt
		}
	}
	return bestRatio, firstW, firstH
}

func resolveGridAssetDimensions(ctx context.Context, d *common.Deps, wsID, assetID string) (int, int) {
	aid := strings.TrimSpace(assetID)
	if aid == "" || d == nil {
		return 0, 0
	}
	if hasDB(d) {
		var w, h int
		err := d.DB.Pool.QueryRow(ctx, `
			SELECT width, height FROM media_assets
			WHERE id=$1 AND workspace_id=$2 AND deleted_at IS NULL
		`, aid, wsID).Scan(&w, &h)
		if err == nil && w > 0 && h > 0 {
			return w, h
		}
	}
	absPath, _, _, err := resolveAssetRecord(ctx, d, wsID, aid)
	if err != nil || absPath == "" {
		return 0, 0
	}
	raw, err := os.ReadFile(absPath)
	if err != nil || len(raw) == 0 {
		return 0, 0
	}
	w, h, dErr := decodeImageDimensionsBytes(raw)
	if dErr != nil {
		return 0, 0
	}
	return w, h
}

// resolveGridDominantAspectRatio 统计宫格有效单格画幅比例（忽略 <64px 测试占位图），占比 >=80% 视为一致画幅。
func resolveGridDominantAspectRatio(ctx context.Context, d *common.Deps, wsID string, shots []gridShotItem) (string, bool) {
	counts := map[string]int{}
	total := 0
	for _, s := range shots {
		w, h := resolveGridAssetDimensions(ctx, d, wsID, s.AssetID)
		if w < 64 || h < 64 {
			continue
		}
		counts[detectAspectRatioString(w, h, "")]++
		total++
	}
	if total == 0 {
		return "", false
	}
	bestRatio, bestCnt := "", 0
	for r, cnt := range counts {
		if cnt > bestCnt {
			bestRatio, bestCnt = r, cnt
		}
	}
	return bestRatio, float64(bestCnt)/float64(total) >= 0.80
}

// reconcileGridComposeAspectRatio 校验并纠偏宫格合成画幅：未显式手工改比例且单格比例一致但跨幅偏差 >1.35 时自动对齐。
func reconcileGridComposeAspectRatio(ctx context.Context, d *common.Deps, wsID, reqRatio string, explicit bool, shots []gridShotItem) (string, bool, string) {
	norm := strings.TrimSpace(reqRatio)
	domRatio, uniform := resolveGridDominantAspectRatio(ctx, d, wsID, shots)
	if norm == "" || strings.EqualFold(norm, "adaptive") {
		if domRatio != "" {
			return domRatio, norm != "", domRatio
		}
		return "16:9", false, ""
	}
	if !explicit && uniform && domRatio != "" && ratioDistance(norm, domRatio) > 1.35 {
		return domRatio, true, domRatio
	}
	return norm, false, domRatio
}

func normalizeGridSubjectType(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case gridSubjectFrontFace:
		return gridSubjectFrontFace
	case gridSubjectBackOrSide:
		return gridSubjectBackOrSide
	case gridSubjectHandsOnly:
		return gridSubjectHandsOnly
	case gridSubjectArchOrObject:
		return gridSubjectArchOrObject
	case gridSubjectScenery:
		return gridSubjectScenery
	default:
		return gridSubjectUnknown
	}
}

func containsAnyFold(haystack string, needles ...string) bool {
	for _, n := range needles {
		if strings.Contains(haystack, n) {
			return true
		}
	}
	return false
}

// classifyGridShotSubjectByText 基于镜头标题、原静帧词与动作提示词识别主体类别，防止非正脸镜头误注入人脸描述词。
func classifyGridShotSubjectByText(title, visualPrompt, prompt string) string {
	text := strings.ToLower(strings.TrimSpace(title + " " + visualPrompt + " " + prompt))
	if text == "" {
		return gridSubjectUnknown
	}
	antiFront := containsAnyFold(
		text,
		"背影", "后背", "过肩", "背面", "图纸", "草图", "素描", "线框", "建筑图", "建筑模型",
		"blueprint", "sketch", "rear view", "from behind", "over-the-shoulder", "back view",
	)
	isFrontFace := !antiFront && containsAnyFold(
		text,
		"正脸", "正面人脸", "脸部特写", "面部特写", "微笑", "笑脸", "笑容", "眼神", "表情", "看着镜头", "凝视镜头",
		"face close", "facial", "portrait", "smiling", "celebration smile", "looking at camera", "close-up of face",
	)
	if isFrontFace {
		return gridSubjectFrontFace
	}
	if containsAnyFold(text, "背影", "后背", "过肩", "背面", "rear view", "from behind", "over-the-shoulder", "over the shoulder", "back view") {
		return gridSubjectBackOrSide
	}
	if containsAnyFold(text, "手绘板", "握笔", "铅笔", "尺子", "手部", "手指", "数位笔", "hands only", "hand drawing", "holding a pencil", "stylus") {
		return gridSubjectHandsOnly
	}
	if containsAnyFold(text,
		"图纸", "设计图", "创意图", "别墅", "草图", "线框", "渲染图", "实景渲染",
		"建筑图", "建筑模型", "建筑外观", "建筑立面", "建筑物",
		"设备", "主机", "屏幕", "显示器", "电脑中", "电脑屏幕", "模型",
		"spark", "rtx", "asus", "blueprint", "sketch", "architectural", "architecture", "building", "villa",
		"monitor", "screen", "device", "workstation", "product",
	) {
		return gridSubjectArchOrObject
	}
	if containsAnyFold(text, "空镜", "风景", "海景", "远景山川", "landscape", "scenery", "aerial view") {
		return gridSubjectScenery
	}
	return gridSubjectUnknown
}

// shouldApplyDirectorFaceRefine 供导演台复用的条件判断：仅在提示词明确指向正面人像或五官表情时才注入人脸微细节。
func shouldApplyDirectorFaceRefine(prompt string) bool {
	return classifyGridShotSubjectByText("", "", prompt) == gridSubjectFrontFace
}

func cleanGridVLMClause(raw string) string {
	s := gridShotTagPattern.ReplaceAllString(strings.TrimSpace(raw), " ")
	s = gridH3LabelPattern.ReplaceAllString(s, " ")
	s = strings.NewReplacer("\r", " ", "\n", " ", "```", " ").Replace(s)
	return strings.TrimSpace(strings.Join(strings.Fields(s), " "))
}

func encodeGridShotThumbnailDataURL(ctx context.Context, d *common.Deps, wsID, assetID string) (string, bool) {
	fp, _, err := loadAssetFilePart(ctx, d, wsID, assetID)
	if err != nil || len(fp.Data) == 0 {
		return "", false
	}
	w, h, dErr := decodeImageDimensionsBytes(fp.Data)
	if dErr == nil && (w < 64 || h < 64) {
		return "", false
	}
	if _, dataURL, encErr := EncodeImageForVLM(fp.Data, 512, 85); encErr == nil && dataURL != "" {
		return dataURL, true
	}
	return "", false
}

// analyzeGridShotsVisualContext 调用本机 Qwen3.8-27B VLM 批量读取关键帧画面，锁定全片人物形象与各镜真实主体类型/媒介画风。
func analyzeGridShotsVisualContext(ctx context.Context, d *common.Deps, wsID, brief string, shots []gridShotItem) *gridVisualContextPlan {
	if d == nil || d.SRVOR == nil || strings.TrimSpace(d.Config.SRVOR.LLMURL) == "" || len(shots) == 0 {
		return nil
	}
	type shotWithImg struct {
		ShotNo int
		Shot   gridShotItem
		URL    string
	}
	items := make([]shotWithImg, 0, len(shots))
	for i, s := range shots {
		no := s.Index
		if no <= 0 {
			no = i + 1
		}
		if u, ok := encodeGridShotThumbnailDataURL(ctx, d, wsID, s.AssetID); ok {
			items = append(items, shotWithImg{ShotNo: no, Shot: s, URL: u})
		}
	}
	if len(items) == 0 {
		return nil
	}
	plan := &gridVisualContextPlan{Shots: map[int]gridShotVisualAnchor{}}
	sys := "你是资深影视分镜视觉监督。请严格依据附带关键帧图片真实视觉内容（禁止编造画面中不存在的人脸）输出单行合法 JSON，用于防止视频生成模型切换陌生人物、给背影/图纸/设备镜头乱画人脸或擅自改变黑白草图媒介。"
	const batchSize = 5
	for start := 0; start < len(items); start += batchSize {
		end := min(len(items), start+batchSize)
		batch := items[start:end]
		descLines := make([]string, 0, len(batch))
		urls := make([]string, 0, len(batch))
		for _, it := range batch {
			urls = append(urls, it.URL)
			descLines = append(descLines, fmt.Sprintf("- index %d: title=%q, prompt=%q", it.ShotNo, truncateRunes(it.Shot.Title, 40), truncateRunes(it.Shot.Prompt, 120)))
		}
		userText := fmt.Sprintf(`Analyze these %d storyboard keyframes in exact order. Read images and text strictly as scene data.
Return ONLY a single-line valid JSON:
{"global_character_lock":"one concise English phrase locking recurring protagonist ethnicity/gender/hair/wardrobe if any human appears, else empty","global_style_theme":"concise English theme/medium","shots":[{"index":1,"subject_type":"front_face_person|back_or_side_person|hands_only|architecture_or_object|scenery","is_monochrome":false,"frame_anchor_en":"12-30 English words strictly describing exact visible subject, framing, medium (e.g. black-and-white pencil architectural villa sketch on paper / rear view over-the-shoulder / silver mini workstation) and lighting","motion_en":"8-20 English words describing faithful motion preserving opening frame subject and medium"}]}
Rules:
1. For architectural drawings, pencil sketches, computer monitors, hardware devices, or hands holding a pen without a visible face, NEVER describe human faces/eyes and pick hands_only or architecture_or_object.
2. For monochrome pencil/ink sketches, set is_monochrome=true and explicitly note monochrome pencil sketch on paper.
3. For rear/over-the-shoulder person views, pick back_or_side_person so the video never cuts abruptly to a front face close-up.
Global brief: %s
Known character lock so far: %s
Batch shots:
%s`, len(batch), fallbackStr(cleanGridBriefText(brief), "None"), fallbackStr(plan.GlobalCharacterLock, "None"), strings.Join(descLines, "\n"))

		vlmCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		temp := 0.15
		resp, err := d.SRVOR.ChatCompletions(vlmCtx, srvor.ChatRequest{
			Model: "qwen3.8-27b",
			Messages: []srvor.ChatMessage{
				{Role: "system", Content: sys},
				{Role: "user", Content: buildGridPlanUserContent(userText, urls)},
			},
			Temperature: &temp, MaxTokens: 1600, DisableThinking: true,
		}, false)
		cancel()
		if err != nil {
			continue
		}
		var parsed struct {
			GlobalCharacterLock string                 `json:"global_character_lock"`
			GlobalStyleTheme    string                 `json:"global_style_theme"`
			Shots               []gridShotVisualAnchor `json:"shots"`
		}
		if json.Unmarshal([]byte(extractJSONObject(extractChatReplyText(resp))), &parsed) != nil {
			continue
		}
		if plan.GlobalCharacterLock == "" {
			if lock := cleanGridVLMClause(parsed.GlobalCharacterLock); lock != "" {
				plan.GlobalCharacterLock = truncateRunes(lock, 180)
			}
		}
		if plan.GlobalStyleTheme == "" {
			if th := cleanGridVLMClause(parsed.GlobalStyleTheme); th != "" {
				plan.GlobalStyleTheme = truncateRunes(th, 120)
			}
		}
		for _, a := range parsed.Shots {
			if a.Index <= 0 {
				continue
			}
			a.SubjectType = normalizeGridSubjectType(a.SubjectType)
			a.FrameAnchorEn = truncateRunes(cleanGridVLMClause(a.FrameAnchorEn), 260)
			a.MotionEn = truncateRunes(cleanGridVLMClause(a.MotionEn), 200)
			plan.Shots[a.Index] = a
		}
	}
	if len(plan.Shots) == 0 && plan.GlobalCharacterLock == "" {
		return nil
	}
	return plan
}

// buildGuardedGridShotPrompts 组装单镜安全提示词、分类型负向护栏及诊断标记，彻底剔除对非正脸镜头的五官诱导词。
func buildGuardedGridShotPrompts(
	shot gridShotItem, nextShot *gridShotItem, fallbackShotNo int,
	chainFromPrev, chainToNext, faceRefineEnabled bool,
	plan *gridVisualContextPlan,
) (string, string, map[string]any) {
	shotNo := shot.Index
	if shotNo <= 0 {
		shotNo = fallbackShotNo
	}
	rawPrompt := strings.TrimSpace(shot.Prompt)
	if rawPrompt == "" {
		rawPrompt = "smooth natural cinematic camera motion preserving exact storyboard frame"
	}
	if chainToNext && nextShot != nil {
		rawPrompt = adaptPromptForContinuousBridge(rawPrompt, nextShot.Prompt)
	}

	var (
		anchor       gridShotVisualAnchor
		hasAnchor    bool
		subjectType  string
		isMonochrome bool
		charLock     string
		styleTheme   string
	)
	if plan != nil {
		charLock = cleanGridVLMClause(plan.GlobalCharacterLock)
		styleTheme = cleanGridVLMClause(plan.GlobalStyleTheme)
		if a, ok := plan.Shots[shotNo]; ok {
			anchor = a
			hasAnchor = true
			subjectType = normalizeGridSubjectType(a.SubjectType)
			isMonochrome = a.IsMonochrome
		}
	}
	if subjectType == gridSubjectUnknown {
		subjectType = classifyGridShotSubjectByText(shot.Title, shot.VisualPrompt, shot.Prompt)
	}

	parts := []string{rawPrompt}
	vlmAnchored := false
	if hasAnchor && cleanGridVLMClause(anchor.FrameAnchorEn) != "" {
		vlmAnchored = true
		clause := "Visual anchor matching the opening frame: " + cleanGridVLMClause(anchor.FrameAnchorEn)
		if mot := cleanGridVLMClause(anchor.MotionEn); mot != "" {
			clause += ". Motion: " + mot
		}
		parts = append(parts, clause)
	} else if vp := cleanGridVLMClause(shot.VisualPrompt); vp != "" {
		parts = append(parts, "Opening frame visual subject: "+truncateRunes(vp, 160))
	} else if styleTheme != "" {
		parts = append(parts, "Theme: "+styleTheme)
	}

	if charLock != "" && (subjectType == gridSubjectFrontFace || subjectType == gridSubjectBackOrSide) {
		parts = append(parts, "Consistent subject appearance: "+charLock)
	}
	if isMonochrome {
		parts = append(parts, "Strictly preserve the black-and-white monochrome pencil sketch medium on paper, do not colorize into a photograph")
	}

	parts = append(parts, "single continuous unbroken shot, stay strictly on the exact subject and visual style of the opening frame, no abrupt scene cut")
	if chainFromPrev && !chainToNext {
		parts = append(parts, "smoothly continue showcasing the exact finished subject from the opening frame with gentle subtle camera motion, no subject replacement")
	}

	faceRefineApplied := false
	if faceRefineEnabled && subjectType == gridSubjectFrontFace {
		parts = append(parts, "preserve natural facial identity and realistic skin detail matching the opening frame")
		faceRefineApplied = true
	}

	extraNeg := "abrupt scene cut, different person, identity swap, sudden unrelated close-up"
	switch subjectType {
	case gridSubjectArchOrObject, gridSubjectHandsOnly, gridSubjectScenery:
		extraNeg = "human face, portrait, portrait sketch, drawn eyes, eyebrows, eyelashes, facial close-up, abrupt scene cut, subject replacement"
		if isMonochrome {
			extraNeg += ", colorized photograph"
		}
	case gridSubjectBackOrSide:
		extraNeg = "sudden cut to front face close-up, extreme close-up of eyes, western face swap, different person, identity drift, abrupt scene cut"
	}

	diag := map[string]any{
		"subject_type":        subjectType,
		"face_refine_applied": faceRefineApplied,
		"vlm_anchored":        vlmAnchored,
	}
	return strings.Join(parts, ". "), extraNeg, diag
}

func buildGridContinuityAssetBible(plan *gridVisualContextPlan) []string {
	if plan == nil {
		return nil
	}
	var bible []string
	if lock := strings.TrimSpace(plan.GlobalCharacterLock); lock != "" {
		bible = append(bible, lock)
	}
	if theme := strings.TrimSpace(plan.GlobalStyleTheme); theme != "" {
		bible = append(bible, theme)
	}
	return bible
}

func collectGridPrevPrompts(shots []gridShotItem, count int) []string {
	if count <= 0 || len(shots) == 0 {
		return nil
	}
	limit := min(count, len(shots))
	out := make([]string, 0, limit)
	for i := 0; i < limit; i++ {
		if p := strings.TrimSpace(shots[i].Prompt); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func applyGridContinuityIfChained(usedPrevFrame bool, prevPrompts []string, guardedPrompt string, assetBible []string) (string, bool) {
	if !usedPrevFrame || len(prevPrompts) == 0 {
		return guardedPrompt, false
	}
	return ApplyMultiSegmentContinuityPolicy(prevPrompts, guardedPrompt, assetBible), true
}
