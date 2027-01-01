package handlers_visual

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/media"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/srvor"
	"github.com/google/uuid"
)

type directorCompletedSegment struct {
	SegIndex        int            `json:"seg_index"`
	Index           int            `json:"index"`
	AssetID         string         `json:"asset_id"`
	URL             string         `json:"url"`
	DownloadURL     string         `json:"download_url"`
	Filename        string         `json:"filename"`
	StartSec        float64        `json:"start_sec"`
	EndSec          float64        `json:"end_sec"`
	DurationSec     int            `json:"duration_sec"`
	Mode            string         `json:"mode"`
	Reused          bool           `json:"reused,omitempty"`
	EffectiveImages []string       `json:"effective_images,omitempty"`
	EffectiveVideos []string       `json:"effective_videos,omitempty"`
	EffectiveAudios []string       `json:"effective_audios,omitempty"`
	Meta            map[string]any `json:"meta,omitempty"`
}

type reusableDirectorSegment struct {
	SegIndex          int
	AssetID           string
	AbsPath           string
	URL               string
	Filename          string
	Prompt            string
	Mode              string
	UsedPrevLastFrame *bool
}

type directorExecOptions struct {
	SelectedSegmentIndices []int
	ReuseTaskID            string
	RunMask                map[int]bool
	ReusedSegments         map[int]reusableDirectorSegment
	DirectorMeta           map[string]any
}

type memDirectorTaskCache struct {
	WorkspaceID string
	Segments    map[int]reusableDirectorSegment
}

var memDirectorTaskSegments = struct {
	sync.RWMutex
	tasks map[string]memDirectorTaskCache
}{tasks: map[string]memDirectorTaskCache{}}

func recordMemDirectorSegment(wsID, taskID string, seg reusableDirectorSegment) {
	if taskID == "" || seg.SegIndex <= 0 || seg.AssetID == "" {
		return
	}
	memDirectorTaskSegments.Lock()
	defer memDirectorTaskSegments.Unlock()
	entry, ok := memDirectorTaskSegments.tasks[taskID]
	if !ok {
		entry = memDirectorTaskCache{WorkspaceID: wsID, Segments: map[int]reusableDirectorSegment{}}
	}
	entry.Segments[seg.SegIndex] = seg
	memDirectorTaskSegments.tasks[taskID] = entry
}

func findReusableSegment(reused map[int]reusableDirectorSegment, pos int, seg directorSegmentInput) (reusableDirectorSegment, bool) {
	if len(reused) == 0 {
		return reusableDirectorSegment{}, false
	}
	if seg.Index > 0 {
		if r, ok := reused[seg.Index]; ok {
			return r, true
		}
	}
	if r, ok := reused[pos+1]; ok {
		return r, true
	}
	return reusableDirectorSegment{}, false
}

func loadReusableDirectorSegments(ctx context.Context, d *common.Deps, wsID, reuseTaskID string) (map[int]reusableDirectorSegment, error) {
	reuseTaskID = strings.TrimSpace(reuseTaskID)
	if reuseTaskID == "" {
		return nil, fmt.Errorf("reuse_task_id 不能为空")
	}
	out := map[int]reusableDirectorSegment{}
	if hasDB(d) {
		var resultRaw []byte
		var topAssetID string
		err := d.DB.Pool.QueryRow(ctx, `
			SELECT result_payload, COALESCE(output_asset_id,'')
			FROM generation_tasks WHERE id=$1 AND workspace_id=$2
		`, reuseTaskID, wsID).Scan(&resultRaw, &topAssetID)
		if err != nil {
			return nil, fmt.Errorf("未找到当前工作空间内可复用的原导演任务 %s", reuseTaskID)
		}
		rows, qErr := d.DB.Pool.Query(ctx, `
			SELECT seg_index, status, prompt, COALESCE(output_asset_id,''), COALESCE(meta->>'used_prev_last_frame','')
			FROM task_segments
			WHERE task_id=$1 AND COALESCE(output_asset_id,'') <> ''
			ORDER BY seg_index ASC
		`, reuseTaskID)
		if qErr == nil {
			defer rows.Close()
			for rows.Next() {
				var sIdx int
				var st, prompt, assetID, usedRaw string
				if rows.Scan(&sIdx, &st, &prompt, &assetID, &usedRaw) == nil && sIdx > 0 && assetID != "" {
					if absPath, fname, _, rErr := resolveAssetRecord(ctx, d, wsID, assetID); rErr == nil && absPath != "" {
						if fi, sErr := os.Stat(absPath); sErr == nil && fi.Size() > 0 {
							var usedPtr *bool
							if usedRaw == "true" {
								v := true
								usedPtr = &v
							} else if usedRaw == "false" {
								v := false
								usedPtr = &v
							}
							out[sIdx] = reusableDirectorSegment{
								SegIndex: sIdx, AssetID: assetID, AbsPath: absPath, Filename: fname,
								URL: fmt.Sprintf("/api/v1/assets/%s/download?inline=1", assetID), Prompt: prompt,
								UsedPrevLastFrame: usedPtr,
							}
						}
					}
				}
			}
		}
		if len(resultRaw) > 0 {
			var payload struct {
				CompletedSegments []directorCompletedSegment `json:"completed_segments"`
			}
			if json.Unmarshal(resultRaw, &payload) == nil {
				for _, item := range payload.CompletedSegments {
					if item.AssetID == "" {
						continue
					}
					idx := item.SegIndex
					if idx <= 0 {
						idx = item.Index
					}
					if idx <= 0 {
						continue
					}
					if _, exists := out[idx]; exists {
						continue
					}
					if absPath, fname, _, rErr := resolveAssetRecord(ctx, d, wsID, item.AssetID); rErr == nil && absPath != "" {
						if fi, sErr := os.Stat(absPath); sErr == nil && fi.Size() > 0 {
							var usedPtr *bool
							if b, hasB := item.Meta["used_prev_last_frame"].(bool); hasB {
								usedPtr = &b
							}
							out[idx] = reusableDirectorSegment{
								SegIndex: idx, AssetID: item.AssetID, AbsPath: absPath, Filename: fname,
								URL: fmt.Sprintf("/api/v1/assets/%s/download?inline=1", item.AssetID), Mode: item.Mode,
								UsedPrevLastFrame: usedPtr,
							}
						}
					}
				}
			}
		}
		if len(out) == 0 && topAssetID != "" {
			if absPath, fname, _, rErr := resolveAssetRecord(ctx, d, wsID, topAssetID); rErr == nil && absPath != "" {
				if fi, sErr := os.Stat(absPath); sErr == nil && fi.Size() > 0 {
					out[1] = reusableDirectorSegment{
						SegIndex: 1, AssetID: topAssetID, AbsPath: absPath, Filename: fname,
						URL: fmt.Sprintf("/api/v1/assets/%s/download?inline=1", topAssetID),
					}
				}
			}
		}
		return out, nil
	}

	memDirectorTaskSegments.RLock()
	cached, ok := memDirectorTaskSegments.tasks[reuseTaskID]
	memDirectorTaskSegments.RUnlock()
	if !ok || (cached.WorkspaceID != "" && cached.WorkspaceID != wsID) {
		return nil, fmt.Errorf("未找到当前工作空间内可复用的原导演任务 %s", reuseTaskID)
	}
	for sIdx, item := range cached.Segments {
		if absPath, fname, _, rErr := resolveAssetRecord(ctx, d, wsID, item.AssetID); rErr == nil && absPath != "" {
			if fi, sErr := os.Stat(absPath); sErr == nil && fi.Size() > 0 {
				item.AbsPath = absPath
				if item.Filename == "" {
					item.Filename = fname
				}
				out[sIdx] = item
			}
		}
	}
	return out, nil
}

