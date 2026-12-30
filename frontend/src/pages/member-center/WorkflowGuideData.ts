export interface GuideStep {
  label: string;
  pageRef: number;
  to: string;
}

export interface CommercialWorkflowGuide {
  id: string;
  num: string;
  title: string;
  category: string;
  steps: GuideStep[];
}

/** 说明书 p.103「9 条按任务找操作」一站式商业引导流（步骤点击直达对应模块） */
export const COMMERCIAL_WORKFLOW_GUIDES: CommercialWorkflowGuide[] = [
  {
    id: '01',
    num: '01',
    title: '把一段参考声音用于数字人口播',
    category: '数字人 · 语音',
    steps: [
      { label: '建立共享音色', pageRef: 78, to: '/voice-lab' },
      { label: '填写口播文字', pageRef: 60, to: '/digital-human?tab=text-avatar' },
      { label: '检查动作与时长', pageRef: 61, to: '/digital-human?tab=text-avatar' },
      { label: '剪成模板成片', pageRef: 47, to: '/smart-clip?tab=talking-clip' },
    ],
  },
  {
    id: '02',
    num: '02',
    title: '用录音制作固定镜头课程',
    category: '数字人 · 课程',
    steps: [
      { label: '准备主图与音频', pageRef: 66, to: '/digital-human?tab=hd-fixed' },
      { label: '设置画幅和采样', pageRef: 67, to: '/digital-human?tab=hd-fixed' },
      { label: '导入剪辑工作台', pageRef: 43, to: '/smart-clip?tab=auto-clip' },
      { label: '设置成片规格', pageRef: 45, to: '/smart-clip?tab=finished' },
    ],
  },
  {
    id: '03',
    num: '03',
    title: '为云端讲师安排指定动作',
    category: '全驱数字人',
    steps: [
      { label: '配置生成渠道', pageRef: 68, to: '/digital-human?tab=full-drive' },
      { label: '选形象并配音', pageRef: 69, to: '/digital-human?tab=full-drive' },
      { label: '编排动作时间', pageRef: 73, to: '/digital-human?tab=full-drive' },
      { label: '查询任务并保存', pageRef: 74, to: '/digital-human?tab=full-drive' },
    ],
  },
  {
    id: '04',
    num: '04',
    title: '给商品准备一套上新素材',
    category: '电商制图 · 360°',
    steps: [
      { label: '选母图与平台', pageRef: 26, to: '/image-gen?tab=ecommerce' },
      { label: '核对详情文案', pageRef: 27, to: '/image-gen?tab=ecommerce' },
      { label: '生成并检查套图', pageRef: 28, to: '/image-gen?tab=ecommerce' },
      { label: '另做环绕视频', pageRef: 42, to: '/product-360' },
    ],
  },
  {
    id: '05',
    num: '05',
    title: '把脚本拍成多段宣传片',
    category: '导演分镜 · 视频',
    steps: [
      { label: '写导演分镜', pageRef: 55, to: '/director-storyboard' },
      { label: '准备角色参考', pageRef: 81, to: '/character-lib' },
      { label: '设置公共素材', pageRef: 36, to: '/video-gen?tab=director-console' },
      { label: '分组检查并提交', pageRef: 39, to: '/video-gen?tab=director-console' },
    ],
  },
  {
    id: '06',
    num: '06',
    title: '从原视频提取动作，再用于新角色',
    category: '分析 · 复刻',
    steps: [
      { label: '提取人体白模', pageRef: 88, to: '/video-analysis' },
      { label: '收藏动作', pageRef: 89, to: '/video-analysis' },
      { label: '选择人物图', pageRef: 91, to: '/video-replica' },
      { label: '取回并归档', pageRef: 83, to: '/asset-lib' },
    ],
  },
  {
    id: '07',
    num: '07',
    title: '把一场直播剪成多条短视频',
    category: '智能剪辑',
    steps: [
      { label: '导入回放', pageRef: 43, to: '/smart-clip?tab=auto-clip' },
      { label: '选择剪辑目标', pageRef: 44, to: '/smart-clip?tab=auto-clip' },
      { label: '复核切点', pageRef: 49, to: '/smart-clip?tab=tasks' },
      { label: '导出平台版本', pageRef: 52, to: '/smart-clip?tab=finished' },
    ],
  },
  {
    id: '08',
    num: '08',
    title: '为客服配置可控的自动回复',
    category: '微信智能客服',
    steps: [
      { label: '接入客服渠道', pageRef: 13, to: '/wechat-kf?tab=channel' },
      { label: '设定基础话术', pageRef: 16, to: '/wechat-kf?tab=rules' },
      { label: '进行联调', pageRef: 18, to: '/wechat-kf?tab=debug' },
      { label: '人工接管', pageRef: 19, to: '/wechat-kf?tab=conversations' },
    ],
  },
  {
    id: '09',
    num: '09',
    title: '制作短视频并检查发布状态',
    category: '短视频矩阵',
    steps: [
      { label: '选择模板与素材', pageRef: 20, to: '/wechat-kf?tab=short-ops&sub=templates' },
      { label: '制作字幕配音', pageRef: 21, to: '/wechat-kf?tab=short-ops&sub=studio' },
      { label: '确认账号', pageRef: 22, to: '/wechat-kf?tab=short-ops&sub=accounts' },
      { label: '授权后核对任务', pageRef: 23, to: '/wechat-kf?tab=short-ops&sub=tasks' },
    ],
  },
];
