package handlers_visual

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/srvor"
)

var ecomProjectLocks struct {
	sync.Mutex
	exec  map[string]*sync.Mutex
	state map[string]*sync.Mutex
}

func getEcommerceProjectExecLock(projID string) *sync.Mutex {
	ecomProjectLocks.Lock()
	defer ecomProjectLocks.Unlock()
	if ecomProjectLocks.exec == nil {
		ecomProjectLocks.exec = map[string]*sync.Mutex{}
	}
	m := ecomProjectLocks.exec[projID]
	if m == nil {
		m = &sync.Mutex{}
		ecomProjectLocks.exec[projID] = m
	}
	return m
}

func getEcommerceProjectStateLock(projID string) *sync.Mutex {
	ecomProjectLocks.Lock()
	defer ecomProjectLocks.Unlock()
	if ecomProjectLocks.state == nil {
		ecomProjectLocks.state = map[string]*sync.Mutex{}
	}
	m := ecomProjectLocks.state[projID]
	if m == nil {
		m = &sync.Mutex{}
		ecomProjectLocks.state[projID] = m
	}
	return m
}

// syncLatestUnchangedSlots 从存储读取最新项目快照，仅覆盖本次 targetIndices，防止整批与单槽重绘互相覆盖彼此已完成槽位。
func syncLatestUnchangedSlots(ctx context.Context, d *common.Deps, wsID string, proj *ecommerceProjectView, targetIndices []int) {
	if proj == nil || proj.ID == "" {
		return
	}
	stateMu := getEcommerceProjectStateLock(proj.ID)
	stateMu.Lock()
	defer stateMu.Unlock()
	latest, err := loadEcommerceProject(ctx, d, wsID, proj.ID)
	if err != nil || latest == nil {
		return
	}
	targetSet := make(map[int]bool, len(targetIndices))
	for _, idx := range targetIndices {
		targetSet[idx] = true
	}
	for i := range proj.Slots {
		if !targetSet[i] && i < len(latest.Slots) {
			proj.Slots[i] = latest.Slots[i]
		}
	}
	for k, ov := range latest.SlotOverrides {
		if proj.SlotOverrides == nil {
			proj.SlotOverrides = map[string]ecommerceSlotOverride{}
		}
		if _, exists := proj.SlotOverrides[k]; !exists {
			proj.SlotOverrides[k] = ov
		}
	}
	proj.CategoryProgress = summarizeCategoryProgress(proj.Slots)
}

func launchEcommerceSlots(d *common.Deps, wsID, userID, taskID string, projSnapshot *ecommerceProjectView, masterPart srvor.FilePart, onlyFailed bool) {
	indices := make([]int, 0, len(projSnapshot.Slots))
	for i := range projSnapshot.Slots {
		s := projSnapshot.Slots[i]
		if onlyFailed {
			if s.Status != queue.StatusFailed {
				continue
			}
			if s.Retryable != nil && !*s.Retryable {
				continue
			}
		} else if s.Status == queue.StatusCompleted {
			continue
		}
		indices = append(indices, i)
	}
	launchEcommerceSlotIndices(d, wsID, userID, taskID, projSnapshot, masterPart, indices)
}

func launchEcommerceSlotIndices(d *common.Deps, wsID, userID, taskID string, projSnapshot *ecommerceProjectView, masterPart srvor.FilePart, targetIndices []int) {
	proj := cloneEcommerceProject(projSnapshot)
	launchTaskRunner(d, wsID, taskID, scaledMultiSegmentTimeout(len(targetIndices), 5*time.Minute, 60*time.Minute, 4*time.Hour), func(ctx context.Context) error {
		return executeEcommerceSlotBatch(ctx, d, wsID, userID, taskID, proj, masterPart, targetIndices)
	})
}

