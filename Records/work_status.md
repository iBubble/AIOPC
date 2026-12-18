# 工作状态与环境微型存档（Micro-Checkpoint）

## 📅 2026-12-18 20:35 CST
- ✅ Done:
  - 定位并根治 `tsk_3f061952-4cd`（4K `SR正装.png` + 23s + `mt_fashion_turn_wm`）35 分钟超时根因：修复 `wan22_pose_helper.py` 与 `wan22_s2v_engine.py` 的 `ffmpeg` `stderr=PIPE` 64KB 双向死锁，补齐 4K 参考图 `<= 832px` 入口缩放、原子写入、SHA-256 内容哈希缓存（`0.29s` 命中）与 `1200` 帧循环上限。
  - 加固服务端 `opc-avatar.service` 与 `start_opc_avatar.sh` 启停逻辑（`SIGTERM -> 2s -> SIGKILL -9`），彻底清除僵尸 `uvicorn` 霸占的 `32.5 GiB` NPU 3 显存（恢复 `44 GiB+` 可用显存，4 路音频侧车零中断）。
  - 端到端重试 `tsk_3f061952-4cd` 成功完成（`ast_6396efb0-f8d`，引擎耗时 `524.28s`，峰值 `40.46GB`，`832x448@16fps`，`19.75s`，`av_diff=0.0s`，HTTP `206` 与 3 张抽帧核查通过），更新 `CHANGELOG.md`（`v1.5.1`）。
- ⏳ To-Do:
  - `tsk_3f061952-4cd` 成品已就绪留在 `admin` 队列，等待主理人线上确认或提出下一阶段需求。
  - 如需同步本次 `v1.5.1` 文档更新至 GitHub `origin/main`，按主理人指令再行推送。

## 📅 2026-12-18 16:18 CST
- ✅ Done:
  - 原子部署 `v1.5.0` 至 `https://opc.liukun.com`（`opc-backend`/`opc-media`/`opc-avatar` 均 `active`，`frontend-dist -> v1.5.0`，16 主播 4 全身/4 半身/8 特写与 16 动作模板就绪，清理 4 条冗余测试资产）；核查存量 27 条 `admin` 数字人成片磁盘与 HTTP 206 100% 可播放。
  - 以 `admin` 完成 Chrome Playwright 全链路实测（登录后 0 控制台/JS/4xx/5xx 报错，0 禁用词，6 张界面截图归档），提交并完成 3 条在线 `Wan2.2-S2V-14B` 全驱成片（`tsk_00e278ff-fd2` 189.18s / `tsk_75bcf102-c21` 117.43s / `tsk_3edf9d6d-26e` 122.41s）。
  - 完成 3 条线上成片 HTTP 206 校验、`verify_avatar_video.py` 量化检测（`1080x1484@16fps`, `av_diff<=0.0185s`）与 9 帧视觉审阅（步态、手势、眨眼及口型均达标），清理临时包并交付 `v150_acceptance_report.md`。
- ⏳ To-Do:
  - 已推送至 GitHub `origin/main`（`1bcc135`），随后于 `20:35 CST` 完成 `v1.5.1` 死锁热修。

## 📅 2026-12-18 15:55 CST
- ✅ Done:
  - 修复 `Wan2.2-S2V-14B` `_CachedT5Proxy` 并通过阶段一 3+1 硬闸门（`demo_fullbody` 101.96s / `demo_halfbody` 101.02s / `demo_fullbody_pose` 145.44s / 动态换出 142.93s，峰值 `39.02GB` 零 OOM，`av_diff=0.0s`，15 帧视觉审阅及 3 MP4 归档 `output/qa_runs/wan22_s2v/`）。
  - 完成 `v1.5.0` Go 后端改造（默认 `wan22_s2v`、兼容 `echomimic_v3`、`framing` + `motion_template_id` -> `PoseVideo`、480p+超分、16 形象单测），`go vet` 与 11/11 包 `-race` PASS，编译 `/tmp/opc-server-v150`。
  - 完成 React 前端改造（双引擎文案、16 形象景别筛选角标、动作预设芯片、`MotionTemplatePicker`），`tsc`/`vite build` 通过且禁忌词/`EchoMimic` 零命中，更新 `CHANGELOG.md`。
- ⏳ To-Do:
  - 已完成 `v1.5.0` 部署验收与 `v1.5.1` 热修。
