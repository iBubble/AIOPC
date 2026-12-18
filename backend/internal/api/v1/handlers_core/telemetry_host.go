package handlers_core

import (
	"context"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ai-opc/opc-server/internal/config"
)

func collectHostStats(storageDir string) map[string]any {
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	load1, load5, load15 := readLoadAvg()
	totalMemMB, availMemMB := readSystemMemoryMB()
	usedMemPct := 0.0
	if totalMemMB > 0 {
		usedMemPct = float64(totalMemMB-availMemMB) * 100.0 / float64(totalMemMB)
	}
	diskPath := storageDir
	if diskPath == "" {
		diskPath = "."
	}
	if _, err := os.Stat("/mnt/data"); err == nil {
		diskPath = "/mnt/data"
	}
	diskTotalGB, diskFreeGB, diskUsedPct := readDiskStatsGB(diskPath)

	return map[string]any{
		"hostname":            sanitizedHostname(),
		"os":                  runtime.GOOS,
		"arch":                runtime.GOARCH,
		"cpu_cores":           runtime.NumCPU(),
		"go_cpus":             runtime.NumCPU(),
		"goroutines":          runtime.NumGoroutine(),
		"load_1m":             load1,
		"load_5m":             load5,
		"load_15m":            load15,
		"memory_total_mb":     totalMemMB,
		"memory_available_mb": availMemMB,
		"memory_used_percent": round2(usedMemPct),
		"go_alloc_mb":         round2(float64(mem.Alloc) / (1024 * 1024)),
		"go_sys_mb":           round2(float64(mem.Sys) / (1024 * 1024)),
		"disk_path":           diskPath,
		"disk_total_gb":       round2(diskTotalGB),
		"disk_free_gb":        round2(diskFreeGB),
		"disk_used_percent":   round2(diskUsedPct),
		"npu_isolation":       "pure_cpu_mode",
	}
}

func sanitizedHostname() string {
	if runtime.GOOS == "linux" && runtime.GOARCH == "arm64" {
		return "OPC-ARM64-NPU01"
	}
	return "OPC-DEV-NODE"
}

func readLoadAvg() (float64, float64, float64) {
	if raw, err := os.ReadFile("/proc/loadavg"); err == nil {
		fields := strings.Fields(string(raw))
		if len(fields) >= 3 {
			l1, _ := strconv.ParseFloat(fields[0], 64)
			l5, _ := strconv.ParseFloat(fields[1], 64)
			l15, _ := strconv.ParseFloat(fields[2], 64)
			return l1, l5, l15
		}
	}
	if runtime.GOOS == "darwin" {
		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		defer cancel()
		if out, err := exec.CommandContext(ctx, "sysctl", "-n", "vm.loadavg").Output(); err == nil {
			clean := strings.Trim(strings.TrimSpace(string(out)), "{}")
			fields := strings.Fields(clean)
			if len(fields) >= 3 {
				l1, _ := strconv.ParseFloat(fields[0], 64)
				l5, _ := strconv.ParseFloat(fields[1], 64)
				l15, _ := strconv.ParseFloat(fields[2], 64)
				return l1, l5, l15
			}
		}
	}
	return 0, 0, 0
}

func readSystemMemoryMB() (int64, int64) {
	if raw, err := os.ReadFile("/proc/meminfo"); err == nil {
		var totalKB, availKB int64
		for _, line := range strings.Split(string(raw), "\n") {
			fields := strings.Fields(line)
			if len(fields) < 2 {
				continue
			}
			v, _ := strconv.ParseInt(fields[1], 10, 64)
			if strings.HasPrefix(line, "MemTotal:") {
				totalKB = v
			} else if strings.HasPrefix(line, "MemAvailable:") {
				availKB = v
			}
		}
		if totalKB > 0 {
			return totalKB / 1024, availKB / 1024
		}
	}
	if runtime.GOOS == "darwin" {
		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		defer cancel()
		if out, err := exec.CommandContext(ctx, "sysctl", "-n", "hw.memsize").Output(); err == nil {
			if bytesVal, err := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64); err == nil {
				totalMB := bytesVal / (1024 * 1024)
				return totalMB, totalMB / 2
			}
		}
	}
	return 0, 0
}

func readDiskStatsGB(path string) (float64, float64, float64) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, 0, 0
	}
	total := float64(st.Blocks) * float64(st.Bsize)
	avail := float64(st.Bavail) * float64(st.Bsize)
	if total <= 0 {
		return 0, 0, 0
	}
	usedPct := (total - avail) * 100.0 / total
	const gb = 1024 * 1024 * 1024
	return total / gb, avail / gb, usedPct
}

func probeSRVORNodes(ctx context.Context, cfg config.SRVORConfig) map[string]any {
	avatarBase := strings.TrimRight(strings.TrimSpace(cfg.AvatarEngineURL), "/")
	if avatarBase == "" {
		avatarBase = "http://127.0.0.1:29132"
	}
	targets := map[string]string{
		"gateway":       cfg.GatewayURL + "/healthz",
		"llm_qwen":      cfg.LLMURL + "/v1/models",
		"llm_deepseek":  cfg.DeepSeekURL + "/v1/models",
		"t2i_zimage":    cfg.T2IURL + "/v1/models",
		"i2i_qwen":      cfg.I2IURL + "/v1/models",
		"video_h3":      cfg.VideoURL + "/v1/models",
		"music_yue2":    cfg.MusicURL + "/healthz",
		"voiceclone":    cfg.VoiceCloneURL + "/healthz",
		"cosyvoice3":    cfg.CosyVoiceURL + "/healthz",
		"subtitle":      cfg.SubtitleURL + "/healthz",
		"lipsync":       cfg.LipsyncURL + "/health",
		"avatar_engine": avatarBase + "/healthz",
	}
	serviceLabels := map[string]string{
		"avatar_engine": "Wan2.2-S2V-14B 全身数字人引擎",
	}
	services := make(map[string]any, len(targets))
	var mu sync.Mutex
	var wg sync.WaitGroup
	onlineCount := 0
	cli := &http.Client{Timeout: 2 * time.Second}

	for name, ep := range targets {
		wg.Add(1)
		go func(k, endpoint string) {
			defer wg.Done()
			start := time.Now()
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
			if err != nil {
				entry := map[string]any{"online": false, "endpoint": endpoint, "error": err.Error()}
				if lbl, has := serviceLabels[k]; has {
					entry["name"] = lbl
				}
				mu.Lock()
				services[k] = entry
				mu.Unlock()
				return
			}
			resp, err := cli.Do(req)
			lat := time.Since(start).Milliseconds()
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				entry := map[string]any{"online": false, "endpoint": endpoint, "latency_ms": lat, "error": err.Error()}
				if lbl, has := serviceLabels[k]; has {
					entry["name"] = lbl
				}
				services[k] = entry
				return
			}
			_ = resp.Body.Close()
			ok := resp.StatusCode >= 200 && resp.StatusCode < 300
			if ok {
				onlineCount++
			}
			entry := map[string]any{"online": ok, "status_code": resp.StatusCode, "endpoint": endpoint, "latency_ms": lat}
			if lbl, has := serviceLabels[k]; has {
				entry["name"] = lbl
			}
			services[k] = entry
		}(name, ep)
	}
	wg.Wait()
	return map[string]any{"online_count": onlineCount, "total_count": len(targets), "services": services}
}

func round2(v float64) float64 {
	return float64(int(v*100+0.5)) / 100
}
