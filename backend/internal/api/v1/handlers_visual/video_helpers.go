package handlers_visual

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/srvor"
)

func formatQueuedStageWithCounts(engine, reason string, pos, ahead int) string {
	if r := strings.TrimSpace(reason); r != "" {
		return r
	}
	eng := strings.TrimSpace(engine)
	if eng == "" {
		eng = "上游推理引擎"
	}
	if ahead > 0 {
		return fmt.Sprintf("%s排队中（前方 %d 个任务）", eng, ahead)
	}
	if pos > 0 {
		return fmt.Sprintf("%s排队中（第 %d 位）", eng, pos)
	}
	return eng + "排队等待中"
}

func extractMapQueueStage(m map[string]any, engineLabel string) string {
	readPos := func(k string) int {
		if m == nil {
			return 0
		}
		switch v := m[k].(type) {
		case float64:
			return int(v)
		case int:
			return v
		case int64:
			return int(v)
		}
		return 0
	}
	ahead := readPos("queue_ahead")
	pos := max(readPos("queue_position"), readPos("position"))
	return formatQueuedStageWithCounts(engineLabel, "", pos, ahead)
}

func formatVisualInferQueuedStage(ev srvor.InferQueueEvent) string {
	return formatQueuedStageWithCounts(ev.Engine, ev.Reason, ev.Position, ev.Ahead)
}

// attachVisualInferQueueHook 挂载本地/上游推理引擎排队状态回调：排队时切为 queued 暂停计时，获槽生成时切为 activeStatus。
func attachVisualInferQueueHook(ctx context.Context, d *common.Deps, wsID, taskID, activeStatus string, progress, segIdx, segTotal int, runningStage string) context.Context {
	if activeStatus == "" {
		activeStatus = queue.StatusRunning
	}
	return srvor.WithInferStatusHook(ctx, func(ev srvor.InferQueueEvent) {
		if ctx.Err() != nil {
			return
		}
		switch ev.Status {
		case "queued":
			updateTaskProgress(ctx, d, wsID, taskID, queue.StatusQueued, progress, segIdx, segTotal, formatVisualInferQueuedStage(ev), "", "", nil)
		case "running":
			st := strings.TrimSpace(runningStage)
			if st == "" {
				st = "正在生成中"
			}
			updateTaskProgress(ctx, d, wsID, taskID, activeStatus, progress, segIdx, segTotal, st, "", "", nil)
		}
	})
}

// attachH3QueueTimingHook 挂载上游 MiniMax-H3 队列状态回调：上游 queued 时暂停计时，进入 running/in_progress 时开始/恢复计时。
func attachH3QueueTimingHook(ctx context.Context, d *common.Deps, wsID, taskID string, progress, segIdx, segTotal int, runningStage string) context.Context {
	return attachH3QueueTimingHookWithStatus(ctx, d, wsID, taskID, queue.StatusRunning, progress, segIdx, segTotal, runningStage)
}

func attachH3QueueTimingHookWithStatus(ctx context.Context, d *common.Deps, wsID, taskID, activeStatus string, progress, segIdx, segTotal int, runningStage string) context.Context {
	if strings.TrimSpace(runningStage) == "" {
		runningStage = "正在调用视频模型渲染 MP4"
	}
	return attachVisualInferQueueHook(ctx, d, wsID, taskID, activeStatus, progress, segIdx, segTotal, runningStage)
}

func runSingleVideoTask(
	ctx context.Context, d *common.Deps, wsID, userID, taskID string,
	h3Req srvor.H3VideoRequest, extProv *srvor.ExternalProvider, useGatewayAsync bool,
) (*savedAsset, map[string]any, error) {
	return runSingleVideoTaskWithFitMode(ctx, d, wsID, userID, taskID, h3Req, extProv, useGatewayAsync, videoRefFitAuto)
}

