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
  T('glass_star_orbit', '玻璃星轨口播', 'full_motion', '16:9', '开场压头大字 + 4阶段胶囊进度 + 3D 虚线星轨 + 毛玻璃浮卡', true, true),
  T('talking_notes', '口播笔记', 'full_motion', '16:9', '左上主题双行标 + 左右编号磨砂浮卡 + 底部星轨 + 黑底字幕', false, true),
  T('tech_pulse_ring', '科技脉冲星环', 'full_motion', '16:9', '赛博靛蓝脉冲光环 + 右侧参数数据浮卡 + 科技感字幕', true, false),
  T('beauty_fast', '美妆快节奏清单', 'full_motion', '16:9', '高亮开场大字 + 右侧实时打勾清单浮卡 + 玫瑰高亮字幕', true, true),
  T('finance_data_view', '财经数据视界', 'full_motion', '16:9', '底部行情信息条 + 指标趋势卡片 + 沉稳商务双行字幕', false, false),
  T('neo_chinese_quote', '新中式金句卡片', 'full_motion', '16:9', '现代留白竖排印章 + 优雅衬线金句浮卡 + 柔和景深', false, false),
  T('dual_compare', '双栏对比思辨', 'full_motion', '16:9', '左右正反观点双浮卡 + 顶部阶段胶囊 + 辩论高亮条', false, false),
  T('podcast_wave_card', '播客声波卡片', 'full_motion', '16:9', '实时动态音频频谱 + 嘉宾名牌角标 + 章节进度指示', false, false),
  T('knowledge_blue_card', '知识蓝卡', 'live_talking', '16:9', '深蓝磨砂知识卡片 + 冰蓝强调条 + 顶部知识点进度', false, true),
  T('subject_title_mask', '人物压字开场大标', 'live_talking', '16:9', 'RMBG 智能抠图使开场大标自然穿梭于人物肩后', true, false),
  T('three_step_capsule', '三步方法论胶囊', 'live_talking', '16:9', '顶部三段步骤高亮胶囊 + 关键动作提示标', false, false),
  T('interview_qa', '访谈问答 Q&A', 'live_talking', '16:9', '左侧提问浮条 + 回答要点卡片 + 讲者身份铭牌', false, false),
  T('startup_highlight', '创业干货高亮条', 'live_talking', '16:9', '高对比关键词强调色块 + 商业框架要点栏', false, false),
  T('book_reading_card', '书单沉浸导读', 'live_talking', '16:9', '左下角书籍封面卡 + 章节摘要摘录 + 暖色阅读字幕', false, false),
  T('minimal_subtitle', '极简字幕', 'basic_pack', '16:9', '干净描边硬字幕 + 左上角克制微标，零干扰观感', false, true),
  T('cinema_margin', '电影宽银幕留白', 'basic_pack', '16:9', '2.39:1 经典电影上下遮幅 + 留白区优雅中文字幕', false, true),
  T('bilingual_sub', '双语中英对照', 'basic_pack', '16:9', '上中下英双轨排版 + 关键词语义加粗', false, false),
  T('warm_vlog_diary', '暖光 Vlog 日记', 'basic_pack', '16:9', '左上日期地点水印 + 手写感轻量字幕条', false, false),
  T('biz_legal_bar', '专业法务商务条', 'basic_pack', '16:9', '底部权威下三栏（Lower Third）+ 免责角标', false, false),
  T('commerce_countdown', '爆款带货倒计时', 'basic_pack', '16:9', '右上角卖点利益标签 + 强节奏关键词弹字', true, false),
  T('short_knowledge_card', '竖屏知识金句卡', 'short_ops', '9:16', '适配抖音/视频号安全区，顶部大标 + 居中高亮金句', false, false),
  T('short_news_flash', '竖屏新闻快讯条', 'short_ops', '9:16', '底部滚动快讯栏 + 顶部热点话题胶囊', false, false),
  T('short_review_card', '竖屏种草测评卡', 'short_ops', '9:16', '评分星级标签 + 优缺点双行对比卡片', true, false),
  T('short_numbered_tips', '竖屏干货编号条', 'short_ops', '9:16', '大字序号入场动效 + 安全区避让双行硬字幕', false, false),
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
