import type { DirectorAdProfile, DirectorProductionTemplate, H3ModeValue } from './types';

export const H3_MODE_OPTIONS: Array<{ value: H3ModeValue; label: string; hint: string }> = [
  { value: 't2va', label: 'T2VA 文生视频', hint: '纯文字描述生成完整音画视频' },
  { value: 'i2va', label: 'I2VA 首帧生视频', hint: '绑定 1 张关键帧图片延续运动' },
  { value: 'fl2va', label: 'FL2VA 首尾帧', hint: '绑定首帧与尾帧精准衔接起止状态' },
  { value: 'l2va', label: 'L2VA 尾帧生视频', hint: '锚定结束英雄帧反推前置运镜与动作' },
  { value: 'ref2va', label: 'Ref2VA 全参考', hint: '支持 2~9 张参考图锁定人物道具与场景' },
];

export const SOURCE_STATUS_OPTIONS = [
  { value: 'unknown', label: '待核验（仅记录，不入生成包）' },
  { value: 'user-provided', label: '用户提供（已自有素材）' },
  { value: 'verified-official', label: '已核验官方资料' },
  { value: 'licensed', label: '已获得授权许可' },
  { value: 'study-only', label: '仅供方法研究（禁止直接入包）' },
];

export const TOTAL_DURATION_OPTIONS = [8, 10, 15, 20, 30, 40, 60, 80, 90, 120];
export const DURATION_FILTER_BUCKETS = [8, 10, 15, 20, 30];
export const ASPECT_RATIO_OPTIONS = ['16:9', '9:16', '1:1', '4:3', '3:4', '21:9'];

export const FALLBACK_PRINCIPLES_5: string[] = [
  '先确定观众要理解或感受到的变化，再决定摄影机。',
  '先建立来源台账、资产圣经和关键帧，再编写逐段模型提示词。',
  '每个生成段使用一个精确时长；生成时长与最终剪辑时长分别记录。',
  '连续镜头必须交接人物、服装、道具、轴线、光向、环境和声音状态。',
  '公开案例只提炼通用方法；受限资产、提示词、参数、种子和工作流不进入生成包。',
];

export const FALLBACK_AD_PROFILES_7: DirectorAdProfile[] = [
  {
    id: 'general-director',
    title: '通用导演写作',
    category: '通用',
    summary: '保留原有导演思维与 H3 格式，不强加广告结构。',
    beatStrategy: '先写观众要理解的状态变化，再确定动作、镜头与结尾停稳。',
    shotLanguage: '每镜只承担一个叙事目的，景别变化必须揭示新信息或反应。',
    cameraLanguage: '写明机位、运动类型、幅度、速度和结束构图；动作与镜头不可同时过载。',
    soundEdit: '分清现场声、对白与观众听到的配乐；跨段声音要有交接。',
    claimPolicy: '不新增用户未提供的品牌事实、数据、功效或认证。',
    sourceIds: ['minimax-h3-skill-official'],
  },
  {
    id: 'thai-emotional-turn',
    title: '泰式情感反转',
    category: '泰式广告',
    summary: '先让观众根据表面现象误判，再用可见细节揭示动机并自然落地品牌价值。',
    beatStrategy: '表面判断 -> 重复细节 -> 新信息重估 -> 克制情绪回报。',
    shotLanguage: '用近景反应与物件特写传递信息差，不依赖台词直白说教。',
    cameraLanguage: '前段克制平视观察，反转节点使用轻推进或眼神轴线切换。',
    soundEdit: '前置环境声保持写实克制，反转后以极轻呼吸或温暖音色收束。',
    claimPolicy: '情感立意不虚构医疗或收益承诺，品牌价值落点真实可证。',
    legacyIds: ['thai_emotional_twist'],
  },
  {
    id: 'thai-comic-contrast',
    title: '泰式喜剧反差',
    category: '泰式广告',
    summary: '通过人物言行与现实结果的强烈反差制造戏剧喜剧感，再合理回钩产品卖点。',
    beatStrategy: '建立小欲望 -> 掩饰或升级冲突 -> 视觉揭露反转 -> 产品真实解围。',
    shotLanguage: '定格夸张动作与反应空拍，切大特写放大细节错位。',
    cameraLanguage: '干脆正反打与快速摇镜转折，留足 0.5 秒笑点反应停留。',
    soundEdit: '突出真实动作拟音对比与突停静默，避免廉价卡通音效堆砌。',
    claimPolicy: '夸张只作用于戏剧反差，产品功能展现保持物理写实。',
    legacyIds: ['thai_comedy_twist'],
  },
  {
    id: 'product-visible-proof',
    title: '产品可见实证',
    category: '产品宣传',
    summary: '每段只证明一个真实核心卖点，用材质接触、物理状态变化与使用结果替代空泛口号。',
    beatStrategy: '外观锁定 -> 接触触发 -> 物理可见变化 -> 英雄帧稳定收束。',
    shotLanguage: '微距材质、光线折射与真实使用手感交错推进。',
    cameraLanguage: '微距慢推与精准跟焦，结尾英雄帧稳定停留 ≥1 秒。',
    soundEdit: '放大材质阻尼、水滴、开关按压等质感拟音建立真实信任。',
    claimPolicy: '严禁虚构实验数据或未授权认证标识，文字与参数留待后期叠加。',
    legacyIds: ['product_visible_proof'],
  },
  {
    id: 'brand-human-mechanism',
    title: '全球品牌价值片',
    category: '品牌宣传',
    summary: '把企业与技术能力落到具体人物处境与工作机制中，用连续因果证明品牌承诺。',
    beatStrategy: '真实痛点 -> 机制介入 -> 协同变化 -> 真实人群受益与承诺。',
    shotLanguage: '中远景建立空间秩序，特写人物眼神与操作动作交接。',
    cameraLanguage: '稳健轨道推进与清晰轴线衔接，避免无意义的炫技旋转。',
    soundEdit: '现场机械与人声底噪自然过渡到积极稳健的主题旋律。',
    claimPolicy: 'Logo、数据与产品 UI 只使用已核验官方资料。',
    legacyIds: ['brand_global_value'],
  },
  {
    id: 'kinetic-match-cut',
    title: '动作匹配与节奏剪辑',
    category: '全球广告',
    summary: '利用跨场景相同动作方向、构图重心或速度曲线实现丝滑匹配剪辑。',
    beatStrategy: '起势动作 -> 同向匹配转场 -> 节奏加速升级 -> 统一停稳定格。',
    shotLanguage: '精确设计每段出口构图落点与下段入口动作起点一致。',
    cameraLanguage: '明确标出推拉方向、运动速度与结束构图中心位置。',
    soundEdit: '以动作敲击、开合或脚步节拍作为段间剪辑切点锚点。',
    claimPolicy: '转场动作服务于真实产品/叙事逻辑，避免乱码叠加文字。',
  },
  {
    id: 'sensory-feature-metaphor',
    title: '功能感官可视化',
    category: '全球广告',
    summary: '将抽象功能（降噪、轻盈、冷却、护眼等）转化为可被摄影机拍到的物理隐喻。',
    beatStrategy: '感官压迫环境 -> 功能触发节点 -> 物理环境突变 -> 舒适定格。',
    shotLanguage: '通过光影冷暖、尘埃/水波动态或声场静默呈现功能前后对照。',
    cameraLanguage: '对比前后景深、速度变化，触发瞬间保持主主体位置稳定。',
    soundEdit: '高频喧嚣骤降为纯净声场等强听觉对比，严守 H3 音画字段规范。',
    claimPolicy: '明确标注感官视觉隐喻边界，不冒充实验室显微实拍。',
  },
];

