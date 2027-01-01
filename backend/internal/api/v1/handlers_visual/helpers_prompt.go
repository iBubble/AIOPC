package handlers_visual

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/srvor"
)

var thinkTagPattern = regexp.MustCompile(`(?s)<think>.*?</think>`)

// aspectRatioToPixels 将画幅比例转换为对齐 64 像素倍数的精确生成尺寸。
func aspectRatioToPixels(aspectRatio, explicitSize string) string {
	s := strings.TrimSpace(strings.ToLower(explicitSize))
	if strings.Contains(s, "x") {
		return s
	}
	switch strings.TrimSpace(aspectRatio) {
	case "16:9":
		return "1344x768"
	case "9:16":
		return "768x1344"
	case "4:3":
		return "1152x896"
	case "3:4":
		return "896x1152"
	case "3:2":
		return "1216x832"
	case "2:3":
		return "832x1216"
	case "21:9":
		return "1536x640"
	case "1:1", "":
		return "1024x1024"
	default:
		return "1024x1024"
	}
}

// decodeBase64Payload 支持纯 Base64 或 data:image/png;base64,... 格式解码。
func decodeBase64Payload(raw string) ([]byte, error) {
	s := strings.TrimSpace(raw)
	if idx := strings.Index(s, ","); idx >= 0 && strings.Contains(s[:idx], "base64") {
		s = s[idx+1:]
	}
	if b, err := base64.StdEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	return base64.RawStdEncoding.DecodeString(s)
}

// downloadRemoteBytes 安全下载外部渠道返回的图像或视频直链（含超时与大小限制）。
func downloadRemoteBytes(ctx context.Context, rawURL string, maxBytes int64) ([]byte, error) {
	if maxBytes <= 0 {
		maxBytes = 64 * 1024 * 1024
	}
	cli := &http.Client{Timeout: 3 * time.Minute}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := cli.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("下载远端媒体失败，HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxBytes))
}

// extractJSONObject 从大模型回复中剥离思考链与 Markdown 代码块并定位最外层 JSON 对象。
func extractJSONObject(raw string) string {
	cleaned := strings.TrimSpace(thinkTagPattern.ReplaceAllString(raw, ""))
	if start := strings.Index(cleaned, "```json"); start >= 0 {
		cleaned = cleaned[start+7:]
		if end := strings.Index(cleaned, "```"); end >= 0 {
			cleaned = cleaned[:end]
		}
	} else if start := strings.Index(cleaned, "```"); start >= 0 {
		cleaned = cleaned[start+3:]
		if end := strings.Index(cleaned, "```"); end >= 0 {
			cleaned = cleaned[:end]
		}
	}
	cleaned = strings.TrimSpace(cleaned)
	first := strings.IndexByte(cleaned, '{')
	last := strings.LastIndexByte(cleaned, '}')
	if first >= 0 && last > first {
		return cleaned[first : last+1]
	}
	return cleaned
}

// extractChatReplyText 优先取 Content，若被思考链耗尽导致 Content 为空则回退取 ReasoningContent。
func extractChatReplyText(resp *srvor.ChatResponse) string {
	if resp == nil || len(resp.Choices) == 0 {
		return ""
	}
	msg := resp.Choices[0].Message
	if strings.TrimSpace(msg.Content) != "" {
		return msg.Content
	}
	return msg.ReasoningContent
}

func fallbackStr(s, def string) string {
	if strings.TrimSpace(s) != "" {
		return strings.TrimSpace(s)
	}
	return def
}

var (
	structuredMentionExtPattern = regexp.MustCompile(`@\[(character|asset|motion|voice|image|video|audio):([^|\]]+)\|([^\]]+)\]`)
	legacyAngleTagPattern       = regexp.MustCompile(`(?i)<(Picture|Video|Audio)\s*([1-9]\d*)>`)
	legacyAtSlotPattern         = regexp.MustCompile(`@(?:公共)?(图片|图|视频|音频)\s*([1-9]\d*)`)
)

// resolvedMediaRef 描述提示词中解析出的单个强类型媒体引用（图片/视频/音频）。
type resolvedMediaRef struct {
	Kind      string          `json:"kind"` // image | video | audio
	RawType   string          `json:"raw_type"`
	ID        string          `json:"id,omitempty"`
	Label     string          `json:"label"`
	Index     int             `json:"index,omitempty"`
	AssetType string          `json:"asset_type,omitempty"`
	RawToken  string          `json:"raw_token"`
	FilePart  *srvor.FilePart `json:"-"`
}

// promptMentionSlots 提供当前上下文槽位（用于绑定 <Picture N>/@图片1/@图1/@视频1/@音频1）。
type promptMentionSlots struct {
	ImageIDs []string
	VideoIDs []string
	AudioIDs []string
}

// promptMentionResult 汇总解析后的自然提示词、引用清单与分类媒体字节。
type promptMentionResult struct {
	CleanPrompt string
	Refs        []mentionRef
	Detailed    []resolvedMediaRef
	Images      []resolvedMediaRef
	Videos      []resolvedMediaRef
	Audios      []resolvedMediaRef
	ImageParts  []srvor.FilePart
	VideoParts  []srvor.FilePart
	AudioParts  []srvor.FilePart
	ImageIDs    []string
	VideoIDs    []string
	AudioIDs    []string
}

type mentionSpanMatch struct {
	start      int
	end        int
	kind       string // image | video | audio
	rawType    string
	id         string
	label      string
	index      int // 1-based slot index when indexed
	replaceStr string
	rawToken   string
}

func isASCIIWordOrDot(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '.'
}

func isASCIIWordChar(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_'
}

func detectAssetMediaKind(filename, mimeType string) string {
	m := strings.ToLower(strings.TrimSpace(mimeType))
	if strings.HasPrefix(m, "video/") {
		return "video"
	}
	if strings.HasPrefix(m, "audio/") {
		return "audio"
	}
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(filename)))
	switch ext {
	case ".mp4", ".mov", ".webm", ".mkv", ".avi", ".m4v":
		return "video"
	case ".mp3", ".wav", ".m4a", ".aac", ".flac", ".ogg", ".opus":
		return "audio"
	default:
		return "image"
	}
}

