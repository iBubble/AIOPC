# AI-OPC 创业谷 · 创意资产库精简可读抽样副本

> 本文档自动从 `assets/catalog/*.json` 抽样生成，便于产品与质检人员快速审阅各资产库结构与内容质量。

## 1. 导演分镜脚本库抽样（共 32 套 / 89 段，抽样 3 套）
### `dir_001` AI-OPC 创业谷｜从一个问题到协同生态（品牌宣传 · 40s · 16:9 · `t2va`）
- **黄金 3 秒钩子**：视觉痛点冷开场：前3秒通过深夜单人创作者被多块混乱剪辑屏与脚本淹没的压迫感，瞬间直击独立创作者效率瓶颈。
- **首段景别/运镜**：`中近景转特写` / `缓慢前推 Dolly-in`
- **首段 H3 英文提示词**：`Slow continuous dolly-in from medium shot to close-up of a 28-year-old solo creator sitting at a cluttered night studio desk bathed in cool blue monitor glow, tired determined gaze, messy storyboards on desk, subtle film grain, anamorphic 35mm, ambient keyboard clicks and low cello drone.`

### `dir_005` 深夜便利店｜一碗热汤的善意回响（情感反转 · 60s · 9:16 · `ref2va`）
- **黄金 3 秒钩子**：泰式认知误导钩子：前3秒冷面店员在暴雨夜冷漠“抢走”外卖小哥手里最便宜的冷饭团，触发观众强烈愤怒与好奇。
- **首段景别/运镜**：`稳定中景` / `固定机位 Static`
- **首段 H3 英文提示词**：`Static medium vertical 9:16 cinematic realism shot inside a brightly lit 24-hour convenience store during a heavy midnight rainstorm; a drenched young delivery rider in a yellow raincoat watches bewildered as a stern middle-aged clerk abruptly takes back a cheap cold rice ball from the counter, cool fluorescent lighting, authentic rain sound outside, no background music.`

### `dir_025` 宋韵青瓷点茶｜一盏雪沫乳花的千年雅集（国风美学 · 30s · 9:16 · `t2va`）
- **黄金 3 秒钩子**：东方极简禅意钩子：前3秒翠绿细腻的石磨抹茶粉如翡翠轻烟落入黑釉建盏，竹制茶筅高速击拂激起如雪般绵密乳白茶沫。
- **首段景别/运镜**：`微距特写` / `极慢俯推 Slow Macro Push-in`
- **首段 H3 英文提示词**：`Slow macro push-in vertical 9:16 Song-dynasty tea aesthetics shot: fine emerald matcha powder rests in a dark Tenmoku ceramic bowl as a slender celadon ewer pours a crystal arc of hot water, delicate steam rising through dappled bamboo-shadow morning window light, serene guqin harmonic.`

## 2. 人体姿势结构库抽样（共 44 种 / 29 张 SVG，覆盖 5 视角抽样 5 种）
- **`POSE-001` 正面双手摊开观点讲解**（口播手势 · 正面 · 半身 · `50mm` · SVG: `output/harvested/poses_svg/POSE-001.svg`）
  - 骨骼要点：双手掌心向上呈45度轻柔外摊，五指自然舒张位于胸腹前黄金视觉区；脊柱挺直略向前倾5度传递亲和力，重心均匀落在双坐骨或双脚
- **`POSE-009` 斜侧45度展示瓶身质地特写**（产品手持 · 斜侧 · 特写 · `85mm` · SVG: `output/harvested/poses_svg/POSE-009.svg`）
  - 骨骼要点：手背舒展指节柔和，指尖干净整洁无僵硬用力感；颈肩线条呈斜线构图，强化高端TVC质感
- **`POSE-011` 侧面端杯品鉴生活好物**（产品手持 · 侧面 · 半身 · `85mm` · SVG: `output/harvested/poses_svg/POSE-011.svg`）
  - 骨骼要点：指腹自然包裹杯壁，避免遮挡杯身手绘纹饰；背部保持微弓松弛弧度，营造慢生活治愈故事感
