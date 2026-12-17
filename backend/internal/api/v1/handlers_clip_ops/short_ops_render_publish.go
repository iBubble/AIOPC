package handlers_clip_ops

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
	"github.com/ai-opc/opc-server/internal/srvor"
	"github.com/go-chi/chi/v5"
)

func buildCuesFromPlainSubtitleText(text string, totalDur float64) []SubtitleCueItem {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return nil
	}
	if totalDur <= 0 {
		totalDur = 12.0
	}
	rawLines := strings.FieldsFunc(trimmed, func(r rune) bool {
		return r == '\n' || r == '\r' || r == '。' || r == '！' || r == '？' || r == ';' || r == '；'
	})
	lines := make([]string, 0, len(rawLines))
	for _, l := range rawLines {
		if s := strings.TrimSpace(l); s != "" {
			lines = append(lines, s)
		}
	}
	if len(lines) == 0 {
		return nil
	}
	step := totalDur / float64(len(lines))
	if step < 0.6 {
		step = 0.6
	}
	out := make([]SubtitleCueItem, 0, len(lines))
	for i, l := range lines {
		start := round3(float64(i) * step)
		end := round3(float64(i+1) * step)
		out = append(out, SubtitleCueItem{Index: i + 1, StartSec: start, EndSec: end, Text: l})
	}
	return out
}

