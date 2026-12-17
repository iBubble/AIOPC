package handlers_visual

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/srvor"
)

func launchEcommerceSlots(d *common.Deps, wsID, userID, taskID string, projSnapshot *ecommerceProjectView, masterPart srvor.FilePart, onlyFailed bool) {
	// 深拷贝项目快照供后台协程独占修改，避免与 HTTP 响应 JSON 序列化产生数据竞争
	cp := *projSnapshot
	cp.Slots = append([]ecommerceSlot(nil), projSnapshot.Slots...)
	proj := &cp
	launchTaskRunner(d, wsID, taskID, 60*time.Minute, func(ctx context.Context) error {
		indices := make([]int, 0, len(proj.Slots))
		for i := range proj.Slots {
			if onlyFailed && proj.Slots[i].Status != queue.StatusFailed {
				continue
			}
			if !onlyFailed && proj.Slots[i].Status == queue.StatusCompleted {
				continue
			}
			proj.Slots[i].Status = queue.StatusQueued
			proj.Slots[i].Error = ""
			indices = append(indices, i)
		}
		if len(indices) == 0 {
			return nil
		}
		proj.Status = queue.StatusRunning
		proj.CategoryProgress = summarizeCategoryProgress(proj.Slots)
		_ = saveEcommerceProject(ctx, d, userID, proj, false)

		var mu sync.Mutex
		sem := make(chan struct{}, 2) // 限并发为 2 保护 NPU 5 显存稳定
		var wg sync.WaitGroup
		completedCount := 0
		for _, slotIdx := range indices {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				select {
				case sem <- struct{}{}:
					defer func() { <-sem }()
				case <-ctx.Done():
					return
				}
				mu.Lock()
				proj.Slots[idx].Status = queue.StatusRunning
				slotCopy := proj.Slots[idx]
				mu.Unlock()

				resp, err := d.SRVOR.EditQwenImage(ctx, srvor.QwenEditRequest{
					Prompt: slotCopy.Prompt,
					Images: []srvor.FilePart{masterPart},
					Size:   slotCopy.Size,
					N:      1,
				})
				var rawBytes []byte
				if err == nil {
					rawBytes, err = extractFirstImageBytes(ctx, resp)
				}
				var saved *savedAsset
				if err == nil {
					fname := fmt.Sprintf("%02d_%s.png", slotCopy.Index, slotCopy.Title)
					saved, err = saveAndRegisterAsset(ctx, d, wsID, userID, "image", "ecommerce", fname, "image/png", proj.ID, slotCopy.Category, rawBytes, map[string]any{
						"project_id": proj.ID, "slot_index": slotCopy.Index, "title": slotCopy.Title, "dir_name": slotCopy.DirName,
					})
				}

				mu.Lock()
				if err != nil {
					proj.Slots[idx].Status = queue.StatusFailed
					proj.Slots[idx].Error = err.Error()
					proj.Slots[idx].RetryCount++
				} else {
					proj.Slots[idx].Status = queue.StatusCompleted
					proj.Slots[idx].AssetID = saved.ID
					// 使用永久稳定的资产鉴权代理 URL，替代 24h 过期的临时签名直链
					proj.Slots[idx].AssetURL = fmt.Sprintf("/api/v1/assets/%s/download?inline=1", saved.ID)
				}
				completedCount++
				doneNow := completedCount
				proj.CategoryProgress = summarizeCategoryProgress(proj.Slots)
				proj.UpdatedAt = time.Now()
				_ = saveEcommerceProject(ctx, d, userID, proj, false)
				prog := (doneNow * 95) / len(indices)
				catSnap := proj.CategoryProgress
				mu.Unlock()

				updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, prog, doneNow, len(indices),
					fmt.Sprintf("电商套图进度 %d/%d（%s）", doneNow, len(indices), slotCopy.Title), "", "",
					map[string]any{"project_id": proj.ID, "category_progress": catSnap})
			}(slotIdx)
		}
		wg.Wait()

		failed := 0
		firstAsset := ""
		for _, s := range proj.Slots {
			if s.Status == queue.StatusFailed {
				failed++
			}
			if firstAsset == "" && s.AssetID != "" {
				firstAsset = s.AssetID
			}
		}
		proj.CategoryProgress = summarizeCategoryProgress(proj.Slots)
		if failed > 0 && firstAsset == "" {
			proj.Status = queue.StatusFailed
			_ = saveEcommerceProject(ctx, d, userID, proj, false)
			return fmt.Errorf("电商套图全部失败 (%d 张)", failed)
		}
		proj.Status = queue.StatusCompleted
		if failed > 0 {
			proj.Status = "partial_completed"
		}
		_ = saveEcommerceProject(ctx, d, userID, proj, false)
		updateTaskProgress(ctx, d, wsID, taskID, queue.StatusCompleted, 100, len(proj.Slots), len(proj.Slots),
			fmt.Sprintf("电商套图完成（成功 %d，失败 %d）", len(proj.Slots)-failed, failed), "", firstAsset,
			map[string]any{"project_id": proj.ID, "category_progress": proj.CategoryProgress, "failed_count": failed})
		return nil
	})
}

