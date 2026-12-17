export interface DirectorSegment {
  index: number;
  time_range?: string;
  duration_s: number;
  shot_size?: string;
  camera_movement?: string;
  action?: string;
  dialogue?: string;
  audio_bgm?: string;
  prompt_zh: string;
  prompt_en?: string;
}

export interface AssetBible {
  characters?: string;
  scenes?: string;
  props?: string;
  lighting?: string;
  sound_rules?: string;
}

export interface DirectorScript {
  id: string;
  workspace_id?: string;
  script_kind?: string;
  title: string;
  category?: string;
  production_template?: string;
  creative_strategy?: string;
  duration_s?: number;
  total_duration_sec?: number;
  segment_duration_s?: number;
  segment_duration_sec?: number;
  aspect_ratio: string;
  h3_mode: string;
  hook_strategy?: string;
  asset_bible?: AssetBible;
  segments: DirectorSegment[];
  tags?: string[];
  created_at?: string;
}

export interface BenchmarkWork {
  id: string;
  title: string;
  brand?: string;
  category?: string;
  duration?: string;
  highlight?: string;
  structure?: string;
  cover_image?: string;
  linked_script_id?: string;
  takeaways?: string[];
}

export const PRODUCTION_TEMPLATES = [
  { id: 'brand_manifesto_30s', label: '品牌宣言片 · 30s (3×10s)', duration: 30, seg: 10, ratio: '16:9', mode: 't2va' },
  { id: 'ecom_hero_15s', label: '电商爆品转化 · 15s (3×5s)', duration: 15, seg: 5, ratio: '9:16', mode: 'ref2va' },
  { id: 'hook_punch_8s', label: '黄金前8秒强钩子 · 8s', duration: 8, seg: 8, ratio: '9:16', mode: 't2va' },
  { id: 'twist_drama_20s', label: '情感/喜剧反转短剧 · 20s (2×10s)', duration: 20, seg: 10, ratio: '9:16', mode: 'fl2va' },
  { id: 'tech_launch_30s', label: '科技新品发布会 · 30s (3×10s)', duration: 30, seg: 10, ratio: '16:9', mode: 'fl2va' },
  { id: 'ip_talking_20s', label: 'IP 质感口播短片 · 20s (2×10s)', duration: 20, seg: 10, ratio: '9:16', mode: 'ref2va' },
  { id: 'guofeng_aesthetic_20s', label: '新中式国风美学 · 20s (2×10s)', duration: 20, seg: 10, ratio: '9:16', mode: 't2va' },
  { id: 'micro_film_60s', label: '高定微电影 · 60s (6×10s)', duration: 60, seg: 10, ratio: '16:9', mode: 'fl2va' },
];

export const CREATIVE_STRATEGIES = [
  { id: 'pain_reversal', label: '痛点冷开场 + 极致反转', desc: '前 3 秒抛出真实焦虑痛点，中段以产品/方案瞬间破局。' },
  { id: 'visual_spectacle', label: '视觉奇观 + 材质微距', desc: '高频微距光影、一镜到底运镜拉满商业大片高级感。' },
  { id: 'social_proof', label: '场景代入 + 信任证言', desc: '用真实使用场景与对比数据建立强信任转化闭环。' },
  { id: 'emotional_arc', label: '情绪递进 + 价值升华', desc: '克制铺垫人物故事线，尾声落点品牌精神共鸣。' },
];

export const FALLBACK_WORKS: BenchmarkWork[] = [
  { id: 'w1', title: '极简科技旗舰发布片', brand: '消费电子标杆', category: '科技发布', duration: '30s', highlight: '微距材质 + 节奏鼓点卡点转场', structure: '3×10s 递进：悬念轮廓 → 核心芯片透视 → 全景定帧', takeaways: ['统一冷金属与暖边光色温', '每 5 秒至少一次明显运镜速度变化'] },
  { id: 'w2', title: '美妆精华 15 秒高转化种草', brand: '新消费护肤', category: '电商爆品', duration: '15s', highlight: '水滴微距 + 肌肤前后通透感对照', structure: '3×5s：痛点特写 → 质地流动 → 自信微笑定妆', takeaways: ['保持主瓶身在 ref2va 资产圣经中外观绝对一致'] },
  { id: 'w3', title: '东方宋锦服饰高定美学片', brand: '新中式国风', category: '国风美学', duration: '20s', highlight: '晨雾光线与丝绸垂坠慢动作', structure: '2×10s：远景意境铺陈 → 刺绣纹理与回眸特写', takeaways: ['中英文双语强调丝绸纹理与电影胶片颗粒'] },
  { id: 'w4', title: '单人超级个体生态宣言', brand: 'AI-OPC 品牌片', category: '品牌宣传', duration: '40s', highlight: '深夜孤岛到协同生态的视觉情绪跃迁', structure: '4×10s：痛点压迫 → 破局点亮 → 全链路绽放 → 品牌落版', takeaways: ['声景从机械键盘焦虑感自然过渡至明快电子脉冲'] },
  { id: 'w5', title: '咖啡馆 20 秒悬疑反转短剧', brand: '短剧爆款模型', category: '悬疑短剧', duration: '20s', highlight: '过肩双视角与物件线索特写', structure: '2×10s：反常细节植入 → 眼神切换真相揭晓', takeaways: ['用 fl2va 锁定首尾帧表情变化避免人物跳脸'] },
  { id: 'w6', title: '手作烘焙探店嗅觉叙事', brand: '本地生活美食', category: '美食探店', duration: '15s', highlight: '热气升腾逆光与酥脆切开特写', structure: '3×5s：出炉热气 → 切面拉丝 → 满足品尝', takeaways: ['音效标注烘焙酥脆声增强感官代入'] },
  { id: 'w7', title: '职场主理人干货 IP 开篇', brand: '知识付费 IP', category: '口播IP', duration: '20s', highlight: '演播室浅景深三点布光 + B-roll 穿插', structure: '2×10s：金句抛锚 → 数据卡片视觉化演绎', takeaways: ['口播台词严格控在 45-55 字每 10 秒'] },
  { id: 'w8', title: '户外机能冲锋衣雨幕实测', brand: '运动户外', category: '商业广告', duration: '30s', highlight: '高帧率水珠滑落与山脊航拍', structure: '3×10s：暴雨压境 → 面料荷叶效应微距 → 登顶远眺', takeaways: ['结合广角低机位仰拍强化力量感'] },
];
