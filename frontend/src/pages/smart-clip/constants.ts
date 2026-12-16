import type { ClipCandidate, ClipProject, PublishAnalytic, SmartClipTabId, TalkingTemplate } from './types';

export const SMART_CLIP_TABS: { id: SmartClipTabId; label: string; hint: string }[] = [
  { id: 'auto-clip', label: '自动剪辑', hint: '≤100素材 + SRT + 3模式' },
  { id: 'templates', label: '模板样片', hint: '24+ 口播动效样片' },
  { id: 'talking-clip', label: '口播模板剪辑', hint: '一键套模板渲染' },
  { id: 'tasks', label: '任务中心', hint: '帧级审片编辑器' },
  { id: 'finished', label: '成品中心', hint: '剪映 ZIP & OTIO' },
  { id: 'analytics', label: '分发复盘', hint: '多平台指标与溯源' },
];

export const PROCESSING_MODES = [
  { id: 'single_replay_slice', label: '单条长回放高光切片', desc: '单路直播/访谈自动 ASR + 语义切分高光段' },
  { id: 'multi_replay_best', label: '多机位回放择优对齐', desc: 'FFT 音频互相关毫秒级对齐多机位并择优切换' },
  { id: 'multi_asset_assemble', label: '多素材智能组片', desc: '最多 100 路主素材与 B-Roll 按叙事结构自动拼装' },
] as const;

export const CONTENT_STRUCTURES = [
  { id: 'full_qa', label: '完整问答拆解' },
  { id: 'golden_hook', label: '黄金 3 秒痛点钩子' },
  { id: 'three_steps', label: '三步方法论清单' },
  { id: 'story_arc', label: '起承转合故事线' },
  { id: 'product_review', label: '种草测评对比' },
  { id: 'highlight_reel', label: '高燃金句混剪' },
];

export const TEMPLATE_CATEGORIES = [
  { id: 'all', label: '全部模板' },
  { id: 'full_motion', label: '完整动效' },
  { id: 'live_talking', label: '真人口播' },
  { id: 'basic_pack', label: '基础包装' },
  { id: 'short_ops', label: '9:16 竖屏运营' },
];

export const PLATFORMS = [
  { id: 'douyin', label: '抖音' },
  { id: 'bilibili', label: 'B 站' },
  { id: 'xiaohongshu', label: '小红书' },
  { id: 'wechat_channels', label: '微信视频号' },
  { id: 'kuaishou', label: '快手' },
] as const;

const T = (
  id: string,
  name: string,
  category: TalkingTemplate['category'],
  aspect_ratio: string,
  description: string,
  supports_rmbg = false,
  hasDemo = false,
): TalkingTemplate => ({
  id,
  code: id,
  name,
  category,
  aspect_ratio,
  description,
  supports_rmbg,
  tags: [category === 'short_ops' ? '9:16 竖屏' : '16:9 横屏', supports_rmbg ? 'RMBG 前景压字' : '数据驱动'],
  sample_title: `${name} · 创作示范`,
  sample_points: ['核心钩子提炼', '结构化要点浮卡', '双行高精度字幕'],
  preview_image: `/output/templates/previews/${id}.png`,
  demo_video: hasDemo ? `/output/templates/demos/${id}.mp4` : undefined,
});

