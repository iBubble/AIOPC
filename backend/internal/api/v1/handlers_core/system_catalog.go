package handlers_core

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/ai-opc/opc-server/internal/srvor"
	"github.com/go-chi/chi/v5"
)

func handleSystemWorkflows(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		snap := probeSRVORNodes(ctx, d.Config.SRVOR)
		svcMap, _ := snap["services"].(map[string]any)
		isOnline := func(key string) bool {
			if m, ok := svcMap[key].(map[string]any); ok {
				b, _ := m["online"].(bool)
				return b
			}
			return false
		}

		workflows := []map[string]any{
			{"id": "wf_t2i_zimage", "category": "image", "name": "Z-Image-Turbo 极速中文文生图", "engine": "Z-Image-Turbo (:29103)", "steps": 9, "ready": isOnline("t2i_zimage"), "desc": "9步中文原生直出 + 6 个风格与光影 LoRA"},
			{"id": "wf_i2i_qwen", "category": "image", "name": "Qwen-Image-Edit 多图编辑与 2K 超分", "engine": "Qwen-Image-Edit-2511 (:29105)", "steps": 20, "ready": isOnline("i2i_qwen"), "desc": "支持 1~4 图参考换装、96 视角三视图与 2K 无损超分"},
			{"id": "wf_ecom_suite", "category": "image", "name": "电商一图生整套（11/15/25 张）", "engine": "Qwen-Image-Edit + Qwen3.8", "steps": 20, "ready": isOnline("i2i_qwen"), "desc": "8 平台视觉模板 + 四分类主图/详情/买家秀/长图自动编排"},
			{"id": "wf_video_h3_t2va", "category": "video", "name": "MiniMax-H3 文生音画同步视频", "engine": "MiniMax-H3 (:29102)", "steps": 25, "ready": isOnline("video_h3"), "desc": "双卡 NPU 6+7 原生音画同步生成，支持 4 套运镜 LoRA"},
			{"id": "wf_video_h3_fl2v_turbo", "category": "video", "name": "MiniMax-H3 首尾帧 4 步极速 Turbo", "engine": "MiniMax-H3 (:29102)", "steps": 4, "ready": isOnline("video_h3"), "desc": "挂载 FL2V 4-Step Turbo 加速器，秒级首尾帧过渡"},
			{"id": "wf_video_h3_ref2v_turbo", "category": "video", "name": "MiniMax-H3 多主体参考 8 步 Turbo", "engine": "MiniMax-H3 (:29102)", "steps": 8, "ready": isOnline("video_h3"), "desc": "多主体角色锁定 + 声音克隆参考，用于导演台与复刻"},
			{"id": "wf_orbit_360", "category": "video", "name": "360° 商品环绕展示", "engine": "Qwen-Edit Multi-Angles + H3 Bullet-Time", "steps": 8, "ready": isOnline("i2i_qwen") && isOnline("video_h3"), "desc": "单商品图自动补白生成多视角与 360° 环绕无声短片"},
			{"id": "wf_avatar_living", "category": "digital_human", "name": "Wan2.2-S2V-14B 全身动作与 Ditto 6DoF 数字人", "engine": "opc-avatar (:29132)", "steps": 6, "ready": isOnline("avatar_engine"), "desc": "单图+语音驱动全身/半身流畅动作、双手手势及可选骨架姿态迁移，av_diff=0.000s 精准口型"},
			{"id": "wf_avatar_long", "category": "digital_human", "name": "长音频分段口播数字人", "engine": "VoiceClone + opc-avatar (:29132)", "steps": 8, "ready": isOnline("avatar_engine") || isOnline("lipsync"), "desc": "原生跨窗无缝续接，自动切段采样并 100% 保留原始上传配音"},
			{"id": "wf_avatar_text", "category": "digital_human", "name": "文字口播数字人 & 19 种方言", "engine": "VoiceClone (:29110) + CosyVoice3 (:29111)", "steps": 1, "ready": isOnline("voiceclone"), "desc": "内置 13 音色与声音克隆，支持中英日韩多语种自动翻译"},
			{"id": "wf_music_yue2", "category": "audio", "name": "YuE2-3B 歌曲创作与 SheetSage2 扒谱", "engine": "YuE2-3B (:29109)", "steps": 1, "ready": isOnline("music_yue2"), "desc": "结构化分段歌词生成完整歌曲与和弦旋律 ABC 扒谱"},
			{"id": "wf_clip_motion", "category": "clip", "name": "玻璃星轨/口播笔记动效剪辑与剪映导出", "engine": "Media-Worker (:29131) + SRVOR-Subtitle (:29196)", "steps": 1, "ready": isOnline("subtitle"), "desc": "ASR 高光切片、前景压字 RMBG、49 套动效包与剪映/OTIO 导出"},
			{"id": "wf_ai_agent_tools", "category": "agent", "name": "Qwen3.8 Tool-Calling 编排与工作台 Handoff", "engine": "Qwen3.8-27B (:29101)", "steps": 4, "ready": isOnline("llm_qwen"), "desc": "多轮流式 SSE + 素材/角色/导演/任务只读检索 + 一键跳转预填动作卡片"},
			{"id": "wf_analysis_replica_v2", "category": "replica", "name": "四维视频分析与 Ref2VA 多参考动作复刻", "engine": "SRVOR-Subtitle (:29196) + MiniMax-H3 (:29102)", "steps": 8, "ready": isOnline("video_h3") && isOnline("subtitle"), "desc": "时序深度 + 粘土白模 + 运镜曲线 + 声音分镜拆解，Ref2VA <Picture i><Video 1> 规范迁移"},
		}
		common.OK(w, map[string]any{"version": "v2.0.0", "items": workflows, "total": len(workflows)})
	}
}

