package handlers_visual

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/srvor"
)

const h3DirectorVisualGuidance = "Make the lens, camera height and composition serve the information the viewer needs. Place foreground, subject and background deliberately, keep screen direction readable, and describe lighting through visible sources, contrast and colour. Give each shot a distinct narrative job and an observable action or reaction."

// H3AdProfile 描述一条官方广告/导演创作策略。
type H3AdProfile struct {
	ID             string   `json:"id"`
	Title          string   `json:"title"`
	Category       string   `json:"category"`
	Summary        string   `json:"summary"`
	BeatStrategy   string   `json:"beatStrategy"`
	ShotLanguage   string   `json:"shotLanguage"`
	CameraLanguage string   `json:"cameraLanguage"`
	SoundEdit      string   `json:"soundEdit"`
	ClaimPolicy    string   `json:"claimPolicy"`
	SourceIDs      []string `json:"sourceIds"`
	LegacyIDs      []string `json:"legacyIds,omitempty"`
}

// H3ReferenceInput 表示前端或桌面端传入的单条参考素材。
type H3ReferenceInput struct {
	Name    string `json:"name"`
	Image   string `json:"image"`
	AssetID string `json:"asset_id"`
}

// H3RewriteInput 定义 H3 提示词引擎统一入参。
type H3RewriteInput struct {
	Requirement       string
	Mode              string
	Duration          float64
	AspectRatio       string
	CreativeProfileID string
	ExtraGuidance     string
	EmotionArcID      string
	CameraCraftID     string
	CraftIDs          []string
	ThreeAxis         map[string]int
	References        []H3ReferenceInput
	ReferenceAssetIDs []string
}

// H3RewriteResult 为 H3 引擎重写、修复并校验后的统一结果。
type H3RewriteResult struct {
	OK                bool                 `json:"ok"`
	Prompt            string               `json:"prompt"`
	Mode              string               `json:"mode"`
	ModeLabel         string               `json:"modeLabel"`
	ModeLabelSnake    string               `json:"mode_label"`
	Engine            string               `json:"engine"`
	Model             string               `json:"model"`
	CreativeProfileID string               `json:"creative_profile_id"`
	DirectorFramework []string             `json:"directorFramework"`
	FrameworkSnake    []string             `json:"director_framework"`
	AlignmentLine     string               `json:"alignment_line"`
	StructuredH3      H3StructuredSections `json:"structured_h3"`
	ValidationReport  H3ValidationReport   `json:"validation_report"`
	RawMeta           map[string]any       `json:"-"`
}

var (
	h3DataURLRe      = regexp.MustCompile(`(?i)^(data:image/[a-z0-9.+-]+;base64,)([a-z0-9+/=\r\n]+)$`)
	h3WhitespaceRe   = regexp.MustCompile(`\s+`)
	h3AdProfileAlias = map[string]string{
		"general_director":         "general-director",
		"thai_emotional_twist":     "thai-emotional-turn",
		"thai_comedy_twist":        "thai-comic-contrast",
		"product_visible_proof":    "product-visible-proof",
		"brand_global_value":       "brand-human-mechanism",
		"kinetic_match_cut":        "kinetic-match-cut",
		"sensory_feature_metaphor": "sensory-feature-metaphor",
	}
)

