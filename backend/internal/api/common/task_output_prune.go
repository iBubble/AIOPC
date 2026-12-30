package common

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

var assetDownloadPathPattern = regexp.MustCompile(`/api/v1/assets/([^/?#]+)/download`)

// ExtractAssetIDFromURLString 从 /api/v1/assets/{id}/download 路径中提取资产 ID。
func ExtractAssetIDFromURLString(raw string) string {
	m := assetDownloadPathPattern.FindStringSubmatch(strings.TrimSpace(raw))
	if len(m) < 2 {
		return ""
	}
	unescaped, err := url.PathUnescape(m[1])
	if err != nil {
		return strings.TrimSpace(m[1])
	}
	return strings.TrimSpace(unescaped)
}

// ExtractAssetIDFromEntry 从任务输出或电商槽位条目中解析关联资产 ID。
func ExtractAssetIDFromEntry(entry any) string {
	switch v := entry.(type) {
	case string:
		return ExtractAssetIDFromURLString(v)
	case map[string]any:
		for _, k := range []string{"id", "asset_id"} {
			if raw, ok := v[k].(string); ok {
				id := strings.TrimSpace(raw)
				if id != "" && !strings.HasPrefix(id, "tsk_") {
					return id
				}
			}
		}
		for _, k := range []string{"url", "asset_url", "output_url", "image_url", "download_url"} {
			if raw, ok := v[k].(string); ok {
				if id := ExtractAssetIDFromURLString(raw); id != "" {
					return id
				}
			}
		}
	}
	return ""
}

// ExtractAssetURLFromEntry 从任务输出条目中提取可用的静态或永久鉴权 URL。
func ExtractAssetURLFromEntry(entry any) string {
	if id := ExtractAssetIDFromEntry(entry); id != "" {
		if m, ok := entry.(map[string]any); ok {
			for _, k := range []string{"url", "asset_url", "output_url", "image_url", "download_url"} {
				if raw, ok := m[k].(string); ok {
					u := strings.TrimSpace(raw)
					if u != "" && !strings.Contains(u, "/media/s/") {
						return u
					}
				}
			}
		}
		return fmt.Sprintf("/api/v1/assets/%s/download?inline=1", url.PathEscape(id))
	}
	switch v := entry.(type) {
	case string:
		return strings.TrimSpace(v)
	case map[string]any:
		for _, k := range []string{"url", "asset_url", "output_url", "image_url", "download_url"} {
			if raw, ok := v[k].(string); ok {
				if u := strings.TrimSpace(raw); u != "" {
					return u
				}
			}
		}
	}
	return ""
}

func clonePayloadMap(in map[string]any) map[string]any {
	if len(in) == 0 {
		return map[string]any{}
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		if s, ok := v.([]any); ok {
			cp := make([]any, len(s))
			copy(cp, s)
			out[k] = cp
			continue
		}
		out[k] = v
	}
	return out
}

