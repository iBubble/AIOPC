package handlers_clip_ops

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/media"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/srvor"
	"github.com/go-chi/chi/v5"
)

type talkingRenderPayload struct {
	ProjectID           string            `json:"project_id"`
	CandidateID         string            `json:"candidate_id"`
	CandidateIDs        []string          `json:"candidate_ids"`
	TemplateID          string            `json:"template_id"`
	Title               string            `json:"title"`
	HeroEyebrow         string            `json:"hero_eyebrow"`
	Eyebrow             string            `json:"eyebrow"`
	SourceKind          string            `json:"source_kind"`
	SourceLang          string            `json:"source_lang"`
	TranslateZH         *bool             `json:"translate_zh"`
	IsPureMusic         bool              `json:"is_pure_music"`
	RequireTitleOnMusic bool              `json:"require_title_on_music"`
	AvatarDriver        string            `json:"avatar_driver"`
	AvatarFraming       string            `json:"avatar_framing"`
	AvatarResolution    string            `json:"avatar_resolution"`
	ReuseTaskID         string            `json:"reuse_task_id"`
	ReuseLast           bool              `json:"reuse_last"`
	VideoAssetID        string            `json:"video_asset_id"`
	ImageAssetID        string            `json:"image_asset_id"`
	AudioAssetID        string            `json:"audio_asset_id"`
	AspectRatio         string            `json:"aspect_ratio"`
	Resolution          string            `json:"resolution"`
	FPS                 float64           `json:"fps"`
	DurationSec         float64           `json:"duration_sec"`
	EnableRMBG          *bool             `json:"enable_rmbg"`
	Stages              []string          `json:"stages"`
	OrbitTags           []string          `json:"orbit_tags"`
	Points              []string          `json:"points"`
	Cards               []map[string]any  `json:"cards"`
	Subtitles           []SubtitleCueItem `json:"subtitles"`
	Palette             map[string]any    `json:"palette"`
	RenderSpec          map[string]any    `json:"render_spec"`
	Config              map[string]any    `json:"config"`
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
				PricingKey:  "clip", PricingQuantity: 1,
				Title: "智能剪辑整工程渲染: " + req.Title,
				Stage: fmt.Sprintf("准备渲染 %d 段审片切片", len(cands)),
				ParamsSnapshot: map[string]any{
					"project_id": projID, "candidate_ids": candIDs,
					"video_asset_id": req.VideoAssetID, "aspect_ratio": req.AspectRatio,
					"resolution": req.Resolution, "fps": req.FPS, "title": req.Title, "config": req.Config,
				},
			})
			if tErr != nil {
				common.WriteTaskCreateError(w, tErr)
				return
			}
			_, _ = d.DB.Pool.Exec(r.Context(), `UPDATE clip_projects SET status='rendering', started_at=NOW(), finished_at=NULL, active_duration_ms=0, updated_at=NOW() WHERE id=$1`, projID)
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
		if req.ReuseLast || strings.TrimSpace(req.ReuseTaskID) != "" {
			if err := applyTalkingRenderReuse(r.Context(), d, claims.WorkspaceID, &req); err != nil && req.VideoAssetID == "" && req.ImageAssetID == "" {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
				return
			}
		}
		req.Title = strings.TrimSpace(req.Title)
		if len([]rune(req.Title)) > 24 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "口播片名不能超过 24 字")
			return
		}
		if req.IsPureMusic && req.Title == "" && req.RequireTitleOnMusic {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "纯音乐素材请填写片名（最多 24 个字符）后再提交")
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
	tpl := resolveTalkingTemplateSpec(r.Context(), d, req.TemplateID)
	req.TemplateID = tpl.TemplateID
	req.AvatarDriver = normalizeTalkingAvatarDriver(req.AvatarDriver)
	req.AvatarFraming = normalizeTalkingAvatarFraming(req.AvatarFraming)
	req.AvatarResolution = normalizeTalkingAvatarResolution(req.AvatarResolution)
	if req.FPS <= 0 {
		req.FPS = 24
	}
	if req.HeroEyebrow == "" && strings.TrimSpace(req.Eyebrow) != "" {
		req.HeroEyebrow = strings.TrimSpace(req.Eyebrow)
	}
	if len(req.Cards) == 0 && len(req.Points) > 0 {
		req.Cards = buildFloatingCardsFromPoints(req.Points)
	}
	req.Subtitles = sanitizeSubtitleCues(req.Subtitles)
	taskLabel := strings.TrimSpace(req.Title)
	if taskLabel == "" {
		taskLabel = tpl.Name
		if taskLabel == "" {
			taskLabel = req.TemplateID
		}
	}
	autoEnrichPending := req.Title == "" || (len(req.Stages) == 0 && len(req.Cards) == 0)
	task, err := d.Queue.Create(r.Context(), &queue.Task{
		WorkspaceID: workspaceID,
		UserID:      userID,
		Module:      "clip",
		SubMode:     "talking_render",
		Engine:      "media_worker",
		PricingKey:  "clip", PricingQuantity: 1,
		Title: "口播动效合成: " + taskLabel,
		Stage: "准备渲染参数",
		ParamsSnapshot: map[string]any{
			"project_id": req.ProjectID, "candidate_id": req.CandidateID, "source_kind": req.SourceKind,
			"template_id": req.TemplateID, "base_preset": tpl.BasePreset, "renderer": tpl.Renderer,
			"pack": tpl.Pack, "scene": tpl.Scene, "title": req.Title, "hero_eyebrow": req.HeroEyebrow,
			"video_asset_id": req.VideoAssetID, "image_asset_id": req.ImageAssetID, "audio_asset_id": req.AudioAssetID,
			"aspect_ratio": req.AspectRatio, "resolution": req.Resolution, "fps": req.FPS,
			"duration_sec": req.DurationSec, "enable_rmbg": req.EnableRMBG,
			"source_lang": req.SourceLang, "translate_zh": req.TranslateZH, "is_pure_music": req.IsPureMusic,
			"avatar_driver": req.AvatarDriver, "avatar_framing": req.AvatarFraming, "avatar_resolution": req.AvatarResolution,
			"stages": req.Stages, "orbit_tags": req.OrbitTags, "points": req.Points,
			"cards": req.Cards, "subtitles": req.Subtitles, "palette": req.Palette,
			"render_spec": req.RenderSpec, "config": req.Config,
		},
	})
	if err != nil {
		common.WriteTaskCreateError(w, err)
		return
	}
	if req.ProjectID != "" {
		_, _ = d.DB.Pool.Exec(r.Context(), `UPDATE clip_projects SET status='rendering', started_at=NOW(), finished_at=NULL, active_duration_ms=0, updated_at=NOW() WHERE id=$1`, req.ProjectID)
	}
	go executeTalkingTemplateRender(d, workspaceID, userID, task.ID, req)
	resp := map[string]any{
		"task_id":             task.ID,
		"template_id":         req.TemplateID,
		"base_preset":         tpl.BasePreset,
		"renderer":            tpl.Renderer,
		"status":              queue.StatusQueued,
		"auto_enrich_pending": autoEnrichPending,
	}
	if req.IsPureMusic && req.Title == "" {
		resp["suggestion"] = "纯音乐模式建议填写片名（最多 24 个字符），以展示更完整的开场大字效果"
	}
	common.OK(w, resp)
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

	var videoPath, imagePath, audioPath, fallbackName string
	var srcW, srcH int
	if req.VideoAssetID != "" {
		if ast, err := loadAsset(ctx, d, workspaceID, req.VideoAssetID); err == nil {
			fallbackName = ast.Filename
			srcW, srcH = ast.Width, ast.Height
			if ast.AssetType == "image" {
				imagePath = ast.AbsPath
			} else {
				videoPath = ast.AbsPath
			}
		}
	}
	if req.ImageAssetID != "" {
		if ast, err := loadAsset(ctx, d, workspaceID, req.ImageAssetID); err == nil {
			if fallbackName == "" {
				fallbackName = ast.Filename
			}
			if srcW == 0 || srcH == 0 {
				srcW, srcH = ast.Width, ast.Height
			}
			imagePath = ast.AbsPath
		}
	}
	if req.AudioAssetID != "" {
		if ast, err := loadAsset(ctx, d, workspaceID, req.AudioAssetID); err == nil {
			fallbackName = ast.Filename
			audioPath = ast.AbsPath
		}
	}
	if videoPath == "" && imagePath == "" {
		fail("未找到有效的视频或人像底源素材")
		return
	}

	tpl := resolveTalkingTemplateSpec(ctx, d, req.TemplateID)
	isTranslateZH := tpl.IsTranslateZH || (req.TranslateZH != nil && *req.TranslateZH)
	if req.TranslateZH != nil && !*req.TranslateZH {
		isTranslateZH = false
	}

	// 1. 缺省字幕时，自动调用本机 Faster-Whisper (:29196/v1/subtitles/extract) 抽词级字幕
	autoSubtitlesExtracted := false
	detectedLang := strings.TrimSpace(req.SourceLang)
	if len(req.Subtitles) == 0 && d.SRVOR != nil {
		asrSrcPath := audioPath
		if asrSrcPath == "" {
			asrSrcPath = videoPath
		}
		if asrSrcPath != "" {
			if st, sErr := os.Stat(asrSrcPath); sErr == nil && st.Size() > 0 && st.Size() <= 200<<20 {
				_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusRunning, 12, 1, 4, "Faster-Whisper 自动识别口播字幕", "", "", nil)
				asrLangs := normalizeTalkingASRLangs(detectedLang, isTranslateZH)
				if extracted, extErr := extractTalkingSubtitlesMultiLang(ctx, d, asrSrcPath, asrLangs, req.Title); extErr == nil {
					if l := strFromAny(extracted["language"]); l != "" {
						detectedLang = l
					} else if l := strFromAny(extracted["detected_language"]); l != "" {
						detectedLang = l
					}
					if cues := sanitizeSubtitleCues(extractCuesFromMap(extracted)); len(cues) > 0 {
						req.Subtitles = cues
						autoSubtitlesExtracted = true
					}
				}
			}
		}
	}

	// 2. 多语言译中 (translate-zh)：自动将英/日/韩/粤/繁译为简体中文字幕
	var originalSubtitles []SubtitleCueItem
	translatedToZH := false
	if isTranslateZH && len(req.Subtitles) > 0 {
		originalSubtitles = append([]SubtitleCueItem(nil), req.Subtitles...)
		_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusRunning, 22, 1, 4, "Qwen3.8-27B 多语言译中为简体字幕", "", "", nil)
		if zhCues, ok := translateCuesToSimplifiedChinese(ctx, d, workspaceID, detectedLang, req.Subtitles); ok {
			req.Subtitles = zhCues
			translatedToZH = true
		}
	}

	// 3. 零手填自动提炼：若片名/眉标/阶段/要点为空，调本机 Qwen3.8-27B（含规则兜底）提炼
	autoAIEnriched, pureMusicWarning := enrichTalkingElements(ctx, d, workspaceID, taskID, tpl, &req, fallbackName)

	// 4. 人物图配音自动活体驱动（默认 Wan2.2-S2V-14B）：将静态人像+音频先驱动为真实开口视频后再套用动效模板
	avatarDriverUsed, drivenAssetID, avatarDriverFallback := normalizeTalkingAvatarDriver(req.AvatarDriver), "", ""
	var avatarDriverElapsedMS int64
	if videoPath == "" && imagePath != "" && audioPath != "" && !req.IsPureMusic {
		drivenPath, dAssetID, usedEng, fbReason, dElapsed := driveTalkingPortraitIfNeeded(
			ctx, d, workspaceID, userID, taskID, &req, imagePath, audioPath,
		)
		avatarDriverUsed = usedEng
		drivenAssetID = dAssetID
		avatarDriverFallback = fbReason
		avatarDriverElapsedMS = dElapsed
		if drivenPath != "" {
			videoPath = drivenPath
			imagePath = ""
			audioPath = ""
		}
	}

	var wDim, hDim int
	ar := strings.ToLower(strings.TrimSpace(req.AspectRatio))
	if ar != "" && ar != "auto" && ar != "original" {
		wDim, hDim = resolveCanvasDims(req.AspectRatio, req.Resolution)
	} else if strings.TrimSpace(req.Resolution) != "" {
		inferred := "16:9"
		if srcH > srcW && srcW > 0 {
			inferred = "9:16"
		} else if srcW > 0 && srcW == srcH {
			inferred = "1:1"
		}
		wDim, hDim = resolveCanvasDims(inferred, req.Resolution)
	}
	enableRMBG := tpl.SupportsRMBG
	if req.EnableRMBG != nil {
		enableRMBG = *req.EnableRMBG
	}
	cfg := buildMergedTalkingConfig(tpl, &req)
	ptsAny := make([]any, 0, len(req.Points))
	for _, p := range req.Points {
		ptsAny = append(ptsAny, p)
	}
	mwReq := media.TalkingRenderRequest{
		TemplateID: tpl.TemplateID, BasePreset: tpl.BasePreset, Renderer: tpl.Renderer,
		Pack: tpl.Pack, Scene: tpl.Scene,
		Palette:     mergeTalkingMaps(tpl.Palette, req.Palette),
		RenderSpec:  mergeTalkingMaps(tpl.RenderSpec, req.RenderSpec),
		TranslateZH: isTranslateZH, SourceLang: detectedLang,
		Title: req.Title, Eyebrow: defaultClipStr(req.HeroEyebrow, req.Eyebrow),
		Stages: req.Stages, Points: ptsAny, AspectRatio: req.AspectRatio,
		VideoPath: videoPath, ImagePath: imagePath, AudioPath: audioPath,
		OutputPath: "", Width: wDim, Height: hDim, FPS: req.FPS,
		DurationSec: req.DurationSec, EnableRMBG: enableRMBG, Config: cfg,
	}
	if d.Config != nil && d.Config.SRVOR.SubtitleURL != "" {
		mwReq.RmbgEndpoint = strings.TrimRight(d.Config.SRVOR.SubtitleURL, "/")
	}

	outRel := filepath.Join("assets", workspaceID, "clip_output", fmt.Sprintf("render_%s.mp4", taskID))
	outAbs, err := d.Storage.SafePath(outRel)
	if err != nil {
		fail("生成输出路径失败: " + err.Error())
		return
	}
	_ = os.MkdirAll(filepath.Dir(outAbs), 0o755)
	mwReq.OutputPath = outAbs

	_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusRunning, 38, 2, 4, "渲染口播动效与硬字幕成片", "", "", nil)
	renderRes, err := d.Media.RenderTalkingTemplate(ctx, mwReq)
	if err != nil {
		fail("媒体侧车模板渲染失败: " + err.Error())
		return
	}
	outAsset, err := registerAssetAtPath(ctx, d, workspaceID, userID, "video", "clip_output", filepath.Base(outAbs), "video/mp4", req.ProjectID, outRel, outAbs, 0, "", map[string]any{
		"template_id": tpl.TemplateID, "preset": tpl.BasePreset, "renderer": tpl.Renderer, "pack": tpl.Pack, "variant": "packaged", "render_meta": renderRes,
	})
	if err != nil {
		fail(err.Error())
		return
	}

	// 7. 合成主视频 + 生成 SRT 字幕；先跳过一层缩进收口提取调用后的 else/if 闭括号
	// 若 extract 逻辑修改了嵌套层级，此处同步替换 clean_master 块为纯 FFmpeg 导出
	_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusRunning, 75, 3, 4, "纯 FFmpeg 快速生成无字幕干净母版与 SRT 字幕", "", outAsset.ID, nil)
	cleanRel := filepath.Join("assets", workspaceID, "clip_output", fmt.Sprintf("clean_%s.mp4", taskID))
	cleanAbs, _ := d.Storage.SafePath(cleanRel)
	var cleanAssetID, srtAssetID string
	if cleanMasterFFmpegExport(ctx, d, cleanAbs, videoPath, imagePath, audioPath, wDim, hDim, req.FPS, req.DurationSec) {
		if ca, err := registerAssetAtPath(ctx, d, workspaceID, userID, "video", "clip_output", filepath.Base(cleanAbs), "video/mp4", req.ProjectID, cleanRel, cleanAbs, 0, "", map[string]any{
			"template_id": tpl.TemplateID, "variant": "clean_master",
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
	payload := map[string]any{
		"output_asset_id": outAsset.ID, "output_url": videoURL, "video_url": videoURL,
		"clean_asset_id": cleanAssetID, "clean_url": assetDownloadURL(cleanAssetID),
		"srt_asset_id": srtAssetID, "srt_url": assetDownloadURL(srtAssetID),
		"auto_subtitles_extracted": autoSubtitlesExtracted, "auto_ai_enriched": autoAIEnriched,
		"translated_to_zh": translatedToZH, "detected_language": detectedLang,
		"subtitle_count": len(req.Subtitles), "subtitles": req.Subtitles,
		"template_id": tpl.TemplateID, "preset": tpl.BasePreset, "base_preset": tpl.BasePreset,
		"renderer": tpl.Renderer, "pack": tpl.Pack, "scene": tpl.Scene,
		"resolved_title": req.Title, "resolved_eyebrow": cfg["hero_eyebrow"],
		"resolved_stages": req.Stages, "resolved_points": req.Points,
		"rmbg": renderRes["rmbg"], "render_engine": renderRes["render_engine"],
		"avatar_driver_used": avatarDriverUsed, "avatar_driver_elapsed_ms": avatarDriverElapsedMS,
	}
	if drivenAssetID != "" {
		payload["driven_video_asset_id"] = drivenAssetID
		payload["driven_video_url"] = assetDownloadURL(drivenAssetID)
	}
	if avatarDriverFallback != "" {
		payload["avatar_driver_fallback_reason"] = avatarDriverFallback
	}
	if len(originalSubtitles) > 0 {
		payload["original_subtitles"] = originalSubtitles
	}
	if pureMusicWarning != "" {
		payload["pure_music_warning"] = pureMusicWarning
	}
	_ = d.Queue.UpdateProgress(context.Background(), workspaceID, taskID, queue.StatusCompleted, 100, 4, 4, "渲染交付完成", "", outAsset.ID, payload)
}

func mergeTalkingMaps(base, override map[string]any) map[string]any {
	if len(base) == 0 && len(override) == 0 {
		return nil
	}
	out := make(map[string]any, len(base)+len(override))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range override {
		if v != nil {
			out[k] = v
		}
	}
	return out
}

func buildMergedTalkingConfig(tpl resolvedTalkingTemplate, req *talkingRenderPayload) map[string]any {
	cfg := map[string]any{}
	if tpl.RenderSpec != nil {
		if mwCfg, ok := tpl.RenderSpec["media_worker_config"].(map[string]any); ok {
			for k, v := range mwCfg {
				switch k {
				case "hero_title", "topic", "hero_eyebrow", "eyebrow", "cards", "subtitles", "stages", "orbit_tags":
					continue
				}
				cfg[k] = v
			}
		}
	}
	for k, v := range req.Config {
		cfg[k] = v
	}
	if req.Title != "" {
		cfg["hero_title"] = req.Title
		if cfg["topic"] == nil || strFromAny(cfg["topic"]) == "" {
			cfg["topic"] = req.Title
		}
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
	if len(req.Points) > 0 {
		cfg["points"] = req.Points
	}
	// 严禁传 nil slice 序列化为 JSON null，否则 media-worker Pydantic list[SubtitleCue] 直接拒收 422
	cfg["subtitles"] = sanitizeSubtitleCues(req.Subtitles)
	return cfg
}

func cuesNeedZHTranslation(detectedLang string, cues []SubtitleCueItem) bool {
	lang := strings.ToLower(strings.TrimSpace(detectedLang))
	if lang != "" && lang != "zh" && lang != "zh-cn" && lang != "zh-hans" && lang != "cmn" && lang != "mandarin" {
		return true
	}
	var total, latin, nonHans int
	for _, c := range cues {
		for _, r := range c.Text {
			if unicode.IsSpace(r) || unicode.IsPunct(r) {
				continue
			}
			total++
			if (r >= 0x3040 && r <= 0x30ff) || (r >= 0xac00 && r <= 0xd7af) || strings.ContainsRune("嘅咗係唔喺咁嚟啲冇嘢佢喺邊點解", r) {
				nonHans++
			} else if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
				latin++
			}
		}
	}
	return nonHans > 0 || (total > 0 && float64(latin)/float64(total) > 0.35)
}

func translateCuesToSimplifiedChinese(ctx context.Context, d *common.Deps, workspaceID, detectedLang string, cues []SubtitleCueItem) ([]SubtitleCueItem, bool) {
	if len(cues) == 0 || d == nil || d.SRVOR == nil {
		return cues, false
	}
	if !cuesNeedZHTranslation(detectedLang, cues) {
		return cues, false
	}
	out := append([]SubtitleCueItem(nil), cues...)
	translatedAny := false
	const batchSize = 30
	for start := 0; start < len(out); start += batchSize {
		end := start + batchSize
		if end > len(out) {
			end = len(out)
		}
		var sb strings.Builder
		for i := start; i < end; i++ {
			sb.WriteString(fmt.Sprintf("[%d] %s\n", i, out[i].Text))
		}
		sysPrompt := "你是专业多语种视频字幕译制师。输入可能是英语、日语、韩语、粤语、繁体中文或普通话。请将每条字幕准确翻译为自然流畅、简练的简体中文。必须只输出严格 JSON 数组：[{\"index\":0,\"text\":\"简体中文字幕\"}]，index 必须与输入完全一致，不可合并或增删条目。"
		userPrompt := fmt.Sprintf("检测源语言：%s\n待译字幕：\n%s", defaultClipStr(detectedLang, "auto"), sb.String())
		raw, _, err := runLLMChat(ctx, d, workspaceID, "", "qwen3.8-27b", []srvor.ChatMessage{
			{Role: "system", Content: sysPrompt},
			{Role: "user", Content: userPrompt},
		}, 0.2, 4096)
		if err != nil || strings.TrimSpace(raw) == "" {
			continue
		}
		clean := extractJSONBlock(raw)
		type itemRow struct {
			Index int    `json:"index"`
			Text  string `json:"text"`
		}
		var rows []itemRow
		if json.Unmarshal([]byte(clean), &rows) != nil {
			var wrap struct {
				Items     []itemRow `json:"items"`
				Subtitles []itemRow `json:"subtitles"`
			}
			if json.Unmarshal([]byte(clean), &wrap) == nil {
				if len(wrap.Items) > 0 {
					rows = wrap.Items
				} else {
					rows = wrap.Subtitles
				}
			}
		}
		for _, row := range rows {
			txt := strings.TrimSpace(row.Text)
			if row.Index >= start && row.Index < end && txt != "" {
				out[row.Index].Text = txt
				translatedAny = true
			}
		}
	}
	return out, translatedAny
}

func truncateRunes(s string, maxLen int) string {
	r := []rune(strings.TrimSpace(s))
	if maxLen <= 0 || len(r) <= maxLen {
		return strings.TrimSpace(s)
	}
	return string(r[:maxLen])
}

func buildPureMusicTitle(filename, tplName string) string {
	base := strings.TrimSpace(strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename)))
	if base != "" && !strings.HasPrefix(strings.ToLower(base), "upload") && !strings.HasPrefix(strings.ToLower(base), "raw_") {
		return truncateRunes(base, 14)
	}
	if tplName != "" {
		return truncateRunes(tplName, 14)
	}
	return "口播精选时刻"
}