func mergeUniqueAssetIDs(base, extra []string, limit int) []string {
	out := make([]string, 0, len(base)+len(extra))
	seen := map[string]bool{}
	for _, list := range [][]string{base, extra} {
		for _, raw := range list {
			id := strings.TrimSpace(raw)
			if id == "" || seen[id] {
				continue
			}
			seen[id] = true
			out = append(out, id)
			if limit > 0 && len(out) >= limit {
				return out
			}
		}
	}
	return out
}

func applyDirectorSlotOverrides(commonIDs, explicitIDs []string, mentions []resolvedMediaRef, mode string, limit int) []string {
	inCommon := make(map[string]bool, len(commonIDs))
	eff := make([]string, 0, len(commonIDs))
	for _, id := range commonIDs {
		id = strings.TrimSpace(id)
		if id != "" && !inCommon[id] {
			inCommon[id] = true
			eff = append(eff, id)
		}
	}

	overrides := make([]string, 0, len(explicitIDs)+len(mentions))
	seenOv := map[string]bool{}
	for _, id := range explicitIDs {
		id = strings.TrimSpace(id)
		if id != "" && !seenOv[id] {
			seenOv[id] = true
			overrides = append(overrides, id)
		}
	}
	for _, m := range mentions {
		id := strings.TrimSpace(m.ID)
		if id != "" && !inCommon[id] && !seenOv[id] {
			seenOv[id] = true
			overrides = append(overrides, id)
		}
	}

	if mode == "t2v" && len(overrides) == 0 && len(mentions) == 0 {
		return nil
	}
	if len(overrides) > 0 {
		if mode == "i2v" {
			return overrides[:1]
		}
		if mode == "fl2v" && len(overrides) >= 2 {
			return overrides[:2]
		}
		if len(eff) == 0 {
			if limit > 0 && len(overrides) > limit {
				return overrides[:limit]
			}
			return overrides
		}
		for idx, id := range overrides {
			if idx < len(eff) {
				eff[idx] = id
			} else {
				eff = append(eff, id)
			}
		}
		dedup := mergeUniqueAssetIDs(eff, nil, limit)
		return dedup
	}
	if mode == "i2v" && len(mentions) > 0 && mentions[0].ID != "" {
		return mergeUniqueAssetIDs([]string{mentions[0].ID}, eff, limit)
	}
	if limit > 0 && len(eff) > limit {
		return eff[:limit]
	}
	return eff
}

func extractDirectorVideoRefFramesCached(
	ctx context.Context, d *common.Deps, wsID string, videoIDs []string, cache map[string][]srvor.FilePart,
) []srvor.FilePart {
	if len(videoIDs) == 0 {
		return nil
	}
	missing := make([]string, 0, len(videoIDs))
	for _, vid := range videoIDs {
		if _, ok := cache[vid]; !ok {
			missing = append(missing, vid)
		}
	}
	if len(missing) > 0 && d != nil && d.Media != nil {
		for _, vid := range missing {
			frames := extractDirectorVideoRefFrames(ctx, d, wsID, []string{vid})
			cache[vid] = frames
		}
	}
	out := make([]srvor.FilePart, 0, len(videoIDs)*2)
	for _, vid := range videoIDs {
		out = append(out, cache[vid]...)
	}
	return out
}

// extractDirectorVideoRefFrames 从公共 VideoAssetIDs 抽取首尾关键帧作为 v2v/rv2v 真实视觉参考，防止静默退化为 t2va。
func extractDirectorVideoRefFrames(ctx context.Context, d *common.Deps, wsID string, videoIDs []string) []srvor.FilePart {
	if len(videoIDs) == 0 || d == nil || d.Media == nil {
		return nil
	}
	tmpDir, err := os.MkdirTemp("", "opc_dir_vref_*")
	if err != nil {
		return nil
	}
	defer os.RemoveAll(tmpDir)
	out := make([]srvor.FilePart, 0, len(videoIDs)*2)
	for vi, vid := range videoIDs {
		absPath, _, _, err := resolveAssetRecord(ctx, d, wsID, vid)
		if err != nil || absPath == "" {
			continue
		}
		frameDir := filepath.Join(tmpDir, fmt.Sprintf("v%d", vi))
		_ = os.MkdirAll(frameDir, 0o755)
		res, err := d.Media.ExtractFrames(ctx, map[string]any{
			"input_path": absPath, "output_dir": frameDir, "mode": "uniform", "max_frames": 2, "image_format": "png",
		})
		if err != nil {
			continue
		}
		rawFrames, _ := res["frames"].([]any)
		for fi, item := range rawFrames {
			if m, ok := item.(map[string]any); ok {
				if p, _ := m["path"].(string); p != "" {
					if data, rErr := os.ReadFile(p); rErr == nil && len(data) > 0 {
						out = append(out, srvor.FilePart{Filename: fmt.Sprintf("vref_%d_%d.png", vi+1, fi+1), Data: data})
					}
				}
			}
		}
	}
	return out
}

func executeDirectorPipeline(
	ctx context.Context, d *common.Deps, wsID, userID, taskID, wfID, turboMode string,
	steps, defaultShortEdge int, cp directorCommonParams, segs []directorSegmentInput,
) (*savedAsset, error) {
	asset, _, err := executeDirectorPipelineWithOptions(
		ctx, d, wsID, userID, taskID, wfID, turboMode, steps, defaultShortEdge, cp, segs, directorExecOptions{},
	)
	return asset, err
}

