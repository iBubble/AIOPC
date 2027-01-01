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

// analyzeHighlightCandidatesV2 使用 90 句滑窗批处理、句号枚举约束、词边界保护、12 项断章审计及 2-gram MMR 选片。
func analyzeHighlightCandidatesV2(
	ctx context.Context, d *common.Deps, workspaceID, mode, structure, topicKeywords string,
	targetDurSec, candCount int, primaryAssetID string, fps float64, cues []SubtitleCueItem, allowExternal bool,
) ([]analyzedCandidate, string, string) {
	if fps <= 0 {
		fps = 30.0
	}
	if candCount <= 0 {
		candCount = 3
	}
	sentences := buildIndexedSentences(cues)
	batches := buildSentenceWindows(sentences)
	allWords := collectWordsFromCues(cues)
	totalDur := float64(targetDurSec)
	for _, c := range cues {
		if c.EndSec > totalDur {
			totalDur = c.EndSec
		}
	}

	var rawCandidates []analyzedCandidate
	lastModel, lastEngine := "qwen3.8-27b", "srvor_local"
	if len(batches) > 0 {
		perBatchMax := max(2, candCount)
		for bIdx, batch := range batches {
			sysP, userP, allowed := buildWindowEnumPrompt(mode, structure, topicKeywords, targetDurSec, bIdx, len(batches), perBatchMax, batch)
			content, usedModel, engineSrc, err := runLLMChatLocalFirst(ctx, d, workspaceID, "super_agent", "qwen3.8-27b", allowExternal, []srvor.ChatMessage{
				{Role: "system", Content: sysP},
				{Role: "user", Content: userP},
			}, 0.3, 4096)
			if usedModel != "" {
				lastModel = usedModel
			}
			if engineSrc != "" {
				lastEngine = engineSrc
			}
			if err != nil || strings.TrimSpace(content) == "" {
				continue
			}
			clean := extractJSONBlock(content)
			var batchRaw []rawWindowCandidate
			if json.Unmarshal([]byte(clean), &batchRaw) != nil {
				var wrap struct {
					Candidates []rawWindowCandidate `json:"candidates"`
				}
				if json.Unmarshal([]byte(clean), &wrap) == nil {
					batchRaw = wrap.Candidates
				}
			}
			for _, rw := range batchRaw {
				sSec, eSec, ok := resolveCandidateWindowBounds(rw, batch, allowed)
				if !ok {
					continue
				}
				cand := analyzedCandidate{
					Title:           rw.Title,
					SegmentType:     rw.SegmentType,
					HighlightReason: rw.HighlightReason,
					StartSec:        sSec,
					EndSec:          eSec,
					SemanticScore:   rw.SemanticScore,
					RiskFlags:       []string{},
				}
				for _, item := range rw.RiskWords {
					if strings.TrimSpace(item.Word) != "" {
						cand.RiskWords = append(cand.RiskWords, RiskWordHighlight{
							Word:       item.Word,
							Category:   item.Category,
							Suggestion: item.Suggestion,
						})
					}
				}
				rawCandidates = append(rawCandidates, cand)
			}
		}
	}
	if len(rawCandidates) == 0 {
		rawCandidates = buildFallbackCandidates(cues, targetDurSec, candCount)
	}
	risksByIdx := make([][]ContextRiskItem, len(rawCandidates))
	for i := range rawCandidates {
		prevEnd, nextStart := adjacentCueBounds(cues, rawCandidates[i].StartSec, rawCandidates[i].EndSec)
		rawCandidates[i].StartSec, rawCandidates[i].EndSec = protectSpokenRange(
			rawCandidates[i].StartSec, rawCandidates[i].EndSec, prevEnd, nextStart, totalDur, allWords,
		)
		enrichAnalyzedCandidate(&rawCandidates[i], cues, primaryAssetID, fps, targetDurSec)
		risks := auditCandidateContextRisks(&rawCandidates[i], cues, totalDur)
		risksByIdx[i] = risks
		if rawCandidates[i].FaceTrackMeta == nil {
			rawCandidates[i].FaceTrackMeta = map[string]any{}
		}
		codes := make([]string, 0, len(risks))
		for _, r := range risks {
			codes = append(codes, r.Code)
			if r.Severity == "review" {
				rawCandidates[i].RiskFlags = append(rawCandidates[i].RiskFlags, fmt.Sprintf("断章风险:%s", r.Code))
			}
		}
		rawCandidates[i].FaceTrackMeta["context_risks"] = risks
		rawCandidates[i].FaceTrackMeta["context_risk_codes"] = codes
		rawCandidates[i].FaceTrackMeta["factual_markers"] = extractFactualMarkers(candidateTranscriptText(rawCandidates[i]))
	}
	selected := selectDiverseCandidatesMMR(rawCandidates, topicKeywords, risksByIdx, candCount)
	if len(selected) == 0 {
		selected = rawCandidates
	}
	return selected, defaultClipStr(lastModel, "qwen3.8-27b"), defaultClipStr(lastEngine, "srvor_local")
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