func enrichTalkingElementsFallback(tpl resolvedTalkingTemplate, req *talkingRenderPayload, fallbackName string) {
	if strings.TrimSpace(req.Title) == "" {
		picked := ""
		for _, c := range req.Subtitles {
			txt := strings.TrimSpace(c.Text)
			if txt == "" {
				continue
			}
			if strings.HasPrefix(txt, "大家好") || strings.HasPrefix(txt, "你好") || strings.HasPrefix(txt, "哈喽") || strings.HasPrefix(txt, "欢迎") {
				continue
			}
			picked = truncateRunes(txt, 14)
			break
		}
		if picked == "" && len(req.Subtitles) > 0 {
			picked = truncateRunes(req.Subtitles[0].Text, 14)
		}
		if picked == "" {
			picked = buildPureMusicTitle(fallbackName, tpl.Name)
		}
		req.Title = picked
	}
	if strings.TrimSpace(req.HeroEyebrow) == "" && strings.TrimSpace(req.Eyebrow) == "" {
		req.HeroEyebrow = "本期口播"
	}
	if len(req.Stages) == 0 && len(req.Subtitles) > 0 {
		req.Stages = []string{"01开场", "02拆解", "03重点", "04回顾"}
	}
	if len(req.OrbitTags) == 0 && len(req.Subtitles) > 0 {
		req.OrbitTags = []string{"核心观点", "原声节奏", "重点提炼", "双行字幕"}
	}
	if len(req.Cards) == 0 && len(req.Points) == 0 && len(req.Subtitles) > 0 {
		n := len(req.Subtitles)
		indices := []int{0}
		if n > 2 {
			indices = append(indices, n/2)
		}
		if n > 1 {
			indices = append(indices, n-1)
		}
		labels := []string{"开场引入", "核心拆解", "重点总结"}
		pts := make([]string, 0, len(indices))
		for i, idx := range indices {
			pts = append(pts, fmt.Sprintf("%s：%s", labels[i], truncateRunes(req.Subtitles[idx].Text, 18)))
		}
		req.Points = pts
		req.Cards = buildFloatingCardsFromPoints(pts)
	}
}

