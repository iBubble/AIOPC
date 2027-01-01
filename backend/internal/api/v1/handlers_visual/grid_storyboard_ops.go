package handlers_visual

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/srvor"
	"github.com/go-chi/chi/v5"
)

func recordGridMetaEntry(d *common.Deps, wsID, userID string, saved *savedAsset, extraMeta map[string]any) {
	if saved == nil {
		return
	}
	cp := map[string]any{}
	for k, v := range extraMeta {
		cp[k] = v
	}
	memGridMetaStore.Lock()
	defer memGridMetaStore.Unlock()
	if _, exists := memGridMetaStore.items[saved.ID]; !exists {
		memGridMetaStore.order = append([]string{saved.ID}, memGridMetaStore.order...)
	}
	now := time.Now()
	memGridMetaStore.items[saved.ID] = &memGridAssetRecord{
		ID:          saved.ID,
		WorkspaceID: wsID,
		UserID:      userID,
		AssetType:   saved.AssetType,
		SourceTag:   saved.SourceTag,
		Filename:    saved.Filename,
		MimeType:    saved.MimeType,
		FileSize:    saved.FileSize,
		AbsPath:     saved.AbsPath,
		Width:       saved.Width,
		Height:      saved.Height,
		URL:         saved.SignedURL,
		Meta:        cp,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
}

func loadWorkspaceImageWithMeta(ctx context.Context, d *common.Deps, wsID, assetID string) (*memGridAssetRecord, error) {
	assetID = strings.TrimSpace(assetID)
	if assetID == "" {
		return nil, fmt.Errorf("资产 ID 不能为空")
	}
	if hasDB(d) {
		var rec memGridAssetRecord
		var storagePath string
		var metaRaw []byte
		err := d.DB.Pool.QueryRow(ctx, `
			SELECT id, workspace_id, user_id, asset_type, source_tag, filename, mime_type,
			       file_size, storage_path, width, height, meta, created_at, updated_at
			FROM media_assets
			WHERE id=$1 AND workspace_id=$2 AND deleted_at IS NULL
		`, assetID, wsID).Scan(
			&rec.ID, &rec.WorkspaceID, &rec.UserID, &rec.AssetType, &rec.SourceTag,
			&rec.Filename, &rec.MimeType, &rec.FileSize, &storagePath,
			&rec.Width, &rec.Height, &metaRaw, &rec.CreatedAt, &rec.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("未找到工作空间内资产 %s: %w", assetID, err)
		}
		absPath, err := d.Storage.SafePath(storagePath)
		if err != nil {
			return nil, err
		}
		rec.AbsPath = absPath
		rec.URL = fmt.Sprintf("/api/v1/assets/%s/download?inline=1", rec.ID)
		rec.Meta = map[string]any{}
		_ = json.Unmarshal(metaRaw, &rec.Meta)
		return &rec, nil
	}

	memGridMetaStore.RLock()
	if hit, ok := memGridMetaStore.items[assetID]; ok && (hit.WorkspaceID == "" || hit.WorkspaceID == wsID) {
		cp := *hit
		cp.Meta = map[string]any{}
		for k, v := range hit.Meta {
			cp.Meta[k] = v
		}
		memGridMetaStore.RUnlock()
		return &cp, nil
	}
	memGridMetaStore.RUnlock()

	absPath, filename, mime, err := resolveAssetRecord(ctx, d, wsID, assetID)
	if err != nil {
		return nil, err
	}
	st, _ := os.Stat(absPath)
	size := int64(0)
	if st != nil {
		size = st.Size()
	}
	return &memGridAssetRecord{
		ID:          assetID,
		WorkspaceID: wsID,
		AssetType:   "image",
		SourceTag:   "upload",
		Filename:    filename,
		MimeType:    mime,
		FileSize:    size,
		AbsPath:     absPath,
		URL:         fmt.Sprintf("/api/v1/assets/%s/download?inline=1", assetID),
		Meta:        map[string]any{},
		CreatedAt:   time.Now(),
	}, nil
}

var gridSheetMutationMu struct {
	sync.Mutex
	locks map[string]*sync.Mutex
}

func getGridSheetMutationLock(assetID string) *sync.Mutex {
	gridSheetMutationMu.Lock()
	defer gridSheetMutationMu.Unlock()
	if gridSheetMutationMu.locks == nil {
		gridSheetMutationMu.locks = map[string]*sync.Mutex{}
	}
	m := gridSheetMutationMu.locks[assetID]
	if m == nil {
		m = &sync.Mutex{}
		gridSheetMutationMu.locks[assetID] = m
	}
	return m
}

// writeGridFileAtomically 使用随机唯一临时文件名原子写入并替换目标整图，彻底消除固定 .tmp 路径并发冲突。
func writeGridFileAtomically(absPath string, data []byte) error {
	dir := filepath.Dir(absPath)
	base := filepath.Base(absPath)
	tmpFile, err := os.CreateTemp(dir, base+".*.tmp")
	if err != nil {
		return fmt.Errorf("创建整图临时文件失败: %w", err)
	}
	tmpPath := tmpFile.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmpFile.Write(data); err != nil {
		_ = tmpFile.Close()
		return fmt.Errorf("写入整图临时文件失败: %w", err)
	}
	if err := tmpFile.Chmod(0o644); err != nil {
		_ = tmpFile.Close()
		return fmt.Errorf("设置整图权限失败: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		return fmt.Errorf("关闭整图临时文件失败: %w", err)
	}
	if err := os.Rename(tmpPath, absPath); err != nil {
		return fmt.Errorf("覆盖原整图文件失败: %w", err)
	}
	cleanup = false
	return nil
}

func updateGridAssetInStore(ctx context.Context, d *common.Deps, wsID, assetID string, meta map[string]any, absPath string, newBytes []byte, width, height int) error {
	if hasDB(d) {
		if len(newBytes) > 0 && absPath != "" {
			if err := writeGridFileAtomically(absPath, newBytes); err != nil {
				return err
			}
			if d.Storage != nil {
				_ = os.Remove(d.Storage.ThumbnailPath(assetID))
				_, _ = d.Storage.EnsureImageThumbnail(absPath, 480)
			}
		}
		metaBytes, _ := json.Marshal(meta)
		if len(newBytes) > 0 {
			sum := sha256.Sum256(newBytes)
			sha := hex.EncodeToString(sum[:])
			_, err := d.DB.Pool.Exec(ctx, `
				UPDATE media_assets
				SET file_size=$1, width=$2, height=$3, checksum_sha256=$4, thumbnail_path='', meta=$5::jsonb, updated_at=NOW()
				WHERE id=$6 AND workspace_id=$7 AND deleted_at IS NULL
			`, int64(len(newBytes)), width, height, sha, string(metaBytes), assetID, wsID)
			return err
		}
		_, err := d.DB.Pool.Exec(ctx, `
			UPDATE media_assets
			SET meta=$1::jsonb, updated_at=NOW()
			WHERE id=$2 AND workspace_id=$3 AND deleted_at IS NULL
		`, string(metaBytes), assetID, wsID)
		return err
	}

	if len(newBytes) > 0 && absPath != "" {
		if err := writeGridFileAtomically(absPath, newBytes); err != nil {
			return err
		}
	}
	memGridMetaStore.Lock()
	defer memGridMetaStore.Unlock()
	if rec, ok := memGridMetaStore.items[assetID]; ok {
		cp := map[string]any{}
		for k, v := range meta {
			cp[k] = v
		}
		rec.Meta = cp
		rec.UpdatedAt = time.Now()
		if len(newBytes) > 0 {
			rec.FileSize = int64(len(newBytes))
			rec.Width = width
			rec.Height = height
		}
	}
	return nil
}

func parseShotsFromMeta(meta map[string]any) []gridStoryboardShotMeta {
	if len(meta) == 0 {
		return nil
	}
	raw, ok := meta["shots"]
	if !ok || raw == nil {
		return nil
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return nil
	}
	var out []gridStoryboardShotMeta
	if json.Unmarshal(b, &out) != nil {
		return nil
	}
	for i := range out {
		if out[i].Index <= 0 {
			out[i].Index = i + 1
		}
		if out[i].AssetID != "" && out[i].URL == "" {
			out[i].URL = fmt.Sprintf("/api/v1/assets/%s/download?inline=1", out[i].AssetID)
		}
	}
	return out
}

func parseVisualLockFromMeta(meta map[string]any) gridVisualLock {
	if len(meta) == 0 {
		return gridVisualLock{}
	}
	var out gridVisualLock
	if raw, ok := meta["visual_lock"]; ok && raw != nil {
		if b, err := json.Marshal(raw); err == nil {
			_ = json.Unmarshal(b, &out)
		}
	}
	return out
}

func parseStringSliceFromMeta(meta map[string]any, key string) []string {
	if len(meta) == 0 {
		return nil
	}
	raw, ok := meta[key]
	if !ok || raw == nil {
		return nil
	}
	if b, err := json.Marshal(raw); err == nil {
		var out []string
		if json.Unmarshal(b, &out) == nil {
			return out
		}
	}
	return nil
}

func resolveGridUpdatedAtMs(rec *memGridAssetRecord) int64 {
	if rec == nil {
		return 0
	}
	if v := toInt64(rec.Meta["updated_at"]); v > 0 {
		return v
	}
	if !rec.UpdatedAt.IsZero() {
		return rec.UpdatedAt.UnixMilli()
	}
	if !rec.CreatedAt.IsZero() {
		return rec.CreatedAt.UnixMilli()
	}
	return 0
}

func appendVersionQuery(rawURL string, ver int64) string {
	u := strings.TrimSpace(rawURL)
	if u == "" || ver <= 0 || strings.Contains(u, "?v=") || strings.Contains(u, "&v=") {
		return u
	}
	sep := "?"
	if strings.Contains(u, "?") {
		sep = "&"
	}
	return fmt.Sprintf("%s%sv=%d", u, sep, ver)
}

func buildGridLibraryItem(rec *memGridAssetRecord) map[string]any {
	shots := parseShotsFromMeta(rec.Meta)
	gridCnt := toInt(rec.Meta["grid_count"])
	isSheet := rec.SourceTag == "grid_storyboard" || firstNonEmptyStr(rec.Meta, "kind") == "grid_storyboard_sheet"
	title := firstNonEmptyStr(rec.Meta, "title")
	if title == "" {
		title = rec.Filename
	}
	storyPrompt := firstNonEmptyStr(rec.Meta, "story_prompt", "prompt")
	verMs := resolveGridUpdatedAtMs(rec)
	thumbURL := appendVersionQuery(fmt.Sprintf("/api/v1/assets/%s/download?thumb=1&inline=1", rec.ID), verMs)
	visualLock := parseVisualLockFromMeta(rec.Meta)
	anchorOn := true
	if b, ok := rec.Meta["consistency_anchor"].(bool); ok {
		anchorOn = b
	}
	genStartedAt := parseMetaTime(rec.Meta, "generation_started_at", "started_at")
	genFinishedAt := parseMetaTime(rec.Meta, "generation_finished_at", "finished_at")
	genDurMs := toInt64(rec.Meta["generation_duration_ms"])
	item := map[string]any{
		"id":                       rec.ID,
		"filename":                 rec.Filename,
		"url":                      appendVersionQuery(rec.URL, verMs),
		"thumbnail_url":            thumbURL,
		"width":                    rec.Width,
		"height":                   rec.Height,
		"source_tag":               rec.SourceTag,
		"created_at":               rec.CreatedAt,
		"updated_at":               verMs,
		"is_storyboard_sheet":      isSheet,
		"grid_count":               gridCnt,
		"aspect_ratio":             firstNonEmptyStr(rec.Meta, "aspect_ratio"),
		"title":                    title,
		"story_prompt":             storyPrompt,
		"style_bible":              firstNonEmptyStr(rec.Meta, "style_bible"),
		"art_style":                fallbackStr(firstNonEmptyStr(rec.Meta, "art_style"), visualLock.ArtStyle),
		"visual_lock":              visualLock,
		"reference_asset_ids":      parseStringSliceFromMeta(rec.Meta, "reference_asset_ids"),
		"consistency_anchor":       anchorOn,
		"layout_mode":              fallbackStr(firstNonEmptyStr(rec.Meta, "layout_mode"), "seamless"),
		"recommended_duration_sec": toInt(rec.Meta["recommended_duration_sec"]),
		"shots_count":              len(shots),
		"shots":                    shots,
	}
	if genStartedAt != nil {
		item["started_at"] = genStartedAt
	}
	if genFinishedAt != nil {
		item["finished_at"] = genFinishedAt
	}
	if genDurMs > 0 {
		item["generation_duration_ms"] = genDurMs
	}
	return item
}

// enrichGridLibraryTimingFromTasks 对历史缺少 meta 计时的宫格整图按 meta.task_id 批量反查 generation_tasks 补齐。
func enrichGridLibraryTimingFromTasks(ctx context.Context, d *common.Deps, wsID string, recs []*memGridAssetRecord, items []map[string]any) {
	if !hasDB(d) || len(recs) == 0 {
		return
	}
	taskIDSet := make(map[string]struct{})
	needIdx := make([]int, 0)
	for i, rec := range recs {
		if items[i]["started_at"] != nil {
			continue
		}
		if tid := firstNonEmptyStr(rec.Meta, "task_id"); tid != "" {
			taskIDSet[tid] = struct{}{}
			needIdx = append(needIdx, i)
		}
	}
	if len(needIdx) == 0 {
		return
	}
	taskIDs := make([]string, 0, len(taskIDSet))
	for tid := range taskIDSet {
		taskIDs = append(taskIDs, tid)
	}
	rows, err := d.DB.Pool.Query(ctx, `
		SELECT id, status, started_at, finished_at, active_started_at, COALESCE(active_duration_ms, 0)
		FROM generation_tasks
		WHERE workspace_id=$1 AND id = ANY($2)
	`, wsID, taskIDs)
	if err != nil {
		return
	}
	defer rows.Close()
	type taskTiming struct {
		startedAt  *time.Time
		finishedAt *time.Time
		durMs      int64
	}
	byID := make(map[string]taskTiming, len(taskIDs))
	now := time.Now()
	for rows.Next() {
		var id, st string
		var sAt, fAt, aAt *time.Time
		var aDur int64
		if rows.Scan(&id, &st, &sAt, &fAt, &aAt, &aDur) == nil {
			byID[id] = taskTiming{
				startedAt:  sAt,
				finishedAt: fAt,
				durMs:      queue.ComputeGenerationDurationMs(st, aDur, aAt, now),
			}
		}
	}
	for _, i := range needIdx {
		tid := firstNonEmptyStr(recs[i].Meta, "task_id")
		t, ok := byID[tid]
		if !ok {
			continue
		}
		if t.startedAt != nil {
			items[i]["started_at"] = t.startedAt
		}
		if t.finishedAt != nil {
			items[i]["finished_at"] = t.finishedAt
		}
		if t.durMs > 0 {
			items[i]["generation_duration_ms"] = t.durMs
		}
	}
}

func parseMetaTime(meta map[string]any, keys ...string) *time.Time {
	if len(meta) == 0 {
		return nil
	}
	for _, k := range keys {
		raw, ok := meta[k]
		if !ok || raw == nil {
			continue
		}
		if s, okStr := raw.(string); okStr {
			s = strings.TrimSpace(s)
			if s == "" {
				continue
			}
			for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
				if t, err := time.Parse(layout, s); err == nil {
					return &t
				}
			}
		}
	}
	return nil
}

func handleGridStoryboardLibrary(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		q := strings.TrimSpace(r.URL.Query().Get("q"))
		includeAll := r.URL.Query().Get("include_all") == "1" || strings.EqualFold(r.URL.Query().Get("include_all"), "true")
		page, pageSize := common.ParsePagination(r)
		if hasDB(d) {
			where := []string{
				"workspace_id=$1", "deleted_at IS NULL", "asset_type='image'",
				"source_tag NOT IN ('grid_storyboard_cell','grid_storyboard_anchor','upscale_pending','upscale_rejected')",
			}
			args := []any{claims.WorkspaceID}
			idx := 2
			if !includeAll {
				where = append(where, "source_tag='grid_storyboard'")
			}
			if q != "" {
				where = append(where, fmt.Sprintf("(id ILIKE $%d OR filename ILIKE $%d OR COALESCE(meta->>'title','') ILIKE $%d OR COALESCE(meta->>'story_prompt','') ILIKE $%d)", idx, idx, idx, idx))
				args = append(args, "%"+q+"%")
				idx++
			}
			cond := strings.Join(where, " AND ")
			var total int64
			if err := d.DB.Pool.QueryRow(r.Context(), "SELECT COUNT(*) FROM media_assets WHERE "+cond, args...).Scan(&total); err != nil {
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, "统计宫格分镜素材总数失败")
				return
			}
			queryArgs := append(append([]any{}, args...), pageSize, (page-1)*pageSize)
			query := fmt.Sprintf(`
				SELECT id, workspace_id, user_id, asset_type, source_tag, filename, mime_type,
				       file_size, width, height, meta, created_at, updated_at
				FROM media_assets WHERE %s
				ORDER BY (source_tag='grid_storyboard') DESC, created_at DESC
				LIMIT $%d OFFSET $%d
			`, cond, idx, idx+1)
			rows, err := d.DB.Pool.Query(r.Context(), query, queryArgs...)
			if err != nil {
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询宫格分镜素材库失败")
				return
			}
			defer rows.Close()
			items := make([]map[string]any, 0, pageSize)
			recs := make([]*memGridAssetRecord, 0, pageSize)
			for rows.Next() {
				var rec memGridAssetRecord
				var metaRaw []byte
				if err := rows.Scan(&rec.ID, &rec.WorkspaceID, &rec.UserID, &rec.AssetType, &rec.SourceTag, &rec.Filename, &rec.MimeType, &rec.FileSize, &rec.Width, &rec.Height, &metaRaw, &rec.CreatedAt, &rec.UpdatedAt); err == nil {
					rec.URL = fmt.Sprintf("/api/v1/assets/%s/download?inline=1", rec.ID)
					rec.Meta = map[string]any{}
					_ = json.Unmarshal(metaRaw, &rec.Meta)
					items = append(items, buildGridLibraryItem(&rec))
					recs = append(recs, &rec)
				}
			}
			enrichGridLibraryTimingFromTasks(r.Context(), d, claims.WorkspaceID, recs, items)
			common.OK(w, common.PageData{Items: items, Total: total, Page: page, PageSize: pageSize})
			return
		}

		records := make([]*memGridAssetRecord, 0)
		seenMem := map[string]bool{}
		memGridMetaStore.RLock()
		for _, id := range memGridMetaStore.order {
			rec := memGridMetaStore.items[id]
			if rec == nil || rec.WorkspaceID != claims.WorkspaceID || rec.SourceTag == "grid_storyboard_cell" || rec.SourceTag == "grid_storyboard_anchor" {
				continue
			}
			if !includeAll && rec.SourceTag != "grid_storyboard" {
				continue
			}
			if q != "" && !strings.Contains(strings.ToLower(rec.ID+" "+rec.Filename+" "+firstNonEmptyStr(rec.Meta, "title", "story_prompt")), strings.ToLower(q)) {
				continue
			}
			seenMem[id] = true
			records = append(records, rec)
		}
		memGridMetaStore.RUnlock()
		if includeAll {
			memAssetIndex.RLock()
			for id, entry := range memAssetIndex.items {
				if seenMem[id] || (entry.WorkspaceID != "" && entry.WorkspaceID != claims.WorkspaceID) {
					continue
				}
				if !strings.HasPrefix(strings.ToLower(entry.MimeType), "image/") || entry.SourceTag == "grid_storyboard_cell" || entry.SourceTag == "grid_storyboard_anchor" {
					continue
				}
				if q != "" && !strings.Contains(strings.ToLower(id+" "+entry.Filename), strings.ToLower(q)) {
					continue
				}
				records = append(records, &memGridAssetRecord{
					ID: id, WorkspaceID: claims.WorkspaceID, AssetType: "image", SourceTag: entry.SourceTag,
					Filename: entry.Filename, MimeType: entry.MimeType, AbsPath: entry.AbsPath,
					URL: fmt.Sprintf("/api/v1/assets/%s/download?inline=1", id), Meta: map[string]any{}, CreatedAt: time.Now(),
				})
			}
			memAssetIndex.RUnlock()
		}
		sort.SliceStable(records, func(i, j int) bool {
			si := records[i].SourceTag == "grid_storyboard"
			sj := records[j].SourceTag == "grid_storyboard"
			if si != sj {
				return si
			}
			return records[i].CreatedAt.After(records[j].CreatedAt)
		})

		total := int64(len(records))
		start := (page - 1) * pageSize
		if start > len(records) {
			start = len(records)
		}
		end := min(len(records), start+pageSize)
		items := make([]map[string]any, 0, end-start)
		for _, rec := range records[start:end] {
			items = append(items, buildGridLibraryItem(rec))
		}
		common.OK(w, common.PageData{Items: items, Total: total, Page: page, PageSize: pageSize})
	}
}

