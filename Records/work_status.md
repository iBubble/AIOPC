# 工作状态与环境微型存档（Micro-Checkpoint）

## 📅 2026-12-19 12:50 CST
- ✅ Done:
  - 完成 `v1.7.1` 解耦改造：从前后端与 `deploy/.env.example` 彻底移除对服务器主业务 `DeepSeek-R1-70B`（`:28564`）与 `NPU 0–1` 的探活、NPU 监控、模型下拉选项及本地调用，历史本地 `deepseek` 标识平滑回退本机 `Qwen3.8-27B`（`:29101`），用户外部云端渠道不受影响。
  - 全量静态扫描、`go vet ./...`、12 个包 `go test -count=1 -race ./...`、`npx tsc --noEmit`、`vite build`（1914 modules）及 Linux ARM64 交叉编译（15M）全部通过。
  - 原子发布 `v1.7.1` 并仅重启 `opc-backend.service`；实测 `https://opc.liukun.com/healthz` 与 `/api/v1/public/bootstrap` 返回 `version: "v1.7.1"`、`11/11` 本地模型在线与 `npu_count: 6`，`DeepSeek-R1-70B` 容器全程 `running`（`RestartCount=0`）。
- ⏳ To-Do:
  - 主理人可使用线上当前管理员账号登录 `https://opc.liukun.com/admin/overview` 确认后台显示 `6 × NPU` 与 `11/12` 本机非 70B 算力节点全在线。
  - 若需同步最新提交至 GitHub 远端仓库，按主理人指令执行 `git push` 即可。

## 📅 2026-12-19 11:45 CST
- ✅ Done:
  - 完成 `v1.7.0`（企业级后台管理中心）生产发布：ARM64 交叉编译 `opc-server`（15M）与前端 `vite build`（1914 modules）通过，已同步 `migrations`、`CHANGELOG.md` 并原子切换 `/mnt/data/opc/frontend-dist -> v1.7.0`、修复 `bin_t` 上下文并重启 `opc-backend`（`opc-media` / `opc-avatar` 与 8×NPU 零中断）。
  - 发布前全量备份 PostgreSQL（`opc_pre_v1.7.0_20261219_113917.sql.gz`，28M）及旧二进制（`opc-server.pre-v1.7.0`，20M）；自动执行迁移 `003_admin_rbac_points.sql` 并播种 4 角色、20 权限点、39 角色权限映射、7 用户角色绑定与 12 条定价规则（`points_billing.enabled=false`）。
  - 线上实测验收通过：`opc-backend` / `opc-media` / `opc-avatar` 全 `active`；`https://opc.liukun.com/healthz` 返回 `version: "v1.7.0"`；`/api/v1/public/bootstrap` 含 `11/12` 本地算力在线与默认收拢 `nav_switches`；Chrome Playwright（`1440×900`）访问首页侧栏精简为 18 项且 `/admin/overview` 未登录拦截正常、0 console/HTTP 错误与 0 横向溢出（注：线上 `admin` 初始密码此前已变更，未做改密）。
- ⏳ To-Do:
  - 主理人可使用线上当前管理员账号密码登录 `https://opc.liukun.com/admin/overview` 复核后台 9 大板块并按需启用积分计费或配置全局大模型渠道。
  - 若需同步最新提交至 GitHub 远端仓库，按主理人指令执行 `git push` 即可。

## 📅 2026-12-19 00:45 CST
- ✅ Done:
  - 完成引擎层自动景别重取景升级：ViTPose `detect_image_framing` 自动识别输入景别，缩景执行 `_smart_crop_framing`（~1.5s），扩景调用 `Qwen-Image-Edit-2511`（20 步/`timeout=180s`）一步扩绘半身/全身并落盘 SHA-256 缓存（二次命中 `7.80ms`）。
  - 改造 Go 后端透传 `detected_framing`/`effective_framing`/`framing_action` 并默认 `full_body` 兜底（全包 `go test -race` 通过、ARM64 编译通过），前端数字人表单与向导默认预选 `全身（推荐）`（`tsc`/`vite build` 通过）并原子发布 `v1.6.0`。
  - 线上 `admin` 完成 3 组对比实测（`tsk_2a8e6823-c0f` 全身扩绘、`tsk_abd4fde4-2a0` 半身扩绘、`tsk_75c945ec-e83` 全身裁特写）：同图 `cross_MAD(A, B)` 由 `4.76` 升至 `66.92`（14 倍），`av_diff <= 0.0005s`、HTTP `206` 与 9 帧逐帧目检全通过，更新 `CHANGELOG.md`。
- ⏳ To-Do:
  - `v1.6.0` 三组景别对比成片已保留在 `admin` 队列，主理人可直接在工作台三栏视图预览对比效果。
