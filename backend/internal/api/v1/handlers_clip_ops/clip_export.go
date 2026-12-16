package handlers_clip_ops

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/go-chi/chi/v5"
)

func buildExportTimelinePayload(r *http.Request, d *common.Deps, workspaceID, projID string) (string, int, int, float64, []map[string]any, []map[string]any, error) {
	var projName, ratio, res string
	var srcRaw, asrRaw []byte
	err := d.DB.Pool.QueryRow(r.Context(), `
		SELECT name, aspect_ratio, resolution, source_assets, asr_transcript
		FROM clip_projects WHERE id=$1 AND workspace_id=$2
	`, projID, workspaceID).Scan(&projName, &ratio, &res, &srcRaw, &asrRaw)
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

	if len(approved) > 0 && primaryPath != "" {
		for _, c := range approved {
			cFPS := floatFromAny(c["fps"])
			if cFPS <= 0 {
				cFPS = 30.0
			}
			fps = cFPS
			sSec := floatFromAny(c["start_sec"])
			durSec := floatFromAny(c["duration_sec"])
			if durSec <= 0 {
				durSec = 5.0
			}
			clipPath := primaryPath
			if outID := strFromAny(c["output_asset_id"]); outID != "" {
				if ast, err := loadAsset(r.Context(), d, workspaceID, outID); err == nil && ast.AbsPath != "" {
					clipPath = ast.AbsPath
					sSec = 0
				}
			}
			clips = append(clips, map[string]any{
				"id":                 strFromAny(c["id"]),
				"name":               strFromAny(c["title"]),
				"media_path":         clipPath,
				"track_type":         "video",
				"source_in_sec":      sSec,
				"duration_sec":       durSec,
				"timeline_start_sec": cursorSec,
				"volume":             1.0,
			})
			if rawCues, ok := c["subtitle_cues"].([]SubtitleCueItem); ok {
				for _, cue := range rawCues {
					subtitles = append(subtitles, map[string]any{
						"start_sec": round3(cursorSec + cue.StartSec),
						"end_sec":   round3(cursorSec + cue.EndSec),
						"text":      cue.Text,
					})
				}
			}
			cursorSec += durSec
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
		outRel := filepath.Join("exports", claims.WorkspaceID, fmt.Sprintf("jianying_%s_%d.zip", projID, time.Now().Unix()))
		outAbs, err := d.Storage.SafePath(outRel)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		_ = os.MkdirAll(filepath.Dir(outAbs), 0o755)

		mwRes, err := d.Media.ExportJianying(r.Context(), map[string]any{
			"project_name":    projName,
			"output_zip_path": outAbs,
			"width":           wDim,
			"height":          hDim,
			"fps":             fps,
			"clips":           clips,
			"subtitles":       subs,
			"bundle_media":    req.BundleMedia,
		})
		if err != nil {
			common.Error(w, http.StatusBadGateway, common.CodeUpstream, "生成剪映草稿失败: "+err.Error())
			return
		}
		delete(mwRes, "output_zip_path")
		delete(mwRes, "output_path")
		filename := projName + "_剪映草稿.zip"
		ast, _ := registerAssetAtPath(r.Context(), d, claims.WorkspaceID, claims.UserID, "archive", "clip_output", filename, "application/zip", projID, outRel, outAbs, 0, "", mwRes)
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
		outRel := filepath.Join("exports", claims.WorkspaceID, fmt.Sprintf("timeline_%s_%d.otio", projID, time.Now().Unix()))
		outAbs, err := d.Storage.SafePath(outRel)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		_ = os.MkdirAll(filepath.Dir(outAbs), 0o755)

		mwRes, err := d.Media.ExportOTIO(r.Context(), map[string]any{
			"project_name": projName,
			"output_path":  outAbs,
			"fps":          fps,
			"clips":        clips,
			"subtitles":    subs,
			"metadata":     map[string]any{"clip_project_id": projID},
		})
		if err != nil {
			common.Error(w, http.StatusBadGateway, common.CodeUpstream, "导出 OTIO 时间线失败: "+err.Error())
			return
		}
		delete(mwRes, "output_path")
		filename := projName + ".otio"
		ast, _ := registerAssetAtPath(r.Context(), d, claims.WorkspaceID, claims.UserID, "archive", "clip_output", filename, "application/json", projID, outRel, outAbs, 0, "", mwRes)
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
