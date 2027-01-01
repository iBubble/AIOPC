package handlers_clip_ops

import (
	"math"
	"regexp"
	"strings"
	"unicode"
)

// ContextRiskItem 描述智能剪辑候选切片的上下文断章取义风险条目。
type ContextRiskItem struct {
	Code     string `json:"code"`
	Message  string `json:"message"`
	Severity string `json:"severity"` // review | warning
}

var (
	reRiskUnresolvedRef    = regexp.MustCompile(`(?i)^(?:这个|这些|这种|这件|那[个些种件]|他们|她们|它们|他[说是就也]|她[说是就也]|它[是就也]|所以|因此|那么|但是|然而)|^(?:this|that|these|those|he|she|they|it|so|therefore|however|but)\b`)
	reRiskQuestion         = regexp.MustCompile(`[？?]`)
	reRiskQualification    = regexp.MustCompile(`(?i)不适合|不建议|不能|不是|不要|并非|除非|只有|前提|仅限|如果|\b(?:not|never|cannot|can't|only|unless|provided|if|except)\b`)
	reRiskFollowingQual    = regexp.MustCompile(`(?i)^(?:但|不过|然而|只是|除非|前提|仅限|只有|要注意|需要注意|当然|实际上)|^(?:but|however|unless|except|only|provided|remember|actually)\b`)
	reRiskCommercialClaim  = regexp.MustCompile(`(?i)(?:[¥￥$]\s*\d|\d+(?:\.\d+)?\s*(?:元|美元|折|%|％)|免费|包邮|价格|收费|优惠|返现|每千次)`)
	reRiskCommercialCond   = regexp.MustCompile(`(?i)(?:仅限|限时|限量|满\s*\d|起购|起售|以上|以下|另算|不含|含税|运费|定金|尾款|有效期|折扣|优惠|[¥￥$]\s*\d|\d+(?:\.\d+)?\s*(?:元|美元|折|%|％)|\b(?:only|unless|except|shipping|tax|minimum)\b)`)
	reRiskUnfinishedClause = regexp.MustCompile(`(?i)(?:如果|因为|虽然|但是|除非|例如|比如|首先|第一|只要|一方面|的话)[，,:：\s]*$|\b(?:if|because|although|unless|for\s+example|first)[,:\s]*$`)
	reRiskOmittedQualifier = regexp.MustCompile(`(?i)不适合|不建议|不能|不是|不要|并非|除非|只有|前提|仅限|如果|但是|不过|然而|取决于|限时|限量|起购|起售|以上|以下|另算|不含|含税|运费|定金|尾款|有效期|\b(?:not|never|cannot|can't|only|unless|provided|if|except|however|but|shipping|tax)\b`)
	reFactualNumMarkers    = regexp.MustCompile(`\d+(?:[.,]\d+)*(?:%|％)?|[一二三四五六七八九十百千万亿两]+(?:元|美元|年|次|分钟|小时|天|成|倍)`)
	reFactualCondMarkers   = regexp.MustCompile(`(?i)不|没|无|非|未|仅|只|除非|如果|\b(?:unless|not|never|only)\b`)
	reGreetingNoise        = regexp.MustCompile(`(?i)欢迎|点赞|关注|感谢|来了|家人们|\b(?:subscribe|thank\s+you)\b`)
)

func collectWordsFromCues(cues []SubtitleCueItem) []WordTimestamp {
	var words []WordTimestamp
	for _, c := range cues {
		for _, w := range c.Words {
			if w.EndSec > w.StartSec {
				words = append(words, w)
			}
		}
	}
	return words
}

// protectSpokenRange 根据词级时间戳与相邻句边界保护切片起止点，避免切破单词或侵占相邻句首尾。
func protectSpokenRange(startSec, endSec, prevCueEnd, nextCueStart, maxDur float64, words []WordTimestamp) (float64, float64) {
	s, e := startSec, endSec
	origS, origE := s, e
	for _, w := range words {
		if w.EndSec <= w.StartSec {
			continue
		}
		if w.StartSec < origS-0.005 && w.EndSec > origS+0.005 {
			candS := math.Max(0, w.StartSec-0.02)
			if prevCueEnd > 0 && candS < prevCueEnd {
				candS = prevCueEnd
			}
			if candS < s {
				s = candS
			}
		}
		if w.StartSec < origE-0.005 && w.EndSec > origE+0.005 {
			candE := w.EndSec + 0.05
			if nextCueStart > 0 && candE > nextCueStart {
				candE = nextCueStart
			}
			if maxDur > 0 && candE > maxDur {
				candE = maxDur
			}
			if candE > e {
				e = candE
			}
		}
	}
	if prevCueEnd > 0 && s < prevCueEnd {
		s = prevCueEnd
	}
	if nextCueStart > 0 && e > nextCueStart {
		e = nextCueStart
	}
	if e <= s {
		e = s + 0.5
	}
	return round3(s), round3(e)
}

