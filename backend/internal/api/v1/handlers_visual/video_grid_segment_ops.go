package handlers_visual

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/srvor"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// gridProcessInstanceID 用于在单段重生成或重拼持久化锁中识别当前服务进程，重启后自动识别旧进程僵尸锁并解锁。
var gridProcessInstanceID = "inst_" + uuid.NewString()[:12]

var gridTaskMutationMu struct {
	sync.Mutex
	locks map[string]*sync.Mutex
}

func getGridTaskMutationLock(taskID string) *sync.Mutex {
	gridTaskMutationMu.Lock()
	defer gridTaskMutationMu.Unlock()
	if gridTaskMutationMu.locks == nil {
		gridTaskMutationMu.locks = map[string]*sync.Mutex{}
	}
	m := gridTaskMutationMu.locks[taskID]
	if m == nil {
		m = &sync.Mutex{}
		gridTaskMutationMu.locks[taskID] = m
	}
	return m
}

type gridSegmentRegenRequest struct {
	Prompt            string `json:"prompt"`
	DurationSec       int    `json:"duration_sec"`
	ChainPrev         *bool  `json:"chain_prev"`
	ChainNext         *bool  `json:"chain_next"`
	AssetID           string `json:"asset_id"`
	UseLatestGridShot bool   `json:"use_latest_grid_shot"`
	Sync              bool   `json:"sync"`
}

func parseGridShotsSnapshot(params map[string]any) ([]gridShotItem, error) {
	raw, ok := params["shots"]
	if !ok || raw == nil {
		return nil, fmt.Errorf("该任务缺少分段快照 shots，无法单段重生成或重拼")
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return nil, fmt.Errorf("解析分段快照失败: %w", err)
	}
	var shots []gridShotItem
	if err := json.Unmarshal(b, &shots); err != nil || len(shots) == 0 {
		return nil, fmt.Errorf("该任务分段快照为空，请通过局部重跑工作台重新创建")
	}
	return shots, nil
}

func extractCompletedSegmentMap(res map[string]any) map[int]map[string]any {
	out := map[int]map[string]any{}
	rawList, ok := res["completed_segments"].([]any)
	if !ok {
		return out
	}
	for i, raw := range rawList {
		m, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		idx := i + 1
		if v := toInt(m["seg_index"]); v > 0 {
			idx = v
		} else if v := toInt(m["index"]); v > 0 {
			idx = v
		}
		if idx > 0 {
			out[idx] = cloneJSONMap(m)
		}
	}
	return out
}

func hasRunningSegmentRegen(res map[string]any, targetSegIdx int) bool {
	states, ok := res["segment_regen_state"].(map[string]any)
	if !ok {
		return false
	}
	check := func(v any) bool {
		m, ok := v.(map[string]any)
		return ok && strings.EqualFold(readStringAny(m, "status"), "running")
	}
	if targetSegIdx > 0 {
		return check(states[strconv.Itoa(targetSegIdx)])
	}
	for _, v := range states {
		if check(v) {
			return true
		}
	}
	return false
}

func readStringAny(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	if s, ok := m[key].(string); ok {
		return strings.TrimSpace(s)
	}
	return ""
}

func readGridComposeSettings(params map[string]any) (ratio string, fps int, autoSFX bool, qOpts gridComposeQualityOptions) {
	ratio = fallbackStr(readStringAny(params, "aspect_ratio"), "16:9")
	fps = toInt(params["fps"])
	if fps <= 0 {
		fps = 24
	}
	autoSFX = true
	if v, ok := params["auto_sfx"].(bool); ok {
		autoSFX = v
	}
	faceRefine := true
	if v, ok := params["face_refine"].(bool); ok {
		faceRefine = v
	}
	qOpts = gridComposeQualityOptions{
		QualityPreset: fallbackStr(readStringAny(params, "quality_preset"), "cinema_16"),
		ShortEdge:     toInt(params["short_edge"]),
		AntiLiquify:   fallbackStr(readStringAny(params, "anti_liquify"), "max"),
		FaceRefine:    faceRefine,
		CRF:           toInt(params["crf"]),
	}
	return
}

