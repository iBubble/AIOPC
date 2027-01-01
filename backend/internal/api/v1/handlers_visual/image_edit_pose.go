package handlers_visual

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/srvor"
)

const defaultPoseSafeNegativePrompt = "多余肢体，三条腿，多手多脚，肢体错位融合，关节扭曲畸形，白色人偶，关节木偶，黑白线稿，素描线条，铅笔素描，简笔画，无脸人偶，网格辅助线，纯白画纸背景，黑白线稿稿纸，白色背景残影，画中画，双人分身，道具凭空生成，解剖结构错误"

type imageEditRefMeta struct {
	SlotIndex   int
	RefID       string
	Role        string // subject | pose | outfit | portrait
	IsMannequin bool
	CharID      string
	Name        string
	Angle       string
	Category    string
	AnatomyDesc string
	GalleryID   string
}

var poseVLMAnatomyCache = struct {
	sync.RWMutex
	items map[string]string
}{items: map[string]string{}}

func resetPoseVLMAnatomyCacheForTest() {
	poseVLMAnatomyCache.Lock()
	poseVLMAnatomyCache.items = map[string]string{}
	poseVLMAnatomyCache.Unlock()
}

func normalizeEditRefKind(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "pose", "poses":
		return "pose"
	case "outfit", "outfits", "costume", "costumes":
		return "outfit"
	case "portrait", "portraits", "face", "faces":
		return "portrait"
	default:
		return "subject"
	}
}