func saveEcommerceProject(ctx context.Context, d *common.Deps, userID string, proj *ecommerceProjectView, isInsert bool) error {
	if !hasDB(d) {
		memEcomStore.Lock()
		cp := *proj
		cp.Slots = append([]ecommerceSlot(nil), proj.Slots...)
		memEcomStore.items[proj.ID] = &cp
		memEcomStore.Unlock()
		return nil
	}
	slotsJSON, _ := json.Marshal(proj.Slots)
	if isInsert {
		_, err := d.DB.Pool.Exec(ctx, `
			INSERT INTO ecommerce_projects(
				id, workspace_id, user_id, master_asset_id, product_name, platform_template, delivery_tier,
				core_selling_points, target_audience, style_notes, copy_intro, copy_detail, copy_specs, status, slots
			) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15::jsonb)
		`, proj.ID, proj.WorkspaceID, userID, nullableStr(proj.MasterAssetID), proj.ProductName, proj.PlatformTemplate, proj.DeliveryTier,
			proj.CoreSelling, proj.TargetAudience, proj.StyleNotes, proj.CopyIntro, proj.CopyDetail, proj.CopySpecs, proj.Status, string(slotsJSON))
		return err
	}
	_, err := d.DB.Pool.Exec(ctx, `
		UPDATE ecommerce_projects SET status=$2, slots=$3::jsonb, updated_at=NOW() WHERE id=$1
	`, proj.ID, proj.Status, string(slotsJSON))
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
		cp := *p
		cp.Slots = append([]ecommerceSlot(nil), p.Slots...)
		cp.CategoryProgress = summarizeCategoryProgress(cp.Slots)
		return &cp, nil
	}
	var p ecommerceProjectView
	var masterPtr *string
	var slotsRaw []byte
	err := d.DB.Pool.QueryRow(ctx, `
		SELECT id, workspace_id, master_asset_id, product_name, platform_template, delivery_tier,
		       core_selling_points, target_audience, style_notes, copy_intro, copy_detail, copy_specs,
		       status, slots, created_at, updated_at
		FROM ecommerce_projects WHERE id=$1 AND workspace_id=$2
	`, projID, wsID).Scan(&p.ID, &p.WorkspaceID, &masterPtr, &p.ProductName, &p.PlatformTemplate, &p.DeliveryTier,
		&p.CoreSelling, &p.TargetAudience, &p.StyleNotes, &p.CopyIntro, &p.CopyDetail, &p.CopySpecs,
		&p.Status, &slotsRaw, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return nil, err
	}
	if masterPtr != nil {
		p.MasterAssetID = *masterPtr
	}
	_ = json.Unmarshal(slotsRaw, &p.Slots)
	p.CategoryProgress = summarizeCategoryProgress(p.Slots)
	return &p, nil
}
