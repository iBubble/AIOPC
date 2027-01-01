package handlers_avatar_audio

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ai-opc/opc-server/internal/srvor"
)

// dhH3SilentNoTextConstraint 强约束 MiniMax-H3 仅输出闭口静默纯人像底片，严禁自画假字幕或提前张嘴与 Ditto 打架。
const dhH3SilentNoTextConstraint = "Silent closed-mouth studio portrait, lips gently closed without speaking, calm natural posture and subtle gesture, clean plain background, strictly NO text, NO subtitles, NO captions, NO letters, NO watermark, NO graphics, steady tripod framing"

var reH3UnsafePromptTerms = regexp.MustCompile(`(?i)\b(?:talking\s+presenter|realistic\s+lip\s+motion|synchronized\s+speaking\s+gestures?|delivering\s+clear\s+steady\s+speech|explaining\s+viewpoints|lip\s+motion|lip\s+sync|talking|speaking|presenter|subtitles?|captions?|speech)\b`)

// sanitizeH3PromptExtra 剥离会诱导 H3 乱画字幕或提前张嘴的英文危险词，保留合法的肢体动作与构图指令。
func sanitizeH3PromptExtra(extra string) string {
	s := strings.TrimSpace(extra)
	if s == "" {
		return ""
	}
	s = reH3UnsafePromptTerms.ReplaceAllString(s, "")
	s = reMultiSpaces.ReplaceAllString(s, " ")
	s = strings.NewReplacer(" ,", ",", " .", ".", ",,", ",", "..", ".").Replace(s)
	return strings.Trim(strings.TrimSpace(s), ",.; ")
}

// buildSafeH3PortraitPrompt 统一为所有 MiniMax-H3 人像调用注入闭口无字强约束底词并清理危险触发词。
func buildSafeH3PortraitPrompt(extra string) string {
	cleaned := sanitizeH3PromptExtra(extra)
	if cleaned == "" {
		return dhH3SilentNoTextConstraint
	}
	if strings.Contains(strings.ToLower(cleaned), "strictly no text") {
		if strings.Contains(strings.ToLower(cleaned), "lips gently closed") {
			return cleaned
		}
		return dhH3SilentNoTextConstraint + ". " + cleaned
	}
	return dhH3SilentNoTextConstraint + ". " + cleaned
}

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