func executeDirectorPipelineWithOptions(
	ctx context.Context, d *common.Deps, wsID, userID, taskID, wfID, turboMode string,
	steps, defaultShortEdge int, cp directorCommonParams, segs []directorSegmentInput, opts directorExecOptions,
) (*savedAsset, []directorCompletedSegment, error) {
	commonRes := resolvePromptMentionsDetailed(ctx, d, wsID, cp.CommonPrompt, nil)
	commonClean := commonRes.CleanPrompt
	commonImageIDs := mergeUniqueAssetIDs(cp.ImageAssetIDs, commonRes.ImageIDs, 9)
	commonVideoIDs := mergeUniqueAssetIDs(cp.VideoAssetIDs, commonRes.VideoIDs, 3)
	commonAudioIDs := mergeUniqueAssetIDs(cp.AudioAssetIDs, commonRes.AudioIDs, 3)
	commonSlots := &promptMentionSlots{ImageIDs: commonImageIDs, VideoIDs: commonVideoIDs, AudioIDs: commonAudioIDs}
	videoFrameCache := map[string][]srvor.FilePart{}
	if len(commonVideoIDs) > 0 {
		_ = extractDirectorVideoRefFramesCached(ctx, d, wsID, commonVideoIDs, videoFrameCache)
	}

	fps := cp.FPS
	if fps <= 0 {
		fps = 24
	}
	shortEdge := cp.ShortEdge
	if shortEdge <= 0 {
		shortEdge = defaultShortEdge
	}
	directorMeta := opts.DirectorMeta
	if len(directorMeta) == 0 {
		directorMeta = buildDirectorMeta(cp, defaultShortEdge, opts.SelectedSegmentIndices, opts.ReuseTaskID)
	}

	clipPaths := make([]string, 0, len(segs))
	trimStartFrames := make([]int, 0, len(segs))
	trimDurations := make([]float64, 0, len(segs))
	fitModes := make([]string, 0, len(segs))
	completedSegments := make([]directorCompletedSegment, 0, len(segs))
	var assetBible []string
	if commonClean != "" {
		assetBible = []string{commonClean}
	}
	prevSegPrompts := make([]string, 0, len(segs))
	var firstSegAsset *savedAsset
	var prevLastFrame *srvor.FilePart
	var prevTailClip *srvor.FilePart
	cursorSec := 0.0
	reusedCount := 0

	for i, seg := range segs {
		segNum := i + 1
		segID := "seg_" + uuid.NewString()[:10]
		segTargetDur := float64(seg.DurationSec)
		if segTargetDur <= 0 {
			segTargetDur = 4.0
		}
		endSec := cursorSec + segTargetDur
		shouldRun := len(opts.RunMask) == 0 || opts.RunMask[i]
		nextNeedsLastFrame := i+1 < len(segs) && (len(opts.RunMask) == 0 || opts.RunMask[i+1]) && segmentNeedsPrevLastFrame(segs[i+1])
		nextNeedsTailClip := nextNeedsLastFrame && segmentNeedsNextTailClip(cp, segs, i)
		segFitMode := "trim"
		if nextNeedsLastFrame {
			segFitMode = "speed"
		}

		if !shouldRun {
			reused, okReuse := findReusableSegment(opts.ReusedSegments, i, seg)
			if !okReuse || reused.AbsPath == "" {
				return nil, nil, fmt.Errorf("第 %d 段未在原任务中找到可复用资产", segNum)
			}
			reusedCount++
			usedPrev := false
			if i > 0 {
				if reused.UsedPrevLastFrame != nil {
					usedPrev = *reused.UsedPrevLastFrame
				} else if segmentNeedsPrevLastFrame(seg) {
					// 相邻两段均为复用时不再依赖上段实时抽帧缓存，直接确保首帧去重裁剪 trimStartFrames=1
					usedPrev = true
				}
			}
			permURL := fmt.Sprintf("/api/v1/assets/%s/download?inline=1", reused.AssetID)
			segMeta := map[string]any{
				"url": permURL, "download_url": fmt.Sprintf("/api/v1/assets/%s/download", reused.AssetID),
				"reused": true, "used_prev_last_frame": usedPrev, "mode": seg.Mode, "director_meta": directorMeta,
			}
			upsertTaskSegmentWithMeta(ctx, d, segID, taskID, segNum, queue.StatusCompleted, cursorSec, endSec, reused.Prompt, reused.AssetID, "", segMeta)
			recordMemDirectorSegment(wsID, taskID, reusableDirectorSegment{
				SegIndex: segNum, AssetID: reused.AssetID, AbsPath: reused.AbsPath, URL: permURL, Filename: reused.Filename, Prompt: reused.Prompt, Mode: seg.Mode, UsedPrevLastFrame: &usedPrev,
			})
			item := directorCompletedSegment{
				SegIndex: segNum, Index: segNum, AssetID: reused.AssetID, URL: permURL,
				DownloadURL: fmt.Sprintf("/api/v1/assets/%s/download", reused.AssetID),
				Filename:    reused.Filename, StartSec: cursorSec, EndSec: endSec, DurationSec: seg.DurationSec, Mode: seg.Mode, Reused: true, Meta: segMeta,
			}
			completedSegments = append(completedSegments, item)
			if firstSegAsset == nil {
				firstSegAsset = &savedAsset{ID: reused.AssetID, AssetType: "video", Filename: reused.Filename, AbsPath: reused.AbsPath, SignedURL: permURL}
			}
			clipPaths = append(clipPaths, reused.AbsPath)
			trimDurations = append(trimDurations, segTargetDur)
			fitModes = append(fitModes, segFitMode)
			if usedPrev {
				trimStartFrames = append(trimStartFrames, 1)
			} else {
				trimStartFrames = append(trimStartFrames, 0)
			}
			reusedPrompt := strings.TrimSpace(reused.Prompt)
			if reusedPrompt == "" {
				reusedPrompt = strings.TrimSpace(seg.Prompt)
			}
			prevSegPrompts = append(prevSegPrompts, reusedPrompt)
			cursorSec = endSec
			updateTaskProgress(ctx, d, wsID, taskID, queue.StatusSegmented, 10+(segNum*75)/len(segs), segNum, len(segs),
				fmt.Sprintf("已复用第 %d/%d 段原成片，可直接预览", segNum, len(segs)), "", "", map[string]any{
					"completed_segments": completedSegments, "latest_segment": item, "director_meta": directorMeta,
				})
			if nextNeedsLastFrame && d != nil && d.SRVOR != nil {
				if rawMP4, rErr := os.ReadFile(reused.AbsPath); rErr == nil && len(rawMP4) > 0 {
					if lf, lfErr := d.SRVOR.ExtractLastFrame(ctx, srvor.FilePart{Filename: reused.Filename, Data: rawMP4}); lfErr == nil && lf.IsBinary && len(lf.BinaryData) > 0 {
						cpPart := srvor.FilePart{Filename: fmt.Sprintf("lastframe_%02d.png", segNum), Data: lf.BinaryData}
						prevLastFrame = &cpPart
					}
				}
			}
			if nextNeedsTailClip {
				prevTailClip = extractDirectorTailClipPart(ctx, d, wsID, taskID, segNum, reused.AbsPath)
			} else {
				prevTailClip = nil
			}
			continue
		}

		segAsset, item, nextLastFrame, nextTailClip, err := renderDirectorSingleSegment(
			ctx, d, wsID, userID, taskID, wfID, turboMode, steps, shortEdge, fps,
			cp, seg, segNum, len(segs), segID, cursorSec, endSec, commonClean,
			commonImageIDs, commonVideoIDs, commonAudioIDs, commonSlots, videoFrameCache,
			prevLastFrame, prevTailClip, nextNeedsLastFrame, nextNeedsTailClip, completedSegments, directorMeta,
			assetBible, prevSegPrompts,
		)
		if err != nil {
			return nil, nil, err
		}
		if segClean, _ := item.Meta["raw_segment_prompt"].(string); strings.TrimSpace(segClean) != "" {
			prevSegPrompts = append(prevSegPrompts, segClean)
		} else {
			prevSegPrompts = append(prevSegPrompts, seg.Prompt)
		}
		if firstSegAsset == nil {
			firstSegAsset = segAsset
		}
		completedSegments = append(completedSegments, item)
		clipPaths = append(clipPaths, segAsset.AbsPath)
		trimDurations = append(trimDurations, segTargetDur)
		fitModes = append(fitModes, segFitMode)
		if b, _ := item.Meta["used_prev_last_frame"].(bool); b {
			trimStartFrames = append(trimStartFrames, 1)
		} else {
			trimStartFrames = append(trimStartFrames, 0)
		}
		cursorSec = endSec
		prevLastFrame = nextLastFrame
		prevTailClip = nextTailClip
		updateTaskProgress(ctx, d, wsID, taskID, queue.StatusSegmented, 10+(segNum*75)/len(segs), segNum, len(segs),
			fmt.Sprintf("第 %d/%d 段已完成，可立即预览", segNum, len(segs)), "", "", map[string]any{
				"completed_segments": completedSegments, "latest_segment": item, "director_meta": directorMeta,
			})
	}

	needsOriginalAudio := strings.ToLower(cp.SoundMode) == "original" && len(commonAudioIDs) > 0
	if len(clipPaths) == 1 && firstSegAsset != nil && !needsOriginalAudio {
		updateTaskProgress(ctx, d, wsID, taskID, queue.StatusCompleted, 100, 1, 1, "导演台单段渲染完成", "", firstSegAsset.ID, map[string]any{
			"asset": firstSegAsset, "completed_segments": completedSegments, "director_meta": directorMeta, "reused_segments_count": reusedCount,
		})
		return firstSegAsset, completedSegments, nil
	}

	updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, 92, len(segs), len(segs), "正在无缝拼接全部导演分段", "", "", map[string]any{
		"completed_segments": completedSegments, "director_meta": directorMeta,
	})
	outRel := filepath.Join("assets", sanitizeForRel(wsID), "gen_video", fmt.Sprintf("director_%s.mp4", taskID))
	outAbs, err := d.Storage.SafePath(outRel)
	if err != nil {
		return nil, nil, err
	}
	concatReq := map[string]any{
		"input_paths":       clipPaths,
		"output_path":       outAbs,
		"mode":              "concat",
		"target_fps":        float64(fps),
		"crf":               16,
		"trim_start_frames": trimStartFrames,
		"trim_durations":    trimDurations,
		"fit_modes":         fitModes,
	}
	if needsOriginalAudio {
		if aAbs, _, _, aErr := resolveAssetRecord(ctx, d, wsID, commonAudioIDs[0]); aErr == nil {
			concatReq["replace_audio_path"] = aAbs
		}
	}
	if _, err := d.Media.ConcatVideo(ctx, concatReq); err != nil {
		return nil, nil, fmt.Errorf("导演台多段拼接失败: %w", err)
	}
	finalAsset, err := registerExistingFileAsset(ctx, d, wsID, userID, "video", "gen_video", filepath.Base(outAbs), "video/mp4", taskID, "director", outRel, outAbs, 0, "", map[string]any{
		"task_id": taskID, "workflow_id": wfID, "segments_count": len(segs), "reused_segments_count": reusedCount, "director_meta": directorMeta,
	})
	if err != nil {
		return nil, nil, err
	}
	updateTaskProgress(ctx, d, wsID, taskID, queue.StatusCompleted, 100, len(segs), len(segs), "导演台多段成片完成", "", finalAsset.ID, map[string]any{
		"asset": finalAsset, "completed_segments": completedSegments, "director_meta": directorMeta, "reused_segments_count": reusedCount,
	})
	return finalAsset, completedSegments, nil
}

