import type { OpsTemplate } from './types';

/** 8 套 9:16 竖屏短视频运营预置模板（与后端 shortOpsTemplates8 ID 严格对齐） */
export const FALLBACK_TEMPLATES: OpsTemplate[] = [
  {
    id: 'ops_clean_focus', code: 'ops_clean_focus', name: '清爽聚焦',
    aspect_ratio: '9:16', target_fps: 30, badge: '清爽', category: '清爽', base_preset: 'minimal_subtitle',
    description: '高清晰聚焦人像主体与通透圆角金句标题，适合高信任度口播。',
    highlights: ['人像聚焦', '圆角金句标', '30fps'],
  },
  {
    id: 'ops_ecom_pitch', code: 'ops_ecom_pitch', name: '电商强卖点',
    aspect_ratio: '9:16', target_fps: 30, badge: '带货', category: '带货', base_preset: 'beauty_fast',
    description: '顶部卖点利益标 + 右侧亮点勾选清单 + 强转化行动呼吁。',
    highlights: ['卖点角标', '勾选清单', '转化引导'],
  },
  {
    id: 'ops_warm_story', code: 'ops_warm_story', name: '暖调故事',
    aspect_ratio: '9:16', target_fps: 30, badge: '叙事', category: '叙事', base_preset: 'talking_notes',
    description: '温暖氛围色调与章节式故事笔记浮卡，适配情感与探店内容。',
    highlights: ['章节笔记卡', '暖调质感', '强代入'],
  },
  {
    id: 'ops_cinema_margin', code: 'ops_cinema_margin', name: '电影留白',
    aspect_ratio: '9:16', target_fps: 24, badge: '质感', category: '质感', base_preset: 'cinema_margin',
    description: '上下经典电影感留白配居中衬线字幕，强化高级品牌故事感。',
    highlights: ['24fps 电影感', '上下留白', '衬线字幕'],
  },
  {
    id: 'ops_knowledge_blue', code: 'ops_knowledge_blue', name: '知识蓝卡',
    aspect_ratio: '9:16', target_fps: 30, badge: '科普', category: '科普', base_preset: 'knowledge_blue_card',
    description: '深海靛蓝磨砂知识卡片与重点步骤强调条，适合干货教学。',
    highlights: ['顶部知识卡', '关键词高亮', '步骤条'],
  },
  {
    id: 'ops_hot_news', code: 'ops_hot_news', name: '热点快讯',
    aspect_ratio: '9:16', target_fps: 30, badge: '快讯', category: '快讯', base_preset: 'knowledge_blue_card',
    description: '醒目顶部快讯栏与滚动要点提示，适配资讯与行业速递。',
    highlights: ['快讯顶栏', '要点滚动条', '高辨识度'],
  },
  {
    id: 'ops_trend_mag', code: 'ops_trend_mag', name: '潮流杂志',
    aspect_ratio: '9:16', target_fps: 30, badge: '杂志', category: '杂志', base_preset: 'glass_star_orbit',
    description: '开场人物前景压字大标 + 时尚杂志级星轨构图，拉高完播率。',
    highlights: ['前景压头字', '星轨构图', '潮流视觉'],
  },
  {
    id: 'ops_minimal_sub', code: 'ops_minimal_sub', name: '极简字幕',
    aspect_ratio: '9:16', target_fps: 30, badge: '极简', category: '极简', base_preset: 'minimal_subtitle',
    description: '无多余遮挡的干净高对比双行描边字幕，适配日常口播与纪实。',
    highlights: ['双行描边', '零遮挡', '安全区避让'],
  },
];