func buildOrderedCompletedSegments(segMap map[int]map[string]any) []map[string]any {
	keys := make([]int, 0, len(segMap))
	for k := range segMap {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	out := make([]map[string]any, 0, len(keys))
	for _, k := range keys {
		out = append(out, segMap[k])
	}
	return out
}

func prepareSegmentInputImages(ctx context.Context, d *common.Deps, wsID, taskID string, segIdx int, shots []gridShotItem, res map[string]any) ([]srvor.FilePart, bool, error) {
	shot := shots[segIdx-1]
	chainFromPrev := segIdx > 1 && shot.ChainPrev
	chainToNext := segIdx < len(shots) && shots[segIdx].ChainPrev
	var firstPart *srvor.FilePart
	if chainFromPrev {
		segMap := extractCompletedSegmentMap(res)
		prevAID := readStringAny(segMap[segIdx-1], "asset_id")
		if prevAID == "" {
			prevAID = loadReusableGridClips(ctx, d, wsID, taskID)[segIdx-1]
		}
		if prevAID != "" {
			if prevAbs, _, _, err := resolveAssetRecord(ctx, d, wsID, prevAID); err == nil && prevAbs != "" {
				firstPart = extractGridClipLastFrame(ctx, d, prevAbs, nil, segIdx-1)
			}
		}
	}
	if firstPart == nil {
		fp, _, err := loadAssetFilePart(ctx, d, wsID, shot.AssetID)
		if err != nil {
			return nil, chainToNext, err
		}
		firstPart = &fp
	}
	imgs := []srvor.FilePart{*firstPart}
	if chainToNext {
		if nextPart, _, err := loadAssetFilePart(ctx, d, wsID, shots[segIdx].AssetID); err == nil && len(nextPart.Data) > 0 {
			imgs = append(imgs, nextPart)
		}
	}
	return imgs, chainToNext, nil
}

func synthesizeGridSingleSegment(ctx context.Context, d *common.Deps, wsID, userID, taskID string, segIdx int, shots []gridShotItem, params, res map[string]any) (map[string]any, error) {
	return synthesizeGridSingleSegmentWithHook(ctx, d, wsID, userID, taskID, taskID, segIdx, shots, params, res)
}

func resolveGridSegmentSFXDesc(ctx context.Context, d *common.Deps, params, res map[string]any, segIdx int, shots []gridShotItem) string {
	if res != nil {
		if rawMap, ok := res["shot_sfx_map"].(map[string]any); ok {
			if s := readStringAny(rawMap, strconv.Itoa(segIdx)); s != "" {
				return s
			}
		} else if rawStrMap, ok := res["shot_sfx_map"].(map[int]string); ok {
			if s := strings.TrimSpace(rawStrMap[segIdx]); s != "" {
				return s
			}
		}
	}
	design := planGridAudioDesign(ctx, d, readStringAny(params, "brief"), shots)
	return strings.TrimSpace(design.ShotSFX[segIdx])
}

func synthesizeGridSingleSegmentWithHook(ctx context.Context, d *common.Deps, wsID, userID, taskID, hookTaskID string, segIdx int, shots []gridShotItem, params, res map[string]any) (map[string]any, error) {
	normShots := make([]gridShotItem, len(shots))
	copy(normShots, shots)
	for i := range normShots {
		if normShots[i].Index <= 0 {
			normShots[i].Index = i + 1
		}
	}
	shot := normShots[segIdx-1]
	if shot.Index <= 0 {
		shot.Index = segIdx
	}
	targetDur := shot.DurationSec
	if targetDur <= 0 {
		targetDur = 4
	}
	if targetDur > 10 {
		targetDur = 10
	}
	ratio, fps, autoSFX, qOpts := readGridComposeSettings(params)
	explicitRatio, _ := params["aspect_ratio_explicit"].(bool)
	ratio, _, _ = reconcileGridComposeAspectRatio(ctx, d, wsID, ratio, explicitRatio, normShots)
	_, effTurbo, effSteps, effFlowShift, effSampler, effAntiLiq, effShortEdge, _ := resolveGridQualitySettings(qOpts)
	inputImgs, chainToNext, err := prepareSegmentInputImages(ctx, d, wsID, taskID, segIdx, normShots, res)
	if err != nil {
		return nil, err
	}
	usedPrevFrame := len(inputImgs) > 0 && strings.HasPrefix(inputImgs[0].Filename, "lastframe_")
	// 传完整规范化切片以修复 shot.Index==0 传单元素导致写入 Shots[1] 而后续分段查空的问题，并锁定全局角色/画风上下文
	visualPlan := analyzeGridShotsVisualContext(ctx, d, wsID, readStringAny(params, "brief"), normShots)
	var nextShotPtr *gridShotItem
	if chainToNext && segIdx < len(normShots) {
		nextShotPtr = &normShots[segIdx]
	}
	prompt, extraNeg, shotDiag := buildGuardedGridShotPrompts(
		shot, nextShotPtr, segIdx, usedPrevFrame, chainToNext, qOpts.FaceRefine, visualPlan,
	)
	prevPrompts := collectGridPrevPrompts(normShots, segIdx-1)
	var continuityApplied bool
	prompt, continuityApplied = applyGridContinuityIfChained(usedPrevFrame, prevPrompts, prompt, buildGridContinuityAssetBible(visualPlan))
	h3Dur := targetDur
	if h3Dur < 4 {
		h3Dur = 4
	}
	sfxDesc := ""
	if autoSFX {
		sfxDesc = resolveGridSegmentSFXDesc(ctx, d, params, res, segIdx, normShots)
	}
	negGrid := common.BuildDefaultPerformanceNegativeGuard(ctx, d, "en")
	negGrid = mergeUniquePromptClauses(
		negGrid,
		"sparkling white dots, glittering specks on skin, metallic sweat beads, flickering specular dots, high-frequency pixel shimmer, white dot artifacts",
		extraNeg,
	)
	if autoSFX {
		negGrid = mergeUniquePromptClauses(negGrid, "gibberish speech, random talking, mumbled voice, phantom dialogue, sudden singing, background music")
	}
	var skipAdapt map[int]bool
	if usedPrevFrame {
		skipAdapt = map[int]bool{0: true}
	}
	inputImgs, _ = adaptVideoReferenceImages(ctx, d, "fl2va", videoRefFitAuto, ratio, 0, 0, effShortEdge, inputImgs, skipAdapt, nil)
	genSound := autoSFX
	if strings.TrimSpace(hookTaskID) == "" {
		hookTaskID = taskID
	}
	h3Ctx := attachH3QueueTimingHook(ctx, d, wsID, hookTaskID, 35, segIdx, len(normShots),
		fmt.Sprintf("正在重生成第 %d/%d 格视频片段", segIdx, len(normShots)))
	h3Res, err := d.SRVOR.GenerateH3VideoSync(h3Ctx, srvor.H3VideoRequest{
		Prompt: buildGridShotH3Prompt(prompt, sfxDesc, autoSFX), Task: "fl2va", Duration: h3Dur, FPS: fps,
		AspectRatio: ratio, ShortEdge: effShortEdge, NumInferenceSteps: effSteps, FlowShift: effFlowShift,
		SamplerMode: effSampler, TurboMode: effTurbo, AntiLiquify: effAntiLiq, NegativePrompt: negGrid,
		GenerateSound: &genSound, InputImages: inputImgs,
	})
	if err != nil {
		return nil, err
	}
	fname := fmt.Sprintf("%s_shot_%02d_v%d.mp4", taskID, segIdx, time.Now().Unix())
	clipMeta := map[string]any{"task_id": taskID, "seg_index": segIdx, "duration_sec": targetDur, "modified": true}
	segAsset, sErr := saveAndRegisterAsset(ctx, d, wsID, userID, "video", "grid_clip_seg", fname, "video/mp4", taskID, fmt.Sprintf("shot_%02d", segIdx), h3Res.MP4Bytes, clipMeta)
	if sErr != nil || segAsset == nil {
		return nil, fmt.Errorf("保存重生成分段视频资产失败: %w", sErr)
	}
	shortID := taskID
	if len(shortID) > 6 {
		shortID = shortID[len(shortID)-6:]
	}
	segID := fmt.Sprintf("seg_%s_%02d", shortID, segIdx)
	segMeta := map[string]any{
		"url": segAsset.SignedURL, "duration_sec": targetDur, "chain_prev": shot.ChainPrev, "chain_to_next": chainToNext,
		"modified": true, "subject_type": shotDiag["subject_type"], "face_refine_applied": shotDiag["face_refine_applied"],
		"vlm_anchored": shotDiag["vlm_anchored"], "continuity_policy_applied": continuityApplied,
	}
	upsertTaskSegmentWithMeta(ctx, d, segID, taskID, segIdx, queue.StatusCompleted, 0, float64(targetDur), prompt, segAsset.ID, "", segMeta)
	return map[string]any{
		"seg_index": segIdx, "index": segIdx, "asset_id": segAsset.ID, "url": segAsset.SignedURL,
		"filename": segAsset.Filename, "duration_sec": targetDur, "media_type": "video",
		"modified": true, "chain_prev": shot.ChainPrev, "chain_to_next": chainToNext, "updated_at": time.Now().Unix(),
	}, nil
}

func setSegmentRegenState(res map[string]any, segIdx int, state map[string]any) {
	if res == nil {
		return
	}
	states, ok := res["segment_regen_state"].(map[string]any)
	if !ok || states == nil {
		states = map[string]any{}
	}
	states[strconv.Itoa(segIdx)] = state
	res["segment_regen_state"] = states
}

func isActiveRestitching(res map[string]any) bool {
	if res == nil {
		return false
	}
	flag, ok := res["restitching"].(bool)
	if !ok || !flag {
		return false
	}
	inst := readStringAny(res, "restitching_instance_id")
	return inst == "" || inst == gridProcessInstanceID
}

func isQueueTaskStillActive(ctx context.Context, d *common.Deps, wsID, subTaskID string) bool {
	subTaskID = strings.TrimSpace(subTaskID)
	if subTaskID == "" {
		return false
	}
	if hasDB(d) {
		var status string
		err := d.DB.Pool.QueryRow(ctx, `
			SELECT status FROM generation_tasks WHERE id=$1 AND workspace_id=$2
		`, subTaskID, wsID).Scan(&status)
		if err != nil {
			return false
		}
		return status == queue.StatusQueued || status == queue.StatusRunning || status == queue.StatusSegmented
	}
	memTaskMetaStore.RLock()
	rec := memTaskMetaStore.items[wsID+"::"+subTaskID]
	memTaskMetaStore.RUnlock()
	if rec == nil {
		return false
	}
	return rec.Status == queue.StatusQueued || rec.Status == queue.StatusRunning || rec.Status == queue.StatusSegmented
}

// reconcileSegmentRegenState 在服务重启 RecoverStaleTasks 将在途子任务置为 failed 后，自动重置父任务残留的 running 状态与僵尸重拼锁防永久 409 锁死。
func reconcileSegmentRegenState(ctx context.Context, d *common.Deps, wsID, taskID string, rec *memGridTaskRecord) {
	if rec == nil || rec.ResultPayload == nil {
		return
	}
	changed := false
	if flag, ok := rec.ResultPayload["restitching"].(bool); ok && flag {
		if inst := readStringAny(rec.ResultPayload, "restitching_instance_id"); inst != gridProcessInstanceID {
			rec.ResultPayload["restitching"] = false
			delete(rec.ResultPayload, "restitching_instance_id")
			changed = true
		}
	}
	if states, ok := rec.ResultPayload["segment_regen_state"].(map[string]any); ok {
		for k, v := range states {
			m, okMap := v.(map[string]any)
			if !okMap || !strings.EqualFold(readStringAny(m, "status"), "running") {
				continue
			}
			subTaskID := readStringAny(m, "regen_task_id")
			inst := readStringAny(m, "instance_id")
			stillActive := false
			if subTaskID != "" {
				stillActive = isQueueTaskStillActive(ctx, d, wsID, subTaskID)
			} else {
				stillActive = inst == gridProcessInstanceID
			}
			if !stillActive {
				cp := cloneJSONMap(m)
				cp["status"] = "failed"
				if readStringAny(cp, "error") == "" {
					cp["error"] = "服务重启或异常中断，已自动重置段锁"
				}
				cp["updated_at"] = time.Now().Unix()
				states[k] = cp
				changed = true
			}
		}
	}
	if changed {
		_ = updateTaskParamsAndResult(context.WithoutCancel(ctx), d, wsID, taskID, rec.ParamsSnapshot, rec.ResultPayload, "")
	}
}

func broadcastGridTaskState(ctx context.Context, d *common.Deps, wsID, taskID, evType, status, stage, outAssetID string, res map[string]any) {
	payload := map[string]any{
		"id": taskID, "task_id": taskID, "module": "video", "status": status, "progress": 100,
		"stage": stage, "output_asset_id": outAssetID, "result_payload": res, "updated_at": time.Now(),
	}
	if outAssetID != "" {
		payload["output_url"] = fmt.Sprintf("/api/v1/assets/%s/download?inline=1", outAssetID)
	}
	publishTaskSSE(ctx, d, wsID, taskID, evType, payload)
}

func runGridSegmentRegenExecution(
	ctx context.Context, d *common.Deps, wsID, userID, parentTaskID, regenTaskID string,
	segIdx int, shots []gridShotItem, snapCopy, resCopy map[string]any, statusCopy, outCopy string,
) (map[string]any, error) {
	mu := getGridTaskMutationLock(parentTaskID)
	settled := false
	defer func() {
		if settled {
			return
		}
		persistCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		mu.Lock()
		latest, rErr := loadGridComposeTaskRecord(persistCtx, d, wsID, parentTaskID)
		if rErr != nil {
			latest = &memGridTaskRecord{ID: parentTaskID, Status: statusCopy, OutputAssetID: outCopy, ParamsSnapshot: snapCopy, ResultPayload: resCopy}
		}
		if states, ok := latest.ResultPayload["segment_regen_state"].(map[string]any); ok {
			if cur, okCur := states[strconv.Itoa(segIdx)].(map[string]any); okCur && readStringAny(cur, "regen_task_id") == regenTaskID && strings.EqualFold(readStringAny(cur, "status"), "running") {
				setSegmentRegenState(latest.ResultPayload, segIdx, map[string]any{
					"status": "failed", "regen_task_id": regenTaskID, "error": "重生成异常中断", "updated_at": time.Now().Unix(),
				})
				_ = updateTaskParamsAndResult(persistCtx, d, wsID, parentTaskID, latest.ParamsSnapshot, latest.ResultPayload, "")
			}
		}
		mu.Unlock()
	}()

	updateTaskProgress(ctx, d, wsID, regenTaskID, queue.StatusRunning, 20, 0, 1, fmt.Sprintf("正在重生成第 %d 段视频片段", segIdx), "", "", nil)
	newItem, gErr := synthesizeGridSingleSegmentWithHook(ctx, d, wsID, userID, parentTaskID, regenTaskID, segIdx, shots, snapCopy, resCopy)
	persistCtx, persistCancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer persistCancel()

	mu.Lock()
	latest, rErr := loadGridComposeTaskRecord(persistCtx, d, wsID, parentTaskID)
	if rErr != nil {
		latest = &memGridTaskRecord{ID: parentTaskID, Status: statusCopy, OutputAssetID: outCopy, ParamsSnapshot: snapCopy, ResultPayload: resCopy}
	}
	if gErr != nil {
		setSegmentRegenState(latest.ResultPayload, segIdx, map[string]any{
			"status": "failed", "regen_task_id": regenTaskID, "error": gErr.Error(), "updated_at": time.Now().Unix(),
		})
		_ = updateTaskParamsAndResult(persistCtx, d, wsID, parentTaskID, latest.ParamsSnapshot, latest.ResultPayload, "")
		mu.Unlock()
		settled = true
		updateTaskProgress(persistCtx, d, wsID, regenTaskID, queue.StatusFailed, 0, 0, 1, fmt.Sprintf("第 %d 段重生成失败", segIdx), gErr.Error(), "", nil)
		if d != nil && d.Points != nil {
			_, _ = d.Points.RefundForTask(persistCtx, userID, wsID, regenTaskID, fmt.Sprintf("宫格第%d段重生成失败自动退还积分", segIdx))
		}
		broadcastGridTaskState(persistCtx, d, wsID, parentTaskID, "task.progress", latest.Status, fmt.Sprintf("第 %d 段重生成失败", segIdx), latest.OutputAssetID, latest.ResultPayload)
		return nil, gErr
	}
	segMap := extractCompletedSegmentMap(latest.ResultPayload)
	segMap[segIdx] = newItem
	latest.ResultPayload["completed_segments"] = buildOrderedCompletedSegments(segMap)
	latest.ResultPayload["needs_restitch"] = true
	latest.ResultPayload["segment_version"] = toInt(latest.ResultPayload["segment_version"]) + 1
	setSegmentRegenState(latest.ResultPayload, segIdx, map[string]any{
		"status": "completed", "regen_task_id": regenTaskID, "asset_id": newItem["asset_id"], "url": newItem["url"], "duration_sec": newItem["duration_sec"], "updated_at": time.Now().Unix(),
	})
	_ = updateTaskParamsAndResult(persistCtx, d, wsID, parentTaskID, latest.ParamsSnapshot, latest.ResultPayload, "")
	mu.Unlock()
	settled = true

	assetID, _ := newItem["asset_id"].(string)
	updateTaskProgress(persistCtx, d, wsID, regenTaskID, queue.StatusCompleted, 100, 1, 1, fmt.Sprintf("第 %d 段已重生成", segIdx), "", assetID, map[string]any{
		"parent_task_id": parentTaskID, "seg_index": segIdx, "segment": newItem,
	})
	broadcastGridTaskState(persistCtx, d, wsID, parentTaskID, "task.completed", latest.Status, fmt.Sprintf("第 %d 段已重生成，可点击重新成片", segIdx), latest.OutputAssetID, latest.ResultPayload)
	return newItem, nil
}

func retryGridSegmentRegenTask(d *common.Deps, task *queue.Task) error {
	parentTaskID := readStringAny(task.ParamsSnapshot, "parent_task_id")
	segIdx := toInt(task.ParamsSnapshot["seg_index"])
	if parentTaskID == "" || segIdx <= 0 {
		return fmt.Errorf("缺少父宫格任务快照或分段序号，请回到工作台重新触发单段重生成")
	}
	loadCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	mu := getGridTaskMutationLock(parentTaskID)
	mu.Lock()
	rec, err := loadGridComposeTaskRecord(loadCtx, d, task.WorkspaceID, parentTaskID)
	if err != nil {
		mu.Unlock()
		return err
	}
	shots, shErr := parseGridShotsSnapshot(rec.ParamsSnapshot)
	if shErr != nil || segIdx > len(shots) {
		mu.Unlock()
		return fmt.Errorf("父任务分段快照无效或镜号越界")
	}
	setSegmentRegenState(rec.ResultPayload, segIdx, map[string]any{
		"status": "running", "regen_task_id": task.ID, "instance_id": gridProcessInstanceID, "updated_at": time.Now().Unix(),
	})
	_ = updateTaskParamsAndResult(loadCtx, d, task.WorkspaceID, parentTaskID, rec.ParamsSnapshot, rec.ResultPayload, "")
	snapCopy, resCopy := cloneJSONMap(rec.ParamsSnapshot), cloneJSONMap(rec.ResultPayload)
	outCopy, statusCopy := rec.OutputAssetID, rec.Status
	mu.Unlock()

	launchTaskRunner(d, task.WorkspaceID, task.ID, 90*time.Minute, func(ctx context.Context) error {
		_, rErr := runGridSegmentRegenExecution(ctx, d, task.WorkspaceID, task.UserID, parentTaskID, task.ID, segIdx, shots, snapCopy, resCopy, statusCopy, outCopy)
		return rErr
	})
	return nil
}

func handleGridStoryboardRegenerateSegment(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		taskID := strings.TrimSpace(chi.URLParam(r, "task_id"))
		segIdx, err := strconv.Atoi(strings.TrimSpace(chi.URLParam(r, "seg_index")))
		if err != nil || segIdx <= 0 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "无效的分段序号")
			return
		}
		var req gridSegmentRegenRequest
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}

		mu := getGridTaskMutationLock(taskID)
		mu.Lock()
		rec, loadErr := loadGridComposeTaskRecord(r.Context(), d, claims.WorkspaceID, taskID)
		if loadErr != nil {
			mu.Unlock()
			common.Error(w, http.StatusNotFound, common.CodeNotFound, loadErr.Error())
			return
		}
		reconcileSegmentRegenState(r.Context(), d, claims.WorkspaceID, taskID, rec)
		if rec.Status == queue.StatusQueued || rec.Status == queue.StatusRunning || rec.Status == queue.StatusSegmented {
			mu.Unlock()
			common.Error(w, http.StatusConflict, common.CodeBadRequest, "任务仍在全量合成中，请等待结束后再修改单段")
			return
		}
		if isActiveRestitching(rec.ResultPayload) {
			mu.Unlock()
			common.Error(w, http.StatusConflict, common.CodeBadRequest, "正在重新拼接成片中，请等待成片完成后再修改单段")
			return
		}
		if hasRunningSegmentRegen(rec.ResultPayload, segIdx) {
			mu.Unlock()
			common.Error(w, http.StatusConflict, common.CodeBadRequest, fmt.Sprintf("第 %d 段正在重生成中，请勿重复提交", segIdx))
			return
		}
		shots, shErr := parseGridShotsSnapshot(rec.ParamsSnapshot)
		if shErr != nil || segIdx > len(shots) {
			mu.Unlock()
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "未找到指定分段或镜号越界")
			return
		}
		shot := &shots[segIdx-1]
		if req.UseLatestGridShot {
			if srcSheetID := readStringAny(rec.ParamsSnapshot, "source_asset_id"); srcSheetID != "" {
				if gridRec, gErr := loadWorkspaceImageWithMeta(r.Context(), d, claims.WorkspaceID, srcSheetID); gErr == nil {
					for _, gs := range parseShotsFromMeta(gridRec.Meta) {
						if gs.Index == segIdx && strings.TrimSpace(gs.AssetID) != "" {
							shot.AssetID = strings.TrimSpace(gs.AssetID)
						}
						if gs.Index == segIdx+1 && segIdx < len(shots) && strings.TrimSpace(gs.AssetID) != "" {
							shots[segIdx].AssetID = strings.TrimSpace(gs.AssetID)
						}
					}
				}
			}
		}
		if aid := strings.TrimSpace(req.AssetID); aid != "" {
			shot.AssetID = aid
		}
		if p := strings.TrimSpace(req.Prompt); p != "" {
			shot.Prompt = p
		}
		if req.DurationSec > 0 {
			dur := req.DurationSec
			if dur > 10 {
				dur = 10
			}
			shot.DurationSec = dur
		}
		if req.ChainPrev != nil && segIdx > 1 {
			shot.ChainPrev = *req.ChainPrev
		}
		if req.ChainNext != nil && segIdx < len(shots) {
			shots[segIdx].ChainPrev = *req.ChainNext
		}
		totalDur := 0
		for _, s := range shots {
			if s.DurationSec > 0 {
				totalDur += s.DurationSec
			} else {
				totalDur += 4
			}
		}
		// 提交前原子创建 d.Queue 子任务并预扣积分，防止连点透支及重启僵尸锁死
		regenTask, tErr := createAsyncTask(r.Context(), d, &queue.Task{
			WorkspaceID:     claims.WorkspaceID,
			UserID:          claims.UserID,
			Module:          "video",
			SubMode:         "grid_segment_regen",
			Engine:          "srvor_local",
			PricingKey:      "video_grid_compose",
			PricingQuantity: 1,
			Title:           fmt.Sprintf("宫格分段重生成 · 第%d段", segIdx),
			SegTotal:        1,
			Stage:           fmt.Sprintf("排队重生成第 %d 段", segIdx),
			ParamsSnapshot: map[string]any{
				"parent_task_id": taskID, "seg_index": segIdx, "shot": *shot,
			},
		})
		if tErr != nil {
			mu.Unlock()
			common.WriteTaskCreateError(w, tErr)
			return
		}
		rec.ParamsSnapshot["shots"] = shots
		rec.ParamsSnapshot["total_duration_sec"] = totalDur
		setSegmentRegenState(rec.ResultPayload, segIdx, map[string]any{
			"status": "running", "regen_task_id": regenTask.ID, "instance_id": gridProcessInstanceID, "updated_at": time.Now().Unix(),
		})
		if uErr := updateTaskParamsAndResult(r.Context(), d, claims.WorkspaceID, taskID, rec.ParamsSnapshot, rec.ResultPayload, ""); uErr != nil {
			mu.Unlock()
			updateTaskProgress(context.WithoutCancel(r.Context()), d, claims.WorkspaceID, regenTask.ID, queue.StatusFailed, 0, 0, 1, "初始化单段状态失败", uErr.Error(), "", nil)
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, uErr.Error())
			return
		}
		snapCopy, resCopy := cloneJSONMap(rec.ParamsSnapshot), cloneJSONMap(rec.ResultPayload)
		outCopy, statusCopy := rec.OutputAssetID, rec.Status
		mu.Unlock()
		broadcastGridTaskState(r.Context(), d, claims.WorkspaceID, taskID, "task.progress", statusCopy, fmt.Sprintf("正在重生成第 %d 段", segIdx), outCopy, resCopy)

		if req.Sync {
			item, gErr := runGridSegmentRegenExecution(r.Context(), d, claims.WorkspaceID, claims.UserID, taskID, regenTask.ID, segIdx, shots, snapCopy, resCopy, statusCopy, outCopy)
			if gErr != nil {
				common.Error(w, http.StatusBadGateway, common.CodeUpstream, gErr.Error())
				return
			}
			common.OK(w, map[string]any{
				"task_id": taskID, "regen_task_id": regenTask.ID, "seg_index": segIdx,
				"status": "completed", "segment": item, "needs_restitch": true,
			})
			return
		}
		launchTaskRunner(d, claims.WorkspaceID, regenTask.ID, 90*time.Minute, func(ctx context.Context) error {
			_, gErr := runGridSegmentRegenExecution(ctx, d, claims.WorkspaceID, claims.UserID, taskID, regenTask.ID, segIdx, shots, snapCopy, resCopy, statusCopy, outCopy)
			return gErr
		})
		common.OK(w, map[string]any{
			"task_id": taskID, "regen_task_id": regenTask.ID, "seg_index": segIdx,
			"status": "running", "queued": true,
		})
	}
}