var builtinH3AdProfiles = []H3AdProfile{
	{
		ID: "general-director", Title: "通用导演写作", Category: "通用",
		Summary:        "保留原有导演思维与 H3 格式，不强加广告结构。",
		BeatStrategy:   "先写观众要理解的状态变化，再确定动作、镜头与结尾停稳。",
		ShotLanguage:   "每镜只承担一个叙事目的，景别变化必须揭示新信息或反应。",
		CameraLanguage: "写明机位、运动类型、幅度、速度和结束构图；动作与镜头不可同时过载。",
		SoundEdit:      "分清现场声、对白与观众听到的配乐；跨段声音要有交接。",
		ClaimPolicy:    "不新增用户未提供的品牌事实、数据、功效或认证。",
		SourceIDs:      []string{"minimax-h3-skill-official"},
	},
	{
		ID: "thai-emotional-turn", Title: "泰式情感反转", Category: "泰式广告",
		Summary:        "从普通人的小行动出发，以可见细节改变观众判断，再让品牌价值自然落地。",
		BeatStrategy:   "建立人物关系与观众初始判断 → 一次可见行动或重复细节 → 新信息重估人物 → 克制的情绪回报；短段只完成其中一个状态变化，不在十秒内硬塞完整长片。",
		ShotLanguage:   "稳定中景先交代人物距离；必要的手部或道具插入镜提供证据；转折时反应近景优先于解释性旁白。",
		CameraLanguage: "前段克制静机或小幅跟随，发现信息时才轻推近；镜头结束停在人物反应或已变化的物件状态。",
		SoundEdit:      "保留真实环境声和动作声；转折前可短暂停顿，音乐只在情绪被画面证明后进入。",
		ClaimPolicy:    "不能借情感反转捏造真实人物经历、慈善行为或品牌承诺；品牌连接必须由已核验事实支撑。",
		SourceIDs:      []string{"thai-life-mother-knows-best", "thai-life-unsung-hero"},
	},
	{
		ID: "thai-comic-contrast", Title: "泰式喜剧反差", Category: "泰式广告",
		Summary:        "用人物言行、欲望与结果之间的反差制造笑点，再回到真实产品价值。",
		BeatStrategy:   "明确小欲望或表层判断 → 一次掩饰/误会/一本正经的升级 → 视觉或表演揭露 → 产品关联；笑点必须由已建立的因果触发。",
		ShotLanguage:   "双人关系先用稳定中景，荒诞细节用道具或眼神特写，反应镜头留足半拍；不复刻参考广告的独特桥段。",
		CameraLanguage: "镜头多保持观察者位置，笑点揭露时才切近或小幅推进；不使用无动机的高速甩镜。",
		SoundEdit:      "对白和现场声优先，笑点前后留短暂停顿；单一精确拟音点比连续夸张配乐更有效。",
		ClaimPolicy:    "喜剧设定可以虚构，但产品功效、成分、价格与认证仍只取自已核验资料。",
		SourceIDs:      []string{"ogilvy-not-very-sweet", "ogilvy-innocent-eyes", "bbdo-death-of-a-salesman"},
	},
	{
		ID: "product-visible-proof", Title: "产品可见实证", Category: "产品宣传",
		Summary:        "每段只证明一个真实卖点，用产品接触、状态变化和使用结果替代空泛形容词。",
		BeatStrategy:   "锁定产品身份与一个卖点 → 显示真实使用动作 → 给出观众能看见的结果 → 留稳定英雄帧；多段按不同证明点递进。",
		ShotLanguage:   "建立镜头交代完整产品和尺寸关系，细节镜头只展示已锁定部件，使用镜头交代手与产品接触及受力。",
		CameraLanguage: "宏观到微距的尺度变化必须有可追踪锚点；先静机验证高风险接触，再用小幅弧线或推近强调材质。",
		SoundEdit:      "接触、按压、开合、倒入等动作对应精确拟音；结尾给价格、型号、Logo 和 CTA 的后期安全区。",
		ClaimPolicy:    "只使用用户提供且可核验的规格和卖点；视觉水滴不等于防水等级，画面演示不等于认证或疗效。",
		SourceIDs:      []string{"google-pixel-javier", "framestore-lego-drive", "google-sofacompany-sequence"},
	},
	{
		ID: "brand-human-mechanism", Title: "全球品牌价值片", Category: "品牌宣传",
		Summary:        "把品牌能力接到人物目标或真实场景，用机制和结果证明承诺。",
		BeatStrategy:   "人物目标或现实问题 → 品牌/产品以具体机制介入 → 可见结果改变人物处境 → 核验过的品牌承诺与后期 CTA。",
		ShotLanguage:   "人物与空间先建立，再切到决定性操作和结果反应；一个可追踪物件可贯穿转场，但不得照搬参考广告的专属情节。",
		CameraLanguage: "跟拍或主观视角只在帮助理解人物体验时使用；信息揭示使用有动机的推近、插入镜或视线匹配。",
		SoundEdit:      "口播不替代画面证据；场景声和重要动作声形成因果，音乐在结果出现时改变密度而非全片持续煽情。",
		ClaimPolicy:    "企业名称、Logo、业务机制、客户成果、数据和 CTA 必须可追溯；未核验内容标记为概念并留待确认。",
		SourceIDs:      []string{"google-pixel-javier", "coca-cola-masterpiece", "google-video-ad-guide"},
	},
	{
		ID: "kinetic-match-cut", Title: "动作匹配与节奏剪辑", Category: "全球广告",
		Summary:        "用动作方向、构图尺度和声音重拍连接不同场景，让剪辑推进主题。",
		BeatStrategy:   "选定一个可追踪动作或物件 → 每次切换保持方向、动作相位和视觉重心 → 最后一段形成意义或产品回报。",
		ShotLanguage:   "每镜明确运动主体和画面轴线；相邻镜只匹配一个主要动作锚点，避免无因果的素材拼贴。",
		CameraLanguage: "跟拍速度与主体速度相容；切点记录前后机位、屏幕方向、动作相位和结束构图，不要求复刻他人分屏设计。",
		SoundEdit:      "用一次动作声或节拍做声桥；连续配乐服从画面重拍，避免每个切点都换声场。",
		ClaimPolicy:    "不得用未经授权的运动员、真实品牌影像或可识别原广告镜头组合。",
		SourceIDs:      []string{"dandad-nike-you-cant-stop-us", "google-sofacompany-sequence"},
	},
	{
		ID: "sensory-feature-metaphor", Title: "功能感官可视化", Category: "全球广告",
		Summary:        "把一项经核验的功能转为可感知的空间、光线或声音变化，并保留真实使用证据。",
		BeatStrategy:   "先建立使用前的感受 → 产品发生一次真实作用 → 画面/声场以单一可读变化表达体验 → 回到真实产品与已核验信息。",
		ShotLanguage:   "先用客观镜头建立现实，再用一个明确视觉隐喻表达感受；结尾必须回到现实中可见的使用结果。",
		CameraLanguage: "隐喻转场需有形状、运动或视线锚点；不在一段内同时改变主体、空间、镜头和材质。",
		SoundEdit:      "让环境声变化与功能发生点同步；背景音乐与产品原生声音分轨设计。",
		ClaimPolicy:    "视觉隐喻不是技术证明；性能数字、认证和效果边界必须由官方资料另行核验。",
		SourceIDs:      []string{"cannes-apple-quiet-the-noise", "runway-gen4-video-prompting", "google-veo-prompt-guide"},
	},
	{
		ID: "micro-expression-drama", Title: "真人感微表情表演（FACS 三轴控制）", Category: "表演驱动",
		Summary:        "以人物内在压力、外在幅度与自我控制三轴驱动，通过肌肉微动作与呼吸节拍呈现克制而真实的戏剧张力。",
		BeatStrategy:   "明确触发事件 → 建立掩饰/保护策略 → 身体先行反应 → 1-2 个 FACS 微表情泄漏 → 情绪顶点与克制余韵。",
		ShotLanguage:   "优先正面或 3/4 超近景与特写，禁止用抽象形容词堆砌，每阶段仅保留 1-2 个眼、眉、唇、吞咽或手部微信号。",
		CameraLanguage: "极度克制机位，在呼吸停顿或喉结吞咽节点缓慢推近；情绪确认或麻木抽离时使用固定长停留。",
		SoundEdit:      "环境音具体化（如雨点敲伞而非泛泛雨声），叠加呼吸、吞咽、布料摩擦等微观表演音，关键转折前留白静音。",
		ClaimPolicy:    "严禁夸张卡通式五官变形与空洞旁白说教，情绪必须通过可见动作与微表情因果证明。",
		SourceIDs:      []string{"minimax-h3-skill-official"},
	},
	{
		ID: "cinema-camera-choreography", Title: "电影级运镜与漫剧叙事调度", Category: "镜头驱动",
		Summary:        "按景别递进、轴线连续与情绪驱动运镜法则编排镜头序列，适配真人电影感与漫剧高燃分镜。",
		BeatStrategy:   "远景/全景建立空间关系 → 中景追踪冲突升级 → 推/拉/环绕/荷兰角或主观 POV 揭示关键动机 → 稳定英雄帧收尾。",
		ShotLanguage:   "严格区分全景定镜、中景半身、道具特写、过肩对话与高空俯瞰；相邻镜头确保视点与方向轴线可读。",
		CameraLanguage: "写明景别、焦距感、推拉摇移方向与速度，单镜只执行单一清晰运镜，杜绝不相容运镜叠加与无动机抖动。",
		SoundEdit:      "以关键动作声（落杯、拔剑、脚步停顿、转场音效）做声画同步与跨镜声桥。",
		ClaimPolicy:    "禁止复刻未授权影视原片独有桥段，保持角色发型、服饰、手部结构与空间逻辑稳定。",
		SourceIDs:      []string{"minimax-h3-skill-official", "runway-gen4-video-prompting"},
	},
}

