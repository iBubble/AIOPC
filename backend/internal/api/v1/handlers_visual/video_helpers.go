package handlers_visual

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/srvor"
)

func runSingleVideoTask(
	ctx context.Context, d *common.Deps, wsID, userID, taskID string,
	h3Req srvor.H3VideoRequest, extProv *srvor.ExternalProvider, useGatewayAsync bool,
) (*savedAsset, map[string]any, error) {
	updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, 15, 1, 1, "正在调用视频模型渲染 MP4", "", "", nil)
	var mp4Bytes []byte
	diag := map[string]any{}
	if extProv != nil {
		b, meta, err := callExternalVideoAPI(ctx, d, extProv, h3Req)
		if err != nil {
			return nil, nil, err
		}
		mp4Bytes = b
		diag = meta
	} else if useGatewayAsync && d.Config != nil && d.Config.SRVOR.GatewayURL != "" {
		b, meta, err := callSRVORGatewayVideoTask(ctx, d, h3Req)
		if err != nil {
			return nil, nil, err
		}
		mp4Bytes = b
		diag = meta
	} else {
		res, err := d.SRVOR.GenerateH3VideoSync(ctx, h3Req)
		if err != nil {
			return nil, nil, err
		}
		mp4Bytes = res.MP4Bytes
		diag = map[string]any{
			"inference_time_s": res.InferenceTimeS,
			"peak_memory_mb":   res.PeakMemoryMB,
			"request_id":       res.RequestID,
		}
	}
	updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, 90, 1, 1, "正在保存 MP4 成片并注册素材库", "", "", nil)
	fname := fmt.Sprintf("video_%s.mp4", taskID[len(taskID)-6:])
	asset, err := saveAndRegisterAsset(ctx, d, wsID, userID, "video", "gen_video", fname, "video/mp4", taskID, h3Req.Task, mp4Bytes, map[string]any{
		"task_id": taskID, "mode": h3Req.Task, "duration": h3Req.Duration, "diagnostics": diag,
	})
	if err != nil {
		return nil, nil, err
	}
	updateTaskProgress(ctx, d, wsID, taskID, queue.StatusCompleted, 100, 1, 1, "视频生成完成", "", asset.ID, map[string]any{
		"asset": asset, "diagnostics": diag,
	})
	return asset, diag, nil
}

func callExternalVideoAPI(ctx context.Context, d *common.Deps, prov *srvor.ExternalProvider, req srvor.H3VideoRequest) ([]byte, map[string]any, error) {
	endpoint := prov.BaseURL
	if !strings.Contains(endpoint, "/videos") {
		if strings.HasSuffix(endpoint, "/v1") {
			endpoint += "/videos"
		} else {
			endpoint += "/v1/videos"
		}
	}
	modelID := prov.ModelID
	if modelID == "" {
		modelID = "MiniMax-H3"
	}
	created, err := d.SRVOR.ExternalJSONCall(ctx, http.MethodPost, endpoint, prov.APIKey, nil, map[string]any{
		"model": modelID, "prompt": req.Prompt, "duration": req.Duration, "aspect_ratio": req.AspectRatio,
	})
	if err != nil {
		return nil, nil, err
	}
	if u := firstNonEmptyStr(created, "video_url", "url", "output_url"); strings.HasPrefix(u, "http") {
		b, err := downloadRemoteBytes(ctx, u, 512*1024*1024)
		return b, map[string]any{"provider": prov.BaseURL}, err
	}
	remoteID := firstNonEmptyStr(created, "task_id", "id")
	if remoteID == "" {
		return nil, nil, errors.New("外部视频渠道未返回 task_id 或 video_url")
	}
	pollURL := strings.TrimRight(endpoint, "/") + "/" + remoteID
	for i := 0; i < 120; i++ {
		select {
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		case <-time.After(3 * time.Second):
		}
		res, err := d.SRVOR.ExternalJSONCall(ctx, http.MethodGet, pollURL, prov.APIKey, nil, nil)
		if err != nil {
			return nil, nil, err
		}
		st := strings.ToLower(firstNonEmptyStr(res, "status", "state"))
		if st == "failed" || st == "error" || st == "cancelled" {
			return nil, nil, fmt.Errorf("外部视频任务失败: %v", res["error"])
		}
		if u := firstNonEmptyStr(res, "video_url", "url", "output_url"); strings.HasPrefix(u, "http") {
			b, err := downloadRemoteBytes(ctx, u, 512*1024*1024)
			return b, map[string]any{"remote_task_id": remoteID}, err
		}
	}
	return nil, nil, errors.New("外部视频渠道轮询超时")
}