func executeEcommerceSlotBatch(ctx context.Context, d *common.Deps, wsID, userID, taskID string, proj *ecommerceProjectView, masterPart srvor.FilePart, targetIndices []int) error {
	if len(targetIndices) == 0 {
		return nil
	}
	// 加项目级执行互斥锁，确保整批、失败继续与单槽重绘串行推进，绝不并发覆写同一项目的 slots 快照
	execMu := getEcommerceProjectExecLock(proj.ID)
	execMu.Lock()
	defer execMu.Unlock()

	syncLatestUnchangedSlots(ctx, d, wsID, proj, targetIndices)
	var genIndices, longIndices []int
	for _, idx := range targetIndices {
		if idx < 0 || idx >= len(proj.Slots) {
			continue
		}
		proj.Slots[idx].Status = queue.StatusQueued
		proj.Slots[idx].StartedAt = nil
		proj.Slots[idx].FinishedAt = nil
		proj.Slots[idx].GenerationDurationMs = 0
		proj.Slots[idx].Error = ""
		proj.Slots[idx].ErrorCode = ""
		proj.Slots[idx].Retryable = nil
		proj.Slots[idx].BatchFatal = false
		proj.Slots[idx].BatchHalted = false
		if proj.Slots[idx].Category == "long_poster" {
			longIndices = append(longIndices, idx)
		} else {
			genIndices = append(genIndices, idx)
		}
	}
	batchStart := time.Now()
	if proj.StartedAt == nil {
		t := batchStart
		proj.StartedAt = &t
	}
	proj.FinishedAt = nil
	proj.Status = queue.StatusRunning
	proj.ErrorMessage = ""
	proj.CategoryProgress = summarizeCategoryProgress(proj.Slots)
	_ = saveEcommerceProject(ctx, d, userID, proj, false)
	updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, 2, 0, len(targetIndices),
		fmt.Sprintf("开始生成电商套图（本轮 %d 张）", len(targetIndices)), "", "", map[string]any{"project_id": proj.ID})

	totalRun := len(genIndices) + len(longIndices)
	var mu sync.Mutex
	var completedCount atomic.Int32
	var halted atomic.Bool
	var haltCause ecommerceClassifiedError

	batchCtx, batchCancel := context.WithCancel(ctx)
	defer batchCancel()

	sem := make(chan struct{}, 1) // 对齐单卡 NPU 5 队列容量，消除虚假双并发排队争抢
	var wg sync.WaitGroup
	for _, slotIdx := range genIndices {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			runOneEcommerceGenSlot(batchCtx, d, wsID, userID, taskID, proj, masterPart, idx, totalRun, sem, &mu, &completedCount, &halted, &haltCause, batchCancel)
		}(slotIdx)
	}
	wg.Wait()
	return finalizeEcommerceBatch(ctx, d, wsID, userID, taskID, proj, targetIndices, longIndices, totalRun, batchStart, &mu, &completedCount, &halted, &haltCause)
}

