# 工作状态与环境微型存档（Micro-Checkpoint）

## 📅 2026-12-30 23:53 CST
- ✅ Done:
  - 新增零外部依赖纯 Go 4 位去混淆 PNG 图形验证码引擎（[captcha_font.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/sms/captcha_font.go)、[captcha.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/sms/captcha.go)、[service.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/sms/service.go)）：Redis/内存降级存储、3 分钟有效期、单次验证无论对错即销毁、单 IP 每分钟 30 次获取限流。
  - 在 `/api/v1/auth/sms/captcha` 与 `/api/v1/auth/sms/send` 强制串联防人机验证（先核销 `captcha_id`/`captcha_code` 再查重发信），新增前端弹窗 [SmsCaptchaModal.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/common/SmsCaptchaModal.tsx) 并接入 [AuthContext.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/contexts/AuthContext.tsx)、[useAuthForm.ts](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/common/useAuthForm.ts)、[AuthFormPanel.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/common/AuthFormPanel.tsx)。
  - 完成 `go vet`/`go test -race`、ARM64 编译与前端 `tsc --noEmit && npm run build`（2010 modules），原子发布生产 `v2.0.15_20261230_235313`；实测公网 `/healthz` HTTP 200、首页加载 `assets/index-dnOHvgh5.js`、`/auth/sms/captcha` 返回 PNG Base64、无图形验证码 POST `/auth/sms/send` 返回 HTTP 400（`40001`）。
- ⏳ To-Do:
  - 请在 `https://opc.liukun.com/login` 注册页强制刷新后点击「获取验证码」，验收防人机弹窗交互与正常接收短信。

## 📅 2026-12-30 23:46 CST
- ✅ Done:
  - 移除前端「v2.0 成品展厅」侧边栏入口、命令面板条目、历史项目页跳转按钮、`/showcase` 路由与 `frontend/src/pages/showcase/` 页面目录，并更新后台角色权限界面为 21 个前台菜单 / 41 项权限（[Sidebar.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/layout/Sidebar.tsx)、[App.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/App.tsx)、[modules.ts](file:///Users/gemini/Projects/Own/OPC/frontend/src/routes/modules.ts)）。
  - 移除后端 `menu:showcase` RBAC 权限点、`/showcase/*` 只读接口与对应处理器文件，在 [seed_admin.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/db/seed_admin.go) 增加幂等 `DELETE FROM permissions WHERE code = 'menu:showcase'` 级联清理存量数据，保留 `output/e2e_showcase/` 磁盘目录不动。
  - 验证全仓残留引用仅余存量权限清理 SQL；前端 `npm run typecheck && npm run build`（2009 modules）与后端 `go vet ./... && go test -race -count=1 ./...`（全 14 含测试包 PASS）全部通过，并更新 [CHANGELOG.md](file:///Users/gemini/Projects/Own/OPC/CHANGELOG.md)。
- ⏳ To-Do:
  - 如需同步上线生产环境，可将最新前端 `dist` 与 ARM64 后端二进制发布至服务器（启动后将自动级联清理库内旧 `menu:showcase` 权限点）。

## 📅 2026-12-30 23:47 CST
- ✅ Done:
  - 排查 `136****2015` 未收到验证码问题：核实后端日志已成功受理并返回 `BizId=37409649`，蓝队云 `QuerySendDetails` 显示运营商于 `23:37:07` 返回 `SendStatus=2`、`ErrCode=GB:0007`（`云南力诺` 签名运营商侧无通道路由/未报备）。
  - 按主理人指令临时将默认短信签名与模板切回 `安宁尽览人力资源` / `7281`（[landui.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/sms/landui.go)、[sms_test.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/sms/sms_test.go)、[.env.example](file:///Users/gemini/Projects/Own/OPC/deploy/.env.example)）。
  - 完成 `go vet ./...`、`go test -race -count=1 ./internal/sms/... ./internal/api/v1/handlers_core/...` 全 PASS 与 ARM64 交叉编译；原子替换生产 `/mnt/data/opc/bin/opc-server` 并重启 `opc-backend.service`，`opc-backend` 与 `opc-media` 均 `active`，公网 `/healthz` 返回 HTTP 200。
- ⏳ To-Do:
  - 请在 `https://opc.liukun.com/login` 注册页再次测试 `136****2015` 接收验证码；待蓝队云侧完成 `云南力诺` 运营商三网报备后，再行切回使用。
