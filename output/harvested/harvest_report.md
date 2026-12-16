# AI-OPC 创业谷 · 全网创意资产与 LoRA 目录采集验收报告

> **采集工蜂**：`asset-harvester` | **交付日期**：`2026-12-17` | **校验状态**：全部 4 份核心 JSON 与 29 张 OpenPose 骨骼 SVG 均已通过 `python3 -m json.tool`、XML 合法性、跨文件 LoRA 路径关联及零占位符全量断言检验。

## 1. 交付产物与数量统计总览

| 交付资产文件 | 定位与覆盖维度 | 要求配额 | 实际交付量 | 文件体积 | 校验结果 |
| :--- | :--- | :---: | :---: | :---: | :---: |
| `assets/catalog/director_scripts.json` | 导演分镜脚本库（10大品类、5~60s 全时长、`t2va`/`fl2va`/`ref2va` 全模式） | ≥ 30 套 | **32 套（89 段）** | 137.6 KB | `PASS` |
| `assets/catalog/pose_structures.json` | 人体姿势结构库（5大视角、8大场景、完整骨骼/机位/双语提示词） | ≥ 40 种 | **44 种** | 57.9 KB | `PASS` |
| `output/harvested/poses_svg/*.svg` | OpenPose COCO-18 标准色彩可视化骨骼姿态示意 SVG（`512×640`） | ≥ 16 张 | **29 张** | ~2.7 KB/张 | `PASS`（XML+视觉抽检） |
| `assets/catalog/prompt_library.json` | 多模态大师提示词库（`t2i`/`i2i`/`video`/`digital_human`/`music`） | ≥ 80 条 | **88 条** | 212.3 KB | `PASS`（跨库 LoRA 对齐） |
| `assets/catalog/lora_catalog.json` | KUNGONG 实测 19 PEFT LoRA + 2 Turbo 权重 + 开源模型/动作数据集 | 精确 19 个 LoRA | **19 PEFT + 2 Turbo + 17 开源模型 + 6 数据集** | 40.6 KB | `PASS`（直连服务器核对） |
| `output/harvested/catalog_samples.md` | 精简可读抽样副本（含4大资产库精选抽样片段） | 1 份 | **1 份** | 6.5 KB | `PASS` |

---

## 2. 采集来源与权威性依据

1. **KUNGONG 服务器实测底座直读**：通过只读 SSH 直接核对 KUNGONG 节点真实文件 `/mnt/data/srvor/weights/loras/catalog.json` 及 `kungong_audit.md`、`srvor_api_contract.md`，确保全部 19 个 PEFT LoRA 的 `name`、`engine`、`local_path`、`default_scale`、`verified`、`size_mb`、`trigger_words` 与实测耗时标注 **100% 精确一致，零猜测**。
2. **AI-OPC 桌面端 `v1.1.63` 产品规格基准**：结合 `spec_analysis.md` 与 `seed_catalog.json`，完整还原并工业化补全企业品牌宣传片、泰式情感/喜剧反转、产品可见实证、数字人 6 模式防飘移表演基准及角色资源库 5 视角筛选维度。
3. **全网检索与社区最佳实践（`search_web` 实证）**：
   - **开源模型与动作数据集许可核验**：核对 DWPose (`Apache-2.0`)、SMPL-X (学术非商用)、HumanML3D (`MIT` 代码/非商数据)、AMASS (学术非商用)、Motion-X (`CC-BY-NC-SA-4.0`)、BABEL (非商科研)、SA-V (`CC-BY-4.0`)、AIST++ (`CC-BY-4.0`)、MuseTalk (`MIT`)、LivePortrait (`Apache-2.0`)、Wan2.1/2.2 (`Apache-2.0`)、SCAIL/SCAIL-2 (`Apache-2.0`)、YuE2 (`Apache-2.0`)、CosyVoice3 (`Apache-2.0`)、Seed-VC (`GPL-3.0`)、Video Depth Anything、DepthCrafter (`Apache-2.0`)、GVHMR、SAM2 (`Apache-2.0`)、RMBG-2.0 (`CC-BY-NC-4.0`)、Faster-Whisper (`MIT`) 的官方仓库与商用边界。
   - **多模态提示词工程规范**：引入 `MiniMax-H3` 电影运镜单主命令公式（`[Camera Move + Speed] + [Subject & Action] + [Setting] + [Lighting] + [Lens & Native Audio]`）、`Qwen-Image-Edit-2511` 四段式操作指令公式（`Operation + Target + Specification + Preservation`）、`Z-Image-Turbo` 9 步 / `guidance_scale=0.0` 中文原生参数、以及 `YuE2-3B` 五要素逗号曲风定调 + 双换行 `[Intro][Verse][Chorus][Bridge][Outro]`/`[Instrumental]` 歌词规范。
   - **OpenPose COCO-18 骨骼视觉规范**：严格遵循 18 关键点连接拓扑与 ControlNet 标准肢体色彩映射，融合 AI-OPC 暗夜深蓝 (`#070D16`~`#132234`) 与酸橙荧光绿 (`#D7FF45`) 视觉语言生成 29 张高清晰度矢量 SVG。