func runOneEcommerceGenSlot(
	ctx context.Context, d *common.Deps, wsID, userID, taskID string, proj *ecommerceProjectView, masterPart srvor.FilePart,
	idx, totalRun int, sem chan struct{}, mu *sync.Mutex, completedCount *atomic.Int32,
	halted *atomic.Bool, haltCause *ecommerceClassifiedError, batchCancel context.CancelFunc,
) {
	select {
	case sem <- struct{}{}:
		defer func() { <-sem }()
	case <-ctx.Done():
		return
	}
	if halted.Load() {
		return
	}
	mu.Lock()
	if halted.Load() {
		mu.Unlock()
		return
	}
	slotStart := time.Now()
	proj.Slots[idx].Status = queue.StatusRunning
	proj.Slots[idx].StartedAt = &slotStart
	proj.Slots[idx].FinishedAt = nil
	proj.Slots[idx].GenerationDurationMs = 0
	slotCopy := proj.Slots[idx]
	mu.Unlock()

	prompt := strings.TrimSpace(slotCopy.CustomPrompt)
	if prompt == "" {
		prompt = slotCopy.Prompt
	}
	qwenSteps := 28
	resp, err := d.SRVOR.EditQwenImage(ctx, srvor.QwenEditRequest{
		Prompt:            prompt,
		Images:            []srvor.FilePart{masterPart},
		Size:              slotCopy.Size,
		N:                 1,
		NumInferenceSteps: &qwenSteps,
	})
	var rawBytes []byte
	if err == nil {
		rawBytes, err = extractFirstImageBytes(ctx, resp)
	}
	if err == nil && (slotCopy.DeliveryAspect == "3:4" || slotCopy.Category == "detail" || slotCopy.Category == "buyer_show") {
		rawBytes, err = applyEcommerceDeliveryPad(ctx, d, rawBytes, slotCopy.Disclosure)
	}
	slotEnd := time.Now()
	slotDurMs := max(int64(1), slotEnd.Sub(slotStart).Milliseconds())
	var saved *savedAsset
	if err == nil {
		fname := fmt.Sprintf("%02d_%s.png", slotCopy.Index, slotCopy.Title)
		saved, err = saveAndRegisterAsset(ctx, d, wsID, userID, "image", "ecommerce", fname, "image/png", proj.ID, slotCopy.Category, rawBytes, map[string]any{
			"project_id": proj.ID, "slot_index": slotCopy.Index, "slot_key": slotCopy.SlotKey,
			"title": slotCopy.Title, "dir_name": slotCopy.DirName, "delivery_aspect": slotCopy.DeliveryAspect,
			"delivery_format": slotCopy.DeliveryFormat, "disclosure": slotCopy.Disclosure,
			"generation_started_at": slotStart, "generation_finished_at": slotEnd, "generation_duration_ms": slotDurMs,
		})
	}
	mu.Lock()
	proj.Slots[idx].FinishedAt = &slotEnd
	proj.Slots[idx].GenerationDurationMs = slotDurMs
	if err != nil {
		ce := classifyEcommerceError(err)
		if halted.Load() && errors.Is(err, context.Canceled) {
			mu.Unlock()
			return
		}
		retryFlag := ce.Retryable
		proj.Slots[idx].Status = queue.StatusFailed
		proj.Slots[idx].Error = ce.Message
		proj.Slots[idx].ErrorCode = ce.Code
		proj.Slots[idx].Retryable = &retryFlag
		proj.Slots[idx].BatchFatal = ce.BatchFatal
		proj.Slots[idx].RetryCount++
		if ce.BatchFatal && halted.CompareAndSwap(false, true) {
			*haltCause = ce
			batchCancel()
		}
	} else {
		proj.Slots[idx].Status = queue.StatusCompleted
		proj.Slots[idx].AssetID = saved.ID
		proj.Slots[idx].AssetURL = fmt.Sprintf("/api/v1/assets/%s/download?inline=1", saved.ID)
	}
	doneNow := int(completedCount.Add(1))
	proj.CategoryProgress = summarizeCategoryProgress(proj.Slots)
	proj.UpdatedAt = time.Now()
	_ = saveEcommerceProject(context.Background(), d, userID, proj, false)
	prog := (doneNow * 95) / max(1, totalRun)
	catSnap := proj.CategoryProgress
	mu.Unlock()

	updateTaskProgress(context.Background(), d, wsID, taskID, queue.StatusRunning, prog, doneNow, totalRun,
		fmt.Sprintf("电商套图进度 %d/%d（%s）", doneNow, totalRun, slotCopy.Title), "", "",
		map[string]any{"project_id": proj.ID, "category_progress": catSnap})
}

func markHaltedEcommerceSlots(proj *ecommerceProjectView, targetIndices []int, cause ecommerceClassifiedError) {
	retryTrue := true
	haltMsg := fmt.Sprintf("任务已安全熔断，尚未提交本张：%s", cause.Message)
	for _, idx := range targetIndices {
		if idx < 0 || idx >= len(proj.Slots) {
			continue
		}
		if proj.Slots[idx].Status == queue.StatusQueued || proj.Slots[idx].Status == queue.StatusRunning {
			proj.Slots[idx].Status = queue.StatusFailed
			proj.Slots[idx].Error = haltMsg
			proj.Slots[idx].ErrorCode = "COMMERCE_BATCH_HALTED"
			proj.Slots[idx].Retryable = &retryTrue
			proj.Slots[idx].BatchFatal = true
			proj.Slots[idx].BatchHalted = true
		}
	}
}

func markCancelledEcommerceSlots(proj *ecommerceProjectView, targetIndices []int, errMsg string) {
	retryTrue := true
	for _, idx := range targetIndices {
		if idx < 0 || idx >= len(proj.Slots) {
			continue
		}
		if proj.Slots[idx].Status == queue.StatusQueued || proj.Slots[idx].Status == queue.StatusRunning {
			proj.Slots[idx].Status = queue.StatusFailed
			proj.Slots[idx].Error = errMsg
			proj.Slots[idx].ErrorCode = "COMMERCE_BATCH_CANCELLED"
			proj.Slots[idx].Retryable = &retryTrue
		}
	}
}

