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

type talkingRenderPayload struct {
	ProjectID    string            `json:"project_id"`
	CandidateID  string            `json:"candidate_id"`
	CandidateIDs []string          `json:"candidate_ids"`
	TemplateID   string            `json:"template_id"`
	Title        string            `json:"title"`
	HeroEyebrow  string            `json:"hero_eyebrow"`
	Eyebrow      string            `json:"eyebrow"`
	VideoAssetID string            `json:"video_asset_id"`
	ImageAssetID string            `json:"image_asset_id"`
	AudioAssetID string            `json:"audio_asset_id"`
	AspectRatio  string            `json:"aspect_ratio"`
	Resolution   string            `json:"resolution"`
	FPS          float64           `json:"fps"`
	DurationSec  float64           `json:"duration_sec"`
	EnableRMBG   *bool             `json:"enable_rmbg"`
	Stages       []string          `json:"stages"`
	OrbitTags    []string          `json:"orbit_tags"`
	Points       []string          `json:"points"`
	Cards        []map[string]any  `json:"cards"`
	Subtitles    []SubtitleCueItem `json:"subtitles"`
	Config       map[string]any    `json:"config"`
}

func buildFloatingCardsFromPoints(points []string) []map[string]any {
	cards := make([]map[string]any, 0, len(points))
	for i, raw := range points {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		side := "left"
		if len(cards)%2 == 1 {
			side = "right"
		}
		title := p
		bullets := []string{p}
		if idx := strings.IndexAny(p, "：:"); idx > 0 && idx < len(p)-1 {
			head := strings.TrimSpace(p[:idx])
			body := strings.TrimSpace(p[idx+len(string([]rune(p[idx:])[0])):])
			if head != "" && body != "" {
				title = head
				bullets = []string{body}
			}
		}
		startSec := float64(len(cards)) * 2.5
		cards = append(cards, map[string]any{
			"side":      side,
			"badge":     fmt.Sprintf("%02d", i+1),
			"title":     title,
			"bullets":   bullets,
			"start_sec": startSec,
			"end_sec":   startSec + 4.5,
		})
	}
	return cards
}

func sanitizeSubtitleCues(in []SubtitleCueItem) []SubtitleCueItem {
	out := make([]SubtitleCueItem, 0, len(in))
	for _, c := range in {
		txt := strings.TrimSpace(c.Text)
		if txt == "" || c.EndSec <= 0 || c.EndSec <= c.StartSec {
			continue
		}
		if c.StartSec < 0 {
			c.StartSec = 0
		}
		c.Text = txt
		out = append(out, c)
	}
	return out
}

func resolveCanvasDims(ratio, resolution string) (int, int) {
	shortEdge := 720
	switch strings.ToLower(strings.TrimSpace(resolution)) {
	case "1080p", "fullhd":
		shortEdge = 1080
	case "4k":
		shortEdge = 2160
	case "540p", "preview":
		shortEdge = 540
	}
	switch strings.TrimSpace(ratio) {
	case "9:16":
		return shortEdge, int(float64(shortEdge) * 16.0 / 9.0)
	case "1:1":
		return shortEdge, shortEdge
	default:
		return int(float64(shortEdge) * 16.0 / 9.0), shortEdge
	}
}

