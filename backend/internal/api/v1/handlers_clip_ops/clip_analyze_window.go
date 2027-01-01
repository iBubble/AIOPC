package handlers_clip_ops

import (
	"fmt"
	"math"
	"strings"
)

// clipIndexedSentence 为滑窗高光选段提供唯一句子编号(enum)与精确秒级边界。
type clipIndexedSentence struct {
	ID       string
	Index    int
	Cue      SubtitleCueItem
	StartSec float64
	EndSec   float64
	Text     string
}

type rawWindowCandidate struct {
	FirstID         string          `json:"first_id"`
	LastID          string          `json:"last_id"`
	Title           string          `json:"title"`
	SegmentType     string          `json:"segment_type"`
	HighlightReason string          `json:"highlight_reason"`
	StartSec        float64         `json:"start_sec"`
	EndSec          float64         `json:"end_sec"`
	SemanticScore   float64         `json:"semantic_score"`
	RiskWords       []rawRiskWordIn `json:"risk_words"`
}

type rawRiskWordIn struct {
	Word       string `json:"word"`
	Category   string `json:"category"`
	Suggestion string `json:"suggestion"`
}

const (
	clipAnalyzeWindowSize   = 100
	clipAnalyzeWindowStride = 90
)

func buildIndexedSentences(cues []SubtitleCueItem) []clipIndexedSentence {
	out := make([]clipIndexedSentence, 0, len(cues))
	for i, c := range cues {
		if strings.TrimSpace(c.Text) == "" && c.EndSec <= c.StartSec {
			continue
		}
		id := fmt.Sprintf("S%d", len(out)+1)
		out = append(out, clipIndexedSentence{
			ID:       id,
			Index:    i,
			Cue:      c,
			StartSec: round3(c.StartSec),
			EndSec:   round3(c.EndSec),
			Text:     strings.TrimSpace(c.Text),
		})
	}
	return out
}

// buildSentenceWindows 按 90 句步长滑窗切分（重叠扩展至 100 句），防止跨段边境遗漏与上下文溢出。
func buildSentenceWindows(sentences []clipIndexedSentence) [][]clipIndexedSentence {
	if len(sentences) == 0 {
		return nil
	}
	if len(sentences) <= clipAnalyzeWindowSize {
		return [][]clipIndexedSentence{sentences}
	}
	var batches [][]clipIndexedSentence
	for at := 0; at < len(sentences); at += clipAnalyzeWindowStride {
		end := at + clipAnalyzeWindowSize
		if end > len(sentences) {
			end = len(sentences)
		}
		batches = append(batches, sentences[at:end])
		if end == len(sentences) {
			break
		}
	}
	return batches
}

func buildWindowEnumPrompt(
	mode, structure, topicKeywords string, targetDurSec, batchIdx, totalBatches, wantCount int,
	batch []clipIndexedSentence,
) (string, string, map[string]clipIndexedSentence) {
	allowed := make(map[string]clipIndexedSentence, len(batch))
	enumIDs := make([]string, 0, len(batch))
	var lines strings.Builder
	for _, s := range batch {
		allowed[s.ID] = s
		enumIDs = append(enumIDs, s.ID)
		lines.WriteString(fmt.Sprintf("%s [%.2fs -> %.2fs] %s\n", s.ID, s.StartSec, s.EndSec, s.Text))
	}
	sysPrompt := "你是专业新媒体视频总剪辑师。根据带句号枚举的口播转写文本挑选传播力强、语义完整的高光切片，识别广告法/平台合规风险词。你必须严格从允许的句号枚举中选取 first_id 与 last_id，严禁捏造未出现的句号或时间码。只输出严格 JSON 数组。"
	userPrompt := fmt.Sprintf(
		"任务参数：剪辑模式=%s，结构偏好=%s，主题关键词=%s，目标单条时长=%ds，窗口=%d/%d，本窗口最多挑选 %d 条高光切片。\n"+
			"允许句号枚举(first_id / last_id 只能从此列表选择)：[%s]\n"+
			"转写明细：\n%s\n"+
			"输出格式：JSON 数组，每项包含 {\"first_id\":\"S1\",\"last_id\":\"S5\",\"title\":\"...\",\"segment_type\":\"golden_hook|pain_point|solution|cta|story\",\"highlight_reason\":\"...\",\"semantic_score\":0.88,\"risk_words\":[{\"word\":\"...\",\"category\":\"...\",\"suggestion\":\"...\"}]}。",
		mode, structure, topicKeywords, targetDurSec, batchIdx+1, totalBatches, wantCount,
		strings.Join(enumIDs, ","), lines.String(),
	)
	return sysPrompt, userPrompt, allowed
}

func resolveCandidateWindowBounds(
	raw rawWindowCandidate, batch []clipIndexedSentence, allowed map[string]clipIndexedSentence,
) (float64, float64, bool) {
	if len(batch) == 0 {
		return 0, 0, false
	}
	firstID := strings.TrimSpace(raw.FirstID)
	lastID := strings.TrimSpace(raw.LastID)
	if firstID != "" && lastID != "" {
		f, okF := allowed[firstID]
		l, okL := allowed[lastID]
		if !okF || !okL {
			return 0, 0, false
		}
		if f.StartSec > l.StartSec {
			f, l = l, f
		}
		return f.StartSec, math.Max(l.EndSec, f.StartSec+0.5), true
	}
	// 兼容仅返回 start_sec/end_sec 的旧模型或单测桩输出：严格钳制在当前窗口时间边界内
	winStart := batch[0].StartSec
	winEnd := batch[len(batch)-1].EndSec
	if raw.EndSec <= raw.StartSec {
		return 0, 0, false
	}
	s := math.Max(winStart, raw.StartSec)
	e := math.Min(winEnd, raw.EndSec)
	if e <= s {
		return 0, 0, false
	}
	return round3(s), round3(e), true
}

func adjacentCueBounds(cues []SubtitleCueItem, startSec, endSec float64) (prevEnd, nextStart float64) {
	for _, c := range cues {
		if c.EndSec <= startSec && c.EndSec > prevEnd {
			prevEnd = c.EndSec
		}
		if c.StartSec >= endSec && (nextStart == 0 || c.StartSec < nextStart) {
			nextStart = c.StartSec
		}
	}
	return prevEnd, nextStart
}
