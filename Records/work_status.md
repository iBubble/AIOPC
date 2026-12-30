# 工作状态与环境微型存档（Micro-Checkpoint）

## 📅 2026-12-30 12:02 CST
- ✅ Done:
  - 定位并根治 `glass-orbit` 等口播模板处理动态人物视频时出现的高频闪烁、块状撕裂及第 1/53 帧突跳：`media_helpers.py` 补充 `contain_blur`/`contain_pad` 对齐舞台坐标；重构 `glass_orbit_sdf.py` `HeadFlowTracker` 为纯 Alpha 遮罩传播器并做 `0.75/0.25` 时序融合；`cards_subtitles.py` 改为仅用前景 Alpha 对文字层做 `(1 - fg_alpha)` 镂空，彻底禁止静态大头照 RGB 覆写。
  - 新增 `test_glass_orbit_portrait_to_landscape_no_flicker_or_crop_mismatch` 回归测试；`ruff` 与 `mypy` 0 错，本地（`12.57s`）与生产机（`50.35s`）全套 `pytest` **35/35 PASS**（仅热重启 `opc-media.service`）。
  - 重制三档「玻璃星轨」5s 对比成片：最大相邻帧差分别从 `26.62/28.20/32.19` 降至 **`2.558 / 4.100 / 3.329`**，抽帧复验丝滑无重影，已同步线上 `/showcase` 并推送仓库。
- ⏳ To-Do:
  - 请主理人打开 `https://opc.liukun.com/showcase`（强制刷新后播放首排 3 个重制视频）对比画质/口型/动作，拍板「人物图配音」默认引擎方案后落地改造。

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
