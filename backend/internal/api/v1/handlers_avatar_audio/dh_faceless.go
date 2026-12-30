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
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/ai-opc/opc-server/internal/srvor"
	"github.com/google/uuid"
)

type facelessDubbingReq struct {
	VideoAssetID     string `json:"video_asset_id"`
	AudioAssetID     string `json:"audio_asset_id"`
	Script           string `json:"script"`
	VoiceSource      string `json:"voice_source"`
	VoiceID          string `json:"voice_id"`
	TempAudioAssetID string `json:"temp_audio_asset_id"`
	Dialect          string `json:"dialect"`
	Language         string `json:"language"`
	ExpressionStyle  string `json:"expression_style"`
}

// handleFacelessDubbing POST /digital-human/faceless-dubbing：模式 4 不露脸视频配音解说（≤10 分钟 ≤150MB，faceless_align 自动循环/截短）。
func (h *Handler) handleFacelessDubbing(w http.ResponseWriter, r *http.Request) {
	claims, ok := requireClaims(w, r)
	if !ok {
		return
	}
	var req facelessDubbingReq
	var videoAsset, audioAsset *assetInfo

	if isMultipart(r) {
		if fn, data, found, err := readUploadedFile(r, []string{"video", "file"}, maxVideoBytes); err != nil {
			status, code := http.StatusBadRequest, common.CodeBadRequest
			if isPayloadTooLargeErr(err) {
				status, code = http.StatusRequestEntityTooLarge, common.CodePayloadTooBig
			}
			common.Error(w, status, code, err.Error())
			return
		} else if found {
			a, err := h.saveMediaAsset(r.Context(), claims, "video", "digital_human", fn, "video/mp4", data, map[string]any{"usage": "faceless_source_video"})
			if err != nil {
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
				return
			}
			videoAsset, req.VideoAssetID = a, a.ID
		}
		if afn, adata, afound, aerr := readUploadedFile(r, []string{"audio"}, maxAudioBytes); aerr != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, aerr.Error())
			return
		} else if afound {
			a, err := h.saveMediaAsset(r.Context(), claims, "audio", "digital_human", afn, mimeForAudioExt(filepath.Ext(afn)), adata, map[string]any{"usage": "faceless_dubbing_audio"})
			if err != nil {
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
				return
			}
			audioAsset, req.AudioAssetID = a, a.ID
		}
		if tfn, tdata, tfound, terr := readUploadedFile(r, []string{"temp_audio", "reference_audio"}, maxShortAudio); terr == nil && tfound {
			if ta, taErr := h.saveMediaAsset(r.Context(), claims, "audio", "digital_human_temp", tfn, mimeForAudioExt(filepath.Ext(tfn)), tdata, map[string]any{"usage": "faceless_temp_voice"}); taErr == nil {
				req.TempAudioAssetID = ta.ID
			}
		}
		req.Script = strings.TrimSpace(r.FormValue("script"))
		req.VoiceSource = strings.TrimSpace(r.FormValue("voice_source"))
		req.VoiceID = strings.TrimSpace(r.FormValue("voice_id"))
		if v := strings.TrimSpace(r.FormValue("temp_audio_asset_id")); v != "" {
			req.TempAudioAssetID = v
		}
		req.Dialect = strings.TrimSpace(r.FormValue("dialect"))
		req.Language = strings.TrimSpace(r.FormValue("language"))
		req.ExpressionStyle = strings.TrimSpace(r.FormValue("expression_style"))
	} else {
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体 JSON 格式非法")
			return
		}
	}

	if videoAsset == nil {
		if req.VideoAssetID == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请上传原视频（≤10 分钟 ≤150MB）或提供 video_asset_id")
			return
		}
		var err error
		videoAsset, err = h.loadAsset(r.Context(), claims.WorkspaceID, req.VideoAssetID)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, err.Error())
			return
		}
	}
	if videoAsset.FileSize > maxVideoBytes {
		common.Error(w, http.StatusRequestEntityTooLarge, common.CodePayloadTooBig, "原视频大小超过 150MB 上限")
		return
	}
	vDur := videoAsset.DurationSec
	if vDur <= 0 {
		vDur = h.probeDurationSec(r.Context(), videoAsset.AbsPath, nil)
	}
	if vDur > 600.0 {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, fmt.Sprintf("原视频时长 %.1f 秒，超过 10 分钟（600 秒）上限", vDur))
		return
	}
	if audioAsset == nil && req.AudioAssetID != "" {
		var err error
		audioAsset, err = h.loadAsset(r.Context(), claims.WorkspaceID, req.AudioAssetID)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, err.Error())
			return
		}
	}
	if audioAsset == nil && strings.TrimSpace(req.Script) == "" {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请上传解说配音音频或填写待合成解说词")
		return
	}

	if req.VoiceSource == "" {
		if req.TempAudioAssetID != "" {
			req.VoiceSource = "temp"
		} else if req.VoiceID != "" {
			req.VoiceSource = "shared"
		} else {
			req.VoiceSource = "system"
		}
	}
	snapshot := map[string]any{
		"video_asset_id": videoAsset.ID, "audio_asset_id": req.AudioAssetID, "script": req.Script,
		"voice_source": req.VoiceSource, "voice_id": req.VoiceID, "temp_audio_asset_id": req.TempAudioAssetID,
		"dialect": req.Dialect, "language": req.Language, "expression_style": req.ExpressionStyle,
	}
	task, err := h.createTaskRecord(r.Context(), &queue.Task{
		WorkspaceID: claims.WorkspaceID, UserID: claims.UserID,
		Module: "digital_human", SubMode: "faceless_dubbing", Engine: "media_worker",
		PricingKey: "digital_human_faceless", PricingQuantity: 1,
		Title: "不露脸视频 · 配音解说", Status: queue.StatusQueued,
		Stage: "已提交不露脸配音解说对齐任务", ParamsSnapshot: snapshot,
	})
	if err != nil {
		common.WriteTaskCreateError(w, err)
		return
	}

	go h.runFacelessDubbingWorker(claims, task.ID, req, videoAsset, audioAsset)

	common.OK(w, map[string]any{
		"task_id": task.ID, "status": task.Status, "mode": "faceless_align", "params_snapshot": snapshot,
	})
}