// PruneTaskOutputAsset 从任务结果载荷中移除指定的单张输出图片，并返回剩余数量与更新后的 output_asset_id。
func PruneTaskOutputAsset(
	payload map[string]any,
	currentOutAssetID string,
	targetAssetID string,
	targetIndex int,
) (nextPayload map[string]any, nextOutAssetID string, removedAssetID string, remainingCount int, matched bool) {
	nextPayload = clonePayloadMap(payload)
	currentOutAssetID = strings.TrimSpace(currentOutAssetID)
	targetAssetID = strings.TrimSpace(targetAssetID)

	var listKey string
	var list []any
	for _, key := range []string{"assets", "images"} {
		if raw, ok := nextPayload[key].([]any); ok && len(raw) > 0 {
			listKey = key
			list = raw
			break
		}
	}

	if listKey == "" {
		singleID := currentOutAssetID
		if singleID == "" {
			singleID = ExtractAssetIDFromEntry(nextPayload)
		}
		if (targetAssetID != "" && targetAssetID == singleID) || (targetAssetID == "" && targetIndex == 0) {
			return nextPayload, "", singleID, 0, true
		}
		return nextPayload, currentOutAssetID, "", 0, false
	}

	matchIdx := -1
	hasAnyID := false
	for i, entry := range list {
		eid := ExtractAssetIDFromEntry(entry)
		if eid != "" {
			hasAnyID = true
		}
		if targetAssetID != "" && eid == targetAssetID && matchIdx < 0 {
			matchIdx = i
		}
	}
	if matchIdx < 0 {
		if (targetAssetID == "" || !hasAnyID) && targetIndex >= 0 && targetIndex < len(list) {
			matchIdx = targetIndex
		} else {
			return nextPayload, currentOutAssetID, "", len(list), false
		}
	}

	removedAssetID = ExtractAssetIDFromEntry(list[matchIdx])
	if removedAssetID == "" && len(list) == 1 {
		removedAssetID = currentOutAssetID
	}

	remaining := make([]any, 0, len(list)-1)
	remaining = append(remaining, list[:matchIdx]...)
	remaining = append(remaining, list[matchIdx+1:]...)
	if len(remaining) == 0 {
		delete(nextPayload, listKey)
		return nextPayload, "", removedAssetID, 0, true
	}

	nextPayload[listKey] = remaining
	keepCurrent := false
	if currentOutAssetID != "" && currentOutAssetID != removedAssetID {
		for _, item := range remaining {
			if ExtractAssetIDFromEntry(item) == currentOutAssetID {
				keepCurrent = true
				break
			}
		}
	}
	if keepCurrent {
		nextOutAssetID = currentOutAssetID
	} else {
		for _, item := range remaining {
			if id := ExtractAssetIDFromEntry(item); id != "" {
				nextOutAssetID = id
				break
			}
		}
	}

	if _, hasOutURL := nextPayload["output_url"]; hasOutURL {
		if nextOutAssetID != "" {
			nextPayload["output_url"] = fmt.Sprintf("/api/v1/assets/%s/download?inline=1", url.PathEscape(nextOutAssetID))
		} else if firstURL := ExtractAssetURLFromEntry(remaining[0]); firstURL != "" {
			nextPayload["output_url"] = firstURL
		} else {
			delete(nextPayload, "output_url")
		}
	}
	if _, hasOutID := nextPayload["output_asset_id"]; hasOutID {
		if nextOutAssetID != "" {
			nextPayload["output_asset_id"] = nextOutAssetID
		} else {
			delete(nextPayload, "output_asset_id")
		}
	}
	return nextPayload, nextOutAssetID, removedAssetID, len(remaining), true
}

// PruneEcommerceProjectSlots 从电商套图项目 slots 中移除关联 targetAssetID 的槽位，并统计剩余有效/进行中槽位数。
func PruneEcommerceProjectSlots(slots []map[string]any, targetAssetID string) (nextSlots []map[string]any, remainingActive int, changed bool) {
	targetAssetID = strings.TrimSpace(targetAssetID)
	nextSlots = make([]map[string]any, 0, len(slots))
	for _, slot := range slots {
		if slot == nil {
			continue
		}
		if targetAssetID != "" && ExtractAssetIDFromEntry(slot) == targetAssetID {
			changed = true
			continue
		}
		nextSlots = append(nextSlots, slot)
		if isActiveEcommerceSlot(slot) {
			remainingActive++
		}
	}
	return nextSlots, remainingActive, changed
}

func isActiveEcommerceSlot(slot map[string]any) bool {
	if ExtractAssetIDFromEntry(slot) != "" || ExtractAssetURLFromEntry(slot) != "" {
		return true
	}
	st, _ := slot["status"].(string)
	switch strings.ToLower(strings.TrimSpace(st)) {
	case "completed", "queued", "running":
		return true
	default:
		return false
	}
}
