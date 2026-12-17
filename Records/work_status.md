# 工作状态与环境微型存档（Micro-Checkpoint）

## 📅 2026-12-17 16:00 CST
- ✅ Done:
  - 汇聚 **`v1.4.0`** 里程碑发布包：全栈接入开源活体旗舰 `EchoMimicV3-Flash-Pro` + `Ditto 6DoF` 微服务（`:29132`，08 数字人模式 1/2/5/6 及前端默认切换 `echomimic_v3`，系统中心纳入活体引擎探活）并完成 `UBUG-019`/`UBUG-020` 全站 21 模块成品呈现 0 死角补齐（02 短视频历史队列、13 音频资产 Tab、12 白模任务队列、10 语音 & 09 扒谱持久化）。
  - 全仓门禁全绿（Go 11/11 `-race` PASS、ARM64 二进制 SHA256 `37f96cd1...`、前端 `tsc` 0 错误与最新 `dist/`、全仓 0 `KUNGONG` / 0 `创业谷`）。
  - 更新 `CHANGELOG.md`（`v1.4.0`）并按 LRU 规则仅保留最近 3 条状态存档。
- ⏳ To-Do:
  - 洁净提交 `v1.4.0`，按需追加 `/mnt/data/opc/.env` 的 `OPC_AVATAR_ENGINE_URL=http://127.0.0.1:29132`（不碰任何密钥与运行中 NPU/`opc-avatar` 服务）。
  - 原子替换 `/mnt/data/opc/bin/opc-server`（`chcon -t bin_t`）与 `/mnt/data/opc/frontend-releases/v1.4.0` 软链，平滑重启 `opc-backend.service`。
  - 核验 `opc-backend`/`opc-media`/`opc-avatar` 三服务 `active` 及本机+公网 `/healthz`、`/api/v1/public/bootstrap` 与新版静态包 SHA256，回报 `@coordinator [done]`。

## 📅 2026-12-17 12:29 CST
- ✅ Done:
  - 汇聚 **`v1.3.2`** 收官发布包：清零实弹验收最后 3 P0 + 2 P1 + 4 P2（19 短剧 base64 剥离防 126K 溢出、16 白模迁移 `flexString` 防 400、16 原视频双纯色差分精确蓝人遮罩、03 智能图片切多图编辑自动清不兼容 LoRA、02 视频号 ZIP 对齐、Toast 右下角避让、导演台防透字、分镜导出解包与签名直链 `HEAD` 支持）。
  - 全仓 Go 11/11 `-race` PASS（ARM64 二进制 SHA256 `6a5e4cc6...`）、前端 `tsc` 0 错误构建就绪、全仓 0 `KUNGONG` / 0 `创业谷`（未改动 `media-worker`）。
  - 更新 `CHANGELOG.md`（`v1.3.2`）并按 LRU 规则维护最近 3 条状态存档。
- ⏳ To-Do:
  - 原子替换 KUNGONG `/mnt/data/opc/bin/opc-server`（`chcon -t bin_t`）并切换 `/mnt/data/opc/frontend-dist` 至 `v1.3.2`，平滑重启 `opc-backend.service`。
  - 实测 `opc-backend` & `opc-media` 双 `active`、本机与公网 `/healthz` & `/api/v1/public/bootstrap` 200 OK 及新静态包 SHA256 一致。
  - 回报 `@coordinator [done]` 进入终极复验。

## 📅 2026-12-17 11:25 CST
- ✅ Done:
  - 汇聚 **`v1.3.1`** 增量发布包：09 音乐两阶段 ABC 声部静音化从底层根治纯音乐零人声（`UBUG-017`）、上传扩展名白名单与 `nosniff`/安全内联防同源 Stored XSS（`R2-NEW-01`）、11 高清 `confirm_upscale` 门禁与 `media-worker` `keep_fps` 透传（`R2-NEW-02`）及会员图表/动作库播放/03 创作坞与全局任务 0ms 同步精修。
  - 全仓 Go 11/11 `-race` PASS（ARM64 二进制 SHA256 `615f9429...`）、`media-worker` 13/13 pytest PASS、前端 `tsc` 0 错误构建就绪、全仓 0 `KUNGONG` / 0 `创业谷`。
  - 更新 `CHANGELOG.md`（`v1.3.1`）并按 LRU 规则维护最近 3 条状态存档。
- ⏳ To-Do:
  - 增量同步 `media-worker/src/` 并平滑重启 `opc-media.service`。
  - 原子替换 KUNGONG `opc-server`（`chcon -t bin_t`）与 `frontend-releases/v1.3.1` 软链，平滑重启 `opc-backend.service`。
  - 实测本机与公网 `/healthz`、`/api/v1/public/bootstrap`、新静态包 SHA256 与安全头，回报 `@coordinator [done]`。
