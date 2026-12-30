package handlers_visual

import (
	"fmt"
	"math"
	"strings"
)

// DirectorShot 表示单段视频内的单个精细镜头节点（段内 0.000 起算）。
type DirectorShot struct {
	ID               string  `json:"id"`
	StartS           float64 `json:"start_s"`
	EndS             float64 `json:"end_s"`
	StartMs          int     `json:"start_ms"`
	EndMs            int     `json:"end_ms"`
	StartTimecode    string  `json:"start_timecode"`
	EndTimecode      string  `json:"end_timecode"`
	NarrativePurpose string  `json:"narrative_purpose"`
	Composition      string  `json:"composition"`
	Camera           string  `json:"camera"`
	Action           string  `json:"action"`
	Audio            string  `json:"audio"`
}

// DirectorSourceLedgerItem 记录创意素材与研究参考的版权与使用边界。
type DirectorSourceLedgerItem struct {
	ID         string `json:"id"`
	Role       string `json:"role"`
	Origin     string `json:"origin"`
	Status     string `json:"status"`
	AllowedUse string `json:"allowed_use"`
	Risk       string `json:"risk,omitempty"`
}

// DirectorSegmentValidation 记录单段分镜的 0.000 覆盖与 H3 语法校验结果。
type DirectorSegmentValidation struct {
	SegmentID       string   `json:"segment_id"`
	Index           int      `json:"index"`
	DurationS       float64  `json:"duration_s"`
	ShotCount       int      `json:"shot_count"`
	TimelineValid   bool     `json:"timeline_valid"`
	OffsetCorrected bool     `json:"offset_corrected"`
	H3Valid         bool     `json:"h3_valid"`
	H3Repaired      bool     `json:"h3_repaired"`
	Errors          []string `json:"errors,omitempty"`
}

// DirectorValidationReport 持久化到 director_scripts.validation_report 并回传前端。
type DirectorValidationReport struct {
	Valid               bool                        `json:"valid"`
	ModelUsed           string                      `json:"model_used,omitempty"`
	StrategyID          string                      `json:"creative_strategy_id,omitempty"`
	TemplateID          string                      `json:"production_template_id,omitempty"`
	ExpectedSegments    int                         `json:"expected_segments"`
	ActualSegments      int                         `json:"actual_segments"`
	ActualStoryBeats    int                         `json:"actual_story_beats"`
	StoryBeatsMatched   bool                        `json:"story_beats_matched"`
	TimelineNormalized  bool                        `json:"timeline_normalized"`
	OffsetCorrectedSegs []string                    `json:"offset_corrected_segments,omitempty"`
	ShotCoverageOK      bool                        `json:"shot_coverage_ok"`
	H3Validated         bool                        `json:"h3_validated"`
	H3Repaired          bool                        `json:"h3_repaired"`
	RepairAttempted     bool                        `json:"repair_attempted"`
	RepairSucceeded     bool                        `json:"repair_succeeded"`
	TruncationRetried   bool                        `json:"truncation_retried"`
	MaxTokensUsed       int                         `json:"max_tokens_used,omitempty"`
	SegmentReports      []DirectorSegmentValidation `json:"segment_reports,omitempty"`
	Errors              []string                    `json:"errors,omitempty"`
	Warnings            []string                    `json:"warnings,omitempty"`
	QualityChecks       []string                    `json:"quality_checks,omitempty"`
}

var validDirectorSourceStatuses = map[string]bool{
	"user-provided":     true,
	"verified-official": true,
	"licensed":          true,
	"study-only":        true,
	"unknown":           true,
	"blocked":           true,
}

func roundSec3(v float64) float64 {
	return math.Round(v*1000) / 1000
}