func handleSystemPlugins(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		catalog := loadLoRACatalog(r.Context(), d)
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		srvorSnap := probeSRVORNodes(ctx, d.Config.SRVOR)
		claims, _ := security.ClaimsFromContext(r.Context())
		wsID := ""
		if claims != nil {
			wsID = claims.WorkspaceID
		}

		mediaOnline := false
		if d.Media != nil {
			if _, err := d.Media.Healthz(ctx); err == nil {
				mediaOnline = true
			}
		}
		avatarEngineOnline := false
		if svcMap, ok := srvorSnap["services"].(map[string]any); ok {
			if ae, ok := svcMap["avatar_engine"].(map[string]any); ok {
				avatarEngineOnline, _ = ae["online"].(bool)
			}
		}
		components := []map[string]any{
			{"name": "PostgreSQL 16 关系数据库", "type": "database", "online": d.DB != nil && d.DB.Pool != nil, "readonly": true},
			{"name": "Redis 7 会话与 SSE 总线", "type": "cache_pubsub", "online": d.Redis != nil, "readonly": true},
			{"name": "Python Media-Worker 媒体侧车", "type": "media_worker", "endpoint": d.Config.MediaWorkerURL, "online": mediaOnline, "readonly": true},
			{"name": "Wan2.2-S2V-14B 全身数字人引擎", "type": "avatar_engine", "endpoint": d.Config.SRVOR.AvatarEngineURL, "online": avatarEngineOnline, "readonly": true},
			{"name": "本地全模态推理网关", "type": "srvor_gateway", "endpoint": d.Config.SRVOR.GatewayURL, "online": srvorSnap["online_count"].(int) > 0, "readonly": true},
		}

		testedH3 := buildTestedH3LoRAs()
		compSum, linSum := queryWorkspaceGovernanceSummary(ctx, d, wsID)
		common.OK(w, map[string]any{
			"version":              "v2.0.0",
			"schema_version":       catalog["schema_version"],
			"source_grounding":     catalog["source_grounding"],
			"summary":              catalog["summary"],
			"peft_loras":           catalog["peft_loras"],
			"tested_h3_loras":      testedH3,
			"total_lora_count":     19 + len(testedH3) - 4,
			"turbo_accelerators":   catalog["turbo_accelerators"],
			"open_source_models":   catalog["open_source_models"],
			"open_motion_datasets": catalog["open_motion_datasets"],
			"components":           components,
			"srvor_services":       srvorSnap["services"],
			"hardware_boundaries":  buildHardwareBoundaries(),
			"compliance_summary":   compSum,
			"lineage_summary":      linSum,
		})
	}
}

func loadLoRACatalog(ctx context.Context, d *common.Deps) map[string]any {
	candidates := []string{
		filepath.Join(d.Config.AssetsDir, "catalog", "lora_catalog.json"),
		filepath.Join("..", "assets", "catalog", "lora_catalog.json"),
		filepath.Join("assets", "catalog", "lora_catalog.json"),
		"/Users/gemini/Projects/Own/OPC/assets/catalog/lora_catalog.json",
		"/mnt/data/opc/assets/catalog/lora_catalog.json",
	}
	for _, p := range candidates {
		raw, err := os.ReadFile(filepath.Clean(p))
		if err != nil {
			continue
		}
		var parsed map[string]any
		if json.Unmarshal(raw, &parsed) == nil && len(parsed) > 0 {
			return parsed
		}
	}
	if d.DB != nil && d.DB.Pool != nil {
		var raw []byte
		if err := d.DB.Pool.QueryRow(ctx, `SELECT value FROM system_settings WHERE key='lora_catalog'`).Scan(&raw); err == nil {
			var parsed map[string]any
			if json.Unmarshal(raw, &parsed) == nil {
				return parsed
			}
		}
	}
	return map[string]any{
		"summary":              map[string]any{"peft_lora_count": 0},
		"peft_loras":           []any{},
		"turbo_accelerators":   []any{},
		"open_source_models":   []any{},
		"open_motion_datasets": []any{},
	}
}

func buildTestedH3LoRAs() []map[string]any {
	out := make([]map[string]any, 0, len(srvor.TestedH3PEFTLoRAs))
	for _, id := range srvor.TestedH3PEFTLoRAs {
		out = append(out, map[string]any{
			"id": id, "name": id, "engine": "MiniMax-H3",
			"local_path": srvor.DefaultH3LoRADir + "/" + id, "verified": true,
		})
	}
	return out
}

