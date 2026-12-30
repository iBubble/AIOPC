package handlers_avatar_audio

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/srvor"
)

type whisperWord struct {
	Text  string
	Start float64
	End   float64
}

type whisperLine struct {
	LineID string  `json:"line_id"`
	Text   string  `json:"text"`
	Start  float64 `json:"start"`
	End    float64 `json:"end"`
}

var (
	reLineEndPunct    = regexp.MustCompile(`[。？！!?]$`)
	reSentenceSplitZH = regexp.MustCompile(`([^。？！!?,，；;]+[。？！!?,，；;]?)`)
)

func normalizeActionVisibility(visibility, visibleBody string) (code, zhLabel string, ok bool) {
	pick := func(v string) (string, string, bool) {
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "head_shoulders", "portrait", "头肩":
			return "head_shoulders", "头肩", true
		case "upper_no_hands", "upper_body", "上半身，手部未入镜", "上半身,手部未入镜", "上半身无手":
			return "upper_no_hands", "上半身，手部未入镜", true
		case "upper_with_hands", "upper_body_hands", "full_body", "half_body", "上半身和双手清楚入镜", "全身", "半身":
			return "upper_with_hands", "上半身和双手清楚入镜", true
		default:
			return "", "", false
		}
	}
	if c, lbl, matched := pick(visibility); matched {
		return c, lbl, true
	}
	if c, lbl, matched := pick(visibleBody); matched {
		return c, lbl, true
	}
	return "", "", false
}

// extractWhisperWordsAndDuration 从 :29196/v1/subtitles/extract 解析词级时间戳与总时长。
func extractWhisperWordsAndDuration(res map[string]any, fallbackDur float64) ([]whisperWord, float64) {
	var words []whisperWord
	readWordSlice := func(raw any) {
		arr, ok := raw.([]any)
		if !ok {
			return
		}
		for _, item := range arr {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			txt := defaultStr(toString(m["text"]), toString(m["word"]))
			if txt == "" {
				continue
			}
			st := toFloat(m["start"])
			if st == 0 && m["start_s"] != nil {
				st = toFloat(m["start_s"])
			}
			ed := toFloat(m["end"])
			if ed == 0 && m["end_s"] != nil {
				ed = toFloat(m["end_s"])
			}
			if ed <= st {
				ed = st + 0.25
			}
			words = append(words, whisperWord{Text: txt, Start: st, End: ed})
		}
	}
	if res != nil {
		readWordSlice(res["words"])
		if len(words) == 0 {
			for _, key := range []string{"cues", "segments"} {
				if arr, ok := res[key].([]any); ok {
					for _, rawCue := range arr {
						cm, ok := rawCue.(map[string]any)
						if !ok {
							continue
						}
						if cm["words"] != nil {
							readWordSlice(cm["words"])
							continue
						}
						txt := strings.TrimSpace(toString(cm["text"]))
						if txt == "" {
							continue
						}
						st := toFloat(cm["start_sec"])
						if st == 0 && cm["start"] != nil {
							st = toFloat(cm["start"])
						}
						ed := toFloat(cm["end_sec"])
						if ed == 0 && cm["end"] != nil {
							ed = toFloat(cm["end"])
						}
						if ed <= st {
							ed = st + 2.0
						}
						// 若 cue 仅句子级且超过 4.5s，按标点/字数等比切词以便后续 5s 分句
						parts := reSentenceSplitZH.FindAllString(txt, -1)
						if len(parts) > 1 && ed-st > 4.5 {
							totalRunes := len([]rune(txt))
							cur := st
							for _, p := range parts {
								frac := float64(len([]rune(p))) / float64(max(1, totalRunes))
								next := cur + (ed-st)*frac
								words = append(words, whisperWord{Text: p, Start: cur, End: next})
								cur = next
							}
						} else {
							words = append(words, whisperWord{Text: txt, Start: st, End: ed})
						}
					}
					if len(words) > 0 {
						break
					}
				}
			}
		}
	}
	dur := fallbackDur
	if res != nil {
		if d := toFloat(res["duration"]); d > 0 {
			dur = d
		} else if d := toFloat(res["duration_s"]); d > 0 {
			dur = d
		}
	}
	if dur <= 0 && len(words) > 0 {
		dur = words[len(words)-1].End
	}
	return words, dur
}