func collectRestitchInputs(ctx context.Context, d *common.Deps, wsID, taskID string, shots []gridShotItem, res map[string]any) (clipPaths []string, trimDurations []float64, trimStartFrames []int, fitModes []string, chained int, err error) {
	segMap := extractCompletedSegmentMap(res)
	fallback := loadReusableGridClips(ctx, d, wsID, taskID)
	for i, s := range shots {
		segNum := i + 1
		aid := readStringAny(segMap[segNum], "asset_id")
		if aid == "" {
			aid = fallback[segNum]
		}
		if aid == "" {
			return nil, nil, nil, nil, 0, fmt.Errorf("缺少第 %d 段的已生成视频资产，无法重新成片", segNum)
		}
		absPath, _, _, rErr := resolveAssetRecord(ctx, d, wsID, aid)
		if rErr != nil || absPath == "" {
			return nil, nil, nil, nil, 0, fmt.Errorf("第 %d 段视频文件不可用: %w", segNum, rErr)
		}
		if fi, sErr := os.Stat(absPath); sErr != nil || fi.Size() <= 0 {
			return nil, nil, nil, nil, 0, fmt.Errorf("第 %d 段视频文件已损坏或为空", segNum)
		}
		dur := s.DurationSec
		if dur <= 0 {
			dur = 4
		}
		chainPrev := i > 0 && s.ChainPrev
		chainToNext := i+1 < len(shots) && shots[i+1].ChainPrev
		fitMode := "trim"
		if chainToNext {
			fitMode = "speed"
		}
		clipPaths = append(clipPaths, absPath)
		trimDurations = append(trimDurations, float64(dur))
		fitModes = append(fitModes, fitMode)
		if chainPrev {
			trimStartFrames = append(trimStartFrames, 1)
			chained++
		} else {
			trimStartFrames = append(trimStartFrames, 0)
		}
	}
	return clipPaths, trimDurations, trimStartFrames, fitModes, chained, nil
}