func finalizeEcommerceBatch(
	ctx context.Context, d *common.Deps, wsID, userID, taskID string, proj *ecommerceProjectView,
	targetIndices, longIndices []int, totalRun int, batchStart time.Time, mu *sync.Mutex, completedCount *atomic.Int32,
	halted *atomic.Bool, haltCause *ecommerceClassifiedError,
) error {
	if halted.Load() {
		mu.Lock()
		markHaltedEcommerceSlots(proj, targetIndices, *haltCause)
		mu.Unlock()
	} else if ctx.Err() != nil {
		mu.Lock()
		markCancelledEcommerceSlots(proj, targetIndices, "任务已取消或超时中断，等待重试")
		mu.Unlock()
	} else {
		for _, idx := range longIndices {
			if ctx.Err() != nil {
				markCancelledEcommerceSlots(proj, []int{idx}, "任务已取消或超时中断，未执行超长图拼合")
				continue
			}
			runOneEcommerceLongSlot(ctx, d, wsID, userID, taskID, proj, idx, totalRun, completedCount)
		}
	}

	// 使用脱离原始 ctx 取消信号的持久化上下文落库，防止取消或超时时项目永远卡死在 running 状态
	persistCtx, cancelPersist := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancelPersist()

	syncLatestUnchangedSlots(persistCtx, d, wsID, proj, targetIndices)
	failed, runFailed, retryableFailures := 0, 0, 0
	firstAsset := ""
	for _, idx := range targetIndices {
		if idx >= 0 && idx < len(proj.Slots) && proj.Slots[idx].Status == queue.StatusFailed {
			runFailed++
		}
	}
	for _, s := range proj.Slots {
		if s.Status == queue.StatusFailed {
			failed++
			if s.Retryable == nil || *s.Retryable {
				retryableFailures++
			}
		}
		if firstAsset == "" && s.AssetID != "" {
			firstAsset = s.AssetID
		}
	}
	proj.CategoryProgress = summarizeCategoryProgress(proj.Slots)
	proj.CanRetry = retryableFailures > 0
	batchEnd := time.Now()
	proj.UpdatedAt = batchEnd
	proj.FinishedAt = &batchEnd
	if !batchStart.IsZero() {
		proj.ActiveDurationMs += max(int64(1), batchEnd.Sub(batchStart).Milliseconds())
	}
	proj.GenerationDurationMs = proj.ActiveDurationMs

	if (failed > 0 && firstAsset == "") || runFailed == len(targetIndices) {
		proj.Status = queue.StatusFailed
		if firstAsset != "" && failed < len(proj.Slots) {
			proj.Status = "partial_completed"
		}
		if ctx.Err() != nil && !halted.Load() {
			proj.ErrorMessage = fmt.Sprintf("电商套图任务已取消或超时: %v", ctx.Err())
		} else if halted.Load() {
			proj.ErrorMessage = fmt.Sprintf("批量任务已熔断停止：%s", haltCause.Message)
		} else {
			proj.ErrorMessage = fmt.Sprintf("电商套图本轮生成失败 (%d 张)", runFailed)
		}
		_ = saveEcommerceProject(persistCtx, d, userID, proj, false)
		return fmt.Errorf("%s", proj.ErrorMessage)
	}
	if runFailed > 0 && d != nil && d.Points != nil {
		_, _ = d.Points.RefundPartialForTask(persistCtx, userID, wsID, taskID, runFailed, fmt.Sprintf("电商套图部分失败自动退还 %d 张积分", runFailed))
	}
	proj.Status = queue.StatusCompleted
	if failed > 0 {
		proj.Status = "partial_completed"
	}
	_ = saveEcommerceProject(persistCtx, d, userID, proj, false)
	updateTaskProgress(persistCtx, d, wsID, taskID, queue.StatusCompleted, 100, len(proj.Slots), len(proj.Slots),
		fmt.Sprintf("电商套图完成（成功 %d，失败 %d）", len(proj.Slots)-failed, failed), "", firstAsset,
		map[string]any{"project_id": proj.ID, "category_progress": proj.CategoryProgress, "failed_count": failed, "can_retry": proj.CanRetry})
	return nil
}

