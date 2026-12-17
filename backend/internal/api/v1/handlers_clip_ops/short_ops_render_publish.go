package handlers_clip_ops

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/srvor"
)

func handleOpsRenderVideo(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		var req struct {
			SourceAssetID string            `json:"source_asset_id"`
			VoiceAssetID  string            `json:"voice_asset_id"`
			TemplateID    string            `json:"template_id"`
			Title         string            `json:"title"`
			AudioMixMode  string            `json:"audio_mix_mode"` // keep_original | duck_original | replace_original
			Subtitles     []SubtitleCueItem `json:"subtitles"`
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
			ParamsSnapshot: map[string]any{"source_asset_id": req.SourceAssetID, "template_id": req.TemplateID, "audio_mix_mode": req.AudioMixMode},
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
			cues := req.Subtitles
			if len(cues) == 0 && req.AutoSubtitles && d.SRVOR != nil {
				subSrc := src.AbsPath
				if voicePath != "" {
					subSrc = voicePath
				}
				if raw, err := os.ReadFile(subSrc); err == nil {
					if ext, err := d.SRVOR.ExtractSubtitles(ctx, srvor.FilePart{Filename: filepath.Base(subSrc), Data: raw}, "zh", "", true); err == nil {
						cues = extractCuesFromMap(ext)
					}
				}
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
			// 若配置配音+原声压低 (duck_original)，调用 :29196/v1/media/replace-audio (ambient_volume=0.2) 混音回写
			if voicePath != "" && req.AudioMixMode == "duck_original" && d.SRVOR != nil {
				_ = d.Queue.UpdateProgress(ctx, claims.WorkspaceID, task.ID, queue.StatusRunning, 75, 2, 2, "执行配音与原声压低混音", "", "", nil)
				if vRaw, err1 := os.ReadFile(outAbs); err1 == nil {
					if aRaw, err2 := os.ReadFile(voicePath); err2 == nil {
						if mixed, err3 := d.SRVOR.ReplaceAudio(ctx, srvor.FilePart{Filename: "rendered.mp4", Data: vRaw}, srvor.FilePart{Filename: "voice.mp3", Data: aRaw}, 0.2); err3 == nil && mixed.IsBinary && len(mixed.BinaryData) > 0 {
							_ = os.WriteFile(outAbs, mixed.BinaryData, 0o644)
						}
					}
				}
			}
			ast, err := registerAssetAtPath(ctx, d, claims.WorkspaceID, claims.UserID, "video", "clip_output", filepath.Base(outAbs), "video/mp4", "", outRel, outAbs, 0, "", map[string]any{
				"template_id": req.TemplateID, "audio_mix_mode": req.AudioMixMode, "short_ops": true,
			})
			if err != nil {
				failTaskSafe(d, claims.WorkspaceID, task.ID, err.Error())
				return
			}
			_ = d.Queue.UpdateProgress(context.Background(), claims.WorkspaceID, task.ID, queue.StatusCompleted, 100, 2, 2, "竖屏短视频合成完成", "", ast.ID, map[string]any{
				"output_asset_id": ast.ID, "video_url": "/api/v1/assets/" + ast.ID + "/download?inline=1",
			})
		}()
		common.OK(w, map[string]any{"task_id": task.ID, "template_id": req.TemplateID, "audio_mix_mode": req.AudioMixMode})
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
				items = append(items, map[string]any{
					"id": id, "account_id": accID, "platform": plat, "title": title,
					"tags": unmarshalJSONOr(tagsRaw, []string{}), "source_asset_id": srcID, "rendered_asset_id": renID,
					"template_id": tplID, "audio_mix_mode": mix, "schedule_at": schedAt, "status": status,
					"remote_item_id": remoteID, "error_message": errMsg, "meta": unmarshalJSONOr(metaRaw, map[string]any{}), "created_at": createdAt,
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
		// 视频号自动打包人工发布包 ZIP（含成片视频 + 标题文案标签 JSON + 操作指引）
		if plat == "wechat_channels" {
			status = "manual_export"
			vidID := req.RenderedAssetID
			if vidID == "" {
				vidID = req.SourceAssetID
			}
			if pkgAsset, err := buildWeChatChannelsManualZIP(r.Context(), d, claims.WorkspaceID, claims.UserID, taskID, req.Title, req.Tags, vidID); err == nil && pkgAsset != nil {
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
		common.OK(w, map[string]any{"id": taskID, "platform": plat, "status": status, "schedule_at": schedPtr, "meta": meta})
	}
}

func buildWeChatChannelsManualZIP(ctx context.Context, d *common.Deps, workspaceID, userID, taskID, title string, tags []string, videoAssetID string) (*assetRecord, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	metaJSON, _ := json.MarshalIndent(map[string]any{
		"task_id": taskID, "platform": "wechat_channels", "title": title, "tags": tags, "created_at": time.Now(),
	}, "", "  ")
	if w, err := zw.Create("publish_metadata.json"); err == nil {
		_, _ = w.Write(metaJSON)
	}
	if w, err := zw.Create("发布文案与指引.txt"); err == nil {
		tagLine := ""
		for _, t := range tags {
			tagLine += "#" + strings.TrimPrefix(strings.TrimSpace(t), "#") + " "
		}
		_, _ = io.WriteString(w, fmt.Sprintf("标题/文案：\n%s\n\n话题标签：\n%s\n\n操作说明：\n打开视频号助手上传本压缩包内成片视频并粘贴上方文案发布。\n", title, strings.TrimSpace(tagLine)))
	}
	if videoAssetID != "" {
		if ast, err := loadAsset(ctx, d, workspaceID, videoAssetID); err == nil && ast.AbsPath != "" {
			if f, err := os.Open(ast.AbsPath); err == nil {
				if w, err := zw.Create("video_" + filepath.Base(ast.Filename)); err == nil {
					_, _ = io.Copy(w, f)
				}
				_ = f.Close()
			}
		}
	}
	_ = zw.Close()
	return registerAssetFromBytes(ctx, d, workspaceID, userID, "archive", "clip_output", fmt.Sprintf("wechat_channels_%s.zip", taskID), "application/zip", "", buf.Bytes(), map[string]any{"publish_task_id": taskID})
}
