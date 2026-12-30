package common

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"strings"
	"sync"
	"time"
)

// ReferenceGallerySettings 控制前台 4,070 角色参考图库的可见性与敏感内容过滤策略。
type ReferenceGallerySettings struct {
	Enabled       bool `json:"enabled"`
	HideSensitive bool `json:"hide_sensitive"`
}

// ReferenceGalleryItemGovernance 记录单个参考图库条目的后台治理覆写（启停开关、敏感标记）。
type ReferenceGalleryItemGovernance struct {
	Enabled   *bool  `json:"enabled,omitempty"`
	NsfwFlag  *bool  `json:"nsfw_flag,omitempty"`
	UpdatedAt string `json:"updated_at,omitempty"`
}

const (
	SettingKeyReferenceGallery          = "reference_gallery"
	SettingKeyReferenceGalleryOverrides = "reference_gallery_overrides"
)

var (
	memGalleryMu        sync.RWMutex
	memGallerySettings  = DefaultReferenceGallerySettings()
	memGalleryOverrides = map[string]ReferenceGalleryItemGovernance{}
)

// DefaultReferenceGallerySettings 返回默认参考图库策略（默认开启展示并屏蔽敏感项）。
func DefaultReferenceGallerySettings() ReferenceGallerySettings {
	return ReferenceGallerySettings{
		Enabled:       true,
		HideSensitive: true,
	}
}

// SaveReferenceGallerySettingsMem 在无数据库测试模式下同步内存配置。
func SaveReferenceGallerySettingsMem(s ReferenceGallerySettings) {
	memGalleryMu.Lock()
	memGallerySettings = s
	memGalleryMu.Unlock()
}

// ResetReferenceGalleryMemForTest 重置内存态配置与条目覆写，仅用于单元测试隔离。
func ResetReferenceGalleryMemForTest() {
	memGalleryMu.Lock()
	memGallerySettings = DefaultReferenceGallerySettings()
	memGalleryOverrides = map[string]ReferenceGalleryItemGovernance{}
	memGalleryMu.Unlock()
}

// LoadReferenceGallerySettings 读取 4,070 参考图库开关配置（默认 enabled=true, hide_sensitive=true）。
func LoadReferenceGallerySettings(ctx context.Context, d *Deps) ReferenceGallerySettings {
	res := DefaultReferenceGallerySettings()
	if d == nil || d.DB == nil || d.DB.Pool == nil {
		memGalleryMu.RLock()
		res = memGallerySettings
		memGalleryMu.RUnlock()
		return res
	}
	var raw []byte
	if err := d.DB.Pool.QueryRow(ctx, `SELECT value FROM system_settings WHERE key=$1`, SettingKeyReferenceGallery).Scan(&raw); err != nil {
		return res
	}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &res)
	}
	return res
}

// SaveReferenceGallerySettings 持久化参考图库全局开关配置。
func SaveReferenceGallerySettings(ctx context.Context, d *Deps, s ReferenceGallerySettings) error {
	if d == nil || d.DB == nil || d.DB.Pool == nil {
		SaveReferenceGallerySettingsMem(s)
		return nil
	}
	raw, err := json.Marshal(s)
	if err != nil {
		return err
	}
	_, err = d.DB.Pool.Exec(ctx, `
		INSERT INTO system_settings(key, value, description, updated_at)
		VALUES($1, $2::jsonb, '4,070 角色参考图库全局开关与敏感过滤策略', NOW())
		ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value, updated_at=NOW()
	`, SettingKeyReferenceGallery, string(raw))
	return err
}

