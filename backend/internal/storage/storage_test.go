package storage

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestChunkUploadSignedURLAndStreamZIP(t *testing.T) {
	dir := t.TempDir()
	store, err := NewLocalStore(dir, "https://opc.liukun.com", "test-sign-secret")
	if err != nil {
		t.Fatalf("NewLocalStore 失败: %v", err)
	}

	// 1. 分片上传与合并
	payload := strings.Repeat("OPC_VIDEO_CHUNK_", 1024) // 16KB 模拟 2 片
	sess, err := store.InitChunkUpload("ws1", "demo.mp4", "video/mp4", "upload", int64(len(payload)), 8192)
	if err != nil || sess.TotalChunks != 2 {
		t.Fatalf("初始化分片失败: sess=%+v err=%v", sess, err)
	}
	if err := store.SaveChunk(sess.UploadID, 0, strings.NewReader(payload[:8192])); err != nil {
		t.Fatalf("保存分片 0 失败: %v", err)
	}
	if err := store.SaveChunk(sess.UploadID, 1, strings.NewReader(payload[8192:])); err != nil {
		t.Fatalf("保存分片 1 失败: %v", err)
	}
	_, relPath, absPath, size, sha, err := store.CompleteChunkUpload(sess.UploadID)
	if err != nil || size != int64(len(payload)) || sha == "" {
		t.Fatalf("合并分片失败: size=%d sha=%s err=%v", size, sha, err)
	}

	// 2. HMAC 公网签名直链校验
	fullURL, tok, _, err := store.SignPublicURL(relPath, "demo.mp4", time.Minute)
	if err != nil || !strings.HasPrefix(fullURL, "https://opc.liukun.com/media/s/") {
		t.Fatalf("签名链接错误: %s err=%v", fullURL, err)
	}
	resolved, err := store.VerifySignedToken(tok)
	if err != nil || resolved != absPath {
		t.Fatalf("校验签名失败: resolved=%s abs=%s err=%v", resolved, absPath, err)
	}

	// 3. 分类 ZIP 流式打包
	var buf bytes.Buffer
	err = store.StreamCategoryZIP(&buf, []ZipEntry{{Category: "01_商品主图", Name: "demo.mp4", AbsPath: absPath}})
	if err != nil {
		t.Fatalf("流式打包失败: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil || len(zr.File) != 1 || zr.File[0].Name != "01_商品主图/demo.mp4" {
		t.Fatalf("ZIP 结构不符合预期: err=%v files=%d", err, len(zr.File))
	}
}

func TestProbeImageDimensionsLocalFast(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 320, 180))
	img.SetRGBA(0, 0, color.RGBA{R: 12, G: 34, B: 56, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("编码测试 PNG 失败: %v", err)
	}
	p := filepath.Join(t.TempDir(), "sample.png")
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatalf("写入测试 PNG 失败: %v", err)
	}
	start := time.Now()
	w, h, ok := ProbeImageDimensions(p)
	elapsed := time.Since(start)
	if !ok || w != 320 || h != 180 {
		t.Fatalf("本地图片宽高探测失败: ok=%v w=%d h=%d", ok, w, h)
	}
	if elapsed > 50*time.Millisecond {
		t.Fatalf("本地图片宽高探测耗时超出 50ms 阈值: %v", elapsed)
	}
}