func resolveMotionTemplateAssetID(ctx context.Context, d *common.Deps, wsID, refID string) string {
	if refID == "" {
		return ""
	}
	if _, _, _, err := resolveAssetRecord(ctx, d, wsID, refID); err == nil {
		return refID
	}
	if hasDB(d) {
		var outID, srcID string
		_ = d.DB.Pool.QueryRow(ctx, `
			SELECT COALESCE(output_asset_id,''), COALESCE(source_video_asset_id,'')
			FROM motion_templates
			WHERE id=$1 AND (workspace_id IS NULL OR workspace_id=$2)
			LIMIT 1
		`, refID, wsID).Scan(&outID, &srcID)
		if outID != "" {
			return outID
		}
		return srcID
	}
	memMotionTemplates.RLock()
	defer memMotionTemplates.RUnlock()
	if rec, ok := memMotionTemplates.items[refID]; ok && (rec.WorkspaceID == "" || rec.WorkspaceID == wsID) {
		if rec.OutputAssetID != "" {
			return rec.OutputAssetID
		}
		return rec.SourceVideoAssetID
	}
	return ""
}

func collectPromptMentionSpans(prompt string) []mentionSpanMatch {
	spans := make([]mentionSpanMatch, 0, 8)
	occupied := make([][2]int, 0, 8)
	inOccupied := func(s, e int) bool {
		for _, r := range occupied {
			if s < r[1] && e > r[0] {
				return true
			}
		}
		return false
	}

	for _, idx := range structuredMentionExtPattern.FindAllStringSubmatchIndex(prompt, -1) {
		rawType := prompt[idx[2]:idx[3]]
		id := strings.TrimSpace(prompt[idx[4]:idx[5]])
		label := strings.TrimSpace(prompt[idx[6]:idx[7]])
		kind := "image"
		switch rawType {
		case "motion", "video":
			kind = "video"
		case "voice", "audio":
			kind = "audio"
		}
		spans = append(spans, mentionSpanMatch{
			start: idx[0], end: idx[1], kind: kind, rawType: rawType,
			id: id, label: label, replaceStr: label, rawToken: prompt[idx[0]:idx[1]],
		})
		occupied = append(occupied, [2]int{idx[0], idx[1]})
	}

	for _, idx := range legacyAngleTagPattern.FindAllStringSubmatchIndex(prompt, -1) {
		if inOccupied(idx[0], idx[1]) {
			continue
		}
		tagWord := strings.ToLower(prompt[idx[2]:idx[3]])
		slotIdx, err := strconv.Atoi(prompt[idx[4]:idx[5]])
		if err != nil || slotIdx < 1 || slotIdx > 99 {
			continue
		}
		kind, label := "image", "Picture"
		if tagWord == "video" {
			kind, label = "video", "Video"
		} else if tagWord == "audio" {
			kind, label = "audio", "Audio"
		}
		rawTok := prompt[idx[0]:idx[1]]
		spans = append(spans, mentionSpanMatch{
			start: idx[0], end: idx[1], kind: kind, rawType: "tag_" + tagWord,
			label: fmt.Sprintf("%s %d", label, slotIdx),
			index: slotIdx, replaceStr: rawTok, rawToken: rawTok,
		})
		occupied = append(occupied, [2]int{idx[0], idx[1]})
	}

	for _, idx := range legacyAtSlotPattern.FindAllStringSubmatchIndex(prompt, -1) {
		if inOccupied(idx[0], idx[1]) {
			continue
		}
		if idx[0] > 0 {
			prevRune, _ := utf8.DecodeLastRuneInString(prompt[:idx[0]])
			if isASCIIWordOrDot(prevRune) {
				continue
			}
		}
		if idx[1] < len(prompt) {
			nextRune, size := utf8.DecodeRuneInString(prompt[idx[1]:])
			if isASCIIWordChar(nextRune) {
				continue
			}
			if nextRune == '.' && idx[1]+size < len(prompt) {
				afterDot, _ := utf8.DecodeRuneInString(prompt[idx[1]+size:])
				if isASCIIWordChar(afterDot) {
					continue
				}
			}
		}
		unit := prompt[idx[2]:idx[3]]
		slotIdx, err := strconv.Atoi(prompt[idx[4]:idx[5]])
		if err != nil || slotIdx < 1 || slotIdx > 99 {
			continue
		}
		kind, cleanWord := "image", fmt.Sprintf("图片%d", slotIdx)
		switch unit {
		case "视频":
			kind, cleanWord = "video", fmt.Sprintf("视频%d", slotIdx)
		case "音频":
			kind, cleanWord = "audio", fmt.Sprintf("音频%d", slotIdx)
		}
		spans = append(spans, mentionSpanMatch{
			start: idx[0], end: idx[1], kind: kind, rawType: "at_" + kind,
			label: cleanWord, index: slotIdx, replaceStr: cleanWord, rawToken: prompt[idx[0]:idx[1]],
		})
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i].start < spans[j].start })
	return spans
}

