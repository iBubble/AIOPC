package handlers_core

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/go-chi/chi/v5"
)

func defaultLocalEndpoint(d *common.Deps, cardType string) string {
	switch cardType {
	case "super_agent", "director_m4", "kf_llm":
		return d.Config.SRVOR.LLMURL
	case "image_std", "image_async":
		return d.Config.SRVOR.T2IURL
	case "image_26":
		return d.Config.SRVOR.I2IURL
	case "video_api":
		return d.Config.SRVOR.VideoURL
	case "volc_tts_v3":
		return d.Config.SRVOR.VoiceCloneURL
	default:
		return d.Config.SRVOR.GatewayURL
	}
}

func resolveProviderTarget(ctx context.Context, d *common.Deps, workspaceID, cardType, overrideURL, overrideKey string) (baseURL, apiKey, mode string) {
	baseURL = strings.TrimRight(strings.TrimSpace(overrideURL), "/")
	apiKey = strings.TrimSpace(overrideKey)
	if d.DB != nil && d.DB.Pool != nil {
		var dbURL, encKey string
		if err := d.DB.Pool.QueryRow(ctx, `
			SELECT base_url, api_key_encrypted FROM provider_configs
			WHERE workspace_id=$1 AND card_type=$2
		`, workspaceID, cardType).Scan(&dbURL, &encKey); err == nil {
			if baseURL == "" {
				baseURL = strings.TrimRight(strings.TrimSpace(dbURL), "/")
			}
			if apiKey == "" && encKey != "" && d.Cipher != nil {
				if plain, decErr := d.Cipher.Decrypt(encKey); decErr == nil {
					apiKey = plain
				}
			}
		}
	}
	if baseURL == "" {
		return strings.TrimRight(defaultLocalEndpoint(d, cardType), "/"), "EMPTY", "srvor_local"
	}
	return baseURL, apiKey, "external"
}

func handleProviderTest(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cardType := strings.TrimSpace(chi.URLParam(r, "card_type"))
		if _, ok := findProviderMeta(cardType); !ok {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "不支持的 API 配置卡片类型: "+cardType)
			return
		}
		var req struct {
			BaseURL string `json:"base_url"`
			APIKey  string `json:"api_key"`
		}
		_ = common.DecodeJSON(r, &req)
		claims, _ := security.ClaimsFromContext(r.Context())
		targetBase, apiKey, mode := resolveProviderTarget(r.Context(), d, claims.WorkspaceID, cardType, req.BaseURL, req.APIKey)

		candidates := []string{targetBase + "/v1/models", targetBase + "/models", targetBase + "/healthz"}
		if strings.HasSuffix(targetBase, "/v1") {
			candidates = []string{targetBase + "/models", strings.TrimSuffix(targetBase, "/v1") + "/healthz"}
		}

		ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		defer cancel()
		cli := &http.Client{Timeout: 8 * time.Second}
		var lastStatus int
		var lastErr string
		start := time.Now()
		for _, ep := range candidates {
			httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, ep, nil)
			if err != nil {
				lastErr = err.Error()
				continue
			}
			if apiKey != "" {
				httpReq.Header.Set("Authorization", "Bearer "+apiKey)
			}
			resp, err := cli.Do(httpReq)
			if err != nil {
				lastErr = err.Error()
				continue
			}
			lastStatus = resp.StatusCode
			_ = resp.Body.Close()
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				latency := time.Since(start).Milliseconds()
				common.OK(w, map[string]any{
					"card_type": cardType, "online": true, "status_code": resp.StatusCode,
					"latency_ms": latency, "mode": mode, "target_url": ep, "message": "连接探活成功",
				})
				return
			}
			lastErr = fmt.Sprintf("上游返回 HTTP %d", resp.StatusCode)
		}
		common.OK(w, map[string]any{
			"card_type": cardType, "online": false, "status_code": lastStatus,
			"latency_ms": time.Since(start).Milliseconds(), "mode": mode,
			"target_url": targetBase, "message": "连接探活失败: " + lastErr,
		})
	}
}

