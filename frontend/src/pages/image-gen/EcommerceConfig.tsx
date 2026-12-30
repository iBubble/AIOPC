import type { EcommerceProject, EcommerceSlotItem, EcommerceTemplate, EcommerceTierId } from './types';

export interface EcommerceCopySection {
  id: string;
  title: string;
  body: string;
  sourceBound: boolean;
  reviewRequired?: boolean;
}

export interface EcommerceOrganizedMeta {
  sections: EcommerceCopySection[];
  engine: string;
  usedLocalModel: boolean;
  fallback: boolean;
  warnings: string[];
}

export interface EcommerceSlotEx extends EcommerceSlotItem {
  slot_key?: string;
  key?: string;
  prompt?: string;
  custom_prompt?: string;
  channel?: 'wechat' | 'xiaohongshu' | string;
  delivery_format?: string;
  variant_label?: string;
  dir_name?: string;
  size?: string;
}

export interface EcommerceProjectEx extends Omit<EcommerceProject, 'slots'> {
  product_sha256?: string;
  client_request_id?: string;
  can_retry?: boolean;
  error_message?: string;
  slots: EcommerceSlotEx[];
}

export const ECOM_PLATFORMS_9: EcommerceTemplate[] = [
  { id: 'universal', name: '全平台通用', badge: '通用 · 平衡转化', ratio: '1:1 / 3:4', desc: '兼顾主流电商平台清晰信息层级、商业质感与移动端转化' },
  { id: 'taobao', name: '淘宝', badge: '淘 · 高点击率', ratio: '1:1 / 3:4', desc: '生活化且有购买吸引力，信息层级清晰，适合商品浏览' },
  { id: 'tmall', name: '天猫', badge: '猫 · 品牌质感', ratio: '1:1 / 3:4', desc: '品牌旗舰店质感，精致布光、留白充足，突出品质背书' },
  { id: 'jd', name: '京东', badge: '京 · 参数信赖', ratio: '1:1', desc: '理性专业、干净利落、参数与功能表达清晰，强调可靠品质' },
  { id: 'pdd', name: '拼多多', badge: '拼 · 高转化', ratio: '1:1', desc: '高辨识度、高转化、卖点直观，画面鲜明但不廉价堆砌' },
  { id: 'douyin', name: '抖音商城', badge: '抖 · 竖屏种草', ratio: '3:4 / 9:16', desc: '短视频电商审美，强视觉钩子、潮流场景、首屏冲击力' },
  { id: 'kuaishou', name: '快手小店', badge: '快 · 真实亲和', ratio: '3:4 / 9:16', desc: '真实可信、生活化、有亲和力，突出实际使用价值与口碑感' },
  { id: 'channels', name: '视频号/微信', badge: '视 · 私域分享', ratio: '1:1 / 3:4', desc: '可信赖的社交推荐感，简洁大方，适配朋友圈与视频号阅读' },
  { id: 'xiaohongshu', name: '小红书', badge: '红 · 笔记美学', ratio: '3:4', desc: '审美化生活方式笔记，高级自然、可收藏分享，避免硬广堆砌' },
];

export const ECOM_TIERS_V2: Array<{
  id: EcommerceTierId;
  code: string;
  name: string;
  count: number;
  badge: string;
  counts: { main: number; detail: number; buyer_show: number; long_poster: number };
  breakdown: string;
  desc: string;
}> = [
  {
    id: 'v3_lite',
    code: 'V3',
    name: 'V3 轻量套图',
    count: 11,
    badge: '快速测款',
    counts: { main: 3, detail: 3, buyer_show: 3, long_poster: 2 },
    breakdown: '主图 3 + 详情 3 + 买家秀 3 + 超长图 2',
    desc: '快速测款与内容投放（3+3+3+2）',
  },
  {
    id: 'v2_standard',
    code: 'V2',
    name: 'V2 标准套图',
    count: 15,
    badge: '推荐方案',
    counts: { main: 5, detail: 5, buyer_show: 3, long_poster: 2 },
    breakdown: '主图 5 + 详情 5 + 买家秀 3 + 超长图 2',
    desc: '日常上新与多平台铺货（5+5+3+2）',
  },
  {
    id: 'v1_flagship',
    code: 'V1',
    name: 'V1 旗舰整案',
    count: 25,
    badge: '完整交付',
    counts: { main: 9, detail: 9, buyer_show: 5, long_poster: 2 },
    breakdown: '主图 9 + 详情 9 + 买家秀 5 + 超长图 2',
    desc: '新品首发与完整店铺视觉（9+9+5+2）',
  },
];

export const ECOM_CHECK_PARTITIONS: Array<{
  category: 'main' | 'detail' | 'buyer_show' | 'long_poster';
  label: string;
  shortBranch: string;
  desc: string;
  checkTip: string;
}> = [
  {
    category: 'main',
    label: '商品主图 · 差异化视角',
    shortBranch: '差异化主图',
    desc: '对比正面、侧面、近景与细节，核对包装标识与零件数量。',
    checkTip: '每张采用独立机位与负空间构图，严禁同批雷同。',
  },
  {
    category: 'detail',
    label: '商品详情页 · 独立版式',
    shortBranch: '独立详情页',
    desc: '按卖点、材质、结构、步骤与规格分区，逐项比对母图与确认文案。',
    checkTip: '重点核查尺寸、单位与适用范围，未提供参数不虚构。',
  },
  {
    category: 'buyer_show',
    label: 'AI 买家秀场景',
    shortBranch: 'AI 场景示意',
    desc: '重点检查人物手部接触关系与商品比例（仅作场景展示，非真实评价）。',
    checkTip: 'AI 生成场景示意，不可冒充真实消费者评价或订单截图。',
  },
  {
    category: 'long_poster',
    label: '电商超长图 · 1080×auto',
    shortBranch: '双渠道超长图',
    desc: '微信朋友圈暗金版 + 小红书暖粉版真超长图，点击可纵向全幅滚动审阅。',
    checkTip: '从上到下检查字体清晰度、图片对齐与底部是否截断。',
  },
];

export const ECOM_SECTION_TITLES: Array<{ id: string; title: string; sourceBound: boolean; reviewRequired?: boolean }> = [
  { id: 'hero', title: '首屏商品概览', sourceBound: true },
  { id: 'product-introduction', title: '产品介绍', sourceBound: true },
  { id: 'core-selling-points', title: '核心卖点', sourceBound: true },
  { id: 'detailed-description', title: '详细说明', sourceBound: true },
  { id: 'specifications', title: '规格参数', sourceBound: true },
  { id: 'audience', title: '适用说明', sourceBound: true },
  { id: 'visual-matrix', title: '视觉矩阵', sourceBound: false },
  { id: 'review', title: '发布前复核', sourceBound: false, reviewRequired: true },
];
