package handlers_core

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/srvor"
)

const (
	maxChatAttachments    = 8
	maxInlineImageBytes   = 20 << 20
	maxInlineTextBytes    = 64 << 10
	maxUnderstandVidBytes = 64 << 20
)

type chatAttachment struct {
	AssetID  string `json:"asset_id"`
	ID       string `json:"id,omitempty"`
	Filename string `json:"filename,omitempty"`
	MimeType string `json:"mime_type,omitempty"`
	Type     string `json:"type,omitempty"`
	DataURL  string `json:"data_url,omitempty"`
	Text     string `json:"text,omitempty"`
}

func (a chatAttachment) resolvedID() string {
	if strings.TrimSpace(a.AssetID) != "" {
		return strings.TrimSpace(a.AssetID)
	}
	return strings.TrimSpace(a.ID)
}

// buildMultimodalUserContent 解析 ≤8 个附件：图片转 base64 image_url 走 Qwen3.8 VLM，
// 视频调 :29196/v1/media/understand 抽帧理解，文本文件直接安全注入上下文。
func buildMultimodalUserContent(ctx context.Context, d *common.Deps, workspaceID, userText string, atts []chatAttachment) (any, error) {
	if len(atts) > maxChatAttachments {
		return nil, fmt.Errorf("单条消息最多支持 %d 个附件", maxChatAttachments)
	}
	if len(atts) == 0 {
		return userText, nil
	}

	var textBlocks []string
	if strings.TrimSpace(userText) != "" {
		textBlocks = append(textBlocks, userText)
	}
	imageParts := make([]map[string]any, 0)

	for i, att := range atts {
		if strings.HasPrefix(att.DataURL, "data:image/") {
			imageParts = append(imageParts, map[string]any{
				"type":      "image_url",
				"image_url": map[string]string{"url": att.DataURL},
			})
			continue
		}
		if strings.TrimSpace(att.Text) != "" {
			name := att.Filename
			if name == "" {
				name = fmt.Sprintf("附件%d.txt", i+1)
			}
			textBlocks = append(textBlocks, fmt.Sprintf("[附件文本: %s]\n%s", name, truncateString(att.Text, maxInlineTextBytes)))
			continue
		}

		aid := att.resolvedID()
		if aid == "" || d.DB == nil || d.DB.Pool == nil || d.Storage == nil {
			continue
		}
		var filename, mimeType, relPath, assetType string
		if err := d.DB.Pool.QueryRow(ctx, `
			SELECT filename, mime_type, storage_path, asset_type FROM media_assets
			WHERE id=$1 AND workspace_id=$2 AND deleted_at IS NULL
		`, aid, workspaceID).Scan(&filename, &mimeType, &relPath, &assetType); err != nil {
			continue
		}
		absPath, err := d.Storage.SafePath(relPath)
		if err != nil {
			continue
		}

		switch {
		case assetType == "image" || strings.HasPrefix(strings.ToLower(mimeType), "image/"):
			raw, err := readFileLimited(absPath, maxInlineImageBytes)
			if err != nil {
				continue
			}
			if mimeType == "" || mimeType == "application/octet-stream" {
				mimeType = guessImageMime(filename)
			}
			dataURI := fmt.Sprintf("data:%s;base64,%s", mimeType, base64.StdEncoding.EncodeToString(raw))
			imageParts = append(imageParts, map[string]any{
				"type":      "image_url",
				"image_url": map[string]string{"url": dataURI},
			})

		case assetType == "video" || strings.HasPrefix(strings.ToLower(mimeType), "video/"):
			raw, err := readFileLimited(absPath, maxUnderstandVidBytes)
			if err != nil {
				textBlocks = append(textBlocks, fmt.Sprintf("[视频附件: %s]（文件超过抽帧上限，请优先精简后分析）", filename))
				continue
			}
			uCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
			res, uErr := d.SRVOR.UnderstandMedia(uCtx, srvor.FilePart{Filename: filename, Data: raw}, 8, "auto")
			cancel()
			if uErr != nil {
				textBlocks = append(textBlocks, fmt.Sprintf("[视频附件: %s]（视频视觉理解服务暂不可用: %v）", filename, uErr))
			} else {
				summaryBytes, _ := json.Marshal(res)
				textBlocks = append(textBlocks, fmt.Sprintf("[视频抽帧与语音理解结果: %s]\n%s", filename, truncateString(string(summaryBytes), 16000)))
			}

		default:
			if docText, note := extractDocumentAttachmentText(ctx, d, absPath, filename); docText != "" {
				textBlocks = append(textBlocks, fmt.Sprintf("[文档附件: %s]\n%s", filename, truncateString(docText, 24000)))
			} else if note != "" {
				textBlocks = append(textBlocks, fmt.Sprintf("[文档附件: %s]（%s）", filename, note))
			}
		}
	}

	mergedText := strings.Join(textBlocks, "\n\n")
	if len(imageParts) == 0 {
		return mergedText, nil
	}
	parts := make([]map[string]any, 0, len(imageParts)+1)
	if mergedText != "" {
		parts = append(parts, map[string]any{"type": "text", "text": mergedText})
	}
	parts = append(parts, imageParts...)
	return parts, nil
}

