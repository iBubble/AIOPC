package handlers_visual

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/srvor"
)

type gridComposeAudioOptions struct {
	AutoSFX   bool
	AutoBGM   bool
	Brief     string
	BGMVolume float64
}

type gridAudioDesign struct {
	BGMStyleEn string
	BGMMoodZh  string
	ShotSFX    map[int]string
}

var (
	reGridMentionTag   = regexp.MustCompile(`@\[[^\]|]+\|([^\]]+)\]`)
	reGridBGMVocalWord = regexp.MustCompile(`(?i)\b(?:vocals?|vocalists?|singing|sung|singer|voices?|choirs?|lyrics?|rap|rapping|humming|spoken\s+word|a\s*cappella)\b`)
)

func cleanGridBriefText(raw string) string {
	cleaned := reGridMentionTag.ReplaceAllString(strings.TrimSpace(raw), "")
	return strings.Join(strings.Fields(cleaned), " ")
}

func sanitizeGridBGMStyleEn(raw string) string {
	s := reGridBGMVocalWord.ReplaceAllString(strings.TrimSpace(raw), "")
	s = strings.NewReplacer("purely instrumental", "", "instrumental only", "", "instrumental", "", "no vocals", "", "no singing", "", "no voice", "", "bgm", "", "纯音乐", "", "纯器乐", "").Replace(s)
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == '，' || r == ';' || r == '；' || r == '\n' })
	kept := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			kept = append(kept, t)
		}
	}
	core := strings.Join(kept, ", ")
	if core == "" {
		core = "cinematic uplifting ambient soundtrack, 110 BPM, warm synth pads and crisp percussion"
	}
	return "instrumental, purely instrumental, no vocals, no singing, no voice, bgm, " + core
}

func fallbackGridAudioDesign(brief string, shots []gridShotItem) gridAudioDesign {
	joined := strings.ToLower(cleanGridBriefText(brief))
	for _, s := range shots {
		joined += " " + strings.ToLower(s.Title+" "+s.VisualPrompt+" "+s.Prompt)
	}
	bgm := "cinematic emotional soundtrack, 112 BPM, warm strings, soft piano and subtle percussion"
	moodZh := "电影叙事氛围纯音乐"
	defaultSFX := "Subtle natural environmental ambience matching the visual motion cleanly."
	switch {
	case strings.Contains(joined, "百米") || strings.Contains(joined, "冲刺") || strings.Contains(joined, "赛跑") || strings.Contains(joined, "sprint"):
		bgm = "energetic uplifting sports soundtrack, 134 BPM, driving synth pulse, crisp rhythmic drums and inspiring strings"
		moodZh = "热血冲刺运动配乐"
		defaultSFX = "Quick rhythmic footsteps, brisk wind rush, focused breathing and distant cheering ambience."
	case strings.Contains(joined, "海滩") || strings.Contains(joined, "沙滩") || strings.Contains(joined, "大海") || strings.Contains(joined, "beach"):
		bgm = "sun-soaked uplifting acoustic guitar and warm synth breeze, 116 BPM, bright coastal groove"
		moodZh = "阳光海滨律动配乐"
		defaultSFX = "Gentle ocean waves, crisp footsteps crunching on warm sand and bright coastal sea breeze."
	case strings.Contains(joined, "雨") || strings.Contains(joined, "悬疑") || strings.Contains(joined, "咖啡") || strings.Contains(joined, "noir"):
		bgm = "moody atmospheric suspense score, 92 BPM, warm acoustic piano, soft cello and rain texture"
		moodZh = "冷暖质感悬疑氛围配乐"
		defaultSFX = "Soft rain ambiance, faint indoor room tone and delicate tactile surface contact sounds."
	case strings.Contains(joined, "古风") || strings.Contains(joined, "古镇") || strings.Contains(joined, "水墨"):
		bgm = "traditional Chinese guzheng, xiao flute and deep tanggu drum, 88 BPM, poetic atmospheric reverb"
		moodZh = "东方国风意境配乐"
		defaultSFX = "Gentle water ripples, silk fabric rustling and tranquil open-air courtyard breeze."
	}
	shotMap := make(map[int]string, len(shots))
	for i := range shots {
		shotMap[i+1] = defaultSFX
	}
	return gridAudioDesign{BGMStyleEn: sanitizeGridBGMStyleEn(bgm), BGMMoodZh: moodZh, ShotSFX: shotMap}
}