// buildBaseDriverVideo 将静态人像转为可供 Ditto LivePortrait 驱动的毫秒级精确纯净 H.264 底片。
// 默认全部走 media-worker 精确浮点 durationSec 纯净底片（0 鬼画符乱码、0 提前张嘴、0 时长漂移）；
// 仅当 allowH3Motion=true（显式时间轴动作编排）时才调用闭口无字强约束 MiniMax-H3 并立刻精确静音对齐至 durationSec。
func (h *Handler) buildBaseDriverVideo(
	ctx context.Context, imagePath string, imageBytes []byte, prompt string,
	durationSec float64, width, height int, fps float64, allowH3Motion bool, outPath string,
) error {
	if durationSec < 0.8 {
		durationSec = 1.0
	}
	if fps <= 0 {
		fps = 24.0
	}
	// 仅在显式启用受控动作编排时调用闭口无字 H3，且必须经 media-worker 锁定精确浮点时长与静音后才允许返回。
	if allowH3Motion && h.d != nil && h.d.SRVOR != nil && len(imageBytes) > 0 {
		genSound := false
		secInt := int(math.Ceil(durationSec))
		if secInt < 3 {
			secInt = 3
		}
		if secInt > 10 {
			secInt = 10
		}
		h3Prompt := buildSafeH3PortraitPrompt(prompt)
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
			if alignErr := h.alignAndMuteH3Video(ctx, res.MP4Bytes, durationSec, width, height, fps, outPath); alignErr == nil {
				return nil
			}
		}
	}

	// 默认路径（以及 H3 不可用或对齐失败时）：使用 media-worker 毫秒级精确浮点时长纯净渲染标准 H.264 底片
	if h.d == nil || h.d.Media == nil {
		return errors.New("媒体侧车客户端未初始化，无法构建基础视频底片")
	}
	req := map[string]any{
		"template_id":  "minimal_subtitle",
		"image_path":   imagePath,
		"output_path":  outPath,
		"fps":          fps,
		"duration_sec": math.Round(durationSec*1000) / 1000,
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

// alignAndMuteH3Video 将 H3 产出的整数秒 MP4 精确裁切或循环延长对齐至精确浮点 durationSec 并剥离杂音轨。
func (h *Handler) alignAndMuteH3Video(ctx context.Context, rawMP4 []byte, durationSec float64, width, height int, fps float64, outPath string) error {
	if h == nil || h.d == nil || h.d.Media == nil || len(rawMP4) == 0 || durationSec <= 0 {
		return errors.New("无法对齐 H3 底片：媒体侧车未就绪或入参无效")
	}
	if fps <= 0 {
		fps = 24.0
	}
	workDir, err := h.allocTempWorkDir("h3align")
	if err != nil {
		return err
	}
	defer os.RemoveAll(workDir)
	rawPath := filepath.Join(workDir, "h3_raw.mp4")
	if err := os.WriteFile(rawPath, rawMP4, 0o600); err != nil {
		return err
	}
	targetDur := math.Round(durationSec*1000) / 1000
	inputPaths := []string{rawPath}
	trimDurations := []float64{targetDur}
	if rawDur := h.probeDurationSec(ctx, rawPath, nil); rawDur > 0.25 && rawDur+0.04 < targetDur {
		// 若 H3 短于目标音频时长，则循环接续并精确截齐尾段，保证总长误差 < 1 帧
		inputPaths = nil
		trimDurations = nil
		rem := targetDur
		for i := 0; i < 4 && rem > 0.02; i++ {
			seg := rawDur
			if seg > rem {
				seg = rem
			}
			inputPaths = append(inputPaths, rawPath)
			trimDurations = append(trimDurations, math.Round(seg*1000)/1000)
			rem -= seg
		}
	}
	concatReq := map[string]any{
		"input_paths":    inputPaths,
		"output_path":    outPath,
		"mode":           "concat",
		"mute":           true,
		"trim_durations": trimDurations,
		"target_fps":     fps,
	}
	if width > 0 && height > 0 {
		concatReq["target_width"] = width
		concatReq["target_height"] = height
	}
	if _, err := h.d.Media.ConcatVideo(ctx, concatReq); err != nil {
		return err
	}
	st, err := os.Stat(outPath)
	if err != nil || st.Size() == 0 {
		return errors.New("对齐后的 H3 底片未落盘")
	}
	return nil
}

// alignAndMuteH3Bytes 将 H3 视频字节精确对齐至目标浮点音频时长并静音返回新字节流。
func (h *Handler) alignAndMuteH3Bytes(ctx context.Context, rawMP4 []byte, durationSec float64, width, height int, fps float64) ([]byte, error) {
	workDir, err := h.allocTempWorkDir("h3alignb")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(workDir)
	outPath := filepath.Join(workDir, "aligned_muted.mp4")
	if err := h.alignAndMuteH3Video(ctx, rawMP4, durationSec, width, height, fps, outPath); err != nil {
		return nil, err
	}
	return os.ReadFile(outPath)
}

// loadPublicAvatarsList 从 assets/characters/avatars.json 读取预置高清主播形象清单（基于 mtime 缓存）。
func (h *Handler) loadPublicAvatarsList(ctx context.Context) []map[string]any {
	var paths []string
	if h.d != nil && h.d.Config != nil && h.d.Config.AssetsDir != "" {
		paths = append(paths, filepath.Join(h.d.Config.AssetsDir, "characters", "avatars.json"))
	}
	paths = append(paths, "assets/characters/avatars.json", "../assets/characters/avatars.json")
	for _, p := range paths {
		items, ok := loadCachedAvatarCatalog(p, func(raw []byte) ([]map[string]any, bool) {
			var wrapper struct {
				Items []map[string]any `json:"items"`
			}
			if json.Unmarshal(raw, &wrapper) != nil || len(wrapper.Items) == 0 {
				return nil, false
			}
			return wrapper.Items, true
		})
		if ok {
			out := make([]map[string]any, len(items))
			copy(out, items)
			return out
		}
	}
	return nil
}
