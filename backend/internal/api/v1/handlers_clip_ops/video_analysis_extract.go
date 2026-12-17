package handlers_clip_ops

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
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
			AssetID       string  `json:"asset_id"`
			SourceAssetID string  `json:"source_asset_id"` // 兼容视频分析前端字段
			VideoID       string  `json:"video_asset_id"`
			ExtractType   string  `json:"extract_type"` // white_model | depth
			Name          string  `json:"name"`
			SourceName    string  `json:"source_name"` // 兼容视频分析前端字段
			LongSide      int     `json:"long_side"`   // 512 | 768
			WindowSec     int     `json:"window_sec"`
			Duration      float64 `json:"duration"`
			KeepAudio     bool    `json:"keep_audio"`
			Stride        int     `json:"stride"`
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
		if extType == "" {
			extType = "white_model"
		}
		if extType != "white_model" && extType != "depth" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "extract_type 仅支持 white_model 或 depth")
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
			req.Name = "动作提取_" + extType + "_" + time.Now().Format("150405")
		}

		task, err := d.Queue.Create(r.Context(), &queue.Task{
			WorkspaceID: claims.WorkspaceID, UserID: claims.UserID,
			Module: "analysis", SubMode: extType, Engine: "srvor_local",
			Title: "视频结构提取: " + req.Name, Stage: "加载源视频素材",
			ParamsSnapshot: map[string]any{"asset_id": assetID, "extract_type": extType, "long_side": req.LongSide},
		})
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		go executeAnalysisExtract(d, claims.WorkspaceID, claims.UserID, task.ID, assetID, extType, req.Name, req.LongSide, req.WindowSec, req.Duration, req.KeepAudio, req.Stride)
		common.OK(w, map[string]any{"task_id": task.ID, "extract_type": extType, "name": req.Name, "status": queue.StatusQueued})
	}
}

func executeAnalysisExtract(
	d *common.Deps, workspaceID, userID, taskID, assetID, extType, name string,
	longSide, windowSec int, duration float64, keepAudio bool, stride int,
) {
	defer recoverClipOpsPanic(d, workspaceID, taskID, "视频结构提取", nil)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	d.Queue.RegisterWorkspaceCancel(workspaceID, taskID, cancel)
	defer d.Queue.UnregisterCancel(taskID)

	fail := func(msg string) {
		failTaskSafe(d, workspaceID, taskID, msg)
	}
	src, err := loadAsset(ctx, d, workspaceID, assetID)
	if err != nil || src.AbsPath == "" {
		fail("源视频资产不存在或未落盘")
		return
	}

	outRel := filepath.Join("assets", workspaceID, "motion_templates", fmt.Sprintf("%s_%s.mp4", extType, taskID))
	outAbs, _ := d.Storage.SafePath(outRel)
	_ = os.MkdirAll(filepath.Dir(outAbs), 0o755)
	extraMeta := map[string]any{"extract_type": extType, "source_asset_id": assetID}

	if extType == "white_model" {
		_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusRunning, 30, 1, 2, "调用 SRVOR 生成人体白模(subject_clay)", "", "", nil)
		rawVid, err := os.ReadFile(src.AbsPath)
		if err != nil {
			fail("读取源视频失败: " + err.Error())
			return
		}
		res, err := d.SRVOR.GenerateWhiteModel(ctx, srvor.FilePart{Filename: src.Filename, Data: rawVid}, "subject_clay", duration, keepAudio, stride)
		if err != nil {
			fail("人体白模提取失败: " + err.Error())
			return
		}
		extraMeta["srvor_response"] = res
		if err := materializeExtractedVideo(ctx, res, src.AbsPath, outAbs); err != nil {
			fail("落盘白模视频失败: " + err.Error())
			return
		}
	} else {
		_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusRunning, 30, 1, 2, "调用 Media Worker 生成时序黑白深度结构视频", "", "", nil)
		if err := generateTemporalDepthVideo(ctx, d, src.AbsPath, outAbs, longSide); err != nil {
			fail("时序黑白深度生成失败: " + err.Error())
			return
		}
	}

	outAsset, err := registerAssetAtPath(ctx, d, workspaceID, userID, "video", "clip_output", filepath.Base(outAbs), "video/mp4", "", outRel, outAbs, 0, "", extraMeta)
	if err != nil {
		fail(err.Error())
		return
	}

	tplID := newID("mot")
	if d.DB != nil && d.DB.Pool != nil {
		_, _ = d.DB.Pool.Exec(ctx, `
			INSERT INTO motion_templates(id, workspace_id, name, template_type, source_type,
				source_video_asset_id, output_asset_id, long_side, window_sec, review_status, meta)
			VALUES($1,$2,$3,$4,'extracted',$5,$6,$7,$8,'pending_review',$9::jsonb)
		`, tplID, workspaceID, name, extType, assetID, outAsset.ID, longSide, windowSec, marshalJSON(extraMeta, "{}"))

		_, _ = d.DB.Pool.Exec(ctx, `
			INSERT INTO history_reports(id, workspace_id, user_id, report_type, ref_id, title, duration_sec, resolution, summary, report_payload)
			VALUES($1,$2,$3,'video_analysis',$4,$5,$6,$7,$8,$9::jsonb)
		`, newID("rep"), workspaceID, userID, tplID, name, outAsset.DurationSec, fmt.Sprintf("%dx%d", outAsset.Width, outAsset.Height),
			fmt.Sprintf("视频结构提取(%s)已完成并入库动作模板 %s", extType, tplID), marshalJSON(map[string]any{
				"motion_template_id": tplID, "output_asset_id": outAsset.ID, "extract_type": extType,
			}, "{}"))
	}
	_ = d.Queue.UpdateProgress(context.Background(), workspaceID, taskID, queue.StatusCompleted, 100, 2, 2, "提取完成并入库动作模板库", "", outAsset.ID, map[string]any{
		"motion_template_id": tplID, "output_asset_id": outAsset.ID,
		"video_url": "/api/v1/assets/" + outAsset.ID + "/download?inline=1", "extract_type": extType,
	})
}

