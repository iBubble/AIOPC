package handlers_avatar_audio

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/go-chi/chi/v5"
)

// handleVoiceSample GET /voices/{id}/sample：直接流式返回音色预存参考样音（支持 Range 拖动与磁盘缓存秒播）。
func (h *Handler) handleVoiceSample(w http.ResponseWriter, r *http.Request) {
	claims, ok := requireClaims(w, r)
	if !ok {
		return
	}
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if id == "" || strings.ContainsAny(id, "/\\") || strings.Contains(id, "..") {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "音色 ID 非法")
		return
	}

	// 1. 优先检查是否为当前工作空间或全局数据库中的音色档案（管理员跨空间可试听全站音色；联表 media_assets 兜底存储路径）
	if h.hasDB() && h.d.Storage != nil {
		canAdminView := common.CanViewCrossWorkspaceAssets(r.Context(), h.d, claims)
		var samplePath, remoteID string
		var err error
		if canAdminView {
			err = h.d.DB.Pool.QueryRow(r.Context(), `
				SELECT COALESCE(NULLIF(vp.sample_path,''), COALESCE(ma.storage_path,'')), COALESCE(vp.remote_voice_id,'')
				FROM voice_profiles vp
				LEFT JOIN media_assets ma ON ma.id = vp.sample_asset_id AND ma.deleted_at IS NULL
				WHERE vp.id=$1
			`, id).Scan(&samplePath, &remoteID)
		} else {
			err = h.d.DB.Pool.QueryRow(r.Context(), `
				SELECT COALESCE(NULLIF(vp.sample_path,''), COALESCE(ma.storage_path,'')), COALESCE(vp.remote_voice_id,'')
				FROM voice_profiles vp
				LEFT JOIN media_assets ma ON ma.id = vp.sample_asset_id AND ma.deleted_at IS NULL
				WHERE vp.id=$1 AND (vp.workspace_id IS NULL OR vp.workspace_id=$2)
			`, id, claims.WorkspaceID).Scan(&samplePath, &remoteID)
		}
		if err == nil {
			if samplePath != "" {
				if abs, sErr := h.d.Storage.SafePath(samplePath); sErr == nil {
					if serveCachedAudioFile(w, r, abs) {
						return
					}
				}
			}
			if remoteID != "" {
				id = remoteID
			}
		}
	}

	// 1.5 检查是否命中规范预置或外部共享音色目录（preset_voices.json / shared_voices.json）且本地样音文件可读
	for _, pv := range append(h.loadPresetVoicesCatalog(), h.loadSharedVoicesCatalog()...) {
		if strings.EqualFold(pv.ID, id) {
			if pv.SamplePath != "" {
				if abs, ok := h.resolveProjectOrStorePath(pv.SamplePath); ok {
					if serveCachedAudioFile(w, r, abs) {
						return
					}
				}
			}
			if strings.TrimSpace(pv.RemoteVoiceID) != "" {
				id = strings.TrimSpace(pv.RemoteVoiceID)
			}
			break
		}
	}

	// 2. 系统预置音色：先查本地磁盘缓存 <StorageDir>/voice_samples/<id>.(wav|mp3|ogg|flac|m4a)
	cacheDir := h.voiceSampleCacheDir()
	safeID := sanitizeFilename(id)
	for _, ext := range []string{".wav", ".mp3", ".ogg", ".flac", ".m4a"} {
		if serveCachedAudioFile(w, r, filepath.Join(cacheDir, safeID+ext)) {
			return
		}
	}

	// 3. 缓存未命中：向 :29110/v1/voices/{id}/sample 拉取一次预存样音并原子落盘缓存，随后支持 Range 流式返回
	if h.d == nil || h.d.Config == nil || strings.TrimSpace(h.d.Config.SRVOR.VoiceCloneURL) == "" {
		common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "语音样音上游服务未配置")
		return
	}
	endpoint := strings.TrimRight(h.d.Config.SRVOR.VoiceCloneURL, "/") + "/v1/voices/" + url.PathEscape(id) + "/sample"
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, endpoint, nil)
	if err != nil {
		common.Error(w, http.StatusInternalServerError, common.CodeInternal, "构造样音拉取请求失败")
		return
	}
	resp, err := h.extHTTP.Do(req)
	if err != nil {
		common.Error(w, http.StatusBadGateway, common.CodeUpstream, "拉取预存样音失败: "+err.Error())
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		common.Error(w, http.StatusNotFound, common.CodeNotFound, "该音色暂无预存试听样音")
		return
	}
	if resp.StatusCode >= 300 {
		common.Error(w, http.StatusBadGateway, common.CodeUpstream, fmt.Sprintf("上游样音服务返回 HTTP %d", resp.StatusCode))
		return
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil || len(data) == 0 {
		common.Error(w, http.StatusBadGateway, common.CodeUpstream, "预存样音内容为空")
		return
	}

	ext := extForAudioContentType(resp.Header.Get("Content-Type"))
	if mkErr := os.MkdirAll(cacheDir, 0o755); mkErr == nil {
		targetPath := filepath.Join(cacheDir, safeID+ext)
		tmpPath := fmt.Sprintf("%s.%d.tmp", targetPath, time.Now().UnixNano())
		if os.WriteFile(tmpPath, data, 0o600) == nil {
			_ = os.Rename(tmpPath, targetPath)
			if serveCachedAudioFile(w, r, targetPath) {
				return
			}
		}
	}

	// 若磁盘缓存写入受限则直接内存流式返回（仍支持 Range）
	w.Header().Set("Content-Type", mimeForAudioExt(ext))
	w.Header().Set("Cache-Control", "private, max-age=86400")
	http.ServeContent(w, r, safeID+ext, time.Now(), bytes.NewReader(data))
}

func (h *Handler) voiceSampleCacheDir() string {
	if h.d != nil && h.d.Storage != nil {
		if abs, err := h.d.Storage.SafePath("voice_samples"); err == nil {
			return abs
		}
	}
	return filepath.Join(os.TempDir(), "opc-voice-samples")
}

func serveCachedAudioFile(w http.ResponseWriter, r *http.Request, absPath string) bool {
	f, err := os.Open(absPath)
	if err != nil {
		return false
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.IsDir() || st.Size() == 0 {
		return false
	}
	w.Header().Set("Content-Type", mimeForAudioExt(filepath.Ext(absPath)))
	w.Header().Set("Cache-Control", "private, max-age=86400")
	http.ServeContent(w, r, filepath.Base(absPath), st.ModTime(), f)
	return true
}

func extForAudioContentType(ct string) string {
	lower := strings.ToLower(strings.TrimSpace(ct))
	switch {
	case strings.Contains(lower, "mpeg"), strings.Contains(lower, "mp3"):
		return ".mp3"
	case strings.Contains(lower, "ogg"):
		return ".ogg"
	case strings.Contains(lower, "flac"):
		return ".flac"
	case strings.Contains(lower, "mp4"), strings.Contains(lower, "m4a"):
		return ".m4a"
	default:
		return ".wav"
	}
}