func handleRenderClipProject(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		projID := chi.URLParam(r, "id")
		var projName, tplID, ratio, res string
		var srcRaw, asrRaw, cfgRaw []byte
		err := d.DB.Pool.QueryRow(r.Context(), `
			SELECT name, template_id, aspect_ratio, resolution, source_assets, asr_transcript, render_config
			FROM clip_projects WHERE id=$1 AND workspace_id=$2
		`, projID, claims.WorkspaceID).Scan(&projName, &tplID, &ratio, &res, &srcRaw, &asrRaw, &cfgRaw)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "剪辑工程不存在")
			return
		}
		var req talkingRenderPayload
		_ = common.DecodeJSON(r, &req)
		req.ProjectID = projID
		if req.TemplateID == "" {
			req.TemplateID = tplID
		}
		if req.AspectRatio == "" {
			req.AspectRatio = ratio
		}
		if req.Resolution == "" {
			req.Resolution = res
		}
		if req.Title == "" {
			req.Title = projName
		}
		if req.VideoAssetID == "" && req.ImageAssetID == "" {
			for _, sa := range unmarshalJSONOr(srcRaw, []clipSourceAssetReq{}) {
				if sa.AssetID != "" {
					req.VideoAssetID = sa.AssetID
					break
				}
			}
		}
		if len(req.Subtitles) == 0 {
			req.Subtitles = extractCuesFromMap(unmarshalJSONOr(asrRaw, map[string]any{}))
		}
		if req.Config == nil {
			req.Config = unmarshalJSONOr(cfgRaw, map[string]any{})
		}
		_, _ = d.DB.Pool.Exec(r.Context(), `UPDATE clip_projects SET status='rendering', updated_at=NOW() WHERE id=$1`, projID)

		// 优先查询该项目已批准（或请求显式选定）的 clip_candidates，走真实多段精准裁剪+构图+音量+字幕烧录拼接管线
		explicitIDs := req.CandidateIDs
		if len(explicitIDs) == 0 && strings.TrimSpace(req.CandidateID) != "" {
			explicitIDs = []string{strings.TrimSpace(req.CandidateID)}
		}
		cands := loadProjectCandidatesForRender(r.Context(), d, projID, explicitIDs)
		if len(cands) > 0 && req.VideoAssetID != "" {
			if req.FPS <= 0 {
				req.FPS = 30
			}
			candIDs := make([]string, 0, len(cands))
			for _, c := range cands {
				candIDs = append(candIDs, c.ID)
			}
			req.CandidateIDs = candIDs
			task, tErr := d.Queue.Create(r.Context(), &queue.Task{
				WorkspaceID: claims.WorkspaceID,
				UserID:      claims.UserID,
				Module:      "clip",
				SubMode:     "project_render",
				Engine:      "media_worker",
				Title:       "智能剪辑整工程渲染: " + req.Title,
				Stage:       fmt.Sprintf("准备渲染 %d 段审片切片", len(cands)),
				ParamsSnapshot: map[string]any{
					"project_id": projID, "candidate_ids": candIDs,
					"video_asset_id": req.VideoAssetID, "aspect_ratio": req.AspectRatio,
					"resolution": req.Resolution, "fps": req.FPS, "title": req.Title, "config": req.Config,
				},
			})
			if tErr != nil {
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, tErr.Error())
				return
			}
			go executeProjectEditRender(d, claims.WorkspaceID, claims.UserID, task.ID, req, cands)
			common.OK(w, map[string]any{
				"task_id": task.ID, "project_id": projID, "mode": "edit_render",
				"clip_count": len(cands), "status": queue.StatusQueued,
			})
			return
		}
		submitTalkingRenderTask(w, r, d, claims.WorkspaceID, claims.UserID, req)
	}
}

func handleTalkingRender(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		var req talkingRenderPayload
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		if len([]rune(strings.TrimSpace(req.Title))) > 24 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "口播片名不能超过 24 字")
			return
		}
		if req.VideoAssetID == "" && req.ImageAssetID == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请提供 video_asset_id 或 image_asset_id 作为口播底源")
			return
		}
		submitTalkingRenderTask(w, r, d, claims.WorkspaceID, claims.UserID, req)
	}
}