func loadH3AdProfilesCatalog(d *common.Deps) []H3AdProfile {
	assetsRoot := resolveAssetsRoot(d)
	for _, name := range []string{"director_library_v2.json", "director-library.json"} {
		raw, err := os.ReadFile(filepath.Join(assetsRoot, "catalog", name))
		if err != nil {
			continue
		}
		var doc struct {
			AdProfiles []H3AdProfile `json:"adProfiles"`
		}
		if json.Unmarshal(raw, &doc) == nil && len(doc.AdProfiles) > 0 {
			return doc.AdProfiles
		}
	}
	return builtinH3AdProfiles
}

// ResolveH3AdProfile 按策略 ID、历史蛇形别名或标题解析广告导演策略。
func ResolveH3AdProfile(d *common.Deps, value string) *H3AdProfile {
	key := strings.TrimSpace(value)
	low := strings.ToLower(key)
	if mapped, ok := h3AdProfileAlias[low]; ok {
		key = mapped
	}
	profiles := loadH3AdProfilesCatalog(d)
	for i := range profiles {
		if strings.EqualFold(profiles[i].ID, key) || (key != "" && profiles[i].Title == key) {
			cp := profiles[i]
			return &cp
		}
		for _, leg := range profiles[i].LegacyIDs {
			if key != "" && strings.EqualFold(leg, key) {
				cp := profiles[i]
				return &cp
			}
		}
	}
	for i := range profiles {
		if profiles[i].ID == "general-director" {
			cp := profiles[i]
			return &cp
		}
	}
	return nil
}