func TestEnsureImageThumbnailCacheAndResize(t *testing.T) {
	if want, w := ParseThumbRequest("1", ""); !want || w != 480 {
		t.Fatalf("ParseThumbRequest(1,'') 异常: want=%v w=%d", want, w)
	}
	if want, w := ParseThumbRequest("", "320"); !want || w != 320 {
		t.Fatalf("ParseThumbRequest('','320') 异常: want=%v w=%d", want, w)
	}
	if want, w := ParseThumbRequest("", "16"); !want || w != 64 {
		t.Fatalf("ParseThumbRequest 最小宽度夹紧异常: want=%v w=%d", want, w)
	}
	if want, w := ParseThumbRequest("", "9999"); !want || w != 1600 {
		t.Fatalf("ParseThumbRequest 最大宽度夹紧异常: want=%v w=%d", want, w)
	}
	if IsThumbnailSupportedImage("icon.svg", "image/svg+xml") || IsThumbnailSupportedImage("demo.mp4", "video/mp4") {
		t.Fatalf("SVG 与视频应被缩略图缩放器跳过")
	}
	if !IsThumbnailSupportedImage("photo.png", "image/png") {
		t.Fatalf("PNG 应支持实时缩略图")
	}

	dir := t.TempDir()
	store, err := NewLocalStore(dir, "https://opc.liukun.com", "test-secret")
	if err != nil {
		t.Fatalf("NewLocalStore 失败: %v", err)
	}
	// 构造 1024x768 模拟真实 AI 摄影图的高熵 PNG（含左上角透明区），验证缩略图缩放、白底混合、持久化缓存与体积压缩
	img := image.NewRGBA(image.Rect(0, 0, 1024, 768))
	var rng uint32 = 0x12345678
	for y := 0; y < 768; y++ {
		for x := 0; x < 1024; x++ {
			if x < 128 && y < 128 {
				img.SetRGBA(x, y, color.RGBA{R: 0, G: 0, B: 0, A: 0})
				continue
			}
			rng = rng*1664525 + 1013904223
			img.SetRGBA(x, y, color.RGBA{
				R: uint8((x*255)/1024) ^ uint8(rng>>24),
				G: uint8((y*255)/768) ^ uint8(rng>>16),
				B: uint8(rng >> 8),
				A: 255,
			})
		}
	}
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatalf("编码 1024x768 PNG 失败: %v", err)
	}
	srcPath := filepath.Join(dir, "big_sample.png")
	if err := os.WriteFile(srcPath, pngBuf.Bytes(), 0o644); err != nil {
		t.Fatalf("写入源 PNG 失败: %v", err)
	}

	thumbPath, err := store.EnsureImageThumbnail(srcPath, 480)
	if err != nil {
		t.Fatalf("EnsureImageThumbnail 首次生成失败: %v", err)
	}
	if !strings.Contains(thumbPath, filepath.Join(dir, "thumbs")) || !strings.HasSuffix(thumbPath, "_480.jpg") {
		t.Fatalf("缩略图缓存路径不符合预期: %s", thumbPath)
	}
	tw, th, ok := ProbeImageDimensions(thumbPath)
	if !ok || tw != 480 || th != 360 {
		t.Fatalf("缩略图尺寸期望 480x360，实际 ok=%v %dx%d", ok, tw, th)
	}
	thumbStat, _ := os.Stat(thumbPath)
	if thumbStat.Size() == 0 || thumbStat.Size() >= int64(pngBuf.Len())/2 {
		t.Fatalf("缩略图体积压缩不达预期: orig=%d thumb=%d", pngBuf.Len(), thumbStat.Size())
	}

	// 二次请求应直接命中磁盘缓存 (<5ms)
	hitStart := time.Now()
	thumbPath2, err := store.EnsureImageThumbnail(srcPath, 480)
	hitElapsed := time.Since(hitStart)
	if err != nil || thumbPath2 != thumbPath {
		t.Fatalf("二次缓存命中异常: p2=%s err=%v", thumbPath2, err)
	}
	if hitElapsed > 10*time.Millisecond {
		t.Fatalf("缩略图磁盘缓存命中耗时过长: %v", hitElapsed)
	}
}

func TestEnsureVideoThumbnail(t *testing.T) {
	if !IsThumbnailSupportedVideo("clip.mp4", "video/mp4") || IsThumbnailSupportedVideo("photo.png", "image/png") {
		t.Fatalf("IsThumbnailSupportedVideo 判定异常")
	}
	ffBin := resolveThumbFFmpeg()
	if ffBin == "" {
		t.Skip("本机未检测到 ffmpeg，跳过真实视频首帧缩略图生成验证")
	}
	dir := t.TempDir()
	store, err := NewLocalStore(dir, "https://opc.liukun.com", "test-secret")
	if err != nil {
		t.Fatalf("NewLocalStore 失败: %v", err)
	}
	mp4Path := filepath.Join(dir, "sample.mp4")
	cmd := exec.Command(ffBin, "-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "color=c=blue:s=320x180:r=24:d=0.4",
		"-t", "0.4", "-c:v", "libx264", "-pix_fmt", "yuv420p", mp4Path)
	if err := cmd.Run(); err != nil {
		t.Skipf("本机 ffmpeg 无法生成测试 MP4: %v", err)
	}
	thumb1, err := store.EnsureVideoThumbnail(mp4Path, 240)
	if err != nil {
		t.Fatalf("EnsureVideoThumbnail 失败: %v", err)
	}
	st, err := os.Stat(thumb1)
	if err != nil || st.Size() < 100 {
		t.Fatalf("生成的视频缩略图无效: err=%v size=%d", err, st.Size())
	}
	thumb2, err := store.EnsureVideoThumbnail(mp4Path, 240)
	if err != nil || thumb2 != thumb1 {
		t.Fatalf("视频缩略图缓存未命中: t1=%s t2=%s err=%v", thumb1, thumb2, err)
	}
}
