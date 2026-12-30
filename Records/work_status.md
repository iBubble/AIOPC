# 工作状态与环境微型存档（Micro-Checkpoint）

## 📅 2026-12-30 09:05 CST
- ✅ Done:
  - 同条件控制变量（`avatar_01_beauty_host.png` + `preset_02` + 24 字台词 + `glass-orbit-presenter`）完成三档引擎 5 秒口播对比实测与抽帧校验：`ditto_fullhead`（`47.27s` + `51.48s`, `768×1024@24fps`, 裸片 `MAD=1.466`）、`wan22_s2v`（`212.95s` + `40.13s`, `512×704@16fps`, `MAD=6.265`）、`h3_ref2va`（`260.37s` + `56.72s`, `720×1280@24fps`, `MAD=34.146`），全部 6 个带声 MP4 已存盘。
  - 更新 `output/e2e_showcase/manifest.json`（总计 **35 项 / 54 成品文件**）及 `frontend/src/pages/showcase/catalogMeta.ts`，并在公网 `/showcase` 首排置顶展示，零重启任何服务与 NPU 容器完成同步上线与 `main` 仓库推送。
- ⏳ To-Do:
  - 请主理人打开 `https://opc.liukun.com/showcase` 并排对比首排 3 个 5s 动态口播视频后，确认是否按“默认 `Ditto 6DoF` + 可选 `Wan2.2`/`H3`/静态图”方案落地「人物图配音」管线及优化竖屏叠加遮罩。

## 📅 2026-12-30 08:45 CST
- ✅ Done:
  - 修复 SPA `index.html` 与历史路由回退 `Cache-Control: no-cache, no-store, must-revalidate`（哈希分包 `/assets/*` 保留 `immutable`），并上线受鉴权「v2.0 成品验收展厅」（`/showcase` + `/api/v1/showcase/manifest` 与 `/files/*`），在侧栏全员入口与 `/history-projects` 提供一键直达。
  - 本地三端回归全部通过（`backend` 15/15 包 `-race`、`frontend` `tsc` + `vite build` 1992 modules、`media-worker` `pytest` 34/34），仅原子切换线上 `opc-server` 与 `frontend-dist`（`v2.0.1`），公网实测 `Cache-Control` 与 `32 项 / 48 文件`、`206 Range`、`?thumb=1` 全通并清理临时测试账号。
  - 整理 `.gitignore`（保留 `output/e2e_showcase/manifest.json` 并忽略大容量二进制与外部 `.pptx`）、更新 `CHANGELOG.md` `[2.0.1]` 并同步远端文档，完成全仓库 `git commit && git push`。
- ⏳ To-Do:
  - 请主理人打开 `https://opc.liukun.com/showcase`（或侧栏「v2.0 成品展厅」），登录账号后在线浏览/播放全部 32 项 M1–M5 真实成品并抽查各功能模块。

## 📅 2026-12-30 02:21 CST
- ✅ Done:
  - 完成 Wave C（M4 v1.9.3 + M5 v2.0.0）全量终验、兼容加固与 3 项热修上线：`backend` 15/15 包 `go test -race` PASS（ARM64 ELF 16M），`frontend` `tsc` 0 错 + `vite build` 1986 modules，本地及生产机 ARM64 全套 4 文件 `pytest` **34/34 PASS**（`35.70s`）。
  - 原子发布 `v2.0.0_20261230_013305` 上线并落库 `006_v2_clip_ranges_revisions.sql`（NPU 0-1 与 8 组存量 SRVOR 容器零重启）：公网 `/healthz` 与 `/api/v1/public/bootstrap` 实测 `v2.0.0`、`11/11` 模型及 `6` NPU 在线，17 个新增/升级路由鉴权拦截通过。
  - `verify-e2e-artifact` 完成 Wave C 12 项复验与全域成品封板（`manifest.json` 共 **32 项 / 48 成品文件**同步服务器 49 份），`docs/v2_进度看板.md` 更新至 **100%** 并正式结项。
- ⏳ To-Do:
  - 公网 `https://opc.liukun.com/healthz` 与 `/api/v1/public/bootstrap` 核验 `v2.0.0`、`11/11` 模型与 `6` 张 NPU 在线；Wave C 全部页面、新版分块及 17 个新/升级路由鉴权拦截（`401`）校验通过。
- ⏳ To-Do:
  - 请主理人在公网浏览器抽查 `/smart-clip`、`/ai-assistant`、`/video-analysis`、`/video-hd` 与 `/system-center` 等升级页面体验。
  - 待主理人全面验收 Wave A/B/C 后统一执行 `git commit && git push`。
