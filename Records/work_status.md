# 工作状态与环境微型存档（Micro-Checkpoint）

## 📅 2027-01-02 04:05 CST
- ✅ Done:
  - 完成桌面端新版 `v1.1.65`（[video-prompt-agent-2027](file:///Users/gemini/Projects/Own/OPC_Research/docs/video-prompt-agent-2027)）vs 原版 `v1.1.63` vs 本系统 `v2.0.52` 算法/图片/视频/模板/套用生成链路源码级深度审计，并产出带去同质化命名规范与三波次落地规划的 Artifact [deep_benchmark_audit_and_plan.md](file:///Users/gemini/.gemini/antigravity/brain/73413aed-1b7b-4f21-9a11-ca3caef36b60/deep_benchmark_audit_and_plan.md)。
  - 完成本地工作区全量快照备份至 `/Users/gemini/Projects/Own/OPC_backups/backup_20270102_040154`（`OPC_workspace_v2.0.52_20270102_040154.tar.gz` 54M / 2,667 文件 + Git 差异 1.7M + `SHA256SUMS.txt` 校验 OK）。
  - 完成远端生产环境零停机快照备份至 `/mnt/data/opc/backups/snapshot_20270102_040158`（`opc_db_20270102_040158.sql.gz` 48M + `opc_runtime_20270102_040158.tar.gz` 32M + `.env.bak` + `SHA256SUMS.txt` 全校验 OK）。
- ⏳ To-Do:
  - 等待用户拍板确认是否优先执行 Wave 1（NPU 2 池合并/Data Race/电商50步修复/跨页state与模板断链止血）及 Wave 2/3 排期。

## 📅 2027-01-02 00:16 CST
- ✅ Done:
  - 全量上线 `v2.0.51`（角色资源库与生图/生视频弹窗接入「上半身单人 / 全身」构图系列筛选及后端 `pose_categories` 按系列联动过滤）：修改 [CharacterCatalogView.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/character-lib/CharacterCatalogView.tsx)、[CharacterFilterBar.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/character-lib/CharacterFilterBar.tsx)、[AtMentionGalleryPanel.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/common/AtMentionGalleryPanel.tsx)、[characters_gallery.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/characters_gallery.go) 与 [char_gallery_test.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/char_gallery_test.go)。
  - 核实生产无在途任务后执行 [deploy_kungong.sh](file:///Users/gemini/Projects/Own/OPC/deploy/deploy_kungong.sh) 全量上线，切换 `/mnt/data/opc/frontend-dist -> 20270102_001502`，`opc-backend.service` 重启至新 PID `3141868`、`opc-media.service` 重启至新 PID `3139124`（均为 `active`）。
  - 公网核验通过：`https://opc.liukun.com/healthz` 返回 `200 ok`，入口加载 `assets/index-BFn_xuUl.js` 与 `assets/index-CjGsiR_F.css`，`character-lib-DQqfGehR.js`、`AtMentionComposer-DTh5Zltg.js` 均返回 `HTTP/2 200`（`text/javascript`）并含 `pose_series` 与 `构图系列`。
- ⏳ To-Do:
  - 请用户强刷浏览器即可在角色资源库与图片/视频生成弹窗中联动筛选「上半身单人」姿势（另 55 组敏感半身可在后台资源治理开关按需放开）。

## 📅 2027-01-01 23:08 CST
- ✅ Done:
  - 根治 360度商品展示角度/翻滚/闪切/折返问题：新增 [product_360_prep.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/product_360_prep.go) 实现透明通道保留、RMBG-1.4 双底差分抠图与 78% 安全区紧致居中合成、自适应均匀边框降级及 `obsidian_luxury`（`#14161A`）等全展台底色对齐，移除 180° 背面图二次白框套娃。
  - 改造 [product_360_ops.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/product_360_ops.go)、[product_360.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/product_360.go)、[retry_handlers.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/retry_handlers.go)、[system_catalog.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_core/system_catalog.go) 与 [Product360Form.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/product-360/Product360Form.tsx)：彻底移除 `h3-bullet-time` LoRA 与 `bullet-time` 词，4/8/28 步统一 `fl2va`（4 步 `fl2v_turbo4`、8 步底层升级原生 16 步 `res_multistep` 消除 `fl2v_turbo8` 折返跳镜、28 步原生 `res_multistep`），锁定 Y 轴单向水平转盘 + 固定平视机位 Prompt 与强防折返 `NegativePrompt`。
  - 新增 [product_360_fix_test.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_visual/product_360_fix_test.go) 并更新 [CHANGELOG.md](file:///Users/gemini/Projects/Own/OPC/CHANGELOG.md)（`v2.0.49`）；通过 `go vet ./...`、`go test -race` 及 `npm run typecheck && npm run build`，完成同款黑底汽车图 4/8/28 全档位真机 NPU 抽帧闭环验证并执行 [deploy_kungong.sh](file:///Users/gemini/Projects/Own/OPC/deploy/deploy_kungong.sh) 上线（公网 HTTP 200）。
- ⏳ To-Do:
  - 请用户强刷浏览器后，在「05 · 360度商品展示」上传同款非方图/深色背景商品图复测 4/8/28 步环绕效果。