func runOneEcommerceLongSlot(ctx context.Context, d *common.Deps, wsID, userID, taskID string, proj *ecommerceProjectView, idx, totalRun int, completedCount *atomic.Int32) {
	slotStart := time.Now()
	proj.Slots[idx].Status = queue.StatusRunning
	proj.Slots[idx].StartedAt = &slotStart
	proj.Slots[idx].FinishedAt = nil
	proj.Slots[idx].GenerationDurationMs = 0
	slotCopy := proj.Slots[idx]

	rawBytes, err := composeEcommerceLongImageAsset(ctx, d, wsID, proj, slotCopy)
	slotEnd := time.Now()
	slotDurMs := max(int64(1), slotEnd.Sub(slotStart).Milliseconds())
	var saved *savedAsset
	if err == nil {
		fname := fmt.Sprintf("%02d_%s.png", slotCopy.Index, slotCopy.Title)
		saved, err = saveAndRegisterAsset(ctx, d, wsID, userID, "image", "ecommerce", fname, "image/png", proj.ID, slotCopy.Category, rawBytes, map[string]any{
			"project_id": proj.ID, "slot_index": slotCopy.Index, "slot_key": slotCopy.SlotKey,
			"channel": slotCopy.Channel, "title": slotCopy.Title, "dir_name": slotCopy.DirName,
			"delivery_aspect": "ultra-long", "delivery_format": "1080xauto", "local_composite": true,
			"generation_started_at": slotStart, "generation_finished_at": slotEnd, "generation_duration_ms": slotDurMs,
		})
	}
	proj.Slots[idx].FinishedAt = &slotEnd
	proj.Slots[idx].GenerationDurationMs = slotDurMs
	if err != nil {
		retryTrue := true
		proj.Slots[idx].Status = queue.StatusFailed
		proj.Slots[idx].Error = err.Error()
		proj.Slots[idx].ErrorCode = "COMMERCE_LONG_IMAGE_FAILED"
		proj.Slots[idx].Retryable = &retryTrue
		proj.Slots[idx].RetryCount++
	} else {
		proj.Slots[idx].Status = queue.StatusCompleted
		proj.Slots[idx].AssetID = saved.ID
		proj.Slots[idx].AssetURL = fmt.Sprintf("/api/v1/assets/%s/download?inline=1", saved.ID)
	}
	doneNow := int(completedCount.Add(1))
	proj.CategoryProgress = summarizeCategoryProgress(proj.Slots)
	proj.UpdatedAt = time.Now()
	_ = saveEcommerceProject(context.WithoutCancel(ctx), d, userID, proj, false)
	prog := (doneNow * 95) / max(1, totalRun)
	updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, prog, doneNow, totalRun,
		fmt.Sprintf("电商超长图拼合进度 %d/%d（%s）", doneNow, totalRun, slotCopy.Title), "", "",
		map[string]any{"project_id": proj.ID, "category_progress": proj.CategoryProgress})
}