var directorAtImageMentionPattern = regexp.MustCompile(`(?i)@image(?:\s*[1-9]\d*)?`)

func countPromptImageMentions(prompt string) int {
	spans := collectPromptMentionSpans(prompt)
	count := 0
	for _, sp := range spans {
		if sp.kind == "image" {
			count++
		}
	}
	inSpans := func(s, e int) bool {
		for _, sp := range spans {
			if s < sp.end && e > sp.start {
				return true
			}
		}
		return false
	}
	for _, idx := range directorAtImageMentionPattern.FindAllStringIndex(prompt, -1) {
		if inSpans(idx[0], idx[1]) {
			continue
		}
		if idx[0] > 0 {
			prevRune, _ := utf8.DecodeLastRuneInString(prompt[:idx[0]])
			if isASCIIWordOrDot(prevRune) {
				continue
			}
		}
		if idx[1] < len(prompt) {
			nextRune, size := utf8.DecodeRuneInString(prompt[idx[1]:])
			if isASCIIWordChar(nextRune) {
				continue
			}
			if nextRune == '.' && idx[1]+size < len(prompt) {
				afterDot, _ := utf8.DecodeRuneInString(prompt[idx[1]+size:])
				if isASCIIWordChar(afterDot) {
					continue
				}
			}
		}
		count++
	}
	return count
}

func segmentNeedsPrevLastFrame(seg directorSegmentInput) bool {
	if !seg.ChainLastFrame {
		return false
	}
	imgRefCount := len(seg.ReferenceAssetIDs) + countPromptImageMentions(seg.Prompt)
	if seg.Mode == "i2v" && imgRefCount > 0 {
		return false
	}
	if seg.Mode == "fl2v" && imgRefCount >= 2 {
		return false
	}
	return true
}

func segmentNeedsNextTailClip(cp directorCommonParams, segs []directorSegmentInput, i int) bool {
	if !cp.TailClipInertia || i+1 >= len(segs) {
		return false
	}
	nextSeg := segs[i+1]
	if !segmentNeedsPrevLastFrame(nextSeg) || nextSeg.Mode == "t2v" {
		return false
	}
	return len(nextSeg.ReferenceAssetIDs) == 0 && len(nextSeg.VideoAssetIDs) == 0 && countPromptImageMentions(nextSeg.Prompt) == 0
}