func resolveSlotAssetID(kind string, index int, slots *promptMentionSlots) string {
	if slots == nil || index < 1 {
		return ""
	}
	switch kind {
	case "image":
		if index <= len(slots.ImageIDs) {
			return strings.TrimSpace(slots.ImageIDs[index-1])
		}
	case "video":
		if index <= len(slots.VideoIDs) {
			return strings.TrimSpace(slots.VideoIDs[index-1])
		}
	case "audio":
		if index <= len(slots.AudioIDs) {
			return strings.TrimSpace(slots.AudioIDs[index-1])
		}
	}
	return ""
}

func appendResolvedByKind(res *promptMentionResult, ref resolvedMediaRef, fp *srvor.FilePart, seenIDs map[string]bool) {
	if fp != nil && len(fp.Data) > 0 {
		cp := *fp
		ref.FilePart = &cp
	}
	res.Detailed = append(res.Detailed, ref)
	dedupKey := ref.Kind + ":" + ref.ID
	if ref.ID == "" && ref.Index > 0 {
		dedupKey = fmt.Sprintf("%s:slot:%d", ref.Kind, ref.Index)
	}
	if seenIDs[dedupKey] {
		return
	}
	seenIDs[dedupKey] = true
	switch ref.Kind {
	case "image":
		res.Images = append(res.Images, ref)
		if ref.ID != "" {
			res.ImageIDs = append(res.ImageIDs, ref.ID)
		}
		if fp != nil && len(fp.Data) > 0 {
			res.ImageParts = append(res.ImageParts, *fp)
		}
	case "video":
		res.Videos = append(res.Videos, ref)
		if ref.ID != "" {
			res.VideoIDs = append(res.VideoIDs, ref.ID)
		}
		if fp != nil && len(fp.Data) > 0 {
			res.VideoParts = append(res.VideoParts, *fp)
		}
	case "audio":
		res.Audios = append(res.Audios, ref)
		if ref.ID != "" {
			res.AudioIDs = append(res.AudioIDs, ref.ID)
		}
		if fp != nil && len(fp.Data) > 0 {
			res.AudioParts = append(res.AudioParts, *fp)
		}
	}
}