---

## 3. 分项覆盖分布明细

### 3.1 导演分镜脚本库（`assets/catalog/director_scripts.json`）
- **品类分布（10 大类）**：电商爆品 (5)、品牌宣传 (4)、口播IP (4)、悬疑短剧 (4)、美食探店 (3)、国风美学 (3)、科技发布 (3)、情感反转 (2)、喜剧反转 (2)、人物纪录片 (2)。
- **时长全档位覆盖**：`5s`(2)、`8s`(2)、`10s`(2)、`15s`(5)、`20s`(8)、`30s`(8)、`40s`(1)、`60s`(4)；全部 89 个分段严格满足单段时长 `≤ 10s` 且分段时长总和严格等于 `duration_s`，可直接一键送入本地 `MiniMax-H3` 导演台。
- **H3 任务模式覆盖**：`t2va` (10)、`fl2va` (11)、`ref2va` (11)。

### 3.2 人体姿势结构库与骨骼 SVG（`assets/catalog/pose_structures.json` + `output/harvested/poses_svg/`）
- **5 大视角覆盖**：`正面` (14)、`斜侧` (13)、`侧面` (8)、`俯视` (4)、`仰视` (5)。
- **8 大业务场景覆盖**：口播手势 (6)、产品手持 (6)、商务站姿 (6)、时尚街拍 (6)、坐姿访谈 (5)、国风身段 (5)、运动动态 (5)、电商模特展示 (5)。
- **SVG 可视化抽检**：29 张 SVG 全部通过 XML 解析，已使用 `qlmanage` 渲染抽样（`POSE-001.svg`、`POSE-033.svg`）并经人工目视复核骨骼解剖比例、配色清晰度与胶囊角标布局。

### 3.3 多模态大师提示词库（`assets/catalog/prompt_library.json`）
- **`t2i`（28 条，适配 `Z-Image-Turbo`）**：电商主图 (6)、电商详情场景 (4)、封面大字构图 (4)、人像摄影 (4)、国风美学 (4)、赛博未来 (3)、产品微距 (3)；全量内置 `num_inference_steps: 9, guidance_scale: 0.0` 与真实 LoRA 路径。
- **`i2i`（16 条，适配 `Qwen-Image-Edit-2511`）**：精准换装 (4)、智能换背景 (3)、多视角三视图 (3)、光照迁移 (2)、2K超分精修 (2)、3D材质与贴图 (2)。
- **`video`（22 条，适配 `MiniMax-H3`）**：运镜控制 (6)、电影质感 (5)、360°环绕展示 (4)、子弹时间特效 (4)、口播与人物表演 (3)。
- **`digital_human`（11 条，全覆盖数字人 6 模式）**：文字口播数字人 (2)、长音频数字人 (2)、视频人物口播·测试版 (2)、不露脸视频·配音解说 (2)、高清固定镜头·试用 (1)、全驱数字人·API (2)。
- **`music`（11 条，适配 `YuE2-3B`）**：含 6 套中/英文完整带结构标签歌曲模板与 5 套科技/口播/催泪/电商/悬疑纯音乐 `[Instrumental]` BGM 模板。

---

## 4. 前后端与系统集成使用指引

1. **后端种子导入（Go `internal/db`）**：启动时可直接反序列化 `assets/catalog/*.json` 入库或挂载只读缓存，分别服务模块 `07 AI影视导演分镜系统`、`12 角色资源库（姿态库/公开资源）`、`15 视频分析（开源模型与数据）`、`18 提示词库` 与 `03/04/08/09` 创作台一键填入。
2. **SRVOR 推理直传**：`lora_catalog.json` 中的 `local_path` 与 `prompt_library.json` 中已注入的 `recommended_lora.local_path` 均为 KUNGONG 容器内部挂载的绝对路径（`/mnt/data/srvor/weights/loras/...`），调用 `:29103` / `:29105` / `:29102` 时可直接拼装进请求体的 `lora` JSON 字段。
3. **合规商用提醒**：在前端「公开资源 / 开源模型与数据」页签中，务必展示 `commercial_allowed` 标识（例如 `SMPL-X`、`AMASS`、`Motion-X`、`RMBG-2.0` 为非商用/需授权许可；`DWPose`、`MuseTalk`、`LivePortrait`、`Wan2.1/2.2`、`SCAIL-2`、`YuE2`、`CosyVoice3`、`SAM2`、`Faster-Whisper`、`SA-V`、`AIST++` 支持开源协议下商业化使用）。