func (h *Handler) runFacelessDubbingWorker(claims *security.Claims, taskID string, req facelessDubbingReq, videoAsset, audioAsset *assetInfo) {
	defer h.recoverWorkerPanic(claims.WorkspaceID, taskID, "不露脸配音解说")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	if h.d != nil && h.d.Queue != nil {
		h.d.Queue.RegisterWorkspaceCancel(claims.WorkspaceID, taskID, cancel)
		defer h.d.Queue.UnregisterCancel(taskID)
	}
	defer cancel()

	dubAsset := audioAsset
	if dubAsset == nil {
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusRunning, 20, 0, 0, "正在合成解说配音", "", "", nil)
		tempPath := ""
		if req.TempAudioAssetID != "" {
			if ta, tErr := h.loadAsset(ctx, claims.WorkspaceID, req.TempAudioAssetID); tErr == nil {
				tempPath = ta.AbsPath
			}
		}
		langNorm := strings.ToLower(strings.TrimSpace(req.Language))
		synth, err := h.synthesizeVoiceAudio(ctx, claims, synthAudioParams{
			VoiceSource:   defaultStr(req.VoiceSource, "system"),
			VoiceID:       req.VoiceID,
			Dialect:       req.Dialect,
			Language:      req.Language,
			Text:          req.Script,
			OutputFormat:  "wav",
			TempRefPath:   tempPath,
			AutoTranslate: langNorm != "" && langNorm != "zh" && langNorm != "zh-cn" && langNorm != "chinese",
		})
		if err != nil {
			h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 20, 0, 0, "合成解说配音失败", err.Error(), "", nil)
			return
		}
		dubAsset = synth.Asset
	}

	workDir, err := h.allocTempWorkDir("faceless")
	if err != nil {
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 35, 0, 0, "创建临时目录失败", err.Error(), "", nil)
		return
	}
	defer os.RemoveAll(workDir)
	outPath := filepath.Join(workDir, "faceless_aligned.mp4")

	h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusRunning, 55, 0, 0, "正在执行不露脸音画对齐（自动循环/截短并替换音轨）", "", "", nil)
	res, err := h.d.Media.ConcatVideo(ctx, map[string]any{
		"input_paths":        []string{videoAsset.AbsPath},
		"output_path":        outPath,
		"mode":               "faceless_align",
		"replace_audio_path": dubAsset.AbsPath,
	})
	if err != nil {
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 60, 0, 0, "音画对齐失败", err.Error(), "", nil)
		return
	}
	asset, err := h.registerExistingFileAsset(context.Background(), claims, "video", "digital_human", outPath, "faceless_dub_"+taskID+".mp4", "video/mp4", map[string]any{
		"mode": "faceless_dubbing", "alignment_action": res["alignment_action"],
		"source_video_id": videoAsset.ID, "dub_audio_id": dubAsset.ID,
	})
	if err != nil {
		h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusFailed, 92, 0, 0, "归档成片失败", err.Error(), "", nil)
		return
	}
	h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusCompleted, 100, 0, 0, "不露脸配音解说合成完成", "", asset.ID, map[string]any{
		"asset_id": asset.ID, "video_url": asset.PublicURL, "alignment_action": res["alignment_action"],
		"duration_sec": asset.DurationSec, "source_video_duration_sec": res["source_video_duration_sec"],
		"target_audio_duration_sec": res["target_audio_duration_sec"],
	})
}

