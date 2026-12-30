package handlers_core

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/config"
)

// resolveShowcaseDir 依次查找生产存储目录与本地 output 目录中的 e2e_showcase 成品根路径。
func resolveShowcaseDir(cfg *config.Config) string {
	if cfg == nil {
		return ""
	}
	candidates := []string{}
	if strings.TrimSpace(cfg.StorageDir) != "" {
		candidates = append(candidates, filepath.Join(cfg.StorageDir, "e2e_showcase"))
	}
	if strings.TrimSpace(cfg.OutputDir) != "" {
		candidates = append(candidates, filepath.Join(cfg.OutputDir, "e2e_showcase"))
	}
	for _, dir := range candidates {
		absDir, err := filepath.Abs(dir)
		if err != nil {
			continue
		}
		if resolved, sErr := filepath.EvalSymlinks(absDir); sErr == nil {
			absDir = resolved
		}
		manifestPath := filepath.Join(absDir, "manifest.json")
		if info, err := os.Stat(manifestPath); err == nil && !info.IsDir() {
			return absDir
		}
	}
	return ""
}

func classifyShowcaseKind(relPath string) string {
	switch strings.ToLower(path.Ext(relPath)) {
	case ".mp4", ".webm", ".mov":
		return "video"
	case ".png", ".jpg", ".jpeg", ".webp", ".gif":
		return "image"
	case ".mp3", ".wav", ".m4a", ".ogg":
		return "audio"
	case ".json", ".otio":
		return "json"
	case ".md", ".jsonl", ".txt", ".srt":
		return "text"
	case ".zip", ".tar", ".gz":
		return "archive"
	default:
		return "other"
	}
}

func normalizeShowcaseRelPath(raw string) string {
	trimmed := strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
	if trimmed == "" || strings.Contains(trimmed, "..") {
		return ""
	}
	cleaned := strings.TrimLeft(path.Clean("/"+trimmed), "/")
	if cleaned == "" || cleaned == "." {
		return ""
	}
	return cleaned
}

func encodeShowcaseFilesURL(relPath string) string {
	parts := strings.Split(relPath, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return "/api/v1/showcase/files/" + strings.Join(parts, "/")
}

func buildShowcaseMediaFile(rootDir, relPath string, isPrimary bool) map[string]any {
	kind := classifyShowcaseKind(relPath)
	baseURL := encodeShowcaseFilesURL(relPath)
	thumbURL := ""
	if kind == "image" {
		thumbURL = baseURL + "?thumb=1"
	}
	var sizeBytes int64
	if rootDir != "" {
		candidate := filepath.Join(rootDir, filepath.FromSlash(relPath))
		if resolved, err := filepath.EvalSymlinks(candidate); err == nil && strings.HasPrefix(resolved, rootDir+string(os.PathSeparator)) {
			if info, sErr := os.Stat(resolved); sErr == nil && !info.IsDir() {
				sizeBytes = info.Size()
			}
		}
	}
	return map[string]any{
		"rel_path":     relPath,
		"filename":     path.Base(relPath),
		"is_primary":   isPrimary,
		"kind":         kind,
		"size_bytes":   sizeBytes,
		"url":          baseURL,
		"thumb_url":    thumbURL,
		"download_url": baseURL + "?download=1",
	}
}

func handleShowcaseManifest(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rootDir := resolveShowcaseDir(d.Config)
		if rootDir == "" {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "v2.0 成品展厅索引尚未同步至当前节点")
			return
		}
		raw, err := os.ReadFile(filepath.Join(rootDir, "manifest.json"))
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "读取成品展厅清单失败")
			return
		}
		var manifest map[string]any
		if err := json.Unmarshal(raw, &manifest); err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "解析成品展厅清单失败")
			return
		}

		totalFiles := 0
		if rawList, ok := manifest["artifacts"].([]any); ok {
			for idx, rawItem := range rawList {
				item, ok := rawItem.(map[string]any)
				if !ok {
					continue
				}
				seen := map[string]struct{}{}
				mediaFiles := make([]map[string]any, 0, 4)
				appendUnique := func(rel string, primary bool) {
					clean := normalizeShowcaseRelPath(rel)
					if clean == "" {
						return
					}
					if _, dup := seen[clean]; dup {
						return
					}
					seen[clean] = struct{}{}
					mediaFiles = append(mediaFiles, buildShowcaseMediaFile(rootDir, clean, primary))
				}
				if mainFile, ok := item["file"].(string); ok {
					appendUnique(mainFile, true)
				}
				if relList, ok := item["related_files"].([]any); ok {
					for _, rf := range relList {
						if s, ok := rf.(string); ok {
							appendUnique(s, false)
						}
					}
				}
				item["media_files"] = mediaFiles
				totalFiles += len(mediaFiles)
				rawList[idx] = item
			}
			manifest["total_artifacts"] = len(rawList)
		} else {
			manifest["total_artifacts"] = 0
		}
		manifest["total_files"] = totalFiles
		common.OK(w, manifest)
	}
}