// auditCandidateContextRisks 对候选切片执行 12 项断章取义与上下文完整性审计。
func auditCandidateContextRisks(cand *analyzedCandidate, allCues []SubtitleCueItem, totalDur float64) []ContextRiskItem {
	risks := make([]ContextRiskItem, 0, 4)
	seen := map[string]bool{}
	add := func(code, msg, sev string) {
		if !seen[code] {
			seen[code] = true
			risks = append(risks, ContextRiskItem{Code: code, Message: msg, Severity: sev})
		}
	}
	var inside, before, after []SubtitleCueItem
	for _, c := range allCues {
		if c.EndSec > cand.StartSec && c.StartSec < cand.EndSec {
			inside = append(inside, c)
		} else if c.EndSec <= cand.StartSec {
			before = append(before, c)
		} else if c.StartSec >= cand.EndSec {
			after = append(after, c)
		}
	}
	var texts []string
	for _, c := range inside {
		texts = append(texts, strings.TrimSpace(c.Text))
		if c.StartSec < cand.StartSec-0.08 || c.EndSec > cand.EndSec+0.08 {
			add("sentence_boundary", "切点位于转写句子内部，请试听首尾是否完整", "review")
		}
	}
	joined := strings.Join(texts, "")
	if strings.TrimSpace(joined) == "" {
		add("missing_transcript", "当前范围没有可用转写，不能确认对白或上下文", "review")
	}
	if len(inside) > 0 {
		opening := strings.TrimSpace(inside[0].Text)
		if reRiskUnresolvedRef.MatchString(opening) {
			add("unresolved_reference", "开头出现指代或承接词，请确认脱离上文仍能理解", "review")
		}
		lastTxt := strings.TrimSpace(inside[len(inside)-1].Text)
		if reRiskUnfinishedClause.MatchString(lastTxt) {
			add("unfinished_clause", "结尾可能是未完成的条件、解释或列举，请核对下文", "review")
		}
		for i := 1; i < len(inside); i++ {
			if inside[i].StartSec-inside[i-1].EndSec > 5.0 {
				add("long_pause", "片段内存在超过 5 秒的转写间隔，请试听是否需要保留", "warning")
				break
			}
		}
	}
	if len(before) > 0 {
		prev := before[len(before)-1]
		if reRiskQuestion.MatchString(prev.Text) {
			add("preceding_question", "原片前一句是问题，请确认需要保留问题或补充题卡", "review")
		}
		startB := max(0, len(before)-2)
		var prevTwo strings.Builder
		for _, bc := range before[startB:] {
			prevTwo.WriteString(bc.Text)
		}
		if reRiskQualification.MatchString(prevTwo.String()) {
			add("preceding_qualification", "片段前邻近句出现否定或条件词，请核对是否影响本段含义", "review")
		}
		if reRiskCommercialClaim.MatchString(joined) && cand.StartSec-prev.EndSec <= 8.0 && reRiskCommercialCond.MatchString(prev.Text) {
			add("commercial_condition", "价格、优惠或收费说法紧邻其他交易条件，请核对是否需要连同条件保留", "review")
		}
	}
	if len(after) > 0 {
		next := after[0]
		if reRiskFollowingQual.MatchString(strings.TrimSpace(next.Text)) {
			add("following_qualification", "片段后紧邻转折或限定内容，请确认是否应延长结尾", "review")
		}
		if reRiskCommercialClaim.MatchString(joined) && next.StartSec-cand.EndSec <= 8.0 && reRiskCommercialCond.MatchString(next.Text) {
			add("commercial_condition", "价格、优惠或收费说法紧邻其他交易条件，请核对是否需要连同条件保留", "review")
		}
	}
	if len(cand.Ranges) > 1 {
		assetSet := map[string]bool{}
		for _, rg := range cand.Ranges {
			if rg.AssetID != "" {
				assetSet[rg.AssetID] = true
			}
		}
		if len(assetSet) > 1 {
			add("cross_source_edit", "片段组合了不同源素材，请核对论述顺序、人物和语境", "review")
		}
		for i := 1; i < len(cand.Ranges); i++ {
			prev, cur := cand.Ranges[i-1], cand.Ranges[i]
			if prev.AssetID != cur.AssetID {
				continue
			}
			if cur.StartSec < prev.EndSec-0.02 {
				add("source_order_changed", "原片顺序改变或范围重叠，请核对是否产生重复或原意变化", "review")
			} else if cur.StartSec-prev.EndSec > 0.7 {
				add("removed_context", "同一源片有跨段拼接，请核对被跳过的上下文", "review")
				var omitted strings.Builder
				for _, c := range allCues {
					if c.StartSec >= prev.EndSec-0.08 && c.EndSec <= cur.StartSec+0.08 {
						omitted.WriteString(c.Text)
					}
				}
				if reRiskOmittedQualifier.MatchString(omitted.String()) {
					add("skipped_qualification", "拼接跳过的原话包含否定、转折或交易条件，请听审并决定是否补回", "review")
				}
			}
		}
	}
	_ = totalDur
	return risks
}