// handleFacelessSaveTempVoice POST /digital-human/faceless-dubbing/save-voice：不露脸模式临时参考音色一键转存共享音色库。
func (h *Handler) handleFacelessSaveTempVoice(w http.ResponseWriter, r *http.Request) {
	claims, ok := requireClaims(w, r)
	if !ok {
		return
	}
	var name, dialect, language, assetID, filename string
	var authorized bool
	var audioBytes []byte

	if isMultipart(r) {
		fn, data, found, err := readUploadedFile(r, []string{"audio", "temp_audio", "reference_audio", "file"}, maxShortAudio)
		if err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
			return
		}
		if found {
			filename, audioBytes = fn, data
		}
		name = strings.TrimSpace(r.FormValue("name"))
		dialect = strings.TrimSpace(r.FormValue("dialect"))
		language = strings.TrimSpace(r.FormValue("language"))
		assetID = defaultStr(r.FormValue("temp_audio_asset_id"), r.FormValue("audio_asset_id"))
		authStr := defaultStr(r.FormValue("authorized"), r.FormValue("authorized_confirmed"))
		authorized, _ = strconv.ParseBool(strings.ToLower(authStr))
	} else {
		var req struct {
			TempAudioAssetID    string `json:"temp_audio_asset_id"`
			AudioAssetID        string `json:"audio_asset_id"`
			Name                string `json:"name"`
			Dialect             string `json:"dialect"`
			Language            string `json:"language"`
			Authorized          bool   `json:"authorized"`
			AuthorizedConfirmed bool   `json:"authorized_confirmed"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体 JSON 格式非法")
			return
		}
		assetID = defaultStr(req.TempAudioAssetID, req.AudioAssetID)
		name, dialect, language = strings.TrimSpace(req.Name), strings.TrimSpace(req.Dialect), strings.TrimSpace(req.Language)
		authorized = req.Authorized || req.AuthorizedConfirmed
	}
	if !authorized {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "转存共享音色库必须确认拥有声音合法授权（authorized=true）")
		return
	}
	var sampleAsset *assetInfo
	var err error
	if len(audioBytes) > 0 {
		sampleAsset, err = h.saveMediaAsset(r.Context(), claims, "audio", "voice", filename, mimeForAudioExt(filepath.Ext(filename)), audioBytes, map[string]any{"usage": "faceless_saved_voice"})
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
	} else if assetID != "" {
		sampleAsset, err = h.loadAsset(r.Context(), claims.WorkspaceID, assetID)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, err.Error())
			return
		}
		audioBytes, err = os.ReadFile(sampleAsset.AbsPath)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "读取临时参考音色失败")
			return
		}
		filename = sampleAsset.Filename
	} else {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请提供 temp_audio_asset_id 或上传 3–20 秒人声音频")
		return
	}
	if name == "" {
		name = defaultStr(strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename)), "解说共享音色")
	}
	dur := sampleAsset.DurationSec
	if dur <= 0 {
		dur = h.probeDurationSec(r.Context(), sampleAsset.AbsPath, audioBytes)
	}
	if dur > 0 && (dur < 3.0 || dur > 20.0) {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, fmt.Sprintf("参考音频时长 %.1f 秒，转存共享音色库需在 3–20 秒范围内", dur))
		return
	}
	if h.d == nil || h.d.SRVOR == nil {
		common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "本地声音克隆引擎未就绪")
		return
	}
	if !common.PrecheckSyncPoints(w, r, h.d, claims, "voice_clone", 1) {
		return
	}
	learned, err := h.d.SRVOR.LearnVoice(r.Context(), srvor.FilePart{Filename: filename, Data: audioBytes}, name)
	if err != nil {
		common.Error(w, http.StatusBadGateway, common.CodeUpstream, "提取声纹并保存共享音色失败: "+err.Error())
		return
	}
	remoteID := extractVoiceIDFromLearn(learned)
	profileID := "vp_" + uuid.NewString()[:12]
	dialect = defaultStr(dialect, "standard")
	language = defaultStr(language, "zh")
	metaBytes, _ := json.Marshal(learned)
	if h.hasDB() {
		_, err = h.d.DB.Pool.Exec(r.Context(), `
			INSERT INTO voice_profiles(id, workspace_id, name, source, dialect, language, remote_voice_id, sample_asset_id, sample_path, duration_sec, authorized_confirmed, clone_status, meta)
			VALUES($1,$2,$3,'srvor_voiceclone',$4,$5,$6,$7,$8,$9,TRUE,'ready',$10::jsonb)
		`, profileID, claims.WorkspaceID, name, dialect, language, remoteID, sampleAsset.ID, sampleAsset.StoragePath, dur, string(metaBytes))
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "写入共享音色库失败: "+err.Error())
			return
		}
	}
	_ = common.CommitSyncPoints(r.Context(), h.d, claims, "voice_clone", name, 1)
	respEntry := map[string]any{
		"id": profileID, "voice_id": profileID, "name": name, "source": "srvor_voiceclone",
		"dialect": dialect, "language": language, "remote_voice_id": remoteID,
		"sample_asset_id": sampleAsset.ID, "sample_url": h.buildVoiceSampleURL(profileID, sampleAsset.StoragePath),
		"duration_sec": dur, "authorized_confirmed": true, "clone_status": "ready", "saved_to_shared": true,
		"meta": learned,
	}
	enrichClonedVoicePitchAndDesc(respEntry)
	common.OK(w, respEntry)
}