// callSRVORGatewayVideoTask 经 SRVOR 网关 :29104/api/videos/tasks 提交长耗时异步视频队列任务并轮询下载。
func callSRVORGatewayVideoTask(ctx context.Context, d *common.Deps, req srvor.H3VideoRequest) ([]byte, map[string]any, error) {
	gwBase := strings.TrimRight(d.Config.SRVOR.GatewayURL, "/")
	headers := map[string]string{}
	if d.Config.SRVOR.WebUIKey != "" {
		headers["X-Access-Key"] = d.Config.SRVOR.WebUIKey
	}
	payload := map[string]any{
		"prompt": req.Prompt, "task": req.Task, "duration": req.Duration,
		"aspect_ratio": req.AspectRatio, "short_edge": req.ShortEdge,
	}
	created, err := d.SRVOR.ExternalJSONCall(ctx, http.MethodPost, gwBase+"/api/videos/tasks", d.Config.SRVOR.WebUIKey, headers, payload)
	if err != nil {
		return nil, nil, err
	}
	remoteID := firstNonEmptyStr(created, "task_id", "id")
	if remoteID == "" {
		return nil, nil, errors.New("SRVOR 网关视频队列未返回 task_id")
	}
	pollURL := gwBase + "/api/tasks/" + remoteID
	for i := 0; i < 180; i++ {
		select {
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		case <-time.After(3 * time.Second):
		}
		res, err := d.SRVOR.ExternalJSONCall(ctx, http.MethodGet, pollURL, d.Config.SRVOR.WebUIKey, headers, nil)
		if err != nil {
			return nil, nil, err
		}
		st := strings.ToLower(firstNonEmptyStr(res, "status", "state"))
		if st == "failed" || st == "error" || st == "cancelled" {
			return nil, nil, fmt.Errorf("SRVOR 网关视频任务失败: %v", res["error"])
		}
		if u := firstNonEmptyStr(res, "video_url", "download_url", "url"); u != "" {
			if strings.HasPrefix(u, "/") {
				u = gwBase + u
			}
			b, dErr := downloadRemoteBytes(ctx, u, 512*1024*1024)
			return b, map[string]any{"gateway_task_id": remoteID}, dErr
		}
	}
	return nil, nil, errors.New("SRVOR 网关视频队列轮询超时")
}

