import type {
  HostTelemetry,
  LoraPluginItem,
  ServiceComponentItem,
  SystemTabId,
  VersionInfo,
  WorkflowItem,
} from './types';

export const SYSTEM_TABS: { id: SystemTabId; label: string; hint: string }[] = [
  { id: 'telemetry', label: '实时算力遥测', hint: 'SSE · 6×NPU (NPU 2–7) · 11 模型' },
  { id: 'workflows', label: '工作流方案', hint: '全模态推理编排' },
  { id: 'plugins', label: 'LoRA 与合规血缘', hint: '19+ LoRA · 合规/血缘摘要' },
  { id: 'brand-version', label: '品牌与版本日志', hint: 'v2.0.0 · 动态品牌' },
];

export const DEFAULT_TELEMETRY: HostTelemetry = {
  hostname: 'OPC-ARM64-NPU01',
  arch: 'linux/arm64 (openEuler 22.03)',
  cpu_cores: 192,
  cpu_usage_pct: 18.4,
  load_avg: '6.42 / 5.88 / 5.10',
  mem_used_gb: 312,
  mem_total_gb: 1024,
  disk_mount: '/mnt/data',
  disk_used_tb: 4.8,
  disk_free_tb: 11.2,
  disk_total_tb: 16.0,
  npu_isolation: 'ASCEND_RT_VISIBLE_DEVICES=""（纯 CPU 隔离）',
  media_worker_online: true,
  updated_at: new Date().toLocaleTimeString('zh-CN', { hour12: false }),
  npus: [
    { index: 2, name: 'Ascend 910B4-1', health: 'OK', power_w: 90, temp_c: 37, hbm_used_gb: 30.0, hbm_total_gb: 64, aicore_pct: 12, workload: 'Z-Image-Turbo' },
    { index: 3, name: 'Ascend 910B4-1', health: 'OK', power_w: 92, temp_c: 37, hbm_used_gb: 52.5, hbm_total_gb: 64, aicore_pct: 18, workload: 'Audio/Music/Lipsync' },
    { index: 4, name: 'Ascend 910B4-1', health: 'OK', power_w: 97, temp_c: 42, hbm_used_gb: 56.5, hbm_total_gb: 64, aicore_pct: 25, workload: 'Qwen3.8-27B' },
    { index: 5, name: 'Ascend 910B4-1', health: 'OK', power_w: 93, temp_c: 41, hbm_used_gb: 24.5, hbm_total_gb: 64, aicore_pct: 14, workload: 'Qwen-Image-Edit-2511' },
    { index: 6, name: 'Ascend 910B4-1', health: 'OK', power_w: 98, temp_c: 42, hbm_used_gb: 24.1, hbm_total_gb: 64, aicore_pct: 20, workload: 'MiniMax-H3 (0/2)' },
    { index: 7, name: 'Ascend 910B4-1', health: 'OK', power_w: 98, temp_c: 44, hbm_used_gb: 22.4, hbm_total_gb: 64, aicore_pct: 19, workload: 'MiniMax-H3 (1/2)' },
  ],
  srvor_models: [
    { id: 'gateway', name: 'SRVOR 全模态聚合网关', port: 29104, role: 'Gateway', online: true, latency_ms: 8 },
    { id: 'qwen38', name: 'Qwen3.8-27B 多模态主脑', port: 29101, role: 'LLM / VLM', online: true, latency_ms: 28 },
    { id: 'z_image', name: 'Z-Image-Turbo 极速文生图', port: 29103, role: 'T2I', online: true, latency_ms: 19 },
    { id: 'qwen_edit', name: 'Qwen-Image-Edit-2511 多图编辑', port: 29105, role: 'I2I / 2K', online: true, latency_ms: 24 },
    { id: 'minimax_h3', name: 'MiniMax-H3 全模态视频引擎', port: 29102, role: 'Ref2VA / T2VA', online: true, latency_ms: 31 },
    { id: 'music_yue2', name: 'YuE2-3B & SheetSage2 音乐引擎', port: 29109, role: 'Music / ABC', online: true, latency_ms: 26 },
    { id: 'voice_clone', name: 'SRVOR VoiceClone 声音克隆', port: 29110, role: 'TTS / Clone', online: true, latency_ms: 16 },
    { id: 'cosy_voice3', name: 'CosyVoice3 方言语音引擎', port: 29111, role: '19 Dialects', online: true, latency_ms: 21 },
    { id: 'subtitle_rmbg', name: 'SRVOR Subtitle / Depth / 白模', port: 29196, role: 'ONNX / ASR', online: true, latency_ms: 15 },
    { id: 'lipsync', name: 'MuseTalk / Ditto 口型同步', port: 29198, role: 'Lipsync', online: true, latency_ms: 22 },
    { id: 'avatar_engine', name: 'Wan2.2-S2V-14B 全身数字人', port: 29132, role: 'Full Avatar', online: true, latency_ms: 29 },
  ],
};