func planGridAudioDesign(ctx context.Context, d *common.Deps, brief string, shots []gridShotItem) gridAudioDesign {
	design := fallbackGridAudioDesign(brief, shots)
	if d == nil || d.SRVOR == nil || strings.TrimSpace(d.Config.SRVOR.LLMURL) == "" {
		return design
	}
	shotDescs := make([]string, 0, len(shots))
	for i, s := range shots {
		shotDescs = append(shotDescs, fmt.Sprintf("%d. [%s] 画面:%s | 动作:%s", i+1, fallbackStr(s.Title, "镜"+fmt.Sprintf("%02d", i+1)), truncateRunes(s.VisualPrompt, 70), truncateRunes(s.Prompt, 70)))
	}
	sys := "你是电影声音导演与拟音设计师。请根据全片剧情与各分镜描述，规划整部短片唯一连贯纯器乐 BGM 风格标签，以及每个分镜对应的纯物理环境拟音词（严禁人物对白、严禁人声、严禁分镜内配乐）。只输出单行合法 JSON：{\"bgm_style_en\":\"60-140字符纯英文器乐标签含曲风/BPM/主奏乐器/情绪（严禁出现vocal/singing/voice）\",\"bgm_mood_zh\":\"6-14字中文情绪标签\",\"shot_sfx\":[{\"index\":1,\"sfx\":\"10-25 words English foley/ambience description for this shot only\"}]}"
	userMsg := fmt.Sprintf("全片内容提示：%s\n分镜列表（共 %d 镜）：\n%s", fallbackStr(cleanGridBriefText(brief), "连贯视觉短片"), len(shots), strings.Join(shotDescs, "\n"))
	llmCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	temp := 0.3
	resp, err := d.SRVOR.ChatCompletions(llmCtx, srvor.ChatRequest{
		Model: "qwen3.8-27b",
		Messages: []srvor.ChatMessage{
			{Role: "system", Content: sys},
			{Role: "user", Content: userMsg},
		},
		Temperature: &temp, MaxTokens: 4096, DisableThinking: true,
	}, false)
	if err != nil {
		return design
	}
	var parsed struct {
		BGMStyleEn string `json:"bgm_style_en"`
		BGMMoodZh  string `json:"bgm_mood_zh"`
		ShotSFX    []struct {
			Index int    `json:"index"`
			SFX   string `json:"sfx"`
		} `json:"shot_sfx"`
	}
	if json.Unmarshal([]byte(extractJSONObject(extractChatReplyText(resp))), &parsed) != nil {
		return design
	}
	if strings.TrimSpace(parsed.BGMStyleEn) != "" {
		design.BGMStyleEn = sanitizeGridBGMStyleEn(parsed.BGMStyleEn)
	}
	if strings.TrimSpace(parsed.BGMMoodZh) != "" {
		design.BGMMoodZh = truncateRunes(strings.TrimSpace(parsed.BGMMoodZh), 24)
	}
	for _, item := range parsed.ShotSFX {
		if item.Index >= 1 && item.Index <= len(shots) && strings.TrimSpace(item.SFX) != "" {
			design.ShotSFX[item.Index] = strings.TrimSpace(item.SFX)
		}
	}
	return design
}

func buildGridShotH3Prompt(shotPrompt, sfxDesc string, enableSFX bool) string {
	cleanPrompt := strings.TrimSpace(shotPrompt)
	if !enableSFX {
		return cleanPrompt
	}
	low := strings.ToLower(cleanPrompt)
	if strings.Contains(low, "integrated_multimodal_description:") && strings.Contains(low, "non_diegetic_music:") {
		return cleanPrompt
	}
	sfx := strings.TrimSpace(sfxDesc)
	if sfx == "" {
		sfx = "Natural synchronized diegetic environmental and physical foley sounds matching the action"
	}
	return fmt.Sprintf(
		"integrated_multimodal_description: [Shot 1] %s\n\noverall_soundscape: %s. Natural synchronized environmental and physical foley sounds only, strictly no speech, no dialogue, no talking, no singing, no human vocals.\n\nnon_diegetic_music: N/A",
		cleanPrompt, strings.TrimSuffix(sfx, "."),
	)
}