func handleVideoAIWrite(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		var req struct {
			Idea              string   `json:"idea"`
			Strategy          string   `json:"strategy"`
			DurationSec       int      `json:"duration_sec"`
			AspectRatio       string   `json:"aspect_ratio"`
			ReferenceAssetIDs []string `json:"reference_asset_ids"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		if strings.TrimSpace(req.Idea) == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请填写镜头创意想法 idea")
			return
		}
		if req.DurationSec <= 0 || req.DurationSec > 10 {
			req.DurationSec = 6
		}
		userParts := []map[string]any{{
			"type": "text",
			"text": fmt.Sprintf("创意想法：%s\n创意策略：%s\n时长：%d秒，画幅：%s\n请输出严格 JSON：{prompt_zh, prompt_en, camera_movement, lighting, sound_design, negative_prompt}。",
				req.Idea, req.Strategy, req.DurationSec, req.AspectRatio),
		}}
		for i, aid := range req.ReferenceAssetIDs {
			if i >= 2 {
				break
			}
			if fp, _, err := loadAssetFilePart(r.Context(), d, claims.WorkspaceID, aid); err == nil && len(fp.Data) > 0 {
				userParts = append(userParts, map[string]any{
					"type":      "image_url",
					"image_url": map[string]string{"url": "data:image/png;base64," + base64.StdEncoding.EncodeToString(fp.Data)},
				})
			}
		}
		var userContent any = userParts[0]["text"]
		if len(userParts) > 1 {
			userContent = userParts
		}
		temp := 0.5
		resp, err := d.SRVOR.ChatCompletions(r.Context(), srvor.ChatRequest{
			Model: "qwen3.8-27b",
			Messages: []srvor.ChatMessage{
				{Role: "system", Content: "你是专业 MiniMax-H3 影视视频提示词导演，擅长将想法改写为可执行的高画质中英文单镜头提示词（含具体运镜、主体动作与环境音效）。只输出 JSON。"},
				{Role: "user", Content: userContent},
			},
			Temperature:     &temp,
			MaxTokens:       4096,
			DisableThinking: true,
		}, false)
		if err != nil {
			common.Error(w, http.StatusBadGateway, common.CodeUpstream, "AI 视频提示词写作失败: "+err.Error())
			return
		}
		content := extractChatReplyText(resp)
		var out map[string]any
		if err := json.Unmarshal([]byte(extractJSONObject(content)), &out); err != nil {
			fb := fallbackStr(strings.TrimSpace(thinkTagPattern.ReplaceAllString(content, "")), strings.TrimSpace(req.Idea))
			out = map[string]any{"prompt_zh": fb, "prompt_en": fb}
		}
		out["model"] = "qwen3.8-27b"
		common.OK(w, out)
	}
}

func handleVideoLongWrite(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := mustClaims(w, r); !ok {
			return
		}
		var req struct {
			Story            string `json:"story"`
			TotalDurationSec int    `json:"total_duration_sec"` // 可选总时长（10/20/30）
			SegmentCount     int    `json:"segment_count"`      // 1..3
			SegmentDurationS int    `json:"segment_duration"`   // 每段时长（<=10；兼容旧前端 20s 总长传参）
			AspectRatio      string `json:"aspect_ratio"`
			Style            string `json:"style"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		if strings.TrimSpace(req.Story) == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "故事梗概 story 不能为空")
			return
		}
		effectiveDur := 10
		effectiveSegs := req.SegmentCount
		localNote := ""
		if req.TotalDurationSec > 0 {
			if req.TotalDurationSec > 30 {
				req.TotalDurationSec = 30
			}
			effectiveSegs = max(1, (req.TotalDurationSec+9)/10)
			if req.TotalDurationSec%10 != 0 && effectiveSegs == 1 {
				effectiveDur = req.TotalDurationSec
			}
			if req.TotalDurationSec >= 20 {
				localNote = fmt.Sprintf("已按总时长 %ds 自动规划为 %d×%ds 连续衔接镜头（单段 <=10s 契合本地导演台）", req.TotalDurationSec, effectiveSegs, effectiveDur)
			}
		} else {
			if effectiveSegs <= 0 {
				effectiveSegs = 3
			}
			if effectiveSegs > 3 {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "长视频 AI 写作支持 1–3 段连续故事拆分")
				return
			}
			if req.SegmentDurationS == 20 {
				// 单段 20s 拆为 2×10s；若前端已按总长 20s 传 segment_count=2, segment_duration=20 则保持 2×10s=20s 绝不翻倍成 40s
				if effectiveSegs == 1 {
					effectiveSegs = 2
				}
				effectiveDur = 10
				localNote = "本地 MiniMax-H3 导演台单段限制 <=10s，已自动规划为 10s/段连续衔接镜头"
			} else if req.SegmentDurationS >= 4 && req.SegmentDurationS <= 10 {
				effectiveDur = req.SegmentDurationS
			}
		}
		temp := 0.45
		resp, err := d.SRVOR.ChatCompletions(r.Context(), srvor.ChatRequest{
			Model: "qwen3.8-27b",
			Messages: []srvor.ChatMessage{
				{Role: "system", Content: "你是影视连续分镜导演。请将故事拆分为连续衔接的多段视频脚本，仅输出 JSON：{title, continuity_notes, segments:[{index, duration_sec, start_state, end_state, camera_movement, sound_design, prompt_zh, prompt_en}]}。每段 duration_sec 严格 <=10。"},
				{Role: "user", Content: fmt.Sprintf("故事：%s\n风格：%s\n画幅：%s\n拆分为 %d 段，每段 %d 秒，确保每段尾帧状态与下一段首帧无缝衔接。", req.Story, req.Style, req.AspectRatio, effectiveSegs, effectiveDur)},
			},
			Temperature:     &temp,
			MaxTokens:       4096,
			DisableThinking: true,
		}, false)
		if err != nil {
			common.Error(w, http.StatusBadGateway, common.CodeUpstream, "长视频拆分写作失败: "+err.Error())
			return
		}
		content := extractChatReplyText(resp)
		var out map[string]any
		if err := json.Unmarshal([]byte(extractJSONObject(content)), &out); err != nil {
			out = map[string]any{"raw": fallbackStr(strings.TrimSpace(content), req.Story), "segments": []any{}}
		}
		out["requested_segments"] = req.SegmentCount
		out["effective_segments"] = effectiveSegs
		out["segment_duration_sec"] = effectiveDur
		out["local_director_note"] = localNote
		out["model"] = "qwen3.8-27b"
		common.OK(w, out)
	}
}