func queryWorkspaceGovernanceSummary(ctx context.Context, d *common.Deps, wsID string) (map[string]any, map[string]any) {
	comp := map[string]any{
		"mode":                    "Local-First · AES-256-GCM · 纯 CPU 隔离",
		"commercial_models_count": 10,
		"total_assets":            0,
		"audited_assets":          0,
		"nsfw_blocked":            0,
	}
	lin := map[string]any{"total_edges": 0, "edge_types": map[string]int{}}
	if d == nil || d.DB == nil || d.DB.Pool == nil || wsID == "" {
		return comp, lin
	}
	var totalA, auditedA int
	if d.DB.Pool.QueryRow(ctx, `SELECT COUNT(*), COUNT(*) FILTER (WHERE COALESCE(compliance_meta,'{}'::jsonb) <> '{}'::jsonb) FROM media_assets WHERE workspace_id=$1 AND deleted_at IS NULL`, wsID).Scan(&totalA, &auditedA) == nil {
		comp["total_assets"] = totalA
		comp["audited_assets"] = auditedA
	}
	var nsfwCnt int
	if d.DB.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM character_catalog WHERE (workspace_id=$1 OR workspace_id IS NULL) AND COALESCE(nsfw_flag, FALSE)=TRUE`, wsID).Scan(&nsfwCnt) == nil {
		comp["nsfw_blocked"] = nsfwCnt
	}
	if rows, err := d.DB.Pool.Query(ctx, `SELECT edge_type, COUNT(*) FROM asset_lineage_edges WHERE workspace_id=$1 GROUP BY edge_type`, wsID); err == nil {
		defer rows.Close()
		types := map[string]int{}
		totalE := 0
		for rows.Next() {
			var et string
			var cnt int
			if rows.Scan(&et, &cnt) == nil {
				types[et] = cnt
				totalE += cnt
			}
		}
		lin["total_edges"] = totalE
		lin["edge_types"] = types
	}
	return comp, lin
}

func handleSystemMatrix(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		claims, _ := security.ClaimsFromContext(r.Context())
		wsID := ""
		if claims != nil {
			wsID = claims.WorkspaceID
		}
		snap := collectTelemetrySnapshot(ctx, d)
		cat := loadLoRACatalog(ctx, d)
		testedH3 := buildTestedH3LoRAs()
		compSum, linSum := queryWorkspaceGovernanceSummary(ctx, d, wsID)
		common.OK(w, map[string]any{
			"version":                   "v2.0.0",
			"app_version":               d.Config.AppVersion,
			"local_first":               true,
			"capability_matrix":         buildV2CapabilityMatrix(),
			"hardware_boundaries":       buildHardwareBoundaryList(),
			"hardware_boundary_details": buildHardwareBoundaries(),
			"npu":                       snap["npu"],
			"srvor":                     snap["srvor"],
			"media_worker":              snap["media_worker"],
			"peft_loras":                cat["peft_loras"],
			"tested_h3_loras":           testedH3,
			"turbo_accelerators":        cat["turbo_accelerators"],
			"compliance_summary":        compSum,
			"lineage_summary":           linSum,
		})
	}
}

func handleAssetLineage(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, _ := security.ClaimsFromContext(r.Context())
		assetID := strings.TrimSpace(chi.URLParam(r, "id"))
		if assetID == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少资产 ID")
			return
		}
		edges := make([]map[string]any, 0)
		if d != nil && d.DB != nil && d.DB.Pool != nil {
			var exists bool
			_ = d.DB.Pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM media_assets WHERE id=$1 AND workspace_id=$2 AND deleted_at IS NULL)`, assetID, claims.WorkspaceID).Scan(&exists)
			if !exists {
				common.Error(w, http.StatusNotFound, common.CodeNotFound, "资产不存在或无权访问")
				return
			}
			if rows, err := d.DB.Pool.Query(r.Context(), `
				SELECT id, parent_asset_id, child_asset_id, edge_type, task_id, meta, created_at
				FROM asset_lineage_edges WHERE workspace_id=$1 AND (parent_asset_id=$2 OR child_asset_id=$2)
				ORDER BY created_at ASC LIMIT 200
			`, claims.WorkspaceID, assetID); err == nil {
				defer rows.Close()
				for rows.Next() {
					var id, pid, cid, et, tid string
					var metaRaw []byte
					var ca time.Time
					if rows.Scan(&id, &pid, &cid, &et, &tid, &metaRaw, &ca) == nil {
						var meta map[string]any
						_ = json.Unmarshal(metaRaw, &meta)
						edges = append(edges, map[string]any{"id": id, "parent_asset_id": pid, "child_asset_id": cid, "edge_type": et, "task_id": tid, "meta": meta, "created_at": ca})
					}
				}
			}
		}
		common.OK(w, map[string]any{"asset_id": assetID, "edges": edges, "total": len(edges)})
	}
}
