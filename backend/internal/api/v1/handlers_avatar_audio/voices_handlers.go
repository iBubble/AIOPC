package handlers_avatar_audio

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/srvor"
	"github.com/google/uuid"
)

// handleListVoices GET /voices：融合 :29110 内置声纹库与当前工作空间 voice_profiles 表（与数字人实时同步）。
func (h *Handler) handleListVoices(w http.ResponseWriter, r *http.Request) {
	claims, ok := requireClaims(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	items := make([]map[string]any, 0, 24)
	seenRemote := map[string]int{}
	wsCount := 0

	// 1. 先加载当前工作空间与全局数据库中的音色档案
	if h.hasDB() {
		rows, err := h.d.DB.Pool.Query(ctx, `
			SELECT id, COALESCE(workspace_id,''), name, source, dialect, language, remote_voice_id,
			       COALESCE(sample_asset_id,''), sample_path, duration_sec, authorized_confirmed, clone_status, meta, created_at
			FROM voice_profiles
			WHERE workspace_id IS NULL OR workspace_id=$1
			ORDER BY created_at DESC
		`, claims.WorkspaceID)
		if err == nil {
			defer rows.Close()
			for rows.Next() {
				var id, wsID, name, source, dialect, lang, remoteID, sampleAssetID, samplePath, cloneStatus string
				var dur float64
				var authOK bool
				var metaRaw []byte
				var createdAt time.Time
				if err := rows.Scan(&id, &wsID, &name, &source, &dialect, &lang, &remoteID,
					&sampleAssetID, &samplePath, &dur, &authOK, &cloneStatus, &metaRaw, &createdAt); err != nil {
					continue
				}
				var meta map[string]any
				_ = json.Unmarshal(metaRaw, &meta)
				entry := map[string]any{
					"id": id, "workspace_id": wsID, "name": name, "source": source,
					"dialect": dialect, "language": lang, "remote_voice_id": remoteID,
					"sample_asset_id": sampleAssetID, "sample_url": h.signURL(samplePath, filepath.Base(samplePath), 6*time.Hour),
					"duration_sec": dur, "authorized_confirmed": authOK, "clone_status": cloneStatus,
					"deletable": wsID == claims.WorkspaceID, "meta": nonNilMap(meta), "created_at": createdAt,
				}
				if remoteID != "" {
					seenRemote[remoteID] = len(items)
				}
				items = append(items, entry)
				wsCount++
			}
		}
	}

	// 2. 实时拉取 KUNGONG :29110/v1/voices 融合内置 13 个真实声纹
	srvorOnline := false
	builtinCount := 0
	if h.d != nil && h.d.SRVOR != nil {
		qCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
		res, err := h.d.SRVOR.ListVoices(qCtx)
		cancel()
		if err == nil {
			srvorOnline = true
			if rawList, ok := res["voices"].([]any); ok {
				for _, raw := range rawList {
					m, ok := raw.(map[string]any)
					if !ok {
						continue
					}
					vid := toString(m["id"])
					if vid == "" {
						continue
					}
					if idx, exists := seenRemote[vid]; exists {
						items[idx]["pitch_label"] = toString(m["pitch_label"])
						items[idx]["f0_median_hz"] = toFloat(m["f0_median_hz"])
						continue
					}
					builtinCount++
					items = append(items, map[string]any{
						"id": vid, "workspace_id": "", "name": toString(m["name"]),
						"source": "system", "dialect": "standard", "language": "zh",
						"remote_voice_id": vid, "duration_sec": toFloat(m["duration_s"]),
						"pitch_label": toString(m["pitch_label"]), "f0_median_hz": toFloat(m["f0_median_hz"]),
						"embedding_dim": toInt(m["embedding_dim"]), "authorized_confirmed": true,
						"clone_status": "ready", "deletable": false,
					})
				}
			}
		}
	}

	common.OK(w, map[string]any{
		"items": items, "total": len(items),
		"srvor_online": srvorOnline, "builtin_count": builtinCount, "workspace_count": wsCount,
	})
}

// handleCloneVoice POST /voices/clone：校验授权勾选 + 3-20s 时长 -> 调 :29110/v1/voices/learn 入库。
func (h *Handler) handleCloneVoice(w http.ResponseWriter, r *http.Request) {
	claims, ok := requireClaims(w, r)
	if !ok {
		return
	}
	var name, dialect, language, audioAssetID, filename string
	var authorized bool
	var audioBytes []byte

	if isMultipart(r) {
		fn, data, found, err := readUploadedFile(r, []string{"audio", "file", "sample"}, 32<<20)
		if err != nil {
			status, code := http.StatusBadRequest, common.CodeBadRequest
			if isPayloadTooLargeErr(err) {
				status, code = http.StatusRequestEntityTooLarge, common.CodePayloadTooBig
			}
			common.Error(w, status, code, err.Error())
			return
		}
		if found {
			filename, audioBytes = fn, data
		}
		name = strings.TrimSpace(r.FormValue("name"))
		dialect = strings.TrimSpace(r.FormValue("dialect"))
		language = strings.TrimSpace(r.FormValue("language"))
		audioAssetID = strings.TrimSpace(r.FormValue("audio_asset_id"))
		authStr := strings.ToLower(strings.TrimSpace(r.FormValue("authorized")))
		if authStr == "" {
			authStr = strings.ToLower(strings.TrimSpace(r.FormValue("authorized_confirmed")))
		}
		authorized, _ = strconv.ParseBool(authStr)
	} else {
		var req struct {
			Name                string `json:"name"`
			Dialect             string `json:"dialect"`
			Language            string `json:"language"`
			AudioAssetID        string `json:"audio_asset_id"`
			Authorized          bool   `json:"authorized"`
			AuthorizedConfirmed bool   `json:"authorized_confirmed"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体 JSON 格式非法")
			return
		}
		name, dialect, language, audioAssetID = strings.TrimSpace(req.Name), strings.TrimSpace(req.Dialect), strings.TrimSpace(req.Language), strings.TrimSpace(req.AudioAssetID)
		authorized = req.Authorized || req.AuthorizedConfirmed
	}

	if !authorized {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "声音克隆必须勾选本人或合法声音授权确认（authorized=true）")
		return
	}
	if name == "" {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请填写克隆音色名称")
		return
	}
	if dialect == "" {
		dialect = "standard"
	}
	if language == "" {
		language = "zh"
	}

	var sampleAsset *assetInfo
	var err error
	if len(audioBytes) > 0 {
		sampleAsset, err = h.saveMediaAsset(r.Context(), claims, "audio", "voice", filename, mimeForAudioExt(filepath.Ext(filename)), audioBytes, map[string]any{"usage": "voice_clone_sample"})
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
	} else if audioAssetID != "" {
		sampleAsset, err = h.loadAsset(r.Context(), claims.WorkspaceID, audioAssetID)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, err.Error())
			return
		}
		audioBytes, err = os.ReadFile(sampleAsset.AbsPath)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "读取已上传音频样本失败")
			return
		}
		filename = sampleAsset.Filename
	} else {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请上传 3–20 秒人声音频文件或提供 audio_asset_id")
		return
	}

	dur := sampleAsset.DurationSec
	if dur <= 0 {
		dur = h.probeDurationSec(r.Context(), sampleAsset.AbsPath, audioBytes)
	}
	if dur > 0 && (dur < 3.0 || dur > 20.0) {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, fmt.Sprintf("克隆参考音频时长为 %.1f 秒，必须严格位于 3–20 秒范围内", dur))
		return
	}

	learned, err := h.d.SRVOR.LearnVoice(r.Context(), srvor.FilePart{Filename: filename, Data: audioBytes}, name)
	if err != nil {
		common.Error(w, http.StatusBadGateway, common.CodeUpstream, "提取 CAM++ 声纹失败: "+err.Error())
		return
	}
	remoteID := extractVoiceIDFromLearn(learned)
	if vObj, ok := learned["voice"].(map[string]any); ok && dur <= 0 {
		dur = toFloat(vObj["duration_s"])
		if dur > 0 && (dur < 3.0 || dur > 20.0) {
			if remoteID != "" {
				_, _ = h.d.SRVOR.DeleteVoice(r.Context(), remoteID)
			}
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, fmt.Sprintf("上游核验音频时长 %.1f 秒，超出 3–20 秒限制", dur))
			return
		}
	}

	profileID := "vp_" + uuid.NewString()[:12]
	metaBytes, _ := json.Marshal(learned)
	if h.hasDB() {
		_, err = h.d.DB.Pool.Exec(r.Context(), `
			INSERT INTO voice_profiles(id, workspace_id, name, source, dialect, language, remote_voice_id, sample_asset_id, sample_path, duration_sec, authorized_confirmed, clone_status, meta)
			VALUES($1,$2,$3,'srvor_voiceclone',$4,$5,$6,$7,$8,$9,TRUE,'ready',$10::jsonb)
		`, profileID, claims.WorkspaceID, name, dialect, language, remoteID, sampleAsset.ID, sampleAsset.StoragePath, dur, string(metaBytes))
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "保存共享音色库失败: "+err.Error())
			return
		}
	}
	common.OK(w, map[string]any{
		"id": profileID, "name": name, "source": "srvor_voiceclone", "dialect": dialect, "language": language,
		"remote_voice_id": remoteID, "sample_asset_id": sampleAsset.ID, "sample_url": sampleAsset.PublicURL,
		"duration_sec": dur, "authorized_confirmed": true, "clone_status": "ready", "voice_meta": learned["voice"],
	})
}
