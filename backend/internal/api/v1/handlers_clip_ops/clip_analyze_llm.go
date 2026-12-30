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
	Title           string               `json:"title"`
	SegmentType     string               `json:"segment_type,omitempty"`
	HighlightReason string               `json:"highlight_reason,omitempty"`
	StartSec        float64              `json:"start_sec"`
	EndSec          float64              `json:"end_sec"`
	StartFrame      int                  `json:"start_frame"`
	EndFrame        int                  `json:"end_frame"`
	FPS             float64              `json:"fps,omitempty"`
	SemanticScore   float64              `json:"semantic_score"`
	RiskFlags       []string             `json:"risk_flags"`
	RiskWords       []RiskWordHighlight  `json:"risk_words,omitempty"`
	SubtitleCues    []SubtitleCueItem    `json:"subtitle_cues"`
	Ranges          []CandidateRangeItem `json:"ranges_json,omitempty"`
	FaceTrackMeta   map[string]any       `json:"face_track_meta,omitempty"`
	ReviewNotes     string               `json:"review_notes,omitempty"`
}

func extractWordTimestampsFromASR(asr map[string]any, cues []SubtitleCueItem, cands []analyzedCandidate) []WordTimestamp {
	out := make([]WordTimestamp, 0)
	if asr != nil {
		if rawWords, ok := asr["words"]; ok && rawWords != nil {
			b, err := json.Marshal(rawWords)
			if err == nil {
				var list []map[string]any
				if json.Unmarshal(b, &list) == nil {
					for _, w := range list {
						txt := strFromAny(w["word"])
						if txt == "" {
							txt = strFromAny(w["text"])
						}
						if txt == "" {
							continue
						}
						s := floatFromAny(w["start_sec"])
						if s == 0 && w["start"] != nil {
							s = floatFromAny(w["start"])
						}
						e := floatFromAny(w["end_sec"])
						if e == 0 && w["end"] != nil {
							e = floatFromAny(w["end"])
						}
						if e <= s {
							e = s + 0.25
						}
						out = append(out, WordTimestamp{
							Word: txt, StartSec: round3(s), EndSec: round3(e), Confidence: floatFromAny(w["confidence"]),
						})
					}
				}
			}
		}
	}
	if len(out) == 0 {
		for _, c := range cues {
			parts := strings.Fields(c.Text)
			if len(parts) == 0 {
				continue
			}
			step := (c.EndSec - c.StartSec) / float64(len(parts))
			for idx, p := range parts {
				ws := round3(c.StartSec + float64(idx)*step)
				we := round3(ws + step)
				out = append(out, WordTimestamp{Word: p, StartSec: ws, EndSec: we})
			}
		}
	}
	for i := range out {
		for _, cand := range cands {
			if out[i].StartSec >= cand.StartSec && out[i].EndSec <= cand.EndSec && cand.SemanticScore >= 0.8 {
				out[i].IsHighlight = true
			}
			for _, rw := range cand.RiskWords {
				if rw.Word != "" && strings.Contains(out[i].Word, rw.Word) {
					out[i].RiskLevel = "yellow"
					out[i].RiskReason = rw.Category
				}
			}
		}
	}
	return out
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

// analyzeHighlightCandidates 调用 Local-First Qwen3.8-27B 基于 ASR 字幕识别高光候选切片、语义完整性与风险词标黄。
func analyzeHighlightCandidates(
	ctx context.Context, d *common.Deps, workspaceID, mode, structure, topicKeywords string,
	targetDurSec, candCount int, cues []SubtitleCueItem,
) []analyzedCandidate {
	cands, _, _ := analyzeHighlightCandidatesV2(ctx, d, workspaceID, mode, structure, topicKeywords, targetDurSec, candCount, "", 30.0, cues, false)
	return cands
}

// analyzeHighlightCandidatesV2 使用 Local-First Qwen3.8-27B 执行口播语义分段、高光评分、风险词标黄与多区间初始化。
func analyzeHighlightCandidatesV2(
	ctx context.Context, d *common.Deps, workspaceID, mode, structure, topicKeywords string,
	targetDurSec, candCount int, primaryAssetID string, fps float64, cues []SubtitleCueItem, allowExternal bool,
) ([]analyzedCandidate, string, string) {
	if fps <= 0 {
		fps = 30.0
	}
	var transcriptBuilder strings.Builder
	for _, c := range cues {
		transcriptBuilder.WriteString(fmt.Sprintf("[%.2fs-%.2fs] %s\n", c.StartSec, c.EndSec, c.Text))
	}
	if transcriptBuilder.Len() == 0 {
		transcriptBuilder.WriteString("[0.00s-10.00s] 源视频无语音转写，请按画面节奏生成默认候选切点。")
	}

	sysPrompt := "你是专业新媒体视频总剪辑师。根据带时间戳的全文字幕，挑选最具传播力和语义完整性的高光切片，识别广告法/平台合规敏感风险词并给出标黄建议。必须只输出严格 JSON 数组，不要输出多余说明。"
	userPrompt := fmt.Sprintf(
		"处理模式: %s\n内容结构: %s\n主题关键词: %s\n单条目标时长约 %d 秒，最多输出 %d 条候选。\n"+
			"每条元素 JSON 结构：{\"title\":\"标题\",\"segment_type\":\"golden_hook|core_viewpoint|story_twist|method_step|cta_summary\",\"highlight_reason\":\"高光依据\",\"start_sec\":0.0,\"end_sec\":15.0,\"semantic_score\":0.88,\"risk_flags\":[\"风险提示\"],\"risk_words\":[{\"word\":\"敏感词\",\"category\":\"绝对化/功效词\",\"suggestion\":\"替换建议\"}]}。\n"+
			"字幕全文：\n%s",
		mode, structure, topicKeywords, targetDurSec, candCount, transcriptBuilder.String(),
	)

	content, usedModel, engineSrc, err := runLLMChatLocalFirst(ctx, d, workspaceID, "super_agent", "qwen3.8-27b", allowExternal, []srvor.ChatMessage{
		{Role: "system", Content: sysPrompt},
		{Role: "user", Content: userPrompt},
	}, 0.3, 4096)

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
		enrichAnalyzedCandidate(&parsed[i], cues, primaryAssetID, fps, targetDurSec)
	}
	return parsed, defaultClipStr(usedModel, "qwen3.8-27b"), defaultClipStr(engineSrc, "srvor_local")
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

func enrichAnalyzedCandidate(cand *analyzedCandidate, cues []SubtitleCueItem, primaryAssetID string, fps float64, targetDurSec int) {
	if cand.EndSec <= cand.StartSec {
		cand.EndSec = cand.StartSec + float64(targetDurSec)
	}
	if fps <= 0 {
		fps = 30.0
	}
	cand.FPS = fps
	cand.StartFrame = int(math.Round(cand.StartSec * fps))
	cand.EndFrame = int(math.Round(cand.EndSec * fps))
	if cand.EndFrame <= cand.StartFrame {
		cand.EndFrame = cand.StartFrame + int(math.Round(5.0*fps))
	}
	if cand.SemanticScore <= 0 {
		cand.SemanticScore = 0.82
	}
	if cand.RiskFlags == nil {
		cand.RiskFlags = []string{}
	}
	subCues := sliceCuesInRange(cues, cand.StartSec, cand.EndSec)
	highlightedCues, hitRisks := scanRiskWordsForCues(subCues, cand.RiskWords)
	cand.SubtitleCues = highlightedCues
	cand.RiskWords = hitRisks
	flagSeen := map[string]bool{}
	for _, f := range cand.RiskFlags {
		flagSeen[f] = true
	}
	for _, rw := range hitRisks {
		tag := fmt.Sprintf("%s:%s", defaultClipStr(rw.Category, "敏感词"), rw.Word)
		if !flagSeen[tag] {
			flagSeen[tag] = true
			cand.RiskFlags = append(cand.RiskFlags, tag)
		}
	}
	ranges, minSF, maxEF, err := normalizeCandidateRanges(cand.Ranges, fps, "keep_full", primaryAssetID, cand.StartFrame, cand.EndFrame)
	if err == nil && len(ranges) > 0 {
		cand.Ranges = ranges
		cand.StartFrame = minSF
		cand.EndFrame = maxEF
	}
	cand.FaceTrackMeta = map[string]any{
		"segment_type":     defaultClipStr(cand.SegmentType, "highlight"),
		"highlight_reason": cand.HighlightReason,
		"risk_highlights":  hitRisks,
		"strategy":         "keep_full",
	}
	if cand.ReviewNotes == "" && len(hitRisks) > 0 {
		cand.ReviewNotes = fmt.Sprintf("检测到 %d 处标黄风险词，请核对口播台词", len(hitRisks))
	} else if cand.ReviewNotes == "" && cand.HighlightReason != "" {
		cand.ReviewNotes = cand.HighlightReason
	}
}
