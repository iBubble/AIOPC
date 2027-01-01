package handlers_avatar_audio

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/srvor"
	"github.com/google/uuid"
)

// dirtyVoiceKeywords 屏蔽底层 :29110 服务中遗留的测试/隐私脏声纹，确保音色库 100% 规范专业。
var dirtyVoiceKeywords = []string{
	"核桃箐路", "皮休科技", "微信语音", "第1镜", "第2镜", "老权道侣", "校园小侦探",
}

func isDirtyVoiceName(name string) bool {
	n := strings.TrimSpace(name)
	if n == "" {
		return false
	}
	for _, kw := range dirtyVoiceKeywords {
		if strings.Contains(n, kw) {
			return true
		}
	}
	return false
}

type presetVoiceItem struct {
	ID                string  `json:"id"`
	Name              string  `json:"name"`
	RemoteVoiceID     string  `json:"remote_voice_id"`
	ExternalLearnName string  `json:"external_learn_name"`
	Source            string  `json:"source"`
	LibraryCategory   string  `json:"library_category"`
	Provider          string  `json:"provider"`
	ProviderLabel     string  `json:"provider_label"`
	ExternalVoiceCode string  `json:"external_voice_code"`
	Dialect           string  `json:"dialect"`
	Language          string  `json:"language"`
	Gender            string  `json:"gender"`
	AgeGroup          string  `json:"age_group"`
	StyleTag          string  `json:"style_tag"`
	DurationSec       float64 `json:"duration_sec"`
	F0MedianHz        float64 `json:"f0_median_hz"`
	PitchLabel        string  `json:"pitch_label"`
	EmbeddingDim      int     `json:"embedding_dim"`
	SamplePath        string  `json:"sample_path"`
	SampleURL         string  `json:"sample_url"`
	Description       string  `json:"description"`
}

func (h *Handler) loadVoicesCatalogFile(filename string) []presetVoiceItem {
	var paths []string
	if h != nil && h.d != nil && h.d.Config != nil && h.d.Config.AssetsDir != "" {
		paths = append(paths, filepath.Join(h.d.Config.AssetsDir, "catalog", filename))
	}
	paths = append(paths,
		filepath.Join("assets", "catalog", filename),
		filepath.Join("..", "assets", "catalog", filename),
		filepath.Join("..", "..", "assets", "catalog", filename),
	)
	for _, p := range paths {
		list, ok := loadCachedAvatarCatalog(p, func(raw []byte) ([]presetVoiceItem, bool) {
			var wrap struct {
				Items  []presetVoiceItem `json:"items"`
				Voices []presetVoiceItem `json:"voices"`
			}
			var parsed []presetVoiceItem
			if json.Unmarshal(raw, &wrap) == nil {
				if len(wrap.Items) > 0 {
					parsed = wrap.Items
				} else if len(wrap.Voices) > 0 {
					parsed = wrap.Voices
				}
			}
			if len(parsed) == 0 {
				_ = json.Unmarshal(raw, &parsed)
			}
			return parsed, len(parsed) > 0
		})
		if ok {
			return append([]presetVoiceItem(nil), list...)
		}
	}
	return nil
}

func (h *Handler) loadPresetVoicesCatalog() []presetVoiceItem {
	return h.loadVoicesCatalogFile("preset_voices.json")
}

func (h *Handler) loadSharedVoicesCatalog() []presetVoiceItem {
	return h.loadVoicesCatalogFile("shared_voices.json")
}

// buildVoiceSampleURL 为工作空间克隆音色签发 24h 免鉴权 /media/s/{token}/{filename} 直链（支持 <audio> Range 206 秒播与直下）；
// 仅当本地无有效样音文件时回退 /api/v1/voices/{id}/sample。
func (h *Handler) buildVoiceSampleURL(id, samplePath string) string {
	rel := strings.TrimSpace(samplePath)
	if rel != "" && h != nil && h.d != nil && h.d.Storage != nil {
		if abs, err := h.d.Storage.SafePath(rel); err == nil {
			if st, sErr := os.Stat(abs); sErr == nil && !st.IsDir() && st.Size() > 0 {
				fn := filepath.Base(abs)
				if fn == "" || fn == "." || fn == string(filepath.Separator) {
					fn = sanitizeFilename(id) + ".wav"
				}
				if _, token, _, signErr := h.d.Storage.SignPublicURL(rel, fn, 24*time.Hour); signErr == nil && token != "" {
					return fmt.Sprintf("/media/s/%s/%s", token, url.PathEscape(fn))
				}
			}
		}
	}
	return fmt.Sprintf("/api/v1/voices/%s/sample", url.PathEscape(id))
}

