package handlers_clip_ops

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/go-chi/chi/v5"
)

const (
	maxDirectorPackZipEntries           = 64
	maxDirectorPackZipUncompressedBytes = 256 << 20 // 256MB 累计解压上限
)

var (
	packURLAssetIDRe  = regexp.MustCompile(`/api/v1/assets/([a-zA-Z0-9_-]+)`)
	packChipAssetIDRe = regexp.MustCompile(`@\[(?:character|asset|motion|video|audio|voice):([a-zA-Z0-9_-]+)\|`)
)

type directorPackManifest struct {
	SchemaVersion string                `json:"schema_version"`
	ExportedAt    string                `json:"exported_at"`
	Pack          directorPackRecord    `json:"pack"`
	BundledAssets []bundledPackAssetRef `json:"bundled_assets"`
}

type bundledPackAssetRef struct {
	OldAssetID string `json:"old_asset_id"`
	ZipEntry   string `json:"zip_entry"`
	Filename   string `json:"filename"`
	AssetType  string `json:"asset_type"`
	MimeType   string `json:"mime_type"`
}

func isPackAssetKey(k string) bool {
	lk := strings.ToLower(strings.TrimSpace(k))
	return lk == "asset_id" || lk == "asset_ids" ||
		strings.HasSuffix(lk, "_asset_id") || strings.HasSuffix(lk, "_asset_ids")
}

func collectPackAssetIDs(v any, inAssetKey bool, add func(string)) {
	switch tv := v.(type) {
	case string:
		s := strings.TrimSpace(tv)
		if s == "" {
			return
		}
		if inAssetKey {
			add(s)
		}
		for _, m := range packURLAssetIDRe.FindAllStringSubmatch(s, -1) {
			if len(m) > 1 {
				add(m[1])
			}
		}
		for _, m := range packChipAssetIDRe.FindAllStringSubmatch(s, -1) {
			if len(m) > 1 {
				add(m[1])
			}
		}
	case []string:
		for _, item := range tv {
			collectPackAssetIDs(item, inAssetKey, add)
		}
	case []any:
		for _, item := range tv {
			collectPackAssetIDs(item, inAssetKey, add)
		}
	case []map[string]any:
		for _, item := range tv {
			collectPackAssetIDs(item, inAssetKey, add)
		}
	case map[string]any:
		for k, val := range tv {
			lk := strings.ToLower(strings.TrimSpace(k))
			childIsAsset := inAssetKey || isPackAssetKey(lk)
			if lk == "id" {
				if idStr, ok := val.(string); ok && (inAssetKey || strings.HasPrefix(strings.TrimSpace(idStr), "ast_") || tv["asset_type"] != nil || tv["role"] != nil || tv["url"] != nil) {
					add(idStr)
				}
			}
			collectPackAssetIDs(val, childIsAsset, add)
		}
	}
}

