import { formatBytes } from '@/pages/asset-lib/downloadUtils';
import type { ShowcaseArtifactItem, ShowcaseKindFilter } from './types';

export interface ShowcaseItemMeta {
  title: string;
  moduleLabel: string;
  highlight: string;
}

export const WAVE_BADGE_MAP: Record<string, { label: string; version: string }> = {
  engine_compare: { label: '三档引擎 5s 对比', version: 'v2.0.1' },
  wave_a: { label: 'Wave A · M1', version: 'v1.9.0' },
  wave_b: { label: 'Wave B · M2-M3', version: 'v1.9.2' },
  wave_c: { label: 'Wave C · M4-M5', version: 'v2.0.0' },
};

export const SHOWCASE_META_MAP: Record<string, ShowcaseItemMeta> = {
  compare_01_ditto_fullhead_5s: { title: '对比① Ditto 6DoF 全头驱动（47s · 768×1024）', moduleLabel: '08+06 · 口播对比', highlight: 'NPU 3 实测 47.27s 出裸片（含切卡）+ 51.48s 模板封装，面部保真度最高、24fps' },
  compare_02_wan22_s2v_5s: { title: '对比② Wan2.2-S2V-14B 全身/手势（213s · 512×704）', moduleLabel: '08+06 · 口播对比', highlight: 'NPU 3 实测 212.95s 出裸片 + 40.13s 模板封装，含自然手势动作、16fps' },
  compare_03_h3_ref2va_5s: { title: '对比③ MiniMax-H3 ref2va+Lipsync（260s · 720×1280）', moduleLabel: '08+06 · 口播对比', highlight: 'NPU 6-7 实测 260.37s 出裸片 + 56.72s 模板封装，肢体表演丰富、24fps' },
  wave_a_01_h3_rewrite: { title: 'MiniMax-H3 五模式提示词重写', moduleLabel: '03 · 提示词引擎', highlight: 'Qwen3.8-27B 确定性重写 t2va 双镜规范通过' },
  wave_a_02_director_storyboard: { title: 'AI 影视导演分镜剧本 + 首帧关键图', moduleLabel: '07 · 导演分镜', highlight: '双分镜故事节拍校验 + Z-Image 1344×768 关键帧' },
  wave_a_03_fast_t2v: { title: '极速文生视频 fast_t2v', moduleLabel: '04 · 视频生成', highlight: 'Z-Image + H3 turbo4 实测 960×544 / 24fps / 5.175s' },
  wave_a_04_mask_inpaint: { title: '局部涂抹重绘 Mask Inpaint', moduleLabel: '03 · 图片生成', highlight: '掩码外像素最大差 0，掩码内重绘 MAD 38.846' },
  wave_a_05_grid_storyboard: { title: '多宫格故事板智能裁边', moduleLabel: '04 · 视频生成', highlight: '1344×768 / 10.0s 自动剥离 6 圆角标并串联出片' },
  wave_a_06_director_console: { title: '导演台局部重跑与分段秒播', moduleLabel: '07 · 导演分镜', highlight: '10.392s 成品实测第一段原样复用、第二段重跑合成' },
  wave_b_01_talking_glass_orbit: { title: '口播模板 · 玻璃星轨特效（Wan2.2 动态）', moduleLabel: '06 · 智能剪辑', highlight: 'Wan2.2-S2V-14B 人物图配音直出动态手势口播 + 玻璃星轨' },
  wave_b_02_talking_infographic: { title: '口播模板 · 动态信息图频谱（Wan2.2 动态）', moduleLabel: '06 · 智能剪辑', highlight: 'Wan2.2-S2V-14B 动态人物口播 + FFmpeg showfreqs 音频可视化' },
  wave_b_03_talking_translate_zh: { title: '口播模板 · 中文字幕/配音翻译（Wan2.2 动态）', moduleLabel: '06 · 智能剪辑', highlight: 'Wan2.2-S2V-14B 英文人像驱动 + 自动译中硬字幕封装' },
  wave_b_04_talking_adu_vector: { title: '口播模板 · A-DU 矢量舞台（Wan2.2 动态）', moduleLabel: '06 · 智能剪辑', highlight: 'Wan2.2-S2V-14B 动态口播 + 矢量舞台卡片动效渲染' },
  wave_b_05_short_ops_1080x1920: { title: '短视频运营 1080×1920 竖屏成片', moduleLabel: '02 · 运营矩阵', highlight: '30fps 5.434s 抖音/视频号竖屏运营模板成品' },
  wave_b_06_ecom_master: { title: '电商产品白底/场景主图', moduleLabel: '03 · 电商视觉', highlight: '1024×1024 高精度主图直接承接详情套图生成' },
  wave_b_07_ecom_detail_pad_and_regen: { title: '电商详情 1080×1440 模糊延展与单槽重绘', moduleLabel: '03 · 电商视觉', highlight: 'DETAIL_01_OVERVIEW 单槽重绘保留其余板块' },
  wave_b_08_ecom_wechat_dark_gold_long: { title: '微信暗金电商超长详情图', moduleLabel: '03 · 电商视觉', highlight: '1080×6833 微信暗金皮肤多段竖屏长图拼接' },
  wave_b_09_ecom_xhs_warm_pink_long: { title: '小红书暖粉电商超长详情图', moduleLabel: '03 · 电商视觉', highlight: '1080×6833 小红书暖粉视觉规范长图' },
  wave_b_10_gallery_4070: { title: '4,070 项角色姿势服饰图库索引', moduleLabel: '12 · 角色资源库', highlight: '1,499 人像 + 233 组 1,164 姿势 + 1,407 服饰' },
  wave_b_11_full_drive_match_and_video: { title: '全驱数字人 Wan2.2-S2V-14B 本地驱动', moduleLabel: '08 · 数字人', highlight: '720×990 / 16fps / 15.651s + 动作节奏匹配 JSON' },
  wave_b_12_living_avatar: { title: '活体数字人循环动画成片', moduleLabel: '08 · 数字人', highlight: '512×704 / 16fps / 5.188s 细腻微表情活体驱动' },
  wave_b_13_folk_music: { title: '民乐创作 YuE2-3B + 防错译润色', moduleLabel: '09 · 音乐创作', highlight: '33.024s 传统民乐词典防错译与完整人声旋律' },
  wave_b_14_volc_94_and_dialect_tts: { title: '火山 94 音色库与四川方言合成', moduleLabel: '10 · 语音实验室', highlight: '6.456s 方言克隆合成 + 94 音色全目录 JSON' },
  wave_c_01_clip_v2_face_track: { title: '智能剪辑 v2 · 多区间追踪 + 9:16 避头点字幕', moduleLabel: '06 · 智能剪辑', highlight: '720×1280 / 24fps / 5.375s 零重复无截断竖屏字幕' },
  wave_c_02_clip_v2_clean_master: { title: '智能剪辑 v2 · 无字幕洁净母版', moduleLabel: '06 · 智能剪辑', highlight: '720×1280 / 5.375s 纯净无压字商用二剪母版' },
  wave_c_03_clip_v2_jianying_zip: { title: '智能剪辑 v2 · 剪映草稿工程 ZIP', moduleLabel: '06 · 智能剪辑', highlight: '内含 media/ 素材与 3 轨 draft_content.json' },
  wave_c_04_clip_v2_otio: { title: '智能剪辑 v2 · OpenTimelineIO 工程', moduleLabel: '06 · 智能剪辑', highlight: '标准 OTIO 2 轨时间线支持 DaVinci/Premiere 互导' },
  wave_c_05_clip_analytics_diagnosis: { title: '分发复盘 AI 诊断与资产血缘', moduleLabel: '06 · 智能剪辑', highlight: 'Qwen3.8-27B 基于 CTR/完播率诊断并记录血缘边' },
  wave_c_06_drama_decompose: { title: '短剧复刻工坊 · 逐镜拆解与三视图', moduleLabel: '19 · 短剧工坊', highlight: '自动拆解导演思维、角色圣经与逐镜提示词' },
  wave_c_07_history_lineage_and_exports: { title: '历史项目溯源与 Markdown / JSONL 导出', moduleLabel: '17 · 历史项目', highlight: '完整血缘图谱 + 234 行 Markdown 与 Agent JSONL' },
  wave_c_08_ai_assistant_tool_handoff: { title: 'AI 智能助手工具流与页面 Handoff', moduleLabel: '01 · AI 助手', highlight: '@芯片触发 2 次 Tool Calls + 1 张 /smart-clip 卡片' },
  wave_c_09_analysis_clay_white_model: { title: '视频分析 · 人体粘土白模提取', moduleLabel: '15 · 视频分析', highlight: '512×704 / 24fps / 5.0s · ONNX subject_clay 零降级' },
  wave_c_10_analysis_temporal_depth: { title: '视频分析 · 时序立体深度图', moduleLabel: '15 · 视频分析', highlight: '512×704 / 16fps / 8.25s · :29196 full_clay 零降级' },
  wave_c_11_open_licenses_and_matrix: { title: '系统 v2.0 能力矩阵与开源合规清单', moduleLabel: '20 · 系统中心', highlight: '全本地 21 模块能力矩阵与第三方模型许可核验' },
  wave_c_12_video_hd_1080p_and_2k: { title: '高清超分 1080p 成片与 2K 关键帧精修', moduleLabel: '11 · 高清处理', highlight: '1080×1484 / 8.29s + 1504×2048 2K PNG 无水印门禁' },
};