func handleGridStoryboardRegenerateCell(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		assetID := strings.TrimSpace(chi.URLParam(r, "asset_id"))
		var req struct {
			ShotIndex      int    `json:"shot_index"`
			VisualPrompt   string `json:"visual_prompt"`
			MotionPrompt   string `json:"motion_prompt"`
			HasProtagonist *bool  `json:"has_protagonist"`
			UseAnchor      *bool  `json:"use_anchor"`
			LoRAID         string `json:"lora_id"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		sheetMu := getGridSheetMutationLock(assetID)
		sheetMu.Lock()
		defer sheetMu.Unlock()
		rec, err := loadWorkspaceImageWithMeta(r.Context(), d, claims.WorkspaceID, assetID)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, err.Error())
			return
		}
		gridCount := toInt(rec.Meta["grid_count"])
		shots := parseShotsFromMeta(rec.Meta)
		if gridCount == 0 || len(shots) == 0 || req.ShotIndex < 1 || req.ShotIndex > len(shots) {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "该素材缺少有效宫格分镜元数据或镜号越界")
			return
		}
		if !common.PrecheckSyncPoints(w, r, d, claims, "image", 1) {
			return
		}

		targetShot := shots[req.ShotIndex-1]
		if vp := strings.TrimSpace(req.VisualPrompt); vp != "" {
			targetShot.VisualPrompt = vp
		}
		if mp := sanitizeGridMotionPrompt(req.MotionPrompt); mp != "" {
			targetShot.MotionPrompt = mp
		}
		if req.HasProtagonist != nil {
			v := *req.HasProtagonist
			targetShot.HasProtagonist = &v
		}

		ratio := fallbackStr(firstNonEmptyStr(rec.Meta, "aspect_ratio"), "16:9")
		layoutMode := fallbackStr(firstNonEmptyStr(rec.Meta, "layout_mode"), "seamless")
		cellSize := resolveCellSizeForGrid(gridCount, ratio)

		var anchorPart, sceneAnchorPart, propAnchorPart *srvor.FilePart
		useAnchor := true
		if req.UseAnchor != nil {
			useAnchor = *req.UseAnchor
		} else if b, ok := rec.Meta["consistency_anchor"].(bool); ok {
			useAnchor = b
		}
		styleBible := firstNonEmptyStr(rec.Meta, "style_bible")
		storyPrompt := firstNonEmptyStr(rec.Meta, "story_prompt", "prompt")
		artStyle := firstNonEmptyStr(rec.Meta, "art_style")
		visualLock, normalizedBible := normalizeVisualLock(parseVisualLockFromMeta(rec.Meta), styleBible, artStyle, storyPrompt, styleBible)
		refAssetIDs := parseStringSliceFromMeta(rec.Meta, "reference_asset_ids")
		userRefs, _ := resolveGridRefsForGenerate(r.Context(), d, claims.WorkspaceID, storyPrompt, refAssetIDs)
		if len(userRefs) > 9 {
			userRefs = userRefs[:9]
		}
		isPureEnv := !shotNeedsProtagonistAnchor(targetShot)
		if useAnchor && !isPureEnv {
			if masterID := firstNonEmptyStr(rec.Meta, "master_anchor_asset_id"); masterID != "" {
				if fp, _, aErr := loadAssetFilePart(r.Context(), d, claims.WorkspaceID, masterID); aErr == nil && len(fp.Data) > 0 {
					anchorPart = &fp
				}
			} else if len(userRefs) == 0 && len(shots) > 0 && shots[0].AssetID != "" && req.ShotIndex > 1 {
				if fp, _, aErr := loadAssetFilePart(r.Context(), d, claims.WorkspaceID, shots[0].AssetID); aErr == nil && len(fp.Data) > 0 {
					anchorPart = &fp
				}
			}
		}
		if useAnchor {
			if sceneID := firstNonEmptyStr(rec.Meta, "scene_anchor_asset_id"); sceneID != "" && sceneID != targetShot.AssetID {
				isEmptyAnchor, _ := rec.Meta["scene_anchor_is_empty"].(bool)
				usedAsShot := false
				for _, s := range shots {
					if s.AssetID == sceneID {
						usedAsShot = true
						break
					}
				}
				if isEmptyAnchor || !usedAsShot {
					if fp, _, sErr := loadAssetFilePart(r.Context(), d, claims.WorkspaceID, sceneID); sErr == nil && len(fp.Data) > 0 {
						sceneAnchorPart = &fp
					}
				}
			}
			if propID := firstNonEmptyStr(rec.Meta, "prop_anchor_asset_id"); propID != "" && propID != targetShot.AssetID {
				if fp, _, pErr := loadAssetFilePart(r.Context(), d, claims.WorkspaceID, propID); pErr == nil && len(fp.Data) > 0 {
					propAnchorPart = &fp
				}
			}
		}
		var t2iLora, i2iLora *srvor.LoRAConfig
		if lk := strings.TrimSpace(req.LoRAID); lk != "" {
			t2iLora, _, _ = resolveLoRAConfig(d, lk, "t2i", nil)
			i2iLora, _, _ = resolveLoRAConfig(d, lk, "i2i", nil)
		}

		regenSeed := time.Now().UnixNano() % 1000000
		if regenSeed < 0 {
			regenSeed = -regenSeed
		}
		var refIdentities []*gridRefIdentity
		if len(userRefs) >= 2 && len(visualLock.Characters) < 2 {
			if refDataURLs := loadPlanRefImageDataURLs(r.Context(), d, claims.WorkspaceID, refAssetIDs, nil); len(refDataURLs) > 0 {
				refIdentities = inspectRefIdentitiesWithVLM(r.Context(), d, refDataURLs)
			}
		}
		atmosphereTail := truncateRunes(extractAtmosphereStyleOnly(normalizedBible), 60)
		multiChar := len(visualLock.Characters) >= 2 || isMultiCharacterGridStory(storyPrompt, refIdentities, len(userRefs))
		refCharSummary := buildRefCharacterRoleSummary(visualLock, refIdentities)
		activeIndices := resolveShotActiveRefIndices(targetShot, visualLock, len(userRefs), multiChar)
		if multiChar && len(activeIndices) > 0 {
			targetShot.ActiveRefIndices = activeIndices
		}
		// 若单镜活跃参考图与空镜锚点将占满 4 图上限且本镜明确涉及专属道具，优先腾出槽位保留 Props 锚点防道具结构漂移
		effSceneAnchor := sceneAnchorPart
		if !isPureEnv && propAnchorPart != nil && effSceneAnchor != nil && shotMentionsCanonicalProp(targetShot.VisualPrompt, visualLock) {
			usedRefCount := len(cleanActiveRefIndices(activeIndices, len(userRefs)))
			if usedRefCount == 0 || !multiChar {
				usedRefCount = len(userRefs)
			}
			if usedRefCount >= 3 {
				effSceneAnchor = nil
			}
		}
		cellOpts := gridCellGenOptions{
			VisualLock:          visualLock,
			StyleBible:          normalizedBible,
			SceneAnchor:         effSceneAnchor,
			PropAnchor:          propAnchorPart,
			ActiveRefIndices:    activeIndices,
			IsPureEnvOrProp:     isPureEnv,
			KeepOriginalOutfit:  userRequestsKeepOriginalOutfit(storyPrompt),
			MultiCharacter:      multiChar,
			RefCharacterSummary: refCharSummary,
			GridCount:           gridCount,
		}
		raw, genErr := generateSingleGridCellImageWithOptions(r.Context(), d, targetShot.VisualPrompt, atmosphereTail, cellSize, &regenSeed, userRefs, anchorPart, t2iLora, i2iLora, cellOpts)
		if genErr != nil {
			common.Error(w, http.StatusBadGateway, common.CodeUpstream, "单格分镜重绘失败: "+genErr.Error())
			return
		}
		if multiChar && hasCanonicalProps(visualLock) && !isPureEnv {
			if okProp, issue := verifyGridCellCharacterPropsWithVLM(r.Context(), d, raw, targetShot, visualLock, activeIndices); !okProp && issue != "" {
				cellOpts.RetryFeedback = issue
				retrySeed := regenSeed + 31337
				if retryRaw, rErr := generateSingleGridCellImageWithOptions(r.Context(), d, targetShot.VisualPrompt, atmosphereTail, cellSize, &retrySeed, userRefs, anchorPart, t2iLora, i2iLora, cellOpts); rErr == nil && len(retryRaw) > 0 {
					raw = retryRaw
				}
			}
		}
		gridProjectID := fallbackStr(firstNonEmptyStr(rec.Meta, "grid_project_id"), "gs_"+assetID)
		cellMeta := map[string]any{
			"kind": "grid_storyboard_cell", "grid_project_id": gridProjectID, "shot_index": req.ShotIndex,
			"story_beat": targetShot.StoryBeat, "grid_count": gridCount, "visual_prompt": targetShot.VisualPrompt, "motion_prompt": targetShot.MotionPrompt,
		}
		newCell, sErr := saveAndRegisterAsset(r.Context(), d, claims.WorkspaceID, claims.UserID, "image", "grid_storyboard_cell",
			fmt.Sprintf("%s_shot_%02d_v2.png", gridProjectID, req.ShotIndex), "image/png",
			gridProjectID, fmt.Sprintf("shot_%02d", req.ShotIndex), raw, cellMeta)
		if sErr != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, sErr.Error())
			return
		}
		recordGridMetaEntry(d, claims.WorkspaceID, claims.UserID, newCell, cellMeta)
		targetShot.AssetID = newCell.ID
		targetShot.URL = newCell.SignedURL
		shots[req.ShotIndex-1] = targetShot

		allBytes := make([][]byte, len(shots))
		for i, s := range shots {
			if i == req.ShotIndex-1 {
				allBytes[i] = raw
				continue
			}
			if s.AssetID != "" {
				if fp, _, rErr := loadAssetFilePart(r.Context(), d, claims.WorkspaceID, s.AssetID); rErr == nil {
					allBytes[i] = fp.Data
				}
			}
		}
		sheetPNG, sheetW, sheetH, stErr := stitchGridStoryboardPNG(allBytes, gridCount, ratio, layoutMode)
		if stErr != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, stErr.Error())
			return
		}
		rec.Meta["shots"] = shots
		updatedAtMs := time.Now().UnixMilli()
		rec.Meta["updated_at"] = updatedAtMs
		if uErr := updateGridAssetInStore(r.Context(), d, claims.WorkspaceID, assetID, rec.Meta, rec.AbsPath, sheetPNG, sheetW, sheetH); uErr != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, uErr.Error())
			return
		}
		_ = common.CommitSyncPoints(r.Context(), d, claims, "image", fmt.Sprintf("宫格分镜第%d格重绘", req.ShotIndex), 1)
		sheetBaseURL := fmt.Sprintf("/api/v1/assets/%s/download?inline=1", assetID)
		sheetThumbURL := fmt.Sprintf("/api/v1/assets/%s/download?thumb=1&inline=1", assetID)
		common.OK(w, map[string]any{
			"asset_id": assetID, "shot_index": req.ShotIndex, "shot": targetShot,
			"shots": shots, "width": sheetW, "height": sheetH, "updated_at": updatedAtMs,
			"url":           appendVersionQuery(sheetBaseURL, updatedAtMs),
			"thumbnail_url": appendVersionQuery(sheetThumbURL, updatedAtMs),
		})
	}
}

func handleGridStoryboardUpdateShots(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		assetID := strings.TrimSpace(chi.URLParam(r, "asset_id"))
		var req struct {
			Title       string                   `json:"title"`
			StoryPrompt string                   `json:"story_prompt"`
			Shots       []gridStoryboardShotMeta `json:"shots"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		sheetMu := getGridSheetMutationLock(assetID)
		sheetMu.Lock()
		defer sheetMu.Unlock()
		rec, err := loadWorkspaceImageWithMeta(r.Context(), d, claims.WorkspaceID, assetID)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, err.Error())
			return
		}
		existing := parseShotsFromMeta(rec.Meta)
		byIndex := map[int]gridStoryboardShotMeta{}
		for _, s := range existing {
			byIndex[s.Index] = s
		}
		for i, incoming := range req.Shots {
			idx := incoming.Index
			if idx <= 0 {
				idx = i + 1
			}
			cur := byIndex[idx]
			cur.Index = idx
			if strings.TrimSpace(incoming.Title) != "" {
				cur.Title = strings.TrimSpace(incoming.Title)
			}
			if strings.TrimSpace(incoming.StoryBeat) != "" {
				cur.StoryBeat = strings.TrimSpace(incoming.StoryBeat)
			}
			if strings.TrimSpace(incoming.ShotSize) != "" {
				cur.ShotSize = strings.TrimSpace(incoming.ShotSize)
			}
			if strings.TrimSpace(incoming.CameraMovement) != "" {
				cur.CameraMovement = strings.TrimSpace(incoming.CameraMovement)
			}
			if incoming.DurationSec >= 1 && incoming.DurationSec <= 10 {
				cur.DurationSec = incoming.DurationSec
			}
			if idx <= 1 {
				f := false
				cur.ContinuousWithPrev = &f
			} else if incoming.ContinuousWithPrev != nil {
				v := *incoming.ContinuousWithPrev
				cur.ContinuousWithPrev = &v
			}
			if incoming.HasProtagonist != nil {
				v := *incoming.HasProtagonist
				cur.HasProtagonist = &v
			}
			if strings.TrimSpace(incoming.SceneZone) != "" {
				cur.SceneZone = strings.TrimSpace(incoming.SceneZone)
			}
			if strings.TrimSpace(incoming.VisualPrompt) != "" {
				cur.VisualPrompt = strings.TrimSpace(incoming.VisualPrompt)
			}
			if mp := sanitizeGridMotionPrompt(incoming.MotionPrompt); mp != "" {
				cur.MotionPrompt = mp
			}
			byIndex[idx] = cur
		}
		indices := make([]int, 0, len(byIndex))
		for k := range byIndex {
			indices = append(indices, k)
		}
		sort.Ints(indices)
		merged := make([]gridStoryboardShotMeta, 0, len(indices))
		for _, idx := range indices {
			merged = append(merged, byIndex[idx])
		}
		if len(merged) > 0 {
			rec.Meta["shots"] = merged
			rec.Meta["recommended_duration_sec"] = sumGridShotDurations(merged)
		}
		if t := strings.TrimSpace(req.Title); t != "" {
			rec.Meta["title"] = t
		}
		if sp := strings.TrimSpace(req.StoryPrompt); sp != "" {
			rec.Meta["story_prompt"] = sp
		}
		rec.Meta["updated_at"] = time.Now().UnixMilli()
		if err := updateGridAssetInStore(r.Context(), d, claims.WorkspaceID, assetID, rec.Meta, "", nil, 0, 0); err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		common.OK(w, map[string]any{"asset_id": assetID, "title": rec.Meta["title"], "recommended_duration_sec": toInt(rec.Meta["recommended_duration_sec"]), "shots": merged, "updated_at": rec.Meta["updated_at"]})
	}
}

