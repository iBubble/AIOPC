package handlers_clip_ops

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/media"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/srvor"
)

func handleAnalysisExtract(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		var req struct {
			AssetID       string   `json:"asset_id"`
			SourceAssetID string   `json:"source_asset_id"` // 兼容视频分析前端字段
			VideoID       string   `json:"video_asset_id"`
			ExtractType   string   `json:"extract_type"` // white_model | depth | camera_motion | audio_storyboard | four_dim | all
			Dimensions    []string `json:"dimensions"`
			Name          string   `json:"name"`
			SourceName    string   `json:"source_name"` // 兼容视频分析前端字段
			LongSide      int      `json:"long_side"`   // 512 | 768
			WindowSec     int      `json:"window_sec"`
			Duration      float64  `json:"duration"`
			KeepAudio     bool     `json:"keep_audio"`
			PreferCPU     bool     `json:"prefer_cpu"`
			Stride        int      `json:"stride"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		assetID := strings.TrimSpace(req.AssetID)
		if assetID == "" {
			assetID = strings.TrimSpace(req.SourceAssetID)
		}
		if assetID == "" {
			assetID = strings.TrimSpace(req.VideoID)
		}
		if assetID == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "必须提供源视频 asset_id")
			return
		}
		if strings.TrimSpace(req.Name) == "" {
			req.Name = strings.TrimSpace(req.SourceName)
		}
		extType := strings.ToLower(strings.TrimSpace(req.ExtractType))
		if extType == "" && len(req.Dimensions) == 1 {
			extType = strings.ToLower(strings.TrimSpace(req.Dimensions[0]))
		} else if extType == "" && len(req.Dimensions) > 1 {
			extType = "four_dim"
		}
		if extType == "" {
			extType = "white_model"
		}
		switch extType {
		case "white_model", "clay_white_model":
			extType = "white_model"
		case "depth", "camera_motion", "audio_storyboard", "four_dim", "all":
		default:
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "extract_type 仅支持 white_model / depth / camera_motion / audio_storyboard / four_dim")
			return
		}
		if req.LongSide != 768 {
			req.LongSide = 512
		}
		if req.WindowSec != 8 {
			req.WindowSec = 5
		}
		if req.Stride <= 0 {
			req.Stride = 3
		}
		if strings.TrimSpace(req.Name) == "" {
			req.Name = "四维分析_" + extType + "_" + time.Now().Format("150405")
		}

		task, err := d.Queue.Create(r.Context(), &queue.Task{
			WorkspaceID: claims.WorkspaceID, UserID: claims.UserID,
			Module: "analysis", SubMode: extType, Engine: "srvor_local",
			PricingKey: "analysis", PricingQuantity: 1,
			Title: "视频四维结构拆解: " + req.Name, Stage: "加载源视频素材",
			ParamsSnapshot: map[string]any{
				"asset_id": assetID, "extract_type": extType, "dimensions": req.Dimensions,
				"name": req.Name, "long_side": req.LongSide, "window_sec": req.WindowSec,
				"duration": req.Duration, "keep_audio": req.KeepAudio, "prefer_cpu": req.PreferCPU,
				"stride": req.Stride,
			},
		})
		if err != nil {
			common.WriteTaskCreateError(w, err)
			return
		}
		go executeAnalysisExtractWithResume(d, claims.WorkspaceID, claims.UserID, task.ID, assetID, extType, req.Dimensions, req.Name, req.LongSide, req.WindowSec, req.Duration, req.KeepAudio, req.PreferCPU, req.Stride, false)
		common.OK(w, map[string]any{"task_id": task.ID, "extract_type": extType, "name": req.Name, "status": queue.StatusQueued})
	}
}

func executeAnalysisExtract(
	d *common.Deps, workspaceID, userID, taskID, assetID, extType string, dimensions []string, name string,
	longSide, windowSec int, duration float64, keepAudio, preferCPU bool, stride int,
) {
	executeAnalysisExtractWithResume(d, workspaceID, userID, taskID, assetID, extType, dimensions, name, longSide, windowSec, duration, keepAudio, preferCPU, stride, false)
}

func executeAnalysisExtractWithResume(
	d *common.Deps, workspaceID, userID, taskID, assetID, extType string, dimensions []string, name string,
	longSide, windowSec int, duration float64, keepAudio, preferCPU bool, stride int, resume bool,
) {
	defer recoverClipOpsPanic(d, workspaceID, taskID, "视频结构提取", nil)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	d.Queue.RegisterWorkspaceCancel(workspaceID, taskID, cancel)
	defer d.Queue.UnregisterCancel(taskID)

	fail := func(msg string) { failTaskSafe(d, workspaceID, taskID, msg) }
	src, err := loadAsset(ctx, d, workspaceID, assetID)
	if err != nil || src.AbsPath == "" {
		fail("源视频资产不存在或未落盘")
		return
	}

	payload := map[string]any{"extract_type": extType, "source_asset_id": assetID}
	var primaryAsset *assetRecord
	var primaryTplID string
	var doneDims []map[string]any
	if resume && d != nil && d.DB != nil && d.DB.Pool != nil {
		var prevRaw []byte
		if qErr := d.DB.Pool.QueryRow(ctx, `SELECT result_payload FROM generation_tasks WHERE id=$1 AND workspace_id=$2`, taskID, workspaceID).Scan(&prevRaw); qErr == nil && len(prevRaw) > 0 {
			prev := map[string]any{}
			if json.Unmarshal(prevRaw, &prev) == nil {
				for _, k := range []string{"clay_white_model", "depth", "camera_motion", "audio_storyboard", "engine", "degraded", "degraded_reason", "motion_template_id"} {
					if v, ok := prev[k]; ok && v != nil {
						payload[k] = v
					}
				}
				if aid := strFromAny(prev["output_asset_id"]); aid != "" {
					if ast, aErr := loadAsset(ctx, d, workspaceID, aid); aErr == nil {
						primaryAsset = ast
					}
				}
				primaryTplID = strFromAny(prev["motion_template_id"])
				if rawDims, ok := prev["dimensions"].([]any); ok {
					for _, raw := range rawDims {
						if m, ok := raw.(map[string]any); ok {
							doneDims = append(doneDims, m)
						}
					}
				}
			}
		}
	}
	saveDimProgress := func(pct, step int, stage string) {
		payload["dimensions"] = doneDims
		outID := ""
		if primaryAsset != nil {
			outID = primaryAsset.ID
		}
		_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusSegmented, pct, step, 4, stage, "", outID, payload)
	}

	dimSet := map[string]bool{}
	for _, dim := range dimensions {
		k := strings.ToLower(strings.TrimSpace(dim))
		if k == "clay_white_model" {
			k = "white_model"
		}
		if k != "" {
			dimSet[k] = true
		}
	}
	allDim := extType == "four_dim" || extType == "all"
	needWM := extType == "white_model" || dimSet["white_model"] || (allDim && len(dimSet) == 0)
	needDepth := extType == "depth" || dimSet["depth"] || (allDim && len(dimSet) == 0)
	needCam := extType == "camera_motion" || dimSet["camera_motion"] || (allDim && len(dimSet) == 0)
	needAudio := extType == "audio_storyboard" || dimSet["audio_storyboard"] || (allDim && len(dimSet) == 0)

	execStart := time.Now()
	if needWM {
		if resume && payload["clay_white_model"] != nil {
			saveDimProgress(25, 1, "已复用断点粘土白模结果")
		} else {
			_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusRunning, 20, 1, 4, "提取粘土白模 (white_model)", "", "", nil)
			wmAst, wmTplID, wmMeta, wmErr := runWhiteModelExtraction(ctx, d, workspaceID, userID, taskID, src, name, longSide, windowSec, duration, keepAudio, preferCPU, stride)
			if wmErr != nil {
				fail("粘土白模提取失败: " + wmErr.Error())
				return
			}
			primaryAsset, primaryTplID = wmAst, wmTplID
			payload["clay_white_model"] = wmMeta
			payload["engine"] = wmMeta["engine"]
			payload["degraded"] = wmMeta["degraded"]
			payload["degraded_reason"] = wmMeta["degraded_reason"]
			if wmTplID != "" {
				payload["motion_template_id"] = wmTplID
			}
			wmOutID := ""
			if wmAst != nil {
				wmOutID = wmAst.ID
			}
			doneDims = append(doneDims, map[string]any{
				"index": 1, "key": "white_model", "label": "粘土白模", "asset_id": wmOutID, "status": queue.StatusCompleted,
			})
			saveDimProgress(32, 1, "粘土白模提取完成")
		}
	}
	if needDepth {
		if resume && payload["depth"] != nil {
			saveDimProgress(50, 2, "已复用断点时序深度结果")
		} else {
			_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusRunning, 45, 2, 4, "提取时序黑白深度视频 (depth)", "", "", nil)
			dpAst, dpTplID, dpMeta, dpErr := runDepthExtraction(ctx, d, workspaceID, userID, taskID, src, name, longSide, windowSec)
			if dpErr != nil {
				fail("时序深度提取失败: " + dpErr.Error())
				return
			}
			if primaryAsset == nil {
				primaryAsset, primaryTplID = dpAst, dpTplID
				payload["engine"] = dpMeta["engine"]
				payload["degraded"] = dpMeta["degraded"]
				payload["degraded_reason"] = dpMeta["degraded_reason"]
				if dpTplID != "" {
					payload["motion_template_id"] = dpTplID
				}
			}
			payload["depth"] = dpMeta
			dpOutID := ""
			if dpAst != nil {
				dpOutID = dpAst.ID
			}
			doneDims = append(doneDims, map[string]any{
				"index": 2, "key": "depth", "label": "时序黑白深度", "asset_id": dpOutID, "status": queue.StatusCompleted,
			})
			saveDimProgress(58, 2, "时序黑白深度提取完成")
		}
	}
	if needCam {
		if resume && payload["camera_motion"] != nil {
			saveDimProgress(72, 3, "已复用断点运镜动作分析")
		} else {
			_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusRunning, 68, 3, 4, "拆解运镜与动作曲线 (camera_motion)", "", "", nil)
			payload["camera_motion"] = extractCameraMotionDimension(ctx, d, workspaceID, src)
			doneDims = append(doneDims, map[string]any{
				"index": 3, "key": "camera_motion", "label": "运镜动作曲线", "status": queue.StatusCompleted,
			})
			saveDimProgress(75, 3, "运镜动作拆解完成")
		}
	}
	if needAudio {
		if resume && payload["audio_storyboard"] != nil {
			saveDimProgress(90, 4, "已复用断点声音与分镜分析")
		} else {
			_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusRunning, 85, 4, 4, "拆解声音与逐镜分镜 (audio_storyboard)", "", "", nil)
			payload["audio_storyboard"] = extractAudioStoryboardDimension(ctx, d, workspaceID, src)
			doneDims = append(doneDims, map[string]any{
				"index": 4, "key": "audio_storyboard", "label": "声音与逐镜分镜", "status": queue.StatusCompleted,
			})
			saveDimProgress(92, 4, "声音分镜拆解完成")
		}
	}
	payload["dimensions"] = doneDims

	outID, videoURL := "", ""
	if primaryAsset != nil {
		outID = primaryAsset.ID
		videoURL = assetDownloadURL(outID)
	}
	if primaryTplID != "" {
		payload["motion_template_id"] = primaryTplID
	}
	if outID != "" {
		payload["output_asset_id"] = outID
		payload["video_url"] = videoURL
	}
	if strFromAny(payload["engine"]) == "" {
		payload["engine"] = "qwen3.8_four_dim"
	}
	finishTime := time.Now()
	genStartedAt, genDurMs := execStart, finishTime.Sub(execStart).Milliseconds()
	if d != nil && d.DB != nil && d.DB.Pool != nil {
		var tStart, tActiveStart *time.Time
		var tActiveDur int64
		if qErr := d.DB.Pool.QueryRow(ctx, `SELECT started_at, active_started_at, COALESCE(active_duration_ms, 0) FROM generation_tasks WHERE id=$1 AND workspace_id=$2`, taskID, workspaceID).Scan(&tStart, &tActiveStart, &tActiveDur); qErr == nil {
			if tStart != nil && !tStart.IsZero() {
				genStartedAt = *tStart
			}
			if computed := queue.ComputeGenerationDurationMs(queue.StatusRunning, tActiveDur, tActiveStart, finishTime); computed > 0 {
				genDurMs = computed
			}
		}
	}
	payload["generation_started_at"] = genStartedAt.UTC().Format(time.RFC3339)
	payload["generation_finished_at"] = finishTime.UTC().Format(time.RFC3339)
	payload["generation_duration_ms"] = genDurMs
	persistAnalysisHistoryReport(ctx, d, workspaceID, userID, extType, primaryTplID, name, src, primaryAsset, payload)
	_ = d.Queue.UpdateProgress(context.Background(), workspaceID, taskID, queue.StatusCompleted, 100, 4, 4, "视频四维结构拆解完成", "", outID, payload)
}

// materializeExtractedVideo 严格落盘上游真实返回的人体白模视频字节/文件/URL，严禁静默复制彩色原片冒充白模！
func materializeExtractedVideo(ctx context.Context, res map[string]any, outAbs string) error {
	for _, k := range []string{"video_b64", "mp4_b64", "b64"} {
		if b64 := strFromAny(res[k]); b64 != "" {
			if raw, err := base64.StdEncoding.DecodeString(b64); err == nil && len(raw) > 0 {
				return os.WriteFile(outAbs, raw, 0o644)
			}
		}
	}
	for _, k := range []string{"output_path", "video_path", "file_path"} {
		if p := strFromAny(res[k]); p != "" {
			if raw, err := os.ReadFile(p); err == nil && len(raw) > 0 {
				return os.WriteFile(outAbs, raw, 0o644)
			}
		}
	}
	for _, k := range []string{"video_url", "download_url", "url"} {
		if u := strFromAny(res[k]); strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") {
			if _, err := downloadURLToTemp(ctx, u, outAbs); err == nil {
				if st, stErr := os.Stat(outAbs); stErr == nil && st.Size() > 0 {
					return nil
				}
			}
		}
	}
	if errMsg := strFromAny(res["error"]); errMsg != "" {
		return fmt.Errorf("白模上游返回错误: %s", errMsg)
	}
	return fmt.Errorf("白模上游未返回有效视频产物（缺少 video_b64/output_path/video_url），拒绝复制原彩色视频冒充白模")
}

// generateTemporalDepthVideo 严格调用 media-worker /internal/v1/depth（优先走 :29196 Depth-Anything-V2-Small），严禁灰度滤镜兜底！
func generateTemporalDepthVideo(ctx context.Context, d *common.Deps, srcAbs, outAbs string, longSide int) (map[string]any, error) {
	if d == nil || d.Media == nil {
		return nil, fmt.Errorf("媒体侧车客户端未初始化，无法调用 /internal/v1/depth")
	}
	if longSide <= 0 {
		longSide = 768
	}
	subURL := ""
	if d.Config != nil {
		subURL = strings.TrimRight(d.Config.SRVOR.SubtitleURL, "/")
	}
	depthReq := media.DepthExtractRequest{
		InputPath:          srcAbs,
		OutputPath:         outAbs,
		MaxWidth:           longSide,
		Stride:             3,
		EnableRMBG:         true,
		RmbgEndpoint:       subURL,
		SubtitleEndpoint:   subURL,
		WhitemodelEndpoint: subURL,
	}
	mwOut, err := d.Media.ExtractDepth(ctx, depthReq)
	if err != nil {
		return nil, fmt.Errorf("media-worker /internal/v1/depth 调用失败: %w", err)
	}
	st, stErr := os.Stat(outAbs)
	if stErr != nil || st.Size() == 0 {
		return nil, fmt.Errorf("media-worker /internal/v1/depth 未生成有效深度视频文件")
	}
	return mwOut, nil
}

func runWhiteModelExtraction(
	ctx context.Context, d *common.Deps, workspaceID, userID, taskID string, src *assetRecord, name string,
	longSide, windowSec int, duration float64, keepAudio, preferCPU bool, stride int,
) (*assetRecord, string, map[string]any, error) {
	genStart := time.Now()
	outRel := filepath.Join("assets", workspaceID, "motion_templates", fmt.Sprintf("white_model_%s.mp4", taskID))
	outAbs, _ := d.Storage.SafePath(outRel)
	_ = os.MkdirAll(filepath.Dir(outAbs), 0o755)
	reqDur := duration
	if reqDur <= 0 && windowSec > 0 {
		reqDur = float64(windowSec)
	}
	engine, degraded, reason := "srvor_whitemodel_onnx", false, ""
	var rawMeta map[string]any
	srvorOK := false
	if !preferCPU && d.SRVOR != nil {
		if rawVid, rErr := os.ReadFile(src.AbsPath); rErr == nil {
			if res, err := d.SRVOR.GenerateWhiteModel(ctx, srvor.FilePart{Filename: src.Filename, Data: rawVid}, "subject_clay", reqDur, keepAudio, stride); err == nil {
				if materializeExtractedVideo(ctx, res, outAbs) == nil {
					srvorOK = true
					rawMeta = res
				}
			} else {
				reason = err.Error()
			}
		}
	}
	if !srvorOK {
		if d.Media == nil {
			return nil, "", nil, fmt.Errorf("白模提取失败: %s", reason)
		}
		subURL := ""
		if d.Config != nil {
			subURL = strings.TrimRight(d.Config.SRVOR.SubtitleURL, "/")
		}
		mwOut, err := d.Media.GenerateWhiteModel(ctx, media.WhiteModelRequest{
			InputPath: src.AbsPath, OutputPath: outAbs, Mode: "clay_white_model",
			MaxWidth: longSide, Stride: stride, EnableRMBG: true,
			RmbgEndpoint: subURL, SubtitleEndpoint: subURL, WhitemodelEndpoint: subURL, KeepAudio: keepAudio,
		})
		if err != nil {
			return nil, "", nil, fmt.Errorf("白模侧车回退失败: %w", err)
		}
		if st, sErr := os.Stat(outAbs); sErr != nil || st.Size() == 0 {
			return nil, "", nil, fmt.Errorf("白模视频落盘为空")
		}
		rawMeta = mwOut
		if eng := strFromAny(mwOut["engine"]); eng != "" {
			engine = eng
		} else {
			engine = "cpu_clay_normal_ao"
		}
		if b, ok := mwOut["degraded"].(bool); ok {
			degraded = b
		} else {
			degraded = engine != "srvor_whitemodel_onnx"
		}
		if r := strFromAny(mwOut["degraded_reason"]); r != "" {
			reason = r
		}
	}
	genEnd := time.Now()
	genDurMs := genEnd.Sub(genStart).Milliseconds()
	meta := map[string]any{
		"extract_type": "white_model", "source_asset_id": src.ID, "engine": engine,
		"degraded": degraded, "degraded_reason": reason, "detail": rawMeta,
		"generation_started_at":  genStart.UTC().Format(time.RFC3339),
		"generation_finished_at": genEnd.UTC().Format(time.RFC3339),
		"generation_duration_ms": genDurMs,
	}
	ast, err := registerAssetAtPath(ctx, d, workspaceID, userID, "video", "clip_output", filepath.Base(outAbs), "video/mp4", "", outRel, outAbs, 0, "", meta)
	if err != nil {
		return nil, "", nil, err
	}
	tplID := saveMotionTemplateRecord(ctx, d, workspaceID, name+" (粘土白模)", "white_model", src.ID, ast.ID, longSide, windowSec, meta)
	recordAssetLineageEdge(ctx, d, workspaceID, src.ID, ast.ID, "analysis_white_model", taskID, map[string]any{"engine": engine})
	return ast, tplID, map[string]any{
		"motion_template_id": tplID, "output_asset_id": ast.ID, "video_url": assetDownloadURL(ast.ID),
		"engine": engine, "degraded": degraded, "degraded_reason": reason,
	}, nil
}

func runDepthExtraction(
	ctx context.Context, d *common.Deps, workspaceID, userID, taskID string, src *assetRecord, name string, longSide, windowSec int,
) (*assetRecord, string, map[string]any, error) {
	genStart := time.Now()
	outRel := filepath.Join("assets", workspaceID, "motion_templates", fmt.Sprintf("depth_%s.mp4", taskID))
	outAbs, _ := d.Storage.SafePath(outRel)
	_ = os.MkdirAll(filepath.Dir(outAbs), 0o755)
	depthMeta, err := generateTemporalDepthVideo(ctx, d, src.AbsPath, outAbs, longSide)
	if err != nil {
		return nil, "", nil, err
	}
	genEnd := time.Now()
	genDurMs := genEnd.Sub(genStart).Milliseconds()
	engine := strFromAny(depthMeta["engine"])
	if engine == "" {
		engine = "cpu_temporal_depth"
	}
	degraded, _ := depthMeta["degraded"].(bool)
	reason := strFromAny(depthMeta["degraded_reason"])
	meta := map[string]any{
		"extract_type": "depth", "source_asset_id": src.ID, "engine": engine,
		"degraded": degraded, "degraded_reason": reason, "depth_meta": depthMeta,
		"generation_started_at":  genStart.UTC().Format(time.RFC3339),
		"generation_finished_at": genEnd.UTC().Format(time.RFC3339),
		"generation_duration_ms": genDurMs,
	}
	ast, err := registerAssetAtPath(ctx, d, workspaceID, userID, "video", "clip_output", filepath.Base(outAbs), "video/mp4", "", outRel, outAbs, 0, "", meta)
	if err != nil {
		return nil, "", nil, err
	}
	tplID := saveMotionTemplateRecord(ctx, d, workspaceID, name+" (深度序列)", "depth", src.ID, ast.ID, longSide, windowSec, meta)
	recordAssetLineageEdge(ctx, d, workspaceID, src.ID, ast.ID, "analysis_depth", taskID, map[string]any{"engine": engine})
	return ast, tplID, map[string]any{
		"motion_template_id": tplID, "output_asset_id": ast.ID, "video_url": assetDownloadURL(ast.ID),
		"engine": engine, "degraded": degraded, "degraded_reason": reason,
	}, nil
}

func saveMotionTemplateRecord(ctx context.Context, d *common.Deps, workspaceID, name, tplType, srcID, outID string, longSide, windowSec int, meta map[string]any) string {
	tplID := newID("mot")
	if d != nil && d.DB != nil && d.DB.Pool != nil {
		_, _ = d.DB.Pool.Exec(ctx, `
			INSERT INTO motion_templates(id, workspace_id, name, template_type, source_type,
				source_video_asset_id, output_asset_id, long_side, window_sec, review_status, meta)
			VALUES($1,$2,$3,$4,'extracted',$5,$6,$7,$8,'pending_review',$9::jsonb)
		`, tplID, workspaceID, name, tplType, srcID, outID, longSide, windowSec, marshalJSON(meta, "{}"))
	}
	return tplID
}

func extractCameraMotionDimension(ctx context.Context, d *common.Deps, workspaceID string, src *assetRecord) map[string]any {
	out := map[string]any{"engine": "scene_detect_qwen3.8", "duration_sec": src.DurationSec, "cut_points": []any{}, "camera_timeline": []any{}, "motion_curve": []any{}}
	if d != nil && d.Media != nil {
		if sc, err := d.Media.SceneDetect(ctx, src.AbsPath, 0.30); err == nil {
			out["scene_detect"] = sc
			if cuts, ok := sc["cuts"]; ok {
				out["cut_points"] = cuts
			}
		}
	}
	var descText string
	if d != nil && d.SRVOR != nil {
		if rawVid, err := os.ReadFile(src.AbsPath); err == nil {
			if u, uErr := d.SRVOR.UnderstandMedia(ctx, srvor.FilePart{Filename: src.Filename, Data: rawVid}, 6, "zh"); uErr == nil {
				out["understand"] = u
				descText = strFromAny(u["summary"])
			}
		}
	}
	if d != nil && d.SRVOR != nil {
		prompt := fmt.Sprintf("基于视频时长 %.1fs、切点信息与摘要(%s)，以纯JSON输出运镜与动作曲线：{\"summary\":\"...\",\"camera_timeline\":[{\"start_sec\":0,\"end_sec\":3,\"shot_size\":\"中景\",\"camera_move\":\"推进\",\"energy\":0.7}],\"motion_curve\":[{\"t\":0,\"intensity\":0.5,\"action\":\"...\"}]}。", src.DurationSec, descText)
		if reply, _, err := runLLMChat(ctx, d, workspaceID, "director_m4", "qwen3.8-27b", []srvor.ChatMessage{{Role: "user", Content: prompt}}, 0.2, 2048); err == nil {
			var parsed map[string]any
			if json.Unmarshal([]byte(extractJSONBlock(reply)), &parsed) == nil {
				for k, v := range parsed {
					out[k] = v
				}
			}
		}
	}
	return out
}

func extractAudioStoryboardDimension(ctx context.Context, d *common.Deps, workspaceID string, src *assetRecord) map[string]any {
	out := map[string]any{"engine": "faster_whisper_qwen3.8", "asr_text": "", "segments": []any{}, "shots": []any{}, "audio_cues": []any{}}
	if d != nil && d.SRVOR != nil {
		if rawVid, err := os.ReadFile(src.AbsPath); err == nil {
			if stt, err := d.SRVOR.ExtractSubtitles(ctx, srvor.FilePart{Filename: src.Filename, Data: rawVid}, "zh,en", "", false); err == nil {
				out["asr_text"] = strFromAny(stt["text"])
				if segs, ok := stt["segments"]; ok {
					out["segments"] = segs
				}
			}
		}
		asrTxt := strFromAny(out["asr_text"])
		prompt := fmt.Sprintf("基于视频时长 %.1fs 与语音转写(%s)，以纯JSON输出声音与分镜拆解：{\"summary\":\"...\",\"shots\":[{\"shot_no\":1,\"time_range\":\"0.0-4.0s\",\"visual\":\"...\",\"sound\":\"...\"}],\"audio_cues\":[{\"time_sec\":0,\"type\":\"voice\",\"content\":\"...\"}]}。", src.DurationSec, asrTxt)
		if reply, _, err := runLLMChat(ctx, d, workspaceID, "director_m4", "qwen3.8-27b", []srvor.ChatMessage{{Role: "user", Content: prompt}}, 0.2, 2048); err == nil {
			var parsed map[string]any
			if json.Unmarshal([]byte(extractJSONBlock(reply)), &parsed) == nil {
				for k, v := range parsed {
					out[k] = v
				}
			}
		}
	}
	return out
}

func persistAnalysisHistoryReport(ctx context.Context, d *common.Deps, workspaceID, userID, extType, tplID, name string, src, primary *assetRecord, payload map[string]any) {
	if d == nil || d.DB == nil || d.DB.Pool == nil {
		return
	}
	refID := tplID
	if refID == "" {
		refID = src.ID
	}
	dur := src.DurationSec
	res := fmt.Sprintf("%dx%d", src.Width, src.Height)
	if primary != nil {
		if primary.DurationSec > 0 {
			dur = primary.DurationSec
		}
		if primary.Width > 0 {
			res = fmt.Sprintf("%dx%d", primary.Width, primary.Height)
		}
	}
	_, _ = d.DB.Pool.Exec(ctx, `
		INSERT INTO history_reports(id, workspace_id, user_id, report_type, ref_id, title, duration_sec, resolution, summary, report_payload)
		VALUES($1,$2,$3,'video_analysis',$4,$5,$6,$7,$8,$9::jsonb)
	`, newID("rep"), workspaceID, userID, refID, name, dur, res,
		fmt.Sprintf("视频结构拆解(%s)已完成，引擎=%s", extType, strFromAny(payload["engine"])), marshalJSON(payload, "{}"))
}