func assertShotCoverage(shots []DirectorShot, duration float64, segmentID string) error {
	if len(shots) == 0 {
		return fmt.Errorf("%s 缺少镜头表 shots", segmentID)
	}
	cursor := 0.0
	for i, shot := range shots {
		start, end := shot.StartS, shot.EndS
		if math.IsNaN(start) || math.IsNaN(end) || math.IsInf(start, 0) || math.IsInf(end, 0) ||
			math.Abs(start-cursor) > 0.001 || end <= start || end > duration+0.001 {
			return fmt.Errorf("%s 的 SHOT-%d 时间范围无效：收到 %.3f → %.3f 秒；段内 start_s 应为 %.3f，end_s 须大于 start_s 且不超过 %.3f",
				segmentID, i+1, start, end, cursor, duration)
		}
		cursor = end
	}
	if math.Abs(cursor-duration) > 0.001 {
		return fmt.Errorf("%s 镜头未覆盖完整 %.3f 秒（仅覆盖至 %.3f 秒）", segmentID, duration, cursor)
	}
	return nil
}

// NormalizeShotTimeline 移植自原版 director-studio.cjs：校验段内 0.000 连续覆盖，仅当整段为完整累计偏移时自动修正。
func NormalizeShotTimeline(shots []DirectorShot, duration float64, segmentID string, editStart float64) ([]DirectorShot, bool, error) {
	finalize := func(src []DirectorShot) []DirectorShot {
		out := make([]DirectorShot, len(src))
		for i, s := range src {
			s.ID = fmt.Sprintf("%s-SHOT-%02d", segmentID, i+1)
			s.StartS = roundSec3(s.StartS)
			s.EndS = roundSec3(s.EndS)
			s.StartMs = int(math.Round(s.StartS * 1000))
			s.EndMs = int(math.Round(s.EndS * 1000))
			s.StartTimecode = FormatH3ShotTime(s.StartS)
			s.EndTimecode = FormatH3ShotTime(s.EndS)
			out[i] = s
		}
		return out
	}
	localErr := assertShotCoverage(shots, duration, segmentID)
	if localErr == nil {
		return finalize(shots), false, nil
	}
	if editStart <= 0 || len(shots) == 0 {
		return nil, false, localErr
	}
	shifted := make([]DirectorShot, len(shots))
	for i, s := range shots {
		s.StartS = roundSec3(s.StartS - editStart)
		s.EndS = roundSec3(s.EndS - editStart)
		shifted[i] = s
	}
	if err := assertShotCoverage(shifted, duration, segmentID); err != nil {
		return nil, false, localErr
	}
	return finalize(shifted), true, nil
}

