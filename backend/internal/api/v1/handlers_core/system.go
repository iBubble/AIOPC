package handlers_core

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
)

func handleTelemetry(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		common.OK(w, collectTelemetrySnapshot(r.Context(), d))
	}
}

func handleTelemetryStream(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "当前连接不支持流式响应")
			return
		}
		intervalSec, _ := strconv.Atoi(r.URL.Query().Get("interval"))
		if intervalSec < 2 || intervalSec > 30 {
			intervalSec = 5
		}

		w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache, no-transform")
		w.Header().Set("X-Accel-Buffering", "no")
		w.Header().Set("Connection", "keep-alive")
		w.WriteHeader(http.StatusOK)

		sendFrame := func() {
			snap := collectTelemetrySnapshot(r.Context(), d)
			raw, _ := json.Marshal(snap)
			_, _ = fmt.Fprintf(w, "event: system.telemetry\ndata: %s\n\n", raw)
			flusher.Flush()
		}
		sendFrame()

		dataTicker := time.NewTicker(time.Duration(intervalSec) * time.Second)
		pingTicker := time.NewTicker(20 * time.Second)
		defer dataTicker.Stop()
		defer pingTicker.Stop()

		ctx := r.Context()
		for {
			select {
			case <-ctx.Done():
				return
			case <-dataTicker.C:
				sendFrame()
			case <-pingTicker.C:
				_, _ = fmt.Fprint(w, ": ping\n\n")
				flusher.Flush()
			}
		}
	}
}

func handleSystemVersion(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		changelog := readChangelogExcerpt()
		common.OK(w, map[string]any{
			"version":          d.Config.AppVersion,
			"frontend_version": d.Config.AppVersion,
			"go_version":       runtime.Version(),
			"arch":             runtime.GOOS + "/" + runtime.GOARCH,
			"cpus":             runtime.NumCPU(),
			"public_base_url":  d.Config.PublicBaseURL,
			"changelog":        changelog,
		})
	}
}

func readChangelogExcerpt() string {
	candidates := []string{"../CHANGELOG.md", "./CHANGELOG.md", "/mnt/data/opc/CHANGELOG.md"}
	for _, p := range candidates {
		raw, err := os.ReadFile(filepath.Clean(p))
		if err == nil && len(raw) > 0 {
			lines := strings.Split(string(raw), "\n")
			if len(lines) > 60 {
				lines = lines[:60]
			}
			return strings.Join(lines, "\n")
		}
	}
	return ""
}

func handleSystemSettingsUpdate(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.DB == nil || d.DB.Pool == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接")
			return
		}
		var req struct {
			BrandName     *string         `json:"brand_name"`
			BrandSubtitle *string         `json:"brand_subtitle"`
			CopyrightText *string         `json:"copyright_text"`
			NavSwitches   map[string]bool `json:"nav_switches"`
			RateLimits    map[string]any  `json:"rate_limits"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}

		brand := map[string]string{
			"brand_name":     d.Config.BrandName,
			"brand_subtitle": d.Config.BrandSubtitle,
			"copyright_text": d.Config.CopyrightText,
		}
		var curRaw []byte
		if err := d.DB.Pool.QueryRow(r.Context(), `SELECT value FROM system_settings WHERE key='branding'`).Scan(&curRaw); err == nil {
			_ = json.Unmarshal(curRaw, &brand)
		}
		if req.BrandName != nil && strings.TrimSpace(*req.BrandName) != "" {
			brand["brand_name"] = strings.TrimSpace(*req.BrandName)
		}
		if req.BrandSubtitle != nil {
			brand["brand_subtitle"] = strings.TrimSpace(*req.BrandSubtitle)
		}
		if req.CopyrightText != nil {
			brand["copyright_text"] = strings.TrimSpace(*req.CopyrightText)
		}

		brandBytes, _ := json.Marshal(brand)
		if _, err := d.DB.Pool.Exec(r.Context(), `
			INSERT INTO system_settings(key, value, description, updated_at)
			VALUES('branding', $1::jsonb, '动态品牌名称、副标题与版权文案', NOW())
			ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value, updated_at=NOW()
		`, string(brandBytes)); err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "更新品牌设置失败")
			return
		}
		if req.NavSwitches != nil {
			navBytes, _ := json.Marshal(req.NavSwitches)
			_, _ = d.DB.Pool.Exec(r.Context(), `
				INSERT INTO system_settings(key, value, description, updated_at)
				VALUES('nav_switches', $1::jsonb, '导航模块动态开关', NOW())
				ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value, updated_at=NOW()
			`, string(navBytes))
		}
		if req.RateLimits != nil {
			rlBytes, _ := json.Marshal(req.RateLimits)
			_, _ = d.DB.Pool.Exec(r.Context(), `
				INSERT INTO system_settings(key, value, description, updated_at)
				VALUES('rate_limits', $1::jsonb, '全局请求限流与并发队列策略', NOW())
				ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value, updated_at=NOW()
			`, string(rlBytes))
		}
		// 立即清空引导缓存使新品牌实时生效
		bootstrapCacheMu.Lock()
		bootstrapCacheVal = nil
		bootstrapCacheMu.Unlock()

		common.OK(w, map[string]any{
			"updated":        true,
			"brand_name":     brand["brand_name"],
			"brand_subtitle": brand["brand_subtitle"],
			"copyright_text": brand["copyright_text"],
			"nav_switches":   req.NavSwitches,
			"rate_limits":    req.RateLimits,
		})
	}
}