- **`POSE-012` 俯视POV第一视角双手开箱拆盒**（产品手持 · 俯视 · 特写 · `35mm` · SVG: `output/harvested/poses_svg/POSE-012.svg`）
  - 骨骼要点：双手轻提礼盒上盖两端缓慢揭开，手指修长舒展不遮挡内衬商品；以桌面中心礼盒为视觉锚点，构图极度整洁几何对称
- **`POSE-018` 低角度仰拍演讲台领袖宣言站姿**（商务站姿 · 仰视 · 全身 · `28mm` · SVG: `output/harvested/poses_svg/POSE-018.svg`）
  - 骨骼要点：右手掌心略微内收呈引领姿态，手指舒展有力量感；双脚与肩同宽稳扎舞台，仰视透视显著拉长腿部与空间纵深

## 3. 多模态大师提示词库抽样（共 88 条，每模态抽 1 条）
- **`[t2i] t2i_001` 极简洞石台面护肤精华主视觉**（`Z-Image-Turbo`）：中文：`高端商业护肤品电商主图，一瓶哑光磨砂琥珀玻璃精华液端正矗立在温润米白洞石几何展台中央，底部点缀几颗晶莹透明水珠与一片鲜嫩绿叶，左侧柔光箱勾勒玻璃剔透边缘，干净高级浅米背景留足上方卖...`
- **`[i2i] i2i_001` 单图人物无痕更换高定商务西装**（`Qwen-Image-Edit-2511`）：中文：`将图1中人物身上的日常休闲服装精准更换为剪裁利落的深炭黑双排扣商务西装套装，内搭纯白挺括衬衫与简约丝绸领带，西装自然贴合肩颈与手臂姿态形成真实面料褶皱。严格保持人物的原始五官长相、...`
- **`[video] vid_001` 经典推进 Dolly-in（人物情绪聚焦揭示）**（`MiniMax-H3`）：中文：`从稳定中景以丝滑匀速缓慢前推（Slow Dolly-in）至紧致眼神特写，保持单一流畅运镜轨迹不摇晃；雨夜车窗内年轻主角注视窗外霓虹缓缓皱眉随即眼神转为笃定，自然雨滴滑落玻璃，细微...`
- **`[digital_human] dh_001` 文字口播 · 自然沉稳官方防飘移基准模板**（`MiniMax-H3 Ref2VA`）：中文：`以参考人物为唯一身份依据，保持面部、发型、服装、背景、光线及原始构图，全程单一固定镜头，不推拉变焦、不切镜，不改变人物尺度或裁掉头顶与手部。放松克制、自然眨眼，减少点头和手势。嘴唇...`
- **`[music] mus_001` 烟雨江南｜新中式国风治愈女声单曲**（`YuE2-3B`）：曲风：`Mandarin, neo-Chinese guofeng pop, airy clear female vocal, 84 BPM, guzheng, bamboo dizi flute, warm acoustic piano, soft strings, poetic, serene, nostalgic`

## 4. KUNGONG 19 个 PEFT LoRA 与开源数据集抽样
- **`zit-realism`**（`Z-Image-Turbo`, scale=`0.8`, verified=`True`）-> `/mnt/data/srvor/weights/loras/z-image/zit-realism`
- **`qwen2511-upscale-2k`**（`Qwen-Image-Edit-2511`, scale=`0.9`, verified=`True`）-> `/mnt/data/srvor/weights/loras/qwen-edit-2511/qwen2511-upscale-2k`
- **`h3-bullet-time`**（`MiniMax-H3`, scale=`0.9`, verified=`True`）-> `/mnt/data/srvor/weights/loras/minimax-h3/h3-bullet-time`
- **开源模型与数据集**：已收录 17 个主流开源模型 + 6 个动作/分割数据集许可档案。