// BuildAdProfileInstruction 将 creative_profile_id 对应的广告策略正文拼入 H3 指令。
func BuildAdProfileInstruction(d *common.Deps, creativeProfileID string) string {
	profile := ResolveH3AdProfile(d, creativeProfileID)
	if profile == nil || profile.ID == "general-director" {
		return ""
	}
	return fmt.Sprintf(`Original advertising direction: %s. This is an abstract production method, not permission to recreate any studied advertisement, its characters, script, audio, proprietary shots, or sequence.
Narrative beats: %s
Shot language: %s
Camera and movement: %s
Sound and edit: %s
Truth and claims: %s
Apply only the beats that fit the requested duration and existing user facts. An 8–10-second clip should carry one main state change; spread a longer arc across separate clips. Render model-safe visual action and sound in the required H3 fields, without adding a strategy heading to the final prompt.`,
		profile.Title, profile.BeatStrategy, profile.ShotLanguage, profile.CameraLanguage, profile.SoundEdit, profile.ClaimPolicy)
}

func h3ModeInstructionText(mode string, duration float64) string {
	switch NormalizeH3Mode(mode) {
	case H3ModeI2VA:
		return fmt.Sprintf("The first line MUST be exactly:\n%s\nThen leave one blank line and write the three base fields.", H3AlignmentLine(H3ModeI2VA, duration, "N"))
	case H3ModeFL2VA, H3ModeL2VA:
		return fmt.Sprintf("The first line MUST be exactly:\n%s\nReplace N with the actual final shot number, then leave one blank line and write the three base fields.", H3AlignmentLine(mode, duration, "N"))
	case H3ModeRef2VA:
		return "Use exactly these six sections in this order: subject_definitions, summary, retention_analysis, detailed_description, overall_soundscape, non_diegetic_music. Define every used <Subject N>, <Picture N>, <Video N>, and <Audio N> consistently. The summary starts with an accurate bracketed task type. Retention markers must use the official fixed values."
	default:
		return "Start directly with the three base fields in this order: integrated_multimodal_description, overall_soundscape, non_diegetic_music. Do not add an image-alignment instruction."
	}
}

