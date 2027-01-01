package handlers_core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/jackc/pgx/v5/pgxpool"
)

type taskRetryRequest struct {
	Mode string `json:"mode"`
}

func parseRetryMode(r *http.Request) (string, error) {
	mode := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("mode")))
	if r.Body != nil {
		var req taskRetryRequest
		dec := json.NewDecoder(io.LimitReader(r.Body, 4096))
		if err := dec.Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			return "", fmt.Errorf("重试请求参数格式无效")
		}
		if strings.TrimSpace(req.Mode) != "" {
			mode = strings.ToLower(strings.TrimSpace(req.Mode))
		}
	}
	if mode == "" || mode == queue.RetryModeResume {
		return queue.RetryModeResume, nil
	}
	if mode == queue.RetryModeRestart {
		return queue.RetryModeRestart, nil
	}
	return "", fmt.Errorf("不支持的重试模式 %q，仅支持 resume 或 restart", mode)
}

func attachCheckpointsBatch(ctx context.Context, d *common.Deps, items []map[string]any) {
	if len(items) == 0 {
		return
	}
	segMap := map[string][]map[string]any{}
	if d != nil && d.DB != nil && d.DB.Pool != nil {
		ids := make([]string, 0, len(items))
		for _, item := range items {
			if id, ok := item["id"].(string); ok && id != "" {
				ids = append(ids, id)
			}
		}
		segMap = loadCompletedSegmentsMap(ctx, d.DB.Pool, ids)
	}
	for _, item := range items {
		id, _ := item["id"].(string)
		mod, _ := item["module"].(string)
		sub, _ := item["sub_mode"].(string)
		st, _ := item["status"].(string)
		prog, _ := item["progress"].(int)
		segIdx, _ := item["seg_idx"].(int)
		segTotal, _ := item["seg_total"].(int)
		outID, _ := item["output_asset_id"].(string)
		res, _ := item["result_payload"].(map[string]any)
		canHandler := d != nil && d.Queue != nil && d.Queue.HasRetryHandler(mod)
		item["checkpoint"] = buildCheckpointSummary(mod, sub, st, prog, segIdx, segTotal, outID, res, segMap[id], canHandler)
	}
}

func loadCompletedSegmentsMap(ctx context.Context, pool *pgxpool.Pool, taskIDs []string) map[string][]map[string]any {
	out := map[string][]map[string]any{}
	if pool == nil || len(taskIDs) == 0 {
		return out
	}
	rows, err := pool.Query(ctx, `
		SELECT task_id, seg_index, status, COALESCE(output_asset_id,''), COALESCE(prompt,''), COALESCE(meta,'{}'::jsonb)
		FROM task_segments
		WHERE task_id = ANY($1)
		ORDER BY task_id ASC, seg_index ASC
	`, taskIDs)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var tid, st, outID, prompt string
		var segIndex int
		var metaRaw []byte
		if rows.Scan(&tid, &segIndex, &st, &outID, &prompt, &metaRaw) != nil {
			continue
		}
		meta := map[string]any{}
		_ = json.Unmarshal(metaRaw, &meta)
		out[tid] = append(out[tid], map[string]any{
			"index":           segIndex,
			"status":          st,
			"output_asset_id": outID,
			"prompt":          prompt,
			"meta":            meta,
		})
	}
	return out
}

func buildCheckpointSummary(
	mod, sub, st string,
	prog, segIdx, segTotal int,
	outAssetID string,
	res map[string]any,
	segments []map[string]any,
	hasHandler bool,
) map[string]any {
	items := extractCheckpointItems(mod, sub, outAssetID, res, segments)
	completedSegs := 0
	for _, s := range segments {
		sst, _ := s["status"].(string)
		aid, _ := s["output_asset_id"].(string)
		if sst == queue.StatusCompleted || strings.TrimSpace(aid) != "" {
			completedSegs++
		}
	}
	completedCount := len(items)
	if completedSegs > completedCount {
		completedCount = completedSegs
	}
	totalCount := segTotal
	if totalCount <= 0 && len(segments) > 0 {
		totalCount = len(segments)
	}
	if totalCount <= 0 && res != nil {
		if shots, ok := res["shots"].([]any); ok && len(shots) > 0 {
			totalCount = len(shots)
		}
	}
	if totalCount < completedCount {
		totalCount = completedCount
	}
	isTerminalRetryable := st == queue.StatusFailed || st == queue.StatusCancelled
	canRestart := isTerminalRetryable && hasHandler
	hasPartialWork := completedCount > 0 || segIdx > 0 || prog > 0 || outAssetID != "" || len(segments) > 0
	canResume := isTerminalRetryable && hasHandler && hasPartialWork

	return map[string]any{
		"completed_count":      completedCount,
		"total_count":          totalCount,
		"unit":                 checkpointUnit(mod, sub),
		"can_resume":           canResume,
		"can_restart":          canRestart,
		"interrupted":          readBoolKey(res, "interrupted"),
		"interrupted_reason":   readStringKey(res, "interrupted_reason"),
		"recoverable_fault":    readBoolKey(res, "recoverable_fault"),
		"auto_resume_pending":  readBoolKey(res, "auto_resume_pending"),
		"auto_resume_attempts": readIntKey(res, "auto_resume_attempts"),
		"items":                items,
	}
}