func handleGridStoryboardRestitch(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		taskID := strings.TrimSpace(chi.URLParam(r, "task_id"))
		mu := getGridTaskMutationLock(taskID)
		mu.Lock()
		rec, loadErr := loadGridComposeTaskRecord(r.Context(), d, claims.WorkspaceID, taskID)
		if loadErr != nil {
			mu.Unlock()
			common.Error(w, http.StatusNotFound, common.CodeNotFound, loadErr.Error())
			return
		}
		reconcileSegmentRegenState(r.Context(), d, claims.WorkspaceID, taskID, rec)
		if rec.Status == queue.StatusQueued || rec.Status == queue.StatusRunning || rec.Status == queue.StatusSegmented {
			mu.Unlock()
			common.Error(w, http.StatusConflict, common.CodeBadRequest, "任务仍在执行中，请等待结束后再重新成片")
			return
		}
		if isActiveRestitching(rec.ResultPayload) {
			mu.Unlock()
			common.Error(w, http.StatusConflict, common.CodeBadRequest, "正在重新拼接成片中，请勿重复提交")
			return
		}
		if hasRunningSegmentRegen(rec.ResultPayload, 0) {
			mu.Unlock()
			common.Error(w, http.StatusConflict, common.CodeBadRequest, "仍有片段正在重新生成，请等待单段完成后再点击重新成片")
			return
		}
		shots, shErr := parseGridShotsSnapshot(rec.ParamsSnapshot)
		if shErr != nil {
			mu.Unlock()
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, shErr.Error())
			return
		}
		baseSegVer := toInt(rec.ResultPayload["segment_version"])
		baseRestitchVer := toInt(rec.ResultPayload["restitch_version"])
		rec.ResultPayload["restitching"] = true
		rec.ResultPayload["restitching_instance_id"] = gridProcessInstanceID
		_ = updateTaskParamsAndResult(r.Context(), d, claims.WorkspaceID, taskID, rec.ParamsSnapshot, rec.ResultPayload, "")
		paramsCopy, resCopy := cloneJSONMap(rec.ParamsSnapshot), cloneJSONMap(rec.ResultPayload)
		mu.Unlock()

		restitchSettled := false
		defer func() {
			if restitchSettled {
				return
			}
			cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 10*time.Second)
			defer cancel()
			mu.Lock()
			if cur, err := loadGridComposeTaskRecord(cleanCtx, d, claims.WorkspaceID, taskID); err == nil && cur != nil {
				cur.ResultPayload["restitching"] = false
				delete(cur.ResultPayload, "restitching_instance_id")
				_ = updateTaskParamsAndResult(cleanCtx, d, claims.WorkspaceID, taskID, cur.ParamsSnapshot, cur.ResultPayload, "")
			}
			mu.Unlock()
		}()

		clipPaths, trimDurs, trimStarts, fitModes, chained, colErr := collectRestitchInputs(r.Context(), d, claims.WorkspaceID, taskID, shots, resCopy)
		if colErr != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, colErr.Error())
			return
		}
		_, fps, autoSFX, qOpts := readGridComposeSettings(paramsCopy)
		effPreset, _, _, _, _, effAL, effSE, effCRF := resolveGridQualitySettings(qOpts)
		outRel := filepath.Join("assets", sanitizeForRel(claims.WorkspaceID), "gen_video", fmt.Sprintf("grid_%s_v%d.mp4", taskID, time.Now().Unix()))
		outAbs, pErr := d.Storage.SafePath(outRel)
		if pErr != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, pErr.Error())
			return
		}
		concatReq := map[string]any{
			"input_paths": clipPaths, "output_path": outAbs, "mode": "concat",
			"target_fps": float64(fps), "crf": effCRF, "mute": !autoSFX,
			"audio_declick": autoSFX, "trim_durations": trimDurs,
			"trim_start_frames": trimStarts, "fit_modes": fitModes,
		}
		bgmApplied := false
		if bgmID := readStringAny(resCopy, "bgm_asset_id"); bgmID != "" {
			if bgmAbs, _, _, bErr := resolveAssetRecord(r.Context(), d, claims.WorkspaceID, bgmID); bErr == nil && bgmAbs != "" {
				if fi, sErr := os.Stat(bgmAbs); sErr == nil && fi.Size() > 0 {
					vol := 0.30
					if v, ok := paramsCopy["bgm_volume"].(float64); ok && v > 0 {
						vol = v
					} else if !autoSFX {
						vol = 0.85
					}
					concatReq["bgm_path"] = bgmAbs
					concatReq["bgm_volume"] = vol
					bgmApplied = true
				}
			}
		}
		concatRes, cErr := d.Media.ConcatVideo(r.Context(), concatReq)
		if cErr != nil {
			common.Error(w, http.StatusBadGateway, common.CodeUpstream, "重新拼接成片失败: "+cErr.Error())
			return
		}
		var actualDur float64
		if mediaObj, ok := concatRes["media"].(map[string]any); ok {
			if dv, ok := mediaObj["duration_sec"].(float64); ok && dv > 0 {
				actualDur = dv
			}
		}
		assetMeta := map[string]any{
			"task_id": taskID, "shots_count": len(shots), "bgm_applied": bgmApplied, "quality_preset": effPreset,
			"short_edge": effSE, "anti_liquify": effAL, "chained_segments": chained, "restitched": true,
		}
		if actualDur > 0 {
			assetMeta["duration_sec"] = actualDur
		}
		asset, aErr := registerExistingFileAsset(r.Context(), d, claims.WorkspaceID, claims.UserID, "video", "gen_video", filepath.Base(outAbs), "video/mp4", taskID, "grid_compose", outRel, outAbs, 0, "", assetMeta)
		if aErr != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, aErr.Error())
			return
		}
		mu.Lock()
		latest, _ := loadGridComposeTaskRecord(r.Context(), d, claims.WorkspaceID, taskID)
		if latest != nil {
			paramsCopy = latest.ParamsSnapshot
			resCopy = latest.ResultPayload
		}
		// 版本校验：若重拼窗口期内有新单段完成或被其他重拼更新，禁止静默清除 needs_restitch 吞掉新完成片段
		if toInt(resCopy["segment_version"]) != baseSegVer || toInt(resCopy["restitch_version"]) != baseRestitchVer {
			resCopy["restitching"] = false
			delete(resCopy, "restitching_instance_id")
			_ = updateTaskParamsAndResult(context.WithoutCancel(r.Context()), d, claims.WorkspaceID, taskID, paramsCopy, resCopy, "")
			mu.Unlock()
			restitchSettled = true
			common.Error(w, http.StatusConflict, common.CodeConflict, "重拼窗口期内有新片段生成完成，请再次点击重新成片以合并最新片段")
			return
		}
		resCopy["asset"] = asset
		resCopy["needs_restitch"] = false
		resCopy["restitching"] = false
		delete(resCopy, "restitching_instance_id")
		resCopy["bgm_applied"] = bgmApplied
		resCopy["chained_segments"] = chained
		resCopy["restitch_version"] = baseRestitchVer + 1
		if actualDur > 0 {
			resCopy["duration_sec"] = actualDur
		}
		_ = updateTaskParamsAndResult(context.WithoutCancel(r.Context()), d, claims.WorkspaceID, taskID, paramsCopy, resCopy, asset.ID)
		mu.Unlock()
		restitchSettled = true
		broadcastGridTaskState(r.Context(), d, claims.WorkspaceID, taskID, "task.completed", queue.StatusCompleted, "重新拼接成片完成", asset.ID, resCopy)
		common.OK(w, map[string]any{"task_id": taskID, "output_asset_id": asset.ID, "asset": asset, "needs_restitch": false, "restitch_version": resCopy["restitch_version"]})
	}
}