// enrichClonedVoicePitchAndDesc 若 :29110 未回填音域字段，从持久化 meta["voice"] 兜底补齐 pitch_label/f0_median_hz 与默认描述。
func enrichClonedVoicePitchAndDesc(entry map[string]any) {
	if entry == nil {
		return
	}
	pitchLabel := strings.TrimSpace(toString(entry["pitch_label"]))
	f0 := toFloat(entry["f0_median_hz"])
	if meta, ok := entry["meta"].(map[string]any); ok {
		if vObj, ok := meta["voice"].(map[string]any); ok {
			if pitchLabel == "" {
				pitchLabel = strings.TrimSpace(toString(vObj["pitch_label"]))
			}
			if f0 <= 0 {
				f0 = toFloat(vObj["f0_median_hz"])
			}
			if toInt(entry["embedding_dim"]) <= 0 && toInt(vObj["embedding_dim"]) > 0 {
				entry["embedding_dim"] = toInt(vObj["embedding_dim"])
			}
		}
	}
	if pitchLabel != "" {
		entry["pitch_label"] = pitchLabel
	}
	if f0 > 0 {
		entry["f0_median_hz"] = f0
	}
	if strings.TrimSpace(toString(entry["description"])) == "" && pitchLabel != "" {
		entry["description"] = "声纹音域：" + pitchLabel
	}
}

