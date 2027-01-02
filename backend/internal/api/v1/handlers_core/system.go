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
		snap := collectTelemetrySnapshot(r.Context(), d)
		snap["target_version"] = "v2.0.0"
		snap["npu_slots"] = "NPU 2-7 (6×Ascend 910B4-1)"
		snap["hardware_boundaries"] = buildHardwareBoundaries()
		common.OK(w, snap)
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
			"version":             d.Config.AppVersion,
			"target_version":      "v2.0.0",
			"frontend_version":    d.Config.AppVersion,
			"go_version":          runtime.Version(),
			"arch":                runtime.GOOS + "/" + runtime.GOARCH,
			"cpus":                runtime.NumCPU(),
			"public_base_url":     d.Config.PublicBaseURL,
			"local_first":         true,
			"changelog":           changelog,
			"capability_matrix":   buildV2CapabilityMatrix(),
			"hardware_boundaries": buildHardwareBoundaries(),
		})
	}
}

func buildV2CapabilityMatrix() []map[string]any {
	return []map[string]any{
		{"name": "智能中枢 (Qwen3.8 Tool-Calling & Handoff)", "domain": "智能中枢", "version": "v2.0.0", "modules": []string{"ai-assistant"}, "engine": "Qwen3.8-27B (:29101)", "highlights": "多轮 SSE + 5 只读 Tool-Calling + Handoff 动作卡片 + 8×64MB 附件 + 导演包版本快照"},
		{"name": "视觉视频工坊 (fast_t2v & 局部重绘 & 9平台电商)", "domain": "视觉视频工坊", "version": "v2.0.0", "modules": []string{"image-gen", "video-gen", "product-360", "director-storyboard", "video-hd"}, "engine": "Z-Image (:29103) + Qwen-Edit (:29105) + MiniMax-H3 (:29102)", "highlights": "fast_t2v + 局部涂抹重绘 + 9平台电商超长图 + 720P/1080P/4K + 2K 关键帧精修"},
		{"name": "数字人与音频 (Wan2.2-S2V & YuE2 & 94音色)", "domain": "数字人与音频", "version": "v2.0.0", "modules": []string{"digital-human", "music-studio", "voice-lab"}, "engine": "Wan2.2-S2V-14B (:29132) + YuE2 (:29109) + VoiceClone/CosyVoice3", "highlights": "6大数字人模式 + 民乐防错译 + 94音色与19方言"},
		{"name": "复刻与运营矩阵 (四维分析 & Ref2VA & 智能剪辑v2)", "domain": "复刻与运营矩阵", "version": "v2.0.0", "modules": []string{"smart-clip", "video-analysis", "video-replica", "drama-workshop", "wechat-kf"}, "engine": "Media-Worker (:29131) + SRVOR-Subtitle (:29196) + H3 Ref2VA", "highlights": "四维视频分析 + Ref2VA <Picture i><Video 1> + 多区间审片/剪映OTIO + 短剧yt-dlp + 企微抖音闭环"},
		{"name": "资产与系统底座 (6×NPU & 血缘 & 积分退分)", "domain": "资产与系统底座", "version": "v2.0.0", "modules": []string{"character-lib", "asset-lib", "prompt-library", "history-projects", "system-center", "member-center"}, "engine": "PG16 (006迁移) + Redis7 + 6×Ascend 910B4-1", "highlights": "4,070角色库 + asset_lineage_edges 血缘 + 19+ LoRA 清单 + 37项积分退分闭环"},
	}
}

func buildHardwareBoundaryList() []string {
	return []string{
		"NPU 0–1 宿主机主业务严格隔离，OPC 仅调度/监控 NPU 2–7 (6×Ascend 910B4-1, 64GB HBM/卡)",
		"纯 CPU 隔离：ASCEND_RT_VISIBLE_DEVICES='' & CUDA_VISIBLE_DEVICES=''",
		":29102 MiniMax-H3 固定 24fps 4-15s、input_references <=9图+<=3视+<=3音(总<=12) + 单路 lora JSON，禁用 images[]/loras[]/AddGuide/TST",
		":29196 Depth-Anything-V2-Small ORT (~322ms/帧) 优先；离线无缝降级 pure-CPU (cpu_clay_normal_ao / cpu_temporal_depth)",
		"全帧视频超分走 CPU FFmpeg 4.2.4 + 可选 NPU5 qwen2511-upscale-2k 关键帧精修（未部署 SeedVR2/VACE/Real-ESRGAN）",
	}
}

func buildHardwareBoundaries() map[string]any {
	return map[string]any{
		"local_first":           true,
		"cpu_isolation":         "ASCEND_RT_VISIBLE_DEVICES='' & CUDA_VISIBLE_DEVICES=''（OPC 业务与 Media-Worker 严禁占用 NPU）",
		"npu_active_range":      "NPU 2–7（6×Ascend 910B4-1，64GB HBM/卡；NPU 0–1 主业务严格隔离禁止触碰）",
		"srvor_h3_contract":     ":29102 MiniMax-H3 固定 24fps、单段 4–15s、Ref2VA 上限 <=9图+<=3视+<=3音(总<=12, 视频MP4/MOV 2–15s <=50MB)、仅单路 lora JSON 对象（不支持 images[]/loras[]/AddGuide/TST）",
		"depth_whitemodel_mode": ":29196 Depth-Anything-V2-Small ORT (~322ms/帧) 优先；离线或测试环境自动无缝降级纯 CPU 引擎 (cpu_clay_normal_ao / cpu_temporal_depth)",
		"upscale_boundary":      "全帧视频超分使用 CPU FFmpeg 4.2.4 (Lanczos+hqdn3d+unsharp) + 可选 NPU5 qwen2511-upscale-2k 关键帧精修；未部署 SeedVR2/VACE/Real-ESRGAN 权重",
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