func segmentUsesTailClipInertia(
	cp directorCommonParams, seg directorSegmentInput, usedPrevLastFrame bool, prevTailClip *srvor.FilePart, segParts []srvor.FilePart,
) bool {
	if !cp.TailClipInertia || !usedPrevLastFrame || prevTailClip == nil || len(prevTailClip.Data) == 0 || len(segParts) == 0 {
		return false
	}
	if seg.Mode == "t2v" || (seg.Mode == "fl2v" && len(segParts) > 1) {
		return false
	}
	return len(seg.ReferenceAssetIDs) == 0 && len(seg.VideoAssetIDs) == 0 && countPromptImageMentions(seg.Prompt) == 0
}

func extractDirectorTailClipPart(ctx context.Context, d *common.Deps, wsID, taskID string, segNum int, videoAbsPath string) *srvor.FilePart {
	if d == nil || d.Media == nil || d.Storage == nil || strings.TrimSpace(videoAbsPath) == "" {
		return nil
	}
	tailRel := filepath.Join("tmp_tail", sanitizeForRel(wsID), fmt.Sprintf("%s_seg%02d_tail.mp4", sanitizeForRel(taskID), segNum))
	tailAbs, err := d.Storage.SafePath(tailRel)
	if err != nil {
		return nil
	}
	defer os.Remove(tailAbs)
	out, err := d.Media.ExtractTailClip(ctx, media.TailClipExtractRequest{
		InputPath:  videoAbsPath,
		OutputPath: tailAbs,
		TailSec:    2.2,
		KeepAudio:  false,
		MaxSizeMB:  4.9,
	})
	if err != nil {
		slog.Warn("V3 尾片惯性抽取失败，自动降级为静态尾帧接力", "task_id", taskID, "seg", segNum, "error", err)
		return nil
	}
	var actualDur float64
	if out != nil {
		switch v := out["actual_duration_sec"].(type) {
		case float64:
			actualDur = v
		case int:
			actualDur = float64(v)
		}
	}
	if actualDur < 2.0 {
		slog.Warn("V3 尾片实际时长不足 2.0s，安全降级为静态尾帧接力避免触发上游 500", "task_id", taskID, "seg", segNum, "actual_duration_sec", actualDur)
		return nil
	}
	data, err := os.ReadFile(tailAbs)
	if err != nil || len(data) == 0 {
		return nil
	}
	return &srvor.FilePart{Filename: fmt.Sprintf("tailclip_%02d.mp4", segNum), Data: data}
}

func hasExplicitDialogueCue(prompt string) bool {
	low := strings.ToLower(prompt)
	for _, cue := range []string{"<d>", "台词", "对白", "旁白", "说：", "说道", "dialogue", "voiceover", "speaks:", "speaking", "whispers:"} {
		if strings.Contains(low, cue) {
			return true
		}
	}
	return false
}

func renderDirectorSingleSegment(
	ctx context.Context, d *common.Deps, wsID, userID, taskID, wfID, turboMode string,
	steps, shortEdge, fps int, cp directorCommonParams, seg directorSegmentInput,
	segNum, segTotal int, segID string, cursorSec, endSec float64, commonClean string,
	commonImageIDs, commonVideoIDs, commonAudioIDs []string, commonSlots *promptMentionSlots,
	videoFrameCache map[string][]srvor.FilePart, prevLastFrame, prevTailClip *srvor.FilePart, nextNeedsLastFrame, nextNeedsTailClip bool,
	completedSoFar []directorCompletedSegment, directorMeta map[string]any,
	assetBible, prevSegPrompts []string,
) (*savedAsset, directorCompletedSegment, *srvor.FilePart, *srvor.FilePart, error) {
	segRes := resolvePromptMentionsDetailed(ctx, d, wsID, seg.Prompt, commonSlots)
	rawSegPrompt := strings.TrimSpace(segRes.CleanPrompt)
	mergedPrompt := ApplyMultiSegmentContinuityPolicy(prevSegPrompts, rawSegPrompt, assetBible)
	segSubj := classifyGridShotSubjectByText("", "", rawSegPrompt)
	if cp.FaceRefine && segSubj != gridSubjectArchOrObject && segSubj != gridSubjectScenery && segSubj != gridSubjectBackOrSide && segSubj != gridSubjectHandsOnly &&
		shouldApplyDirectorFaceRefine(strings.TrimSpace(commonClean+" "+rawSegPrompt)) {
		mergedPrompt += ", preserve natural facial identity and realistic skin detail"
	}
	if mergedPrompt == "" {
		mergedPrompt = "cinematic smooth shot"
	}

	effImgIDs := applyDirectorSlotOverrides(commonImageIDs, seg.ReferenceAssetIDs, segRes.Images, seg.Mode, 9)
	effVidIDs := applyDirectorSlotOverrides(commonVideoIDs, seg.VideoAssetIDs, segRes.Videos, seg.Mode, 3)
	effAudIDs := applyDirectorSlotOverrides(commonAudioIDs, seg.AudioAssetIDs, segRes.Audios, seg.Mode, 3)

	upsertTaskSegmentWithMeta(ctx, d, segID, taskID, segNum, queue.StatusRunning, cursorSec, endSec, mergedPrompt, "", "", map[string]any{
		"mode": seg.Mode, "effective_images": effImgIDs, "effective_videos": effVidIDs, "effective_audios": effAudIDs, "director_meta": directorMeta,
	})
	updateTaskProgress(ctx, d, wsID, taskID, queue.StatusSegmented, 10+((segNum-1)*75)/segTotal, segNum, segTotal,
		fmt.Sprintf("导演台渲染第 %d/%d 段 (%s)", segNum, segTotal, wfID), "", "", map[string]any{
			"completed_segments": completedSoFar, "director_meta": directorMeta,
		})

	mentionPartByID := map[string]srvor.FilePart{}
	for _, imgRef := range segRes.Images {
		if imgRef.ID != "" && imgRef.FilePart != nil && len(imgRef.FilePart.Data) > 0 {
			mentionPartByID[imgRef.ID] = *imgRef.FilePart
		}
	}
	loadOneImgPart := func(aid string) (srvor.FilePart, bool) {
		if fp, okM := mentionPartByID[aid]; okM {
			return fp, true
		}
		if fp, _, err := loadRefAssetOrCharacter(ctx, d, wsID, aid); err == nil {
			return fp, true
		}
		return srvor.FilePart{}, false
	}
	segParts := make([]srvor.FilePart, 0, 9)
	usedPrevLastFrame := false
	switch seg.Mode {
	case "i2v":
		hasExplicitSegRef := len(seg.ReferenceAssetIDs) > 0 || len(segRes.Images) > 0
		if hasExplicitSegRef && len(effImgIDs) > 0 {
			if fp, okL := loadOneImgPart(effImgIDs[0]); okL {
				segParts = append(segParts, fp)
			}
		} else if seg.ChainLastFrame && prevLastFrame != nil {
			segParts = append(segParts, *prevLastFrame)
			usedPrevLastFrame = true
		} else if len(effImgIDs) > 0 {
			if fp, okL := loadOneImgPart(effImgIDs[0]); okL {
				segParts = append(segParts, fp)
			}
		}
	case "fl2v":
		if (len(seg.ReferenceAssetIDs)+len(segRes.Images)) >= 2 && len(effImgIDs) >= 2 {
			for _, aid := range effImgIDs[:2] {
				if fp, okL := loadOneImgPart(aid); okL {
					segParts = append(segParts, fp)
				}
			}
		} else if seg.ChainLastFrame && prevLastFrame != nil {
			segParts = append(segParts, *prevLastFrame)
			usedPrevLastFrame = true
			if len(effImgIDs) > 0 {
				if fp, okL := loadOneImgPart(effImgIDs[0]); okL {
					segParts = append(segParts, fp)
				}
			}
		} else {
			for _, aid := range effImgIDs {
				if fp, okL := loadOneImgPart(aid); okL {
					segParts = append(segParts, fp)
					if len(segParts) >= 2 {
						break
					}
				}
			}
		}
	default:
		if seg.ChainLastFrame && prevLastFrame != nil && len(seg.ReferenceAssetIDs) == 0 {
			segParts = append(segParts, *prevLastFrame)
			usedPrevLastFrame = true
		}
		for _, aid := range effImgIDs {
			if fp, okL := loadOneImgPart(aid); okL {
				segParts = append(segParts, fp)
			}
		}
		if (seg.Mode == "v2v" || seg.Mode == "rv2v" || seg.Mode == "r2v") && len(effVidIDs) > 0 {
			segParts = append(segParts, extractDirectorVideoRefFramesCached(ctx, d, wsID, effVidIDs, videoFrameCache)...)
		}
		if len(segParts) > 9 {
			segParts = segParts[:9]
		}
	}

	mentionAudByID := map[string]srvor.FilePart{}
	for _, audRef := range segRes.Audios {
		if audRef.ID != "" && audRef.FilePart != nil && len(audRef.FilePart.Data) > 0 {
			mentionAudByID[audRef.ID] = *audRef.FilePart
		}
	}
	segAudParts := make([]srvor.FilePart, 0, len(effAudIDs))
	for _, aid := range effAudIDs {
		if fp, okM := mentionAudByID[aid]; okM {
			segAudParts = append(segAudParts, fp)
		} else if fp, _, aErr := loadAssetFilePart(ctx, d, wsID, aid); aErr == nil && len(fp.Data) > 0 {
			segAudParts = append(segAudParts, fp)
		}
		if len(segAudParts) >= 3 {
			break
		}
	}

	return invokeDirectorH3Segment(
		ctx, d, wsID, userID, taskID, wfID, turboMode, steps, shortEdge, fps,
		cp, seg, segNum, segTotal, segID, cursorSec, endSec, mergedPrompt, rawSegPrompt, commonClean,
		segParts, segAudParts, effImgIDs, effVidIDs, effAudIDs, directorMeta,
		nextNeedsLastFrame, nextNeedsTailClip, usedPrevLastFrame, prevTailClip,
	)
}