// segmentWhisperWordsToLines 按 avatar-api.cjs 停顿 >0.4s / 单句 >=5s / 句末标点切分带起止时间台词行。
func segmentWhisperWordsToLines(words []whisperWord) []whisperLine {
	lines := make([]whisperLine, 0)
	for _, w := range words {
		if len(lines) == 0 {
			lines = append(lines, whisperLine{
				LineID: "L01", Text: w.Text, Start: w.Start, End: w.End,
			})
			continue
		}
		prev := &lines[len(lines)-1]
		if w.Start-prev.End > 0.4 || w.Start-prev.Start >= 5.0 || reLineEndPunct.MatchString(prev.Text) {
			lines = append(lines, whisperLine{
				LineID: fmt.Sprintf("L%02d", len(lines)+1),
				Text:   w.Text, Start: w.Start, End: w.End,
			})
		} else {
			prev.Text += w.Text
			prev.End = w.End
		}
	}
	return lines
}

// buildScriptFallbackLines 当未传音频仅传口播文本时，按句子停顿与约 4 字/秒估算时间轴用于本地 Qwen3.8 匹配动作。
func buildScriptFallbackLines(script string) ([]whisperLine, float64) {
	cleaned := strings.TrimSpace(script)
	if cleaned == "" {
		return nil, 0
	}
	parts := reSentenceSplitZH.FindAllString(cleaned, -1)
	if len(parts) == 0 {
		parts = []string{cleaned}
	}
	lines := make([]whisperLine, 0, len(parts))
	cur := 0.0
	for _, p := range parts {
		txt := strings.TrimSpace(p)
		if txt == "" {
			continue
		}
		runes := len([]rune(txt))
		dur := math.Max(1.8, float64(runes)/4.2)
		if dur > 5.0 {
			dur = 5.0
		}
		lines = append(lines, whisperLine{
			LineID: fmt.Sprintf("L%02d", len(lines)+1),
			Text:   txt,
			Start:  math.Round(cur*100) / 100,
			End:    math.Round((cur+dur)*100) / 100,
		})
		cur += dur + 0.3
	}
	return lines, cur
}

func buildMatchActionPrompts(visCode, visLabel string, totalDur int, batch []whisperLine) (string, string) {
	var bodyRule, forbiddenRule string
	switch visCode {
	case "head_shoulders":
		bodyRule = "画面只拍到头和肩，手臂和双手完全不在画面内"
		forbiddenRule = "严禁写手、手指、手势、抬手、伸手、挥手、鼓掌、抚摸、整理衣领、转身、走路、迈步等看不到部位的动作。只能用点头、微笑、抬眼看镜头、轻微歪头倾听等头肩表情。"
	case "upper_no_hands":
		bodyRule = "画面拍到上半身，但双臂垂在画面外，手部没有入镜"
		forbiddenRule = "严禁写手指、手掌、手势、伸手、比划、鼓掌等手部动作，严禁写腿脚走路。只能用挺胸、肩部微微转向、倾身靠近、点头、微笑等肩背与头部动作。"
	default:
		bodyRule = "画面拍到上半身和双手"
		forbiddenRule = "只写上半身坐姿或站姿下的自然双手手势、点头、微笑、目光交流。严禁写走路、迈步、蹲下等腿脚全身大动作。"
	}
	sysPrompt := "你是数字人动作导演，专门根据口播台词、说话时间和画面构图，在合适的位置挑选要加动作的节点并写中文动作描述。只返回 JSON 对象数组，不要写任何开场白、说明、Markdown 代码块或多余文字。"
	linesJSON, _ := json.Marshal(batch)
	userPrompt := fmt.Sprintf(
		"音频总时长约为 %d 秒。\n"+
			"数字人构图范围：%s（%s）。%s\n"+
			"只对适合做动作且需要强化的句点选 0 到 %d 个节点；相邻动作起点之间必须至少相隔 5 秒。\n"+
			"请严格返回 JSON 数组，每项包含 start（整数秒，必须 >=0）、stop（建议为 start+5，整数秒）、text（8到16个字的中文动作描述，不得包含违禁部位词）：\n"+
			"台词与时间信息如下：\n%s",
		totalDur, visLabel, bodyRule, forbiddenRule, len(batch), string(linesJSON),
	)
	return sysPrompt, userPrompt
}

