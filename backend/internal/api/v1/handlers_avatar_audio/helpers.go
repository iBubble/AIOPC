package handlers_avatar_audio

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/security"
)

const (
	maxPortraitBytes = 25 << 20  // 人像图上限 25MB
	maxRoleImageSize = 16 << 20  // 自定义角色图上限 16MiB
	maxAudioBytes    = 150 << 20 // 长音频上限 150MB
	maxVideoBytes    = 150 << 20 // 原视频上限 150MB
	maxShortAudio    = 25 << 20  // 高清固定镜头短音频上限 25MB
)

// Handler 封装数字人与音视频业务子包的全部依赖与工具方法。
type Handler struct {
	d       *common.Deps
	extHTTP *http.Client
}

// NewHandler 初始化数字人与音视频业务处理器。
func NewHandler(d *common.Deps) *Handler {
	return &Handler{
		d: d,
		extHTTP: &http.Client{
			Timeout: 90 * time.Second,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

// assetInfo 描述已注册或已加载的媒体资产摘要与访问直链。
type assetInfo struct {
	ID          string  `json:"id"`
	AssetType   string  `json:"asset_type"`
	SourceTag   string  `json:"source_tag"`
	Filename    string  `json:"filename"`
	MimeType    string  `json:"mime_type"`
	FileSize    int64   `json:"file_size"`
	StoragePath string  `json:"storage_path"`
	AbsPath     string  `json:"-"`
	PublicURL   string  `json:"url"`
	Width       int     `json:"width,omitempty"`
	Height      int     `json:"height,omitempty"`
	DurationSec float64 `json:"duration_sec,omitempty"`
	FPS         float64 `json:"fps,omitempty"`
}

// requireClaims 从上下文读取登录用户载荷，缺失时返回 401。
func requireClaims(w http.ResponseWriter, r *http.Request) (*security.Claims, bool) {
	claims, ok := security.ClaimsFromContext(r.Context())
	if !ok || claims == nil {
		common.Error(w, http.StatusUnauthorized, common.CodeUnauthorized, "未登录或会话无效")
		return nil, false
	}
	return claims, true
}

func (h *Handler) hasDB() bool {
	return h.d != nil && h.d.DB != nil && h.d.DB.Pool != nil
}

// signURL 为本地相对路径签发公网 HMAC 临时直链。
func (h *Handler) signURL(relPath, filename string, ttl time.Duration) string {
	if h.d == nil || h.d.Storage == nil || relPath == "" {
		return ""
	}
	u, _, _, err := h.d.Storage.SignPublicURL(relPath, filename, ttl)
	if err != nil {
		return ""
	}
	return u
}

// loadAsset 按工作空间隔离读取指定媒体资产元信息与安全绝对路径。
func (h *Handler) loadAsset(ctx context.Context, workspaceID, assetID string) (*assetInfo, error) {
	assetID = strings.TrimSpace(assetID)
	if assetID == "" {
		return nil, errors.New("资产 ID 不能为空")
	}
	if !h.hasDB() {
		return nil, errors.New("数据库未连接，无法查询媒体资产")
	}
	var a assetInfo
	err := h.d.DB.Pool.QueryRow(ctx, `
		SELECT id, asset_type, source_tag, filename, mime_type, file_size, storage_path, width, height, duration_sec, fps
		FROM media_assets
		WHERE id=$1 AND workspace_id=$2 AND deleted_at IS NULL
	`, assetID, workspaceID).Scan(
		&a.ID, &a.AssetType, &a.SourceTag, &a.Filename, &a.MimeType,
		&a.FileSize, &a.StoragePath, &a.Width, &a.Height, &a.DurationSec, &a.FPS,
	)
	if err != nil {
		return nil, fmt.Errorf("未找到指定素材(%s): %w", assetID, err)
	}
	if h.d.Storage != nil {
		abs, err := h.d.Storage.SafePath(a.StoragePath)
		if err != nil {
			return nil, err
		}
		a.AbsPath = abs
		a.PublicURL = h.signURL(a.StoragePath, a.Filename, 6*time.Hour)
	}
	return &a, nil
}

// saveMediaAsset 将字节流写入本地存储、探测元数据并写入 media_assets 表。
func (h *Handler) saveMediaAsset(
	ctx context.Context, claims *security.Claims, assetType, sourceTag, filename, mimeType string,
	data []byte, meta map[string]any,
) (*assetInfo, error) {
	if h.d == nil || h.d.Storage == nil {
		return nil, errors.New("本地存储服务未初始化")
	}
	if filename == "" {
		filename = "media.bin"
	}
	rel, abs, size, sha, err := h.d.Storage.SaveBytes(claims.WorkspaceID, sourceTag, filename, bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("保存媒体文件失败: %w", err)
	}
	return h.persistAssetRecord(ctx, claims, assetType, sourceTag, filename, mimeType, rel, abs, size, sha, meta)
}
