package handlers_visual

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
)

var memTaskPayloadStore = struct {
	sync.RWMutex
	items map[string]map[string]any
}{items: map[string]map[string]any{}}

func saveMemTaskResultPayload(wsID, taskID string, result map[string]any) {
	if taskID == "" || wsID == "" || len(result) == 0 {
		return
	}
	raw, err := json.Marshal(result)
	if err != nil {
		return
	}
	var cp map[string]any
	if json.Unmarshal(raw, &cp) != nil {
		return
	}
	memTaskPayloadStore.Lock()
	memTaskPayloadStore.items[wsID+"::"+taskID] = cp
	memTaskPayloadStore.Unlock()
}

func loadTaskResultPayload(ctx context.Context, d *common.Deps, wsID, taskID string) map[string]any {
	if taskID == "" || wsID == "" {
		return nil
	}
	if !hasDB(d) {
		memTaskPayloadStore.RLock()
		cp := memTaskPayloadStore.items[wsID+"::"+taskID]
		memTaskPayloadStore.RUnlock()
		return cp
	}
	var raw []byte
	if err := d.DB.Pool.QueryRow(ctx, `
		SELECT result_payload FROM generation_tasks WHERE id=$1 AND workspace_id=$2
	`, taskID, wsID).Scan(&raw); err != nil || len(raw) == 0 {
		return nil
	}
	out := map[string]any{}
	if json.Unmarshal(raw, &out) != nil {
		return nil
	}
	return out
}

func loadExistingSavedAssets(ctx context.Context, d *common.Deps, wsID, taskID string) []*savedAsset {
	payload := loadTaskResultPayload(ctx, d, wsID, taskID)
	if len(payload) == 0 {
		return nil
	}
	rawList, ok := payload["assets"].([]any)
	if !ok || len(rawList) == 0 {
		return nil
	}
	out := make([]*savedAsset, 0, len(rawList))
	for _, raw := range rawList {
		m, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		aid, _ := m["id"].(string)
		if aid == "" {
			aid, _ = m["asset_id"].(string)
		}
		aid = strings.TrimSpace(aid)
		if aid == "" {
			continue
		}
		absPath, fname, _, err := resolveAssetRecord(ctx, d, wsID, aid)
		if err != nil || absPath == "" {
			continue
		}
		if fi, sErr := os.Stat(absPath); sErr != nil || fi.Size() <= 0 {
			continue
		}
		out = append(out, &savedAsset{
			ID:        aid,
			AssetType: "image",
			Filename:  fname,
			AbsPath:   absPath,
			SignedURL: fmt.Sprintf("/api/v1/assets/%s/download?inline=1", aid),
		})
	}
	return out
}

func loadExistingGridShots(ctx context.Context, d *common.Deps, wsID, taskID string) map[int]gridStoryboardShotMeta {
	out := map[int]gridStoryboardShotMeta{}
	payload := loadTaskResultPayload(ctx, d, wsID, taskID)
	if len(payload) == 0 {
		return out
	}
	rawList, ok := payload["shots"].([]any)
	if !ok {
		return out
	}
	b, err := json.Marshal(rawList)
	if err != nil {
		return out
	}
	var list []gridStoryboardShotMeta
	if json.Unmarshal(b, &list) != nil {
		return out
	}
	for _, item := range list {
		if item.Index <= 0 || strings.TrimSpace(item.AssetID) == "" {
			continue
		}
		absPath, _, _, rErr := resolveAssetRecord(ctx, d, wsID, item.AssetID)
		if rErr != nil || absPath == "" {
			continue
		}
		if fi, sErr := os.Stat(absPath); sErr != nil || fi.Size() <= 0 {
			continue
		}
		item.URL = fmt.Sprintf("/api/v1/assets/%s/download?inline=1", item.AssetID)
		out[item.Index] = item
	}
	return out
}

func scaledMultiSegmentTimeout(pendingUnits int, perUnit, minTimeout, maxTimeout time.Duration) time.Duration {
	if pendingUnits < 1 {
		pendingUnits = 1
	}
	d := time.Duration(pendingUnits) * perUnit
	if d < minTimeout {
		d = minTimeout
	}
	if maxTimeout > 0 && d > maxTimeout {
		d = maxTimeout
	}
	return d
}

// memGridTaskRecord 保存单段重生成与重拼所需的任务参数快照与产物状态。
type memGridTaskRecord struct {
	ID             string
	WorkspaceID    string
	UserID         string
	SubMode        string
	Status         string
	Title          string
	OutputAssetID  string
	ParamsSnapshot map[string]any
	ResultPayload  map[string]any
}

var memTaskMetaStore = struct {
	sync.RWMutex
	items map[string]*memGridTaskRecord
}{items: map[string]*memGridTaskRecord{}}

