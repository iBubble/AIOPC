package handlers_core

import (
	"fmt"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/storage"
	"github.com/go-chi/chi/v5"
)

func handleShowcaseFile(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rootDir := resolveShowcaseDir(d.Config)
		if rootDir == "" {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "成品展厅目录未配置")
			return
		}

		rawRel := chi.URLParam(r, "*")
		if rawRel == "" || strings.Contains(rawRel, "\\") || strings.Contains(rawRel, "..") {
			common.Error(w, http.StatusForbidden, common.CodeForbidden, "非法成品路径")
			return
		}
		cleaned := strings.TrimLeft(path.Clean("/"+rawRel), "/")
		if cleaned == "" || cleaned == "." {
			common.Error(w, http.StatusForbidden, common.CodeForbidden, "禁止访问展厅目录索引")
			return
		}

		candidate := filepath.Join(rootDir, filepath.FromSlash(cleaned))
		if !strings.HasPrefix(candidate, rootDir+string(os.PathSeparator)) {
			common.Error(w, http.StatusForbidden, common.CodeForbidden, "检测到越界路径访问")
			return
		}
		resolved, err := filepath.EvalSymlinks(candidate)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "成品文件不存在")
			return
		}
		if !strings.HasPrefix(resolved, rootDir+string(os.PathSeparator)) {
			common.Error(w, http.StatusForbidden, common.CodeForbidden, "禁止符号链接越界访问")
			return
		}
		info, err := os.Stat(resolved)
		if err != nil || info.IsDir() {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "成品文件不存在")
			return
		}

		if wantThumb, maxW := storage.ParseThumbRequest(r.URL.Query().Get("thumb"), r.URL.Query().Get("w")); wantThumb && d.Storage != nil && storage.IsThumbnailSupportedImage(resolved, "") {
			if thumbPath, tErr := d.Storage.EnsureImageThumbnail(resolved, maxW); tErr == nil {
				w.Header().Set("Content-Type", "image/jpeg")
				w.Header().Set("X-Content-Type-Options", "nosniff")
				w.Header().Set("Cache-Control", "private, max-age=86400")
				http.ServeFile(w, r, thumbPath)
				return
			}
		}

		ext := strings.ToLower(filepath.Ext(resolved))
		safeName := strings.NewReplacer("\"", "", "\r", "", "\n", "").Replace(filepath.Base(resolved))
		forceDownload := r.URL.Query().Get("download") == "1"

		switch ext {
		case ".html", ".htm", ".xhtml", ".svg", ".js", ".mjs":
			w.Header().Set("Content-Type", "application/octet-stream")
			forceDownload = true
		case ".json", ".otio":
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
		case ".md", ".jsonl", ".txt", ".srt":
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		default:
			if mt := mime.TypeByExtension(ext); mt != "" {
				w.Header().Set("Content-Type", mt)
			}
		}
		if forceDownload {
			w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, safeName))
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Accept-Ranges", "bytes")
		w.Header().Set("Cache-Control", "private, max-age=300")
		http.ServeFile(w, r, resolved)
	}
}