func isDirectorPortraitCloseUp(prompt string) bool {
	if shouldApplyDirectorFaceRefine(prompt) {
		return true
	}
	subj := classifyGridShotSubjectByText("", "", prompt)
	if subj == gridSubjectArchOrObject || subj == gridSubjectScenery || subj == gridSubjectBackOrSide {
		return false
	}
	low := strings.ToLower(prompt)
	return containsAnyFold(low,
		"人像", "人物", "肖像", "近景", "中近景", "特写", "半身", "主播", "女主", "男主", "模特",
		"portrait", "close-up", "medium close", "headshot", "upper body", "person", "woman", "man", "girl", "boy", "model",
	)
}

func isDirectorLockedArchOrStill(prompt string) bool {
	if classifyGridShotSubjectByText("", "", prompt) == gridSubjectArchOrObject {
		return true
	}
	low := strings.ToLower(prompt)
	return containsAnyFold(low,
		"固定机位", "锁定机位", "静态机位", "三脚架", "建筑", "静物", "推拉", "推镜", "拉镜",
		"locked camera", "static camera", "tripod", "architecture", "building", "still life", "dolly in", "dolly out", "lockstab",
	)
}

func resolveDirectorLoRAWithFallback(d *common.Deps, loraID string, defaultScale float64) *srvor.LoRAConfig {
	if cfg, _, err := resolveLoRAConfig(d, loraID, "video", nil); err == nil && cfg != nil {
		return cfg
	}
	for _, id := range srvor.TestedH3PEFTLoRAs {
		if strings.EqualFold(id, loraID) {
			return srvor.ResolveH3LoRAConfig(id, defaultScale)
		}
	}
	return nil
}

func selectDirectorAutoLoRA(d *common.Deps, faceRefine bool, rawSegPrompt, commonClean string) *srvor.LoRAConfig {
	segText := strings.TrimSpace(rawSegPrompt)
	// 优先基于当前分镜正文判断镜头主体类别，避免被前段既定态人物词误导静物/建筑空镜
	if segText != "" {
		subj := classifyGridShotSubjectByText("", "", segText)
		if subj == gridSubjectScenery || subj == gridSubjectBackOrSide {
			if isDirectorLockedArchOrStill(segText) {
				return resolveDirectorLoRAWithFallback(d, "h3-locked-stab", 0.85)
			}
			return nil
		}
		if subj == gridSubjectArchOrObject || (isDirectorLockedArchOrStill(segText) && !isDirectorPortraitCloseUp(segText)) {
			return resolveDirectorLoRAWithFallback(d, "h3-locked-stab", 0.85)
		}
		if isDirectorPortraitCloseUp(segText) {
			if cfg := resolveDirectorLoRAWithFallback(d, "h3-realism-people", 0.9); cfg != nil {
				return cfg
			}
			if faceRefine {
				return resolveDirectorLoRAWithFallback(d, "h3-realism-slider", 1.0)
			}
			return nil
		}
	}
	combined := strings.TrimSpace(commonClean + " " + segText)
	if isDirectorPortraitCloseUp(combined) {
		if cfg := resolveDirectorLoRAWithFallback(d, "h3-realism-people", 0.9); cfg != nil {
			return cfg
		}
		if faceRefine {
			return resolveDirectorLoRAWithFallback(d, "h3-realism-slider", 1.0)
		}
		return nil
	}
	if isDirectorLockedArchOrStill(combined) {
		return resolveDirectorLoRAWithFallback(d, "h3-locked-stab", 0.85)
	}
	return nil
}

