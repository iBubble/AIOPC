package handlers_clip_ops

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// SubtitleCueItem 表示单条字幕时间轴，兼容 media-worker 与前端审片结构。
type SubtitleCueItem struct {
	Index    int     `json:"index,omitempty"`
	StartSec float64 `json:"start_sec"`
	EndSec   float64 `json:"end_sec"`
	Text     string  `json:"text"`
}

// parseSRT 解析标准 SRT 字幕文本为结构化字幕时间轴。
func parseSRT(raw string) []SubtitleCueItem {
	normalized := strings.ReplaceAll(strings.ReplaceAll(raw, "\r\n", "\n"), "\r", "\n")
	blocks := strings.Split(strings.TrimSpace(normalized), "\n\n")
	cues := make([]SubtitleCueItem, 0, len(blocks))
	for _, block := range blocks {
		lines := strings.Split(strings.TrimSpace(block), "\n")
		if len(lines) < 2 {
			continue
		}
		timeIdx := 0
		if !strings.Contains(lines[0], "-->") {
			timeIdx = 1
		}
		if timeIdx >= len(lines) || !strings.Contains(lines[timeIdx], "-->") {
			continue
		}
		parts := strings.Split(lines[timeIdx], "-->")
		if len(parts) != 2 {
			continue
		}
		startSec, ok1 := parseSRTTimestamp(parts[0])
		endSec, ok2 := parseSRTTimestamp(parts[1])
		if !ok1 || !ok2 || endSec <= startSec {
			continue
		}
		text := strings.TrimSpace(strings.Join(lines[timeIdx+1:], "\n"))
		if text == "" {
			continue
		}
		cues = append(cues, SubtitleCueItem{
			Index:    len(cues) + 1,
			StartSec: round3(startSec),
			EndSec:   round3(endSec),
			Text:     text,
		})
	}
	return cues
}

func parseSRTTimestamp(ts string) (float64, bool) {
	s := strings.TrimSpace(strings.ReplaceAll(ts, ",", "."))
	fields := strings.Split(s, ":")
	if len(fields) != 3 {
		return 0, false
	}
	h, err1 := strconv.Atoi(strings.TrimSpace(fields[0]))
	m, err2 := strconv.Atoi(strings.TrimSpace(fields[1]))
	sec, err3 := strconv.ParseFloat(strings.TrimSpace(fields[2]), 64)
	if err1 != nil || err2 != nil || err3 != nil {
		return 0, false
	}
	return float64(h*3600+m*60) + sec, true
}

// buildSRT 将字幕时间轴格式化为标准 SRT 文本。
func buildSRT(cues []SubtitleCueItem) string {
	var sb strings.Builder
	idx := 0
	for _, c := range cues {
		text := strings.TrimSpace(c.Text)
		if text == "" || c.EndSec <= c.StartSec {
			continue
		}
		idx++
		sb.WriteString(strconv.Itoa(idx))
		sb.WriteString("\n")
		sb.WriteString(formatSRTTimestamp(c.StartSec))
		sb.WriteString(" --> ")
		sb.WriteString(formatSRTTimestamp(c.EndSec))
		sb.WriteString("\n")
		sb.WriteString(text)
		sb.WriteString("\n\n")
	}
	return sb.String()
}

func formatSRTTimestamp(sec float64) string {
	if sec < 0 {
		sec = 0
	}
	totalMS := int64(math.Round(sec * 1000))
	ms := totalMS % 1000
	totalSec := totalMS / 1000
	s := totalSec % 60
	totalMin := totalSec / 60
	m := totalMin % 60
	h := totalMin / 60
	return fmt.Sprintf("%02d:%02d:%02d,%03d", h, m, s, ms)
}

func round3(v float64) float64 {
	return math.Round(v*1000) / 1000
}

func normalizeClipMode(mode string) (string, bool) {
	switch strings.TrimSpace(mode) {
	case "", "single_replay", "single_replay_slice":
		return "single_replay_slice", true
	case "multi_replay", "multi_replay_best":
		return "multi_replay_best", true
	case "multi_asset", "multi_asset_assemble":
		return "multi_asset_assemble", true
	default:
		return "", false
	}
}

func normalizeContentStructure(s string) (string, bool) {
	switch strings.TrimSpace(s) {
	case "", "full_qa":
		return "full_qa", true
	case "viewpoint_explain", "story_twist", "method_checklist", "product_demo", "long_essence",
		"golden_hook", "three_steps", "story_arc", "product_review", "highlight_reel":
		return strings.TrimSpace(s), true
	default:
		return "", false
	}
}

func normalizeFramingMode(s string) (string, bool) {
	switch strings.TrimSpace(s) {
	case "", "keep_full":
		return "keep_full", true
	case "crop_fill", "face_track", "dual_split":
		return strings.TrimSpace(s), true
	default:
		return "", false
	}
}