func enrichTalkingElements(
	ctx context.Context, d *common.Deps, workspaceID, taskID string,
	tpl resolvedTalkingTemplate, req *talkingRenderPayload, fallbackName string,
) (bool, string) {
	needTitle := strings.TrimSpace(req.Title) == ""
	needEyebrow := strings.TrimSpace(req.HeroEyebrow) == "" && strings.TrimSpace(req.Eyebrow) == ""
	needStages := len(req.Stages) == 0
	needCards := len(req.Cards) == 0 && len(req.Points) == 0
	if !needTitle && !needEyebrow && !needStages && !needCards {
		return false, ""
	}
	if len(req.Subtitles) == 0 {
		enrichTalkingElementsFallback(tpl, req, fallbackName)
		if needTitle {
			return false, "未识别到人声对白（疑似纯音乐模式），建议填写片名（≤24字）以获得更好的开场标题包装"
		}
		return false, ""
	}

	enriched := false
	if d != nil && d.SRVOR != nil {
		if taskID != "" && d.Queue != nil {
			_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusRunning, 28, 1, 4, "Qwen3.8-27B 自动提炼开场大字与阶段要点", "", "", nil)
		}
		var sb strings.Builder
		for i, c := range req.Subtitles {
			if i >= 60 {
				break
			}
			sb.WriteString(c.Text)
			sb.WriteByte('\n')
		}
		sysPrompt := "你是资深短视频包装策划。根据口播字幕，提炼精炼视觉包装文案，必须只输出严格 JSON 对象，不要解释：" +
			`{"title":"<=12字吸睛开场大字","eyebrow":"4-6字眉标","stages":["01开场","02拆解","03案例","04总结"],"orbit_tags":["词1","词2","词3","词4"],"points":["要点1：简短说明","要点2：简短说明","要点3：简短说明"]}`
		userPrompt := fmt.Sprintf("模板：%s (%s)\n已有片名：%s\n口播字幕：\n%s", tpl.Name, tpl.TemplateID, req.Title, sb.String())
		if raw, _, err := runLLMChat(ctx, d, workspaceID, "", "qwen3.8-27b", []srvor.ChatMessage{
			{Role: "system", Content: sysPrompt},
			{Role: "user", Content: userPrompt},
		}, 0.25, 2048); err == nil && strings.TrimSpace(raw) != "" {
			var parsed struct {
				Title     string   `json:"title"`
				Eyebrow   string   `json:"eyebrow"`
				Stages    []string `json:"stages"`
				OrbitTags []string `json:"orbit_tags"`
				Points    []string `json:"points"`
			}
			if json.Unmarshal([]byte(extractJSONBlock(raw)), &parsed) == nil {
				if needTitle && strings.TrimSpace(parsed.Title) != "" {
					req.Title = truncateRunes(parsed.Title, 24)
					enriched = true
				}
				if needEyebrow && strings.TrimSpace(parsed.Eyebrow) != "" {
					req.HeroEyebrow = truncateRunes(parsed.Eyebrow, 12)
					enriched = true
				}
				if needStages && len(parsed.Stages) > 0 {
					req.Stages = parsed.Stages
					enriched = true
				}
				if len(req.OrbitTags) == 0 && len(parsed.OrbitTags) > 0 {
					req.OrbitTags = parsed.OrbitTags
					enriched = true
				}
				if needCards && len(parsed.Points) > 0 {
					req.Points = parsed.Points
					req.Cards = buildFloatingCardsFromPoints(parsed.Points)
					enriched = true
				}
			}
		}
	}
	enrichTalkingElementsFallback(tpl, req, fallbackName)
	return enriched, ""
}

