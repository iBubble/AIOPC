package storage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	defaultThumbMaxWidth = 480
	minThumbMaxWidth     = 64
	maxThumbMaxWidth     = 1600
	thumbJPEGQuality     = 82
)

// ParseThumbRequest 解析 URL 查询参数 thumb=1 与 w=480，返回是否请求缩略图与归一化目标宽度。
func ParseThumbRequest(thumbParam, widthParam string) (wantThumb bool, maxWidth int) {
	t := strings.TrimSpace(strings.ToLower(thumbParam))
	wStr := strings.TrimSpace(widthParam)
	if t == "1" || t == "true" {
		wantThumb = true
		maxWidth = defaultThumbMaxWidth
	}
	if wStr != "" {
		if w, err := strconv.Atoi(wStr); err == nil && w > 0 {
			wantThumb = true
			maxWidth = w
		}
	}
	if !wantThumb {
		return false, 0
	}
	if maxWidth < minThumbMaxWidth {
		maxWidth = minThumbMaxWidth
	}
	if maxWidth > maxThumbMaxWidth {
		maxWidth = maxThumbMaxWidth
	}
	return true, maxWidth
}

// IsThumbnailSupportedImage 判断文件扩展名或 MIME 是否支持纯 Go 实时缩略图缩放（显式跳过 SVG/音视频）。
func IsThumbnailSupportedImage(pathOrName, mimeType string) bool {
	ext := strings.ToLower(filepath.Ext(pathOrName))
	if ext == ".svg" || strings.Contains(strings.ToLower(mimeType), "svg") {
		return false
	}
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif":
		return true
	}
	mt := strings.ToLower(strings.TrimSpace(mimeType))
	return mt == "image/png" || mt == "image/jpeg" || mt == "image/jpg" || mt == "image/gif"
}

// EnsureImageThumbnail 按需生成并持久化缓存 <=maxWidth 的 JPEG 缩略图至 <baseDir>/thumbs/<hash>_<w>.jpg。
func (s *LocalStore) EnsureImageThumbnail(srcAbsPath string, maxWidth int) (string, error) {
	if s == nil || s.baseDir == "" {
		return "", fmt.Errorf("本地存储未初始化")
	}
	if maxWidth <= 0 {
		maxWidth = defaultThumbMaxWidth
	}
	if maxWidth < minThumbMaxWidth {
		maxWidth = minThumbMaxWidth
	}
	if maxWidth > maxThumbMaxWidth {
		maxWidth = maxThumbMaxWidth
	}
	st, err := os.Stat(srcAbsPath)
	if err != nil || st.IsDir() {
		return "", fmt.Errorf("源图片不存在: %w", err)
	}

	key := fmt.Sprintf("%s|%d|%d", srcAbsPath, st.ModTime().UnixNano(), st.Size())
	sum := sha256.Sum256([]byte(key))
	cacheName := fmt.Sprintf("%s_%d.jpg", hex.EncodeToString(sum[:12]), maxWidth)
	thumbsDir := filepath.Join(s.baseDir, "thumbs")
	cachePath := filepath.Join(thumbsDir, cacheName)

	// 命中持久化缓存 <1ms 直接返回
	if cst, err := os.Stat(cachePath); err == nil && cst.Size() > 0 {
		return cachePath, nil
	}

	if err := os.MkdirAll(thumbsDir, 0o755); err != nil {
		return "", err
	}
	f, err := os.Open(srcAbsPath)
	if err != nil {
		return "", err
	}
	srcImg, _, err := image.Decode(f)
	_ = f.Close()
	if err != nil {
		return "", fmt.Errorf("解码源图片失败: %w", err)
	}

	dstImg := resizeImageHighQuality(srcImg, maxWidth)

	tmpFile, err := os.CreateTemp(thumbsDir, "tmp_thumb_*.jpg")
	if err != nil {
		return "", err
	}
	tmpPath := tmpFile.Name()
	encErr := jpeg.Encode(tmpFile, dstImg, &jpeg.Options{Quality: thumbJPEGQuality})
	closeErr := tmpFile.Close()
	if encErr != nil || closeErr != nil {
		_ = os.Remove(tmpPath)
		if encErr != nil {
			return "", encErr
		}
		return "", closeErr
	}
	if err := os.Rename(tmpPath, cachePath); err != nil {
		_ = os.Remove(tmpPath)
		// 并发写同键时若目标已就绪则直接复用
		if cst, stErr := os.Stat(cachePath); stErr == nil && cst.Size() > 0 {
			return cachePath, nil
		}
		return "", err
	}
	return cachePath, nil
}

