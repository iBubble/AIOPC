package handlers_avatar_audio

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ai-opc/opc-server/internal/srvor"
)

// resolveAvatarImage 统一按 asset_id / public avatar_id / custom role_id 解析人像物理路径与字节。
func (h *Handler) resolveAvatarImage(ctx context.Context, wsID, imageAssetID, avatarID, roleID string) (filename, absPath string, data []byte, err error) {
	if strings.TrimSpace(imageAssetID) != "" {
		a, aErr := h.loadAsset(ctx, wsID, imageAssetID)
		if aErr != nil {
			return "", "", nil, aErr
		}
		b, rErr := os.ReadFile(a.AbsPath)
		if rErr != nil {
			return "", "", nil, fmt.Errorf("读取人像素材失败: %w", rErr)
		}
		return a.Filename, a.AbsPath, b, nil
	}
	if strings.TrimSpace(roleID) != "" && h.hasDB() {
		var imgPath, assetID string
		qErr := h.d.DB.Pool.QueryRow(ctx, `
			SELECT COALESCE(image_path,''), COALESCE(asset_id,'') FROM avatar_custom_roles
			WHERE id=$1 AND (workspace_id IS NULL OR workspace_id=$2)
		`, strings.TrimSpace(roleID), wsID).Scan(&imgPath, &assetID)
		if qErr == nil {
			if assetID != "" {
				return h.resolveAvatarImage(ctx, wsID, assetID, "", "")
			}
			if abs, ok := h.resolveProjectOrStorePath(imgPath); ok {
				if b, rErr := os.ReadFile(abs); rErr == nil {
					return filepath.Base(abs), abs, b, nil
				}
			}
		}
	}
	if strings.TrimSpace(avatarID) != "" {
		for _, av := range h.loadPublicAvatarsList(ctx) {
			if toString(av["id"]) == strings.TrimSpace(avatarID) || toString(av["code"]) == strings.TrimSpace(avatarID) {
				if abs, ok := h.resolveProjectOrStorePath(toString(av["image_path"])); ok {
					if b, rErr := os.ReadFile(abs); rErr == nil {
						return filepath.Base(abs), abs, b, nil
					}
				}
			}
		}
	}
	return "", "", nil, errors.New("未找到有效的人物形象图片，请上传人像或指定 image_asset_id / avatar_id / role_id")
}

// resolveProjectOrStorePath 解析位于项目根、output、assets 或 LocalStore 下的真实可读路径。
func (h *Handler) resolveProjectOrStorePath(p string) (string, bool) {
	p = strings.TrimSpace(p)
	if p == "" {
		return "", false
	}
	if filepath.IsAbs(p) {
		if _, err := os.Stat(p); err == nil {
			return p, true
		}
	}
	if h.d != nil && h.d.Storage != nil {
		if abs, err := h.d.Storage.SafePath(p); err == nil {
			if _, err := os.Stat(abs); err == nil {
				return abs, true
			}
		}
	}
	candidates := []string{p}
	if h.d != nil && h.d.Config != nil {
		if h.d.Config.AssetsDir != "" {
			projectRoot := filepath.Dir(filepath.Clean(h.d.Config.AssetsDir))
			candidates = append(candidates, filepath.Join(projectRoot, p))
		}
		if h.d.Config.OutputDir != "" {
			candidates = append(candidates, filepath.Join(h.d.Config.OutputDir, strings.TrimPrefix(p, "output/")))
		}
	}
	for _, c := range candidates {
		if abs, err := filepath.Abs(c); err == nil {
			if _, err := os.Stat(abs); err == nil {
				return abs, true
			}
		}
	}
	return "", false
}

// buildBaseDriverVideo 将静态人像转为可供 Lipsync NPU 驱动的纯净 H.264 基础视频（优先动态 H3 fl2va，固定镜头或降级走 media-worker）。
func (h *Handler) buildBaseDriverVideo(
	ctx context.Context, imagePath string, imageBytes []byte, prompt string,
	durationSec float64, width, height int, fps float64, fixedCamera bool, outPath string,
) error {
	if durationSec < 0.8 {
		durationSec = 1.0
	}
	if fps <= 0 {
		fps = 24.0
	}
	// 非固定镜头模式优先尝试 MiniMax-H3 fl2va Turbo 4 步生成自然微动作底片
	if !fixedCamera && h.d != nil && h.d.SRVOR != nil && len(imageBytes) > 0 {
		genSound := false
		secInt := int(durationSec + 0.5)
		if secInt < 3 {
			secInt = 3
		}
		if secInt > 10 {
			secInt = 10
		}
		h3Prompt := strings.TrimSpace(prompt)
		if h3Prompt == "" {
			h3Prompt = "Natural studio presenter subtle breathing, gentle eye blinking, steady camera framing, realistic skin texture"
		}
		res, err := h.d.SRVOR.GenerateH3VideoSync(ctx, srvor.H3VideoRequest{
			Prompt:        h3Prompt,
			Task:          "fl2va",
			Duration:      secInt,
			FPS:           int(fps),
			Width:         width,
			Height:        height,
			GenerateSound: &genSound,
			TurboMode:     "fl2v_turbo4",
			InputImages:   []srvor.FilePart{{Filename: filepath.Base(imagePath), Data: imageBytes}},
		})
		if err == nil && len(res.MP4Bytes) > 0 {
			return os.WriteFile(outPath, res.MP4Bytes, 0o600)
		}
	}

	// 固定镜头或 H3 不可用时，使用 media-worker 静态纯净渲染生成标准 H.264 底片
	if h.d == nil || h.d.Media == nil {
		return errors.New("媒体侧车客户端未初始化，无法构建基础视频底片")
	}
	req := map[string]any{
		"template_id":  "minimal_subtitle",
		"image_path":   imagePath,
		"output_path":  outPath,
		"fps":          fps,
		"duration_sec": durationSec,
		"enable_rmbg":  false,
		"config": map[string]any{
			"hero_duration_sec": 0.0,
			"enable_orbit":      false,
			"subtitles":         []any{},
		},
	}
	if width > 0 && height > 0 {
		req["width"] = width
		req["height"] = height
	}
	_, err := h.d.Media.RenderTemplate(ctx, req)
	return err
}

// loadPublicAvatarsList 从 assets/characters/avatars.json 读取 8 位预置高清主播形象清单。
func (h *Handler) loadPublicAvatarsList(ctx context.Context) []map[string]any {
	var paths []string
	if h.d != nil && h.d.Config != nil && h.d.Config.AssetsDir != "" {
		paths = append(paths, filepath.Join(h.d.Config.AssetsDir, "characters", "avatars.json"))
	}
	paths = append(paths, "assets/characters/avatars.json", "../assets/characters/avatars.json")
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var wrapper struct {
			Items []map[string]any `json:"items"`
		}
		if json.Unmarshal(raw, &wrapper) == nil && len(wrapper.Items) > 0 {
			return wrapper.Items
		}
	}
	return nil
}