type talkingTaskSnapshot struct {
	TaskID        string         `json:"task_id"`
	Status        string         `json:"status"`
	Title         string         `json:"title"`
	OutputAssetID string         `json:"output_asset_id"`
	Params        map[string]any `json:"params_snapshot"`
	Result        map[string]any `json:"result_payload"`
	CreatedAt     time.Time      `json:"created_at"`
}

func loadLastTalkingRenderTask(ctx context.Context, d *common.Deps, workspaceID, taskID string, completedOnly bool) (*talkingTaskSnapshot, error) {
	if d == nil || d.DB == nil || d.DB.Pool == nil {
		return nil, fmt.Errorf("数据库未连接")
	}
	var snap talkingTaskSnapshot
	var paramsRaw, resRaw []byte
	var err error
	if strings.TrimSpace(taskID) != "" {
		err = d.DB.Pool.QueryRow(ctx, `
			SELECT id, status, title, COALESCE(output_asset_id,''), params_snapshot, result_payload, created_at
			FROM generation_tasks
			WHERE id=$1 AND workspace_id=$2 AND module='clip' AND sub_mode='talking_render'
		`, strings.TrimSpace(taskID), workspaceID).Scan(&snap.TaskID, &snap.Status, &snap.Title, &snap.OutputAssetID, &paramsRaw, &resRaw, &snap.CreatedAt)
	} else {
		query := `
			SELECT id, status, title, COALESCE(output_asset_id,''), params_snapshot, result_payload, created_at
			FROM generation_tasks
			WHERE workspace_id=$1 AND module='clip' AND sub_mode='talking_render'
		`
		if completedOnly {
			query += ` AND status='completed'`
		}
		query += ` ORDER BY CASE WHEN status='completed' THEN 0 ELSE 1 END, created_at DESC LIMIT 1`
		err = d.DB.Pool.QueryRow(ctx, query, workspaceID).Scan(&snap.TaskID, &snap.Status, &snap.Title, &snap.OutputAssetID, &paramsRaw, &resRaw, &snap.CreatedAt)
	}
	if err != nil {
		return nil, fmt.Errorf("未找到可复用的口播任务记录")
	}
	snap.Params = unmarshalJSONOr(paramsRaw, map[string]any{})
	snap.Result = unmarshalJSONOr(resRaw, map[string]any{})
	return &snap, nil
}

