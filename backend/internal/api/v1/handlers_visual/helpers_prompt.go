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
	"strings"
	"time"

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

// resolvePromptMentions 解析提示词中的 @[character:id|label] / @[asset:id|label] 引用，
// 返回清洗后的自然提示词、引用列表、附加描述以及解析出的真实图像 FilePart。
func resolvePromptMentions(ctx context.Context, d *common.Deps, wsID, prompt string) (string, []mentionRef, []srvor.FilePart) {
	matches := mentionPattern.FindAllStringSubmatch(prompt, -1)
	if len(matches) == 0 {
		return strings.TrimSpace(prompt), nil, nil
	}
	refs := make([]mentionRef, 0, len(matches))
	parts := make([]srvor.FilePart, 0, len(matches))
	extraNotes := make([]string, 0, len(matches))
	seen := map[string]bool{}

	cleanPrompt := mentionPattern.ReplaceAllStringFunc(prompt, func(tok string) string {
		sub := mentionPattern.FindStringSubmatch(tok)
		if len(sub) != 4 {
			return tok
		}
		ref := mentionRef{Type: sub[1], ID: strings.TrimSpace(sub[2]), Label: strings.TrimSpace(sub[3])}
		refs = append(refs, ref)
		key := ref.Type + ":" + ref.ID
		if !seen[key] {
			seen[key] = true
			switch ref.Type {
			case "asset":
				if fp, _, err := loadAssetFilePart(ctx, d, wsID, ref.ID); err == nil {
					parts = append(parts, fp)
				}
			case "character":
				if fp, desc, err := loadCharacterImageAndDesc(ctx, d, wsID, ref.ID); err == nil {
					if len(fp.Data) > 0 {
						parts = append(parts, fp)
					}
					if desc != "" {
						extraNotes = append(extraNotes, fmt.Sprintf("[%s:%s]", ref.Label, desc))
					}
				}
			}
		}
		return ref.Label
	})
	cleanPrompt = strings.TrimSpace(cleanPrompt)
	if len(extraNotes) > 0 {
		cleanPrompt = cleanPrompt + " " + strings.Join(extraNotes, " ")
	}
	return cleanPrompt, refs, parts
}

// loadCharacterImageAndDesc 从数据库或本地种子角色库查找角色图与描述，用于 @character 引用真实注入。
func loadCharacterImageAndDesc(ctx context.Context, d *common.Deps, wsID, charID string) (srvor.FilePart, string, error) {
	var imgPath, promptZH, linkedAssetID string
	if hasDB(d) {
		_ = d.DB.Pool.QueryRow(ctx, `
			SELECT COALESCE(image_path,''), COALESCE(prompt_zh,''), COALESCE(asset_id,'') FROM character_catalog
			WHERE (id=$1 OR code=$1) AND (workspace_id IS NULL OR workspace_id=$2)
			LIMIT 1
		`, charID, wsID).Scan(&imgPath, &promptZH, &linkedAssetID)
	} else {
		memPrivateChars.RLock()
		if it, ok := memPrivateChars.items[charID]; ok && (it.WorkspaceID == "" || it.WorkspaceID == wsID) {
			imgPath = it.ImagePath
			promptZH = it.PromptZH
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
		return srvor.FilePart{}, "", errors.New("未找到对应角色")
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