// NormalizeDirectorSourceLedger 清洗并合并来源台账，隔离 study-only / unknown / blocked 非授权来源。
func NormalizeDirectorSourceLedger(items []DirectorSourceLedgerItem) ([]DirectorSourceLedgerItem, []string) {
	if len(items) == 0 {
		return []DirectorSourceLedgerItem{}, nil
	}
	seen := make(map[string]bool, len(items))
	out := make([]DirectorSourceLedgerItem, 0, len(items))
	var warnings []string
	for i, it := range items {
		if len(out) >= 30 {
			break
		}
		id := strings.TrimSpace(it.ID)
		if id == "" {
			id = fmt.Sprintf("SRC-%02d", i+1)
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		status := strings.ToLower(strings.TrimSpace(it.Status))
		if !validDirectorSourceStatuses[status] {
			status = "unknown"
		}
		role := strings.TrimSpace(it.Role)
		if role == "" {
			role = "reference"
		}
		origin := strings.TrimSpace(it.Origin)
		if origin == "" {
			origin = "user request"
		}
		allowed := strings.TrimSpace(it.AllowedUse)
		if allowed == "" {
			if status == "study-only" {
				allowed = "仅用于抽象方法研究，不进入生成包"
			} else {
				allowed = "仅用于本次导演方案"
			}
		}
		if status == "study-only" || status == "unknown" || status == "blocked" {
			warnings = append(warnings, fmt.Sprintf("来源 %s (%s) 状态为 %s，禁止直接注入生成资产", id, role, status))
		}
		out = append(out, DirectorSourceLedgerItem{
			ID: id, Role: role, Origin: origin, Status: status,
			AllowedUse: allowed, Risk: strings.TrimSpace(it.Risk),
		})
	}
	return out, warnings
}

func parseDirectorShots(raw any) []DirectorShot {
	arr, ok := raw.([]any)
	if !ok || len(arr) == 0 {
		if typed, ok2 := raw.([]DirectorShot); ok2 {
			return typed
		}
		return nil
	}
	out := make([]DirectorShot, 0, len(arr))
	for _, item := range arr {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		startVal, hasStart := m["start_s"]
		if !hasStart {
			startVal = m["startS"]
		}
		endVal, hasEnd := m["end_s"]
		if !hasEnd {
			endVal = m["endS"]
		}
		out = append(out, DirectorShot{
			ID:               firstNonEmptyStr(m, "id"),
			StartS:           toFloat(startVal),
			EndS:             toFloat(endVal),
			NarrativePurpose: firstNonEmptyStr(m, "narrative_purpose", "narrativePurpose", "purpose"),
			Composition:      firstNonEmptyStr(m, "composition"),
			Camera:           firstNonEmptyStr(m, "camera", "camera_movement"),
			Action:           firstNonEmptyStr(m, "action"),
			Audio:            firstNonEmptyStr(m, "audio", "audio_bgm"),
		})
	}
	return out
}

func mergeUniqueStrings(groups ...[]string) []string {
	seen := map[string]bool{}
	out := make([]string, 0)
	for _, grp := range groups {
		for _, item := range grp {
			s := strings.TrimSpace(item)
			if s == "" || seen[s] {
				continue
			}
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// ValidateAndNormalizeDirectorRecord 统一执行 storyBeats/segments 数量一致、段内 0.000 时间轴归一化与 H3 语法校验自修。
func ValidateAndNormalizeDirectorRecord(
	rec *directorScriptRecord,
	expectedSegCount, segDurationSec int,
	h3Mode, brief string,
	templateChecks []string,
	inputLedger []DirectorSourceLedgerItem,
) *DirectorValidationReport {
	if expectedSegCount <= 0 {
		expectedSegCount = 1
	}
	if segDurationSec <= 0 || segDurationSec > 10 {
		segDurationSec = 10
	}
	rep := &DirectorValidationReport{
		ModelUsed:         rec.ModelUsed,
		StrategyID:        rec.CreativeStrategy,
		TemplateID:        rec.ProductionTemplate,
		ExpectedSegments:  expectedSegCount,
		ActualSegments:    len(rec.Segments),
		ActualStoryBeats:  len(rec.StoryBeats),
		StoryBeatsMatched: len(rec.StoryBeats) == expectedSegCount && len(rec.Segments) == expectedSegCount,
		ShotCoverageOK:    len(rec.Segments) > 0,
		H3Validated:       len(rec.Segments) > 0,
	}
	if len(rec.Segments) != expectedSegCount {
		rep.Errors = append(rep.Errors, fmt.Sprintf("导演模型必须返回 %d 个生成段落（实际 %d 个）", expectedSegCount, len(rec.Segments)))
	}
	if len(rec.StoryBeats) != expectedSegCount {
		rep.Errors = append(rep.Errors, fmt.Sprintf("导演模型必须返回 %d 个因果节拍 story_beats（实际 %d 个）", expectedSegCount, len(rec.StoryBeats)))
	}
	mergedLedger, ledgerWarn := NormalizeDirectorSourceLedger(append(append([]DirectorSourceLedgerItem{}, inputLedger...), rec.SourceLedger...))
	rec.SourceLedger = mergedLedger
	rep.Warnings = append(rep.Warnings, ledgerWarn...)

	for i, b := range rec.StoryBeats {
		if bm, ok := b.(map[string]any); ok {
			if firstNonEmptyStr(bm, "segment_id", "segmentId") == "" {
				bm["segment_id"] = fmt.Sprintf("SEG-%02d", i+1)
			}
			if _, okS := bm["start_s"]; !okS {
				if _, okCamel := bm["startS"]; okCamel {
					bm["start_s"] = bm["startS"]
					bm["end_s"] = bm["endS"]
				} else {
					bm["start_s"] = i * segDurationSec
					bm["end_s"] = (i + 1) * segDurationSec
				}
			}
		}
	}

	normMode := NormalizeH3Mode(h3Mode)
	segDurF := float64(segDurationSec)
	for i, seg := range rec.Segments {
		segID := fmt.Sprintf("SEG-%02d", i+1)
		seg["id"] = segID
		seg["index"] = i + 1
		if toInt(seg["duration_s"]) <= 0 {
			if d := toInt(seg["duration"]); d > 0 && d <= 10 {
				seg["duration_s"] = d
			} else {
				seg["duration_s"] = segDurationSec
			}
		}
		if entry := firstNonEmptyStr(seg, "entry_state", "entryState", "start_state"); entry != "" {
			seg["entry_state"] = entry
			seg["start_state"] = entry
		}
		if exit := firstNonEmptyStr(seg, "exit_state", "exitState", "end_state"); exit != "" {
			seg["exit_state"] = exit
			seg["end_state"] = exit
		}
		if hf := firstNonEmptyStr(seg, "hero_frame_prompt", "heroFramePrompt", "keyframePrompt"); hf != "" {
			seg["hero_frame_prompt"] = hf
		}
		if ae := firstNonEmptyStr(seg, "audio_edit", "audioEdit", "audio_bgm"); ae != "" {
			seg["audio_edit"] = ae
			if firstNonEmptyStr(seg, "audio_bgm") == "" {
				seg["audio_bgm"] = ae
			}
		}
		sv := DirectorSegmentValidation{SegmentID: segID, Index: i + 1, DurationS: segDurF}
		shots := parseDirectorShots(seg["shots"])
		sv.ShotCount = len(shots)
		if normShots, shifted, err := NormalizeShotTimeline(shots, segDurF, segID, float64(i*segDurationSec)); err != nil {
			sv.TimelineValid = false
			sv.Errors = append(sv.Errors, err.Error())
			rep.Errors = append(rep.Errors, err.Error())
			rep.ShotCoverageOK = false
		} else {
			sv.TimelineValid = true
			sv.OffsetCorrected = shifted
			seg["shots"] = normShots
			if shifted {
				rep.TimelineNormalized = true
				rep.OffsetCorrectedSegs = append(rep.OffsetCorrectedSegs, segID)
			}
		}
		segMode := NormalizeH3Mode(fallbackStr(firstNonEmptyStr(seg, "mode"), normMode))
		rawH3 := firstNonEmptyStr(seg, "video_prompt", "videoPrompt", "prompt_en", "prompt_zh")
		if validated, err := ValidateH3Structure(rawH3, segMode, segDurF); err == nil {
			sv.H3Valid = true
			seg["video_prompt"] = validated
			seg["prompt_en"] = validated
		} else {
			repaired := RepairH3RewriteOutput(rawH3, segMode, segDurF, brief)
			if validated2, err2 := ValidateH3Structure(repaired, segMode, segDurF); err2 == nil {
				sv.H3Valid = true
				sv.H3Repaired = true
				rep.H3Repaired = true
				seg["video_prompt"] = validated2
				seg["prompt_en"] = validated2
			} else {
				sv.H3Valid = false
				rep.H3Validated = false
				msg := fmt.Sprintf("%s H3 语法校验失败: %s", segID, err2.Error())
				sv.Errors = append(sv.Errors, msg)
				rep.Errors = append(rep.Errors, msg)
				seg["video_prompt"] = repaired
				if firstNonEmptyStr(seg, "prompt_en") == "" {
					seg["prompt_en"] = repaired
				}
			}
		}
		rep.SegmentReports = append(rep.SegmentReports, sv)
	}
	rec.QualityChecks = mergeUniqueStrings(templateChecks, rec.QualityChecks)
	rep.QualityChecks = rec.QualityChecks
	rep.Valid = len(rep.Errors) == 0 && rep.StoryBeatsMatched && rep.ShotCoverageOK && rep.H3Validated
	rec.ValidationReport = rep
	return rep
}