func mergeReqFromTalkingSnapshot(req *talkingRenderPayload, snap *talkingTaskSnapshot) {
	if req == nil || snap == nil {
		return
	}
	var prev talkingRenderPayload
	if b, err := json.Marshal(snap.Params); err == nil {
		_ = json.Unmarshal(b, &prev)
	}
	if req.VideoAssetID == "" && req.ImageAssetID == "" {
		req.VideoAssetID = prev.VideoAssetID
		req.ImageAssetID = prev.ImageAssetID
		if req.AudioAssetID == "" {
			req.AudioAssetID = prev.AudioAssetID
		}
	}
	if req.TemplateID == "" {
		req.TemplateID = prev.TemplateID
	}
	if req.AspectRatio == "" {
		req.AspectRatio = prev.AspectRatio
	}
	if req.Resolution == "" {
		req.Resolution = prev.Resolution
	}
	if req.SourceKind == "" {
		req.SourceKind = prev.SourceKind
	}
	if req.SourceLang == "" {
		req.SourceLang = defaultClipStr(strFromAny(snap.Result["detected_language"]), prev.SourceLang)
	}
	if req.TranslateZH == nil && prev.TranslateZH != nil {
		v := *prev.TranslateZH
		req.TranslateZH = &v
	}
	if !req.IsPureMusic && prev.IsPureMusic {
		req.IsPureMusic = true
	}
	if !req.RequireTitleOnMusic && prev.RequireTitleOnMusic {
		req.RequireTitleOnMusic = true
	}
	if req.FPS <= 0 && prev.FPS > 0 {
		req.FPS = prev.FPS
	}
	if req.DurationSec <= 0 && prev.DurationSec > 0 {
		req.DurationSec = prev.DurationSec
	}
	if req.EnableRMBG == nil && prev.EnableRMBG != nil {
		v := *prev.EnableRMBG
		req.EnableRMBG = &v
	}
	if req.AvatarDriver == "" {
		req.AvatarDriver = prev.AvatarDriver
	}
	if req.AvatarFraming == "" {
		req.AvatarFraming = prev.AvatarFraming
	}
	if req.AvatarResolution == "" {
		req.AvatarResolution = prev.AvatarResolution
	}
	if req.Title == "" {
		req.Title = defaultClipStr(strFromAny(snap.Result["resolved_title"]), prev.Title)
	}
	if req.HeroEyebrow == "" && req.Eyebrow == "" {
		req.HeroEyebrow = defaultClipStr(strFromAny(snap.Result["resolved_eyebrow"]), prev.HeroEyebrow)
	}
	if len(req.Stages) == 0 {
		if len(prev.Stages) > 0 {
			req.Stages = append([]string(nil), prev.Stages...)
		} else {
			req.Stages = stringSliceFromAny(snap.Result["resolved_stages"])
		}
	}
	if len(req.OrbitTags) == 0 {
		if len(prev.OrbitTags) > 0 {
			req.OrbitTags = append([]string(nil), prev.OrbitTags...)
		} else {
			req.OrbitTags = stringSliceFromAny(snap.Result["resolved_orbit_tags"])
		}
	}
	if len(req.Points) == 0 {
		if len(prev.Points) > 0 {
			req.Points = append([]string(nil), prev.Points...)
		} else {
			req.Points = stringSliceFromAny(snap.Result["resolved_points"])
		}
	}
	if len(req.Cards) == 0 && len(prev.Cards) > 0 {
		if b, err := json.Marshal(prev.Cards); err == nil {
			_ = json.Unmarshal(b, &req.Cards)
		}
	}
	if len(req.Palette) == 0 && len(prev.Palette) > 0 {
		if b, err := json.Marshal(prev.Palette); err == nil {
			_ = json.Unmarshal(b, &req.Palette)
		}
	}
	if len(req.RenderSpec) == 0 && len(prev.RenderSpec) > 0 {
		if b, err := json.Marshal(prev.RenderSpec); err == nil {
			_ = json.Unmarshal(b, &req.RenderSpec)
		}
	}
	if len(req.Config) == 0 && len(prev.Config) > 0 {
		if b, err := json.Marshal(prev.Config); err == nil {
			_ = json.Unmarshal(b, &req.Config)
		}
	}
	if len(req.Subtitles) == 0 {
		if len(prev.Subtitles) > 0 {
			req.Subtitles = prev.Subtitles
		} else if rawSubs, ok := snap.Result["subtitles"]; ok {
			if b, err := json.Marshal(rawSubs); err == nil {
				var cues []SubtitleCueItem
				if json.Unmarshal(b, &cues) == nil {
					req.Subtitles = sanitizeSubtitleCues(cues)
				}
			}
		}
	}
}