func buildDirectorPackZIP(ctx context.Context, d *common.Deps, workspaceID string, pack directorPackRecord) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	bundled := make([]bundledPackAssetRef, 0)
	seen := map[string]bool{}
	collectAsset := func(aid string) {
		aid = strings.TrimSpace(aid)
		if aid == "" || seen[aid] || len(bundled) >= maxDirectorPackZipEntries-1 {
			return
		}
		seen[aid] = true
		ast, err := loadAsset(ctx, d, workspaceID, aid)
		if err != nil || ast.AbsPath == "" {
			return
		}
		raw, err := os.ReadFile(ast.AbsPath)
		if err != nil {
			return
		}
		entry := fmt.Sprintf("assets/%02d_%s", len(bundled)+1, filepath.Base(ast.Filename))
		if fw, err := zw.Create(entry); err == nil {
			_, _ = fw.Write(raw)
			bundled = append(bundled, bundledPackAssetRef{
				OldAssetID: ast.ID, ZipEntry: entry, Filename: ast.Filename,
				AssetType: ast.AssetType, MimeType: ast.MimeType,
			})
		}
	}
	collectPackAssetIDs(pack.AssetRefs, true, collectAsset)
	collectPackAssetIDs(pack.CommonParams, false, collectAsset)
	collectPackAssetIDs(pack.Segments, false, collectAsset)

	manifest := directorPackManifest{
		SchemaVersion: "opc-director-pack-v1",
		ExportedAt:    time.Now().Format(time.RFC3339),
		Pack:          pack,
		BundledAssets: bundled,
	}
	manifestBytes, _ := json.MarshalIndent(manifest, "", "  ")
	if fw, err := zw.Create("manifest.json"); err == nil {
		_, _ = fw.Write(manifestBytes)
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func readZipEntryWithQuota(zf *zip.File, totalRead *int64, maxEntryBytes int64) ([]byte, error) {
	remaining := int64(maxDirectorPackZipUncompressedBytes) - *totalRead
	if remaining <= 0 {
		return nil, fmt.Errorf("导演包 ZIP 累计解压体积超过 %dMB 安全上限", maxDirectorPackZipUncompressedBytes>>20)
	}
	limit := remaining
	if maxEntryBytes > 0 && maxEntryBytes < limit {
		limit = maxEntryBytes
	}
	rc, err := zf.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()

	data, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > remaining {
		return nil, fmt.Errorf("导演包 ZIP 累计解压体积超过 %dMB 安全上限", maxDirectorPackZipUncompressedBytes>>20)
	}
	if maxEntryBytes > 0 && int64(len(data)) > maxEntryBytes {
		return nil, fmt.Errorf("导演包 ZIP 单条目 %s 超出允许体积上限", zf.Name)
	}
	*totalRead += int64(len(data))
	return data, nil
}

// importDirectorPackZIP 解压校验导演包 ZIP，防 ZIP 炸弹，注册内嵌素材至当前工作空间并重映射全部旧 asset_id 与内嵌 URL 路径。
func importDirectorPackZIP(ctx context.Context, d *common.Deps, workspaceID, userID string, zipBytes []byte) (*directorPackRecord, map[string]string, error) {
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return nil, nil, fmt.Errorf("导演包 ZIP 文件无效: %w", err)
	}
	if len(zr.File) > maxDirectorPackZipEntries {
		return nil, nil, fmt.Errorf("导演包 ZIP 文件条目过多（%d > %d）", len(zr.File), maxDirectorPackZipEntries)
	}
	var declaredTotal uint64
	fileMap := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		clean := filepath.ToSlash(filepath.Clean(f.Name))
		if strings.HasPrefix(clean, "..") || strings.HasPrefix(clean, "/") || filepath.IsAbs(f.Name) {
			return nil, nil, fmt.Errorf("检测到非法 ZIP 路径（禁止目录穿越）: %s", f.Name)
		}
		declaredTotal += f.UncompressedSize64
		if declaredTotal > uint64(maxDirectorPackZipUncompressedBytes) {
			return nil, nil, fmt.Errorf("导演包 ZIP 声明解压体积超过 %dMB 安全上限", maxDirectorPackZipUncompressedBytes>>20)
		}
		fileMap[clean] = f
	}
	mf, ok := fileMap["manifest.json"]
	if !ok {
		return nil, nil, fmt.Errorf("导演包缺少核心元数据文件 manifest.json")
	}
	var totalRead int64
	rawManifest, err := readZipEntryWithQuota(mf, &totalRead, 8*1024*1024)
	if err != nil {
		return nil, nil, err
	}
	var manifest directorPackManifest
	if err := json.Unmarshal(rawManifest, &manifest); err != nil {
		return nil, nil, fmt.Errorf("解析 manifest.json 失败: %w", err)
	}
	if strings.TrimSpace(manifest.Pack.Name) == "" {
		manifest.Pack.Name = "导入导演包_" + time.Now().Format("0102_1504")
	}

	// 将所有内嵌参考素材注册为当前工作空间全新的 media_assets ID
	idMapping := make(map[string]string, len(manifest.BundledAssets))
	for _, item := range manifest.BundledAssets {
		zf, exists := fileMap[filepath.ToSlash(filepath.Clean(item.ZipEntry))]
		if !exists {
			continue
		}
		data, readErr := readZipEntryWithQuota(zf, &totalRead, 128*1024*1024)
		if readErr != nil {
			return nil, nil, readErr
		}
		aType := item.AssetType
		if aType == "" {
			aType = "image"
		}
		mime := item.MimeType
		if mime == "" {
			mime = "application/octet-stream"
		}
		newAst, err := registerAssetFromBytes(ctx, d, workspaceID, userID, aType, "upload", item.Filename, mime, "", data, map[string]any{
			"imported_from_pack": manifest.Pack.Name, "original_asset_id": item.OldAssetID,
		})
		if err == nil && newAst != nil && item.OldAssetID != "" {
			idMapping[item.OldAssetID] = newAst.ID
		}
	}

	// 深度递归重映射所有结构中的旧 asset_id 与内嵌 URL/芯片路径
	remapped := remapPackAssetIDs(manifest.Pack, idMapping)
	remapped.ID = newID("dpk")
	if remapped.WorkflowID == "" {
		remapped.WorkflowID = "DIRECTOR_TESTED8"
	}
	if d != nil && d.DB != nil && d.DB.Pool != nil {
		_, err := d.DB.Pool.Exec(ctx, `
			INSERT INTO director_packs(id, workspace_id, user_id, name, description, workflow_id, common_params, segments, asset_refs)
			VALUES($1,$2,$3,$4,$5,$6,$7::jsonb,$8::jsonb,$9::jsonb)
		`, remapped.ID, workspaceID, userID, remapped.Name, remapped.Description, remapped.WorkflowID,
			marshalJSON(remapped.CommonParams, "{}"), marshalJSON(remapped.Segments, "[]"), marshalJSON(remapped.AssetRefs, "[]"))
		if err != nil {
			return nil, nil, fmt.Errorf("写入导入的导演包失败: %w", err)
		}
	}
	return &remapped, idMapping, nil
}