export function getShowcaseMeta(item: ShowcaseArtifactItem): ShowcaseItemMeta {
  return (
    SHOWCASE_META_MAP[item.id] ?? {
      title: item.id,
      moduleLabel: item.module,
      highlight: item.endpoint || '本地算力真实端到端验证成品',
    }
  );
}

export function matchShowcaseKind(item: ShowcaseArtifactItem, filter: ShowcaseKindFilter): boolean {
  if (filter === 'all') return true;
  const primaryKind = item.media_files?.[0]?.kind ?? 'other';
  if (filter === 'doc') return primaryKind === 'json' || primaryKind === 'text' || primaryKind === 'archive' || primaryKind === 'other';
  return primaryKind === filter;
}

export function extractMetricsChips(item: ShowcaseArtifactItem): string[] {
  const chips: string[] = [];
  const ffp = item.ffprobe as Record<string, unknown> | undefined;
  if (ffp?.resolution) chips.push(String(ffp.resolution));
  if (ffp?.duration_sec) chips.push(`${ffp.duration_sec}s`);
  if (ffp?.fps) chips.push(`${String(ffp.fps).replace('/1', '')}fps`);
  const pil = (item.pillow_2k || item.pillow_after || item.pillow) as Record<string, unknown> | undefined;
  if (pil?.resolution) chips.push(String(pil.resolution));
  if (typeof item.size_bytes === 'number' && item.size_bytes > 0) chips.push(formatBytes(item.size_bytes));
  if (item.engine) chips.push(String(item.engine));
  if (Array.isArray(item.models) && item.models.length > 0) chips.push(String(item.models[0]));
  else if (item.model) chips.push(String(item.model));
  return chips.slice(0, 4);
}