func invokeDirectorH3Segment(
	ctx context.Context, d *common.Deps, wsID, userID, taskID, wfID, turboMode string,
	steps, shortEdge, fps int, cp directorCommonParams, seg directorSegmentInput,
	segNum, segTotal int, segID string, cursorSec, endSec float64, mergedPrompt, rawSegPrompt, commonClean string,
	segParts, segAudParts []srvor.FilePart, effImgIDs, effVidIDs, effAudIDs []string, directorMeta map[string]any,
	nextNeedsLastFrame, nextNeedsTailClip, usedPrevLastFrame bool, prevTailClip *srvor.FilePart,
) (*savedAsset, directorCompletedSegment, *srvor.FilePart, *srvor.FilePart, error) {
	h3Task := allowedDirectorModes[seg.Mode]
	if (h3Task == "fl2va" && len(segParts) == 0) || (h3Task == "ref2va" && len(segParts) == 0 && len(segAudParts) == 0) {
		h3Task = "t2va"
	}
	var segVideos []srvor.FilePart
	usedTailClipInertia := segmentUsesTailClipInertia(cp, seg, usedPrevLastFrame, prevTailClip, segParts)
	if usedTailClipInertia {
		h3Task = "ref2va"
		segVideos = []srvor.FilePart{*prevTailClip}
		if !strings.Contains(strings.ToLower(mergedPrompt), "<video 1>") {
			mergedPrompt = "Continue seamlessly from the ending motion direction, speed, and camera momentum of <Video 1> starting at <Picture 1>, without rewinding or replaying prior actions. " + mergedPrompt
		}
	}
	segTurbo := turboMode
	segSteps := steps
	if cp.NumInferenceSteps != nil && *cp.NumInferenceSteps >= 12 {
		segTurbo = ""
		segSteps = *cp.NumInferenceSteps
	}
	if h3Task == "fl2va" && segTurbo == "ref2v_turbo8" {
		segTurbo = "fl2v_turbo8"
		segSteps = 9
	} else if h3Task == "ref2va" && segTurbo == "fl2v_turbo8" {
		segTurbo = "ref2v_turbo8"
		segSteps = 9
	}
	if h3Task == "t2va" {
		segTurbo = ""
		if segSteps <= 9 {
			segSteps = 25
		}
	}

	soundMode := strings.ToLower(strings.TrimSpace(cp.SoundMode))
	genSound := soundMode != "mute"
	explicitDialogue := hasExplicitDialogueCue(mergedPrompt)
	if explicitDialogue && segTurbo == "fl2v_turbo4" {
		segTurbo = "fl2v_turbo8"
		segSteps = 9
	}

	var loraCfg *srvor.LoRAConfig
	if seg.LoRAID != "" && segTurbo == "" {
		loraCfg, _, _ = resolveLoRAConfig(d, seg.LoRAID, "video", nil)
	} else if segTurbo == "" {
		loraCfg = selectDirectorAutoLoRA(d, cp.FaceRefine, rawSegPrompt, commonClean)
	}

	negParts := make([]string, 0, 4)
	if strings.TrimSpace(cp.NegativePrompt) != "" {
		negParts = append(negParts, strings.TrimSpace(cp.NegativePrompt))
	}
	if strings.TrimSpace(seg.NegativePrompt) != "" {
		negParts = append(negParts, strings.TrimSpace(seg.NegativePrompt))
	}
	h3Prompt := mergedPrompt
	if genSound && (soundMode == "ambient" || !explicitDialogue) {
		lowP := strings.ToLower(h3Prompt)
		if !strings.Contains(lowP, "integrated_multimodal_description:") && !strings.Contains(lowP, "non_diegetic_music:") {
			h3Prompt = fmt.Sprintf(
				"integrated_multimodal_description: [Shot 1] %s\n\noverall_soundscape: Natural subtle diegetic environmental foley matching the visuals only, strictly no speech, no dialogue, no talking, no singing, no human vocals.\n\nnon_diegetic_music: N/A",
				h3Prompt,
			)
		}
		negParts = append(negParts, "gibberish speech, garbled voice, unintelligible talking, random singing, vocals, distorted audio, sudden abrupt music")
	}
	if guardEN := common.BuildDefaultPerformanceNegativeGuard(ctx, d, "en"); guardEN != "" {
		negParts = append(negParts, guardEN)
	}
	negParts = append(negParts, "sparkling white dots, glittering specks on skin, metallic sweat beads, flickering specular dots, high-frequency pixel shimmer")
	negPrompt := strings.Join(negParts, ", ")

	var flowShift, audioFlowShift float64
	if cp.FlowShift != nil {
		flowShift = *cp.FlowShift
	} else if segTurbo == "" {
		flowShift = 12.0
	}
	if cp.AudioFlowShift != nil {
		audioFlowShift = *cp.AudioFlowShift
	} else if segTurbo == "" {
		audioFlowShift = 3.0
	}
	antiLiquify := strings.ToLower(strings.TrimSpace(cp.AntiLiquify))
	if antiLiquify == "" {
		if segTurbo == "" {
			antiLiquify = "max"
		} else if h3Task != "t2va" {
			antiLiquify = "balanced"
		}
	}
	samplerMode := strings.TrimSpace(cp.SamplerMode)
	if samplerMode == "" {
		samplerMode = "res_multistep"
	}

	fitMode := strings.TrimSpace(cp.ReferenceFitMode)
	if fitMode == "" && cp.AntiCrop {
		fitMode = videoRefFitOutpaint
	}
	var adaptRecords []videoRefAdaptRecord
	if len(segParts) > 0 && h3Task != "t2va" {
		var skip map[int]bool
		if usedPrevLastFrame {
			skip = map[int]bool{0: true}
		}
		segParts, adaptRecords = adaptVideoReferenceImages(
			ctx, d, h3Task, fitMode, cp.AspectRatio, 0, 0, shortEdge, segParts, skip, nil,
		)
	}

	h3Ctx := attachH3QueueTimingHookWithStatus(ctx, d, wsID, taskID, queue.StatusSegmented, 10+((segNum-1)*75)/max(1, segTotal), segNum, segTotal,
		fmt.Sprintf("正在渲染第 %d/%d 段导演视频", segNum, segTotal))
	h3Res, err := d.SRVOR.GenerateH3VideoSync(h3Ctx, srvor.H3VideoRequest{
		Prompt:            h3Prompt,
		Task:              h3Task,
		Duration:          seg.DurationSec,
		FPS:               fps,
		AspectRatio:       cp.AspectRatio,
		ShortEdge:         shortEdge,
		NumInferenceSteps: segSteps,
		FlowShift:         flowShift,
		AudioFlowShift:    audioFlowShift,
		SamplerMode:       samplerMode,
		Seed:              seg.Seed,
		NegativePrompt:    negPrompt,
		GenerateSound:     &genSound,
		AntiLiquify:       antiLiquify,
		InputImages:       segParts,
		InputVideos:       segVideos,
		InputAudios:       segAudParts,
		TurboMode:         segTurbo,
		LoRA:              loraCfg,
	})
	if err != nil {
		upsertTaskSegmentWithMeta(ctx, d, segID, taskID, segNum, queue.StatusFailed, cursorSec, endSec, mergedPrompt, "", err.Error(), nil)
		return nil, directorCompletedSegment{}, nil, nil, fmt.Errorf("第 %d 段视频生成失败: %w", segNum, err)
	}

	shortID := taskID
	if len(shortID) > 6 {
		shortID = shortID[len(shortID)-6:]
	}
	segAsset, err := saveAndRegisterAsset(ctx, d, wsID, userID, "video", "director_seg",
		fmt.Sprintf("dir_%s_seg%02d.mp4", shortID, segNum), "video/mp4", taskID, "segment", h3Res.MP4Bytes, nil)
	if err != nil {
		return nil, directorCompletedSegment{}, nil, nil, err
	}
	permURL := fmt.Sprintf("/api/v1/assets/%s/download?inline=1", segAsset.ID)
	segMeta := map[string]any{
		"url": permURL, "download_url": fmt.Sprintf("/api/v1/assets/%s/download", segAsset.ID),
		"mode": seg.Mode, "h3_task": h3Task, "reused": false, "used_prev_last_frame": usedPrevLastFrame,
		"used_tail_clip_inertia": usedTailClipInertia,
		"raw_segment_prompt":     rawSegPrompt,
		"effective_images":       effImgIDs, "effective_videos": effVidIDs, "effective_audios": effAudIDs,
		"director_meta": directorMeta,
	}
	if len(adaptRecords) > 0 {
		segMeta["adapted_refs"] = adaptRecords
	}
	upsertTaskSegmentWithMeta(ctx, d, segID, taskID, segNum, queue.StatusCompleted, cursorSec, endSec, mergedPrompt, segAsset.ID, "", segMeta)
	usedCopy := usedPrevLastFrame
	recordMemDirectorSegment(wsID, taskID, reusableDirectorSegment{
		SegIndex: segNum, AssetID: segAsset.ID, AbsPath: segAsset.AbsPath, URL: permURL, Filename: segAsset.Filename, Prompt: rawSegPrompt, Mode: seg.Mode, UsedPrevLastFrame: &usedCopy,
	})
	doneItem := directorCompletedSegment{
		SegIndex: segNum, Index: segNum, AssetID: segAsset.ID, URL: permURL,
		DownloadURL: fmt.Sprintf("/api/v1/assets/%s/download", segAsset.ID),
		Filename:    segAsset.Filename, StartSec: cursorSec, EndSec: endSec, DurationSec: seg.DurationSec,
		Mode: seg.Mode, EffectiveImages: effImgIDs, EffectiveVideos: effVidIDs, EffectiveAudios: effAudIDs, Meta: segMeta,
	}

	var nextLastFrame *srvor.FilePart
	if nextNeedsLastFrame && d.SRVOR != nil {
		if lf, lfErr := d.SRVOR.ExtractLastFrame(ctx, srvor.FilePart{Filename: segAsset.Filename, Data: h3Res.MP4Bytes}); lfErr == nil && lf.IsBinary && len(lf.BinaryData) > 0 {
			cpPart := srvor.FilePart{Filename: fmt.Sprintf("lastframe_%02d.png", segNum), Data: lf.BinaryData}
			nextLastFrame = &cpPart
		}
	}
	var nextTailClip *srvor.FilePart
	if nextNeedsTailClip {
		nextTailClip = extractDirectorTailClipPart(ctx, d, wsID, taskID, segNum, segAsset.AbsPath)
	}
	return segAsset, doneItem, nextLastFrame, nextTailClip, nil
}