export const FALLBACK_TEMPLATES: TalkingTemplate[] = [
  T('glass_star_orbit', '玻璃星轨口播', 'full_motion', '16:9', '开场人物前景压头大字（支持 RMBG 抠像景深遮罩）+ 4阶段胶囊进度 + 3D 虚线星轨 + 毛玻璃浮卡', true, true),
  T('talking_notes', '口播笔记', 'full_motion', '16:9', '左上角珊瑚粉眉标配白色粗体双行主标 + 左右交替编号磨砂浮卡 + 底部星轨 + 黑底字幕', false, true),
  T('tech_pulse_ring', '科技脉冲星环', 'full_motion', '16:9', '面向数码硬件与 AI 评测的赛博电光青脉冲双环动效，搭配左上角 HUD 性能进度胶囊', true, false),
  T('beauty_fast', '美妆快节奏清单', 'full_motion', '16:9', '高亮压头开场大字 + 右侧随口播实时打勾实测清单浮卡 + 玫瑰粉高亮字幕', true, true),
  T('finance_data_vision', '财经数据视界', 'full_motion', '16:9', '午夜蓝与香槟金商业视觉体系，右侧内嵌动态增长柱状图与核心财务指标浮卡', false, false),
  T('neo_chinese_ink', '新中式水墨金句', 'full_motion', '16:9', '东方留白美学与新中式茶文化口播包装：宣纸竖排宋体题字配朱砂方印与水墨金句卡', false, false),
  T('dual_debate_split', '双栏对比思辨', 'full_motion', '16:9', '顶部红蓝 VS 思辨横幅 + 画面左右两侧同步呈现常规误区与高手解法对比浮卡', false, false),
  T('podcast_wave_card', '播客声波卡片', 'full_motion', '16:9', '顶部播客期数播放胶囊 + 左侧暗磨砂金句引用卡 + 底部动态音频频谱声波', false, false),
  T('knowledge_blue_card', '知识蓝卡', 'live_talking', '16:9', '理性学术风知识科普包装：深海蓝半透磨砂知识卡片 + 冰蓝竖向强调条 + 顶部知识点进度', false, true),
  T('hero_depth_title', '人物压字开场大标', 'live_talking', '16:9', '专注黄金前 3 秒视觉冲击：通过 RMBG 人物前景抠像实现超大粗体标题藏于主播头肩之后', true, false),
  T('three_step_capsule', '三步方法论胶囊', 'live_talking', '16:9', '顶部 01/02/03 翠绿渐变三步胶囊进度条，明确告知观众当前所处步骤与关键动作要点', false, false),
  T('interview_qa', '访谈问答 Q&A', 'live_talking', '16:9', '顶部悬浮琥珀金 Q 问题胶囊横幅，左下角嘉宾头衔铭牌与回答要点卡片', false, false),
  T('startup_highlight_bar', '创业干货高亮条', 'live_talking', '16:9', '顶部常驻高对比核心金句高亮横条，配合左侧数据实证小卡与商业框架要点栏', false, false),
  T('booklist_immersive', '书单沉浸导读', 'live_talking', '16:9', '温润米色纸面书摘浮卡搭配古铜金书签线，左侧展示书名作者与章节标注，底部雅致导读字幕', false, false),
  T('minimal_subtitle', '极简字幕', 'basic_pack', '16:9', '极致克制的零干扰基础包装：左上角极细透明感频道微标 + 底部高对比双行精描边硬字幕', false, true),
  T('cinema_margin', '电影宽银幕留白', 'basic_pack', '16:9', '经典 2.35:1 宽银幕上下纯黑电影遮幅留白 + 顶部居中香槟金片名与留白区优雅字幕', false, true),
  T('bilingual_caption', '双语中英对照', 'basic_pack', '16:9', '左上角极简 CN / EN 双语徽章，底部上中下英双轨同步对照字幕与关键词强调', false, false),
  T('warm_vlog_diary', '暖光 Vlog 日记', 'basic_pack', '16:9', '左上角胶片时间戳与天气地点标签 + 轻柔暖杏暗角滤镜感 + 底部手写感轻量字幕条', false, false),
  T('legal_biz_lower_third', '专业法务商务条', 'basic_pack', '16:9', '左下角深藏青烫金权威身份下三分之一铭牌（Lower Third）与专业免责提示条', false, false),
  T('ecommerce_countdown', '爆款带货倒计时', 'basic_pack', '16:9', '右上角烈焰红实时倒计时胶囊 + 左侧醒目核心卖点与限时福利利益标签', false, false),
  T('vertical_quote_card', '竖屏知识金句卡', 'short_ops', '9:16', '原生 9:16 抖音/小红书/视频号安全区适配，顶部深蓝磨砂金句双行大标题卡', false, false),
  T('vertical_breaking_news', '竖屏新闻快讯条', 'short_ops', '9:16', '顶部醒目赤红热点快讯 BREAKING 栏头 + 底部滚动快讯条与话题胶囊', false, false),
  T('vertical_review_card', '竖屏种草测评卡', 'short_ops', '9:16', '顶部柔和玫粉星级评分徽章 + 中下方毛玻璃优缺点实测对比浮卡（支持 RMBG）', true, false),
  T('vertical_numbered_tips', '竖屏干货编号条', 'short_ops', '9:16', '顶部 01/02/03 荧光青分段编号进度胶囊 + 安全区避让双行硬字幕', false, false),
];