func handleProviderModels(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cardType := strings.TrimSpace(chi.URLParam(r, "card_type"))
		if _, ok := findProviderMeta(cardType); !ok {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "不支持的 API 配置卡片类型: "+cardType)
			return
		}
		var req struct {
			BaseURL string `json:"base_url"`
			APIKey  string `json:"api_key"`
		}
		_ = common.DecodeJSON(r, &req)
		claims, _ := security.ClaimsFromContext(r.Context())
		targetBase, apiKey, mode := resolveProviderTarget(r.Context(), d, claims.WorkspaceID, cardType, req.BaseURL, req.APIKey)

		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		models, err := d.SRVOR.ExternalListModels(ctx, targetBase, apiKey)
		if err != nil {
			common.Error(w, http.StatusBadGateway, common.CodeUpstream, "拉取远端模型列表失败: "+err.Error())
			return
		}
		common.OK(w, map[string]any{
			"card_type": cardType, "mode": mode, "target_url": targetBase,
			"models": models, "total": len(models),
		})
	}
}

func handleLocalAPIReference(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		base := d.Config.PublicBaseURL
		endpoints := []map[string]any{
			{
				"module": "AI 智能助手", "name": "多模态流式对话 (SSE)", "method": "POST",
				"url": base + "/api/v1/chat/sessions/{id}/completions", "auth": "Bearer <JWT>",
				"curl": fmt.Sprintf(`curl -N -X POST "%s/api/v1/chat/sessions/{id}/completions" -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" -d '{"content":"帮我规划一条15秒产品宣传片脚本"}'`, base),
			},
			{
				"module": "智能图片", "name": "文生图 (Z-Image-Turbo / LoRA)", "method": "POST",
				"url": base + "/api/v1/images/generate", "auth": "Bearer <JWT>",
				"curl": fmt.Sprintf(`curl -X POST "%s/api/v1/images/generate" -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" -d '{"prompt":"商业棚拍无线降噪耳机主图","aspect_ratio":"1:1","count":1}'`, base),
			},
			{
				"module": "视频生成", "name": "音画同步视频 (MiniMax-H3)", "method": "POST",
				"url": base + "/api/v1/videos/generate", "auth": "Bearer <JWT>",
				"curl": fmt.Sprintf(`curl -X POST "%s/api/v1/videos/generate" -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" -d '{"prompt":"阳光洒进咖啡馆镜头缓慢推进","task":"t2va","duration":6}'`, base),
			},
			{
				"module": "导演分镜", "name": "结构化导演方案生成", "method": "POST",
				"url": base + "/api/v1/director/generate", "auth": "Bearer <JWT>",
				"curl": fmt.Sprintf(`curl -X POST "%s/api/v1/director/generate" -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" -d '{"topic":"国风茶饮新品上市","total_duration_sec":20}'`, base),
			},
			{
				"module": "语音实验室", "name": "中文 F1 语音转文字 (STT)", "method": "POST",
				"url": base + "/api/v1/audio/stt", "auth": "Bearer <JWT>",
				"curl": fmt.Sprintf(`curl -X POST "%s/api/v1/audio/stt" -H "Authorization: Bearer $TOKEN" -F "file=@speech.wav"`, base),
			},
			{
				"module": "素材库", "name": "10MB 分片上传初始化", "method": "POST",
				"url": base + "/api/v1/uploads/init", "auth": "Bearer <JWT>",
				"curl": fmt.Sprintf(`curl -X POST "%s/api/v1/uploads/init" -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" -d '{"filename":"demo.mp4","size":20971520,"mime_type":"video/mp4","category":"video"}'`, base),
			},
		}
		common.OK(w, map[string]any{
			"public_base": base,
			"auth_header": "Authorization: Bearer <JWT>",
			"sse_query":   "?token=<JWT>",
			"endpoints":   endpoints,
		})
	}
}
