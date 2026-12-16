export type HistoryReportType = 'all' | 'drama_decompose' | 'video_analysis' | 'prompt_extract';

export interface DirectorThinkingPayload {
  core_conflict?: string;
  golden_hook?: string;
  emotion_curve?: string;
  pacing_notes?: string;
  [key: string]: unknown;
}

export interface CharacterBibleEntry {
  name: string;
  role?: string;
  appearance?: string;
  front_prompt?: string;
  side_prompt?: string;
  back_prompt?: string;
}

export interface StoryboardShot {
  shot_no?: number;
  time_range?: string;
  camera?: string;
  visual?: string;
  dialogue?: string;
  prompt_en?: string;
}

export interface HistoryReportPayload {
  director_thinking?: DirectorThinkingPayload;
  character_bible?: CharacterBibleEntry[];
  storyboard?: StoryboardShot[];
  analysis_summary?: Record<string, unknown>;
  extracted_prompts?: Array<{ title?: string; prompt_zh?: string; prompt_en?: string }>;
  [key: string]: unknown;
}

export interface HistoryReportItem {
  id: string;
  report_type: Exclude<HistoryReportType, 'all'> | string;
  ref_id?: string;
  title: string;
  duration_sec?: number;
  resolution?: string;
  summary?: string;
  report_payload?: HistoryReportPayload;
  created_at?: string;
}

export const REPORT_TYPE_META: Record<
  string,
  { label: string; tone: 'accent' | 'ok' | 'avatar' | 'warn' }
> = {
  drama_decompose: { label: '短剧拆解', tone: 'accent' },
  video_analysis: { label: '视频分析', tone: 'ok' },
  prompt_extract: { label: '提示词提取', tone: 'avatar' },
};

export function formatDuration(sec?: number): string {
  if (!sec || sec <= 0) return '--';
  const total = Math.round(sec);
  const m = Math.floor(total / 60);
  const s = total % 60;
  return m > 0 ? `${m}m ${String(s).padStart(2, '0')}s` : `${s}s`;
}

export function formatDateTime(iso?: string): string {
  if (!iso) return '--';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleString('zh-CN', { hour12: false });
}

export const FALLBACK_HISTORY_REPORTS: HistoryReportItem[] = [
  {
    id: 'rpt_demo_drama_01',
    report_type: 'drama_decompose',
    ref_id: 'drm_001',
    title: '《重生之豪门逆袭》第 1 集黄金 30 秒分镜拆解',
    duration_sec: 30,
    resolution: '1080x1920',
    summary: '3 秒强反转开场钩子 + 2 位核心角色正侧背三视图提示词 + 4 段 H3 导演台分镜。',
    created_at: '2026-12-16T10:20:00Z',
    report_payload: {
      director_thinking: {
        core_conflict: '女主当众识破契约阴谋，由隐忍瞬间切换反杀掌控全场',
        golden_hook: '第 1.8 秒红酒杯特写坠落慢动作配低频心跳音效，字幕弹出反转台词',
        emotion_curve: '压抑(0-4s) -> 悬念静止(4-9s) -> 爆发反击(9-22s) -> 留白悬崖(22-30s)',
      },
      character_bible: [
        {
          name: '林晚照',
          role: '女主·冷艳策展人',
          appearance: '黑长直发、象牙白缎面西装、细金耳坠、冷静锐利眼神',
          front_prompt: '正面全身定妆照，象牙白剪裁缎面西装，影视棚拍柔光，8K 写实',
          side_prompt: '45 度侧面轮廓，下颌线清晰，暖冷双色轮廓光',
          back_prompt: '背面立姿，流畅西装肩线与垂坠长发',
        },
      ],
      storyboard: [
        {
          shot_no: 1,
          time_range: '00:00 - 00:08',
          camera: '特写推近 -> 俯拍慢动作',
          visual: '宴会厅水晶灯折射，高脚杯倾斜滑落，女主指尖稳稳接住',
          dialogue: '“这份合同里的条款，你确定要当着董事会的面念完吗？”',
          prompt_en: 'Close-up slow-motion shot in luxury banquet hall, crystal wine glass caught mid-air, cinematic lighting',
        },
        {
          shot_no: 2,
          time_range: '00:08 - 00:18',
          camera: '中景环绕跟拍',
          visual: '女主转身将文件展开在长桌上，四周宾客神色骤变',
          dialogue: '“从今天起，股权书上的签名顺序该换一换了。”',
          prompt_en: 'Medium orbiting dolly shot around confident female lead laying documents on marble table, dramatic contrast',
        },
      ],
    },
  },
  {
    id: 'rpt_demo_analysis_02',
    report_type: 'video_analysis',
    ref_id: 'ana_014',
    title: '国潮运动鞋 360° 动作白模与深度序列提取报告',
    duration_sec: 12,
    resolution: '1920x1080',
    summary: '已提取 30fps 时序深度序列与 DWPose 骨骼稳定曲线，遮挡率低于 2.4%，适合白模复刻。',
    created_at: '2026-12-16T08:45:00Z',
    report_payload: {
      analysis_summary: {
        fps: 30,
        frame_count: 360,
        depth_engine: 'Video-Depth-Anything',
        pose_confidence_avg: 0.96,
        recommended_long_side: 768,
        occlusion_ratio: '2.4%',
      },
    },
  },
  {
    id: 'rpt_demo_prompt_03',
    report_type: 'prompt_extract',
    ref_id: 'prm_029',
    title: '赛博霓虹美妆快剪镜头提示词反推归档',
    duration_sec: 15,
    resolution: '1080x1920',
    summary: '反推出 2 组高复用性双语光影提示词与负向约束，已可直接用于 Z-Image-Turbo 与 MiniMax-H3。',
    created_at: '2026-12-15T19:12:00Z',
    report_payload: {
      extracted_prompts: [
        {
          title: '霓虹雨夜微距口红质感',
          prompt_zh: '赛博都市雨夜橱窗，哑光金属管身口红置于反光黑曜石水面，靛蓝与洋红霓虹倒影，微距景深',
          prompt_en: 'Cyberpunk rainy night macro shot of matte metallic lipstick on wet obsidian surface, indigo neon reflections',
        },
      ],
    },
  },
];