export const SAMPLE_PROJECTS: ClipProject[] = [
  {
    id: 'clp_demo_01',
    name: 'AI 创业谷发布会 · 玻璃星轨口播精剪',
    processing_mode: 'multi_replay_best',
    content_structure: 'golden_hook',
    template_id: 'glass_star_orbit',
    aspect_ratio: '16:9',
    resolution: '1080p',
    status: 'reviewing',
    source_assets: [
      { asset_id: 'ast_cam_a', filename: '主讲人主机位_4K.mp4', role: 'primary', duration_sec: 420 },
      { asset_id: 'ast_cam_b', filename: '侧景特写机位_1080p.mp4', role: 'primary', duration_sec: 418 },
      { asset_id: 'ast_demo_1', filename: '产品界面录屏.mp4', role: 'screen_demo', duration_sec: 95 },
    ],
    multicam_sync: {
      enabled: true,
      tracks: [
        { track_name: '主机位 Cam-A (基准)', offset_ms: 0, confidence: 1.0 },
        { track_name: '侧景机位 Cam-B', offset_ms: -142, confidence: 0.97 },
      ],
    },
    created_at: '2026-12-17 00:30:00',
  },
];

export const SAMPLE_CANDIDATES: ClipCandidate[] = [
  {
    id: 'cand_demo_01',
    project_id: 'clp_demo_01',
    title: '高光片段 #1 · 为什么全栈 Agent 能降本 80%',
    start_frame: 360,
    end_frame: 1860,
    fps: 30,
    semantic_score: 0.94,
    risk_flags: ['语速偏快建议微调入点 +4 帧'],
    framing_mode: 'face_track',
    approval_status: 'approved',
    audio_config: { voice_gain_db: 1.5, bgm_gain_db: -16, sfx_gain_db: -6, normalize_lufs: -14 },
    subtitle_cues: [
      { id: 'c1', start_sec: 12.0, end_sec: 16.5, text: '很多团队卡在剪辑，不是缺创意，而是缺自动化包装流水线。' },
      { id: 'c2', start_sec: 16.5, end_sec: 22.0, text: '接入本地算力后，口播素材 3 分钟即可自动生成玻璃星轨动效成片。' },
      { id: 'c3', start_sec: 22.0, end_sec: 28.4, text: '同时还能一键导出剪映草稿和标准 OTIO 工程，交给后期二次精修。' },
    ],
  },
  {
    id: 'cand_demo_02',
    project_id: 'clp_demo_01',
    title: '高光片段 #2 · 多机位音频毫秒级自动对齐实测',
    start_frame: 2400,
    end_frame: 3750,
    fps: 30,
    semantic_score: 0.89,
    risk_flags: [],
    framing_mode: 'keep_full',
    approval_status: 'pending',
    audio_config: { voice_gain_db: 0, bgm_gain_db: -18, sfx_gain_db: -8, normalize_lufs: -14 },
    subtitle_cues: [
      { id: 'c4', start_sec: 80.0, end_sec: 85.2, text: '通过 FFT 互相关频谱对齐，双机位声画误差控制在 5 毫秒以内。' },
      { id: 'c5', start_sec: 85.2, end_sec: 91.0, text: '审片时还能前后扩展 20 秒上下文试听，彻底杜绝截断金句。' },
    ],
  },
];

export const SAMPLE_ANALYTICS: PublishAnalytic[] = [
  {
    id: 'ana_demo_01',
    clip_project_id: 'clp_demo_01',
    platform: 'douyin',
    account_name: 'AI-OPC 官方主理人',
    post_url: 'https://www.douyin.com/video/745000123',
    metric_scope: '7d',
    views: 128400,
    valid_views: 84200,
    watch_total_sec: 1940200,
    likes: 6420,
    comments: 518,
    shares: 1290,
    revenue_amount: 3260,
    revenue_currency: 'CNY',
    notes: '玻璃星轨模板前 3 秒留存率达 68%',
    recorded_at: '2026-12-16 21:00',
  },
];

export function formatFrameTimecode(frame: number, fps = 30): string {
  const safe = Math.max(0, Math.round(frame));
  const totalSec = Math.floor(safe / fps);
  const f = safe % fps;
  const h = Math.floor(totalSec / 3600);
  const m = Math.floor((totalSec % 3600) / 60);
  const s = totalSec % 60;
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${pad(h)}:${pad(m)}:${pad(s)}:${pad(f)}`;
}