func applyTalkingRenderReuse(ctx context.Context, d *common.Deps, workspaceID string, req *talkingRenderPayload) error {
	snap, err := loadLastTalkingRenderTask(ctx, d, workspaceID, req.ReuseTaskID, false)
	if err != nil {
		return err
	}
	mergeReqFromTalkingSnapshot(req, snap)
	return nil
}

// HandleGetLastTalkingRender 查询最近一次口播模板渲染参数与结果，支持前端一键加载或复用。
func HandleGetLastTalkingRender(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		taskID := strings.TrimSpace(r.URL.Query().Get("task_id"))
		completedOnly := r.URL.Query().Get("completed") == "1"
		snap, err := loadLastTalkingRenderTask(r.Context(), d, claims.WorkspaceID, taskID, completedOnly)
		if err != nil {
			common.OK(w, map[string]any{"found": false})
			return
		}
		var reuseReq talkingRenderPayload
		mergeReqFromTalkingSnapshot(&reuseReq, snap)
		outURL := strFromAny(snap.Result["output_url"])
		if outURL == "" && snap.OutputAssetID != "" {
			outURL = assetDownloadURL(snap.OutputAssetID)
		}
		common.OK(w, map[string]any{
			"found":           true,
			"task_id":         snap.TaskID,
			"status":          snap.Status,
			"title":           snap.Title,
			"output_asset_id": snap.OutputAssetID,
			"output_url":      outURL,
			"clean_url":       strFromAny(snap.Result["clean_url"]),
			"srt_url":         strFromAny(snap.Result["srt_url"]),
			"params_snapshot": snap.Params,
			"result_payload":  snap.Result,
			"reuse_payload":   reuseReq,
			"created_at":      snap.CreatedAt,
		})
	}
}

