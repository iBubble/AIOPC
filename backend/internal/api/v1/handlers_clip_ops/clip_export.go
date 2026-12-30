package handlers_clip_ops

import (
	"fmt"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/media"
	"github.com/go-chi/chi/v5"
)

func toTimelineClipsV2(clips []map[string]any) []media.TimelineClipV2 {
	out := make([]media.TimelineClipV2, 0, len(clips))
	for _, c := range clips {
		vol := floatFromAny(c["volume"])
		if vol <= 0 {
			vol = 1.0
		}
		meta, _ := c["metadata"].(map[string]any)
		var kfs []map[string]any
		switch rawKF := c["keyframes"].(type) {
		case []map[string]any:
			kfs = rawKF
		case []any:
			for _, it := range rawKF {
				if m, ok := it.(map[string]any); ok {
					kfs = append(kfs, m)
				}
			}
		}
		out = append(out, media.TimelineClipV2{
			ID:               strFromAny(c["id"]),
			Name:             defaultClipStr(strFromAny(c["name"]), "clip"),
			MediaPath:        strFromAny(c["media_path"]),
			TrackType:        defaultClipStr(strFromAny(c["track_type"]), "video"),
			TrackIndex:       intFromAny(c["track_index"]),
			SourceInSec:      floatFromAny(c["source_in_sec"]),
			DurationSec:      floatFromAny(c["duration_sec"]),
			TimelineStartSec: floatFromAny(c["timeline_start_sec"]),
			Volume:           vol,
			Speed:            floatFromAny(c["speed"]),
			FramingMode:      strFromAny(c["framing_mode"]),
			Keyframes:        kfs,
			Metadata:         meta,
		})
	}
	return out
}

func hasExportableRangeSource(cands []map[string]any) bool {
	for _, c := range cands {
		if strFromAny(c["output_asset_id"]) != "" {
			return true
		}
		if ranges, ok := c["ranges_json"].([]CandidateRangeItem); ok {
			for _, rg := range ranges {
				if strings.TrimSpace(rg.AssetID) != "" {
					return true
				}
			}
		}
	}
	return false
}

func appendProjectExportHistory(r *http.Request, d *common.Deps, projID, format, filename, assetID string, bundleMedia bool, clipCount int, userID string) {
	if d == nil || d.DB == nil || d.DB.Pool == nil || projID == "" {
		return
	}
	entry := []map[string]any{{
		"id":           newID("exp"),
		"format":       format,
		"filename":     filename,
		"asset_id":     assetID,
		"download_url": "/api/v1/assets/" + assetID + "/download",
		"bundle_media": bundleMedia,
		"clip_count":   clipCount,
		"created_by":   userID,
		"created_at":   time.Now().UTC(),
	}}
	_, _ = d.DB.Pool.Exec(r.Context(), `
		UPDATE clip_projects
		SET export_history = COALESCE(export_history, '[]'::jsonb) || $2::jsonb, updated_at=NOW()
		WHERE id=$1
	`, projID, marshalJSON(entry, "[]"))
}