func runSingleVideoTaskWithFitMode(
	ctx context.Context, d *common.Deps, wsID, userID, taskID string,
	h3Req srvor.H3VideoRequest, extProv *srvor.ExternalProvider, useGatewayAsync bool, fitMode string,
) (*savedAsset, map[string]any, error) {
	var adaptRecords []videoRefAdaptRecord
	if len(h3Req.InputImages) > 0 && h3Req.Task != "t2va" {
		adapted, recs := adaptVideoReferenceImages(
			ctx, d, h3Req.Task, fitMode, h3Req.AspectRatio, h3Req.Width, h3Req.Height, h3Req.ShortEdge,
			h3Req.InputImages, nil, func(msg string) {
				updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, 8, 1, 1, msg, "", "", nil)
			},
		)
		h3Req.InputImages = adapted
		adaptRecords = recs
	}
	var mp4Bytes []byte
	diag := map[string]any{}
	if extProv != nil {
		updateTaskProgress(ctx, d, wsID, taskID, queue.StatusQueued, 10, 1, 1, "正在提交外部视频生成请求", "", "", nil)
		b, meta, err := callExternalVideoAPI(ctx, d, wsID, taskID, extProv, h3Req)
		if err != nil {
			return nil, nil, err
		}
		mp4Bytes = b
		diag = meta
	} else if useGatewayAsync && d.Config != nil && d.Config.SRVOR.GatewayURL != "" {
		updateTaskProgress(ctx, d, wsID, taskID, queue.StatusQueued, 10, 1, 1, "正在提交 SRVOR 网关视频队列", "", "", nil)
		b, meta, err := callSRVORGatewayVideoTask(ctx, d, wsID, taskID, h3Req)
		if err != nil {
			return nil, nil, err
		}
		mp4Bytes = b
		diag = meta
	} else {
		updateTaskProgress(ctx, d, wsID, taskID, queue.StatusQueued, 10, 1, 1, "正在提交 MiniMax-H3 视频队列", "", "", nil)
		hookCtx := attachH3QueueTimingHook(ctx, d, wsID, taskID, 15, 1, 1, "正在调用视频模型渲染 MP4")
		res, err := d.SRVOR.GenerateH3VideoSync(hookCtx, h3Req)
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
	assetMeta := map[string]any{
		"task_id": taskID, "mode": h3Req.Task, "duration": h3Req.Duration, "diagnostics": diag,
	}
	if len(adaptRecords) > 0 {
		assetMeta["adapted_refs"] = adaptRecords
	}
	asset, err := saveAndRegisterAsset(ctx, d, wsID, userID, "video", "gen_video", fname, "video/mp4", taskID, h3Req.Task, mp4Bytes, assetMeta)
	if err != nil {
		return nil, nil, err
	}
	donePayload := map[string]any{
		"asset": asset, "diagnostics": diag,
	}
	if len(adaptRecords) > 0 {
		donePayload["adapted_refs"] = adaptRecords
	}
	updateTaskProgress(ctx, d, wsID, taskID, queue.StatusCompleted, 100, 1, 1, "视频生成完成", "", asset.ID, donePayload)
	return asset, diag, nil
}

func callExternalVideoAPI(ctx context.Context, d *common.Deps, wsID, taskID string, prov *srvor.ExternalProvider, req srvor.H3VideoRequest) ([]byte, map[string]any, error) {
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
		updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, 80, 1, 1, "外部视频渠道已完成，正在拉取成片", "", "", nil)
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
		if st == "queued" || st == "pending" || st == "waiting" || st == "submitted" {
			updateTaskProgress(ctx, d, wsID, taskID, queue.StatusQueued, 15, 1, 1, extractMapQueueStage(res, "外部视频渠道"), "", "", nil)
			continue
		}
		if st == "running" || st == "in_progress" || st == "processing" {
			updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, 45, 1, 1, "外部视频渠道渲染中", "", "", nil)
		}
		if u := firstNonEmptyStr(res, "video_url", "url", "output_url"); strings.HasPrefix(u, "http") {
			updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, 85, 1, 1, "外部视频渠道渲染完成，正在下载成片", "", "", nil)
			b, err := downloadRemoteBytes(ctx, u, 512*1024*1024)
			return b, map[string]any{"remote_task_id": remoteID}, err
		}
	}
	return nil, nil, errors.New("外部视频渠道轮询超时")
}

