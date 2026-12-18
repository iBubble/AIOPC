# 工作状态与环境微型存档（Micro-Checkpoint）

## 📅 2026-12-18 15:55 CST
- ✅ Done:
  - 修复 `Wan2.2-S2V-14B` `_CachedT5Proxy` 并通过阶段一 3+1 硬闸门（`demo_fullbody` 101.96s / `demo_halfbody` 101.02s / `demo_fullbody_pose` 145.44s / 动态换出 142.93s，峰值 `39.02GB` 零 OOM，`av_diff=0.0s`，15 帧视觉审阅及 3 MP4 归档 `output/qa_runs/wan22_s2v/`）。
  - 完成 `v1.5.0` Go 后端改造（默认 `wan22_s2v`、兼容 `echomimic_v3`、`framing` + `motion_template_id` -> `PoseVideo`、480p+超分、16 形象单测），`go vet` 与 11/11 包 `-race` PASS，编译 `/tmp/opc-server-v150`。
  - 完成 React 前端改造（双引擎文案、16 形象景别筛选角标、动作预设芯片、`MotionTemplatePicker`），`tsc`/`vite build` 通过且禁忌词/`EchoMimic` 零命中，更新 `CHANGELOG.md`。
- ⏳ To-Do:
  - 核查线上 `/mnt/data/opc` 目录与前端软链路径，提交本地变更并打包原子部署 `v1.5.0`。
  - 使用管理员账号真浏览器 Playwright 实测既有 27 条播放与 3 条新生成片全链路，交付 `v150_acceptance_report.md`。

## 📅 2026-12-17 17:08 CST
- ✅ Done:
  - 完成全库前置逻辑压缩备份 `/mnt/data/opc/backups/opc_pre_admin_migrate_20261217_170706.sql.gz`（18,042,412 B）。
  - 单事务原子将全部 20 张任务与业务成品表归属迁至 `admin` 账号（`usr_admin_95090ff2` / `ws_admin_8b260b5e`），清理 5 条早期失活卡死任务并原样保留所有公共系统目录 `NULL` 行及物理文件路径。
  - 只读 SQL 核验全部 20 表非 `admin` 残余为 0、跨工作空间孤立资产为 0、抽检 `v1.4.1` 活体数字人与克隆女声物理文件存在非空、公网 `/healthz` HTTP 200（0.19s）。
- ⏳ To-Do:
  - 已完成 `v1.4.2` 热修与 `v1.5.0` 升级开发，进入线上全链路复验。

## 📅 2026-12-17 16:11 CST
- ✅ Done:
  - 汇聚 **`v1.4.1`** 后端外科手术热修（`UBUG-021`）：`voices_handlers.go` 克隆音色签发 24h 免鉴权 `/media/s/` 签名直链秒播（彻底消除 `<audio>` 401 与 12s TTS 慢回退）并补齐 `pitch_label`/`f0_median_hz` 声纹音域展示；新增专项单测覆盖无 Auth HTTP 200 与 Range 206。
  - 全仓 Go 11/11 `-race` PASS、ARM64 静态二进制 SHA256 `d3e11edf...` 就绪、0 `KUNGONG` / 0 `创业谷`（前端维持 `v1.4.0` 不变）。
  - 更新 `CHANGELOG.md`（`v1.4.1`）并按 LRU 规则仅保留最近 3 条状态存档。
- ⏳ To-Do:
  - 已合并上线并被 `v1.4.2` / `v1.5.0` 替代。