// resizeImageHighQuality 对任意图片执行面积平均（Box Filter）下采样至 <=maxWidth，透明通道自动铺白底，无锯齿无摩尔纹。
func resizeImageHighQuality(src image.Image, maxWidth int) *image.RGBA {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	if sw <= 0 || sh <= 0 {
		return image.NewRGBA(image.Rect(0, 0, 1, 1))
	}
	dw, dh := sw, sh
	if sw > maxWidth {
		dw = maxWidth
		dh = (sh * dw) / sw
		if dh < 1 {
			dh = 1
		}
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	scaleX := float64(sw) / float64(dw)
	scaleY := float64(sh) / float64(dh)

	for dy := 0; dy < dh; dy++ {
		sy0 := sb.Min.Y + int(float64(dy)*scaleY)
		sy1 := sb.Min.Y + int(float64(dy+1)*scaleY)
		if sy1 <= sy0 {
			sy1 = sy0 + 1
		}
		if sy1 > sb.Max.Y {
			sy1 = sb.Max.Y
		}
		for dx := 0; dx < dw; dx++ {
			sx0 := sb.Min.X + int(float64(dx)*scaleX)
			sx1 := sb.Min.X + int(float64(dx+1)*scaleX)
			if sx1 <= sx0 {
				sx1 = sx0 + 1
			}
			if sx1 > sb.Max.X {
				sx1 = sb.Max.X
			}
			var rSum, gSum, bSum, count uint64
			for sy := sy0; sy < sy1; sy++ {
				for sx := sx0; sx < sx1; sx++ {
					r, g, b, a := src.At(sx, sy).RGBA()
					// 预乘透明像素叠加纯白背景，避免透明 PNG 转 JPEG 变黑底
					if a < 0xffff {
						inv := 0xffff - a
						r += inv
						g += inv
						b += inv
					}
					rSum += uint64(r >> 8)
					gSum += uint64(g >> 8)
					bSum += uint64(b >> 8)
					count++
				}
			}
			if count == 0 {
				count = 1
			}
			dst.SetRGBA(dx, dy, color.RGBA{
				R: uint8(rSum / count),
				G: uint8(gSum / count),
				B: uint8(bSum / count),
				A: 255,
			})
		}
	}
	return dst
}

// IsThumbnailSupportedVideo 判断文件扩展名或 MIME 是否为可抽取首帧封面的视频文件。
func IsThumbnailSupportedVideo(pathOrName, mimeType string) bool {
	ext := strings.ToLower(filepath.Ext(pathOrName))
	switch ext {
	case ".mp4", ".mov", ".webm", ".mkv", ".m4v", ".avi":
		return true
	}
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(mimeType)), "video/")
}

func resolveThumbFFmpeg() string {
	for _, cand := range []string{"ffmpeg", "/usr/bin/ffmpeg", "/usr/local/bin/ffmpeg", "/opt/homebrew/bin/ffmpeg"} {
		if p, err := exec.LookPath(cand); err == nil && p != "" {
			return p
		}
	}
	return ""
}

// EnsureVideoThumbnail 按需从视频抽取首帧并持久化缓存为 <=maxWidth 的 JPEG 缩略图。
func (s *LocalStore) EnsureVideoThumbnail(srcAbsPath string, maxWidth int) (string, error) {
	if s == nil || s.baseDir == "" {
		return "", fmt.Errorf("本地存储未初始化")
	}
	if maxWidth <= 0 {
		maxWidth = defaultThumbMaxWidth
	}
	if maxWidth < minThumbMaxWidth {
		maxWidth = minThumbMaxWidth
	}
	if maxWidth > maxThumbMaxWidth {
		maxWidth = maxThumbMaxWidth
	}
	st, err := os.Stat(srcAbsPath)
	if err != nil || st.IsDir() {
		return "", fmt.Errorf("源视频不存在: %w", err)
	}
	key := fmt.Sprintf("vid|%s|%d|%d", srcAbsPath, st.ModTime().UnixNano(), st.Size())
	sum := sha256.Sum256([]byte(key))
	thumbsDir := filepath.Join(s.baseDir, "thumbs")
	cachePath := filepath.Join(thumbsDir, fmt.Sprintf("%s_v_%d.jpg", hex.EncodeToString(sum[:12]), maxWidth))
	if cst, err := os.Stat(cachePath); err == nil && cst.Size() > 0 {
		return cachePath, nil
	}
	ffBin := resolveThumbFFmpeg()
	if ffBin == "" {
		return "", fmt.Errorf("本机未检测到 ffmpeg")
	}
	if err := os.MkdirAll(thumbsDir, 0o755); err != nil {
		return "", err
	}
	tmpPath := filepath.Join(thumbsDir, fmt.Sprintf("tmp_vthumb_%s_%d.jpg", hex.EncodeToString(sum[:6]), time.Now().UnixNano()))
	defer func() { _ = os.Remove(tmpPath) }()
	vf := fmt.Sprintf("scale='min(%d,iw)':-2", maxWidth)
	for _, seek := range []string{"0.2", "0"} {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		cmd := exec.CommandContext(ctx, ffBin, "-hide_banner", "-loglevel", "error", "-y", "-ss", seek, "-i", srcAbsPath, "-vframes", "1", "-vf", vf, "-q:v", "4", tmpPath)
		runErr := cmd.Run()
		cancel()
		if runErr == nil {
			if fst, fErr := os.Stat(tmpPath); fErr == nil && fst.Size() > 0 {
				if err := os.Rename(tmpPath, cachePath); err != nil {
					return "", err
				}
				return cachePath, nil
			}
		}
	}
	return "", fmt.Errorf("ffmpeg 抽取视频首帧缩略图失败")
}