// BuildH3RewriteInstruction 构建 1:1 对齐原版 h3-prompt-writer.cjs 的 MiniMax-H3 导演改写提示词。
func BuildH3RewriteInstruction(d *common.Deps, input H3RewriteInput, labels []string, pixelsAttached bool) (string, error) {
	reqText := strings.TrimSpace(input.Requirement)
	if reqText == "" {
		return "", errors.New("请输入需要润色的视频创作要求")
	}
	mode := NormalizeH3Mode(input.Mode)
	dur := H3PromptDuration(input.Duration, 8)
	ratio := strings.TrimSpace(input.AspectRatio)
	if ratio == "" {
		ratio = "16:9"
	}
	labelsBlock := "None"
	if len(labels) > 0 {
		labelsBlock = strings.Join(labels, "\n")
	}
	pixelsHint := "image pixels are unavailable; never invent identity details that the user did not provide"
	if pixelsAttached {
		pixelsHint = "the corresponding image pixels are attached to this message; inspect visible identity, clothing, composition, lighting, objects, and spatial relationships without inventing hidden details"
	}
	adDirection := BuildAdProfileInstruction(d, input.CreativeProfileID)
	adBlock := ""
	if adDirection != "" {
		adBlock = adDirection + "\n\n"
	}
	extraBlock := ""
	craftGuide := common.BuildPromptCraftGuidanceBlock(context.Background(), d, input.EmotionArcID, input.CameraCraftID, input.CraftIDs, input.ThreeAxis)
	if craftGuide == "" {
		craftGuide = common.BuildImplicitFACSCraftGuidance(context.Background(), d, reqText+" "+input.ExtraGuidance)
	}
	if craftGuide != "" {
		extraBlock += "Performance & Camera Craft Specification:\n" + craftGuide + "\n\n"
	}
	if strings.TrimSpace(input.ExtraGuidance) != "" {
		extraBlock += "Creative style guidance: " + strings.TrimSpace(input.ExtraGuidance) + "\n\n"
	}
	bodyField := "integrated_multimodal_description"
	if mode == H3ModeRef2VA {
		bodyField = "detailed_description"
	}
	return fmt.Sprintf(`You are a professional film director, cinematographer, performance director, sound designer, editor, and MiniMax H3 prompt engineer. Rewrite the user's rough request into ONE production-ready MiniMax H3 prompt.

Selected mode: %s
Target duration: %.2f seconds
Aspect ratio: %s
Available reference labels (%s):
%s

%s%sOfficial H3 format rules:
%s
- Write structural sections in English. Preserve dialogue, lyrics, and visible scene text in their original language.
- Later shots use [Shot N] At MM:SS.mmm with strictly increasing cut times inside %.2f seconds. Shot 1 has no timestamp.
- Put every [Shot N] inside %s, before overall_soundscape. Never append a shot after overall_soundscape or non_diegetic_music. Write Shot 1 as exactly [Shot 1] with no time. Write later shot openings exactly like [Shot 2] At 00:03.500, using a comma.
- Dialogue uses stable speaker IDs and exact <d>[Language] original words</d>; never translate, omit, add, or paraphrase dialogue.
- Camera direction must be executable: shot size, angle, lens feel, motion type, amplitude, speed, composition, and screen direction where relevant.
- Performance realism rule: replace vague emotion labels with 1-2 concrete FACS muscle/physical cues per beat (inner brow raise, eyelid tension, lip press, throat swallow, breath shift, knuckle tightening); keep camera still or push slowly only at emotional pivot points.
- %s
- Avoid stacking incompatible camera moves or ornamental lens jargon.
- For advertisements, make the product or brand claim visible through one causal action and its result; use close coverage only when it reveals evidence or emotion. Reserve exact typography, logos and the final call to action for editing unless the user explicitly requests generated text.
- For multi-segment stories, give each clip one distinct dramatic job, a stable entry state and a useful exit frame. Repeat only the identity and world locks needed for continuity, not the preceding clip's entire action.
- Build director thinking into the actual prompt rather than adding a meta-analysis section: narrative objective, audience hook, performance beats (preparation → action → reaction), blocking, continuity, lighting/color development, edit rhythm, sound cues, and a decisive final beat.
- Match action density and all timestamps to the requested duration. Prefer one coherent shot unless a cut adds necessary information.
- Keep identities, wardrobe, props, handedness, spatial axis, reference labels, and audio continuity stable.
- overall_soundscape covers ambience, physical sounds, and non-verbal human sounds only. non_diegetic_music describes instrumentation, tempo, rhythm, and dynamics, or N/A.
- Do not output a title, explanation, checklist, JSON, Markdown fence, negative-prompt appendix, or any text outside the final H3 prompt.

User's rough request (preserve its intent and every quoted line of dialogue):
%s`,
		H3ModeLabel(mode), dur, ratio, pixelsHint, labelsBlock, adBlock, extraBlock,
		h3ModeInstructionText(mode, dur), dur, bodyField, h3DirectorVisualGuidance, reqText), nil
}

func normalizeBase64ImageDataURL(raw string) (string, bool) {
	m := h3DataURLRe.FindStringSubmatch(strings.TrimSpace(raw))
	if len(m) != 3 {
		return "", false
	}
	payload := h3WhitespaceRe.ReplaceAllString(m[2], "")
	if payload == "" {
		return "", false
	}
	if _, err := base64.StdEncoding.DecodeString(payload); err != nil {
		if _, rawErr := base64.RawStdEncoding.DecodeString(payload); rawErr != nil {
			return "", false
		}
	}
	return strings.ToLower(m[1]) + payload, true
}

func bytesToImageDataURL(data []byte) string {
	mimeType := http.DetectContentType(data)
	if !strings.HasPrefix(mimeType, "image/") {
		mimeType = "image/png"
	}
	return "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(data)
}

// ResolveH3ReferenceImages 聚合前端 Base64 参考图与工作空间资产 ID（最多 9 张），返回 VLM Data URL 与标签。
func ResolveH3ReferenceImages(ctx context.Context, d *common.Deps, wsID string, refs []H3ReferenceInput, assetIDs []string) ([]string, []string, error) {
	images := make([]string, 0, len(refs)+len(assetIDs))
	labels := make([]string, 0, len(refs)+len(assetIDs))
	appendRef := func(dataURL, name string) {
		if len(images) >= 9 {
			return
		}
		idx := len(images) + 1
		lbl := strings.TrimSpace(name)
		if lbl == "" {
			lbl = fmt.Sprintf("reference-%d", idx)
		}
		images = append(images, dataURL)
		labels = append(labels, fmt.Sprintf("<Picture %d>: %s", idx, lbl))
	}

	for _, ref := range refs {
		if len(images) >= 9 {
			break
		}
		if url, ok := normalizeBase64ImageDataURL(ref.Image); ok {
			appendRef(url, ref.Name)
			continue
		}
		if aid := strings.TrimSpace(ref.AssetID); aid != "" {
			fp, _, err := loadRefAssetOrCharacter(ctx, d, wsID, aid)
			if err != nil || len(fp.Data) == 0 {
				return nil, nil, fmt.Errorf("参考资产 %s 加载失败", aid)
			}
			name := ref.Name
			if name == "" {
				name = fp.Filename
			}
			appendRef(bytesToImageDataURL(fp.Data), name)
		}
	}
	for _, aid := range assetIDs {
		if len(images) >= 9 {
			break
		}
		aid = strings.TrimSpace(aid)
		if aid == "" {
			continue
		}
		fp, _, err := loadRefAssetOrCharacter(ctx, d, wsID, aid)
		if err != nil || len(fp.Data) == 0 {
			return nil, nil, fmt.Errorf("参考资产 %s 加载失败", aid)
		}
		appendRef(bytesToImageDataURL(fp.Data), fp.Filename)
	}
	return images, labels, nil
}

