# 工作状态与环境微型存档（Micro-Checkpoint）

## 📅 2026-12-18 16:18 CST
- ✅ Done:
  - 原子部署 `v1.5.0` 至 `https://opc.liukun.com`（`opc-backend`/`opc-media`/`opc-avatar` 均 `active`，`frontend-dist -> v1.5.0`，16 主播 4 全身/4 半身/8 特写与 16 动作模板就绪，清理 4 条冗余测试资产）；核查存量 27 条 `admin` 数字人成片磁盘与 HTTP 206 100% 可播放。
  - 以 `admin` 完成 Chrome Playwright 全链路实测（登录后 0 控制台/JS/4xx/5xx 报错，0 禁用词，6 张界面截图归档），提交并完成 3 条在线 `Wan2.2-S2V-14B` 全驱成片（`tsk_00e278ff-fd2` 189.18s / `tsk_75bcf102-c21` 117.43s / `tsk_3edf9d6d-26e` 122.41s）。
  - 完成 3 条线上成片 HTTP 206 校验、`verify_avatar_video.py` 量化检测（`1080x1484@16fps`, `av_diff<=0.0185s`）与 9 帧视觉审阅（步态、手势、眨眼及口型均达标），清理临时包并交付 `v150_acceptance_report.md`。
- ⏳ To-Do:
  - 3 条新生成片与 27 条存量成品均保留在 `admin` 队列中供主理人线上审阅验收。
  - 根据主理人线上实测反馈响应微调或开展下一阶段特性开发。

## 📅 2026-12-18 15:55 CST
- ✅ Done:
  - 修复 `Wan2.2-S2V-14B` `_CachedT5Proxy` 并通过阶段一 3+1 硬闸门（`demo_fullbody` 101.96s / `demo_halfbody` 101.02s / `demo_fullbody_pose` 145.44s / 动态换出 142.93s，峰值 `39.02GB` 零 OOM，`av_diff=0.0s`，15 帧视觉审阅及 3 MP4 归档 `output/qa_runs/wan22_s2v/`）。
  - 完成 `v1.5.0` Go 后端改造（默认 `wan22_s2v`、兼容 `echomimic_v3`、`framing` + `motion_template_id` -> `PoseVideo`、480p+超分、16 形象单测），`go vet` 与 11/11 包 `-race` PASS，编译 `/tmp/opc-server-v150`。
  - 完成 React 前端改造（双引擎文案、16 形象景别筛选角标、动作预设芯片、`MotionTemplatePicker`），`tsc`/`vite build` 通过且禁忌词/`EchoMimic` 零命中，更新 `CHANGELOG.md`。
- ⏳ To-Do:
  - 已在 `16:18 CST` 完成部署与全链路真机验收。

## 📅 2026-12-17 17:08 CST
- ✅ Done:
  - 完成全库前置逻辑压缩备份 `/mnt/data/opc/backups/opc_pre_admin_migrate_20261217_170706.sql.gz`（18,042,412 B）。
  - 单事务原子将全部 20 张任务与业务成品表归属迁至 `admin` 账号（`usr_admin_95090ff2` / `ws_admin_8b260b5e`），清理 5 条早期失活卡死任务并原样保留所有公共系统目录 `NULL` 行及物理文件路径。
  - 只读 SQL 核验全部 20 表非 `admin` 残余为 0、跨工作空间孤立资产为 0、抽检 `v1.4.1` 活体数字人与克隆女声物理文件存在非空、公网 `/healthz` HTTP 200（0.19s）。
- ⏳ To-Do:
  - 已完成 `v1.4.2` 热修与 `v1.5.0` 升级上线。