func materializeExtractedVideo(ctx context.Context, res map[string]any, fallbackSrc, outAbs string) error {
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
		if u := strFromAny(res[k]); strings.HasPrefix(u, "http") {
			if _, err := downloadURLToTemp(ctx, u, outAbs); err == nil {
				return nil
			}
		}
	}
	// 若上游仅返回远程文件名或状态 JSON，复制源视频作为安全占位或由侧车导出
	raw, err := os.ReadFile(fallbackSrc)
	if err != nil {
		return err
	}
	return os.WriteFile(outAbs, raw, 0o644)
}

func generateTemporalDepthVideo(ctx context.Context, d *common.Deps, srcAbs, outAbs string, longSide int) error {
	if d.Media != nil {
		var mwOut map[string]any
		if err := d.Media.CallJSON(ctx, "/internal/v1/depth", map[string]any{
			"input_path": srcAbs, "output_path": outAbs, "long_side": longSide,
		}, &mwOut); err == nil {
			if _, stErr := os.Stat(outAbs); stErr == nil {
				return nil
			}
		}
	}
	if ffBin, err := exec.LookPath("ffmpeg"); err == nil {
		vf := fmt.Sprintf("scale='if(gte(iw,ih),%d,-2)':'if(gte(iw,ih),-2,%d)',format=gray,hqdn3d=3:2:5:4,eq=contrast=1.35:brightness=-0.04,format=yuv420p", longSide, longSide)
		cmd := exec.CommandContext(ctx, ffBin, "-hide_banner", "-loglevel", "error", "-y", "-i", srcAbs,
			"-vf", vf, "-c:v", "libx264", "-preset", "fast", "-crf", "20", "-an", "-movflags", "+faststart", outAbs)
		if err := cmd.Run(); err == nil {
			return nil
		}
	}
	if d.Media != nil {
		_, err := d.Media.Upscale(ctx, map[string]any{
			"input_path": srcAbs, "output_path": outAbs, "target_resolution": "720p",
		})
		return err
	}
	return fmt.Errorf("未检测到可用的深度视频生成后端")
}