// callSRVORGatewayVideoTask 经 SRVOR 网关 :29104/api/videos/tasks 提交长耗时异步视频队列任务并轮询下载。
func callSRVORGatewayVideoTask(ctx context.Context, d *common.Deps, wsID, taskID string, req srvor.H3VideoRequest) ([]byte, map[string]any, error) {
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
		if st == "queued" || st == "pending" || st == "waiting" {
			updateTaskProgress(ctx, d, wsID, taskID, queue.StatusQueued, 15, 1, 1, extractMapQueueStage(res, "SRVOR 网关视频队列"), "", "", nil)
			continue
		}
		if st == "running" || st == "in_progress" || st == "processing" {
			updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, 45, 1, 1, "SRVOR 网关视频任务渲染中", "", "", nil)
		}
		if u := firstNonEmptyStr(res, "video_url", "download_url", "url"); u != "" {
			if strings.HasPrefix(u, "/") {
				u = gwBase + u
			}
			updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, 85, 1, 1, "SRVOR 网关视频任务完成，正在下载成片", "", "", nil)
			b, dErr := downloadRemoteBytes(ctx, u, 512*1024*1024)
			return b, map[string]any{"gateway_task_id": remoteID}, dErr
		}
	}
	return nil, nil, errors.New("SRVOR 网关视频队列轮询超时")
}

func inferAIWriteMode(explicitMode string, refCount int) string {
	if strings.TrimSpace(explicitMode) != "" {
		return NormalizeH3Mode(explicitMode)
	}
	switch {
	case refCount == 1:
		return H3ModeI2VA
	case refCount == 2:
		return H3ModeFL2VA
	case refCount >= 3:
		return H3ModeRef2VA
	default:
		return H3ModeT2VA
	}
}

func resolveProfileAndExtra(d *common.Deps, explicitProfileID, strategy string) (string, string) {
	pid := strings.TrimSpace(explicitProfileID)
	strat := strings.TrimSpace(strategy)
	if pid == "" && strat != "" {
		low := strings.ToLower(strat)
		if _, isAlias := h3AdProfileAlias[low]; isAlias {
			return strat, ""
		}
		for _, p := range loadH3AdProfilesCatalog(d) {
			if strings.EqualFold(p.ID, strat) || p.Title == strat {
				return p.ID, ""
			}
		}
	}
	return pid, strat
}

