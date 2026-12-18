# 工作状态与环境微型存档（Micro-Checkpoint）

## 📅 2026-12-19 00:45 CST
- ✅ Done:
  - 完成引擎层自动景别重取景升级：ViTPose `detect_image_framing` 自动识别输入景别，缩景执行 `_smart_crop_framing`（~1.5s），扩景调用 `Qwen-Image-Edit-2511`（20 步/`timeout=180s`）一步扩绘半身/全身并落盘 SHA-256 缓存（二次命中 `7.80ms`）。
  - 改造 Go 后端透传 `detected_framing`/`effective_framing`/`framing_action` 并默认 `full_body` 兜底（全包 `go test -race` 通过、ARM64 编译通过），前端数字人表单与向导默认预选 `全身（推荐）`（`tsc`/`vite build` 通过）并原子发布 `v1.6.0`。
  - 线上 `admin` 完成 3 组对比实测（`tsk_2a8e6823-c0f` 全身扩绘、`tsk_abd4fde4-2a0` 半身扩绘、`tsk_75c945ec-e83` 全身裁特写）：同图 `cross_MAD(A, B)` 由 `4.76` 升至 `66.92`（14 倍），`av_diff <= 0.0005s`、HTTP `206` 与 9 帧逐帧目检全通过，更新 `CHANGELOG.md`。
- ⏳ To-Do:
  - `v1.6.0` 三组景别对比成片已保留在 `admin` 队列，主理人可直接在工作台三栏视图预览对比效果。

## 📅 2026-12-18 21:05 CST
- ✅ Done:
  - 实施数字人全 6 模式 `v1.5.2` 方案 A 三栏布局改造（`index.tsx` 统一 `xl:col-span-4` + `xl:col-span-8`；`TaskQueuePanel.tsx` 新增 `layout="split"`，实现左预览台 `lg:col-span-6` + 右队列 `lg:col-span-6` 等高 `600px` 并排滚动；同步适配窄栏表单与 2 列形象/动作网格）。
  - `tsc --noEmit`、`vite build`（`1.77s`）及禁忌词扫描通过；零停机原子切换 `/mnt/data/opc/frontend-dist -> v1.5.2`（`opc-backend`/`opc-avatar` 零重启保留线上在跑任务），清理临时发布资产 `ast_734d7ef7-f35`。
  - 通过 Chrome Playwright 实测全 6 模式在 `1440×900`（`368px × 3` 等分、`top=285`/`height=600`）与 `1728×1000`（`464px × 3` 等分）下几何零错位、零横向溢出、0 控制台/4xx/5xx 报错，亮/暗双色及全驱截图全部复核。
- ⏳ To-Do:
  - 已完成 `v1.5.2` 前端热更新及代码提交，主理人可直接在工作台三栏视图中同屏切任务看片。
  - 若主理人需要同步最新 `v1.5.1`/`v1.5.2` 提交至 GitHub `origin/main`，按指令推送即可。

## 📅 2026-12-18 20:35 CST
- ✅ Done:
  - 定位并根治 `tsk_3f061952-4cd`（4K `SR正装.png` + 23s + `mt_fashion_turn_wm`）35 分钟超时根因：修复 `wan22_pose_helper.py` 与 `wan22_s2v_engine.py` 的 `ffmpeg` `stderr=PIPE` 64KB 双向死锁，补齐 4K 参考图 `<= 832px` 入口缩放、原子写入、SHA-256 内容哈希缓存（`0.29s` 命中）与 `1200` 帧循环上限。
  - 加固服务端 `opc-avatar.service` 与 `start_opc_avatar.sh` 启停逻辑（`SIGTERM -> 2s -> SIGKILL -9`），彻底清除僵尸 `uvicorn` 霸占的 `32.5 GiB` NPU 3 显存（恢复 `44 GiB+` 可用显存，4 路音频侧车零中断）。
  - 端到端重试 `tsk_3f061952-4cd` 成功完成（`ast_6396efb0-f8d`，引擎耗时 `524.28s`，峰值 `40.46GB`，`832x448@16fps`，`19.75s`，`av_diff=0.0s`，HTTP `206` 与 3 张抽帧核查通过），更新 `CHANGELOG.md`（`v1.5.1`）。
- ⏳ To-Do:
  - `tsk_3f061952-4cd` 成品已就绪留在 `admin` 队列，已完成 `v1.5.2` 三栏布局升级。