func callH3ChatPrompt(ctx context.Context, d *common.Deps, wsID, sysPrompt, userPrompt string, images []string, temp float64) (string, string, string, error) {
	if d == nil || d.SRVOR == nil {
		return "", "", "", errors.New("本机 SRVOR LLM 客户端未初始化")
	}
	var userContent any = userPrompt
	if len(images) > 0 {
		parts := make([]map[string]any, 0, len(images)+1)
		parts = append(parts, map[string]any{"type": "text", "text": userPrompt})
		for _, imgURL := range images {
			parts = append(parts, map[string]any{
				"type":      "image_url",
				"image_url": map[string]string{"url": imgURL, "detail": "auto"},
			})
		}
		userContent = parts
	}
	chatReq := srvor.ChatRequest{
		Messages: []srvor.ChatMessage{
			{Role: "system", Content: sysPrompt},
			{Role: "user", Content: userContent},
		},
		Temperature:     &temp,
		MaxTokens:       8192,
		DisableThinking: true,
	}
	if prov, found, err := loadExternalProvider(ctx, d, wsID, "director_m4"); err == nil && found && strings.TrimSpace(prov.APIKey) != "" {
		if prov.ModelID == "" {
			prov.ModelID = "MiniMax-M4"
		}
		chatReq.Model = prov.ModelID
		var sb strings.Builder
		if err := d.SRVOR.ExternalChatStream(ctx, *prov, chatReq, func(delta srvor.ChatStreamDelta) error {
			sb.WriteString(delta.Content)
			return nil
		}); err == nil && strings.TrimSpace(sb.String()) != "" {
			return sb.String(), prov.ModelID, prov.ModelID + " · AI影视导演分镜专用模型", nil
		}
	}
	chatReq.Model = "qwen3.8-27b"
	resp, err := d.SRVOR.ChatCompletions(ctx, chatReq, false)
	if err != nil {
		return "", "", "", err
	}
	text := extractChatReplyText(resp)
	if strings.TrimSpace(text) == "" {
		return "", "qwen3.8-27b", "Qwen3.8-27B · 本机 SRVOR VLM 导演模型", errors.New("本地 Qwen3.8-27B 未返回有效提示词内容")
	}
	return text, "qwen3.8-27b", "Qwen3.8-27B · 本机 SRVOR VLM 导演模型", nil
}

func callH3RewriteLLM(ctx context.Context, d *common.Deps, wsID, instruction string, images []string) (string, string, string, error) {
	const sys = "你是 AI影视导演分镜系统的结构化导演写作模型。严格遵守用户消息中的字段、来源边界、精确时长与输出格式要求。"
	return callH3ChatPrompt(ctx, d, wsID, sys, instruction, images, 0.2)
}

func extractH3CandidateAndMeta(raw string) (string, map[string]any) {
	trimmed := strings.TrimSpace(StripH3Markdown(raw))
	if strings.HasPrefix(trimmed, "{") {
		var meta map[string]any
		if json.Unmarshal([]byte(extractJSONObject(trimmed)), &meta) == nil && len(meta) > 0 {
			for _, k := range []string{"prompt_en", "prompt", "prompt_zh"} {
				if v, ok := meta[k].(string); ok && strings.TrimSpace(v) != "" {
					return strings.TrimSpace(v), meta
				}
			}
			return trimmed, meta
		}
	}
	return raw, nil
}

