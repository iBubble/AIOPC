import type {
  AspectRatioId,
  EcommerceTemplate,
  EcommerceTierId,
  ImageChannelId,
  LoraItem,
} from './types';

export interface ChannelMeta {
  id: ImageChannelId;
  label: string;
  engineTag: string;
  mode: 'generate' | 'edit';
  badge: string;
  maxRefs: number;
  desc: string;
}

export const IMAGE_CHANNELS: ChannelMeta[] = [
  { id: 'z_image_turbo', label: 'Z-Image-Turbo', engineTag: 'Z-Image-Turbo', mode: 'generate', badge: '本地 9 步极速', maxRefs: 0, desc: '文生图主力引擎，9 步毫秒级出图' },
  { id: 'qwen_image_edit', label: 'Qwen-Edit-2511', engineTag: 'Qwen-Image-Edit-2511', mode: 'edit', badge: '本地多图编辑', maxRefs: 9, desc: '支持 1-9 张参考图一致性编辑与多视角控制' },
  { id: 'h3_image_4k', label: 'MiniMax-H3-4K', engineTag: 'MiniMax-H3-Image', mode: 'generate', badge: '本地 4K 精绘', maxRefs: 4, desc: '400 万像素高精细商业质感直出' },
  { id: 'image_std', label: '外部生图 · 标准', engineTag: 'External', mode: 'generate', badge: '云端同步', maxRefs: 4, desc: '走 API 接入卡片 image_std 通道' },
  { id: 'image_26', label: '外部生图 · 26', engineTag: 'External', mode: 'generate', badge: '云端精修', maxRefs: 9, desc: '走 API 接入卡片 image_26 文生图/高阶指令编辑' },
  { id: 'image_async', label: '外部生图 · 异步', engineTag: 'External', mode: 'generate', badge: '云端异步', maxRefs: 9, desc: '走 API 接入卡片 image_async 异步队列' },
];

export const ASPECT_RATIOS: { id: AspectRatioId; label: string; size: string }[] = [
  { id: '1:1', label: '1:1 方形', size: '1024x1024' },
  { id: '3:4', label: '3:4 小红书', size: '896x1152' },
  { id: '4:3', label: '4:3 画册', size: '1152x896' },
  { id: '9:16', label: '9:16 竖屏', size: '768x1344' },
  { id: '16:9', label: '16:9 横屏', size: '1344x768' },
  { id: '21:9', label: '21:9 电影', size: '1536x640' },
];

/** 19 个实测 PEFT LoRA 内置精简清单（后端 /api/v1/images/loras 不可达时优雅降级） */
export const FALLBACK_LORAS: LoraItem[] = [
  { id: 'zit-detail-slider', name: 'zit-detail-slider', display_name: '细节强度滑块', engine: 'Z-Image-Turbo', target: 't2i', category: '画质细节', default_scale: 0.8, min_scale: -2, max_scale: 2, trigger_prompts: ['ultra detailed texture'], verified: true },
  { id: 'zit-light-slider', name: 'zit-light-slider', display_name: '光影明暗滑块', engine: 'Z-Image-Turbo', target: 't2i', category: '光影氛围', default_scale: 1.0, min_scale: -2, max_scale: 2, trigger_prompts: ['volumetric rim light'], verified: true },
  { id: 'zit-photobox-angle', name: 'zit-photobox-angle', display_name: 'PhotoBOX 镜头视角', engine: 'Z-Image-Turbo', target: 't2i', category: '机位透视', default_scale: 0.85, min_scale: 0, max_scale: 1.5, trigger_prompts: ['low-angle hero shot'], verified: true },
  { id: 'zit-filmstill-cinematic', name: 'zit-filmstill-cinematic', display_name: '电影剧照质感', engine: 'Z-Image-Turbo', target: 't2i', category: '胶片色调', default_scale: 0.8, min_scale: 0, max_scale: 1.5, trigger_prompts: ['CINEMATIC', 'FILM STILL'], verified: true },
  { id: 'zit-realism', name: 'zit-realism', display_name: '写实摄影增强', engine: 'Z-Image-Turbo', target: 't2i', category: '写实摄影', default_scale: 0.8, min_scale: 0, max_scale: 1.5, trigger_prompts: ['candid DSLR photography'], verified: true },
  { id: 'zit-classic-painting', name: 'zit-classic-painting', display_name: '古典油画艺术', engine: 'Z-Image-Turbo', target: 't2i', category: '艺术绘画', default_scale: 0.85, min_scale: 0, max_scale: 1.5, trigger_prompts: ['classical oil painting'], verified: true },
  { id: 'qwen2511-multi-angles', name: 'qwen2511-multi-angles', display_name: '96 机位多视角', engine: 'Qwen-Image-Edit-2511', target: 'i2i', category: '多视角', default_scale: 0.9, min_scale: 0, max_scale: 1.5, trigger_prompts: ['multi-angle character sheet'], verified: true },
  { id: 'qwen2511-upscale-2k', name: 'qwen2511-upscale-2k', display_name: '2K 无损超分', engine: 'Qwen-Image-Edit-2511', target: 'i2i', category: '画质超分', default_scale: 0.9, min_scale: 0, max_scale: 1.5, trigger_prompts: ['2k lossless upscale'], verified: true },
  { id: 'qwen2511-light-transfer', name: 'qwen2511-light-transfer', display_name: '双图光照迁移', engine: 'Qwen-Image-Edit-2511', target: 'i2i', category: '光影合成', default_scale: 0.9, min_scale: 0, max_scale: 1.5, trigger_prompts: ['studio light transfer'], verified: true },
  { id: 'qwen2511-material-preview', name: 'qwen2511-material-preview', display_name: '3D 材质预览', engine: 'Qwen-Image-Edit-2511', target: 'i2i', category: '工业材质', default_scale: 0.9, min_scale: 0, max_scale: 1.5, trigger_prompts: ['PBR material render'], verified: true },
  { id: 'qwen2511-extract-texture', name: 'qwen2511-extract-texture', display_name: '材质贴图提取', engine: 'Qwen-Image-Edit-2511', target: 'i2i', category: '贴图提取', default_scale: 0.9, min_scale: 0, max_scale: 1.5, trigger_prompts: ['seamless albedo texture'], verified: true },
  { id: 'h3img-super-detail', name: 'h3img-super-detail', display_name: '4K 微纹理锐化', engine: 'MiniMax-H3-Image', target: 'image', category: '4K 精绘', default_scale: 0.8, min_scale: 0, max_scale: 1.5, verified: false },
  { id: 'h3img-ref-fidelity', name: 'h3img-ref-fidelity', display_name: '多图主体保真', engine: 'MiniMax-H3-Image', target: 'image', category: '一致性', default_scale: 1.0, min_scale: 0, max_scale: 1.5, verified: false },
  { id: 'h3img-outpaint', name: 'h3img-outpaint', display_name: '无缝扩图补边', engine: 'MiniMax-H3-Image', target: 'image', category: '画幅延展', default_scale: 1.0, min_scale: 0, max_scale: 1.5, verified: false },
  { id: 'h3img-realmforge-anime', name: 'h3img-realmforge-anime', display_name: '奇幻动漫插画', engine: 'MiniMax-H3-Image', target: 'image', category: '二次元', default_scale: 0.85, min_scale: 0, max_scale: 1.5, verified: false },
  { id: 'h3-realism-slider', name: 'h3-realism-slider', display_name: '皮肤写实滑块', engine: 'MiniMax-H3', target: 'video', category: '视频写实', default_scale: 1.2, min_scale: 0.25, max_scale: 2, verified: true },
  { id: 'h3-locked-stab', name: 'h3-locked-stab', display_name: '主体锁定防抖', engine: 'MiniMax-H3', target: 'video', category: '运镜防抖', default_scale: 0.85, min_scale: 0, max_scale: 1.5, verified: true },
  { id: 'h3-bullet-time', name: 'h3-bullet-time', display_name: '子弹时间环绕', engine: 'MiniMax-H3', target: 'video', category: '环绕特效', default_scale: 0.9, min_scale: 0, max_scale: 1.5, verified: true },
  { id: 'h3-age-slider', name: 'h3-age-slider', display_name: '年龄控制滑块', engine: 'MiniMax-H3', target: 'video', category: '时空演变', default_scale: 1.0, min_scale: -2, max_scale: 2, verified: true },
];

