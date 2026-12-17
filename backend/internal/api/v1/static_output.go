package v1

import (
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

// allowedOutputRoots 严格限定可公开只读访问的种子媒体白名单子目录，禁止暴露 qa_runs/uploads/tmp 等敏感或临时目录。
var allowedOutputRoots = map[string]struct{}{
	"avatars":          {},
	"characters":       {},
	"outfits":          {},
	"poses":            {},
	"harvested":        {},
	"templates":        {},
	"motion_templates": {},
	"short_ops":        {},
	"director_works":   {},
	"voices":           {},
	"director_packs":   {},
}

func newPublicOutputHandler(outputDir string, store *storage.LocalStore) http.HandlerFunc {
	absRoot, rootErr := filepath.Abs(outputDir)
	if rootErr == nil {
		if resolved, err := filepath.EvalSymlinks(absRoot); err == nil {
			absRoot = resolved
		}
	}

	return func(w http.ResponseWriter, r *http.Request) {
		if rootErr != nil || absRoot == "" {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "静态媒体根目录未配置")
			return
		}
		rawRel := chi.URLParam(r, "*")
		// 显式阻断空路径、反斜杠与目录穿越片段
		if rawRel == "" || strings.Contains(rawRel, "\\") || strings.Contains(rawRel, "..") {
			common.Error(w, http.StatusForbidden, common.CodeForbidden, "非法静态资源路径")
			return
		}
		cleaned := strings.TrimLeft(path.Clean("/"+rawRel), "/")
		if cleaned == "" || cleaned == "." {
			common.Error(w, http.StatusForbidden, common.CodeForbidden, "禁止访问目录索引")
			return
		}
		topSeg := strings.SplitN(cleaned, "/", 2)[0]
		if _, ok := allowedOutputRoots[topSeg]; !ok {
			common.Error(w, http.StatusForbidden, common.CodeForbidden, "该目录不在公开静态媒体白名单内")
			return
		}

		candidate := filepath.Join(absRoot, filepath.FromSlash(cleaned))
		if !strings.HasPrefix(candidate, absRoot+string(os.PathSeparator)) {
			common.Error(w, http.StatusForbidden, common.CodeForbidden, "检测到越界路径访问")
			return
		}
		resolved, err := filepath.EvalSymlinks(candidate)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "静态媒体文件不存在")
			return
		}
		if !strings.HasPrefix(resolved, absRoot+string(os.PathSeparator)) {
			common.Error(w, http.StatusForbidden, common.CodeForbidden, "禁止符号链接越界访问")
			return
		}
		info, err := os.Stat(resolved)
		if err != nil || info.IsDir() {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "静态媒体文件不存在")
			return
		}

		if wantThumb, maxW := storage.ParseThumbRequest(r.URL.Query().Get("thumb"), r.URL.Query().Get("w")); wantThumb && store != nil && storage.IsThumbnailSupportedImage(resolved, "") {
			if thumbPath, tErr := store.EnsureImageThumbnail(resolved, maxW); tErr == nil {
				w.Header().Set("Content-Type", "image/jpeg")
				w.Header().Set("X-Content-Type-Options", "nosniff")
				w.Header().Set("Cache-Control", "public, max-age=86400")
				http.ServeFile(w, r, thumbPath)
				return
			}
		}

		ext := strings.ToLower(filepath.Ext(resolved))
		switch ext {
		case ".html", ".htm", ".xhtml", ".js", ".mjs":
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Disposition", "attachment")
		case ".svg":
			w.Header().Set("Content-Type", "image/svg+xml")
		default:
			if mt := mime.TypeByExtension(ext); mt != "" {
				w.Header().Set("Content-Type", mt)
			}
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "public, max-age=3600")
		// http.ServeFile 原生支持 Accept-Ranges: bytes 与 206 Partial Content（MP4 拖拽播放）
		http.ServeFile(w, r, resolved)
	}
}