type rawActionCandidate struct {
	Start int
	Stop  int
	Text  string
}

func parseQwenActionsJSON(raw string) []rawActionCandidate {
	txt := strings.TrimSpace(reStyleCodeFence.ReplaceAllString(raw, ""))
	if txt == "" {
		return nil
	}
	if idx := strings.Index(txt, "["); idx >= 0 {
		if end := strings.LastIndex(txt, "]"); end > idx {
			txt = txt[idx : end+1]
		}
	}
	var items []map[string]any
	if err := json.Unmarshal([]byte(txt), &items); err != nil {
		return nil
	}
	out := make([]rawActionCandidate, 0, len(items))
	for _, it := range items {
		actionText := strings.TrimSpace(defaultStr(toString(it["text"]), toString(it["action"])))
		if actionText == "" {
			continue
		}
		startF := toFloat(it["start"])
		if _, ok := it["start_sec"]; ok {
			startF = toFloat(it["start_sec"])
		}
		stopF := toFloat(it["stop"])
		if _, ok := it["end_sec"]; ok {
			stopF = toFloat(it["end_sec"])
		}
		s := int(math.Round(startF))
		e := int(math.Round(stopF))
		if e <= s {
			e = s + 5
		}
		out = append(out, rawActionCandidate{Start: s, Stop: e, Text: actionText})
	}
	return out
}

// sanitizeAndSpaceTimeline 确保整秒、非负、相邻间隔 >= 5s（默认每段时长 <= 5s，不越界 totalDurSec）。
func sanitizeAndSpaceTimeline(cands []rawActionCandidate, totalDurSec int) []map[string]any {
	if totalDurSec < 2 {
		totalDurSec = 5
	}
	sort.SliceStable(cands, func(i, j int) bool {
		return cands[i].Start < cands[j].Start
	})
	res := make([]map[string]any, 0, len(cands))
	lastStart := -100
	for _, c := range cands {
		s := c.Start
		if s < 0 {
			s = 0
		}
		if s >= totalDurSec {
			continue
		}
		if s-lastStart < 5 {
			continue
		}
		e := s + 5
		if e > totalDurSec && totalDurSec > s {
			e = totalDurSec
		}
		if e <= s {
			e = s + 1
		}
		res = append(res, map[string]any{
			"start_sec": s,
			"end_sec":   e,
			"action":    c.Text,
			"start":     s,
			"stop":      e,
			"text":      c.Text,
		})
		lastStart = s
	}
	return res
}

