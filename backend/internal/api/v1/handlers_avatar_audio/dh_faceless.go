package handlers_avatar_audio

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/security"
)

type facelessDubbingReq struct {
	VideoAssetID string `json:"video_asset_id"`
	AudioAssetID string `json:"audio_asset_id"`
	Script       string `json:"script"`
	VoiceSource  string `json:"voice_source"`
	VoiceID      string `json:"voice_id"`
	Dialect      string `json:"dialect"`
	Language     string `json:"language"`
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
		req.Script = strings.TrimSpace(r.FormValue("script"))
		req.VoiceSource = strings.TrimSpace(r.FormValue("voice_source"))
		req.VoiceID = strings.TrimSpace(r.FormValue("voice_id"))
		req.Dialect = strings.TrimSpace(r.FormValue("dialect"))
		req.Language = strings.TrimSpace(r.FormValue("language"))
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

	snapshot := map[string]any{
		"video_asset_id": videoAsset.ID, "audio_asset_id": req.AudioAssetID, "script": req.Script,
		"voice_source": req.VoiceSource, "voice_id": req.VoiceID, "dialect": req.Dialect, "language": req.Language,
	}
	task, err := h.createTaskRecord(r.Context(), &queue.Task{
		WorkspaceID: claims.WorkspaceID, UserID: claims.UserID,
		Module: "digital_human", SubMode: "faceless_dubbing", Engine: "media_worker",
		Title: "不露脸视频 · 配音解说", Status: queue.StatusQueued,
		Stage: "已提交不露脸配音解说对齐任务", ParamsSnapshot: snapshot,
	})
	if err != nil {
		common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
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
		synth, err := h.synthesizeVoiceAudio(ctx, claims, synthAudioParams{
			VoiceSource: defaultStr(req.VoiceSource, "system"), VoiceID: req.VoiceID,
			Dialect: req.Dialect, Language: req.Language, Text: req.Script, OutputFormat: "wav",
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