export const FALLBACK_ECOM_TEMPLATES: EcommerceTemplate[] = [
  { id: 'universal', name: '全平台通用', badge: '平衡转化', ratio: '1:1 + 3:4', desc: '简洁棚拍光影与清晰卖点留白，全渠道直投' },
  { id: 'taobao', name: '淘宝主图', badge: '高点击率', ratio: '1:1 / 3:4', desc: '突出折扣/核心利益点构图，抓眼第一视觉' },
  { id: 'tmall', name: '天猫旗舰', badge: '品牌质感', ratio: '1:1 / 3:4', desc: '低饱和极简奢感布光，强调工艺细节与品牌调性' },
  { id: 'jd', name: '京东自营', badge: '参数硬核', ratio: '1:1', desc: '清透冷白科技棚拍风，适合 3C/家电/品质日用' },
  { id: 'pdd', name: '拼多多爆款', badge: '强促销感', ratio: '1:1', desc: '高对比高饱和视觉张力，突出性价比与多件实拍' },
  { id: 'douyin', name: '抖音电商', badge: '竖屏种草', ratio: '3:4 / 9:16', desc: '实景氛围强代入感，适配直播间切片与信息流' },
  { id: 'kuaishou', name: '快手小店', badge: '真实接地气', ratio: '3:4', desc: '自然光生活实拍质感，强调真实买家体验' },
  { id: 'channels', name: '微信视频号', badge: '品质私域', ratio: '3:4 / 1:1', desc: '温暖克制中产审美，适配朋友圈九宫格与长图' },
];

export const ECOM_TIERS: {
  id: EcommerceTierId;
  name: string;
  count: number;
  badge: string;
  breakdown: string;
}[] = [
  { id: 'v3_lite', name: 'V3 轻量测款', count: 11, badge: '极速上架', breakdown: '主图 4 + 详情 4 + 买家秀 2 + 长图 1' },
  { id: 'v2_standard', name: 'V2 标准爆款', count: 15, badge: '推荐方案', breakdown: '主图 5 + 详情 5 + 买家秀 3 + 长图 2' },
  { id: 'v1_flagship', name: 'V1 旗舰全案', count: 25, badge: '全渠道满配', breakdown: '主图 7 + 详情 9 + 买家秀 6 + 长图 3' },
];

export const ECOM_CATEGORY_META: Record<
  'main' | 'detail' | 'buyer_show' | 'social_long',
  { label: string; shortDesc: string }
> = {
  main: { label: '商品主图', shortDesc: '搜索首图 / 多角度棚拍' },
  detail: { label: '详情页核心图', shortDesc: '核心卖点 / 材质细节 / 规格参数' },
  buyer_show: { label: 'AI 买家秀', shortDesc: '真实生活场景 / 多人种草实拍' },
  social_long: { label: '朋友圈 · 小红书长图', shortDesc: '高转化图文海报与竖屏种草长图' },
};