func submitTalkingRenderTask(w http.ResponseWriter, r *http.Request, d *common.Deps, workspaceID, userID string, req talkingRenderPayload) {
	if req.TemplateID == "" {
		req.TemplateID = "glass_star_orbit"
	}
	if req.FPS <= 0 {
		req.FPS = 30
	}
	if req.HeroEyebrow == "" && strings.TrimSpace(req.Eyebrow) != "" {
		req.HeroEyebrow = strings.TrimSpace(req.Eyebrow)
	}
	if len(req.Cards) == 0 && len(req.Points) > 0 {
		req.Cards = buildFloatingCardsFromPoints(req.Points)
	}
	req.Subtitles = sanitizeSubtitleCues(req.Subtitles)
	task, err := d.Queue.Create(r.Context(), &queue.Task{
		WorkspaceID: workspaceID,
		UserID:      userID,
		Module:      "clip",
		SubMode:     "talking_render",
		Engine:      "media_worker",
		Title:       "口播动效合成: " + req.Title,
		Stage:       "准备渲染参数",
		ParamsSnapshot: map[string]any{
			"project_id": req.ProjectID, "candidate_id": req.CandidateID,
			"template_id": req.TemplateID, "title": req.Title, "hero_eyebrow": req.HeroEyebrow,
			"video_asset_id": req.VideoAssetID, "image_asset_id": req.ImageAssetID, "audio_asset_id": req.AudioAssetID,
			"aspect_ratio": req.AspectRatio, "resolution": req.Resolution, "fps": req.FPS,
			"duration_sec": req.DurationSec, "enable_rmbg": req.EnableRMBG,
			"stages": req.Stages, "orbit_tags": req.OrbitTags, "cards": req.Cards, "subtitles": req.Subtitles, "config": req.Config,
		},
	})
	if err != nil {
		common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
		return
	}
	go executeTalkingTemplateRender(d, workspaceID, userID, task.ID, req)
	common.OK(w, map[string]any{"task_id": task.ID, "template_id": req.TemplateID, "status": queue.StatusQueued})
}

