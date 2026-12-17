package storage

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

const DefaultChunkSize = 10 * 1024 * 1024 // 10MB 标准分片

// LocalStore 管理大盘本地文件、10MB 分片断点上传、HMAC 公网临时直链、缩略图缓存与流式 ZIP 导出。
type LocalStore struct {
	baseDir       string
	publicBaseURL string
	signSecret    []byte
}

// UploadSession 记录分片上传元信息。
type UploadSession struct {
	UploadID       string `json:"upload_id"`
	WorkspaceID    string `json:"workspace_id"`
	Filename       string `json:"filename"`
	MimeType       string `json:"mime_type"`
	Category       string `json:"category"`
	TotalSize      int64  `json:"total_size"`
	ChunkSize      int64  `json:"chunk_size"`
	TotalChunks    int    `json:"total_chunks"`
	UploadedChunks []int  `json:"uploaded_chunks"`
	CreatedAt      int64  `json:"created_at"`
}

// SignedPayload 为 HMAC 公网临时直链解码载荷。
type SignedPayload struct {
	RelPath string `json:"p"`
	Exp     int64  `json:"e"`
}

// ZipEntry 描述流式打包中的分类文件项。
type ZipEntry struct {
	Category string `json:"category"` // 子目录名，如 "01_商品主图"
	Name     string `json:"name"`     // 包内文件名
	AbsPath  string `json:"-"`        // 物理路径（严禁序列化外泄）
}

// NewLocalStore 创建本地大盘存储管理器并初始化子目录。
func NewLocalStore(baseDir, publicBaseURL, signSecret string) (*LocalStore, error) {
	absBase, err := filepath.Abs(baseDir)
	if err != nil {
		return nil, err
	}
	for _, sub := range []string{"assets", "chunks", "thumbnails", "exports"} {
		if err := os.MkdirAll(filepath.Join(absBase, sub), 0o755); err != nil {
			return nil, fmt.Errorf("创建存储目录失败: %w", err)
		}
	}
	return &LocalStore{
		baseDir:       absBase,
		publicBaseURL: strings.TrimRight(publicBaseURL, "/"),
		signSecret:    []byte(signSecret),
	}, nil
}

// SafePath 将相对路径解析为安全物理路径，防止目录穿越攻击。
func (s *LocalStore) SafePath(relPath string) (string, error) {
	cleaned := filepath.Clean(strings.TrimLeft(relPath, "/"))
	abs := filepath.Join(s.baseDir, cleaned)
	if !strings.HasPrefix(abs, s.baseDir+string(os.PathSeparator)) && abs != s.baseDir {
		return "", errors.New("非法存储路径（检测到越界访问）")
	}
	return abs, nil
}

// SaveBytes 直接落盘媒体文件，返回相对存储路径、绝对路径与 SHA-256。
func (s *LocalStore) SaveBytes(workspaceID, category, filename string, r io.Reader) (string, string, int64, string, error) {
	ext := filepath.Ext(filename)
	safeName := fmt.Sprintf("%s_%s%s", time.Now().Format("20060102_150405"), uuid.NewString()[:8], ext)
	relPath := filepath.Join("assets", sanitizeSeg(workspaceID), sanitizeSeg(category), safeName)
	absPath, err := s.SafePath(relPath)
	if err != nil {
		return "", "", 0, "", err
	}
	if err := os.MkdirAll(filepath.Dir(absPath), 0o755); err != nil {
		return "", "", 0, "", err
	}
	f, err := os.Create(absPath)
	if err != nil {
		return "", "", 0, "", err
	}
	defer f.Close()

	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), r)
	if err != nil {
		return "", "", 0, "", err
	}
	return relPath, absPath, n, hex.EncodeToString(h.Sum(nil)), nil
}

// InitChunkUpload 初始化 10MB 分片上传会话。
func (s *LocalStore) InitChunkUpload(workspaceID, filename, mimeType, category string, totalSize, chunkSize int64) (*UploadSession, error) {
	if totalSize <= 0 {
		return nil, errors.New("文件大小必须大于 0")
	}
	if chunkSize <= 0 || chunkSize > 20*1024*1024 {
		chunkSize = DefaultChunkSize
	}
	totalChunks := int((totalSize + chunkSize - 1) / chunkSize)
	uploadID := "upl_" + uuid.NewString()
	sessDir := filepath.Join(s.baseDir, "chunks", uploadID)
	if err := os.MkdirAll(sessDir, 0o755); err != nil {
		return nil, err
	}
	sess := &UploadSession{
		UploadID:       uploadID,
		WorkspaceID:    workspaceID,
		Filename:       filepath.Base(filename),
		MimeType:       mimeType,
		Category:       category,
		TotalSize:      totalSize,
		ChunkSize:      chunkSize,
		TotalChunks:    totalChunks,
		UploadedChunks: []int{},
		CreatedAt:      time.Now().Unix(),
	}
	metaBytes, _ := json.Marshal(sess)
	if err := os.WriteFile(filepath.Join(sessDir, "meta.json"), metaBytes, 0o644); err != nil {
		return nil, err
	}
	return sess, nil
}

// SaveChunk 写入单个分片（幂等覆盖，支持断点续传）。
func (s *LocalStore) SaveChunk(uploadID string, index int, r io.Reader) error {
	sess, err := s.GetUploadSession(uploadID)
	if err != nil {
		return err
	}
	if index < 0 || index >= sess.TotalChunks {
		return fmt.Errorf("分片序号越界: %d (总数 %d)", index, sess.TotalChunks)
	}
	partPath := filepath.Join(s.baseDir, "chunks", sanitizeSeg(uploadID), fmt.Sprintf("part_%06d", index))
	f, err := os.Create(partPath)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(f, io.LimitReader(r, sess.ChunkSize+1024))
	return err
}

// GetUploadSession 查询分片上传进度。
func (s *LocalStore) GetUploadSession(uploadID string) (*UploadSession, error) {
	sessDir := filepath.Join(s.baseDir, "chunks", sanitizeSeg(uploadID))
	raw, err := os.ReadFile(filepath.Join(sessDir, "meta.json"))
	if err != nil {
		return nil, fmt.Errorf("上传会话不存在: %w", err)
	}
	var sess UploadSession
	if err := json.Unmarshal(raw, &sess); err != nil {
		return nil, err
	}
	entries, _ := os.ReadDir(sessDir)
	sess.UploadedChunks = []int{}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "part_") {
			if idx, err := strconv.Atoi(strings.TrimPrefix(e.Name(), "part_")); err == nil {
				sess.UploadedChunks = append(sess.UploadedChunks, idx)
			}
		}
	}
	sort.Ints(sess.UploadedChunks)
	return &sess, nil
}