func cloneJSONMap(src map[string]any) map[string]any {
	out := map[string]any{}
	if len(src) == 0 {
		return out
	}
	raw, err := json.Marshal(src)
	if err != nil {
		return out
	}
	_ = json.Unmarshal(raw, &out)
	return out
}

func saveMemTaskMeta(wsID, taskID, userID, subMode, status, title, outAssetID string, params map[string]any) {
	if wsID == "" || taskID == "" {
		return
	}
	memTaskMetaStore.Lock()
	defer memTaskMetaStore.Unlock()
	memTaskMetaStore.items[wsID+"::"+taskID] = &memGridTaskRecord{
		ID: taskID, WorkspaceID: wsID, UserID: userID, SubMode: subMode,
		Status: status, Title: title, OutputAssetID: outAssetID, ParamsSnapshot: cloneJSONMap(params),
	}
}

func updateMemTaskMetaStatus(wsID, taskID, status, outAssetID string) {
	if wsID == "" || taskID == "" {
		return
	}
	memTaskMetaStore.Lock()
	defer memTaskMetaStore.Unlock()
	rec, ok := memTaskMetaStore.items[wsID+"::"+taskID]
	if !ok {
		return
	}
	if status != "" {
		rec.Status = status
	}
	if outAssetID != "" {
		rec.OutputAssetID = outAssetID
	}
}

func loadGridComposeTaskRecord(ctx context.Context, d *common.Deps, wsID, taskID string) (*memGridTaskRecord, error) {
	if strings.TrimSpace(taskID) == "" || strings.TrimSpace(wsID) == "" {
		return nil, fmt.Errorf("任务 ID 不能为空")
	}
	var rec memGridTaskRecord
	rec.ID, rec.WorkspaceID = taskID, wsID
	if !hasDB(d) {
		memTaskMetaStore.RLock()
		hit := memTaskMetaStore.items[wsID+"::"+taskID]
		memTaskMetaStore.RUnlock()
		if hit == nil {
			return nil, fmt.Errorf("未找到目标视频任务 %s", taskID)
		}
		rec = *hit
		rec.ParamsSnapshot = cloneJSONMap(hit.ParamsSnapshot)
		rec.ResultPayload = cloneJSONMap(loadTaskResultPayload(ctx, d, wsID, taskID))
	} else {
		var pRaw, rRaw []byte
		err := d.DB.Pool.QueryRow(ctx, `
			SELECT user_id, sub_mode, status, COALESCE(title,''), COALESCE(output_asset_id,''),
			       COALESCE(params_snapshot,'{}'::jsonb), COALESCE(result_payload,'{}'::jsonb)
			FROM generation_tasks WHERE id=$1 AND workspace_id=$2
		`, taskID, wsID).Scan(&rec.UserID, &rec.SubMode, &rec.Status, &rec.Title, &rec.OutputAssetID, &pRaw, &rRaw)
		if err != nil {
			return nil, fmt.Errorf("未找到当前工作空间视频任务 %s", taskID)
		}
		rec.ParamsSnapshot, rec.ResultPayload = map[string]any{}, map[string]any{}
		_ = json.Unmarshal(pRaw, &rec.ParamsSnapshot)
		_ = json.Unmarshal(rRaw, &rec.ResultPayload)
	}
	if rec.SubMode != "grid_storyboard_compose" {
		return nil, fmt.Errorf("仅宫格分镜完整成片任务支持分段重生成与重新成片")
	}
	return &rec, nil
}

func updateTaskParamsAndResult(ctx context.Context, d *common.Deps, wsID, taskID string, params, result map[string]any, outputAssetID string) error {
	pMap, rMap := cloneJSONMap(params), cloneJSONMap(result)
	if !hasDB(d) {
		memTaskMetaStore.Lock()
		if rec, ok := memTaskMetaStore.items[wsID+"::"+taskID]; ok {
			rec.ParamsSnapshot = pMap
			if outputAssetID != "" {
				rec.OutputAssetID = outputAssetID
			}
		}
		memTaskMetaStore.Unlock()
		saveMemTaskResultPayload(wsID, taskID, rMap)
		return nil
	}
	pBytes, _ := json.Marshal(pMap)
	rBytes, _ := json.Marshal(rMap)
	_, err := d.DB.Pool.Exec(ctx, `
		UPDATE generation_tasks
		SET params_snapshot=$3::jsonb, result_payload=$4::jsonb,
		    output_asset_id=COALESCE(NULLIF($5::text,''), output_asset_id), updated_at=NOW()
		WHERE id=$1 AND workspace_id=$2
	`, taskID, wsID, string(pBytes), string(rBytes), strings.TrimSpace(outputAssetID))
	return err
}