func applyEcommerceDeliveryPad(ctx context.Context, d *common.Deps, srcBytes []byte, disclosure string) ([]byte, error) {
	if d == nil || d.Media == nil {
		return fallbackPadPNG1080x1440(srcBytes)
	}
	tmpDir, err := os.MkdirTemp("", "opc_ecom_pad_*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)
	inPath := filepath.Join(tmpDir, "input.png")
	outPath := filepath.Join(tmpDir, "delivery_1080x1440.png")
	if err := os.WriteFile(inPath, srcBytes, 0o600); err != nil {
		return nil, err
	}
	_, err = d.Media.EcommerceDeliveryPad(ctx, map[string]any{
		"input_path":  inPath,
		"output_path": outPath,
		"width":       1080,
		"height":      1440,
		"blur_sigma":  28.0,
		"disclosure":  disclosure,
	})
	if err != nil {
		if strings.Contains(err.Error(), "返回错误 404") {
			return fallbackPadPNG1080x1440(srcBytes)
		}
		return nil, fmt.Errorf("3:4 交付图模糊延展失败: %w", err)
	}
	outBytes, rErr := os.ReadFile(outPath)
	if rErr != nil || len(outBytes) == 0 {
		return nil, fmt.Errorf("读取 3:4 交付图产物失败: %w", rErr)
	}
	return outBytes, nil
}

func collectEcommerceSlotImages(ctx context.Context, d *common.Deps, wsID string, slots []ecommerceSlot, category string) []map[string]any {
	out := make([]map[string]any, 0, 9)
	catIdx := 0
	for _, s := range slots {
		if s.Category != category || s.Status != queue.StatusCompleted || s.AssetID == "" {
			continue
		}
		catIdx++
		absPath, _, _, err := resolveAssetRecord(ctx, d, wsID, s.AssetID)
		if err != nil || absPath == "" {
			continue
		}
		label := s.VariantLabel
		if label == "" {
			label = s.Title
		}
		out = append(out, map[string]any{
			"path":     absPath,
			"index":    catIdx,
			"label":    label,
			"brief":    s.VisualBrief,
			"category": category,
		})
	}
	return out
}

func composeEcommerceLongImageAsset(ctx context.Context, d *common.Deps, wsID string, proj *ecommerceProjectView, slot ecommerceSlot) ([]byte, error) {
	mainImgs := collectEcommerceSlotImages(ctx, d, wsID, proj.Slots, "main")
	detailImgs := collectEcommerceSlotImages(ctx, d, wsID, proj.Slots, "detail")
	if len(mainImgs) == 0 || len(detailImgs) == 0 {
		return nil, errors.New("至少需要一张已完成主图和一张已完成详情页才能组合超长图")
	}
	layout := strings.ToLower(strings.TrimSpace(slot.Channel))
	if layout != "xiaohongshu" {
		layout = "wechat"
	}
	if d == nil || d.Media == nil {
		return nil, errors.New("媒体侧车服务未配置或不可用，无法拼合电商超长图")
	}
	tmpDir, err := os.MkdirTemp("", "opc_ecom_long_*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)
	outPath := filepath.Join(tmpDir, layout+"_long_1080.png")

	masterPath := ""
	if proj.MasterAssetID != "" {
		if p, _, _, rErr := resolveAssetRecord(ctx, d, wsID, proj.MasterAssetID); rErr == nil {
			masterPath = p
		}
	}
	plat, _ := findEcommercePlatform(proj.PlatformTemplate)
	copyRes := organizeCommerceCopyData(ecommerceCopyInput{
		ProductName: proj.ProductName, CoreSellingPoints: proj.CoreSelling, TargetAudience: proj.TargetAudience,
		ProductIntroduction: proj.CopyIntro, DetailedDescription: proj.CopyDetail, Specifications: proj.CopySpecs,
		PlatformLabel: plat.Name,
	}, nil, "确定性安全文案整理器", false, false, nil)

	payload := map[string]any{
		"layout":            layout,
		"output_path":       outPath,
		"product_name":      proj.ProductName,
		"master_image_path": masterPath,
		"selling_points":    proj.CoreSelling,
		"main_images":       mainImgs,
		"detail_images":     detailImgs,
		"intro":             copyRes["intro"],
		"details":           copyRes["details"],
		"specs":             copyRes["specs"],
		"audience":          proj.TargetAudience,
		"copy_sections":     copyRes["sections"],
	}
	if _, err := d.Media.EcommerceLongImage(ctx, payload); err != nil {
		return nil, fmt.Errorf("电商超长图拼合失败: %w", err)
	}
	outBytes, rErr := os.ReadFile(outPath)
	if rErr != nil || len(outBytes) == 0 {
		return nil, fmt.Errorf("读取超长图产物失败: %w", rErr)
	}
	return outBytes, nil
}

func fallbackPadPNG1080x1440(srcBytes []byte) ([]byte, error) {
	dst := image.NewRGBA(image.Rect(0, 0, 1080, 1440))
	draw.Draw(dst, dst.Bounds(), &image.Uniform{C: color.RGBA{R: 245, G: 246, B: 248, A: 255}}, image.Point{}, draw.Src)
	if img, _, err := image.Decode(bytes.NewReader(srcBytes)); err == nil {
		b := img.Bounds()
		ox := max(0, (1080-b.Dx())/2)
		oy := max(0, (1440-b.Dy())/2)
		draw.Draw(dst, image.Rect(ox, oy, min(1080, ox+b.Dx()), min(1440, oy+b.Dy())), img, b.Min, draw.Over)
	}
	var out bytes.Buffer
	if err := png.Encode(&out, dst); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func saveEcommerceProject(ctx context.Context, d *common.Deps, userID string, proj *ecommerceProjectView, isInsert bool) error {
	if !hasDB(d) {
		memEcomStore.Lock()
		memEcomStore.items[proj.ID] = cloneEcommerceProject(proj)
		memEcomStore.Unlock()
		return nil
	}
	slotsJSON, _ := json.Marshal(proj.Slots)
	ovMap := proj.SlotOverrides
	if ovMap == nil {
		ovMap = map[string]ecommerceSlotOverride{}
	}
	overridesJSON, _ := json.Marshal(ovMap)
	if isInsert {
		_, err := d.DB.Pool.Exec(ctx, `
			INSERT INTO ecommerce_projects(
				id, workspace_id, user_id, master_asset_id, product_name, platform_template, delivery_tier,
				core_selling_points, target_audience, style_notes, copy_intro, copy_detail, copy_specs,
				status, slots, product_sha256, client_request_id, slot_overrides,
				started_at, finished_at, active_duration_ms
			) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15::jsonb,$16,$17,$18::jsonb,$19,$20,$21)
		`, proj.ID, proj.WorkspaceID, userID, nullableStr(proj.MasterAssetID), proj.ProductName, proj.PlatformTemplate, proj.DeliveryTier,
			proj.CoreSelling, proj.TargetAudience, proj.StyleNotes, proj.CopyIntro, proj.CopyDetail, proj.CopySpecs,
			proj.Status, string(slotsJSON), proj.ProductSHA256, proj.ClientRequestID, string(overridesJSON),
			proj.StartedAt, proj.FinishedAt, proj.ActiveDurationMs)
		return err
	}
	_, err := d.DB.Pool.Exec(ctx, `
		UPDATE ecommerce_projects
		SET status=$2, slots=$3::jsonb, slot_overrides=$4::jsonb,
		    started_at=COALESCE($5, started_at), finished_at=$6, active_duration_ms=$7, updated_at=NOW()
		WHERE id=$1
	`, proj.ID, proj.Status, string(slotsJSON), string(overridesJSON), proj.StartedAt, proj.FinishedAt, proj.ActiveDurationMs)
	return err
}

func nullableStr(s string) *string {
	t := strings.TrimSpace(s)
	if t == "" {
		return nil
	}
	return &t
}

func loadEcommerceProject(ctx context.Context, d *common.Deps, wsID, projID string) (*ecommerceProjectView, error) {
	if !hasDB(d) {
		memEcomStore.RLock()
		p, ok := memEcomStore.items[projID]
		memEcomStore.RUnlock()
		if !ok || p.WorkspaceID != wsID {
			return nil, fmt.Errorf("电商项目不存在")
		}
		cp := cloneEcommerceProject(p)
		cp.CategoryProgress = summarizeCategoryProgress(cp.Slots)
		cp.GenerationDurationMs = cp.ActiveDurationMs
		return cp, nil
	}
	var p ecommerceProjectView
	var masterPtr *string
	var slotsRaw, ovRaw []byte
	err := d.DB.Pool.QueryRow(ctx, `
		SELECT id, workspace_id, master_asset_id, product_name, platform_template, delivery_tier,
		       core_selling_points, target_audience, style_notes, copy_intro, copy_detail, copy_specs,
		       status, slots, COALESCE(product_sha256,''), COALESCE(client_request_id,''), COALESCE(slot_overrides,'{}'::jsonb),
		       started_at, finished_at, COALESCE(active_duration_ms, 0), created_at, updated_at
		FROM ecommerce_projects WHERE id=$1 AND workspace_id=$2
	`, projID, wsID).Scan(&p.ID, &p.WorkspaceID, &masterPtr, &p.ProductName, &p.PlatformTemplate, &p.DeliveryTier,
		&p.CoreSelling, &p.TargetAudience, &p.StyleNotes, &p.CopyIntro, &p.CopyDetail, &p.CopySpecs,
		&p.Status, &slotsRaw, &p.ProductSHA256, &p.ClientRequestID, &ovRaw,
		&p.StartedAt, &p.FinishedAt, &p.ActiveDurationMs, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return nil, err
	}
	if masterPtr != nil {
		p.MasterAssetID = *masterPtr
	}
	_ = json.Unmarshal(slotsRaw, &p.Slots)
	_ = json.Unmarshal(ovRaw, &p.SlotOverrides)
	if p.SlotOverrides == nil {
		p.SlotOverrides = map[string]ecommerceSlotOverride{}
	}
	p.CategoryProgress = summarizeCategoryProgress(p.Slots)
	p.GenerationDurationMs = p.ActiveDurationMs
	return &p, nil
}
