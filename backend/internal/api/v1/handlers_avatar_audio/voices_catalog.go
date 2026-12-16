package handlers_avatar_audio

import "strings"

// DialectItem 描述 VoiceClone/CosyVoice3 支持的 19 种中文普通话与方言通道。
type DialectItem struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Engine  string `json:"engine"`
	Group   string `json:"group"`
	Remarks string `json:"remarks,omitempty"`
}

// builtinDialects 与 KUNGONG :29110/v1/dialects 实测 19 项通道完全一致。
var builtinDialects = []DialectItem{
	{ID: "standard", Name: "普通话", Engine: "seed_vc", Group: "标准"},
	{ID: "taiwan", Name: "台湾话", Engine: "seed_vc", Group: "东南"},
	{ID: "sichuan", Name: "四川话", Engine: "cosyvoice3", Group: "西南"},
	{ID: "yunnan", Name: "云南话", Engine: "cosyvoice3", Group: "西南"},
	{ID: "guizhou", Name: "贵州话", Engine: "cosyvoice3", Group: "西南"},
	{ID: "cantonese", Name: "粤语", Engine: "cosyvoice3", Group: "华南"},
	{ID: "hunan", Name: "湖南话", Engine: "cosyvoice3", Group: "华中"},
	{ID: "hubei", Name: "湖北话", Engine: "cosyvoice3", Group: "华中"},
	{ID: "jiangxi", Name: "江西话", Engine: "cosyvoice3", Group: "华中"},
	{ID: "minnan", Name: "闽南话", Engine: "cosyvoice3", Group: "东南"},
	{ID: "shanghai", Name: "上海话", Engine: "cosyvoice3", Group: "华东"},
	{ID: "dongbei", Name: "东北话", Engine: "cosyvoice3", Group: "东北"},
	{ID: "shaanxi", Name: "陕西话", Engine: "cosyvoice3", Group: "西北"},
	{ID: "shanxi", Name: "山西话", Engine: "cosyvoice3", Group: "华北"},
	{ID: "henan", Name: "河南话", Engine: "cosyvoice3", Group: "华中"},
	{ID: "shandong", Name: "山东话", Engine: "cosyvoice3", Group: "华东"},
	{ID: "tianjin", Name: "天津话", Engine: "cosyvoice3", Group: "华北"},
	{ID: "gansu", Name: "甘肃话", Engine: "cosyvoice3", Group: "西北"},
	{ID: "ningxia", Name: "宁夏话", Engine: "cosyvoice3", Group: "西北"},
}

// VolcVoiceItem 描述火山豆包云音色 V3 官方检索目录条目（覆盖 TTS 2.0 与 TTS 1.0）。
type VolcVoiceItem struct {
	SpeakerID  string   `json:"speaker_id"`
	Name       string   `json:"name"`
	Dialect    string   `json:"dialect"`
	Language   string   `json:"language"`
	UseCase    string   `json:"use_case"`
	TTSVersion string   `json:"tts_version"` // 2.0 | 1.0
	Gender     string   `json:"gender"`
	Tags       []string `json:"tags"`
	SampleText string   `json:"sample_text"`
}