func extractCheckpointItems(mod, sub, outAssetID string, res map[string]any, segments []map[string]any) []map[string]any {
	items := make([]map[string]any, 0)
	seen := map[string]bool{}
	seenIdx := map[int]bool{}
	appendItem := func(idx int, label, assetID, url, st, mediaType string) {
		if assetID == "" && url == "" {
			return
		}
		if url == "" && assetID != "" {
			url = fmt.Sprintf("/api/v1/assets/%s/download?inline=1", assetID)
		}
		if mediaType == "" {
			mediaType = inferCheckpointMediaType(mod, sub)
		}
		dedupKey := assetID
		if dedupKey == "" {
			dedupKey = url
		}
		if seen[dedupKey] {
			return
		}
		seen[dedupKey] = true
		if idx > 0 {
			seenIdx[idx] = true
		}
		items = append(items, map[string]any{
			"index":      idx,
			"label":      label,
			"asset_id":   assetID,
			"url":        url,
			"status":     st,
			"media_type": mediaType,
		})
	}
	if res != nil {
		for _, key := range []string{"completed_segments", "shots", "assets", "dimensions"} {
			rawList, ok := res[key].([]any)
			if !ok {
				continue
			}
			for i, raw := range rawList {
				m, ok := raw.(map[string]any)
				if !ok {
					continue
				}
				aid := firstNonEmpty(readStringKey(m, "asset_id"), readStringKey(m, "output_asset_id"), readStringKey(m, "id"))
				url := readStringKey(m, "url")
				idx := readIntKey(m, "index")
				if idx <= 0 {
					idx = readIntKey(m, "seg_index")
				}
				if idx <= 0 {
					idx = i + 1
				}
				st := firstNonEmpty(readStringKey(m, "status"), queue.StatusCompleted)
				if st != queue.StatusCompleted && aid == "" && url == "" {
					continue
				}
				label := firstNonEmpty(readStringKey(m, "label"), readStringKey(m, "title"), fmt.Sprintf("第 %d %s", idx, checkpointUnit(mod, sub)))
				appendItem(idx, label, aid, url, st, readStringKey(m, "media_type"))
			}
			if len(items) > 0 {
				break
			}
		}
		if len(items) == 0 {
			if kfID := readStringKey(res, "keyframe_asset_id"); kfID != "" {
				appendItem(1, "首帧关键帧", kfID, "", queue.StatusCompleted, "image")
			}
		}
	}
	for _, s := range segments {
		st, _ := s["status"].(string)
		aid := strings.TrimSpace(readStringKey(s, "output_asset_id"))
		idx, _ := s["index"].(int)
		if aid == "" || (idx > 0 && seenIdx[idx]) {
			continue
		}
		if st != queue.StatusCompleted && idx <= 0 {
			continue
		}
		appendItem(idx, fmt.Sprintf("第 %d %s", idx, checkpointUnit(mod, sub)), aid, "", queue.StatusCompleted, "")
	}
	if len(items) == 0 && outAssetID != "" {
		appendItem(1, "已产出结果", outAssetID, "", queue.StatusCompleted, "")
	}
	sort.SliceStable(items, func(i, j int) bool {
		return readIntKey(items[i], "index") < readIntKey(items[j], "index")
	})
	return items
}

func inferCheckpointMediaType(mod, sub string) string {
	switch mod {
	case "image", "ecommerce", "orbit_360":
		return "image"
	case "music":
		return "audio"
	case "analysis", "drama":
		if sub == "extract" {
			return "video"
		}
		return "video"
	default:
		return "video"
	}
}

func checkpointUnit(mod, sub string) string {
	switch {
	case mod == "image" && sub == "grid_storyboard":
		return "格"
	case mod == "image" || mod == "ecommerce" || mod == "orbit_360":
		return "张"
	case mod == "analysis" && sub == "extract":
		return "维"
	default:
		return "段"
	}
}

func readStringKey(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	if s, ok := m[key].(string); ok {
		return strings.TrimSpace(s)
	}
	return ""
}

func readBoolKey(m map[string]any, key string) bool {
	if m == nil {
		return false
	}
	b, _ := m[key].(bool)
	return b
}

func readIntKey(m map[string]any, key string) int {
	if m == nil {
		return 0
	}
	switch v := m[key].(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	default:
		return 0
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