// HandleReuseTalkingRender 一键复用最近一次（或指定）口播任务的参数或生成结果。
func HandleReuseTalkingRender(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		var req struct {
			talkingRenderPayload
			TaskID string `json:"task_id"`
			Mode   string `json:"mode"` // params | result
		}
		if r.ContentLength > 0 {
			if err := common.DecodeJSON(r, &req); err != nil {
				common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
				return
			}
		}
		targetID := defaultClipStr(req.TaskID, req.ReuseTaskID)
		snap, err := loadLastTalkingRenderTask(r.Context(), d, claims.WorkspaceID, targetID, strings.EqualFold(req.Mode, "result"))
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, err.Error())
			return
		}
		if strings.EqualFold(strings.TrimSpace(req.Mode), "result") && snap.Status == queue.StatusCompleted {
			common.OK(w, map[string]any{
				"reused_mode": "result", "task_id": snap.TaskID, "status": snap.Status,
				"output_asset_id": snap.OutputAssetID, "result_payload": snap.Result,
			})
			return
		}
		mergeReqFromTalkingSnapshot(&req.talkingRenderPayload, snap)
		if len([]rune(strings.TrimSpace(req.Title))) > 24 {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "口播片名不能超过 24 字")
			return
		}
		if req.VideoAssetID == "" && req.ImageAssetID == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "原口播任务缺少可用底源素材，请重新上传")
			return
		}
		submitTalkingRenderTask(w, r, d, claims.WorkspaceID, claims.UserID, req.talkingRenderPayload)
	}
}

