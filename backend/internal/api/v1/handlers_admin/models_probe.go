package handlers_admin

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/go-chi/chi/v5"
)

func resResolveProbeTarget(ctx context.Context, d *common.Deps, store resProviderStore, id string, r *http.Request) (baseURL, apiKey string, ok bool) {
	var req struct {
		BaseURL string `json:"base_url"`
		APIKey  string `json:"api_key"`
	}
	_ = common.DecodeJSON(r, &req)

	rec, err := store.GetProvider(ctx, id)
	if err != nil {
		return "", "", false
	}
	baseURL = strings.TrimRight(strings.TrimSpace(req.BaseURL), "/")
	if baseURL == "" {
		baseURL = strings.TrimRight(strings.TrimSpace(rec.BaseURL), "/")
	}
	if baseURL == "" {
		switch rec.CardType {
		case "avatar_main":
			baseURL = "https://a.apivip.vip"
		case "avatar_relay":
			baseURL = "https://api.cnsora2.com"
		default:
			baseURL = strings.TrimRight(common.DefaultLocalEndpoint(d, rec.CardType), "/")
		}
	}
	apiKey = strings.TrimSpace(req.APIKey)
	if apiKey == "" && rec.APIKeyEncrypted != "" && d != nil && d.Cipher != nil {
		if plain, decErr := d.Cipher.Decrypt(rec.APIKeyEncrypted); decErr == nil {
			apiKey = strings.TrimSpace(plain)
		}
	}
	return baseURL, apiKey, true
}

func resHandleTestModelProvider(d *common.Deps, store resProviderStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if store == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接，无法读取渠道配置")
			return
		}
		id := strings.TrimSpace(chi.URLParam(r, "id"))
		targetBase, apiKey, found := resResolveProbeTarget(r.Context(), d, store, id, r)
		if !found {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "模型渠道不存在")
			return
		}
		if targetBase == "" {
			common.OK(w, map[string]any{
				"id": id, "online": false, "status_code": 0,
				"latency_ms": 0, "target_url": "", "message": "未配置渠道 Base URL",
			})
			return
		}

		candidates := []string{targetBase + "/v1/models", targetBase + "/models", targetBase + "/healthz"}
		if strings.HasSuffix(targetBase, "/v1") {
			candidates = []string{targetBase + "/models", strings.TrimSuffix(targetBase, "/v1") + "/healthz"}
		}

		probeCtx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		defer cancel()
		cli := &http.Client{Timeout: 8 * time.Second}
		var lastStatus int
		var lastErr string
		start := time.Now()
		for _, ep := range candidates {
			httpReq, err := http.NewRequestWithContext(probeCtx, http.MethodGet, ep, nil)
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
				common.OK(w, map[string]any{
					"id": id, "online": true, "status_code": resp.StatusCode,
					"latency_ms": time.Since(start).Milliseconds(), "target_url": ep, "message": "渠道探活连通成功",
				})
				return
			}
			lastErr = fmt.Sprintf("上游返回 HTTP %d", resp.StatusCode)
		}
		common.OK(w, map[string]any{
			"id": id, "online": false, "status_code": lastStatus,
			"latency_ms": time.Since(start).Milliseconds(), "target_url": targetBase,
			"message": "渠道探活失败: " + lastErr,
		})
	}
}

func resHandleFetchProviderModels(d *common.Deps, store resProviderStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if store == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接，无法读取渠道配置")
			return
		}
		if d == nil || d.SRVOR == nil {
			common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "模型客户端未初始化")
			return
		}
		id := strings.TrimSpace(chi.URLParam(r, "id"))
		targetBase, apiKey, found := resResolveProbeTarget(r.Context(), d, store, id, r)
		if !found {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "模型渠道不存在")
			return
		}
		if targetBase == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "未配置渠道 Base URL，无法拉取远端模型列表")
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		models, err := d.SRVOR.ExternalListModels(ctx, targetBase, apiKey)
		if err != nil {
			common.Error(w, http.StatusBadGateway, common.CodeUpstream, "拉取远端模型列表失败: "+err.Error())
			return
		}
		if models == nil {
			models = []string{}
		}
		common.OK(w, map[string]any{"id": id, "models": models, "total": len(models)})
	}
}
