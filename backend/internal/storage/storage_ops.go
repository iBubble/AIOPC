package storage

import (
	"archive/zip"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
)

// CompleteChunkUpload 校验全部分片齐全并顺序合并为最终资产文件，返回相对路径、绝对路径、字节数与 SHA-256。
func (s *LocalStore) CompleteChunkUpload(uploadID string) (*UploadSession, string, string, int64, string, error) {
	sess, err := s.GetUploadSession(uploadID)
	if err != nil {
		return nil, "", "", 0, "", err
	}
	if len(sess.UploadedChunks) != sess.TotalChunks {
		return nil, "", "", 0, "", fmt.Errorf("分片尚未全部上传完成 (%d/%d)", len(sess.UploadedChunks), sess.TotalChunks)
	}
	ext := filepath.Ext(sess.Filename)
	safeName := fmt.Sprintf("%s_%s%s", time.Now().Format("20060102_150405"), uuid.NewString()[:8], ext)
	relPath := filepath.Join("assets", sanitizeSeg(sess.WorkspaceID), sanitizeSeg(sess.Category), safeName)
	absPath, err := s.SafePath(relPath)
	if err != nil {
		return nil, "", "", 0, "", err
	}
	if err := os.MkdirAll(filepath.Dir(absPath), 0o755); err != nil {
		return nil, "", "", 0, "", err
	}

	out, err := os.Create(absPath)
	if err != nil {
		return nil, "", "", 0, "", err
	}
	h := sha256.New()
	var totalWritten int64
	sessDir := filepath.Join(s.baseDir, "chunks", sanitizeSeg(uploadID))
	for i := 0; i < sess.TotalChunks; i++ {
		partPath := filepath.Join(sessDir, fmt.Sprintf("part_%06d", i))
		pf, err := os.Open(partPath)
		if err != nil {
			_ = out.Close()
			return nil, "", "", 0, "", fmt.Errorf("缺少分片 %d: %w", i, err)
		}
		n, copyErr := io.Copy(io.MultiWriter(out, h), pf)
		_ = pf.Close()
		if copyErr != nil {
			_ = out.Close()
			return nil, "", "", 0, "", copyErr
		}
		totalWritten += n
	}
	if err := out.Close(); err != nil {
		return nil, "", "", 0, "", err
	}
	_ = os.RemoveAll(sessDir)
	return sess, relPath, absPath, totalWritten, hex.EncodeToString(h.Sum(nil)), nil
}

// SignPublicURL 为本地媒体生成带 HMAC-SHA256 过期签名的公网临时直链（供全驱数字人外部渠道拉取）。
func (s *LocalStore) SignPublicURL(relPath, filename string, ttl time.Duration) (string, string, time.Time, error) {
	if ttl <= 0 {
		ttl = 2 * time.Hour
	}
	exp := time.Now().Add(ttl)
	payloadBytes, _ := json.Marshal(SignedPayload{
		RelPath: filepath.ToSlash(filepath.Clean(relPath)),
		Exp:     exp.Unix(),
	})
	encodedPayload := base64.RawURLEncoding.EncodeToString(payloadBytes)
	mac := hmac.New(sha256.New, s.signSecret)
	mac.Write([]byte(encodedPayload))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	token := encodedPayload + "." + sig
	if filename == "" {
		filename = filepath.Base(relPath)
	}
	fullURL := fmt.Sprintf("%s/media/s/%s/%s", s.publicBaseURL, token, url.PathEscape(filename))
	return fullURL, token, exp, nil
}

// VerifySignedToken 校验公网临时直链签名与有效期，返回安全绝对路径。
func (s *LocalStore) VerifySignedToken(token string) (string, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return "", errors.New("签名令牌格式非法")
	}
	mac := hmac.New(sha256.New, s.signSecret)
	mac.Write([]byte(parts[0]))
	expectedSig := mac.Sum(nil)
	gotSig, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || !hmac.Equal(expectedSig, gotSig) {
		return "", errors.New("签名校验失败")
	}
	rawPayload, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return "", errors.New("令牌载荷解码失败")
	}
	var payload SignedPayload
	if err := json.Unmarshal(rawPayload, &payload); err != nil {
		return "", err
	}
	if time.Now().Unix() > payload.Exp {
		return "", errors.New("临时媒体链接已过期")
	}
	return s.SafePath(payload.RelPath)
}

// ThumbnailPath 返回指定资产的缩略图缓存物理路径。
func (s *LocalStore) ThumbnailPath(assetID string) string {
	return filepath.Join(s.baseDir, "thumbnails", sanitizeSeg(assetID)+".jpg")
}

// StreamCategoryZIP 按分类子目录流式打包 ZIP 写入目标 io.Writer（如 http.ResponseWriter），避免高内存占用。
func (s *LocalStore) StreamCategoryZIP(w io.Writer, entries []ZipEntry) error {
	zw := zip.NewWriter(w)
	defer zw.Close()
	for _, entry := range entries {
		f, err := os.Open(entry.AbsPath)
		if err != nil {
			continue
		}
		zipPath := entry.Name
		if entry.Category != "" {
			zipPath = filepath.ToSlash(filepath.Join(sanitizeSeg(entry.Category), filepath.Base(entry.Name)))
		}
		header := &zip.FileHeader{
			Name:     zipPath,
			Method:   zip.Deflate,
			Modified: time.Now(),
		}
		dst, err := zw.CreateHeader(header)
		if err != nil {
			_ = f.Close()
			return err
		}
		if _, err := io.Copy(dst, f); err != nil {
			_ = f.Close()
			return err
		}
		_ = f.Close()
	}
	return nil
}

func sanitizeSeg(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "default"
	}
	replacer := strings.NewReplacer("/", "_", "\\", "_", "..", "_", " ", "_")
	return replacer.Replace(s)
}
