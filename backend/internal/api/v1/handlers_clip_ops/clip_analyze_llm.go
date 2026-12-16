package handlers_clip_ops

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/srvor"
)

type analyzedCandidate struct {
	Title         string            `json:"title"`
	StartSec      float64           `json:"start_sec"`
	EndSec        float64           `json:"end_sec"`
	StartFrame    int               `json:"start_frame"`
	EndFrame      int               `json:"end_frame"`
	SemanticScore float64           `json:"semantic_score"`
	RiskFlags     []string          `json:"risk_flags"`
	SubtitleCues  []SubtitleCueItem `json:"subtitle_cues"`
}

func extractCuesFromMap(m map[string]any) []SubtitleCueItem {
	if m == nil {
		return nil
	}
	rawCues, ok := m["cues"]
	if !ok || rawCues == nil {
		return nil
	}
	b, err := json.Marshal(rawCues)
	if err != nil {
		return nil
	}
	var generic []map[string]any
	if err := json.Unmarshal(b, &generic); err != nil {
		return nil
	}
	out := make([]SubtitleCueItem, 0, len(generic))
	for i, item := range generic {
		s := floatFromAny(item["start_sec"])
		if s == 0 && item["start"] != nil {
			s = floatFromAny(item["start"])
		}
		e := floatFromAny(item["end_sec"])
		if e == 0 && item["end"] != nil {
			e = floatFromAny(item["end"])
		}
		txt := strFromAny(item["text"])
		if txt == "" {
			continue
		}
		if e <= s {
			e = s + 2.0
		}
		out = append(out, SubtitleCueItem{Index: i + 1, StartSec: round3(s), EndSec: round3(e), Text: txt})
	}
	return out
}

// analyzeHighlightCandidates 调用 Qwen3.8-27B 基于 ASR 字幕识别高光候选切片、语义完整性与风险提示。
func analyzeHighlightCandidates(
	ctx context.Context, d *common.Deps, workspaceID, mode, structure, topicKeywords string,
	targetDurSec, candCount int, cues []SubtitleCueItem,
) []analyzedCandidate {
	var transcriptBuilder strings.Builder
	for _, c := range cues {
		transcriptBuilder.WriteString(fmt.Sprintf("[%.2fs-%.2fs] %s\n", c.StartSec, c.EndSec, c.Text))
	}
	if transcriptBuilder.Len() == 0 {
		transcriptBuilder.WriteString("[0.00s-10.00s] 源视频无语音转写，请按画面节奏生成默认候选切点。")
	}

	sysPrompt := "你是专业新媒体视频总剪辑师。根据带时间戳的全文字幕，挑选最具传播力和语义完整性的高光切片。必须只输出严格 JSON 数组，不要输出多余说明。"
	userPrompt := fmt.Sprintf(
		"处理模式: %s\n内容结构: %s\n主题关键词: %s\n单条目标时长约 %d 秒，最多输出 %d 条候选。\n"+
			"每条元素 JSON 结构：{\"title\":\"标题\",\"start_sec\":0.0,\"end_sec\":15.0,\"semantic_score\":0.88,\"risk_flags\":[\"风险提示(无则空数组)\"]}。\n"+
			"字幕全文：\n%s",
		mode, structure, topicKeywords, targetDurSec, candCount, transcriptBuilder.String(),
	)

	content, _, err := runLLMChat(ctx, d, workspaceID, "", "qwen3.8-27b", []srvor.ChatMessage{
		{Role: "system", Content: sysPrompt},
		{Role: "user", Content: userPrompt},
	}, 0.3, 2048)

	var parsed []analyzedCandidate
	if err == nil && content != "" {
		clean := extractJSONBlock(content)
		if json.Unmarshal([]byte(clean), &parsed) != nil {
			var wrap struct {
				Candidates []analyzedCandidate `json:"candidates"`
			}
			if json.Unmarshal([]byte(clean), &wrap) == nil {
				parsed = wrap.Candidates
			}
		}
	}

	if len(parsed) == 0 {
		parsed = buildFallbackCandidates(cues, targetDurSec, candCount)
	}

	for i := range parsed {
		if parsed[i].EndSec <= parsed[i].StartSec {
			parsed[i].EndSec = parsed[i].StartSec + float64(targetDurSec)
		}
		parsed[i].StartFrame = int(math.Round(parsed[i].StartSec * 30.0))
		parsed[i].EndFrame = int(math.Round(parsed[i].EndSec * 30.0))
		if parsed[i].EndFrame <= parsed[i].StartFrame {
			parsed[i].EndFrame = parsed[i].StartFrame + 150
		}
		if parsed[i].SemanticScore <= 0 {
			parsed[i].SemanticScore = 0.82
		}
		if parsed[i].RiskFlags == nil {
			parsed[i].RiskFlags = []string{}
		}
		parsed[i].SubtitleCues = sliceCuesInRange(cues, parsed[i].StartSec, parsed[i].EndSec)
	}
	return parsed
}

func buildFallbackCandidates(cues []SubtitleCueItem, targetDurSec, candCount int) []analyzedCandidate {
	totalEnd := float64(targetDurSec)
	if len(cues) > 0 && cues[len(cues)-1].EndSec > 0 {
		totalEnd = cues[len(cues)-1].EndSec
	}
	if candCount <= 0 {
		candCount = 1
	}
	step := totalEnd / float64(candCount)
	if step < 3.0 {
		step = totalEnd
		candCount = 1
	}
	out := make([]analyzedCandidate, 0, candCount)
	for i := 0; i < candCount; i++ {
		s := round3(float64(i) * step)
		e := round3(math.Min(totalEnd, s+math.Min(step, float64(targetDurSec))))
		if e <= s {
			continue
		}
		out = append(out, analyzedCandidate{
			Title:         fmt.Sprintf("高光候选切片 #%d", i+1),
			StartSec:      s,
			EndSec:        e,
			SemanticScore: 0.80,
			RiskFlags:     []string{},
		})
	}
	return out
}

func sliceCuesInRange(cues []SubtitleCueItem, startSec, endSec float64) []SubtitleCueItem {
	out := make([]SubtitleCueItem, 0)
	for _, c := range cues {
		if c.EndSec >= startSec && c.StartSec <= endSec {
			out = append(out, SubtitleCueItem{
				Index:    len(out) + 1,
				StartSec: round3(math.Max(0, c.StartSec-startSec)),
				EndSec:   round3(math.Max(0.1, math.Min(endSec, c.EndSec)-startSec)),
				Text:     c.Text,
			})
		}
	}
	return out
}
