package v1

import (
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/api/v1/handlers_admin"
	"github.com/ai-opc/opc-server/internal/api/v1/handlers_avatar_audio"
	"github.com/ai-opc/opc-server/internal/api/v1/handlers_clip_ops"
	"github.com/ai-opc/opc-server/internal/api/v1/handlers_core"
	"github.com/ai-opc/opc-server/internal/api/v1/handlers_visual"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
)

// NewRouter 装配全站中间件、健康检查、签名媒体直链、4 大业务子包及静态前端 SPA 托管。
func NewRouter(d *common.Deps) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{"https://opc.liukun.com", "http://localhost:5173", "http://127.0.0.1:5173", "http://127.0.0.1:29130"},
		AllowedMethods:   []string{"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-Request-ID"},
		ExposedHeaders:   []string{"Content-Disposition", "X-Request-ID"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	// 顶层健康检查（免鉴权）
	healthHandler := func(w http.ResponseWriter, r *http.Request) {
		common.OK(w, map[string]any{
			"status":    "ok",
			"service":   "opc-server",
			"version":   d.Config.AppVersion,
			"timestamp": time.Now(),
		})
	}
	r.Get("/healthz", healthHandler)

	// 公网 HMAC 签名媒体直链（供全驱数字人等外部云端渠道拉取本地上传人像/音频，支持 GET 与 HEAD 探活）
	signedMediaHandler := func(w http.ResponseWriter, r *http.Request) {
		token := chi.URLParam(r, "token")
		absPath, err := d.Storage.VerifySignedToken(token)
		if err != nil {
			common.Error(w, http.StatusForbidden, common.CodeForbidden, err.Error())
			return
		}
		if _, err := os.Stat(absPath); err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "媒体文件不存在")
			return
		}
		switch strings.ToLower(filepath.Ext(absPath)) {
		case ".html", ".htm", ".xhtml", ".svg", ".js", ".mjs":
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Disposition", "attachment")
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Accept-Ranges", "bytes")
		w.Header().Set("Cache-Control", "private, max-age=300")
		http.ServeFile(w, r, absPath)
	}
	r.Get("/media/s/{token}/{filename}", signedMediaHandler)
	r.Head("/media/s/{token}/{filename}", signedMediaHandler)

	// 公开只读种子静态媒体白名单挂载（/output/* 与 /api/v1/static/output/*，支持 ?thumb=1 缩略图与 MP4 Range 拖拽播放）
	outputHandler := newPublicOutputHandler(d.Config.OutputDir, d.Storage)
	r.Get("/output/*", outputHandler)
	r.Head("/output/*", outputHandler)

	// 统一 API v1 路由树（清晰拆分为 4 个独立子包供业务工蜂零冲突并行扩展）
	r.Route("/api/v1", func(api chi.Router) {
		api.Get("/healthz", healthHandler)
		api.Get("/static/output/*", outputHandler)
		api.Head("/static/output/*", outputHandler)
		handlers_core.RegisterRoutes(api, d)
		handlers_visual.RegisterRoutes(api, d)
		handlers_visual.RegisterGridStoryboardRoutes(api, d)
		handlers_avatar_audio.RegisterRoutes(api, d)
		handlers_clip_ops.RegisterRoutes(api, d)
		handlers_admin.RegisterRoutes(api, d)
	})

	// 静态前端资源与 SPA 历史路由回退
	if d.Config.FrontendDistDir != "" {
		mountSPA(r, d.Config.FrontendDistDir)
	}
	return r
}

// setNoCacheHTMLHeaders 禁用 HTML 入口文档缓存，确保版本发版后浏览器第一时间拉取最新资产清单。
func setNoCacheHTMLHeaders(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Expires", "0")
}

// serveNoCacheIndexHTML 使用 ServeContent 直接输出 200，避免 http.ServeFile 对 /index.html 触发 301 重定向。
func serveNoCacheIndexHTML(w http.ResponseWriter, req *http.Request, indexPath string) bool {
	f, err := os.Open(filepath.Clean(indexPath))
	if err != nil {
		return false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.IsDir() {
		return false
	}
	setNoCacheHTMLHeaders(w)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	http.ServeContent(w, req, "index.html", info.ModTime(), f)
	return true
}

func mountSPA(r chi.Router, distDir string) {
	absDist, err := filepath.Abs(distDir)
	if err != nil {
		return
	}
	if resolved, sErr := filepath.EvalSymlinks(absDist); sErr == nil {
		absDist = resolved
	}
	fileServer := http.FileServer(http.Dir(absDist))
	r.NotFound(func(w http.ResponseWriter, req *http.Request) {
		if strings.HasPrefix(req.URL.Path, "/api/") || strings.HasPrefix(req.URL.Path, "/media/") || strings.HasPrefix(req.URL.Path, "/output/") {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "请求的接口或资源不存在")
			return
		}
		if strings.Contains(req.URL.Path, "\\") || strings.Contains(req.URL.Path, "..") {
			common.Error(w, http.StatusForbidden, common.CodeForbidden, "非法静态资源路径")
			return
		}
		cleaned := strings.TrimLeft(path.Clean("/"+req.URL.Path), "/")
		if cleaned != "" && cleaned != "." {
			candidate := filepath.Join(absDist, filepath.FromSlash(cleaned))
			if strings.HasPrefix(candidate, absDist+string(filepath.Separator)) {
				if resolved, rErr := filepath.EvalSymlinks(candidate); rErr == nil && strings.HasPrefix(resolved, absDist+string(filepath.Separator)) {
					if info, sErr := os.Stat(resolved); sErr == nil && !info.IsDir() {
						if strings.EqualFold(filepath.Base(resolved), "index.html") {
							if serveNoCacheIndexHTML(w, req, resolved) {
								return
							}
						}
						if strings.HasPrefix(cleaned, "assets/") {
							w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
						} else {
							w.Header().Set("Cache-Control", "no-cache")
						}
						fileServer.ServeHTTP(w, req)
						return
					}
				}
			}
		}
		indexFile := filepath.Join(absDist, "index.html")
		if serveNoCacheIndexHTML(w, req, indexFile) {
			return
		}
		common.Error(w, http.StatusNotFound, common.CodeNotFound, "前端静态资源尚未构建或部署")
	})
}
