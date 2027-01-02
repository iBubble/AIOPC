# 工作状态与环境微型存档（Micro-Checkpoint）

## 📅 2027-01-02 16:05 CST
- ✅ Done:
  - 完成登录页手机验证码密码找回全栈闭环：[service.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/sms/service.go) 实现注册/找回双场景隔离与跨场景 IP 限流，[auth_sms.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_core/auth_sms.go) 与 [auth_password_reset.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_core/auth_password_reset.go) 新增 `POST /api/v1/auth/password/reset`（支持关闭注册时找回，改密递增 `session_version` 并吊销全端会话）；前端在 [AuthContext.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/contexts/AuthContext.tsx)、[SmsCaptchaModal.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/common/SmsCaptchaModal.tsx)、[useAuthForm.ts](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/common/useAuthForm.ts)、[ResetPasswordFields.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/common/ResetPasswordFields.tsx) 与 [AuthFormPanel.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/components/common/AuthFormPanel.tsx) 接入「忘记密码？」入口与双主题表单。
  - 通过后端 `go vet ./...`、`internal/sms` 4/4、`handlers_core` 26/26（`-race`）、ARM64 编译与前端 `typecheck && build`（2027 modules）；远端 6 表在途任务与重复非空手机号均为 `0` 后通过 [deploy_kungong.sh](file:///Users/gemini/Projects/Own/OPC/deploy/deploy_kungong.sh) 原子上线至 `/mnt/data/opc/frontend-releases/20270102_160403`（`opc-backend` PID `3610997`、`opc-media` PID `3607358`）。
  - 完成远端 bundle（`index-BkRFhP1J.js`）与公网 HTTPS 复验（`/login`、`/healthz`、`/api/v1/public/bootstrap`、`/api/v1/auth/sms/captcha?scene=reset_password` 均 200，错场景/错码拦截 400），更新 [API_SPEC.md](file:///Users/gemini/Projects/Own/OPC/docs/API_SPEC.md) 与 [CHANGELOG.md](file:///Users/gemini/Projects/Own/OPC/CHANGELOG.md) 并本地提交锁定（`v2.0.56`）。
- ⏳ To-Do:
  - 等待用户决定是否将 `v2.0.53`–`v2.0.56` 本地提交推送至 GitHub。
  - 若后续需要区分找回密码独立短信文案，可在远端 `.env` 中配置 `SMS_RESET_TEMPLATE_CODE`。

## 📅 2027-01-02 14:40 CST
- ✅ Done:
  - 联合完成两项侧边栏与权限调整：「AI影视导演分镜系统」更名为「导演分镜系统」并迁入「视觉视频工坊」下「视频高清处理」上方，「提示词库」迁入「资产与系统」下「素材库」下方（位于「素材库」与「历史项目」之间），同步更新 RBAC 排序与系统能力矩阵（[moduleCatalogA.ts](file:///Users/gemini/Projects/Own/OPC/frontend/src/routes/moduleCatalogA.ts)、[moduleCatalogB.ts](file:///Users/gemini/Projects/Own/OPC/frontend/src/routes/moduleCatalogB.ts)、[index.tsx](file:///Users/gemini/Projects/Own/OPC/frontend/src/pages/director-storyboard/index.tsx)、[rbac_front_menus.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/security/rbac_front_menus.go)、[rbac_test.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/security/rbac_test.go)、[system.go](file:///Users/gemini/Projects/Own/OPC/backend/internal/api/v1/handlers_core/system.go)）。
  - 回归门禁全绿通过（前端 `typecheck && build`、后端 `go vet ./...`、`internal/security` 11/11、`internal/db` 4/4、`internal/api/v1/handlers_core` 25/25 `-race`），6 表巡检在途任务均为 `0` 后通过 [deploy_kungong.sh](file:///Users/gemini/Projects/Own/OPC/deploy/deploy_kungong.sh) 原子上线至 `/mnt/data/opc/frontend-releases/20270102_143800`（`opc-backend` PID `2096485`、`opc-media` PID `2092615`）。
  - 完成远端 bundle 文案校验、PostgreSQL `permissions` 表与公网 HTTP 200 复验，并更新 [CHANGELOG.md](file:///Users/gemini/Projects/Own/OPC/CHANGELOG.md) 为 `v2.0.55` 同批本地提交锁定。
- ⏳ To-Do:
  - 等待用户决定是否将 `v2.0.53`–`v2.0.55` 本地提交推送至 GitHub，以及是否排期二期 SRVOR 推理层 Patch A 预研。

## 📅 2027-01-02 12:41 CST
- ✅ Done:
  - 完成 3 处低风险残留清零：口播模板/系统目录/侧车统一 `"流光环绕口播"` 并幂等清洗生产数据库、数字人页面清除 `"紫韵"` 文案、智能视频 `fl2va` 模式开放 `Turbo 8 步均衡`（透传与复用支持 `fl2v_turbo8`）。
  - 回归门禁全绿通过（Go 5 包 `-race` + ARM64 编译、`media-worker pytest` 45/45、前端 `typecheck && build`），5 表巡检 `ACTIVE_TOTAL=0` 后原子上线至 `20270102_123916`。
  - 复核远端 PostgreSQL `talking_templates` 清洗生效（0 残留）并通过公网 `admin` 浏览器会话完成 3 页 UI 与接口 JSON 复验，更新 [CHANGELOG.md](file:///Users/gemini/Projects/Own/OPC/CHANGELOG.md) 并本地提交锁定。
- ⏳ To-Do:
  - 等待用户决定是否将 `v2.0.53`–`v2.0.54` 推送 GitHub，以及是否排期二期 SRVOR 推理层 Patch A 预研。