var contextRiskPenalties = map[string]float64{
	"sentence_boundary":       6,
	"unresolved_reference":    10,
	"preceding_question":      10,
	"preceding_qualification": 14,
	"following_qualification": 14,
	"commercial_condition":    16,
	"unfinished_clause":       12,
	"long_pause":              5,
	"missing_transcript":      20,
	"cross_source_edit":       14,
	"source_order_changed":    16,
	"removed_context":         10,
	"skipped_qualification":   18,
}

func normalizeText2Grams(text string) map[string]struct{} {
	var runes []rune
	for _, r := range strings.ToLower(strings.TrimSpace(text)) {
		if unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsSymbol(r) {
			continue
		}
		runes = append(runes, r)
	}
	out := make(map[string]struct{})
	if len(runes) == 0 {
		return out
	}
	if len(runes) == 1 {
		out[string(runes)] = struct{}{}
		return out
	}
	for i := 0; i < len(runes)-1; i++ {
		out[string(runes[i:i+2])] = struct{}{}
	}
	return out
}

// compute2GramSimilarity 计算两段口播文本的字符 2-gram Jaccard 相似度，取值 [0, 1]。
func compute2GramSimilarity(a, b string) float64 {
	na := strings.TrimSpace(a)
	nb := strings.TrimSpace(b)
	if na == "" && nb == "" {
		return 1
	}
	if na == "" || nb == "" {
		return 0
	}
	if na == nb {
		return 1
	}
	ga := normalizeText2Grams(na)
	gb := normalizeText2Grams(nb)
	if len(ga) == 0 || len(gb) == 0 {
		return 0
	}
	inter := 0
	for k := range ga {
		if _, ok := gb[k]; ok {
			inter++
		}
	}
	union := len(ga) + len(gb) - inter
	if union <= 0 {
		return 0
	}
	return float64(inter) / float64(union)
}

// extractFactualMarkers 提取文本中的数字/百分比/价格/否定与条件关键词，用于后续事实锚点与幻觉校验。
func extractFactualMarkers(text string) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range reFactualNumMarkers.FindAllString(text, 12) {
		m = strings.TrimSpace(m)
		if m != "" && !seen[m] {
			seen[m] = true
			out = append(out, m)
		}
	}
	for _, m := range reFactualCondMarkers.FindAllString(text, 8) {
		m = strings.TrimSpace(m)
		if m != "" && !seen[m] {
			seen[m] = true
			out = append(out, m)
		}
	}
	return out
}

func candidateTranscriptText(c analyzedCandidate) string {
	var parts []string
	for _, cue := range c.SubtitleCues {
		if t := strings.TrimSpace(cue.Text); t != "" {
			parts = append(parts, t)
		}
	}
	if len(parts) > 0 {
		return strings.Join(parts, " ")
	}
	return strings.TrimSpace(c.Title + " " + c.HighlightReason)
}

func candidatePrimaryAssetID(c analyzedCandidate) string {
	for _, rg := range c.Ranges {
		if id := strings.TrimSpace(rg.AssetID); id != "" {
			return id
		}
	}
	return ""
}

