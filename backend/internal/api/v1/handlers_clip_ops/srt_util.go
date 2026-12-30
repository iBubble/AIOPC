package handlers_clip_ops

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// RiskWordHighlight 表示风险词标黄定位条目。
type RiskWordHighlight struct {
	Word       string  `json:"word"`
	Category   string  `json:"category,omitempty"`
	Severity   string  `json:"severity,omitempty"` // yellow | warn
	Suggestion string  `json:"suggestion,omitempty"`
	CueIndex   int     `json:"cue_index,omitempty"`
	StartSec   float64 `json:"start_sec,omitempty"`
	EndSec     float64 `json:"end_sec,omitempty"`
}

// WordTimestamp 表示词级 ASR 时间戳与高光/风险标注。
type WordTimestamp struct {
	Word        string  `json:"word"`
	StartSec    float64 `json:"start_sec"`
	EndSec      float64 `json:"end_sec"`
	Confidence  float64 `json:"confidence,omitempty"`
	IsHighlight bool    `json:"is_highlight,omitempty"`
	RiskLevel   string  `json:"risk_level,omitempty"` // "" | "yellow"
	RiskReason  string  `json:"risk_reason,omitempty"`
}

// CandidateRangeItem 表示候选切片内的多区间帧级剪辑段（落库 ranges_json）。
type CandidateRangeItem struct {
	ID          string  `json:"id"`
	AssetID     string  `json:"asset_id,omitempty"`
	StartFrame  int     `json:"start_frame"`
	EndFrame    int     `json:"end_frame"`
	StartSec    float64 `json:"start_sec"`
	EndSec      float64 `json:"end_sec"`
	FPS         float64 `json:"fps,omitempty"`
	FramingMode string  `json:"framing_mode,omitempty"`
	Volume      float64 `json:"volume,omitempty"`
	Label       string  `json:"label,omitempty"`
}

// SubtitleCueItem 表示单条字幕时间轴，兼容 media-worker 与前端审片结构。
type SubtitleCueItem struct {
	Index          int                 `json:"index,omitempty"`
	StartSec       float64             `json:"start_sec"`
	EndSec         float64             `json:"end_sec"`
	Text           string              `json:"text"`
	Words          []WordTimestamp     `json:"words,omitempty"`
	RiskWords      []RiskWordHighlight `json:"risk_words,omitempty"`
	HasRisk        bool                `json:"has_risk,omitempty"`
	HighlightColor string              `json:"highlight_color,omitempty"`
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
	case "crop_fill", "face_track", "portrait_follow", "dual_split":
		return strings.TrimSpace(s), true
	default:
		return "", false
	}
}

var builtinRiskLexicon = []struct {
	word       string
	category   string
	suggestion string
}{
	{"最", "绝对化极限词", "建议改为「更」或「优质」"},
	{"第一", "绝对化极限词", "建议改为「行业前列」"},
	{"唯一", "绝对化极限词", "建议改为「特色」"},
	{"绝对", "绝对化承诺", "建议改为「力求」"},
	{"100%", "绝对化承诺", "建议补充实测条件或改为「高比例」"},
	{"全网最低", "价格夸大词", "建议改为「限时优惠价」"},
	{"根治", "医疗功效违禁词", "建议改为「改善/缓解」"},
	{"包治", "医疗功效违禁词", "建议移除功效承诺"},
	{"保本", "金融收益承诺", "建议提示投资风险"},
	{"稳赚", "金融收益承诺", "建议改为「理性评估」"},
	{"国家级", "资质夸大词", "建议改为「专业标准」"},
}

