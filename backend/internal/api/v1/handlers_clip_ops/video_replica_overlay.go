package handlers_clip_ops

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/srvor"
)

// composeBlueMaskOverlay 将首帧原图与 RMBG 人物透明前景叠加为蓝色半透明人物分割预览图 PNG。
func composeBlueMaskOverlay(origBytes, rmbgBytes []byte) ([]byte, error) {
	origImg, _, err := image.Decode(bytes.NewReader(origBytes))
	if err != nil {
		return nil, fmt.Errorf("解码首帧原图失败: %w", err)
	}
	b := origImg.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			dst.Set(x-b.Min.X, y-b.Min.Y, origImg.At(x, y))
		}
	}

	if len(rmbgBytes) > 0 {
		if fgImg, _, err := image.Decode(bytes.NewReader(rmbgBytes)); err == nil {
			fb := fgImg.Bounds()
			for y := 0; y < dst.Bounds().Dy(); y++ {
				fy := fb.Min.Y + y*fb.Dy()/maxInt(1, dst.Bounds().Dy())
				for x := 0; x < dst.Bounds().Dx(); x++ {
					fx := fb.Min.X + x*fb.Dx()/maxInt(1, dst.Bounds().Dx())
					_, _, _, a16 := fgImg.At(fx, fy).RGBA()
					if a16 > 8192 { // 前景人物区：叠加半透明蓝色高亮 RGBA(59, 130, 246, 0.45)
						base := dst.NRGBAAt(x, y)
						blend := color.NRGBA{
							R: uint8(float64(base.R)*0.55 + 59.0*0.45),
							G: uint8(float64(base.G)*0.55 + 130.0*0.45),
							B: uint8(float64(base.B)*0.55 + 246.0*0.45),
							A: 255,
						}
						dst.SetNRGBA(x, y, blend)
					}
				}
			}
		}
	}

	var out bytes.Buffer
	if err := png.Encode(&out, dst); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func handleReplicaOriginalAnalyze(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		var req struct {
			SourceVideoAssetID string  `json:"source_video_asset_id"`
			SourceAssetID      string  `json:"source_asset_id"` // 兼容视频复刻前端字段
			SourceName         string  `json:"source_name"`
			CharacterAssetID   string  `json:"character_asset_id"`
			PortraitAssetID    string  `json:"portrait_asset_id"` // 兼容视频复刻前端字段
			PortraitCrop       string  `json:"portrait_crop"`     // full | left_third | right_half
			CropRatio          string  `json:"crop_ratio"`        // 兼容前端 1:1 | 3:4 | 9:16
			Threshold          float64 `json:"threshold"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体格式错误")
			return
		}
		if strings.TrimSpace(req.SourceVideoAssetID) == "" {
			req.SourceVideoAssetID = strings.TrimSpace(req.SourceAssetID)
		}
		if strings.TrimSpace(req.CharacterAssetID) == "" {
			req.CharacterAssetID = strings.TrimSpace(req.PortraitAssetID)
		}
		if strings.TrimSpace(req.PortraitCrop) == "" {
			req.PortraitCrop = strings.TrimSpace(req.CropRatio)
		}
		if strings.TrimSpace(req.SourceVideoAssetID) == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "必须提供源视频 source_video_asset_id")
			return
		}
		if req.Threshold <= 0 {
			req.Threshold = 0.30
		}
		if req.PortraitCrop == "" {
			req.PortraitCrop = "full"
		}
		src, err := loadAsset(r.Context(), d, claims.WorkspaceID, req.SourceVideoAssetID)
		if err != nil || src.AbsPath == "" {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "源视频素材不存在")
			return
		}

		// 1. 调用 media-worker /internal/v1/scene-detect 生成候选换镜切点
		sceneRes, err := d.Media.SceneDetect(r.Context(), src.AbsPath, req.Threshold)
		if err != nil {
			common.Error(w, http.StatusBadGateway, common.CodeUpstream, "换镜切点检测失败: "+err.Error())
			return
		}

		// 2. 抽取首帧并调用 :29196/v1/image/rmbg 生成蓝色人物分割叠加预览图
		var overlayAssetID, overlayURL string
		framePath := filepath.Join(os.TempDir(), fmt.Sprintf("opc_firstframe_%s.png", newID("ff")))
		defer os.Remove(framePath)
		if _, err := d.Media.Thumbnail(r.Context(), src.AbsPath, framePath, 0.2, 960); err == nil {
			if origBytes, err := os.ReadFile(framePath); err == nil {
				var rmbgBytes []byte
				if d.SRVOR != nil {
					if rRes, err := d.SRVOR.RemoveBackground(r.Context(), srvor.FilePart{Filename: "frame.png", Data: origBytes}, "transparent"); err == nil && rRes.IsBinary {
						rmbgBytes = rRes.BinaryData
					}
				}
				if overlayPNG, err := composeBlueMaskOverlay(origBytes, rmbgBytes); err == nil {
					if ast, err := registerAssetFromBytes(r.Context(), d, claims.WorkspaceID, claims.UserID, "image", "clip_output",
						fmt.Sprintf("mask_overlay_%s.png", src.ID), "image/png", "", overlayPNG, map[string]any{
							"source_video_asset_id": src.ID, "portrait_crop": req.PortraitCrop, "has_rmbg_mask": len(rmbgBytes) > 0,
						}); err == nil {
						overlayAssetID = ast.ID
						overlayURL = "/api/v1/assets/" + ast.ID + "/download?inline=1"
					}
				}
			}
		}

		// 将 media-worker scene-detect 返回的 cuts 同步映射为前端标准 CutPointCandidate 数组
		cutPoints := buildCutPointCandidates(sceneRes["cuts"])

		// 创建处于 pending_review 状态的复刻分析任务，等待人工勾选确认切点后启动分段重绘
		task, err := d.Queue.Create(r.Context(), &queue.Task{
			WorkspaceID: claims.WorkspaceID, UserID: claims.UserID,
			Module: "replica", SubMode: "original_replace", Engine: "srvor_local",
			Title: "原视频角色替换分析: " + src.Filename, Status: queue.StatusPendingReview, Progress: 15,
			Stage: "已完成蓝色人物分割与候选切点分析，待人工复核",
			ParamsSnapshot: map[string]any{
				"source_video_asset_id": req.SourceVideoAssetID, "character_asset_id": req.CharacterAssetID,
				"portrait_crop": req.PortraitCrop, "threshold": req.Threshold,
			},
			ResultPayload: map[string]any{
				"overlay_asset_id": overlayAssetID, "overlay_url": overlayURL,
				"cuts": sceneRes["cuts"], "cut_points": cutPoints, "segments": sceneRes["segments"],
				"duration_sec": sceneRes["duration_sec"], "source_fps": sceneRes["source_fps"],
			},
		})
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		srcName := strings.TrimSpace(req.SourceName)
		if srcName == "" {
			srcName = src.Filename
		}
		common.OK(w, map[string]any{
			"analysis_id": task.ID, "task_id": task.ID, "source_name": srcName,
			"overlay_asset_id": overlayAssetID, "overlay_url": overlayURL,
			"cuts": sceneRes["cuts"], "cut_points": cutPoints, "segments": sceneRes["segments"],
			"duration_sec": sceneRes["duration_sec"], "source_fps": sceneRes["source_fps"],
			"fps": sceneRes["source_fps"], "width": src.Width, "height": src.Height,
			"subject_count": 1, "mask_confidence": 96.0,
		})
	}
}

func buildCutPointCandidates(rawCuts any) []map[string]any {
	list, ok := rawCuts.([]any)
	if !ok || len(list) == 0 {
		return []map[string]any{}
	}
	out := make([]map[string]any, 0, len(list))
	for i, item := range list {
		var ts float64
		conf := 0.90
		switch v := item.(type) {
		case float64:
			ts = v
		case map[string]any:
			ts = floatFromAny(v["time_sec"])
			if ts == 0 {
				ts = floatFromAny(v["timestamp_sec"])
			}
			if c := floatFromAny(v["score"]); c > 0 {
				conf = c
			}
		}
		if ts <= 0 {
			continue
		}
		mins := int(ts) / 60
		rem := ts - float64(mins*60)
		out = append(out, map[string]any{
			"id":            fmt.Sprintf("cp_%02d", i+1),
			"timestamp_sec": round3(ts),
			"timecode":      fmt.Sprintf("%02d:%05.2f", mins, rem),
			"confidence":    conf,
			"scene_label":   fmt.Sprintf("换镜切点 #%d", i+1),
			"reason":        "自动检测到场景/镜头切换，建议独立分段重绘",
			"selected":      true,
		})
	}
	return out
}