func detectAspectRatioString(w, h int, metaRatio string) string {
	if r := strings.TrimSpace(metaRatio); r != "" {
		return r
	}
	if w <= 0 || h <= 0 {
		return "16:9"
	}
	r := float64(w) / float64(h)
	type cand struct {
		label string
		val   float64
	}
	cands := []cand{
		{"16:9", 16.0 / 9.0}, {"9:16", 9.0 / 16.0},
		{"4:3", 4.0 / 3.0}, {"3:4", 3.0 / 4.0},
		{"1:1", 1.0}, {"21:9", 21.0 / 9.0},
	}
	best := "1:1"
	bestDiff := 1e9
	for _, c := range cands {
		if d := absFloat64(r - c.val); d < bestDiff {
			bestDiff = d
			best = c.label
		}
	}
	return best
}

func absFloat64(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

func handleGridStoryboardInspectAsset(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		var req struct {
			AssetID string `json:"asset_id"`
		}
		if err := common.DecodeJSON(r, &req); err != nil || strings.TrimSpace(req.AssetID) == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请提供有效的素材 asset_id")
			return
		}
		rec, err := loadWorkspaceImageWithMeta(r.Context(), d, claims.WorkspaceID, req.AssetID)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, err.Error())
			return
		}
		rawBytes, _ := os.ReadFile(rec.AbsPath)
		wPx, hPx := rec.Width, rec.Height
		if (wPx <= 0 || hPx <= 0) && len(rawBytes) > 0 {
			if dw, dh, dErr := decodeImageDimensionsBytes(rawBytes); dErr == nil {
				wPx, hPx = dw, dh
			}
		}

		metaCount := toInt(rec.Meta["grid_count"])
		detectedCount, confidence, source := 0, 0.0, ""
		if _, _, _, _, ok := gridLayoutSpec(metaCount); ok {
			detectedCount = metaCount
			confidence = 1.0
			source = "metadata"
		} else {
			detectedCount, confidence, source = detectGridCountFromImage(rawBytes, rec.Filename)
		}

		shots := parseShotsFromMeta(rec.Meta)
		hasSavedCells := false
		if len(shots) == detectedCount && len(shots) > 0 {
			allCellsReady := true
			for i := range shots {
				if shots[i].AssetID == "" {
					allCellsReady = false
					break
				}
				if _, _, _, rErr := resolveAssetRecord(r.Context(), d, claims.WorkspaceID, shots[i].AssetID); rErr != nil {
					allCellsReady = false
					break
				}
				shots[i].URL = fmt.Sprintf("/api/v1/assets/%s/download?inline=1", shots[i].AssetID)
			}
			hasSavedCells = allCellsReady
		}

		cols, rows, recDur, _, _ := gridLayoutSpec(detectedCount)
		if len(shots) > 0 {
			if dSum := sumGridShotDurations(shots); dSum > 0 {
				recDur = dSum
			}
		} else if metaDur := toInt(rec.Meta["recommended_duration_sec"]); metaDur > 0 {
			recDur = metaDur
		}
		cellRatio := firstNonEmptyStr(rec.Meta, "aspect_ratio")
		if cellRatio == "" && cols > 0 && rows > 0 && wPx > 0 && hPx > 0 {
			cellRatio = detectAspectRatioString(wPx/cols, hPx/rows, "")
		} else if cellRatio == "" {
			cellRatio = "1:1"
		}
		storyPrompt := firstNonEmptyStr(rec.Meta, "story_prompt", "prompt")
		visualLock := parseVisualLockFromMeta(rec.Meta)
		anchorOn := true
		if b, ok := rec.Meta["consistency_anchor"].(bool); ok {
			anchorOn = b
		}

		common.OK(w, map[string]any{
			"asset_id":                 rec.ID,
			"filename":                 rec.Filename,
			"url":                      rec.URL,
			"width":                    wPx,
			"height":                   hPx,
			"detected_grid_count":      detectedCount,
			"cols":                     cols,
			"rows":                     rows,
			"confidence":               confidence,
			"detection_source":         source,
			"aspect_ratio":             cellRatio,
			"title":                    fallbackStr(firstNonEmptyStr(rec.Meta, "title"), rec.Filename),
			"story_prompt":             storyPrompt,
			"style_bible":              firstNonEmptyStr(rec.Meta, "style_bible"),
			"art_style":                fallbackStr(firstNonEmptyStr(rec.Meta, "art_style"), visualLock.ArtStyle),
			"visual_lock":              visualLock,
			"reference_asset_ids":      parseStringSliceFromMeta(rec.Meta, "reference_asset_ids"),
			"consistency_anchor":       anchorOn,
			"layout_mode":              fallbackStr(firstNonEmptyStr(rec.Meta, "layout_mode"), "seamless"),
			"recommended_duration_sec": recDur,
			"has_saved_cells":          hasSavedCells,
			"shots":                    shots,
		})
	}
}
