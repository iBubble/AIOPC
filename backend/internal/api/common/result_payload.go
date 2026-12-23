package common

import (
	"fmt"
	"strings"
)

var mediaURLKeys = []string{
	"video_url",
	"output_url",
	"media_url",
	"image_url",
	"url",
	"download_url",
	"preview_url",
}

// SanitizeResultPayload 递归清除历史任务载荷中的宿主机物理路径字段，
// 并将已失效或会过期的 /media/s/ 临时签名直链重写为永久鉴权资产接口。
func SanitizeResultPayload(in map[string]any, outputAssetID string) map[string]any {
	if len(in) == 0 {
		return map[string]any{}
	}
	cleaned, ok := sanitizePayloadValue(in).(map[string]any)
	if !ok {
		return map[string]any{}
	}
	topAssetID := strings.TrimSpace(outputAssetID)
	if topAssetID == "" {
		topAssetID = extractLocalAssetID(cleaned)
	}
	if topAssetID != "" {
		rewriteExpiredSignedURLs(cleaned, topAssetID)
	}
	return cleaned
}

func sanitizePayloadValue(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			if k == "abs_path" || k == "AbsPath" {
				continue
			}
			out[k] = sanitizePayloadValue(val)
		}
		if localID := extractLocalAssetID(out); localID != "" {
			rewriteExpiredSignedURLs(out, localID)
		} else {
			rewriteExpiredSignedURLs(out, "")
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = sanitizePayloadValue(item)
		}
		return out
	default:
		return v
	}
}

func extractLocalAssetID(m map[string]any) string {
	for _, k := range []string{"output_asset_id", "asset_id"} {
		if id := trimmedString(m, k); id != "" && !strings.HasPrefix(id, "tsk_") {
			return id
		}
	}
	id := trimmedString(m, "id")
	if id == "" || strings.HasPrefix(id, "tsk_") {
		return ""
	}
	if strings.HasPrefix(id, "ast_") {
		return id
	}
	// 仅当同时具备典型媒体资产元信息字段时，才将通用 id 视作资产 ID，避免误匹配业务记录主键
	for _, marker := range []string{"storage_path", "asset_type", "mime_type"} {
		if trimmedString(m, marker) != "" {
			return id
		}
	}
	return ""
}

func rewriteExpiredSignedURLs(m map[string]any, fallbackAssetID string) {
	if fallbackAssetID != "" {
		permURL := assetDownloadInlineURL(fallbackAssetID)
		for _, k := range mediaURLKeys {
			if raw := trimmedString(m, k); strings.Contains(raw, "/media/s/") {
				m[k] = permURL
			}
		}
		if raw := trimmedString(m, "thumbnail_url"); strings.Contains(raw, "/media/s/") {
			m["thumbnail_url"] = fmt.Sprintf("/api/v1/assets/%s/download?thumb=1&inline=1", fallbackAssetID)
		}
	}

	if rawAud := trimmedString(m, "audio_url"); strings.Contains(rawAud, "/media/s/") {
		if audID := trimmedString(m, "audio_asset_id"); audID != "" {
			m["audio_url"] = assetDownloadInlineURL(audID)
		} else if fallbackAssetID != "" && trimmedString(m, "video_url") == "" {
			m["audio_url"] = assetDownloadInlineURL(fallbackAssetID)
		}
	}

	if rawKf := trimmedString(m, "keyframe_2k_url"); strings.Contains(rawKf, "/media/s/") {
		if kfID := trimmedString(m, "keyframe_2k_asset_id"); kfID != "" {
			m["keyframe_2k_url"] = assetDownloadInlineURL(kfID)
		}
	}
}

func assetDownloadInlineURL(assetID string) string {
	return fmt.Sprintf("/api/v1/assets/%s/download?inline=1", assetID)
}

func trimmedString(m map[string]any, key string) string {
	s, ok := m[key].(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(s)
}