// scanRiskWordsForCues 结合内置词库与大模型风险词对字幕条目做黄色风险标定，并返回全量风险词列表。
func scanRiskWordsForCues(cues []SubtitleCueItem, extraRisks []RiskWordHighlight) ([]SubtitleCueItem, []RiskWordHighlight) {
	out := make([]SubtitleCueItem, len(cues))
	allRisks := make([]RiskWordHighlight, 0)
	for i, c := range cues {
		item := c
		var hits []RiskWordHighlight
		seenWord := map[string]bool{}
		for _, r := range extraRisks {
			w := strings.TrimSpace(r.Word)
			if w == "" || !strings.Contains(item.Text, w) || seenWord[w] {
				continue
			}
			seenWord[w] = true
			hits = append(hits, RiskWordHighlight{
				Word: w, Category: defaultClipStr(r.Category, "语义风险词"),
				Severity: "yellow", Suggestion: r.Suggestion,
				CueIndex: item.Index, StartSec: item.StartSec, EndSec: item.EndSec,
			})
		}
		for _, lex := range builtinRiskLexicon {
			if strings.Contains(item.Text, lex.word) && !seenWord[lex.word] {
				seenWord[lex.word] = true
				hits = append(hits, RiskWordHighlight{
					Word: lex.word, Category: lex.category, Severity: "yellow", Suggestion: lex.suggestion,
					CueIndex: item.Index, StartSec: item.StartSec, EndSec: item.EndSec,
				})
			}
		}
		if len(hits) > 0 {
			item.RiskWords = hits
			item.HasRisk = true
			item.HighlightColor = "yellow"
			allRisks = append(allRisks, hits...)
		}
		out[i] = item
	}
	return out, allRisks
}

// normalizeCandidateRanges 规范化并校验候选切片多区间 ranges_json（单段兜底保底）。
func normalizeCandidateRanges(in []CandidateRangeItem, defaultFPS float64, defaultFraming, defaultAssetID string, fallbackStartF, fallbackEndF int) ([]CandidateRangeItem, int, int, error) {
	if defaultFPS <= 0 {
		defaultFPS = 30.0
	}
	if defaultFraming == "" {
		defaultFraming = "keep_full"
	}
	if len(in) == 0 {
		if fallbackEndF <= fallbackStartF {
			return nil, 0, 0, fmt.Errorf("出点帧号必须大于入点帧号")
		}
		in = []CandidateRangeItem{{
			ID: "rng_1", AssetID: defaultAssetID, StartFrame: fallbackStartF, EndFrame: fallbackEndF,
			FPS: defaultFPS, FramingMode: defaultFraming, Volume: 1.0, Label: "主片段",
		}}
	}
	out := make([]CandidateRangeItem, 0, len(in))
	minStart, maxEnd := -1, 0
	for i, r := range in {
		fps := r.FPS
		if fps <= 0 {
			fps = defaultFPS
		}
		sf, ef := r.StartFrame, r.EndFrame
		if sf == 0 && r.StartSec > 0 {
			sf = int(math.Round(r.StartSec * fps))
		}
		if ef == 0 && r.EndSec > 0 {
			ef = int(math.Round(r.EndSec * fps))
		}
		if sf < 0 || ef <= sf {
			return nil, 0, 0, fmt.Errorf("第 %d 段区间帧范围无效（start_frame=%d, end_frame=%d）", i+1, sf, ef)
		}
		fm, okFM := normalizeFramingMode(defaultClipStr(r.FramingMode, defaultFraming))
		if !okFM {
			return nil, 0, 0, fmt.Errorf("第 %d 段不支持的构图策略: %s", i+1, r.FramingMode)
		}
		vol := r.Volume
		if vol <= 0 {
			vol = 1.0
		} else if vol > 4.0 {
			vol = 4.0
		}
		rid := strings.TrimSpace(r.ID)
		if rid == "" {
			rid = fmt.Sprintf("rng_%d", i+1)
		}
		out = append(out, CandidateRangeItem{
			ID: rid, AssetID: defaultClipStr(r.AssetID, defaultAssetID),
			StartFrame: sf, EndFrame: ef, StartSec: round3(float64(sf) / fps), EndSec: round3(float64(ef) / fps),
			FPS: fps, FramingMode: fm, Volume: round3(vol), Label: strings.TrimSpace(r.Label),
		})
		if minStart < 0 || sf < minStart {
			minStart = sf
		}
		if ef > maxEnd {
			maxEnd = ef
		}
	}
	return out, minStart, maxEnd, nil
}