export const FALLBACK_PROD_TEMPLATES_9: DirectorProductionTemplate[] = [
  {
    id: 'enterprise-brand-film',
    title: '企业品牌宣传片',
    category: '品牌',
    defaultCreativeProfileId: 'brand-human-mechanism',
    purpose: '把企业能力转化为可见的机制、证据、结果与行动号召。',
    summary: '适合园区、科技公司、平台、服务与发布会开场，避免只用粒子和空泛未来感。',
    tags: ['品牌真值', '机制证明', '企业形象', 'CTA'],
    defaultSpec: { totalDuration: 40, segmentDuration: 10, aspectRatio: '16:9', mode: 't2va' },
    directingStrategy: '问题或机会 → 企业介入 → 能力如何运作 → 可验证结果 → 品牌承诺与 CTA。',
    requiredInputs: ['企业/品牌名称', '目标受众', '官方 Logo 与品牌色', '真实业务能力或界面', '事实口号与 CTA'],
    masterPrompt: '请为【企业/品牌】制作【总时长】秒、【画幅】的企业宣传片导演包，先建立品牌事实与来源台账，再按“问题—机制—结果—承诺”拆解每段【单段时长】秒分镜。',
    qualityChecks: ['每项能力都有可见机制或使用情境', '品牌事实和 CTA 有来源', 'Logo 与精确文字留到后期', '最后画面至少稳定停留 1 秒'],
  },
  {
    id: 'minimal-product-ad',
    title: '极简产品广告',
    category: '电商',
    defaultCreativeProfileId: 'product-visible-proof',
    purpose: '保持产品形体和标签准确，用材质、动作与使用结果证明卖点。',
    summary: '适合新品发布、美妆护肤、数码硬件与高转化社媒投放。',
    tags: ['产品实证', '材质光影', '英雄帧'],
    defaultSpec: { totalDuration: 30, segmentDuration: 10, aspectRatio: '9:16', mode: 'i2va' },
    directingStrategy: '锁定外观身份 → 真实使用动作 → 可见变化结果 → 稳定英雄帧。',
    requiredInputs: ['产品外观参考图', '核心可拍卖点', '目标使用人群', '品牌禁区约束'],
    masterPrompt: '请围绕【产品名称】制作【总时长】秒、【画幅】的极简产品实证广告导演包，每段【单段时长】秒只证明一个可视化核心卖点。',
    qualityChecks: ['产品轮廓、配色与标签一致', '动作包含接触与可见变化', '结尾留 1~2 秒稳态英雄帧'],
  },
];
