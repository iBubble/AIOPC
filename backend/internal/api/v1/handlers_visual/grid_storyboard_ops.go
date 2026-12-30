package handlers_visual

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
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
		CreatedAt:   time.Now(),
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
			       file_size, storage_path, width, height, meta, created_at
			FROM media_assets
			WHERE id=$1 AND workspace_id=$2 AND deleted_at IS NULL
		`, assetID, wsID).Scan(
			&rec.ID, &rec.WorkspaceID, &rec.UserID, &rec.AssetType, &rec.SourceTag,
			&rec.Filename, &rec.MimeType, &rec.FileSize, &storagePath,
			&rec.Width, &rec.Height, &metaRaw, &rec.CreatedAt,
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

func updateGridAssetInStore(ctx context.Context, d *common.Deps, wsID, assetID string, meta map[string]any, absPath string, newBytes []byte, width, height int) error {
	if hasDB(d) {
		if len(newBytes) > 0 && absPath != "" {
			tmpPath := absPath + ".tmp"
			if err := os.WriteFile(tmpPath, newBytes, 0o644); err != nil {
				return fmt.Errorf("写入更新整图失败: %w", err)
			}
			if err := os.Rename(tmpPath, absPath); err != nil {
				_ = os.Remove(tmpPath)
				return fmt.Errorf("覆盖原整图文件失败: %w", err)
			}
			if d.Storage != nil {
				_, _ = d.Storage.EnsureImageThumbnail(absPath, 480)
			}
		}
		metaBytes, _ := json.Marshal(meta)
		if len(newBytes) > 0 {
			sum := sha256.Sum256(newBytes)
			sha := hex.EncodeToString(sum[:])
			_, err := d.DB.Pool.Exec(ctx, `
				UPDATE media_assets
				SET file_size=$1, width=$2, height=$3, checksum_sha256=$4, meta=$5::jsonb, updated_at=NOW()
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
		if err := os.WriteFile(absPath, newBytes, 0o644); err != nil {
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

func buildGridLibraryItem(rec *memGridAssetRecord) map[string]any {
	shots := parseShotsFromMeta(rec.Meta)
	gridCnt := toInt(rec.Meta["grid_count"])
	isSheet := rec.SourceTag == "grid_storyboard" || firstNonEmptyStr(rec.Meta, "kind") == "grid_storyboard_sheet"
	title := firstNonEmptyStr(rec.Meta, "title")
	if title == "" {
		title = rec.Filename
	}
	storyPrompt := firstNonEmptyStr(rec.Meta, "story_prompt", "prompt")
	thumbURL := fmt.Sprintf("/api/v1/assets/%s/download?thumb=1&inline=1", rec.ID)
	return map[string]any{
		"id":                       rec.ID,
		"filename":                 rec.Filename,
		"url":                      rec.URL,
		"thumbnail_url":            thumbURL,
		"width":                    rec.Width,
		"height":                   rec.Height,
		"source_tag":               rec.SourceTag,
		"created_at":               rec.CreatedAt,
		"is_storyboard_sheet":      isSheet,
		"grid_count":               gridCnt,
		"aspect_ratio":             firstNonEmptyStr(rec.Meta, "aspect_ratio"),
		"title":                    title,
		"story_prompt":             storyPrompt,
		"style_bible":              firstNonEmptyStr(rec.Meta, "style_bible"),
		"layout_mode":              fallbackStr(firstNonEmptyStr(rec.Meta, "layout_mode"), "seamless"),
		"recommended_duration_sec": toInt(rec.Meta["recommended_duration_sec"]),
		"shots_count":              len(shots),
		"shots":                    shots,
	}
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
		if pageSize > 50 {
			pageSize = 50
		}
		records := make([]*memGridAssetRecord, 0)
		if hasDB(d) {
			where := []string{
				"workspace_id=$1", "deleted_at IS NULL", "asset_type='image'",
				"source_tag NOT IN ('grid_storyboard_cell','upscale_pending','upscale_rejected')",
			}
			args := []any{claims.WorkspaceID}
			idx := 2
			if !includeAll {
				where = append(where, "source_tag='grid_storyboard'")
			}
			if q != "" {
				where = append(where, fmt.Sprintf("(filename ILIKE $%d OR COALESCE(meta->>'title','') ILIKE $%d OR COALESCE(meta->>'story_prompt','') ILIKE $%d)", idx, idx, idx))
				args = append(args, "%"+q+"%")
				idx++
			}
			query := fmt.Sprintf(`
				SELECT id, workspace_id, user_id, asset_type, source_tag, filename, mime_type,
				       file_size, width, height, meta, created_at
				FROM media_assets WHERE %s
				ORDER BY (source_tag='grid_storyboard') DESC, created_at DESC
				LIMIT 120
			`, strings.Join(where, " AND "))
			rows, err := d.DB.Pool.Query(r.Context(), query, args...)
			if err != nil {
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询宫格分镜素材库失败")
				return
			}
			defer rows.Close()
			for rows.Next() {
				var rec memGridAssetRecord
				var metaRaw []byte
				if err := rows.Scan(&rec.ID, &rec.WorkspaceID, &rec.UserID, &rec.AssetType, &rec.SourceTag, &rec.Filename, &rec.MimeType, &rec.FileSize, &rec.Width, &rec.Height, &metaRaw, &rec.CreatedAt); err == nil {
					rec.URL = fmt.Sprintf("/api/v1/assets/%s/download?inline=1", rec.ID)
					rec.Meta = map[string]any{}
					_ = json.Unmarshal(metaRaw, &rec.Meta)
					records = append(records, &rec)
				}
			}
		} else {
			seenMem := map[string]bool{}
			memGridMetaStore.RLock()
			for _, id := range memGridMetaStore.order {
				rec := memGridMetaStore.items[id]
				if rec == nil || rec.WorkspaceID != claims.WorkspaceID || rec.SourceTag == "grid_storyboard_cell" {
					continue
				}
				if !includeAll && rec.SourceTag != "grid_storyboard" {
					continue
				}
				if q != "" && !strings.Contains(strings.ToLower(rec.Filename+firstNonEmptyStr(rec.Meta, "title", "story_prompt")), strings.ToLower(q)) {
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
					if !strings.HasPrefix(strings.ToLower(entry.MimeType), "image/") || entry.SourceTag == "grid_storyboard_cell" {
						continue
					}
					if q != "" && !strings.Contains(strings.ToLower(entry.Filename), strings.ToLower(q)) {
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
		}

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
			ShotIndex    int    `json:"shot_index"`
			VisualPrompt string `json:"visual_prompt"`
			MotionPrompt string `json:"motion_prompt"`
			UseAnchor    *bool  `json:"use_anchor"`
			LoRAID       string `json:"lora_id"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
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
		ratio := fallbackStr(firstNonEmptyStr(rec.Meta, "aspect_ratio"), "16:9")
		layoutMode := fallbackStr(firstNonEmptyStr(rec.Meta, "layout_mode"), "seamless")
		cellSize := resolveCellSizeForGrid(gridCount, ratio)

		var anchorPart *srvor.FilePart
		useAnchor := false
		if req.UseAnchor != nil {
			useAnchor = *req.UseAnchor
		} else if b, ok := rec.Meta["consistency_anchor"].(bool); ok {
			useAnchor = b
		}
		if useAnchor && len(shots) > 0 && shots[0].AssetID != "" && req.ShotIndex > 1 && !shotIsNonFaceScene(targetShot) {
			if fp, _, aErr := loadAssetFilePart(r.Context(), d, claims.WorkspaceID, shots[0].AssetID); aErr == nil && len(fp.Data) > 0 {
				anchorPart = &fp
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
		styleTail := truncateRunes(firstNonEmptyStr(rec.Meta, "style_bible"), 38)
		raw, genErr := generateSingleGridCellImage(r.Context(), d, targetShot.VisualPrompt, styleTail, cellSize, &regenSeed, nil, anchorPart, t2iLora, i2iLora)
		if genErr != nil {
			common.Error(w, http.StatusBadGateway, common.CodeUpstream, "单格分镜重绘失败: "+genErr.Error())
			return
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
		rec.Meta["updated_at"] = time.Now().UnixMilli()
		if uErr := updateGridAssetInStore(r.Context(), d, claims.WorkspaceID, assetID, rec.Meta, rec.AbsPath, sheetPNG, sheetW, sheetH); uErr != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, uErr.Error())
			return
		}
		_ = common.CommitSyncPoints(r.Context(), d, claims, "image", fmt.Sprintf("宫格分镜第%d格重绘", req.ShotIndex), 1)
		common.OK(w, map[string]any{
			"asset_id": assetID, "shot_index": req.ShotIndex, "shot": targetShot,
			"shots": shots, "width": sheetW, "height": sheetH, "updated_at": rec.Meta["updated_at"],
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
			if incoming.DurationSec == 1 || incoming.DurationSec == 2 {
				cur.DurationSec = incoming.DurationSec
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
		common.OK(w, map[string]any{"asset_id": assetID, "title": rec.Meta["title"], "shots": merged})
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
		if metaDur := toInt(rec.Meta["recommended_duration_sec"]); metaDur > 0 {
			recDur = metaDur
		}
		cellRatio := firstNonEmptyStr(rec.Meta, "aspect_ratio")
		if cellRatio == "" && cols > 0 && rows > 0 && wPx > 0 && hPx > 0 {
			cellRatio = detectAspectRatioString(wPx/cols, hPx/rows, "")
		} else if cellRatio == "" {
			cellRatio = "1:1"
		}
		storyPrompt := firstNonEmptyStr(rec.Meta, "story_prompt", "prompt")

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
			"layout_mode":              fallbackStr(firstNonEmptyStr(rec.Meta, "layout_mode"), "seamless"),
			"recommended_duration_sec": recDur,
			"has_saved_cells":          hasSavedCells,
			"shots":                    shots,
		})
	}
}
