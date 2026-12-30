package handlers_clip_ops

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	"image/png"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/srvor"
)

// extractRMBGImageBytes 兼容 :29196/v1/image/rmbg 返回 image/png 二进制流或 JSON base64 封装。
func extractRMBGImageBytes(res *srvor.BinaryOrJSONResult) []byte {
	if res == nil {
		return nil
	}
	if res.IsBinary && len(res.BinaryData) > 0 {
		return res.BinaryData
	}
	for _, k := range []string{"image_b64", "image_base64", "png_b64", "data", "image"} {
		s := strings.TrimSpace(strFromAny(res.JSONPayload[k]))
		if s == "" {
			continue
		}
		if idx := strings.Index(s, "base64,"); idx >= 0 {
			s = s[idx+len("base64,"):]
		}
		if decoded, err := base64.StdEncoding.DecodeString(s); err == nil && len(decoded) > 0 {
			return decoded
		}
	}
	return nil
}

func colorToRGB8(c color.Color) (uint8, uint8, uint8) {
	n := color.NRGBAModel.Convert(c).(color.NRGBA)
	return n.R, n.G, n.B
}

func clampU8(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(math.Round(v))
}

// composeBlueMaskFromDualBG 利用双纯色背景（#000000 黑底与 #FFFFFF 白底）数学恒等式
// C_white - C_black = (1 - α) * 255 亚像素精确还原人物 Alpha 遮罩，叠加科技蓝 (37,99,235) 与亮青蓝轮廓 (96,165,250)。
func composeBlueMaskFromDualBG(origBytes, blackBGBytes, whiteBGBytes []byte) ([]byte, float64, float64, error) {
	origImg, _, err := image.Decode(bytes.NewReader(origBytes))
	if err != nil {
		return nil, 0, 0, fmt.Errorf("解码首帧原图失败: %w", err)
	}
	blackImg, _, err := image.Decode(bytes.NewReader(blackBGBytes))
	if err != nil {
		return nil, 0, 0, fmt.Errorf("解码黑底 RMBG 图失败: %w", err)
	}
	whiteImg, _, err := image.Decode(bytes.NewReader(whiteBGBytes))
	if err != nil {
		return nil, 0, 0, fmt.Errorf("解码白底 RMBG 图失败: %w", err)
	}
	ob, bb, wb := origImg.Bounds(), blackImg.Bounds(), whiteImg.Bounds()
	w, h := ob.Dx(), ob.Dy()
	if w <= 0 || h <= 0 {
		return nil, 0, 0, fmt.Errorf("首帧原图尺寸非法: %dx%d", w, h)
	}

	alphaMap := make([]float64, w*h)
	fgPixels := 0
	solidPixels := 0
	for y := 0; y < h; y++ {
		by := bb.Min.Y + y*bb.Dy()/maxInt(1, h)
		wy := wb.Min.Y + y*wb.Dy()/maxInt(1, h)
		for x := 0; x < w; x++ {
			bx := bb.Min.X + x*bb.Dx()/maxInt(1, w)
			wx := wb.Min.X + x*wb.Dx()/maxInt(1, w)
			rb, gb, bb8 := colorToRGB8(blackImg.At(bx, by))
			rw, gw, bw8 := colorToRGB8(whiteImg.At(wx, wy))
			dr := math.Max(0, float64(rw)-float64(rb))
			dg := math.Max(0, float64(gw)-float64(gb))
			db := math.Max(0, float64(bw8)-float64(bb8))
			a := 1.0 - (dr+dg+db)/(3.0*255.0)
			if a < 0 {
				a = 0
			} else if a > 1 {
				a = 1
			}
			alphaMap[y*w+x] = a
			if a > 0.15 {
				fgPixels++
				if a >= 0.75 {
					solidPixels++
				}
			}
		}
	}

	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			base := color.NRGBAModel.Convert(origImg.At(ob.Min.X+x, ob.Min.Y+y)).(color.NRGBA)
			a := alphaMap[y*w+x]
			if a <= 0.15 {
				dst.SetNRGBA(x, y, base)
				continue
			}
			isContour := a < 0.80
			if !isContour {
				if (x > 0 && alphaMap[y*w+x-1] <= 0.15) ||
					(x+1 < w && alphaMap[y*w+x+1] <= 0.15) ||
					(y > 0 && alphaMap[(y-1)*w+x] <= 0.15) ||
					(y+1 < h && alphaMap[(y+1)*w+x] <= 0.15) {
					isContour = true
				}
			}
			if isContour {
				const cw = 0.72
				dst.SetNRGBA(x, y, color.NRGBA{
					R: clampU8(float64(base.R)*(1-cw) + 96.0*cw),
					G: clampU8(float64(base.G)*(1-cw) + 165.0*cw),
					B: clampU8(float64(base.B)*(1-cw) + 250.0*cw),
					A: 255,
				})
			} else {
				weight := 0.48 * a
				dst.SetNRGBA(x, y, color.NRGBA{
					R: clampU8(float64(base.R)*(1-weight) + 37.0*weight),
					G: clampU8(float64(base.G)*(1-weight) + 99.0*weight),
					B: clampU8(float64(base.B)*(1-weight) + 235.0*weight),
					A: 255,
				})
			}
		}
	}

	fgRatio := math.Round((float64(fgPixels)/float64(w*h))*10000) / 10000
	var conf float64
	if fgPixels > 0 && fgRatio >= 0.005 {
		solidRatio := float64(solidPixels) / float64(fgPixels)
		conf = 72.0 + 24.0*solidRatio
		if fgRatio < 0.03 || fgRatio > 0.92 {
			conf *= 0.85
		}
		if conf < 40.0 {
			conf = 40.0
		}
		if conf > 98.5 {
			conf = 98.5
		}
		conf = math.Round(conf*10) / 10
	}

	var out bytes.Buffer
	if err := png.Encode(&out, dst); err != nil {
		return nil, fgRatio, conf, err
	}
	return out.Bytes(), fgRatio, conf, nil
}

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
			CharacterID        string  `json:"character_id"`      // 兼容角色库 chr_* ID 字段
			PortraitCrop       string  `json:"portrait_crop"`     // full | left_third | right_half
			CropRatio          string  `json:"crop_ratio"`        // 兼容前端 1:1 | 3:4 | 9:16
			Prompt             string  `json:"prompt"`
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
			req.CharacterAssetID = firstNonEmptyStr(req.PortraitAssetID, req.CharacterID)
		}
		if strings.TrimSpace(req.CharacterAssetID) == "" && strings.TrimSpace(req.Prompt) != "" {
			parsed := parseReplicaPromptMentions(req.Prompt)
			if len(parsed.RoleIDs) > 0 {
				req.CharacterAssetID = parsed.RoleIDs[0]
			}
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
		if req.Threshold > 1.0 {
			req.Threshold = 1.0
		}
		if req.PortraitCrop == "" {
			req.PortraitCrop = "full"
		}
		src, err := loadAsset(r.Context(), d, claims.WorkspaceID, req.SourceVideoAssetID)
		if err != nil || src.AbsPath == "" {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "源视频素材不存在")
			return
		}
		if !common.PrecheckSyncPoints(w, r, d, claims, "replica_analyze", 1) {
			return
		}

		// 1. 调用 media-worker /internal/v1/scene-detect 生成候选换镜切点
		sceneRes, err := d.Media.SceneDetect(r.Context(), src.AbsPath, req.Threshold)
		if err != nil {
			common.Error(w, http.StatusBadGateway, common.CodeUpstream, "换镜切点检测失败: "+err.Error())
			return
		}

		// 2. 抽取首帧并调用 :29196/v1/image/rmbg（#000000 黑底 + #FFFFFF 白底双纯色差分精确还原 Alpha）生成真实蓝色人物遮罩
		var overlayAssetID, overlayURL, rmbgErrMsg string
		hasRMBGMask := false
		var foregroundRatio, maskConfidence float64
		framePath := filepath.Join(os.TempDir(), fmt.Sprintf("opc_firstframe_%s.png", newID("ff")))
		defer os.Remove(framePath)
		if _, err := d.Media.Thumbnail(r.Context(), src.AbsPath, framePath, 0.2, 960); err == nil {
			if origBytes, err := os.ReadFile(framePath); err == nil {
				var overlayPNG []byte
				if d.SRVOR != nil {
					resBlack, errB := d.SRVOR.RemoveBackground(r.Context(), srvor.FilePart{Filename: "frame.png", Data: origBytes}, "#000000")
					resWhite, errW := d.SRVOR.RemoveBackground(r.Context(), srvor.FilePart{Filename: "frame.png", Data: origBytes}, "#FFFFFF")
					blackBytes := extractRMBGImageBytes(resBlack)
					whiteBytes := extractRMBGImageBytes(resWhite)
					if errB == nil && errW == nil && len(blackBytes) > 0 && len(whiteBytes) > 0 {
						if composed, fgR, conf, cErr := composeBlueMaskFromDualBG(origBytes, blackBytes, whiteBytes); cErr == nil && fgR >= 0.005 {
							overlayPNG = composed
							foregroundRatio = fgR
							maskConfidence = conf
							hasRMBGMask = true
						} else if cErr != nil {
							rmbgErrMsg = "双纯色差分遮罩合成失败: " + cErr.Error()
						} else {
							rmbgErrMsg = "未在首帧检测到有效前景人物区域"
						}
					} else {
						if errB != nil {
							rmbgErrMsg = "黑底 RMBG 抠图失败: " + errB.Error()
						} else if errW != nil {
							rmbgErrMsg = "白底 RMBG 抠图失败: " + errW.Error()
						} else {
							rmbgErrMsg = "RMBG 服务未返回有效图像字节"
						}
					}
				} else {
					rmbgErrMsg = "RMBG 服务客户端未配置"
				}
				if len(overlayPNG) == 0 {
					// 失败时仅保留原帧预览，但诚实标记 has_rmbg_mask=false 与 mask_confidence=0，严禁造假 96%
					overlayPNG, _ = composeBlueMaskOverlay(origBytes, nil)
				}
				if len(overlayPNG) > 0 {
					astMeta := map[string]any{
						"source_video_asset_id": src.ID, "portrait_crop": req.PortraitCrop,
						"has_rmbg_mask": hasRMBGMask, "foreground_ratio": foregroundRatio,
						"mask_confidence": maskConfidence,
					}
					if rmbgErrMsg != "" {
						astMeta["rmbg_error"] = rmbgErrMsg
					}
					if ast, err := registerAssetFromBytes(r.Context(), d, claims.WorkspaceID, claims.UserID, "image", "clip_output",
						fmt.Sprintf("mask_overlay_%s.png", src.ID), "image/png", "", overlayPNG, astMeta); err == nil {
						overlayAssetID = ast.ID
						overlayURL = "/api/v1/assets/" + ast.ID + "/download?inline=1"
					}
				}
			}
		} else {
			rmbgErrMsg = "抽取首帧失败: " + err.Error()
		}

		// 将 media-worker scene-detect 返回的 cuts 同步映射为前端标准 CutPointCandidate 数组
		cutPoints := buildCutPointCandidates(sceneRes["cuts"])

		stageMsg := "已完成蓝色人物分割与候选切点分析，待人工复核"
		if !hasRMBGMask {
			stageMsg = "已完成候选切点分析（人物蓝罩分割未就绪，请检查首帧前景或 RMBG 服务）"
		}
		resPayload := map[string]any{
			"overlay_asset_id": overlayAssetID, "overlay_url": overlayURL,
			"has_rmbg_mask": hasRMBGMask, "foreground_ratio": foregroundRatio,
			"mask_confidence": maskConfidence,
			"cuts":            sceneRes["cuts"], "cut_points": cutPoints, "segments": sceneRes["segments"],
			"duration_sec": sceneRes["duration_sec"], "source_fps": sceneRes["source_fps"],
		}
		if rmbgErrMsg != "" {
			resPayload["rmbg_error"] = rmbgErrMsg
		}

		// 创建处于 pending_review 状态的复刻分析任务，等待人工勾选确认切点后启动分段重绘
		// 使用 __none__ 跳过队列预扣，改在下方使用 CommitSyncPoints 扣除已完成分析的 5 分（避免后续取消任务误退已完成的分析费）
		task, err := d.Queue.Create(r.Context(), &queue.Task{
			WorkspaceID: claims.WorkspaceID, UserID: claims.UserID,
			Module: "replica", SubMode: "original_replace", Engine: "srvor_local",
			PricingKey: "__none__", PricingQuantity: 1,
			Title: "原视频角色替换分析: " + src.Filename, Status: queue.StatusPendingReview, Progress: 15,
			Stage: stageMsg,
			ParamsSnapshot: map[string]any{
				"source_video_asset_id": req.SourceVideoAssetID, "character_asset_id": req.CharacterAssetID,
				"portrait_crop": req.PortraitCrop, "threshold": req.Threshold,
			},
			ResultPayload: resPayload,
		})
		if err != nil {
			common.WriteTaskCreateError(w, err)
			return
		}
		_ = common.CommitSyncPoints(r.Context(), d, claims, "replica_analyze", "原视频角色替换分析: "+src.Filename, 1)
		srcName := strings.TrimSpace(req.SourceName)
		if srcName == "" {
			srcName = src.Filename
		}
		subjectCount := 0
		if hasRMBGMask {
			subjectCount = 1
		}
		respData := map[string]any{
			"analysis_id": task.ID, "task_id": task.ID, "source_name": srcName,
			"overlay_asset_id": overlayAssetID, "overlay_url": overlayURL,
			"has_rmbg_mask": hasRMBGMask, "foreground_ratio": foregroundRatio,
			"cuts": sceneRes["cuts"], "cut_points": cutPoints, "segments": sceneRes["segments"],
			"duration_sec": sceneRes["duration_sec"], "source_fps": sceneRes["source_fps"],
			"fps": sceneRes["source_fps"], "width": src.Width, "height": src.Height,
			"subject_count": subjectCount, "mask_confidence": maskConfidence,
		}
		if rmbgErrMsg != "" {
			respData["rmbg_error"] = rmbgErrMsg
		}
		common.OK(w, respData)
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