func upsertTaskSegment(ctx context.Context, d *common.Deps, segID, taskID string, segIdx int, status string, startSec, endSec float64, prompt, outAssetID, errMsg string) {
	var meta map[string]any
	if outAssetID != "" {
		meta = map[string]any{
			"url":          fmt.Sprintf("/api/v1/assets/%s/download?inline=1", outAssetID),
			"download_url": fmt.Sprintf("/api/v1/assets/%s/download", outAssetID),
		}
	}
	upsertTaskSegmentWithMeta(ctx, d, segID, taskID, segIdx, status, startSec, endSec, prompt, outAssetID, errMsg, meta)
}

func upsertTaskSegmentWithMeta(ctx context.Context, d *common.Deps, segID, taskID string, segIdx int, status string, startSec, endSec float64, prompt, outAssetID, errMsg string, meta map[string]any) {
	if !hasDB(d) {
		return
	}
	metaJSON := "{}"
	if len(meta) > 0 {
		if b, err := json.Marshal(meta); err == nil {
			metaJSON = string(b)
		}
	}
	_, _ = d.DB.Pool.Exec(ctx, `
		INSERT INTO task_segments(id, task_id, seg_index, status, start_sec, end_sec, prompt, output_asset_id, error_message, meta)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10::jsonb)
		ON CONFLICT (task_id, seg_index) DO UPDATE
		SET status=EXCLUDED.status, output_asset_id=COALESCE(EXCLUDED.output_asset_id, task_segments.output_asset_id),
		    prompt=CASE WHEN EXCLUDED.prompt <> '' THEN EXCLUDED.prompt ELSE task_segments.prompt END,
		    end_sec=CASE WHEN EXCLUDED.end_sec > 0 THEN EXCLUDED.end_sec ELSE task_segments.end_sec END,
		    error_message=EXCLUDED.error_message,
		    meta=CASE WHEN EXCLUDED.meta='{}'::jsonb THEN task_segments.meta ELSE EXCLUDED.meta END,
		    updated_at=NOW()
	`, segID, taskID, segIdx, status, startSec, endSec, prompt, nullableStr(outAssetID), errMsg, metaJSON)
}

func saveDirectorPackRecord(ctx context.Context, d *common.Deps, wsID, userID, wfID string, req directorSubmitReq, active []directorSegmentInput) string {
	packID := "dpk_" + uuid.NewString()[:12]
	if !hasDB(d) {
		return packID
	}
	cpJSON, _ := json.Marshal(req.CommonParams)
	segJSON, _ := json.Marshal(active)
	refsJSON, _ := json.Marshal(append(append([]string{}, req.CommonParams.ImageAssetIDs...), req.CommonParams.VideoAssetIDs...))
	_, _ = d.DB.Pool.Exec(ctx, `
		INSERT INTO director_packs(id, workspace_id, user_id, name, description, workflow_id, common_params, segments, asset_refs)
		VALUES($1,$2,$3,$4,$5,$6,$7::jsonb,$8::jsonb,$9::jsonb)
	`, packID, wsID, userID, strings.TrimSpace(req.PackName), req.PackDesc, wfID, string(cpJSON), string(segJSON), string(refsJSON))
	return packID
}