export const DEFAULT_WORKFLOWS: WorkflowItem[] = [
  { id: 'DIRECTOR_CINEMA_16', name: '全功能导演台 16 步全稠密均衡流', module: '视频生成', engine: 'MiniMax-H3', status: 'ready', max_duration_sec: 10, description: '支持 t2va / fl2va / ref2va 6 大模式，默认 16 步全稠密 res_multistep + 反液化保护（兼容 21 步极致保留）。', tags: ['多段连贯', '参考一致性'] },
  { id: 'SMART_CLIP_ORBIT', name: '流光环绕口播全自动流水线', module: '智能剪辑', engine: 'Whisper + Qwen3.8 + MediaWorker', status: 'ready', description: '自动词级 ASR + 高光切片 + RMBG 前景压字 + 剪映草稿 / OTIO 导出。', tags: ['RMBG 压字', '30fps 审片'] },
  { id: 'AVATAR_LONG_SEG', name: '长音频分段数字人口型驱动', module: '数字人', engine: 'MiniMax-H3 Ref2VA + Lipsync', status: 'ready', description: '自动按语意切分长音频并逐段接续人物动作，保留原始高保真音轨。', tags: ['长视频分段', '原声保留'] },
  { id: 'ECOMMERCE_SUITE', name: '电商一图生整套（11/15/25 张）', module: '图片生成', engine: 'Z-Image-Turbo + Qwen-Edit', status: 'ready', description: '8 大主流电商平台视觉规范，四分类打包流式 ZIP 与失败子图定向重试。', tags: ['8 平台规范', '流式 ZIP'] },
  { id: 'REPLICA_CUT_RESUME', name: '原视频单人替换与切点断点续跑', module: '视频复刻', engine: 'MediaWorker + RMBG + H3', status: 'ready', description: '自动镜头切点检测与人物蓝色遮罩复核，支持中断后按已完成分段续跑。', tags: ['切点复核', '断点续跑'] },
  { id: 'DRAMA_DECOMPOSE', name: '短剧导演级拆解与三视图圣经', module: '短剧工坊', engine: 'SRVOR Media Understand + Qwen3.8', status: 'ready', max_duration_sec: 30, description: '按 3–30s 分段输出核心冲突、黄金钩子、情绪曲线、角色三视图及逐镜分镜。', tags: ['131K 上下文', '自动归档'] },
];