func candidateTimeOverlap(a, b analyzedCandidate) float64 {
	pa, pb := candidatePrimaryAssetID(a), candidatePrimaryAssetID(b)
	if pa != "" && pb != "" && pa != pb {
		return 0
	}
	inter := math.Min(a.EndSec, b.EndSec) - math.Max(a.StartSec, b.StartSec)
	if inter <= 0 {
		return 0
	}
	minDur := math.Min(a.EndSec-a.StartSec, b.EndSec-b.StartSec)
	if minDur <= 0 {
		return 0
	}
	return inter / minDur
}

// computeCandidateHighlightScore 结合语义分、上下文断章惩罚与主题关键词计算 MMR 基础分。
func computeCandidateHighlightScore(cand analyzedCandidate, topicKeywords string, risks []ContextRiskItem) float64 {
	base := cand.SemanticScore * 100.0
	if base <= 0 {
		base = 55
	}
	dur := cand.EndSec - cand.StartSec
	if dur >= 8 && dur <= 90 {
		base += 6
	}
	txt := strings.ToLower(candidateTranscriptText(cand))
	for _, kw := range strings.FieldsFunc(strings.ToLower(topicKeywords), func(r rune) bool {
		return r == ',' || r == '，' || r == ' ' || r == ';'
	}) {
		kw = strings.TrimSpace(kw)
		if kw != "" && strings.Contains(txt, kw) {
			base += 4
			break
		}
	}
	var penalty float64
	for _, r := range risks {
		penalty += contextRiskPenalties[r.Code]
	}
	if penalty > 45 {
		penalty = 45
	}
	return base - penalty
}

// selectDiverseCandidatesMMR 使用 2-gram 文本相似度 + 时段重叠过滤执行最大边际相关性(MMR)去重选片。
func selectDiverseCandidatesMMR(cands []analyzedCandidate, topicKeywords string, risksByIdx [][]ContextRiskItem, maxCount int) []analyzedCandidate {
	if len(cands) == 0 {
		return nil
	}
	if maxCount <= 0 {
		maxCount = len(cands)
	}
	type scored struct {
		cand  analyzedCandidate
		base  float64
		text  string
		index int
	}
	pool := make([]scored, 0, len(cands))
	bestBase := -1e9
	for i, c := range cands {
		var rList []ContextRiskItem
		if i < len(risksByIdx) {
			rList = risksByIdx[i]
		}
		b := computeCandidateHighlightScore(c, topicKeywords, rList)
		if b > bestBase {
			bestBase = b
		}
		pool = append(pool, scored{cand: c, base: b, text: candidateTranscriptText(c), index: i})
	}
	filtered := make([]scored, 0, len(pool))
	for _, item := range pool {
		if item.base >= bestBase-24 || len(pool) <= maxCount {
			filtered = append(filtered, item)
		}
	}
	selected := make([]scored, 0, maxCount)
	used := make([]bool, len(filtered))
	for len(selected) < maxCount && len(selected) < len(filtered) {
		bestIdx := -1
		bestMMR := -1e9
		seenAsset := map[string]bool{}
		for _, s := range selected {
			if pa := candidatePrimaryAssetID(s.cand); pa != "" {
				seenAsset[pa] = true
			}
		}
		for i, item := range filtered {
			if used[i] {
				continue
			}
			dup := false
			mostSim := 0.0
			for _, s := range selected {
				sim := compute2GramSimilarity(item.text, s.text)
				ov := candidateTimeOverlap(item.cand, s.cand)
				if sim >= 0.72 || ov >= 0.65 {
					dup = true
					break
				}
				if sim > mostSim {
					mostSim = sim
				}
				if ov > mostSim {
					mostSim = ov
				}
			}
			if dup {
				used[i] = true
				continue
			}
			newSourceBonus := -3.0
			if pa := candidatePrimaryAssetID(item.cand); pa != "" && !seenAsset[pa] {
				newSourceBonus = 9.0
			}
			mmr := item.base + newSourceBonus - mostSim*11.0
			if bestIdx == -1 || mmr > bestMMR {
				bestIdx = i
				bestMMR = mmr
			}
		}
		if bestIdx == -1 {
			break
		}
		used[bestIdx] = true
		chosen := filtered[bestIdx]
		if chosen.cand.FaceTrackMeta == nil {
			chosen.cand.FaceTrackMeta = map[string]any{}
		}
		chosen.cand.FaceTrackMeta["mmr_score"] = round3(bestMMR)
		selected = append(selected, chosen)
	}
	out := make([]analyzedCandidate, 0, len(selected))
	for _, s := range selected {
		out = append(out, s.cand)
	}
	return out
}