// handleFullDriveMatchActions POST /digital-human/full-drive/match-actions：全本地 Faster-Whisper + Qwen3.8 生成整秒动作时间轴。
func (h *Handler) handleFullDriveMatchActions(w http.ResponseWriter, r *http.Request) {
	claims, ok := requireClaims(w, r)
	if !ok {
		return
	}
	var audioAssetID, audioB64, script, visibility, visibleBody, filename string
	var audioBytes []byte
	ct := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.Contains(ct, "multipart/form-data") {
		_ = r.ParseMultipartForm(32 << 20)
		audioAssetID = strings.TrimSpace(r.FormValue("audio_asset_id"))
		script = strings.TrimSpace(r.FormValue("script"))
		visibility = strings.TrimSpace(r.FormValue("visibility"))
		visibleBody = strings.TrimSpace(r.FormValue("visible_body"))
		if f, hdr, fErr := r.FormFile("audio"); fErr == nil {
			defer f.Close()
			filename = hdr.Filename
			audioBytes, _ = io.ReadAll(io.LimitReader(f, 32<<20))
		}
	} else {
		var req struct {
			AudioAssetID string `json:"audio_asset_id"`
			Audio        string `json:"audio"`
			AudioBase64  string `json:"audio_base64"`
			Script       string `json:"script"`
			Visibility   string `json:"visibility"`
			VisibleBody  string `json:"visible_body"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体 JSON 格式非法")
			return
		}
		audioAssetID = strings.TrimSpace(req.AudioAssetID)
		audioB64 = defaultStr(strings.TrimSpace(req.Audio), strings.TrimSpace(req.AudioBase64))
		script = strings.TrimSpace(req.Script)
		visibility = strings.TrimSpace(req.Visibility)
		visibleBody = strings.TrimSpace(req.VisibleBody)
	}

	visCode, visLabel, visOK := normalizeActionVisibility(visibility, visibleBody)
	if !visOK {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请先选择有效的画面可见范围（head_shoulders / upper_no_hands / upper_with_hands）")
		return
	}
	if len(audioBytes) == 0 && audioAssetID != "" {
		a, err := h.loadAsset(r.Context(), claims.WorkspaceID, audioAssetID)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "指定的本地音频资产不存在")
			return
		}
		filename = a.Filename
		audioBytes, _ = os.ReadFile(a.AbsPath)
	}
	if len(audioBytes) == 0 && audioB64 != "" {
		b64Raw := audioB64
		if m := reAudioDataURI.FindStringSubmatch(audioB64); len(m) == 3 {
			b64Raw = m[2]
		}
		if dec, decErr := base64.StdEncoding.DecodeString(b64Raw); decErr == nil {
			audioBytes = dec
		}
	}

	var lines []whisperLine
	var durSec float64
	if len(audioBytes) > 0 {
		if filename == "" {
			filename = "speech.wav"
		}
		wavBytes, okWAV := h.transcodeToPCM16WAV(r.Context(), filename, audioBytes)
		partName, partData := filename, audioBytes
		if okWAV && len(wavBytes) > 0 {
			partName, partData = strings.TrimSuffix(filename, filepath.Ext(filename))+".wav", wavBytes
		}
		subRes, subErr := h.d.SRVOR.ExtractSubtitles(r.Context(), srvor.FilePart{Filename: partName, Data: partData}, "", "", true)
		if subErr != nil {
			common.Error(w, http.StatusBadGateway, common.CodeUpstream, "本地 Faster-Whisper 语音切句失败: "+subErr.Error())
			return
		}
		words, d := extractWhisperWordsAndDuration(subRes, 0)
		durSec = d
		lines = segmentWhisperWordsToLines(words)
	}
	if len(lines) == 0 && script != "" {
		lines, durSec = buildScriptFallbackLines(script)
	}
	if len(lines) == 0 {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "未检测到有效口播内容，请先上传音频、生成试听音频或填写口播文案")
		return
	}
	totalDur := int(math.Ceil(durSec))
	if totalDur < 5 {
		totalDur = 5
	}

	temp := 0.0
	allCands := make([]rawActionCandidate, 0)
	for i := 0; i < len(lines); i += 36 {
		endIdx := i + 36
		if endIdx > len(lines) {
			endIdx = len(lines)
		}
		sysPrompt, userPrompt := buildMatchActionPrompts(visCode, visLabel, totalDur, lines[i:endIdx])
		resp, llmErr := h.d.SRVOR.ChatCompletions(r.Context(), srvor.ChatRequest{
			Model: "qwen3.8-27b",
			Messages: []srvor.ChatMessage{
				{Role: "system", Content: sysPrompt},
				{Role: "user", Content: userPrompt},
			},
			Temperature:     &temp,
			MaxTokens:       4096,
			DisableThinking: true,
		}, false)
		if llmErr != nil {
			common.Error(w, http.StatusBadGateway, common.CodeUpstream, "本地 Qwen3.8 动作规划失败: "+llmErr.Error())
			return
		}
		allCands = append(allCands, parseQwenActionsJSON(extractLLMText(resp))...)
	}
	actions := sanitizeAndSpaceTimeline(allCands, totalDur)
	common.OK(w, map[string]any{
		"visibility":       visCode,
		"visibility_label": visLabel,
		"duration_sec":     totalDur,
		"lines":            lines,
		"actions":          actions,
		"timeline_actions": actions,
		"engine":           "local_whisper_qwen38",
	})
}