func handleH3PromptRewrite(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		var req struct {
			Requirement       string             `json:"requirement"`
			Prompt            string             `json:"prompt"`
			Mode              string             `json:"mode"`
			Duration          float64            `json:"duration"`
			DurationSec       float64            `json:"duration_sec"`
			AspectRatio       string             `json:"aspectRatio"`
			AspectRatioSnake  string             `json:"aspect_ratio"`
			CreativeProfileID string             `json:"creativeProfileId"`
			ProfileIDSnake    string             `json:"creative_profile_id"`
			EmotionArcID      string             `json:"emotion_arc_id"`
			CameraCraftID     string             `json:"camera_craft_id"`
			CraftIDs          []string           `json:"craft_ids"`
			ThreeAxis         map[string]int     `json:"three_axis"`
			References        []H3ReferenceInput `json:"references"`
			ReferenceAssetIDs []string           `json:"reference_asset_ids"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "提示词写作请求不是有效 JSON")
			return
		}
		requirement := fallbackStr(req.Requirement, req.Prompt)
		if requirement == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请输入需要润色的视频创作要求")
			return
		}
		if !common.PrecheckSyncPoints(w, r, d, claims, "video_ai_write", 1) {
			return
		}
		dur := req.Duration
		if dur <= 0 {
			dur = req.DurationSec
		}
		res, status, _, err := RewriteH3Prompt(r.Context(), d, claims.WorkspaceID, H3RewriteInput{
			Requirement:       requirement,
			Mode:              req.Mode,
			Duration:          dur,
			AspectRatio:       fallbackStr(req.AspectRatio, req.AspectRatioSnake),
			CreativeProfileID: fallbackStr(req.CreativeProfileID, req.ProfileIDSnake),
			EmotionArcID:      req.EmotionArcID,
			CameraCraftID:     req.CameraCraftID,
			CraftIDs:          req.CraftIDs,
			ThreeAxis:         req.ThreeAxis,
			References:        req.References,
			ReferenceAssetIDs: req.ReferenceAssetIDs,
		})
		if err != nil {
			if status == http.StatusUnprocessableEntity && res != nil {
				common.WriteJSON(w, status, common.Envelope{Code: common.CodeBadRequest, Data: res, Message: err.Error()})
				return
			}
			bizCode := common.CodeUpstream
			if status == http.StatusBadRequest {
				bizCode = common.CodeBadRequest
			}
			common.Error(w, status, bizCode, err.Error())
			return
		}
		_ = common.CommitSyncPoints(r.Context(), d, claims, "video_ai_write", truncateRunes(requirement, 40), 1)
		common.OK(w, res)
	}
}

func handleVideoAIWrite(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		var req struct {
			Idea              string             `json:"idea"`
			Requirement       string             `json:"requirement"`
			Prompt            string             `json:"prompt"`
			Strategy          string             `json:"strategy"`
			Mode              string             `json:"mode"`
			CreativeProfileID string             `json:"creative_profile_id"`
			CreativeProfCamel string             `json:"creativeProfileId"`
			EmotionArcID      string             `json:"emotion_arc_id"`
			CameraCraftID     string             `json:"camera_craft_id"`
			CraftIDs          []string           `json:"craft_ids"`
			ThreeAxis         map[string]int     `json:"three_axis"`
			DurationSec       float64            `json:"duration_sec"`
			Duration          float64            `json:"duration"`
			AspectRatio       string             `json:"aspect_ratio"`
			ReferenceAssetIDs []string           `json:"reference_asset_ids"`
			References        []H3ReferenceInput `json:"references"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		idea := fallbackStr(req.Idea, fallbackStr(req.Requirement, req.Prompt))
		if idea == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请填写镜头创意想法 idea")
			return
		}
		if !common.PrecheckSyncPoints(w, r, d, claims, "video_ai_write", 1) {
			return
		}
		dur := req.DurationSec
		if dur <= 0 {
			dur = req.Duration
		}
		if dur <= 0 {
			dur = 6
		}
		mode := inferAIWriteMode(req.Mode, len(req.References)+len(req.ReferenceAssetIDs))
		profileID, extraGuidance := resolveProfileAndExtra(d, fallbackStr(req.CreativeProfileID, req.CreativeProfCamel), req.Strategy)
		res, status, _, err := RewriteH3Prompt(r.Context(), d, claims.WorkspaceID, H3RewriteInput{
			Requirement:       idea,
			Mode:              mode,
			Duration:          dur,
			AspectRatio:       req.AspectRatio,
			CreativeProfileID: profileID,
			ExtraGuidance:     extraGuidance,
			EmotionArcID:      req.EmotionArcID,
			CameraCraftID:     req.CameraCraftID,
			CraftIDs:          req.CraftIDs,
			ThreeAxis:         req.ThreeAxis,
			References:        req.References,
			ReferenceAssetIDs: req.ReferenceAssetIDs,
		})
		if err != nil {
			bizCode := common.CodeUpstream
			if status == http.StatusBadRequest || status == http.StatusUnprocessableEntity {
				bizCode = common.CodeBadRequest
			}
			common.Error(w, status, bizCode, err.Error())
			return
		}
		out := map[string]any{}
		for _, k := range []string{"prompt_zh", "camera_movement", "lighting", "sound_design", "negative_prompt"} {
			if v, exists := res.RawMeta[k]; exists && v != nil {
				out[k] = v
			}
		}
		if _, exists := out["sound_design"]; !exists && res.StructuredH3.OverallSoundscape != "" {
			out["sound_design"] = res.StructuredH3.OverallSoundscape
		}
		out["prompt"] = res.Prompt
		out["prompt_en"] = res.Prompt
		out["model"] = res.Model
		out["engine"] = res.Engine
		out["mode"] = res.Mode
		out["mode_label"] = res.ModeLabel
		out["creative_profile_id"] = res.CreativeProfileID
		out["alignment_line"] = res.AlignmentLine
		out["structured_h3"] = res.StructuredH3
		out["validation_report"] = res.ValidationReport
		_ = common.CommitSyncPoints(r.Context(), d, claims, "video_ai_write", truncateRunes(idea, 40), 1)
		common.OK(w, out)
	}
}

