package handlers_visual

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/ai-opc/opc-server/internal/srvor"
	"github.com/go-chi/chi/v5"
)

func resolveEcommerceSlotIndex(slots []ecommerceSlot, slotKey string, reqIndex int, reqCategory string) int {
	key := strings.TrimSpace(slotKey)
	if key != "" {
		for i, s := range slots {
			if strings.EqualFold(s.SlotKey, key) || strings.EqualFold(s.VariantKey, key) {
				return i
			}
			if strings.EqualFold(fmt.Sprintf("%s_%d", s.Category, s.Index), key) {
				return i
			}
		}
		if num, err := strconv.Atoi(key); err == nil && num > 0 {
			for i, s := range slots {
				if s.Index == num {
					return i
				}
			}
		}
	}
	if reqIndex > 0 {
		for i, s := range slots {
			if s.Index == reqIndex && (reqCategory == "" || s.Category == reqCategory) {
				return i
			}
		}
	}
	return -1
}

func canonicalEcommerceSlotKey(s ecommerceSlot) string {
	if strings.TrimSpace(s.SlotKey) != "" {
		return s.SlotKey
	}
	if strings.TrimSpace(s.VariantKey) != "" {
		return s.VariantKey
	}
	return fmt.Sprintf("%s_%d", s.Category, s.Index)
}

func handleRegenerateEcommerceSlot(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		projID := strings.TrimSpace(chi.URLParam(r, "id"))
		slotKey := strings.TrimSpace(chi.URLParam(r, "slot_key"))
		proj, err := loadEcommerceProject(r.Context(), d, claims.WorkspaceID, projID)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "电商套图项目不存在")
			return
		}
		var req struct {
			Prompt       string `json:"prompt"`
			CustomPrompt string `json:"custom_prompt"`
			SlotIndex    int    `json:"slot_index"`
			Category     string `json:"category"`
			Sync         bool   `json:"sync"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		slotIdx := resolveEcommerceSlotIndex(proj.Slots, slotKey, req.SlotIndex, strings.TrimSpace(req.Category))
		if slotIdx < 0 {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "未找到指定的电商套图槽位")
			return
		}
		if proj.Slots[slotIdx].Status == queue.StatusRunning {
			common.Error(w, http.StatusConflict, common.CodeConflict, "该槽位正在生成中，请勿重复提交")
			return
		}
		customPrompt := strings.TrimSpace(req.CustomPrompt)
		if customPrompt == "" {
			customPrompt = strings.TrimSpace(req.Prompt)
		}
		finishRegenerateEcommerceSlot(w, r, d, claims, proj, slotIdx, customPrompt, req.Sync)
	}
}

func finishRegenerateEcommerceSlot(
	w http.ResponseWriter, r *http.Request, d *common.Deps, claims *security.Claims,
	proj *ecommerceProjectView, slotIdx int, customPrompt string, syncRun bool,
) {
	canonicalKey := canonicalEcommerceSlotKey(proj.Slots[slotIdx])
	proj.Slots[slotIdx].SlotKey = canonicalKey
	if customPrompt != "" {
		if proj.SlotOverrides == nil {
			proj.SlotOverrides = map[string]ecommerceSlotOverride{}
		}
		proj.SlotOverrides[canonicalKey] = ecommerceSlotOverride{
			SlotKey: canonicalKey, CustomPrompt: customPrompt, UpdatedAt: time.Now(), UpdatedBy: claims.UserID,
		}
		proj.Slots[slotIdx].CustomPrompt = customPrompt
		proj.Slots[slotIdx].Prompt = customPrompt
	}

	var masterPart srvor.FilePart
	if proj.Slots[slotIdx].Category != "long_poster" {
		part, _, err := loadAssetFilePart(r.Context(), d, claims.WorkspaceID, proj.MasterAssetID)
		if err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "加载商品母图失败: "+err.Error())
			return
		}
		masterPart = part
	}
	task, err := createAsyncTask(r.Context(), d, &queue.Task{
		WorkspaceID:     claims.WorkspaceID,
		UserID:          claims.UserID,
		Module:          "ecommerce",
		SubMode:         "slot_regenerate",
		Engine:          "srvor_local",
		PricingKey:      "ecommerce",
		PricingQuantity: 1,
		Title:           fmt.Sprintf("电商单槽重绘 · %s (%s)", proj.ProductName, proj.Slots[slotIdx].Title),
		SegTotal:        1,
		Stage:           "正在单张重绘指定槽位",
		ParamsSnapshot: map[string]any{
			"project_id": proj.ID, "slot_key": canonicalKey, "slot_index": proj.Slots[slotIdx].Index,
		},
	})
	if err != nil {
		common.WriteTaskCreateError(w, err)
		return
	}
	proj.Slots[slotIdx].Status = queue.StatusQueued
	proj.Slots[slotIdx].StartedAt = nil
	proj.Slots[slotIdx].FinishedAt = nil
	proj.Slots[slotIdx].GenerationDurationMs = 0
	proj.Slots[slotIdx].Error = ""
	proj.Slots[slotIdx].ErrorCode = ""
	proj.LastTaskID = task.ID
	if err := saveEcommerceProject(r.Context(), d, claims.UserID, proj, false); err != nil {
		common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
		return
	}
	if syncRun {
		cp := cloneEcommerceProject(proj)
		if err := executeEcommerceSlotBatch(r.Context(), d, claims.WorkspaceID, claims.UserID, task.ID, cp, masterPart, []int{slotIdx}); err != nil {
			common.Error(w, http.StatusBadGateway, common.CodeUpstream, err.Error())
			return
		}
		latest, _ := loadEcommerceProject(r.Context(), d, claims.WorkspaceID, proj.ID)
		if latest != nil {
			proj = latest
		}
		common.OK(w, map[string]any{
			"project": proj, "task_id": task.ID, "slot_key": canonicalKey,
			"slot": proj.Slots[slotIdx], "slot_overrides": proj.SlotOverrides,
		})
		return
	}
	launchEcommerceSlotIndices(d, claims.WorkspaceID, claims.UserID, task.ID, proj, masterPart, []int{slotIdx})
	common.OK(w, map[string]any{
		"project": proj, "task_id": task.ID, "slot_key": canonicalKey,
		"slot": proj.Slots[slotIdx], "slot_overrides": proj.SlotOverrides,
	})
}