// resolvePromptMentionsDetailed 同时兼容 @[type:id|label] 与 <Picture N>/@图片N/@图N/@视频N/@音频N，
// 精准返回清洗文本与图片、视频、音频分类引用列表而不误吞周边合法文本。
func resolvePromptMentionsDetailed(ctx context.Context, d *common.Deps, wsID, prompt string, slots *promptMentionSlots) promptMentionResult {
	spans := collectPromptMentionSpans(prompt)
	if len(spans) == 0 {
		return promptMentionResult{CleanPrompt: strings.TrimSpace(prompt)}
	}
	var b strings.Builder
	cursor := 0
	res := promptMentionResult{Refs: make([]mentionRef, 0, len(spans))}
	extraNotes := make([]string, 0, len(spans))
	seenRef := map[string]bool{}
	seenTyped := map[string]bool{}

	for _, sp := range spans {
		b.WriteString(prompt[cursor:sp.start])
		b.WriteString(sp.replaceStr)
		cursor = sp.end

		resolvedID := sp.id
		if resolvedID == "" && sp.index > 0 {
			resolvedID = resolveSlotAssetID(sp.kind, sp.index, slots)
		}
		if sp.rawType == "motion" && resolvedID != "" {
			if mAssetID := resolveMotionTemplateAssetID(ctx, d, wsID, resolvedID); mAssetID != "" {
				resolvedID = mAssetID
			}
		}

		refType := sp.rawType
		if strings.HasPrefix(refType, "tag_") || strings.HasPrefix(refType, "at_") {
			refType = sp.kind
		}
		res.Refs = append(res.Refs, mentionRef{Type: refType, ID: resolvedID, Label: sp.label})

		kind := sp.kind
		var loadedFP *srvor.FilePart
		loadKey := fmt.Sprintf("%s:%s:%d", sp.rawType, resolvedID, sp.index)
		if !seenRef[loadKey] {
			seenRef[loadKey] = true
			if sp.rawType == "character" {
				if fp, desc, err := loadCharacterImageAndDesc(ctx, d, wsID, resolvedID); err == nil {
					if len(fp.Data) > 0 {
						loadedFP = &fp
					}
					if desc != "" {
						extraNotes = append(extraNotes, fmt.Sprintf("[%s:%s]", sp.label, desc))
					}
				}
			} else if resolvedID != "" {
				if _, fname, mime, err := resolveAssetRecord(ctx, d, wsID, resolvedID); err == nil {
					if sp.rawType == "asset" {
						kind = detectAssetMediaKind(fname, mime)
					}
					if fp, _, rErr := loadAssetFilePart(ctx, d, wsID, resolvedID); rErr == nil && len(fp.Data) > 0 {
						loadedFP = &fp
					}
				} else if sp.rawType == "asset" || sp.rawType == "image" {
					if fp, desc, cErr := loadCharacterImageAndDesc(ctx, d, wsID, resolvedID); cErr == nil {
						if len(fp.Data) > 0 {
							loadedFP = &fp
						}
						if desc != "" {
							extraNotes = append(extraNotes, fmt.Sprintf("[%s:%s]", sp.label, desc))
						}
					}
				}
			}
		}
		appendResolvedByKind(&res, resolvedMediaRef{
			Kind: kind, RawType: sp.rawType, ID: resolvedID, Label: sp.label,
			Index: sp.index, AssetType: kind, RawToken: sp.rawToken,
		}, loadedFP, seenTyped)
	}
	b.WriteString(prompt[cursor:])
	cleanPrompt := strings.TrimSpace(b.String())
	if len(extraNotes) > 0 {
		cleanPrompt = cleanPrompt + " " + strings.Join(extraNotes, " ")
	}
	res.CleanPrompt = cleanPrompt
	return res
}

// resolvePromptMentions 解析提示词中的新旧 @ 引用，保持原有签名并仅返回图片字节列表避免音视频误入图像槽。
func resolvePromptMentions(ctx context.Context, d *common.Deps, wsID, prompt string) (string, []mentionRef, []srvor.FilePart) {
	res := resolvePromptMentionsDetailed(ctx, d, wsID, prompt, nil)
	return res.CleanPrompt, res.Refs, res.ImageParts
}