func readFileLimited(path string, limit int64) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.Size() > limit {
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		buf := make([]byte, limit)
		n, _ := f.Read(buf)
		return buf[:n], nil
	}
	return os.ReadFile(path)
}

func guessImageMime(filename string) string {
	switch strings.ToLower(filepath.Ext(filename)) {
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	default:
		return "image/png"
	}
}

func truncateString(s string, maxRunes int) string {
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes]) + "\n...(已截断)"
}

// extractDocumentAttachmentText 优先通过 media-worker /internal/v1/doc/extract-text 提取 PDF/Office/TXT 纯文本，
// 失败时回退纯 Go DOCX XML 与 UTF-8 文本安全嗅探，绝不将二进制乱码字节直接塞入 LLM Prompt。
func extractDocumentAttachmentText(ctx context.Context, d *common.Deps, absPath, filename string) (string, string) {
	if d != nil && d.Media != nil {
		dCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
		var out struct {
			Text string `json:"text"`
		}
		err := d.Media.CallJSON(dCtx, "/internal/v1/doc/extract-text", map[string]any{
			"input_path": absPath, "max_chars": 24000,
		}, &out)
		cancel()
		if err == nil && strings.TrimSpace(out.Text) != "" {
			return strings.TrimSpace(out.Text), ""
		}
	}
	ext := strings.ToLower(filepath.Ext(filename))
	if ext == ".docx" {
		if txt := extractDocxTextLocal(absPath); txt != "" {
			return txt, ""
		}
		return "", "DOCX 文档未提取到有效文本内容"
	}
	if ext == ".pdf" || ext == ".xlsx" || ext == ".pptx" || ext == ".doc" || ext == ".xls" {
		return "", fmt.Sprintf("当前环境未能解析 %s 二进制文档文本，请确认媒体侧车在线或转为 TXT/MD/DOCX 后重试", strings.ToUpper(strings.TrimPrefix(ext, ".")))
	}
	raw, err := readFileLimited(absPath, maxInlineTextBytes)
	if err != nil || len(raw) == 0 {
		return "", "文档读取失败或为空"
	}
	if bytes.IndexByte(raw[:min(len(raw), 4096)], 0) >= 0 || !utf8.Valid(raw) {
		return "", "检测到非纯文本二进制附件，已跳过直接注入以防上下文乱码"
	}
	return strings.TrimSpace(string(raw)), ""
}

func extractDocxTextLocal(absPath string) string {
	zr, err := zip.OpenReader(absPath)
	if err != nil {
		return ""
	}
	defer zr.Close()
	for _, f := range zr.File {
		if f.Name != "word/document.xml" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return ""
		}
		xmlBytes, _ := io.ReadAll(io.LimitReader(rc, 4<<20))
		_ = rc.Close()
		dec := xml.NewDecoder(bytes.NewReader(xmlBytes))
		var sb strings.Builder
		for {
			tok, err := dec.Token()
			if err != nil {
				break
			}
			switch t := tok.(type) {
			case xml.StartElement:
				if t.Name.Local == "p" && sb.Len() > 0 {
					sb.WriteByte('\n')
				}
			case xml.CharData:
				sb.Write(t)
			}
		}
		return strings.TrimSpace(sb.String())
	}
	return ""
}