// volcVoiceCatalog 内置火山豆包 V3 官方高频音色目录，支持多维筛选与一键合成入库。
var volcVoiceCatalog = []VolcVoiceItem{
	{SpeakerID: "zh_female_vv_uranus_bigtts", Name: "Vivi 2.0 · 通用知性女声", Dialect: "普通话", Language: "zh", UseCase: "知识口播", TTSVersion: "2.0", Gender: "女", Tags: []string{"自然", "双语", "短视频"}, SampleText: "欢迎来到 AI-OPC 创业谷，一键打造你的全自动新媒体内容产线。"},
	{SpeakerID: "zh_male_m191_uranus_bigtts", Name: "云舟 2.0 · 沉稳商业男声", Dialect: "普通话", Language: "zh", UseCase: "财经商业", TTSVersion: "2.0", Gender: "男", Tags: []string{"磁性", "纪录片", "旁白"}, SampleText: "在内容工业化时代，决定效率上限的不是人力，而是自动化工作流。"},
	{SpeakerID: "zh_female_xiaohe_uranus_bigtts", Name: "小何 2.0 · 亲切带货女声", Dialect: "普通话", Language: "zh", UseCase: "种草带货", TTSVersion: "2.0", Gender: "女", Tags: []string{"热情", "美妆", "直播"}, SampleText: "姐妹们看这个质地，清透服帖一整天完全不卡粉，今天福利直接拉满！"},
	{SpeakerID: "zh_male_taocheng_uranus_bigtts", Name: "小天 2.0 · 科技评测男声", Dialect: "普通话", Language: "zh", UseCase: "数码评测", TTSVersion: "2.0", Gender: "男", Tags: []string{"清亮", "极客", "节奏感"}, SampleText: "实测八卡并行推理，文生图只需三秒，口型同步精度肉眼难辨真假。"},
	{SpeakerID: "zh_female_cancan_mars_bigtts", Name: "灿灿 · 活力甜美女声", Dialect: "普通话", Language: "zh", UseCase: "短视频配音", TTSVersion: "1.0", Gender: "女", Tags: []string{"元气", "种草", "Vlog"}, SampleText: "大家好呀，今天带你们沉浸式体验一套超高效的 AI 口播剪辑流程。"},
	{SpeakerID: "zh_male_shaonianzixin_moon_bigtts", Name: "少年梓辛 · 清爽叙事男声", Dialect: "普通话", Language: "zh", UseCase: "故事解说", TTSVersion: "1.0", Gender: "男", Tags: []string{"少年感", "短剧", "解说"}, SampleText: "三分钟带你拆解百万播放爆款短剧的黄金三秒钩子与情绪反转。"},
	{SpeakerID: "zh_female_shuangkuaisisi_moon_bigtts", Name: "爽快思思 · 利落播报女声", Dialect: "普通话", Language: "zh", UseCase: "新闻快讯", TTSVersion: "1.0", Gender: "女", Tags: []string{"干练", "新闻", "财经"}, SampleText: "今日行业焦点速递：多模态视频与数字人引擎全面进入本地高并发时代。"},
	{SpeakerID: "zh_female_daimengchuanmei_moon_bigtts", Name: "呆萌川妹 · 四川方言女声", Dialect: "四川话", Language: "zh", UseCase: "方言趣味", TTSVersion: "1.0", Gender: "女", Tags: []string{"四川话", "亲切", "生活"}, SampleText: "要得嘛，这套工具用起安逸得很，分分钟就把一条口播视频剪好了！"},
	{SpeakerID: "zh_male_guangxiyuanzhou_moon_bigtts", Name: "粤语阿明 · 港风粤语男声", Dialect: "粤语", Language: "zh", UseCase: "粤语口播", TTSVersion: "1.0", Gender: "男", Tags: []string{"粤语", "商业", "大湾区"}, SampleText: "各位朋友大家好，今日同大家分享一套超高效率嘅数字人创作方案。"},
	{SpeakerID: "zh_male_dongbeilaotie_moon_bigtts", Name: "东北老铁 · 幽默东北男声", Dialect: "东北话", Language: "zh", UseCase: "搞笑段子", TTSVersion: "1.0", Gender: "男", Tags: []string{"东北话", "幽默", "带货"}, SampleText: "老铁们别划走，这套数字人系统那叫一个丝滑，上手贼拉简单！"},
	{SpeakerID: "zh_female_wanwanxiaohe_moon_bigtts", Name: "湾湾小何 · 温柔台湾女声", Dialect: "台湾话", Language: "zh", UseCase: "情感治愈", TTSVersion: "1.0", Gender: "女", Tags: []string{"台湾腔", "温柔", "居家"}, SampleText: "哈喽大家好，今天想和大家慢慢聊聊如何布置一个治愈感满满的书房。"},
	{SpeakerID: "zh_female_linjianvhai_moon_bigtts", Name: "邻家女孩 · 教育讲师女声", Dialect: "普通话", Language: "zh", UseCase: "课程教育", TTSVersion: "1.0", Gender: "女", Tags: []string{"温和", "科普", "清晰"}, SampleText: "这一节课程我们把复杂的技术原理拆成三个简单步骤，带你轻松掌握。"},
	{SpeakerID: "zh_male_wennuanahu_moon_bigtts", Name: "温暖阿虎 · 客服咨询男声", Dialect: "普通话", Language: "zh", UseCase: "智能客服", TTSVersion: "1.0", Gender: "男", Tags: []string{"耐心", "客服", "温和"}, SampleText: "您好，很高兴为您服务，请问有什么可以帮您解答的产品或套餐问题？"},
	{SpeakerID: "en_female_anna_uranus_bigtts", Name: "Anna 2.0 · 跨境双语女声", Dialect: "英语", Language: "en", UseCase: "跨境出海", TTSVersion: "2.0", Gender: "女", Tags: []string{"英语", "出海", "双语"}, SampleText: "Welcome to our global creator studio, where local AI meets broadcast quality."},
}

// filterVolcCatalog 按关键词、方言、用途与 TTS 版本过滤火山豆包官方音色目录。
func filterVolcCatalog(q, dialect, useCase, ttsVer string) []VolcVoiceItem {
	q = strings.ToLower(strings.TrimSpace(q))
	dialect = strings.ToLower(strings.TrimSpace(dialect))
	useCase = strings.ToLower(strings.TrimSpace(useCase))
	ttsVer = strings.TrimSpace(ttsVer)

	out := make([]VolcVoiceItem, 0, len(volcVoiceCatalog))
	for _, item := range volcVoiceCatalog {
		if ttsVer != "" && ttsVer != "all" && item.TTSVersion != ttsVer {
			continue
		}
		if dialect != "" && dialect != "all" && !strings.Contains(strings.ToLower(item.Dialect), dialect) {
			continue
		}
		if useCase != "" && useCase != "all" && !strings.Contains(strings.ToLower(item.UseCase), useCase) {
			continue
		}
		if q != "" {
			haystack := strings.ToLower(item.SpeakerID + " " + item.Name + " " + item.Dialect + " " + item.UseCase + " " + strings.Join(item.Tags, " "))
			if !strings.Contains(haystack, q) {
				continue
			}
		}
		out = append(out, item)
	}
	return out
}