func executeTalkingTemplateRender(d *common.Deps, workspaceID, userID, taskID string, req talkingRenderPayload) {
	markProjFailed := func(fCtx context.Context) {
		if req.ProjectID != "" && d.DB != nil && d.DB.Pool != nil {
			_, _ = d.DB.Pool.Exec(fCtx, `UPDATE clip_projects SET status='failed', updated_at=NOW() WHERE id=$1`, req.ProjectID)
		}
	}
	defer recoverClipOpsPanic(d, workspaceID, taskID, "口播动效合成", markProjFailed)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	d.Queue.RegisterWorkspaceCancel(workspaceID, taskID, cancel)
	defer d.Queue.UnregisterCancel(taskID)

	fail := func(msg string) {
		failTaskSafe(d, workspaceID, taskID, msg)
		fCtx, fCancel := context.WithTimeout(context.Background(), 5*time.Second)
		markProjFailed(fCtx)
		fCancel()
	}

	var videoPath, imagePath, audioPath string
	if req.VideoAssetID != "" {
		if ast, err := loadAsset(ctx, d, workspaceID, req.VideoAssetID); err == nil {
			if ast.AssetType == "image" {
				imagePath = ast.AbsPath
			} else {
				videoPath = ast.AbsPath
			}
		}
	}
	if req.ImageAssetID != "" {
		if ast, err := loadAsset(ctx, d, workspaceID, req.ImageAssetID); err == nil {
			imagePath = ast.AbsPath
		}
	}
	if req.AudioAssetID != "" {
		if ast, err := loadAsset(ctx, d, workspaceID, req.AudioAssetID); err == nil {
			audioPath = ast.AbsPath
		}
	}
	if videoPath == "" && imagePath == "" {
		fail("未找到有效的视频或人像底源素材")
		return
	}

	// 当用户上传有声视频/音频且未手填 subtitles 时，自动先调用 :29196/v1/subtitles/extract 抽取真实词级中文字幕再渲染
	autoSubtitlesExtracted := false
	if len(req.Subtitles) == 0 && d.SRVOR != nil {
		asrSrcPath := audioPath
		if asrSrcPath == "" {
			asrSrcPath = videoPath
		}
		if asrSrcPath != "" {
			if st, sErr := os.Stat(asrSrcPath); sErr == nil && st.Size() > 0 && st.Size() <= 200<<20 {
				_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusRunning, 12, 1, 3, "自动抽取有声素材带时间戳词级字幕", "", "", nil)
				if raw, rErr := os.ReadFile(asrSrcPath); rErr == nil {
					if extracted, extErr := d.SRVOR.ExtractSubtitles(ctx, srvor.FilePart{Filename: filepath.Base(asrSrcPath), Data: raw}, "zh", req.Title, true); extErr == nil {
						if cues := sanitizeSubtitleCues(extractCuesFromMap(extracted)); len(cues) > 0 {
							req.Subtitles = cues
							autoSubtitlesExtracted = true
						}
					}
				}
			}
		}
	}

	// 将扩展模板 ID 映射为 media-worker 支持的基础预设，同时合并默认配置
	preset := resolveMediaWorkerPreset(req.TemplateID, "")
	for _, tpl := range loadMergedTalkingTemplates(ctx, d) {
		if strFromAny(tpl["code"]) == req.TemplateID || strFromAny(tpl["id"]) == req.TemplateID {
			if bp := strFromAny(tpl["base_preset"]); bp != "" {
				preset = resolveMediaWorkerPreset(bp, strFromAny(tpl["category"]))
			}
			break
		}
	}

	wDim, hDim := resolveCanvasDims(req.AspectRatio, req.Resolution)
	enableRMBG := true
	if req.EnableRMBG != nil {
		enableRMBG = *req.EnableRMBG
	}
	cfg := map[string]any{}
	for k, v := range req.Config {
		cfg[k] = v
	}
	if req.Title != "" && cfg["hero_title"] == nil {
		cfg["hero_title"] = req.Title
		cfg["topic"] = req.Title
	}
	eyebrow := strings.TrimSpace(req.HeroEyebrow)
	if eyebrow == "" {
		eyebrow = strings.TrimSpace(req.Eyebrow)
	}
	if eyebrow != "" {
		cfg["hero_eyebrow"] = eyebrow
		cfg["eyebrow"] = eyebrow
	}
	if len(req.Stages) > 0 {
		cfg["stages"] = req.Stages
	}
	if len(req.OrbitTags) > 0 {
		cfg["orbit_tags"] = req.OrbitTags
	}
	cards := req.Cards
	if len(cards) == 0 && len(req.Points) > 0 {
		cards = buildFloatingCardsFromPoints(req.Points)
	}
	if len(cards) > 0 {
		cfg["cards"] = cards
	}
	// 严禁传 nil slice 序列化为 JSON null，否则 media-worker Pydantic list[SubtitleCue] 直接拒收 422
	cfg["subtitles"] = sanitizeSubtitleCues(req.Subtitles)

	outRel := filepath.Join("assets", workspaceID, "clip_output", fmt.Sprintf("render_%s.mp4", taskID))
	outAbs, err := d.Storage.SafePath(outRel)
	if err != nil {
		fail("生成输出路径失败: " + err.Error())
		return
	}
	_ = os.MkdirAll(filepath.Dir(outAbs), 0o755)

	mwReq := map[string]any{
		"template_id": preset,
		"output_path": outAbs,
		"width":       wDim,
		"height":      hDim,
		"fps":         req.FPS,
		"enable_rmbg": enableRMBG,
		"config":      cfg,
	}
	if d.Config != nil && d.Config.SRVOR.SubtitleURL != "" {
		// media-worker rmbg_client.py 内部会自动拼接 /v1/image/rmbg，此处仅传基地址避免重复双路径
		mwReq["rmbg_endpoint"] = strings.TrimRight(d.Config.SRVOR.SubtitleURL, "/")
	}
	if videoPath != "" {
		mwReq["video_path"] = videoPath
	}
	if imagePath != "" {
		mwReq["image_path"] = imagePath
	}
	if audioPath != "" {
		mwReq["audio_path"] = audioPath
	}
	if req.DurationSec > 0 {
		mwReq["duration_sec"] = req.DurationSec
	}

	_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusRunning, 25, 1, 3, "渲染带硬字幕动效成片", "", "", nil)
	renderRes, err := d.Media.RenderTemplate(ctx, mwReq)
	if err != nil {
		fail("媒体侧车模板渲染失败: " + err.Error())
		return
	}
	outAsset, err := registerAssetAtPath(ctx, d, workspaceID, userID, "video", "clip_output", filepath.Base(outAbs), "video/mp4", req.ProjectID, outRel, outAbs, 0, "", map[string]any{
		"template_id": req.TemplateID, "preset": preset, "variant": "packaged", "render_meta": renderRes,
	})
	if err != nil {
		fail(err.Error())
		return
	}

	// 同时生成无字幕干净母版 MP4 与标准 SRT 字幕文件入库
	_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusRunning, 68, 2, 3, "生成无字幕干净母版与 SRT 字幕", "", outAsset.ID, nil)
	cleanRel := filepath.Join("assets", workspaceID, "clip_output", fmt.Sprintf("clean_%s.mp4", taskID))
	cleanAbs, _ := d.Storage.SafePath(cleanRel)
	cleanCfg := map[string]any{"subtitles": []SubtitleCueItem{}, "enable_orbit": false}
	cleanReq := map[string]any{
		"template_id": "minimal_subtitle", "output_path": cleanAbs,
		"width": wDim, "height": hDim, "fps": req.FPS, "enable_rmbg": false, "config": cleanCfg,
	}
	if videoPath != "" {
		cleanReq["video_path"] = videoPath
	} else {
		cleanReq["image_path"] = imagePath
	}
	if audioPath != "" {
		cleanReq["audio_path"] = audioPath
	}
	if req.DurationSec > 0 {
		cleanReq["duration_sec"] = req.DurationSec
	}
	var cleanAssetID, srtAssetID string
	if _, err := d.Media.RenderTemplate(ctx, cleanReq); err == nil {
		if ca, err := registerAssetAtPath(ctx, d, workspaceID, userID, "video", "clip_output", filepath.Base(cleanAbs), "video/mp4", req.ProjectID, cleanRel, cleanAbs, 0, "", map[string]any{
			"template_id": req.TemplateID, "variant": "clean_master",
		}); err == nil {
			cleanAssetID = ca.ID
		}
	}
	if srtText := buildSRT(req.Subtitles); srtText != "" {
		if sa, err := registerAssetFromBytes(ctx, d, workspaceID, userID, "subtitle", "clip_output", fmt.Sprintf("subtitles_%s.srt", taskID), "application/x-subrip", req.ProjectID, []byte(srtText), map[string]any{
			"cue_count": len(req.Subtitles),
		}); err == nil {
			srtAssetID = sa.ID
		}
	}

	if d.DB != nil && d.DB.Pool != nil {
		if req.CandidateID != "" {
			_, _ = d.DB.Pool.Exec(ctx, `
				UPDATE clip_candidates SET output_asset_id=$2, clean_asset_id=NULLIF($3,''), updated_at=NOW() WHERE id=$1
			`, req.CandidateID, outAsset.ID, cleanAssetID)
		}
		if req.ProjectID != "" {
			persistProjectOutputAssets(ctx, d, req.ProjectID, outAsset.ID, cleanAssetID, srtAssetID)
		}
	}
	videoURL := assetDownloadURL(outAsset.ID)
	_ = d.Queue.UpdateProgress(context.Background(), workspaceID, taskID, queue.StatusCompleted, 100, 3, 3, "渲染交付完成", "", outAsset.ID, map[string]any{
		"output_asset_id": outAsset.ID, "output_url": videoURL, "video_url": videoURL,
		"clean_asset_id": cleanAssetID, "clean_url": assetDownloadURL(cleanAssetID),
		"srt_asset_id": srtAssetID, "srt_url": assetDownloadURL(srtAssetID),
		"auto_subtitles_extracted": autoSubtitlesExtracted, "subtitle_count": len(req.Subtitles),
		"template_id": req.TemplateID, "preset": preset, "rmbg": renderRes["rmbg"],
	})
}