func extractUsableAnatomyDesc(name, promptZH string, meta map[string]any) string {
	if meta != nil {
		if v, _ := meta["vlm_anatomy_desc"].(string); strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	p := strings.TrimSpace(promptZH)
	if p != "" && p != strings.TrimSpace(name) && utf8.RuneCountInString(p) >= 24 {
		return p
	}
	return ""
}

func inspectEditRefMeta(ctx context.Context, d *common.Deps, wsID, refID string) imageEditRefMeta {
	id := strings.TrimSpace(refID)
	out := imageEditRefMeta{RefID: id, Role: "subject"}
	if id == "" {
		return out
	}

	// 1. 优先从 character_catalog 识别（支持 charID / code / meta->>'asset_id'）
	var chID, kind, name, cat, angle, srcType, promptZH string
	var metaMap map[string]any
	foundChar := false
	if hasDB(d) {
		var metaRaw []byte
		if d.DB.Pool.QueryRow(ctx, `
			SELECT id, kind, name, COALESCE(category,''), COALESCE(view_angle,''),
			       COALESCE(source_type,'local'), COALESCE(prompt_zh,''), COALESCE(meta,'{}'::jsonb)
			FROM character_catalog
			WHERE (id=$1 OR code=$1 OR meta->>'asset_id'=$1) AND (workspace_id IS NULL OR workspace_id=$2)
			ORDER BY created_at DESC
			LIMIT 1
		`, id, wsID).Scan(&chID, &kind, &name, &cat, &angle, &srcType, &promptZH, &metaRaw) == nil {
			_ = json.Unmarshal(metaRaw, &metaMap)
			foundChar = true
		}
	} else {
		memPrivateChars.RLock()
		if it, ok := memPrivateChars.items[id]; ok && (it.WorkspaceID == "" || it.WorkspaceID == wsID) {
			chID, kind, name, cat, angle, srcType, promptZH, metaMap = it.ID, it.Kind, it.Name, it.Category, it.ViewAngle, it.SourceType, it.PromptZH, it.Meta
			foundChar = true
		} else {
			for _, it := range memPrivateChars.items {
				if it.WorkspaceID != "" && it.WorkspaceID != wsID {
					continue
				}
				if aid, _ := it.Meta["asset_id"].(string); aid == id || strings.EqualFold(it.Code, id) {
					chID, kind, name, cat, angle, srcType, promptZH, metaMap = it.ID, it.Kind, it.Name, it.Category, it.ViewAngle, it.SourceType, it.PromptZH, it.Meta
					foundChar = true
					break
				}
			}
		}
		memPrivateChars.RUnlock()
	}
	if foundChar {
		out.CharID, out.Role, out.Name, out.Category, out.Angle = chID, normalizeEditRefKind(kind), name, cat, angle
		if metaMap != nil {
			out.GalleryID, _ = metaMap["gallery_id"].(string)
			if out.Angle == "" {
				out.Angle, _ = metaMap["angle"].(string)
			}
		}
		out.AnatomyDesc = extractUsableAnatomyDesc(name, promptZH, metaMap)
		out.IsMannequin = out.Role == "pose" && (srcType == "reference_gallery" || strings.HasPrefix(out.GalleryID, "pose:") || strings.Contains(out.Name, "・"))
		return out
	}

	// 2. 回退从 media_assets 识别 character_ref 类型
	if hasDB(d) {
		var srcTag, catSlot, fname string
		var assetMetaRaw []byte
		if d.DB.Pool.QueryRow(ctx, `
			SELECT COALESCE(source_tag,''), COALESCE(category_slot,''), COALESCE(filename,''), COALESCE(meta,'{}'::jsonb)
			FROM media_assets
			WHERE id=$1 AND workspace_id=$2 AND deleted_at IS NULL
			LIMIT 1
		`, id, wsID).Scan(&srcTag, &catSlot, &fname, &assetMetaRaw) == nil {
			if role := normalizeEditRefKind(catSlot); srcTag == "character_ref" && role != "subject" {
				var am map[string]any
				_ = json.Unmarshal(assetMetaRaw, &am)
				out.Role, out.Name = role, fname
				if am != nil {
					out.GalleryID, _ = am["gallery_id"].(string)
					out.Angle, _ = am["angle"].(string)
				}
				out.IsMannequin = role == "pose" && (strings.HasPrefix(out.GalleryID, "pose:") || strings.Contains(fname, "・"))
				return out
			}
		}
	}

	// 3. 回退匹配本地种子角色库（如 pose_042 / POSE-042）
	for _, item := range loadSeedCharacterItems(d) {
		if strings.EqualFold(item.ID, id) || strings.EqualFold(item.Code, id) {
			out.CharID = item.ID
			out.Role = normalizeEditRefKind(item.Kind)
			out.Name = item.Name
			out.Category = item.Category
			out.Angle = item.ViewAngle
			out.AnatomyDesc = extractUsableAnatomyDesc(item.Name, item.PromptZH, item.Meta)
			return out
		}
	}

	// 4. 回退直接识别 4,070 索引 ID（如 pose:full_single_P051）
	if idx, err := loadReferenceGalleryIndex(d); err == nil && idx != nil {
		if lk, ok := idx.byID[id]; ok {
			switch lk.itemType {
			case "pose":
				out.Role, out.IsMannequin = "pose", true
				if lk.pose != nil {
					out.GalleryID, out.Name, out.Category, out.Angle = lk.pose.ID, lk.pose.Name, lk.pose.Category, lk.pose.DefaultAngle
				}
			case "costume":
				out.Role = "outfit"
				if lk.costume != nil {
					out.GalleryID, out.Name, out.Category = lk.costume.ID, lk.costume.Name, lk.costume.CategoryLabel
				}
			case "face":
				out.Role = "portrait"
				if lk.face != nil {
					out.GalleryID, out.Name, out.Category = lk.face.ID, lk.face.Name, lk.face.SectionLabel
				}
			}
		}
	}
	return out
}

func cleanPoseVLMAnatomyText(raw string) string {
	s := strings.TrimSpace(thinkTagPattern.ReplaceAllString(raw, ""))
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	for _, bad := range []string{"白模", "关节人偶", "木偶人", "木偶", "线稿", "素描", "手绘"} {
		s = strings.ReplaceAll(s, bad, "人物")
	}
	return strings.Join(strings.Fields(s), " ")
}

func persistPoseAnatomyCache(ctx context.Context, d *common.Deps, cacheKey, charID, desc string) {
	if cacheKey != "" {
		poseVLMAnatomyCache.Lock()
		poseVLMAnatomyCache.items[cacheKey] = desc
		poseVLMAnatomyCache.Unlock()
	}
	if charID == "" {
		return
	}
	if hasDB(d) {
		_, _ = d.DB.Pool.Exec(ctx, `
			UPDATE character_catalog
			SET prompt_zh=$1,
			    meta=COALESCE(meta,'{}'::jsonb)||jsonb_build_object('vlm_anatomy_desc',$1::text)
			WHERE id=$2
		`, desc, charID)
		return
	}
	memPrivateChars.Lock()
	if it, ok := memPrivateChars.items[charID]; ok {
		it.PromptZH = desc
		if it.Meta == nil {
			it.Meta = map[string]any{}
		}
		it.Meta["vlm_anatomy_desc"] = desc
		memPrivateChars.items[charID] = it
	}
	memPrivateChars.Unlock()
}

func enrichPoseMetasWithVLM(ctx context.Context, d *common.Deps, wsID string, metas []imageEditRefMeta, parts []srvor.FilePart) {
	for i := range metas {
		m := &metas[i]
		if m.Role != "pose" || strings.TrimSpace(m.AnatomyDesc) != "" || i >= len(parts) || len(parts[i].Data) == 0 {
			continue
		}
		cacheKey := strings.TrimSpace(m.GalleryID + ":" + m.Angle)
		if m.GalleryID == "" {
			cacheKey = m.RefID
		}
		if cacheKey != "" {
			poseVLMAnatomyCache.RLock()
			cached := poseVLMAnatomyCache.items[cacheKey]
			poseVLMAnatomyCache.RUnlock()
			if cached != "" {
				m.AnatomyDesc = cached
				continue
			}
		}
		if hasDB(d) && m.GalleryID != "" {
			var dbDesc string
			if d.DB.Pool.QueryRow(ctx, `
				SELECT COALESCE(meta->>'vlm_anatomy_desc','')
				FROM character_catalog
				WHERE meta->>'gallery_id'=$1 AND COALESCE(meta->>'angle','')=$2
				  AND COALESCE(meta->>'vlm_anatomy_desc','')<>''
				LIMIT 1
			`, m.GalleryID, m.Angle).Scan(&dbDesc) == nil && strings.TrimSpace(dbDesc) != "" {
				m.AnatomyDesc = strings.TrimSpace(dbDesc)
				persistPoseAnatomyCache(ctx, d, cacheKey, m.CharID, m.AnatomyDesc)
				continue
			}
		}
		if d == nil || d.SRVOR == nil {
			continue
		}
		mime := detectGalleryRasterMIME(parts[i].Data)
		if mime == "" {
			mime = "image/png"
		}
		dataURL := "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(parts[i].Data)
		sys := "你是严谨的人体运动与三维摄影姿态分析师。请客观精准描述参考图中人物的三维空间动作与解剖位置关系，用于指导真人照片摆拍，严格要求：" +
			"1) 仅输出一段60到140字的紧凑中文描述，不要使用JSON、Markdown、分点编号或换行；" +
			"2) 必须说明机位视角（平视/仰视/俯视/侧面）、身体支撑面（站立/坐/跪/俯卧/仰卧）、头部与躯干朝向、双臂与双手支撑或摆位、双腿与脚掌屈伸及前后景深遮挡关系；" +
			"3) 严禁出现“白模”“线稿”“人偶”“素描”“木偶”“图1”“图2”等绘画介质词，直接以真实人体动作视角描述。"
		temp := 0.1
		vlmCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
		resp, err := d.SRVOR.ChatCompletions(vlmCtx, srvor.ChatRequest{
			Messages: []srvor.ChatMessage{
				{Role: "system", Content: sys},
				{Role: "user", Content: buildGridPlanUserContent("请客观描述图中人物动作的三维空间姿态、四肢位置与前后遮挡关系。", []string{dataURL})},
			},
			Temperature:     &temp,
			MaxTokens:       320,
			DisableThinking: true,
		}, false)
		cancel()
		if err != nil {
			continue
		}
		if desc := cleanPoseVLMAnatomyText(extractChatReplyText(resp)); desc != "" {
			m.AnatomyDesc = desc
			persistPoseAnatomyCache(ctx, d, cacheKey, m.CharID, desc)
		}
	}
}

func hasAnyPoseRef(metas []imageEditRefMeta) bool {
	for _, m := range metas {
		if m.Role == "pose" {
			return true
		}
	}
	return false
}

func hasSubjectRef(metas []imageEditRefMeta) bool {
	for _, m := range metas {
		if m.Role == "subject" || m.Role == "portrait" {
			return true
		}
	}
	return false
}

func hasMannequinRef(metas []imageEditRefMeta) bool {
	for _, m := range metas {
		if m.Role == "pose" && m.IsMannequin {
			return true
		}
	}
	return false
}

func hasPoseAndSubject(metas []imageEditRefMeta) bool {
	return hasAnyPoseRef(metas) && hasSubjectRef(metas)
}

func isStylizedArtPrompt(text string) bool {
	low := strings.ToLower(strings.TrimSpace(text))
	if low == "" {
		return false
	}
	for _, kw := range []string{"动漫", "二次元", "漫画", "插画", "水彩", "油画", "像素", "3d卡通", "3d渲染", "赛博朋克插画", "赛璐璐", "国漫", "日漫", "anime", "illustration", "cartoon"} {
		if strings.Contains(low, kw) {
			return true
		}
	}
	return false
}

func extractTextSubjectFromPosePrompt(rawPrompt, cleanPrompt string, metas []imageEditRefMeta) string {
	src := strings.TrimSpace(rawPrompt)
	if src == "" {
		src = strings.TrimSpace(cleanPrompt)
	}
	cleaned := structuredMentionExtPattern.ReplaceAllString(src, " ")
	for _, m := range metas {
		if name := strings.TrimSpace(m.Name); name != "" {
			cleaned = strings.ReplaceAll(cleaned, "["+name+"]", " ")
			cleaned = strings.ReplaceAll(cleaned, name, " ")
		}
	}
	cleaned = strings.Join(strings.Fields(cleaned), " ")
	for _, noise := range []string{"做出", "摆出", "这个姿势", "的姿势", "姿势", "动作"} {
		cleaned = strings.ReplaceAll(cleaned, noise, " ")
	}
	cleaned = strings.Trim(strings.Join(strings.Fields(cleaned), " "), "，。、,.;；:：!！")
	if cleaned == "" {
		return "真实人物"
	}
	return cleaned
}

func formatSlotRoleRef(m imageEditRefMeta) string {
	switch m.Role {
	case "pose":
		return fmt.Sprintf("图%d的姿势", m.SlotIndex)
	case "outfit":
		return fmt.Sprintf("图%d的服饰", m.SlotIndex)
	default:
		return fmt.Sprintf("图%d中的人物", m.SlotIndex)
	}
}

func sanitizePoseUserPrompt(rawPrompt, cleanPrompt string, metas []imageEditRefMeta) string {
	src := strings.TrimSpace(rawPrompt)
	if src == "" {
		src = strings.TrimSpace(cleanPrompt)
	}
	if src == "" {
		return ""
	}
	byID := make(map[string]imageEditRefMeta, len(metas)*3)
	for _, m := range metas {
		for _, k := range []string{m.RefID, m.CharID, m.GalleryID} {
			if k = strings.TrimSpace(k); k != "" {
				if _, ok := byID[k]; !ok {
					byID[k] = m
				}
			}
		}
	}
	matches := structuredMentionExtPattern.FindAllStringSubmatchIndex(src, -1)
	if len(matches) == 0 {
		return strings.Join(strings.Fields(src), " ")
	}
	var b strings.Builder
	cursor := 0
	for _, idx := range matches {
		b.WriteString(src[cursor:idx[0]])
		id := strings.TrimSpace(src[idx[4]:idx[5]])
		label := strings.TrimSpace(src[idx[6]:idx[7]])
		if m, ok := byID[id]; ok {
			b.WriteString(formatSlotRoleRef(m))
		} else {
			for _, ext := range []string{".png", ".jpg", ".jpeg", ".webp"} {
				label = strings.TrimSuffix(label, ext)
			}
			b.WriteString(label)
		}
		cursor = idx[1]
	}
	b.WriteString(src[cursor:])
	return strings.Join(strings.Fields(b.String()), " ")
}

func mergePoseNegativePrompt(negPrompt string) string {
	base := strings.TrimSpace(negPrompt)
	if base == "" {
		return defaultPoseSafeNegativePrompt
	}
	if strings.Contains(base, "白色人偶") && strings.Contains(base, "多余肢体") {
		return base
	}
	return base + "，" + defaultPoseSafeNegativePrompt
}

func joinNonEmptyUnique(parts []string) string {
	seen := map[string]bool{}
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return strings.Join(out, " ")
}

func buildRoleAwareImageEditPrompts(rawPrompt, cleanPrompt, negPrompt string, metas []imageEditRefMeta, hasMask bool) (string, string) {
	if hasMask || !hasAnyPoseRef(metas) {
		return cleanPrompt, negPrompt
	}
	var subjects, poses, outfits, mannequins []imageEditRefMeta
	for _, m := range metas {
		switch m.Role {
		case "pose":
			poses = append(poses, m)
			if m.IsMannequin {
				mannequins = append(mannequins, m)
			}
		case "outfit":
			outfits = append(outfits, m)
		default:
			subjects = append(subjects, m)
		}
	}
	var sb strings.Builder
	if len(subjects) > 0 {
		primary := subjects[0]
		fmt.Fprintf(&sb, "【多图角色分工】以图%d中的真人人物作为唯一主体，严格保持图%d人物的五官容貌、脸型、发色发型、配饰与服装细节，真实写实摄影质感。", primary.SlotIndex, primary.SlotIndex)
		for _, o := range outfits {
			fmt.Fprintf(&sb, "将主体穿搭替换为图%d所示服饰的款式、颜色与材质细节。", o.SlotIndex)
		}
		for _, p := range poses {
			desc := fallbackStr(strings.TrimSpace(p.AnatomyDesc), joinNonEmptyUnique([]string{p.Name, p.Angle, p.Category}))
			fmt.Fprintf(&sb, "完全放弃图%d原有的身体姿势、站/坐姿与四肢位置，改为严格按照图%d呈现的动作姿态与机位视角重新构图。", primary.SlotIndex, p.SlotIndex)
			if desc != "" {
				fmt.Fprintf(&sb, "目标动作三维空间解剖结构：%s。", desc)
			}
		}
	} else {
		subjectText := extractTextSubjectFromPosePrompt(rawPrompt, cleanPrompt, metas)
		primaryPose := poses[0]
		if isStylizedArtPrompt(subjectText) {
			fmt.Fprintf(&sb, "【白模姿态转全彩角色重绘】请将图%d中的无脸白色线条关节人偶彻底替换并全面重绘为完整精绘上色的目标角色：「%s」（具备完整细腻的五官表情、发丝、服装质感与丰富环境背景）。", primaryPose.SlotIndex, subjectText)
		} else {
			fmt.Fprintf(&sb, "【白模姿态转真人写实重绘】请将图%d中的无脸白色线条关节人偶彻底替换并全面重绘为全彩真实摄影照片中的人物主体：「%s」（具备真实细腻的人类五官容貌、清晰发丝、真实肤质、自然神态与符合身份的完整日常着装），置于自然真实的生活场景背景与柔和自然光影中（full-color photorealistic DSLR photograph, real human face, detailed clothing and natural environment）。", primaryPose.SlotIndex, subjectText)
		}
		for _, o := range outfits {
			fmt.Fprintf(&sb, "人物穿搭严格采用图%d所示服饰的款式、颜色与材质细节。", o.SlotIndex)
		}
		for _, p := range poses {
			desc := fallbackStr(strings.TrimSpace(p.AnatomyDesc), joinNonEmptyUnique([]string{p.Name, p.Angle, p.Category}))
			fmt.Fprintf(&sb, "严格保持图%d呈现的人体动作姿态、身体朝向、头部角度、双臂展幅与双腿站姿比例。", p.SlotIndex)
			if desc != "" {
				fmt.Fprintf(&sb, "目标动作三维空间解剖结构：%s。", desc)
			}
		}
		fmt.Fprintf(&sb, "【彻底清除白模与线稿】图%d仅为人体骨架姿态参考，严禁在成图中保留任何黑白线稿、铅笔素描轮廓线、无脸白色人偶、关节圆球、十字辅助线或纯白画纸背景；必须彻底全彩重绘整张画面，确保四肢与五指解剖结构严谨自然。", primaryPose.SlotIndex)
	}
	if len(subjects) > 0 && len(mannequins) > 0 {
		refs := make([]string, 0, len(mannequins))
		for _, mq := range mannequins {
			refs = append(refs, fmt.Sprintf("图%d", mq.SlotIndex))
		}
		refList := strings.Join(refs, "、")
		fmt.Fprintf(&sb, "【严禁白模融合】%s仅为无脸白色关节人偶线稿姿态骨架参考，严禁在成图中保留任何白色人偶、木偶关节、黑白线稿、素描笔触或白色背景，严禁将%s当作玩偶/道具融合进画面；必须以自然统一的写实环境背景与真实布光生成解剖结构严谨的单人写实照片，确保肢体数量严格正确（两臂两手两腿两脚）、前景与后景遮挡关系自然真实。", refList, refList)
	}
	if note := sanitizePoseUserPrompt(rawPrompt, cleanPrompt, metas); note != "" {
		fmt.Fprintf(&sb, "【用户补充要求】%s", note)
	}
	return sb.String(), mergePoseNegativePrompt(negPrompt)
}


// verifyPoseMannequinReplacedWithVLM 检查「纯白模姿势图+文字主体」成图是否仍残留黑白线稿/无脸白模，或未体现目标人物与表情；仅明确返回 ok=false 时触发 1 次纠错重绘。
func verifyPoseMannequinReplacedWithVLM(ctx context.Context, d *common.Deps, imgBytes []byte, subjectText string, exprPlan *expressionEditPlan) (bool, string, string, string) {
	if d == nil || d.SRVOR == nil || len(imgBytes) == 0 {
		return true, "", "", ""
	}
	ct := http.DetectContentType(imgBytes)
	if ct != "image/png" && ct != "image/jpeg" && ct != "image/webp" {
		ct = "image/png"
	}
	dataURL := "data:" + ct + ";base64," + base64.StdEncoding.EncodeToString(imgBytes)
	target := strings.TrimSpace(subjectText)
	if target == "" {
		target = "真实人物"
	}
	exprClause := ""
	if exprPlan != nil && exprPlan.TargetLabel != "" {
		exprClause = fmt.Sprintf("3）若文本指定了表情「%s」（要求：%s），成图表情是否符合而未画成灿烂微笑；", exprPlan.TargetLabel, exprPlan.VisualEditZH)
	}
	sys := "你是严谨的 AI 图像成片验收员。请检查输入成图是否成功将参考白模线稿重绘为真实完整的目标人物图像：" +
		"1）画面是否仍然残留黑白线稿、铅笔素描线条、无脸白色人偶、关节圆球、十字辅助线或大片纯白画纸；" +
		"2）是否真正画出了具备真实五官、发丝、皮肤、服装与自然环境背景的目标主体；" + exprClause +
		"仅输出单行合法 JSON：{\"ok\":true,\"issue\":\"\",\"fix_prompt\":\"\",\"extra_negative\":\"\"}；若未通过则给出具体重绘纠错 fix_prompt 与 extra_negative。"
	userMsg := fmt.Sprintf("目标主体描述：%s。请客观核验图像是否仍停留在白模线稿或未体现目标人物。", target)
	temp := 0.1
	vlmCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	resp, err := d.SRVOR.ChatCompletions(vlmCtx, srvor.ChatRequest{
		Messages: []srvor.ChatMessage{
			{Role: "system", Content: sys},
			{Role: "user", Content: buildGridPlanUserContent(userMsg, []string{dataURL})},
		},
		Temperature:     &temp,
		MaxTokens:       256,
		DisableThinking: true,
	}, false)
	cancel()
	if err != nil {
		return true, "", "", ""
	}
	var parsed struct {
		OK            *bool  `json:"ok"`
		Issue         string `json:"issue"`
		FixPrompt     string `json:"fix_prompt"`
		ExtraNegative string `json:"extra_negative"`
	}
	if json.Unmarshal([]byte(extractJSONObject(extractChatReplyText(resp))), &parsed) != nil || parsed.OK == nil {
		return true, "", "", ""
	}
	if !*parsed.OK && (strings.TrimSpace(parsed.Issue) != "" || strings.TrimSpace(parsed.FixPrompt) != "") {
		fix := fallbackStr(parsed.FixPrompt, "彻底清除白色关节人偶与黑白线稿，按真实人物与日常服装全彩摄影重绘")
		return false, strings.TrimSpace(parsed.Issue), strings.TrimSpace(fix), strings.TrimSpace(parsed.ExtraNegative)
	}
	return true, "", "", ""
}
