# 工作状态与环境微型存档（Micro-Checkpoint）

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

## 📅 2026-12-18 16:18 CST
- ✅ Done:
  - 原子部署 `v1.5.0` 至 `https://opc.liukun.com`（`opc-backend`/`opc-media`/`opc-avatar` 均 `active`，`frontend-dist -> v1.5.0`，16 主播 4 全身/4 半身/8 特写与 16 动作模板就绪，清理 4 条冗余测试资产）；核查存量 27 条 `admin` 数字人成片磁盘与 HTTP 206 100% 可播放。
  - 以 `admin` 完成 Chrome Playwright 全链路实测（登录后 0 控制台/JS/4xx/5xx 报错，0 禁用词，6 张界面截图归档），提交并完成 3 条在线 `Wan2.2-S2V-14B` 全驱成片（`tsk_00e278ff-fd2` 189.18s / `tsk_75bcf102-c21` 117.43s / `tsk_3edf9d6d-26e` 122.41s）。
  - 完成 3 条线上成片 HTTP 206 校验、`verify_avatar_video.py` 量化检测（`1080x1484@16fps`, `av_diff<=0.0185s`）与 9 帧视觉审阅（步态、手势、眨眼及口型均达标），清理临时包并交付 `v150_acceptance_report.md`。
- ⏳ To-Do:
  - 已推送至 GitHub `origin/main`（`1bcc135`），随后完成 `v1.5.1` 死锁热修与 `v1.5.2` UI 布局升级。