// LoadReferenceGalleryOverrides 加载 4,070 参考图库单条治理覆写映射（enabled / nsfw_flag）。
func LoadReferenceGalleryOverrides(ctx context.Context, d *Deps) map[string]ReferenceGalleryItemGovernance {
	if d == nil || d.DB == nil || d.DB.Pool == nil {
		memGalleryMu.RLock()
		out := maps.Clone(memGalleryOverrides)
		memGalleryMu.RUnlock()
		if out == nil {
			return map[string]ReferenceGalleryItemGovernance{}
		}
		return out
	}
	var raw []byte
	if err := d.DB.Pool.QueryRow(ctx, `SELECT value FROM system_settings WHERE key=$1`, SettingKeyReferenceGalleryOverrides).Scan(&raw); err != nil {
		return map[string]ReferenceGalleryItemGovernance{}
	}
	out := map[string]ReferenceGalleryItemGovernance{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &out)
	}
	return out
}

// UpsertReferenceGalleryOverride 更新单个参考图库条目的启停状态或敏感标记。
func UpsertReferenceGalleryOverride(ctx context.Context, d *Deps, itemID string, enabled, nsfwFlag *bool) (ReferenceGalleryItemGovernance, error) {
	resMap, err := UpsertReferenceGalleryOverridesBatch(ctx, d, []string{itemID}, enabled, nsfwFlag)
	if err != nil {
		return ReferenceGalleryItemGovernance{}, err
	}
	return resMap[strings.TrimSpace(itemID)], nil
}

// UpsertReferenceGalleryOverridesBatch 批量更新参考图库条目的启停状态或敏感标记，持久化至 system_settings。
func UpsertReferenceGalleryOverridesBatch(ctx context.Context, d *Deps, itemIDs []string, enabled, nsfwFlag *bool) (map[string]ReferenceGalleryItemGovernance, error) {
	if len(itemIDs) == 0 {
		return nil, errors.New("条目 ID 列表不能为空")
	}
	if enabled == nil && nsfwFlag == nil {
		return nil, errors.New("请至少提供 enabled 或 nsfw_flag 变更字段")
	}
	nowStr := time.Now().Format(time.RFC3339)
	applyChanges := func(m map[string]ReferenceGalleryItemGovernance) map[string]ReferenceGalleryItemGovernance {
		updated := make(map[string]ReferenceGalleryItemGovernance, len(itemIDs))
		for _, rawID := range itemIDs {
			id := strings.TrimSpace(rawID)
			if id == "" {
				continue
			}
			cur := m[id]
			if enabled != nil {
				v := *enabled
				cur.Enabled = &v
			}
			if nsfwFlag != nil {
				v := *nsfwFlag
				cur.NsfwFlag = &v
			}
			cur.UpdatedAt = nowStr
			m[id] = cur
			updated[id] = cur
		}
		return updated
	}

	if d == nil || d.DB == nil || d.DB.Pool == nil {
		memGalleryMu.Lock()
		if memGalleryOverrides == nil {
			memGalleryOverrides = map[string]ReferenceGalleryItemGovernance{}
		}
		updated := applyChanges(memGalleryOverrides)
		memGalleryMu.Unlock()
		return updated, nil
	}

	memGalleryMu.Lock()
	defer memGalleryMu.Unlock()
	curMap := map[string]ReferenceGalleryItemGovernance{}
	var raw []byte
	if err := d.DB.Pool.QueryRow(ctx, `SELECT value FROM system_settings WHERE key=$1`, SettingKeyReferenceGalleryOverrides).Scan(&raw); err == nil && len(raw) > 0 {
		_ = json.Unmarshal(raw, &curMap)
	}
	updated := applyChanges(curMap)
	encoded, err := json.Marshal(curMap)
	if err != nil {
		return nil, err
	}
	if _, err := d.DB.Pool.Exec(ctx, `
		INSERT INTO system_settings(key, value, description, updated_at)
		VALUES($1, $2::jsonb, '4,070 参考图库单条开关与敏感标记治理覆写', NOW())
		ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value, updated_at=NOW()
	`, SettingKeyReferenceGalleryOverrides, string(encoded)); err != nil {
		return nil, err
	}
	return updated, nil
}