func handleOpsRenderVideo(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		var req struct {
			SourceAssetID string            `json:"source_asset_id"`
			VoiceAssetID  string            `json:"voice_asset_id"`
			DubAssetID    string            `json:"dub_asset_id"`
			AudioAssetID  string            `json:"audio_asset_id"`
			TemplateID    string            `json:"template_id"`
			Title         string            `json:"title"`
			AudioMixMode  string            `json:"audio_mix_mode"` // keep_original | duck_original | replace_original
			Subtitles     []SubtitleCueItem `json:"subtitles"`
			SubtitleText  string            `json:"subtitle_text"`
			BurnSubtitles *bool             `json:"burn_subtitles"`
			AutoSubtitles bool              `json:"auto_subtitles"`
			DurationSec   float64           `json:"duration_sec"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		if req.SourceAssetID == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "必须提供主素材 source_asset_id")
			return
		}
		if len([]rune(req.Title)) > 500 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "短视频标题不能超过 500 字")
			return
		}
		voiceAssetID := strings.TrimSpace(req.VoiceAssetID)
		if voiceAssetID == "" {
			voiceAssetID = strings.TrimSpace(req.DubAssetID)
		}
		if voiceAssetID == "" {
			voiceAssetID = strings.TrimSpace(req.AudioAssetID)
		}
		req.VoiceAssetID = voiceAssetID
		burnSubs := req.BurnSubtitles == nil || *req.BurnSubtitles
		if req.TemplateID == "" {
			req.TemplateID = "ops_knowledge_blue"
		}
		if req.AudioMixMode == "" {
			req.AudioMixMode = "duck_original"
		}
		task, err := d.Queue.Create(r.Context(), &queue.Task{
			WorkspaceID: claims.WorkspaceID, UserID: claims.UserID,
			Module: "clip", SubMode: "short_ops_render", Engine: "media_worker",
			Title: "短视频 9:16 模板合成: " + req.Title, Stage: "准备素材与音频混音策略",
			ParamsSnapshot: map[string]any{
				"source_asset_id": req.SourceAssetID, "voice_asset_id": req.VoiceAssetID,
				"template_id": req.TemplateID, "audio_mix_mode": req.AudioMixMode,
				"burn_subtitles": burnSubs, "auto_subtitles": req.AutoSubtitles,
				"subtitle_text": req.SubtitleText, "subtitles": req.Subtitles,
			},
		})
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		go func() {
			defer recoverClipOpsPanic(d, claims.WorkspaceID, task.ID, "短视频9:16渲染", nil)
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
			defer cancel()
			d.Queue.RegisterWorkspaceCancel(claims.WorkspaceID, task.ID, cancel)
			defer d.Queue.UnregisterCancel(task.ID)

			src, err := loadAsset(ctx, d, claims.WorkspaceID, req.SourceAssetID)
			if err != nil {
				failTaskSafe(d, claims.WorkspaceID, task.ID, err.Error())
				return
			}
			var voicePath string
			if req.VoiceAssetID != "" {
				if va, err := loadAsset(ctx, d, claims.WorkspaceID, req.VoiceAssetID); err == nil {
					voicePath = va.AbsPath
				}
			}
			cues := sanitizeSubtitleCues(req.Subtitles)
			if burnSubs {
				if len(cues) == 0 && strings.TrimSpace(req.SubtitleText) != "" {
					dur := req.DurationSec
					if dur <= 0 {
						dur = src.DurationSec
					}
					cues = buildCuesFromPlainSubtitleText(req.SubtitleText, dur)
				}
				if len(cues) == 0 && (req.AutoSubtitles || req.BurnSubtitles != nil) && d.SRVOR != nil {
					subSrc := src.AbsPath
					if voicePath != "" {
						subSrc = voicePath
					}
					if raw, err := os.ReadFile(subSrc); err == nil {
						if ext, err := d.SRVOR.ExtractSubtitles(ctx, srvor.FilePart{Filename: filepath.Base(subSrc), Data: raw}, "zh", req.Title, true); err == nil {
							cues = sanitizeSubtitleCues(extractCuesFromMap(ext))
						}
					}
				}
			} else {
				cues = []SubtitleCueItem{}
			}

			outRel := filepath.Join("assets", claims.WorkspaceID, "clip_output", fmt.Sprintf("ops_%s.mp4", task.ID))
			outAbs, _ := d.Storage.SafePath(outRel)
			_ = os.MkdirAll(filepath.Dir(outAbs), 0o755)
			preset := resolveShortOpsPreset(req.TemplateID)
			safeCues := sanitizeSubtitleCues(cues)
			mwReq := map[string]any{
				"template_id": preset, "output_path": outAbs, "width": 720, "height": 1280, "fps": 30.0,
				"enable_rmbg": preset == "glass_star_orbit" || preset == "beauty_fast",
				"config":      map[string]any{"hero_title": req.Title, "topic": req.Title, "subtitles": safeCues},
			}
			if src.AssetType == "image" {
				mwReq["image_path"] = src.AbsPath
			} else {
				mwReq["video_path"] = src.AbsPath
			}
			if voicePath != "" && req.AudioMixMode == "replace_original" {
				mwReq["audio_path"] = voicePath
			}
			if req.DurationSec > 0 {
				mwReq["duration_sec"] = req.DurationSec
			}
			_ = d.Queue.UpdateProgress(ctx, claims.WorkspaceID, task.ID, queue.StatusRunning, 40, 1, 2, "调用 Media Worker 合成 9:16 竖屏成片", "", "", nil)
			if _, err := d.Media.RenderTemplate(ctx, mwReq); err != nil {
				failTaskSafe(d, claims.WorkspaceID, task.ID, err.Error())
				return
			}
			// 若配置配音资产与 duck_original / keep_original 混音，调用 :29196/v1/media/replace-audio 混音回写
			voiceApplied := voicePath != "" && req.AudioMixMode == "replace_original"
			if voicePath != "" && (req.AudioMixMode == "duck_original" || req.AudioMixMode == "keep_original") && d.SRVOR != nil {
				ambient := 0.2
				if req.AudioMixMode == "keep_original" {
					ambient = 0.85
				}
				_ = d.Queue.UpdateProgress(ctx, claims.WorkspaceID, task.ID, queue.StatusRunning, 75, 2, 2, "执行配音与原声混音", "", "", nil)
				if vRaw, err1 := os.ReadFile(outAbs); err1 == nil {
					if aRaw, err2 := os.ReadFile(voicePath); err2 == nil {
						if mixed, err3 := d.SRVOR.ReplaceAudio(ctx, srvor.FilePart{Filename: "rendered.mp4", Data: vRaw}, srvor.FilePart{Filename: filepath.Base(voicePath), Data: aRaw}, ambient); err3 == nil && mixed.IsBinary && len(mixed.BinaryData) > 0 {
							_ = os.WriteFile(outAbs, mixed.BinaryData, 0o644)
							voiceApplied = true
						}
					}
				}
			}
			ast, err := registerAssetAtPath(ctx, d, claims.WorkspaceID, claims.UserID, "video", "clip_output", filepath.Base(outAbs), "video/mp4", "", outRel, outAbs, 0, "", map[string]any{
				"template_id": req.TemplateID, "audio_mix_mode": req.AudioMixMode, "voice_asset_id": req.VoiceAssetID,
				"voice_applied": voiceApplied, "burn_subtitles": burnSubs, "subtitle_count": len(safeCues), "short_ops": true,
			})
			if err != nil {
				failTaskSafe(d, claims.WorkspaceID, task.ID, err.Error())
				return
			}
			outURL := assetDownloadURL(ast.ID)
			_ = d.Queue.UpdateProgress(context.Background(), claims.WorkspaceID, task.ID, queue.StatusCompleted, 100, 2, 2, "竖屏短视频合成完成", "", ast.ID, map[string]any{
				"output_asset_id": ast.ID, "output_url": outURL, "video_url": outURL,
				"voice_asset_id": req.VoiceAssetID, "voice_applied": voiceApplied,
				"burn_subtitles": burnSubs, "subtitle_count": len(safeCues),
			})
		}()
		common.OK(w, map[string]any{
			"task_id": task.ID, "template_id": req.TemplateID, "audio_mix_mode": req.AudioMixMode,
			"voice_asset_id": req.VoiceAssetID, "burn_subtitles": burnSubs,
		})
	}
}

func handleListOpsPublishTasks(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		page, size := common.ParsePagination(r)
		offset := (page - 1) * size
		var total int64
		_ = d.DB.Pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM publish_tasks WHERE workspace_id=$1`, claims.WorkspaceID).Scan(&total)
		rows, err := d.DB.Pool.Query(r.Context(), `
			SELECT id, COALESCE(account_id,''), platform, title, tags, COALESCE(source_asset_id,''),
			       COALESCE(rendered_asset_id,''), template_id, audio_mix_mode, schedule_at, status,
			       remote_item_id, error_message, meta, created_at
			FROM publish_tasks WHERE workspace_id=$1 ORDER BY created_at DESC LIMIT $2 OFFSET $3
		`, claims.WorkspaceID, size, offset)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询发布任务失败")
			return
		}
		defer rows.Close()
		items := make([]map[string]any, 0)
		for rows.Next() {
			var id, accID, plat, title, srcID, renID, tplID, mix, status, remoteID, errMsg string
			var tagsRaw, metaRaw []byte
			var schedAt *time.Time
			var createdAt time.Time
			if rows.Scan(&id, &accID, &plat, &title, &tagsRaw, &srcID, &renID, &tplID, &mix, &schedAt, &status, &remoteID, &errMsg, &metaRaw, &createdAt) == nil {
				metaMap := unmarshalJSONOr(metaRaw, map[string]any{})
				pkgID := strFromAny(metaMap["package_asset_id"])
				if pkgID == "" {
					pkgID = strFromAny(metaMap["manual_package_asset_id"])
				}
				pkgURL := strFromAny(metaMap["package_download_url"])
				if pkgURL == "" {
					pkgURL = strFromAny(metaMap["manual_package_download_url"])
				}
				if pkgURL == "" && pkgID != "" {
					pkgURL = "/api/v1/assets/" + pkgID + "/download"
				}
				items = append(items, map[string]any{
					"id": id, "account_id": accID, "platform": plat, "title": title,
					"tags": unmarshalJSONOr(tagsRaw, []string{}), "source_asset_id": srcID, "rendered_asset_id": renID,
					"template_id": tplID, "audio_mix_mode": mix, "schedule_at": schedAt, "status": status,
					"remote_item_id": remoteID, "error_message": errMsg,
					"package_asset_id": pkgID, "package_download_url": pkgURL,
					"meta": metaMap, "created_at": createdAt,
				})
			}
		}
		common.OK(w, common.PageData{Items: items, Total: total, Page: page, PageSize: size})
	}
}