func loadGalleryImageFallback(ctx context.Context, d *common.Deps, charID string) (srvor.FilePart, string, error) {
	idx, err := loadReferenceGalleryIndex(d)
	if err != nil {
		return srvor.FilePart{}, "", err
	}
	spec, err := resolveRefGalleryImageSpec(d, idx, charID, "", "full")
	if err != nil {
		return srvor.FilePart{}, "", err
	}
	settings := common.LoadReferenceGallerySettings(ctx, d)
	ovs := common.LoadReferenceGalleryOverrides(ctx, d)
	en, nsfw := effectiveRefGovernance(spec.CanonicalID, spec.NsfwFlag, ovs)
	if !settings.Enabled || !en || (settings.HideSensitive && nsfw) {
		return srvor.FilePart{}, "", errors.New("参考图已被管理员停用或屏蔽")
	}
	raw, _, _, err := loadRefGalleryImageBytes(ctx, spec)
	if err != nil || len(raw) == 0 {
		return srvor.FilePart{}, "", fmt.Errorf("读取参考图失败: %w", err)
	}
	return srvor.FilePart{Filename: spec.Filename, Data: raw}, spec.Name, nil
}

// loadCharacterImageAndDesc 从数据库、本地种子角色库或 4,070 参考图库查找角色图与描述，用于 @character/@image 引用真实注入。
func loadCharacterImageAndDesc(ctx context.Context, d *common.Deps, wsID, charID string) (srvor.FilePart, string, error) {
	var imgPath, promptZH, linkedAssetID string
	if hasDB(d) {
		_ = d.DB.Pool.QueryRow(ctx, `
			SELECT COALESCE(image_path,''), COALESCE(prompt_zh,''), COALESCE(meta->>'asset_id','') FROM character_catalog
			WHERE (id=$1 OR code=$1 OR meta->>'asset_id'=$1) AND (workspace_id IS NULL OR workspace_id=$2)
			ORDER BY created_at DESC
			LIMIT 1
		`, charID, wsID).Scan(&imgPath, &promptZH, &linkedAssetID)
	} else {
		memPrivateChars.RLock()
		if it, ok := memPrivateChars.items[charID]; ok && (it.WorkspaceID == "" || it.WorkspaceID == wsID) {
			imgPath = it.ImagePath
			promptZH = it.PromptZH
			if aid, ok := it.Meta["asset_id"].(string); ok {
				linkedAssetID = aid
			}
		} else {
			for _, it := range memPrivateChars.items {
				if it.WorkspaceID != "" && it.WorkspaceID != wsID {
					continue
				}
				if aid, _ := it.Meta["asset_id"].(string); aid == charID || strings.EqualFold(it.Code, charID) {
					imgPath = it.ImagePath
					promptZH = it.PromptZH
					linkedAssetID = aid
					break
				}
			}
		}
		memPrivateChars.RUnlock()
	}
	if imgPath == "" && linkedAssetID == "" {
		for _, item := range loadSeedCharacterItems(d) {
			if strings.EqualFold(item.ID, charID) || strings.EqualFold(item.Code, charID) {
				imgPath = item.ImagePath
				promptZH = item.PromptZH
				break
			}
		}
	}
	if imgPath == "" && linkedAssetID == "" && promptZH == "" {
		if fp, desc, gErr := loadGalleryImageFallback(ctx, d, charID); gErr == nil && len(fp.Data) > 0 {
			return fp, desc, nil
		}
		return srvor.FilePart{}, "", errors.New("未找到对应角色")
	}
	if linkedAssetID == "" && strings.Contains(imgPath, "/api/v1/assets/") {
		rest := imgPath[strings.Index(imgPath, "/api/v1/assets/")+len("/api/v1/assets/"):]
		if slash := strings.IndexByte(rest, '/'); slash > 0 {
			linkedAssetID = rest[:slash]
		}
	}
	if linkedAssetID != "" {
		if fp, _, err := loadAssetFilePart(ctx, d, wsID, linkedAssetID); err == nil && len(fp.Data) > 0 {
			return fp, promptZH, nil
		}
	}
	if imgPath != "" {
		abs := resolveLocalAssetOrOutputPath(d, imgPath)
		if raw, err := os.ReadFile(abs); err == nil && len(raw) > 0 {
			return srvor.FilePart{Filename: filepath.Base(abs), Data: raw}, promptZH, nil
		}
	}
	return srvor.FilePart{}, promptZH, nil
}

func resolveLocalAssetOrOutputPath(d *common.Deps, relOrAbs string) string {
	p := strings.TrimSpace(relOrAbs)
	if filepath.IsAbs(p) {
		return p
	}
	if d != nil && d.Storage != nil {
		if abs, err := d.Storage.SafePath(p); err == nil {
			if _, err := os.Stat(abs); err == nil {
				return abs
			}
		}
	}
	root := resolveProjectRoot(d)
	cand := filepath.Join(root, filepath.Clean(p))
	if _, err := os.Stat(cand); err == nil {
		return cand
	}
	return cand
}
