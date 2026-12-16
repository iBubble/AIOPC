# 工作状态与环境微型存档（Micro-Checkpoint）

## 📅 2026-12-17 01:18 CST
- ✅ Done:
  - 完成 #72 部署前收口：优化 `GlobalVoiceFab.tsx` 至 `right-4 bottom-24` 并支持贴边收起/展开（不遮挡底部发送/提交按钮），`AppShell.tsx` 增加底部留白 `pb-12`。
  - 重新执行前端 `npx tsc --noEmit && npm run build` 0 错误产出最新 `dist/`，完善 `.gitignore` 排除大体积原始文档与 QA 产物，更新 `CHANGELOG.md` 并完成上线前洁净 Git 提交。
- ⏳ To-Do:
  - 交付 `@coordinator` 启动 KUNGONG 与 FRP/Caddy 公网生产部署（`https://opc.liukun.com`）。