// handleListVoices GET /voices：加载「共享音色库（工作空间克隆+火山V3+外部精选）」与「系统预置」，严格区分两类并支持过滤。
func (h *Handler) handleListVoices(w http.ResponseWriter, r *http.Request) {
	claims, ok := requireClaims(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	items := make([]map[string]any, 0, 64)
	seenRemote := map[string]int{}
	wsCount, sharedCount, externalSharedCount, systemCount, builtinCount := 0, 0, 0, 0, 0

	// 1. 先加载当前工作空间与全局数据库中的音色档案
	if h.hasDB() {
		rows, err := h.d.DB.Pool.Query(ctx, `
			SELECT vp.id, COALESCE(vp.workspace_id,''), vp.name, vp.source, vp.dialect, vp.language, vp.remote_voice_id,
			       COALESCE(vp.sample_asset_id,''), COALESCE(NULLIF(vp.sample_path,''), COALESCE(ma.storage_path,'')),
			       vp.duration_sec, vp.authorized_confirmed, vp.clone_status, vp.meta, vp.created_at
			FROM voice_profiles vp
			LEFT JOIN media_assets ma ON ma.id = vp.sample_asset_id
			WHERE vp.workspace_id IS NULL OR vp.workspace_id=$1
			ORDER BY vp.created_at DESC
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
				libCat, origin, originLabel, isSys := classifyVoiceOrigin(wsID, source)
				entry := map[string]any{
					"id": id, "workspace_id": wsID, "name": name, "source": source,
					"library_category": libCat, "is_system": isSys, "origin": origin, "origin_label": originLabel,
					"gender": toString(meta["gender"]), "style_tag": toString(meta["style_tag"]), "description": toString(meta["description"]),
					"dialect": dialect, "language": lang, "remote_voice_id": remoteID,
					"sample_asset_id": sampleAssetID, "sample_url": h.buildVoiceSampleURL(id, samplePath),
					"duration_sec": dur, "authorized_confirmed": authOK, "clone_status": cloneStatus,
					"deletable": wsID == claims.WorkspaceID, "meta": nonNilMap(meta), "created_at": createdAt,
				}
				if remoteID != "" {
					seenRemote[remoteID] = len(items)
				}
				items = append(items, entry)
				wsCount++
				if isSys {
					systemCount++
				} else {
					sharedCount++
				}
			}
		}
	}

	// 2. 实时拉取本地语音服务 :29110/v1/voices 获取在线态与底层声纹元数据，并过滤测试/隐私脏声纹及外部托管声纹
	srvorOnline := false
	remoteByID := map[string]map[string]any{}
	remoteByName := map[string]map[string]any{}
	rawRemoteList := make([]map[string]any, 0)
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
					nm := toString(m["name"])
					remoteByID[vid] = m
					if nm != "" {
						remoteByName[nm] = m
					}
					if idx, exists := seenRemote[vid]; exists {
						items[idx]["pitch_label"] = toString(m["pitch_label"])
						items[idx]["f0_median_hz"] = toFloat(m["f0_median_hz"])
						continue
					}
					if isDirtyVoiceName(nm) || strings.HasPrefix(nm, "共享外部_") {
						continue
					}
					rawRemoteList = append(rawRemoteList, m)
				}
			}
		}
	}
	for i := 0; i < wsCount; i++ {
		enrichClonedVoicePitchAndDesc(items[i])
	}

	// 3. 加载共享音色库（外部精选目录 assets/catalog/shared_voices.json）
	for _, sv := range h.loadSharedVoicesCatalog() {
		if strings.TrimSpace(sv.ID) == "" || strings.TrimSpace(sv.Name) == "" {
			continue
		}
		items = append(items, buildCatalogVoiceEntry(sv, "external_shared", "shared", "external_shared", "外部精选", false, remoteByID, remoteByName))
		sharedCount++
		externalSharedCount++
	}

	// 4. 加载系统预置音色目录（assets/catalog/preset_voices.json）
	presets := h.loadPresetVoicesCatalog()
	if len(presets) > 0 {
		for _, pv := range presets {
			if strings.TrimSpace(pv.ID) == "" || strings.TrimSpace(pv.Name) == "" {
				continue
			}
			items = append(items, buildCatalogVoiceEntry(pv, "system", "system", "system_preset", "系统预置", true, remoteByID, remoteByName))
			builtinCount++
			systemCount++
		}
	} else {
		for _, m := range rawRemoteList {
			vid := toString(m["id"])
			builtinCount++
			systemCount++
			items = append(items, map[string]any{
				"id": vid, "workspace_id": "", "name": toString(m["name"]),
				"source": "system", "library_category": "system", "is_system": true,
				"origin": "system_preset", "origin_label": "系统预置",
				"dialect": "standard", "language": "zh",
				"remote_voice_id": vid, "sample_url": fmt.Sprintf("/api/v1/voices/%s/sample", url.PathEscape(vid)),
				"duration_sec": toFloat(m["duration_s"]),
				"pitch_label":  toString(m["pitch_label"]), "f0_median_hz": toFloat(m["f0_median_hz"]),
				"embedding_dim": toInt(m["embedding_dim"]), "authorized_confirmed": true,
				"clone_status": "ready", "deletable": false,
			})
		}
	}

	q := r.URL.Query()
	filtered := filterListedVoices(items, q.Get("category"), q.Get("origin"), q.Get("gender"), q.Get("dialect"), q.Get("q"))
	common.OK(w, map[string]any{
		"items": filtered, "total": len(filtered), "all_total": len(items),
		"srvor_online": srvorOnline, "builtin_count": builtinCount,
		"system_count": systemCount, "shared_count": sharedCount,
		"external_shared_count": externalSharedCount, "workspace_count": wsCount,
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
		audioAssetID = defaultStr(r.FormValue("audio_asset_id"), r.FormValue("sample_asset_id"))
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
			SampleAssetID       string `json:"sample_asset_id"`
			Authorized          bool   `json:"authorized"`
			AuthorizedConfirmed bool   `json:"authorized_confirmed"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体 JSON 格式非法")
			return
		}
		name, dialect, language = strings.TrimSpace(req.Name), strings.TrimSpace(req.Dialect), strings.TrimSpace(req.Language)
		audioAssetID = defaultStr(req.AudioAssetID, req.SampleAssetID)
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

	if h.d == nil || h.d.SRVOR == nil {
		common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "声音克隆服务客户端未就绪")
		return
	}
	if !common.PrecheckSyncPoints(w, r, h.d, claims, "voice_clone", 1) {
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
	respEntry := map[string]any{
		"id": profileID, "name": name, "source": "srvor_voiceclone", "dialect": dialect, "language": language,
		"remote_voice_id": remoteID, "sample_asset_id": sampleAsset.ID,
		"sample_url":           h.buildVoiceSampleURL(profileID, sampleAsset.StoragePath),
		"duration_sec":         dur,
		"authorized_confirmed": true,
		"clone_status":         "ready",
		"voice_meta":           learned["voice"],
		"meta":                 learned,
	}
	enrichClonedVoicePitchAndDesc(respEntry)
	_ = common.CommitSyncPoints(r.Context(), h.d, claims, "voice_clone", name, 1)
	common.OK(w, respEntry)
}