// normalizeTalkingASRLangs 解析口播 ASR（自动语音识别）语言参数；放开 translate-zh 多语种限制，支持 20 语种及 auto 检测。
func normalizeTalkingASRLangs(raw string, isTranslateZH bool) string {
	validLangs := map[string]string{
		"zh": "zh", "zh-cn": "zh", "zh_cn": "zh", "zh-hans": "zh",
		"en": "en", "en-us": "en", "en-gb": "en",
		"ja": "ja", "jp": "ja",
		"ko": "ko", "kr": "ko",
		"yue": "yue", "zh-hk": "yue", "cantonese": "yue",
		"fr": "fr", "de": "de", "es": "es", "ru": "ru",
		"th": "th", "ar": "ar", "pt": "pt", "it": "it",
		"vi": "vi", "id": "id", "ms": "ms", "nl": "nl",
		"pl": "pl", "tr": "tr", "auto": "auto",
	}
	seen := make(map[string]struct{}, 8)
	allowed := make([]string, 0, 8)
	for _, part := range strings.FieldsFunc(strings.ToLower(raw), func(r rune) bool {
		return r == ',' || r == ' ' || r == ';'
	}) {
		norm, ok := validLangs[strings.TrimSpace(part)]
		if !ok {
			continue
		}
		if norm == "auto" && !isTranslateZH {
			continue
		}
		if _, exists := seen[norm]; exists {
			continue
		}
		seen[norm] = struct{}{}
		allowed = append(allowed, norm)
	}
	if len(allowed) > 0 {
		return strings.Join(allowed, ",")
	}
	if isTranslateZH {
		return "zh,en,ja,ko,yue"
	}
	return "zh"
}
