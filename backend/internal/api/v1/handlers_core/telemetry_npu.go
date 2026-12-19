package handlers_core

import (
	"context"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
)

// NPUDevice 描述单张昇腾 Ascend NPU 的实时只读采集指标。
type NPUDevice struct {
	ID          int     `json:"id"`
	Name        string  `json:"name"`
	Health      string  `json:"health"`
	PowerW      float64 `json:"power_w"`
	TempC       int     `json:"temp_c"`
	AICorePct   int     `json:"aicore_percent"`
	HBMUsedMB   int     `json:"hbm_used_mb"`
	HBMTotalMB  int     `json:"hbm_total_mb"`
	AssignedSvc string  `json:"assigned_service,omitempty"`
}

var (
	reNPULine1 = regexp.MustCompile(`^\|\s*(\d+)\s+([A-Za-z0-9\-]+)\s+\|\s*(\w+)\s+\|\s*([\d.]+)\s+(\d+)`)
	reNPULine2 = regexp.MustCompile(`(\d+)\s+(\d+)\s*/\s*(\d+)\s+(\d+)\s*/\s*(\d+)`)
)

func collectNPUMetrics(ctx context.Context) map[string]any {
	npuBin, err := exec.LookPath("npu-smi")
	if err != nil {
		return map[string]any{
			"available":   false,
			"mode":        "local_dev_fallback",
			"environment": runtime.GOOS + "/" + runtime.GOARCH,
			"message":     "当前为本地非昇腾开发环境（未检测到 npu-smi），部署至昇腾算力节点后自动采集 6×昇腾 910B4-1 NPU（NPU 2–7）实时指标",
			"devices":     []NPUDevice{},
		}
	}
	cmdCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	raw, err := exec.CommandContext(cmdCtx, npuBin, "info").Output()
	if err != nil {
		return map[string]any{
			"available":   false,
			"mode":        "npu_smi_error",
			"environment": runtime.GOOS + "/" + runtime.GOARCH,
			"message":     "执行只读 npu-smi info 失败: " + err.Error(),
			"devices":     []NPUDevice{},
		}
	}
	devices := parseNPUSMIOutput(string(raw))
	return map[string]any{
		"available":    true,
		"mode":         "ascend_npu_smi",
		"environment":  runtime.GOOS + "/" + runtime.GOARCH,
		"device_count": len(devices),
		"devices":      devices,
	}
}

func parseNPUSMIOutput(output string) []NPUDevice {
	slotLabels := map[int]string{
		2: "Z-Image-Turbo", 3: "Audio/Music/Lipsync",
		4: "Qwen3.8-27B", 5: "Qwen-Image-Edit-2511",
		6: "MiniMax-H3 (0/2)", 7: "MiniMax-H3 (1/2)",
	}
	lines := strings.Split(output, "\n")
	devices := make([]NPUDevice, 0, 6)
	var current *NPUDevice

	for _, line := range lines {
		t := strings.TrimSpace(line)
		if m := reNPULine1.FindStringSubmatch(t); len(m) == 6 {
			id, _ := strconv.Atoi(m[1])
			if id < 2 {
				// 跳过主业务占用的 NPU 0/1，防止其后续行被错误匹配到前序设备
				current = nil
				continue
			}
			pwr, _ := strconv.ParseFloat(m[4], 64)
			temp, _ := strconv.Atoi(m[5])
			devices = append(devices, NPUDevice{
				ID: id, Name: m[2], Health: m[3], PowerW: pwr, TempC: temp,
				AssignedSvc: slotLabels[id],
			})
			current = &devices[len(devices)-1]
			continue
		}
		if current != nil {
			if m := reNPULine2.FindStringSubmatch(t); len(m) == 6 {
				current.AICorePct, _ = strconv.Atoi(m[1])
				current.HBMUsedMB, _ = strconv.Atoi(m[4])
				current.HBMTotalMB, _ = strconv.Atoi(m[5])
				current = nil
			}
		}
	}
	return devices
}

func collectTelemetrySnapshot(ctx context.Context, d *common.Deps) map[string]any {
	probeCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	hostStats := collectHostStats(d.Config.StorageDir)
	npuStats := collectNPUMetrics(probeCtx)
	srvorSnap := probeSRVORNodes(probeCtx, d.Config.SRVOR)

	mediaOnline := false
	var mediaDetail any
	if d.Media != nil {
		if health, err := d.Media.Healthz(probeCtx); err == nil {
			mediaOnline = true
			mediaDetail = health
		}
	}
	return map[string]any{
		"host":         hostStats,
		"npu":          npuStats,
		"srvor":        srvorSnap,
		"media_worker": map[string]any{"online": mediaOnline, "detail": mediaDetail},
		"timestamp":    time.Now(),
	}
}