// RewriteH3Prompt 执行多模态 H3 导演提示词改写、确定性修复、强校验与失败二次自修闭环。
func RewriteH3Prompt(ctx context.Context, d *common.Deps, wsID string, input H3RewriteInput) (*H3RewriteResult, int, string, error) {
	mode := NormalizeH3Mode(input.Mode)
	dur := H3PromptDuration(input.Duration, 8)
	images, labels, err := ResolveH3ReferenceImages(ctx, d, wsID, input.References, input.ReferenceAssetIDs)
	if err != nil {
		return nil, http.StatusBadRequest, "H3_REFERENCE_INVALID", err
	}
	if err := ValidateH3ReferenceCount(mode, len(images)); err != nil {
		return nil, http.StatusBadRequest, "H3_REFERENCE_COUNT_INVALID", err
	}
	instruction, err := BuildH3RewriteInstruction(d, input, labels, len(images) > 0)
	if err != nil {
		return nil, http.StatusBadRequest, "H3_REQUIREMENT_EMPTY", err
	}
	rawDraft, modelUsed, engineLabel, err := callH3RewriteLLM(ctx, d, wsID, instruction, images)
	if err != nil {
		return nil, http.StatusBadGateway, "H3_PROMPT_REWRITE_FAILED", fmt.Errorf("H3 提示词写作失败: %w", err)
	}
	candidate, rawMeta := extractH3CandidateAndMeta(rawDraft)
	repaired := RepairH3RewriteOutput(candidate, mode, dur, input.Requirement)
	validated, valErr := ValidateH3Structure(repaired, mode, dur)
	attempts := 1
	repairedChanged := repaired != StripH3Markdown(candidate)

	if valErr != nil {
		attempts = 2
		repairedChanged = true
		retryInst := fmt.Sprintf("%s\n\nYour previous draft violated the official structure: %s\nRewrite the ENTIRE final prompt now. Every shot must stay inside the main description field before overall_soundscape, Shot 1 has no timestamp, and nothing may follow non_diegetic_music. Invalid draft to replace:\n%s",
			instruction, valErr.Error(), rawDraft)
		rawRetry, m2, e2, rErr := callH3RewriteLLM(ctx, d, wsID, retryInst, images)
		if rErr != nil {
			return nil, http.StatusBadGateway, "H3_PROMPT_REWRITE_FAILED", fmt.Errorf("H3 二次自修请求失败: %w", rErr)
		}
		modelUsed, engineLabel = m2, e2
		cand2, meta2 := extractH3CandidateAndMeta(rawRetry)
		if len(meta2) > 0 {
			rawMeta = meta2
		}
		repaired2 := RepairH3RewriteOutput(cand2, mode, dur, input.Requirement)
		validated, valErr = ValidateH3Structure(repaired2, mode, dur)
		if valErr != nil {
			return &H3RewriteResult{
				OK:               false,
				Prompt:           repaired2,
				Mode:             mode,
				ModeLabel:        H3ModeLabel(mode),
				ModeLabelSnake:   H3ModeLabel(mode),
				Engine:           engineLabel,
				Model:            modelUsed,
				ValidationReport: BuildH3ValidationReport(repaired2, mode, dur, true, attempts, valErr),
			}, http.StatusUnprocessableEntity, "H3_STRUCTURE_VALIDATION_FAILED", valErr
		}
	}

	structured := ParseH3StructuredSections(validated, mode)
	report := BuildH3ValidationReport(validated, mode, dur, repairedChanged, attempts, nil)
	profileID := "general-director"
	if p := ResolveH3AdProfile(d, input.CreativeProfileID); p != nil {
		profileID = p.ID
	}
	return &H3RewriteResult{
		OK:                true,
		Prompt:            validated,
		Mode:              mode,
		ModeLabel:         H3ModeLabel(mode),
		ModeLabelSnake:    H3ModeLabel(mode),
		Engine:            engineLabel,
		Model:             modelUsed,
		CreativeProfileID: profileID,
		DirectorFramework: H3DirectorFramework,
		FrameworkSnake:    H3DirectorFramework,
		AlignmentLine:     structured.AlignmentLine,
		StructuredH3:      structured,
		ValidationReport:  report,
		RawMeta:           rawMeta,
	}, http.StatusOK, "", nil
}

