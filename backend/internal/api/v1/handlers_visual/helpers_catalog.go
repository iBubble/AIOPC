package handlers_visual

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/srvor"
)

// loraCatalogFile 对应 assets/catalog/lora_catalog.json 的完整结构。
type loraCatalogFile struct {
	SchemaVersion      string           `json:"schema_version"`
	GeneratedAt        string           `json:"generated_at"`
	SourceGrounding    string           `json:"source_grounding"`
	Summary            map[string]any   `json:"summary"`
	PeftLoRAs          []loraCatalogRow `json:"peft_loras"`
	TurboAccelerators  []map[string]any `json:"turbo_accelerators"`
	OpenSourceModels   []map[string]any `json:"open_source_models"`
	OpenMotionDatasets []map[string]any `json:"open_motion_datasets"`
}

type loraCatalogRow struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	DisplayName      string   `json:"display_name"`
	Engine           string   `json:"engine"`
	Target           string   `json:"target"`
	Category         string   `json:"category"`
	LocalPath        string   `json:"local_path"`
	DefaultScale     float64  `json:"default_scale"`
	MinScale         float64  `json:"min_scale"`
	MaxScale         float64  `json:"max_scale"`
	RecommendedSteps int      `json:"recommended_steps"`
	Tasks            []string `json:"tasks"`
	SizeMB           float64  `json:"size_mb"`
	Verified         bool     `json:"verified"`
	VerifyNote       string   `json:"verify_note"`
	DescriptionZH    string   `json:"description_zh"`
	TriggerPrompts   []string `json:"trigger_prompts"`
	RecommendedUse   string   `json:"recommended_use"`
	SourceURL        string   `json:"source_url"`
}

func resolveAssetsRoot(d *common.Deps) string {
	candidates := []string{}
	if d != nil && d.Config != nil && strings.TrimSpace(d.Config.AssetsDir) != "" {
		candidates = append(candidates, d.Config.AssetsDir)
	}
	candidates = append(candidates,
		"../assets",
		"assets",
		"/Users/gemini/Projects/Own/OPC/assets",
		"/mnt/data/opc/assets",
	)
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && st.IsDir() {
			return c
		}
	}
	if len(candidates) > 0 {
		return candidates[0]
	}
	return "../assets"
}

func resolveProjectRoot(d *common.Deps) string {
	assetsRoot := resolveAssetsRoot(d)
	absAssets, err := filepath.Abs(assetsRoot)
	if err == nil {
		return filepath.Dir(absAssets)
	}
	return ".."
}

func loadLoRACatalog(d *common.Deps) (*loraCatalogFile, error) {
	path := filepath.Join(resolveAssetsRoot(d), "catalog", "lora_catalog.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取 LoRA 目录文件失败 (%s): %w", path, err)
	}
	var cat loraCatalogFile
	if err := json.Unmarshal(raw, &cat); err != nil {
		return nil, fmt.Errorf("解析 LoRA 目录 JSON 失败: %w", err)
	}
	return &cat, nil
}

// resolveLoRAConfig 根据 ID 或名称从已实测目录查找 LoRA 并校验目标引擎兼容性。
func resolveLoRAConfig(d *common.Deps, idOrName, expectedTarget string, customScale *float64) (*srvor.LoRAConfig, *loraCatalogRow, error) {
	key := strings.TrimSpace(idOrName)
	if key == "" {
		return nil, nil, nil
	}
	cat, err := loadLoRACatalog(d)
	if err != nil {
		return nil, nil, err
	}
	for i := range cat.PeftLoRAs {
		row := &cat.PeftLoRAs[i]
		if !strings.EqualFold(row.ID, key) && !strings.EqualFold(row.Name, key) {
			continue
		}
		if expectedTarget != "" && !strings.EqualFold(row.Target, expectedTarget) {
			return nil, nil, fmt.Errorf("LoRA %s 属于 %s 引擎，不适用于当前 %s 通道", row.ID, row.Target, expectedTarget)
		}
		scale := row.DefaultScale
		if customScale != nil {
			scale = *customScale
		}
		if scale < row.MinScale {
			scale = row.MinScale
		}
		if row.MaxScale > 0 && scale > row.MaxScale {
			scale = row.MaxScale
		}
		return &srvor.LoRAConfig{
			Name:      row.Name,
			LocalPath: row.LocalPath,
			Scale:     scale,
		}, row, nil
	}
	return nil, nil, fmt.Errorf("未在实测 LoRA 目录中找到: %s", key)
}

// loadExternalProvider 从工作空间 provider_configs 读取并解密指定外部模型卡片配置。
func loadExternalProvider(ctx context.Context, d *common.Deps, wsID, cardType string) (*srvor.ExternalProvider, bool, error) {
	if !hasDB(d) {
		return nil, false, nil
	}
	var baseURL, modelID, protocol, encKey string
	var enabled bool
	err := d.DB.Pool.QueryRow(ctx, `
		SELECT base_url, model_id, protocol, api_key_encrypted, enabled
		FROM provider_configs
		WHERE workspace_id=$1 AND card_type=$2
	`, wsID, cardType).Scan(&baseURL, &modelID, &protocol, &encKey, &enabled)
	if err != nil {
		return nil, false, nil
	}
	if !enabled || strings.TrimSpace(baseURL) == "" {
		return nil, false, nil
	}
	apiKey := ""
	if encKey != "" && d.Cipher != nil {
		dec, decErr := d.Cipher.Decrypt(encKey)
		if decErr != nil {
			return nil, false, fmt.Errorf("解密外部渠道 %s API Key 失败: %w", cardType, decErr)
		}
		apiKey = dec
	}
	return &srvor.ExternalProvider{
		CardType: cardType,
		BaseURL:  strings.TrimRight(baseURL, "/"),
		APIKey:   apiKey,
		ModelID:  modelID,
		Protocol: protocol,
	}, true, nil
}

func toInt(v any) int {
	switch x := v.(type) {
	case int:
		return x
	case int64:
		return int(x)
	case float64:
		return int(x)
	case string:
		n, _ := strconv.Atoi(strings.TrimSpace(x))
		return n
	default:
		return 0
	}
}

func toFloat(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int:
		return float64(x)
	case int64:
		return float64(x)
	case string:
		f, _ := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f
	default:
		return 0
	}
}