func isPackIDBodyByte(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_' || b == '-'
}

func replacePackAssetIDInText(text, oldID, newIDVal string) string {
	if oldID == "" || !strings.Contains(text, oldID) {
		return text
	}
	if text == oldID {
		return newIDVal
	}
	var out strings.Builder
	start := 0
	for {
		idx := strings.Index(text[start:], oldID)
		if idx < 0 {
			out.WriteString(text[start:])
			break
		}
		abs := start + idx
		end := abs + len(oldID)
		leftOK := abs == 0 || !isPackIDBodyByte(text[abs-1])
		rightOK := end == len(text) || !isPackIDBodyByte(text[end])
		if leftOK && rightOK {
			out.WriteString(text[start:abs])
			out.WriteString(newIDVal)
		} else {
			out.WriteString(text[start:end])
		}
		start = end
	}
	return out.String()
}

func remapPackAnyValue(v any, oldIDs []string, mapping map[string]string) any {
	switch tv := v.(type) {
	case string:
		res := tv
		for _, oldID := range oldIDs {
			res = replacePackAssetIDInText(res, oldID, mapping[oldID])
		}
		return res
	case []any:
		for i := range tv {
			tv[i] = remapPackAnyValue(tv[i], oldIDs, mapping)
		}
		return tv
	case map[string]any:
		for k, val := range tv {
			tv[k] = remapPackAnyValue(val, oldIDs, mapping)
		}
		return tv
	default:
		return v
	}
}