func handleVideoLongWrite(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		var req struct {
			Story             string             `json:"story"`
			TotalDurationSec  int                `json:"total_duration_sec"` // 可选总时长（10/20/30）
			SegmentCount      int                `json:"segment_count"`      // 1..3
			SegmentDurationS  int                `json:"segment_duration"`   // 每段时长（<=10；兼容旧前端 20s 总长传参）
			AspectRatio       string             `json:"aspect_ratio"`
			Style             string             `json:"style"`
			Mode              string             `json:"mode"`
			H3Mode            string             `json:"h3_mode"`
			CreativeProfileID string             `json:"creative_profile_id"`
			CreativeProfCamel string             `json:"creativeProfileId"`
			EmotionArcID      string             `json:"emotion_arc_id"`
			CameraCraftID     string             `json:"camera_craft_id"`
			CraftIDs          []string           `json:"craft_ids"`
			ThreeAxis         map[string]int     `json:"three_axis"`
			ReferenceAssetIDs []string           `json:"reference_asset_ids"`
			References        []H3ReferenceInput `json:"references"`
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
				if effectiveSegs == 1 {
					effectiveSegs = 2
				}
				effectiveDur = 10
				localNote = "本地 MiniMax-H3 导演台单段限制 <=10s，已自动规划为 10s/段连续衔接镜头"
			} else if req.SegmentDurationS >= 4 && req.SegmentDurationS <= 10 {
				effectiveDur = req.SegmentDurationS
			}
		}
		images, labels, refErr := ResolveH3ReferenceImages(r.Context(), d, claims.WorkspaceID, req.References, req.ReferenceAssetIDs)
		if refErr != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, refErr.Error())
			return
		}
		rawMode := fallbackStr(req.Mode, req.H3Mode)
		mode := inferAIWriteMode(rawMode, len(images))
		if rawMode != "" {
			if err := ValidateH3ReferenceCount(mode, len(images)); err != nil {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
				return
			}
		}
		if !common.PrecheckSyncPoints(w, r, d, claims, "video_long_write", 1) {
			return
		}
		profileID, _ := resolveProfileAndExtra(d, fallbackStr(req.CreativeProfileID, req.CreativeProfCamel), req.Style)
		adInst := BuildAdProfileInstruction(d, profileID)
		sysPrompt := fmt.Sprintf("你是影视连续分镜导演。请将故事拆分为连续衔接的多段 MiniMax-H3 (%s) 视频脚本，仅输出 JSON：{title, continuity_notes, segments:[{index, duration_sec, start_state, end_state, camera_movement, sound_design, prompt_zh, prompt_en}]}。每段 duration_sec 严格 <=10，prompt_en 必须按官方 H3 语法（含 %s、[Shot 1] 无时间戳、后续 [Shot N] At MM:SS.mmm,、原语言对白 <d>[Language] ...</d>、overall_soundscape、non_diegetic_music）。", H3ModeLabel(mode), strings.Join(ExpectedH3Fields(mode), " -> "))
		if adInst != "" {
			sysPrompt += "\n" + adInst
		}
		if craftGuide := common.BuildPromptCraftGuidanceBlock(r.Context(), d, req.EmotionArcID, req.CameraCraftID, req.CraftIDs, req.ThreeAxis); craftGuide != "" {
			sysPrompt += "\nPerformance & Camera Craft Specification:\n" + craftGuide
		}
		labelText := "None"
		if len(labels) > 0 {
			labelText = strings.Join(labels, "\n")
		}
		userPrompt := fmt.Sprintf("故事：%s\n风格：%s\n画幅：%s\nH3模式：%s\n参考素材：\n%s\n拆分为 %d 段，每段 %d 秒，确保每段尾帧状态与下一段首帧无缝衔接。",
			req.Story, req.Style, req.AspectRatio, H3ModeLabel(mode), labelText, effectiveSegs, effectiveDur)
		out, err := RewriteH3LongSegments(r.Context(), d, claims.WorkspaceID, sysPrompt, userPrompt, mode, req.Story, effectiveDur, images)
		if err != nil {
			common.Error(w, http.StatusBadGateway, common.CodeUpstream, "长视频拆分写作失败: "+err.Error())
			return
		}
		out["requested_segments"] = req.SegmentCount
		out["effective_segments"] = effectiveSegs
		out["segment_duration_sec"] = effectiveDur
		out["local_director_note"] = localNote
		if p := ResolveH3AdProfile(d, profileID); p != nil {
			out["creative_profile_id"] = p.ID
		}
		_ = common.CommitSyncPoints(r.Context(), d, claims, "video_long_write", truncateRunes(req.Story, 40), 1)
		common.OK(w, out)
	}
}