func validateLongSegmentsH3(out map[string]any, mode string, defaultDur int, fallbackStory string, attempts int) ([]H3ValidationReport, []H3StructuredSections, bool, error) {
	rawSegs, _ := out["segments"].([]any)
	if len(rawSegs) == 0 {
		return nil, nil, false, errors.New("长视频拆分输出缺少 segments 列表")
	}
	reports := make([]H3ValidationReport, 0, len(rawSegs))
	structs := make([]H3StructuredSections, 0, len(rawSegs))
	anyRepaired := false
	var firstErr error
	for _, item := range rawSegs {
		seg, ok := item.(map[string]any)
		if !ok {
			continue
		}
		segDur := toInt(seg["duration_sec"])
		if segDur <= 0 {
			segDur = toInt(seg["duration_s"])
		}
		if segDur <= 0 {
			segDur = defaultDur
		}
		if segDur > 10 {
			segDur = 10
		} else if segDur < 4 {
			segDur = 4
		}
		rawText := firstNonEmptyStr(seg, "prompt_en", "prompt", "prompt_zh")
		repaired := RepairH3RewriteOutput(rawText, mode, float64(segDur), fallbackStory)
		if repaired != StripH3Markdown(rawText) {
			anyRepaired = true
		}
		validated, valErr := ValidateH3Structure(repaired, mode, float64(segDur))
		finalText := validated
		if valErr != nil {
			finalText = repaired
			if firstErr == nil {
				firstErr = valErr
			}
		}
		sec := ParseH3StructuredSections(finalText, mode)
		rep := BuildH3ValidationReport(finalText, mode, float64(segDur), repaired != StripH3Markdown(rawText) || attempts > 1, attempts, valErr)
		seg["prompt"] = finalText
		seg["prompt_en"] = finalText
		seg["h3_mode"] = mode
		seg["alignment_line"] = sec.AlignmentLine
		seg["structured_h3"] = sec
		seg["validation_report"] = rep
		reports = append(reports, rep)
		structs = append(structs, sec)
	}
	if len(reports) == 0 && firstErr == nil {
		firstErr = errors.New("长视频拆分输出不包含有效的 segment 对象")
	}
	return reports, structs, anyRepaired, firstErr
}

// RewriteH3LongSegments 调用 LLM 生成连续多段 H3 分镜脚本，并逐段执行确定性修复、强校验与失败自修闭环。
func RewriteH3LongSegments(
	ctx context.Context, d *common.Deps, wsID, sysPrompt, userPrompt, mode, fallbackStory string,
	defaultDur int, images []string,
) (map[string]any, error) {
	normalized := NormalizeH3Mode(mode)
	raw, modelUsed, engineLabel, err := callH3ChatPrompt(ctx, d, wsID, sysPrompt, userPrompt, images, 0.35)
	if err != nil {
		return nil, err
	}
	parseOut := func(text string) map[string]any {
		var m map[string]any
		if err := json.Unmarshal([]byte(extractJSONObject(text)), &m); err != nil || m == nil {
			return map[string]any{"raw": fallbackStr(strings.TrimSpace(text), fallbackStory), "segments": []any{}}
		}
		return m
	}
	out := parseOut(raw)
	attempts := 1
	reports, structs, anyRepaired, valErr := validateLongSegmentsH3(out, normalized, defaultDur, fallbackStory, attempts)
	if valErr != nil {
		attempts = 2
		repairUser := fmt.Sprintf("%s\n\n上一轮输出的 JSON 或片段提示词未通过 H3 结构校验：%s\n请重写完整 JSON，确保每段 prompt_en 符合 %s 官方结构，[Shot 1] 无时间戳，后续 [Shot N] At MM:SS.mmm, 严格递增且不超时长。\n待修复输出：\n%s",
			userPrompt, valErr.Error(), H3ModeLabel(normalized), raw)
		if raw2, m2, e2, rErr := callH3ChatPrompt(ctx, d, wsID, sysPrompt, repairUser, images, 0.2); rErr == nil {
			modelUsed, engineLabel = m2, e2
			out2 := parseOut(raw2)
			r2, s2, rep2, err2 := validateLongSegmentsH3(out2, normalized, defaultDur, fallbackStory, attempts)
			if len(r2) > 0 {
				out, reports, structs, anyRepaired, valErr = out2, r2, s2, rep2, err2
			}
		}
	}
	firstAlign := ""
	structuredSummary := map[string]any{"mode": normalized, "mode_label": H3ModeLabel(normalized), "segments": structs}
	if len(structs) > 0 {
		firstAlign = structs[0].AlignmentLine
		structuredSummary["alignment_line"] = firstAlign
		structuredSummary["integrated_multimodal_description"] = structs[0].IntegratedMultimodalDescription
		structuredSummary["overall_soundscape"] = structs[0].OverallSoundscape
		structuredSummary["non_diegetic_music"] = structs[0].NonDiegeticMusic
		structuredSummary["shots"] = structs[0].Shots
	}
	totalShots := 0
	var errList []string
	for _, rep := range reports {
		totalShots += rep.ShotCount
		errList = append(errList, rep.Errors...)
	}
	out["h3_mode"] = normalized
	out["model"] = modelUsed
	out["engine"] = engineLabel
	out["alignment_line"] = firstAlign
	out["structured_h3"] = structuredSummary
	out["validation_report"] = map[string]any{
		"valid":           valErr == nil && len(reports) > 0,
		"mode":            normalized,
		"segment_count":   len(reports),
		"shot_count":      totalShots,
		"repaired":        anyRepaired || attempts > 1,
		"repair_attempts": attempts,
		"segment_reports": reports,
		"errors":          errList,
	}
	return out, nil
}
