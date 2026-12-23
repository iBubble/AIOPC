# 工作状态与环境微型存档（Micro-Checkpoint）

## 📅 2026-12-24 00:26 CST
- ✅ Done:
  - 排查线上 583 条未删除 `media_assets` 物理文件与缩略图均 100% 完好，定位后台素材库大量报错根因：`/api/v1/assets/{id}/download` 强制限定 `workspace_id=$2` 导致管理员跨空间加载 `ZoL`/`lifeng`/`haidashu` 等 29 条非管理员素材返回 `404`，并一并修复 `resFormatVoiceItem` 误拼 `/output/assets/...`、音色/主播 `/media/s/` 过期及前端非媒体预览破图问题。
  - 新增 `RBACService.HasAllPermissions`、`common.CanViewCrossWorkspaceAssets` 与 `checkAssetWatermarkAccess`，打通管理员（`admin:access` + `admin:assets:view`）跨空间素材/音色试听预览并保持普通用户 `404` 租户隔离；优化 `MediaAuditTab`、`MediaPreviewModal`、`AvatarsSection`、`CharactersTab`、`VoiceAuditionButton` 及 `formatUtils` 的鉴权拼接与 `onError` 降级。
  - 后端 `go vet` + 13 个包 `go test -count=1 -race ./...` 与前端 `tsc`/`vite build` 全通过；原子部署 `v1.7.3` 仅重启 `opc-backend.service`，公网 `/healthz`、`/api/v1/public/bootstrap`（`11/11` 模型与 `npu_count: 6`）及线上 31/31 条跨空间/特殊素材缩略图与 `vp_55d03656-d67` 样音实测全 `HTTP 200`，创作者越权仍严格 `404`/`403`。
- ⏳ To-Do:
  - 已同步更新 `README.md` 至 `v1.7.3` 并整理提交 `v1.7.2`–`v1.7.3` 全部代码及文档变更，推送至 GitHub `origin/main`。
  - 请在浏览器强刷 `https://opc.liukun.com/admin/assets` 确认全站媒体素材卡片缩略图、预览弹窗与「共享音色与公共主播」页面恢复正常。

## 📅 2026-12-23 00:05 CST
- ✅ Done:
  - 定位多图参考任务 `tsk_f1571f06-13b` 500 报错根因：非 OPC 入参问题，系共享容器 `srvor-h3-video`（`:29102`）在 Cache-DiT 策略热切换时未清理类属性 `FakeDiffusionPipeline._is_cached`，导致重装跳过 `_context_manager` 创建并触发 `AssertionError`，外层执行器将其包装为 `Unexpected response type: AsyncDiffusionOutput`。
  - 备份原补丁至 `/mnt/data/srvor/backups/h3_cachedit_fix_20261222_232911/` 后，修复远端 `vllm-omni-h3-anti-liquify-v0.28.0.patch`（并在 `23:50:47` 重建后一并生效 `vllm-omni-h3-cachedit-reenable-v0.28.0.patch`），通过容器内 5 步热切换单测与 `git apply` 干跑验证；仅重建 `srvor-h3-video`（NPU 6+7，`23:55:51` 就绪）。
  - 真实 NPU 6+7 三轮 `ref2va` 热切换实测全通：`A_default_ref2va`（`179.13s`，`6827891` B）→ `B_high_ref2va`（`131.44s`，`6927916` B）→ `C_restore_default_ref2va`（`105.11s`，`6827891` B）全部 `HTTP 200` 且零错误；`https://opc.liukun.com/healthz` 与 `/api/v1/public/bootstrap` 核验 `11/11` 模型与 `npu_count: 6` 在线，其余容器及 `opc-backend`/`opc-media` 零中断。
- ⏳ To-Do:
  - 主理人可在「视频生成」任务队列中直接对 `tsk_f1571f06-13b` 点击「断点重试」重新生成目标视频。
  - 若需将 `Records/work_status.md` 更新提交至 Git 仓库，按主理人指令执行 `git commit` / `git push`。

## 📅 2026-12-20 23:05 CST
- ✅ Done:
  - 线上核实全部 220 张 `gen_image` 物理图片文件与 146 条已完成生图任务引用的 `media_assets` 均 100% 完好；实锤根因为 `result_payload.assets[]` 中存储的 24h `/media/s/` 临时直链过期返回 `403` 且读取净化未覆盖嵌套数组。
  - 抽取 `common.SanitizeResultPayload` 递归重写全部嵌套过期直链并接入 `tasks.go`/`product_360_ops.go`/`dh_full_drive_exec.go`，修改 `helpers_media.go`、`video_hd_confirm.go`、`product_360_ops.go` 与前端 `image-gen`/`video-hd`/`product-360`/`video-gen` 解析防御逻辑，全部改用 `/api/v1/assets/{id}/download?inline=1`。
  - 后端 `go vet` + 13 个包 `go test -count=1 -race` + ARM64 编译与前端 `tsc`/`vite build` 全通过；原子发布 `v1.7.2` 并仅重启 `opc-backend.service`，`https://opc.liukun.com/healthz` 与 `/api/v1/public/bootstrap` 核验正常（`11/11` 模型与 `npu_count: 6` 在线）。
- ⏳ To-Do:
  - 主理人刷新「图片生成」页面即可确认作品轨道 142 张历史图片恢复显示与缩略图极速加载。
  - 若需将最新代码提交并推送至远端 Git 仓库，按主理人指令执行 `git commit` / `git push`。