func buildExportTimelinePayload(r *http.Request, d *common.Deps, workspaceID, projID string) (string, int, int, float64, []map[string]any, []map[string]any, error) {
	var projName, ratio, res string
	var srcRaw, asrRaw, cfgRaw []byte
	err := d.DB.Pool.QueryRow(r.Context(), `
		SELECT name, aspect_ratio, resolution, source_assets, asr_transcript, COALESCE(render_config, '{}'::jsonb)
		FROM clip_projects WHERE id=$1 AND workspace_id=$2
	`, projID, workspaceID).Scan(&projName, &ratio, &res, &srcRaw, &asrRaw, &cfgRaw)
	if err != nil {
		return "", 0, 0, 0, nil, nil, fmt.Errorf("剪辑工程不存在")
	}

	wDim, hDim := resolveCanvasDims(ratio, res)
	fps := 30.0
	srcAssets := unmarshalJSONOr(srcRaw, []clipSourceAssetReq{})
	primaryPath := ""
	resolvedSources := make([]struct {
		name string
		path string
		dur  float64
	}, 0, len(srcAssets))
	for _, sa := range srcAssets {
		if sa.AssetID != "" {
			if ast, err := loadAsset(r.Context(), d, workspaceID, sa.AssetID); err == nil && ast.AbsPath != "" {
				dur := ast.DurationSec
				if dur <= 0 {
					dur = 10.0
				}
				resolvedSources = append(resolvedSources, struct {
					name string
					path string
					dur  float64
				}{name: ast.Filename, path: ast.AbsPath, dur: dur})
				if primaryPath == "" {
					primaryPath = ast.AbsPath
				}
				continue
			}
		}
		if sa.MediaPath != "" {
			resolvedSources = append(resolvedSources, struct {
				name string
				path string
				dur  float64
			}{name: filepath.Base(sa.MediaPath), path: sa.MediaPath, dur: 10.0})
			if primaryPath == "" {
				primaryPath = sa.MediaPath
			}
		}
	}

	cands := queryProjectCandidates(r.Context(), d, projID)
	approved := make([]map[string]any, 0, len(cands))
	for _, c := range cands {
		if strFromAny(c["approval_status"]) == "approved" {
			approved = append(approved, c)
		}
	}
	if len(approved) == 0 {
		approved = cands
	}

	clips := make([]map[string]any, 0)
	subtitles := make([]map[string]any, 0)
	cursorSec := 0.0

	if len(approved) > 0 && (primaryPath != "" || hasExportableRangeSource(approved)) {
		for _, c := range approved {
			cFPS := floatFromAny(c["fps"])
			if cFPS <= 0 {
				cFPS = 30.0
			}
			fps = cFPS
			ranges, _ := c["ranges_json"].([]CandidateRangeItem)
			if len(ranges) == 0 {
				ranges = []CandidateRangeItem{{
					ID: "rng_1", StartSec: floatFromAny(c["start_sec"]), EndSec: floatFromAny(c["start_sec"]) + math.Max(floatFromAny(c["duration_sec"]), 5.0),
					FramingMode: strFromAny(c["framing_mode"]), Volume: 1.0,
				}}
			}
			candStartCursor := cursorSec
			for rIdx, rg := range ranges {
				sSec := rg.StartSec
				durSec := round3(rg.EndSec - rg.StartSec)
				if durSec <= 0 {
					durSec = 5.0
				}
				clipPath := primaryPath
				if rg.AssetID != "" {
					if ast, err := loadAsset(r.Context(), d, workspaceID, rg.AssetID); err == nil && ast.AbsPath != "" {
						clipPath = ast.AbsPath
					}
				}
				if clipPath == "" {
					if outID := strFromAny(c["output_asset_id"]); outID != "" {
						if ast, err := loadAsset(r.Context(), d, workspaceID, outID); err == nil && ast.AbsPath != "" {
							clipPath = ast.AbsPath
							sSec = 0
						}
					}
				}
				vol := rg.Volume
				if vol <= 0 {
					vol = 1.0
				}
				clips = append(clips, map[string]any{
					"id":                 fmt.Sprintf("%s_%s", strFromAny(c["id"]), defaultClipStr(rg.ID, fmt.Sprintf("r%d", rIdx+1))),
					"name":               strFromAny(c["title"]),
					"media_path":         clipPath,
					"track_type":         "video",
					"source_in_sec":      sSec,
					"duration_sec":       durSec,
					"timeline_start_sec": cursorSec,
					"framing_mode":       defaultClipStr(rg.FramingMode, strFromAny(c["framing_mode"])),
					"volume":             vol,
				})
				cursorSec += durSec
			}
			if rawCues, ok := c["subtitle_cues"].([]SubtitleCueItem); ok {
				for _, cue := range rawCues {
					subtitles = append(subtitles, map[string]any{
						"start_sec": round3(candStartCursor + cue.StartSec),
						"end_sec":   round3(candStartCursor + cue.EndSec),
						"text":      cue.Text,
					})
				}
			}
		}
	} else {
		for i, src := range resolvedSources {
			clips = append(clips, map[string]any{
				"id":                 fmt.Sprintf("clip_%d", i+1),
				"name":               src.name,
				"media_path":         src.path,
				"track_type":         "video",
				"source_in_sec":      0.0,
				"duration_sec":       src.dur,
				"timeline_start_sec": cursorSec,
				"volume":             1.0,
			})
			cursorSec += src.dur
		}
		for _, cue := range extractCuesFromMap(unmarshalJSONOr(asrRaw, map[string]any{})) {
			subtitles = append(subtitles, map[string]any{
				"start_sec": cue.StartSec, "end_sec": cue.EndSec, "text": cue.Text,
			})
		}
	}
	if cfgMap := unmarshalJSONOr(cfgRaw, map[string]any{}); cfgMap != nil && cursorSec > 0 {
		if bgmID := strFromAny(cfgMap["bgm_asset_id"]); bgmID != "" {
			if ba, bErr := loadAsset(r.Context(), d, workspaceID, bgmID); bErr == nil && ba.AbsPath != "" {
				bgmVol := floatFromAny(cfgMap["bgm_volume"])
				if bgmVol <= 0 {
					bgmVol = 0.18
				}
				clips = append(clips, map[string]any{
					"id": "bgm_track_1", "name": ba.Filename, "media_path": ba.AbsPath,
					"track_type": "audio", "track_index": 1, "source_in_sec": 0.0,
					"duration_sec": round3(cursorSec), "timeline_start_sec": 0.0, "volume": bgmVol,
				})
			}
		}
	}
	if len(clips) == 0 {
		clips = append(clips, map[string]any{
			"id": "clip_placeholder", "name": projName, "media_path": "/placeholder/source.mp4",
			"track_type": "video", "source_in_sec": 0.0, "duration_sec": 10.0, "timeline_start_sec": 0.0,
		})
	}
	return projName, wDim, hDim, fps, clips, subtitles, nil
}