func handleCreateOpsPublishTask(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		var req struct {
			AccountID       string   `json:"account_id"`
			Platform        string   `json:"platform"` // douyin | wechat_channels
			Title           string   `json:"title"`
			Tags            []string `json:"tags"`
			SourceAssetID   string   `json:"source_asset_id"`
			RenderedAssetID string   `json:"rendered_asset_id"`
			TemplateID      string   `json:"template_id"`
			AudioMixMode    string   `json:"audio_mix_mode"`
			ScheduleAt      string   `json:"schedule_at"` // RFC3339 可选
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		if len([]rune(req.Title)) > 500 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "发布文案不能超过 500 字")
			return
		}
		plat := strings.ToLower(strings.TrimSpace(req.Platform))
		if plat == "" {
			plat = "douyin"
		}
		var schedPtr *time.Time
		status := "queued"
		if strings.TrimSpace(req.ScheduleAt) != "" {
			t, err := time.Parse(time.RFC3339, strings.TrimSpace(req.ScheduleAt))
			if err != nil {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "定时发布时间 schedule_at 须为 RFC3339 格式")
				return
			}
			schedPtr = &t
			status = "scheduled"
		}

		taskID := newID("pub")
		meta := map[string]any{}
		// 视频号立即生成标准化可下载发布包 ZIP（含成片 MP4 + 文案话题 + 封面图 + 指引）
		if plat == "wechat_channels" {
			status = "ready_to_publish"
			vidID := req.RenderedAssetID
			if vidID == "" {
				vidID = req.SourceAssetID
			}
			if pkgAsset, err := buildStandardPublishPackageZIP(r.Context(), d, claims.WorkspaceID, claims.UserID, taskID, plat, req.Title, req.Tags, vidID); err == nil && pkgAsset != nil {
				meta["package_asset_id"] = pkgAsset.ID
				meta["package_download_url"] = "/api/v1/assets/" + pkgAsset.ID + "/download"
				meta["manual_package_asset_id"] = pkgAsset.ID
				meta["manual_package_download_url"] = "/api/v1/assets/" + pkgAsset.ID + "/download"
			}
		}
		if req.TemplateID == "" {
			req.TemplateID = "knowledge_blue_card"
		}
		if req.AudioMixMode == "" {
			req.AudioMixMode = "duck_original"
		}
		var accPtr, srcPtr, renPtr any
		if req.AccountID != "" {
			accPtr = req.AccountID
		}
		if req.SourceAssetID != "" {
			srcPtr = req.SourceAssetID
		}
		if req.RenderedAssetID != "" {
			renPtr = req.RenderedAssetID
		}
		_, err := d.DB.Pool.Exec(r.Context(), `
			INSERT INTO publish_tasks(id, workspace_id, user_id, account_id, platform, title, tags,
				source_asset_id, rendered_asset_id, template_id, audio_mix_mode, schedule_at, status, meta)
			VALUES($1,$2,$3,$4,$5,$6,$7::jsonb,$8,$9,$10,$11,$12,$13,$14::jsonb)
		`, taskID, claims.WorkspaceID, claims.UserID, accPtr, plat, req.Title, marshalJSON(req.Tags, "[]"),
			srcPtr, renPtr, req.TemplateID, req.AudioMixMode, schedPtr, status, marshalJSON(meta, "{}"))
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "创建发布任务失败")
			return
		}
		// 非定时立即发布任务直接异步触发执行（抖音 OAuth 直发或生成标准发布包 ZIP），绝不写库即止
		if status == "queued" || (status == "scheduled" && schedPtr != nil && !schedPtr.After(time.Now())) {
			go func(id string) {
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
				defer cancel()
				processSinglePublishTask(ctx, d, id)
			}(taskID)
		}
		common.OK(w, map[string]any{
			"id": taskID, "platform": plat, "status": status, "schedule_at": schedPtr,
			"package_asset_id": meta["package_asset_id"], "package_download_url": meta["package_download_url"],
			"meta": meta,
		})
	}
}

// handleDeleteOpsPublishTask DELETE /ops/publish-tasks/{id}：按工作空间隔离安全删除短视频发布任务。
func handleDeleteOpsPublishTask(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		id := strings.TrimSpace(chi.URLParam(r, "id"))
		if id == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少发布任务 ID")
			return
		}
		tag, err := d.DB.Pool.Exec(r.Context(), `DELETE FROM publish_tasks WHERE id=$1 AND workspace_id=$2`, id, claims.WorkspaceID)
		if err != nil || tag.RowsAffected() == 0 {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "发布任务不存在")
			return
		}
		common.OK(w, map[string]any{"id": id, "deleted": true})
	}
}
