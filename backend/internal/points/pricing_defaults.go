package points

// PricingRule 描述单个功能模块的积分定价配置。
type PricingRule struct {
	ModuleKey   string `json:"module_key"`
	DisplayName string `json:"display_name"`
	Category    string `json:"category"`
	CostPoints  int64  `json:"cost_points"`
	UnitDesc    string `json:"unit_desc"`
	Enabled     bool   `json:"enabled"`
	Description string `json:"description"`
}

var builtinPricingRules = []PricingRule{
	{ModuleKey: "image", DisplayName: "智能图片生成与编辑", Category: "visual", CostPoints: 5, UnitDesc: "张", Enabled: true, Description: "文生图、多图参考图生图（按张计费，失败退还）"},
	{ModuleKey: "ecommerce", DisplayName: "电商一键套图", Category: "visual", CostPoints: 5, UnitDesc: "张", Enabled: true, Description: "电商四分类套图及失败项重绘（按张计费，失败退还）"},
	{ModuleKey: "ecommerce_copy", DisplayName: "电商 AI 整理文案", Category: "visual", CostPoints: 2, UnitDesc: "次", Enabled: true, Description: "Qwen3.8 结构化整理商品介绍/卖点/规格文案"},
	{ModuleKey: "video_ai_write", DisplayName: "短视频提示词 AI 写作", Category: "visual", CostPoints: 2, UnitDesc: "次", Enabled: true, Description: "Qwen3.8 多模态单镜头视频提示词生成"},
	{ModuleKey: "video_long_write", DisplayName: "长视频多段 AI 写作", Category: "visual", CostPoints: 4, UnitDesc: "次", Enabled: true, Description: "Qwen3.8 1–3 段连续影视分镜脚本生成"},
	{ModuleKey: "video", DisplayName: "AI 视频生成（单段）", Category: "visual", CostPoints: 30, UnitDesc: "条", Enabled: true, Description: "MiniMax-H3 音画同步单段视频生成"},
	{ModuleKey: "video_grid_split", DisplayName: "宫格分镜拆格", Category: "visual", CostPoints: 1, UnitDesc: "次", Enabled: true, Description: "6/9/18/25 宫格自动拆格与裁边"},
	{ModuleKey: "video_grid_compose", DisplayName: "宫格分镜合成视频", Category: "visual", CostPoints: 10, UnitDesc: "镜", Enabled: true, Description: "宫格分镜逐镜重绘与视频合成（按有效镜头数）"},
	{ModuleKey: "video_director", DisplayName: "全功能导演台多段生成", Category: "visual", CostPoints: 30, UnitDesc: "段", Enabled: true, Description: "MiniMax-H3 导演台连续分段生成（按勾选段数）"},
	{ModuleKey: "orbit_360", DisplayName: "360° 商品环绕展示", Category: "visual", CostPoints: 25, UnitDesc: "条", Enabled: true, Description: "商品 360° 环绕立体短片生成"},
	{ModuleKey: "director", DisplayName: "AI 影视导演分镜策划", Category: "visual", CostPoints: 6, UnitDesc: "套", Enabled: true, Description: "结构化影视分镜、资产圣经与 H3 提示词策划"},
	{ModuleKey: "upscale", DisplayName: "视频高清画质增强", Category: "visual", CostPoints: 15, UnitDesc: "次", Enabled: true, Description: "720P/1080P/4K 视频增强与关键帧超分"},
	{ModuleKey: "character_lib", DisplayName: "角色库白模动作制作", Category: "visual", CostPoints: 10, UnitDesc: "个", Enabled: true, Description: "彩色原片提取人体白模动作模板"},
	{ModuleKey: "digital_human", DisplayName: "数字人视频生成", Category: "avatar_audio", CostPoints: 35, UnitDesc: "条", Enabled: true, Description: "文字口播/长音频/视频人物/高清固定镜头数字人"},
	{ModuleKey: "digital_human_faceless", DisplayName: "不露脸配音解说视频", Category: "avatar_audio", CostPoints: 8, UnitDesc: "条", Enabled: true, Description: "TTS 配音与画面自动对齐剪辑合成"},
	{ModuleKey: "digital_human_fulldrive", DisplayName: "全驱数字人 · 云端 API", Category: "avatar_audio", CostPoints: 50, UnitDesc: "条", Enabled: true, Description: "全身动作驱动与多语种云端数字人合成"},
	{ModuleKey: "music_polish", DisplayName: "音乐曲风 AI 润色", Category: "avatar_audio", CostPoints: 1, UnitDesc: "次", Enabled: true, Description: "Qwen3.8 单行专业音乐风格标签整理"},
	{ModuleKey: "music_lyrics", DisplayName: "音乐歌词 AI 生成/润色", Category: "avatar_audio", CostPoints: 2, UnitDesc: "次", Enabled: true, Description: "Qwen3.8 结构化分段歌词创作与润色"},
	{ModuleKey: "music", DisplayName: "AI 音乐创作", Category: "avatar_audio", CostPoints: 15, UnitDesc: "首", Enabled: true, Description: "YuE2-3B 歌曲与纯音乐完整音频生成"},
	{ModuleKey: "music_transcribe", DisplayName: "音频 AI 扒谱", Category: "avatar_audio", CostPoints: 5, UnitDesc: "次", Enabled: true, Description: "SheetSage2 旋律、BPM 与和弦 ABC 乐谱转录"},
	{ModuleKey: "voice_clone", DisplayName: "声音克隆声纹学习", Category: "avatar_audio", CostPoints: 5, UnitDesc: "次", Enabled: true, Description: "CAM++ 声纹特征提取与共享音色注册"},
	{ModuleKey: "voice_tts", DisplayName: "方言与克隆 TTS 合成", Category: "avatar_audio", CostPoints: 2, UnitDesc: "次", Enabled: true, Description: "VoiceClone / CosyVoice3 方言及声纹语音合成"},
	{ModuleKey: "voice_convert", DisplayName: "人声/歌声变声转换", Category: "avatar_audio", CostPoints: 4, UnitDesc: "次", Enabled: true, Description: "扩散音色转换与半音移调处理"},
	{ModuleKey: "voice_separate", DisplayName: "人声伴奏分离", Category: "avatar_audio", CostPoints: 3, UnitDesc: "次", Enabled: true, Description: "音频人声与背景伴奏双轨源分离"},
	{ModuleKey: "voice_volc_tts", DisplayName: "火山豆包云音色 V3 合成", Category: "avatar_audio", CostPoints: 3, UnitDesc: "次", Enabled: true, Description: "火山豆包 V3 云端高质量语音合成"},
	{ModuleKey: "audio_stt", DisplayName: "中文语音识别（STT/F1）", Category: "avatar_audio", CostPoints: 1, UnitDesc: "次", Enabled: true, Description: "Faster-Whisper 语音转文字及全局 F1 语音输入"},
	{ModuleKey: "clip_analyze", DisplayName: "智能剪辑 AI 高光分析", Category: "clip_ops", CostPoints: 5, UnitDesc: "次", Enabled: true, Description: "Faster-Whisper 字幕识别与 Qwen3.8 高光切片分析"},
	{ModuleKey: "clip", DisplayName: "智能剪辑与口播成片渲染", Category: "clip_ops", CostPoints: 10, UnitDesc: "条", Enabled: true, Description: "自动剪辑成片与动效口播模板渲染"},
	{ModuleKey: "clip_export", DisplayName: "剪映草稿 / OTIO 导出", Category: "clip_ops", CostPoints: 2, UnitDesc: "次", Enabled: true, Description: "专业非编剪映草稿 ZIP 与 OpenTimelineIO 导出"},
	{ModuleKey: "kf_ai_reply", DisplayName: "微信客服 AI 联调测试", Category: "clip_ops", CostPoints: 1, UnitDesc: "次", Enabled: true, Description: "客服大模型直连调试与客户消息模拟回复"},
	{ModuleKey: "short_ops_render", DisplayName: "短视频运营模板渲染", Category: "clip_ops", CostPoints: 10, UnitDesc: "条", Enabled: true, Description: "短视频矩阵模板配音、字幕与画面一键成片"},
	{ModuleKey: "analysis", DisplayName: "视频深度与白模提取", Category: "clip_ops", CostPoints: 10, UnitDesc: "次", Enabled: true, Description: "视频深度图与人体白模姿态序列提取"},
	{ModuleKey: "analysis_motion_replica", DisplayName: "原片多视图动作复刻", Category: "clip_ops", CostPoints: 30, UnitDesc: "条", Enabled: true, Description: "多视图角色参考姿态迁移视频生成"},
	{ModuleKey: "replica", DisplayName: "白模动作迁移复刻", Category: "clip_ops", CostPoints: 30, UnitDesc: "条", Enabled: true, Description: "角色图 + 白模序列动作驱动视频复刻"},
	{ModuleKey: "replica_analyze", DisplayName: "原视频单人替换切点分析", Category: "clip_ops", CostPoints: 5, UnitDesc: "次", Enabled: true, Description: "场景换镜切点检测与双背景 RMBG 人物遮罩分析"},
	{ModuleKey: "replica_replace", DisplayName: "原视频单人替换合成", Category: "clip_ops", CostPoints: 35, UnitDesc: "条", Enabled: true, Description: "复核切点后分段角色替换与成片拼接"},
	{ModuleKey: "drama", DisplayName: "短剧复刻工坊全片拆解", Category: "clip_ops", CostPoints: 15, UnitDesc: "套", Enabled: true, Description: "短剧视觉理解、角色圣经与逐镜分镜拆解"},
}

// BuiltinPricingRules 返回全部内置积分定价规则副本，供初始化种子与无库降级模式复用。
func BuiltinPricingRules() []PricingRule {
	out := make([]PricingRule, len(builtinPricingRules))
	copy(out, builtinPricingRules)
	return out
}