func wantsBinaryDownload(r *http.Request, acceptHint string) bool {
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("download")))
	if q == "1" || q == "true" || q == "yes" {
		return true
	}
	return strings.Contains(strings.ToLower(r.Header.Get("Accept")), acceptHint)
}

func handleExportJianying(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		projID := chi.URLParam(r, "id")
		var req struct {
			BundleMedia bool `json:"bundle_media"`
		}
		_ = common.DecodeJSON(r, &req)

		projName, wDim, hDim, fps, clips, subs, err := buildExportTimelinePayload(r, d, claims.WorkspaceID, projID)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, err.Error())
			return
		}
		if !common.PrecheckSyncPoints(w, r, d, claims, "clip_export", 1) {
			return
		}
		outRel := filepath.Join("exports", claims.WorkspaceID, fmt.Sprintf("jianying_%s_%d.zip", projID, time.Now().Unix()))
		outAbs, err := d.Storage.SafePath(outRel)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		_ = os.MkdirAll(filepath.Dir(outAbs), 0o755)

		mwRes, err := d.Media.ExportJianyingV2(r.Context(), media.JianyingExportV2Request{
			ProjectName:   projName,
			OutputZipPath: outAbs,
			Width:         wDim,
			Height:        hDim,
			FPS:           fps,
			Clips:         toTimelineClipsV2(clips),
			Subtitles:     subs,
			BundleMedia:   req.BundleMedia,
			Metadata:      map[string]any{"clip_project_id": projID},
		})
		if err != nil {
			common.Error(w, http.StatusBadGateway, common.CodeUpstream, "生成剪映草稿失败: "+err.Error())
			return
		}
		delete(mwRes, "output_zip_path")
		delete(mwRes, "output_path")
		filename := projName + "_剪映草稿.zip"
		ast, _ := registerAssetAtPath(r.Context(), d, claims.WorkspaceID, claims.UserID, "archive", "clip_output", filename, "application/zip", projID, outRel, outAbs, 0, "", mwRes)
		_ = common.CommitSyncPoints(r.Context(), d, claims, "clip_export", filename, 1)
		if ast != nil {
			appendProjectExportHistory(r, d, projID, "jianying_zip", filename, ast.ID, req.BundleMedia, len(clips), claims.UserID)
		}
		if wantsBinaryDownload(r, "application/zip") {
			w.Header().Set("Content-Type", "application/zip")
			w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`, "jianying_draft.zip", url.PathEscape(filename)))
			http.ServeFile(w, r, outAbs)
			return
		}
		signedURL, _, _, _ := d.Storage.SignPublicURL(outRel, filename, 2*time.Hour)
		resp := map[string]any{"export": mwRes, "filename": filename, "signed_url": signedURL}
		if ast != nil {
			resp["asset_id"] = ast.ID
			resp["download_url"] = "/api/v1/assets/" + ast.ID + "/download"
		}
		common.OK(w, resp)
	}
}

func handleExportOTIO(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		projID := chi.URLParam(r, "id")
		projName, _, _, fps, clips, subs, err := buildExportTimelinePayload(r, d, claims.WorkspaceID, projID)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, err.Error())
			return
		}
		if !common.PrecheckSyncPoints(w, r, d, claims, "clip_export", 1) {
			return
		}
		outRel := filepath.Join("exports", claims.WorkspaceID, fmt.Sprintf("timeline_%s_%d.otio", projID, time.Now().Unix()))
		outAbs, err := d.Storage.SafePath(outRel)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		_ = os.MkdirAll(filepath.Dir(outAbs), 0o755)

		mwRes, err := d.Media.ExportOTIOV2(r.Context(), media.OTIOExportV2Request{
			ProjectName: projName,
			OutputPath:  outAbs,
			FPS:         fps,
			Clips:       toTimelineClipsV2(clips),
			Subtitles:   subs,
			Metadata:    map[string]any{"clip_project_id": projID},
		})
		if err != nil {
			common.Error(w, http.StatusBadGateway, common.CodeUpstream, "导出 OTIO 时间线失败: "+err.Error())
			return
		}
		delete(mwRes, "output_path")
		filename := projName + ".otio"
		ast, _ := registerAssetAtPath(r.Context(), d, claims.WorkspaceID, claims.UserID, "archive", "clip_output", filename, "application/json", projID, outRel, outAbs, 0, "", mwRes)
		_ = common.CommitSyncPoints(r.Context(), d, claims, "clip_export", filename, 1)
		if ast != nil {
			appendProjectExportHistory(r, d, projID, "otio", filename, ast.ID, false, len(clips), claims.UserID)
		}
		if wantsBinaryDownload(r, "application/octet-stream") {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`, "timeline.otio", url.PathEscape(filename)))
			http.ServeFile(w, r, outAbs)
			return
		}
		signedURL, _, _, _ := d.Storage.SignPublicURL(outRel, filename, 2*time.Hour)
		resp := map[string]any{"export": mwRes, "filename": filename, "signed_url": signedURL}
		if ast != nil {
			resp["asset_id"] = ast.ID
			resp["download_url"] = "/api/v1/assets/" + ast.ID + "/download"
		}
		common.OK(w, resp)
	}
}