func remapPackAssetIDs(pack directorPackRecord, mapping map[string]string) directorPackRecord {
	if len(mapping) == 0 {
		return pack
	}
	oldIDs := make([]string, 0, len(mapping))
	for k := range mapping {
		if strings.TrimSpace(k) != "" {
			oldIDs = append(oldIDs, k)
		}
	}
	sort.Slice(oldIDs, func(i, j int) bool {
		return len(oldIDs[i]) > len(oldIDs[j])
	})
	b, err := json.Marshal(pack)
	if err != nil {
		return pack
	}
	var generic any
	if json.Unmarshal(b, &generic) != nil {
		return pack
	}
	remapped := remapPackAnyValue(generic, oldIDs, mapping)
	nb, err := json.Marshal(remapped)
	if err != nil {
		return pack
	}
	var out directorPackRecord
	if json.Unmarshal(nb, &out) == nil {
		return out
	}
	return pack
}

func handleExportPromptPack(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		packID := chi.URLParam(r, "id")
		var rec directorPackRecord
		var cpRaw, segRaw, refRaw []byte
		err := d.DB.Pool.QueryRow(r.Context(), `
			SELECT id, name, description, workflow_id, common_params, segments, asset_refs, created_at, updated_at
			FROM director_packs WHERE id=$1 AND (workspace_id=$2 OR workspace_id IS NULL)
		`, packID, claims.WorkspaceID).Scan(&rec.ID, &rec.Name, &rec.Description, &rec.WorkflowID, &cpRaw, &segRaw, &refRaw, &rec.CreatedAt, &rec.UpdatedAt)
		if err != nil {
			foundDisk := false
			for _, dp := range loadDiskPublicDirectorPacks(d) {
				if dp.ID == packID {
					rec = dp
					foundDisk = true
					break
				}
			}
			if !foundDisk {
				common.Error(w, http.StatusNotFound, common.CodeNotFound, "导演包不存在")
				return
			}
		} else {
			rec.CommonParams = unmarshalJSONOr(cpRaw, map[string]any{})
			rec.Segments = unmarshalJSONOr(segRaw, []map[string]any{})
			rec.AssetRefs = unmarshalJSONOr(refRaw, []map[string]any{})
		}

		zipBytes, err := buildDirectorPackZIP(r.Context(), d, claims.WorkspaceID, rec)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "导出导演包 ZIP 失败: "+err.Error())
			return
		}
		filename := rec.Name + "_导演包.zip"
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="director_pack.zip"; filename*=UTF-8''%s`, url.PathEscape(filename)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(zipBytes)
	}
}

func handleImportPromptPack(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok {
			return
		}
		var zipBytes []byte
		var err error
		if strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "multipart/form-data") {
			if err = r.ParseMultipartForm(128 << 20); err != nil {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "解析上传表单失败")
				return
			}
			f, _, fErr := r.FormFile("file")
			if fErr != nil {
				f, _, fErr = r.FormFile("pack")
			}
			if fErr != nil {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请通过 file 字段上传导演包 ZIP")
				return
			}
			defer f.Close()
			zipBytes, err = io.ReadAll(io.LimitReader(f, 128<<20))
		} else {
			zipBytes, err = io.ReadAll(io.LimitReader(r.Body, 128<<20))
		}
		if err != nil || len(zipBytes) == 0 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "上传的导演包内容为空")
			return
		}
		pack, mapping, err := importDirectorPackZIP(r.Context(), d, claims.WorkspaceID, claims.UserID, zipBytes)
		if err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
			return
		}
		pack.IsPublic = false
		pack.Deletable = true
		common.OK(w, map[string]any{
			"pack":            pack,
			"id":              pack.ID,
			"name":            pack.Name,
			"description":     pack.Description,
			"workflow_id":     pack.WorkflowID,
			"common_params":   pack.CommonParams,
			"segments":        pack.Segments,
			"asset_refs":      pack.AssetRefs,
			"is_public":       false,
			"deletable":       true,
			"asset_id_map":    mapping,
			"remapped_assets": len(mapping),
		})
	}
}