export const DEFAULT_LORAS: LoraPluginItem[] = [
  { id: 'zit-detail-slider', display_name: 'Detail Slider（细节强度滑块）', engine: 'Z-Image-Turbo', category: '画质与细节调节', default_scale: 0.8, size_mb: 40.6, verified: true, description_zh: '正负权重连续调节画面微纹理、边缘锐度与商业材质细节。' },
  { id: 'zit-light-slider', display_name: 'Light Slider（光影明暗滑块）', engine: 'Z-Image-Turbo', category: '光影与氛围控制', default_scale: 1.0, size_mb: 1.67, verified: true, description_zh: '超轻量级调制块适配器，快速切换亮调棚拍与戏剧性暗调布光。' },
  { id: 'zit-photobox-angle', display_name: 'PhotoBOX 镜头视角控制', engine: 'Z-Image-Turbo', category: '机位与透视构图', default_scale: 0.9, size_mb: 36.2, verified: true, description_zh: '精准控制仰拍、俯拍、微距及广角商业棚拍机位透视。' },
  { id: 'qwen-edit-2k-upscale', display_name: 'Qwen 2K 关键帧超分增强', engine: 'Qwen-Image-Edit-2511', category: '超清画质增强', default_scale: 0.85, size_mb: 64.0, verified: true, description_zh: '针对视频关键帧与人像皮肤细节进行无伪影 2K 细节重建。' },
  { id: 'h3-bullet-time', display_name: 'MiniMax-H3 360° 子弹时间环绕', engine: 'MiniMax-H3', category: '商品 360° 环绕', default_scale: 1.0, size_mb: 128.4, verified: true, description_zh: '专为单图 360° 商品环绕短片优化的稳定运镜与光照一致性权重。' },
  { id: 'h3-turbo-8step', display_name: 'MiniMax-H3 Turbo 8 步加速', engine: 'MiniMax-H3', category: '推理加速', default_scale: 1.0, size_mb: 96.0, verified: true, description_zh: '兼顾运动连贯与 4 倍推理加速，适配快速样片预览与批量任务。' },
];

export const DEFAULT_SERVICES: ServiceComponentItem[] = [
  { name: 'OPC Go API Server', endpoint: '127.0.0.1:29130', status: 'online', mode: 'Pure CPU (ARM64)', note: '统一鉴权、SSE 事件总线、AES-256-GCM 与 21 模块编排' },
  { name: 'Python Media Worker', endpoint: '127.0.0.1:29131', status: 'online', mode: 'Pure CPU (PyAV/FFmpeg)', note: '分片探针、多机位 FFT 对齐、口播动效渲染、剪映/OTIO 导出' },
  { name: 'PostgreSQL 16 + Redis 7', endpoint: '127.0.0.1:5432 / 6379', status: 'online', mode: 'Multi-Workspace', note: '33+ 张业务表与全端会话版本控制（改密即踢出）' },
  { name: 'SRVOR Local Gateway', endpoint: '127.0.0.1:29104', status: 'online', mode: '6×Ascend 910B4-1 (NPU 2–7)', note: '全模态推理聚合网关（零容器干扰，只读探活）' },
];

export const DEFAULT_VERSION: VersionInfo = {
  version: 'v2.0.0',
  go_version: 'go1.22 (linux/arm64)',
  arch: 'linux/arm64',
  cpus: 192,
  changelog: [
    { version: 'v2.0.0', date: '2026-12-30', highlights: ['Wave C (M4+M5) 全本地算力全栈竣工：AI 助手工具调用 + Handoff、四维视频拆解（粘土白模/深度/运镜/声分镜）、<Picture i><Video 1> 复刻规范与资产血缘拓扑', '全量 6×Ascend 910B4-1 (NPU 2–7) 与 11 个 SRVOR 模型实时探活，19+ PEFT LoRA 合规/血缘统一纳管'] },
    { version: 'v1.9.2', date: '2026-12-30', highlights: ['Wave B (M2+M3)：19+6 套口播模板、电商 9 平台超长图、4,070 角色图库、全驱数字人与 94 音色目录上线'] },
    { version: 'v1.9.0', date: '2026-12-29', highlights: ['Wave A (M1)：H3 五模式引擎、AI 影视导演分镜、极速文生 17s、宫格去圆标与局部 Mask 羽化重绘'] },
  ],
};