func handleExportSRT(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		projID := chi.URLParam(r, "id")
		projName, _, _, _, clips, subs, err := buildExportTimelinePayload(r, d, claims.WorkspaceID, projID)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, err.Error())
			return
		}
		cues := make([]SubtitleCueItem, 0, len(subs))
		for i, s := range subs {
			cues = append(cues, SubtitleCueItem{
				Index: i + 1, StartSec: floatFromAny(s["start_sec"]), EndSec: floatFromAny(s["end_sec"]), Text: strFromAny(s["text"]),
			})
		}
		srtText := buildSRT(cues)
		if strings.TrimSpace(srtText) == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "当前工程暂无可导出的有效字幕条目")
			return
		}
		filename := projName + ".srt"
		ast, err := registerAssetFromBytes(r.Context(), d, claims.WorkspaceID, claims.UserID, "subtitle", "clip_output", filename, "application/x-subrip", projID, []byte(srtText), map[string]any{
			"cue_count": len(cues),
		})
		if err != nil || ast == nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "生成 SRT 字幕文件失败")
			return
		}
		appendProjectExportHistory(r, d, projID, "srt", filename, ast.ID, false, len(clips), claims.UserID)
		if wantsBinaryDownload(r, "text/plain") {
			w.Header().Set("Content-Type", "application/x-subrip; charset=utf-8")
			w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`, "subtitles.srt", url.PathEscape(filename)))
			_, _ = w.Write([]byte(srtText))
			return
		}
		signedURL, _, _, _ := d.Storage.SignPublicURL(ast.StoragePath, filename, 2*time.Hour)
		common.OK(w, map[string]any{
			"asset_id": ast.ID, "filename": filename, "cue_count": len(cues),
			"download_url": "/api/v1/assets/" + ast.ID + "/download", "signed_url": signedURL, "srt_content": srtText,
		})
	}
}

func handleExportCleanMaster(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := requireClaims(w, r)
		if !ok || !requireDB(w, d) {
			return
		}
		projID := chi.URLParam(r, "id")
		var projName, cleanID string
		err := d.DB.Pool.QueryRow(r.Context(), `
			SELECT p.name, COALESCE(NULLIF(p.render_config->>'clean_asset_id',''),
			  (SELECT m.id FROM media_assets m WHERE m.project_id = p.id AND m.source_tag='clip_output' AND m.asset_type='video' AND m.meta->>'variant'='clean_master' AND m.deleted_at IS NULL ORDER BY m.created_at DESC LIMIT 1), '')
			FROM clip_projects p WHERE p.id=$1 AND p.workspace_id=$2
		`, projID, claims.WorkspaceID).Scan(&projName, &cleanID)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "剪辑工程不存在")
			return
		}
		if cleanID == "" {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "尚未生成无字幕洁净母版，请先完成成片渲染")
			return
		}
		ast, err := loadAsset(r.Context(), d, claims.WorkspaceID, cleanID)
		if err != nil || ast.AbsPath == "" {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, "洁净母版文件不存在")
			return
		}
		filename := projName + "_无字幕洁净版.mp4"
		appendProjectExportHistory(r, d, projID, "clean_master", filename, ast.ID, false, 1, claims.UserID)
		if wantsBinaryDownload(r, "video/mp4") {
			w.Header().Set("Content-Type", "video/mp4")
			w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`, "clean_master.mp4", url.PathEscape(filename)))
			http.ServeFile(w, r, ast.AbsPath)
			return
		}
		signedURL, _, _, _ := d.Storage.SignPublicURL(ast.StoragePath, filename, 2*time.Hour)
		common.OK(w, map[string]any{
			"asset_id": ast.ID, "filename": filename,
			"download_url": "/api/v1/assets/" + ast.ID + "/download", "signed_url": signedURL,
		})
	}
}
