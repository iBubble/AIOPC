package handlers_visual

import (
	"context"
	"encoding/json"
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
	"github.com/go-chi/chi/v5"
)

func resolveFFmpegBinary() string {
	if p, err := exec.LookPath("ffmpeg"); err == nil && p != "" {
		return p
	}
	for _, cand := range []string{"/usr/bin/ffmpeg", "/usr/local/bin/ffmpeg", "/opt/homebrew/bin/ffmpeg"} {
		if st, err := os.Stat(cand); err == nil && !st.IsDir() {
			return cand
		}
	}
	return ""
}

// stripAudioTrackLossless 使用 ffmpeg 无损流拷贝（-c:v copy -an）剥离 MiniMax-H3 自带 32kHz 噪声轨，确保 360° 短片静音。
func stripAudioTrackLossless(ctx context.Context, mp4Bytes []byte) ([]byte, bool) {
	if len(mp4Bytes) < 64 {
		return mp4Bytes, false
	}
	ffBin := resolveFFmpegBinary()
	if ffBin == "" {
		return mp4Bytes, false
	}
	tmpDir, err := os.MkdirTemp("", "opc_strip_audio_*")
	if err != nil {
		return mp4Bytes, false
	}
	defer os.RemoveAll(tmpDir)

	inPath := filepath.Join(tmpDir, "in.mp4")
	outPath := filepath.Join(tmpDir, "out_muted.mp4")
	if err := os.WriteFile(inPath, mp4Bytes, 0o600); err != nil {
		return mp4Bytes, false
	}
	ffCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ffCtx, ffBin,
		"-hide_banner", "-loglevel", "error", "-y",
		"-i", inPath, "-c:v", "copy", "-an", "-movflags", "+faststart", outPath,
	)
	if err := cmd.Run(); err != nil {
		return mp4Bytes, false
	}
	cleaned, err := os.ReadFile(outPath)
	if err != nil || len(cleaned) == 0 {
		return mp4Bytes, false
	}
	return cleaned, true
}

func resolveOrbitLightingAndDir(lighting, direction string) (string, string) {
	lightPrompt := "constant soft commercial studio white lighting on pure seamless white background"
	switch strings.ToLower(strings.TrimSpace(lighting)) {
	case "warm_luxury", "warm", "luxury", "warm_gray", "暖光奢华":
		lightPrompt = "warm golden commercial studio rim lighting with crisp specular reflections on clean ivory-white cyclorama"
	case "cool_tech", "cool", "tech", "obsidian_luxury", "科技冷光":
		lightPrompt = "crisp cool-blue high-tech studio key and rim lighting with metallic edge highlights on clean bright studio cyclorama"
	case "natural_daylight", "natural", "daylight", "soft_daylight", "自然柔光":
		lightPrompt = "soft natural window daylight studio illumination with gentle realistic contact shadows on clean light backdrop"
	}
	dirPrompt := "clockwise"
	switch strings.ToLower(strings.TrimSpace(direction)) {
	case "counterclockwise", "ccw", "left", "逆时针":
		dirPrompt = "counterclockwise"
	}
	return lightPrompt, dirPrompt
}

func generateProduct360BackView(
	ctx context.Context, d *common.Deps, wsID, userID, taskID, productName string,
	squarePNG []byte, outputSize int, lighting, customPrompt string, seed *int64,
) (*savedAsset, []byte, error) {
	lightPrompt, _ := resolveOrbitLightingAndDir(lighting, "")
	frontPart := srvor.FilePart{Filename: "front_square.png", Data: squarePNG}
	multiAnglesLoRA := &srvor.LoRAConfig{Name: "qwen2511-multi-angles", LocalPath: srvor.LoRAMultiAnglesPath, Scale: 0.9}
	if cfg, _, err := resolveLoRAConfig(d, "qwen2511-multi-angles", "i2i", nil); err == nil && cfg != nil {
		multiAnglesLoRA = cfg
	}
	backPrompt := fmt.Sprintf("Rotate camera 180 degrees to show rear three-quarter angle view of the product %s, %s, keeping exact shape, color, material and proportions", productName, lightPrompt)
	if strings.TrimSpace(customPrompt) != "" {
		backPrompt = backPrompt + ". Additional user instruction: " + strings.TrimSpace(customPrompt)
	}
	editResp, err := d.SRVOR.EditQwenImage(ctx, srvor.QwenEditRequest{
		Prompt: backPrompt,
		Images: []srvor.FilePart{frontPart},
		Size:   fmt.Sprintf("%dx%d", outputSize, outputSize),
		N:      1,
		Seed:   seed,
		LoRA:   multiAnglesLoRA,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("180° 背面预测图生成失败: %w", err)
	}
	backBytes, bErr := extractFirstImageBytes(ctx, editResp)
	if bErr != nil || len(backBytes) == 0 {
		return nil, nil, fmt.Errorf("180° 背面预测图读取失败: %v", bErr)
	}
	if paddedBack, pErr := padImageToWhiteSquareWithDeps(ctx, d, backBytes, outputSize); pErr == nil {
		backBytes = paddedBack
	}
	suffix := taskID
	if len(suffix) > 6 {
		suffix = suffix[len(suffix)-6:]
	}
	backAsset, sErr := saveAndRegisterAsset(ctx, d, wsID, userID, "image", "orbit_360_ref",
		fmt.Sprintf("orbit_back_%s.png", suffix), "image/png", taskID, "back_view", backBytes, map[string]any{
			"task_id": taskID, "role": "back_view_180", "output_size": outputSize,
		})
	if sErr != nil {
		return nil, nil, sErr
	}
	return backAsset, backBytes, nil
}

func prepareProduct360BackPreview(
	ctx context.Context, d *common.Deps, wsID, userID, taskID, productName string,
	squarePNG []byte, outputSize int, lighting, customPrompt string, seed *int64, frameSpec product360FrameSpec,
) (*savedAsset, error) {
	updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, 20, 1, 3, "正在生成 180° 背面预测图供人工确认", "", "", nil)
	backAsset, _, err := generateProduct360BackView(ctx, d, wsID, userID, taskID, productName, squarePNG, outputSize, lighting, customPrompt, seed)
	if err != nil {
		return nil, err
	}
	rec := map[string]any{
		"task_id": taskID, "workspace_id": wsID, "product_name": productName,
		"output_size": outputSize, "duration_sec": frameSpec.DurationSec,
		"fps": frameSpec.ModelFPS, "target_frames": frameSpec.TargetFrames,
		"strict_24fps_frames": frameSpec.Strict24FPSFrame, "frame_validation_notice": frameSpec.Notice,
		"status": queue.StatusPendingReview, "back_view_status": "pending_confirm",
		"back_view_asset_id": backAsset.ID, "back_view_preview": backAsset,
		"created_at": time.Now(),
	}
	upsertMemOrbitTask(rec)
	updateProduct360TaskSnapshot(ctx, d, wsID, taskID, backAsset.ID, "pending_confirm", nil)
	updateTaskProgress(ctx, d, wsID, taskID, queue.StatusPendingReview, 45, 1, 3,
		"180° 背面预测图已生成，请人工确认无误后继续生成环绕短片（或重生成背面图）", "", "", rec)
	return backAsset, nil
}

func executeProduct360(
	ctx context.Context, d *common.Deps, wsID, userID, taskID, productName string,
	squarePNG []byte, steps, durationSec, outputSize int, lighting, direction string, seed *int64,
) (*savedAsset, *savedAsset, error) {
	spec, err := resolveProduct360FrameSpec(durationSec, 0)
	if err != nil {
		spec = product360FrameSpec{DurationSec: durationSec, TargetFrames: durationSec * 24, Strict24FPSFrame: durationSec * 24, ModelFPS: 24}
	}
	return executeProduct360WithConfirm(ctx, d, wsID, userID, taskID, productName, squarePNG, "", steps, durationSec, outputSize, lighting, direction, seed, spec)
}

func executeProduct360WithConfirm(
	ctx context.Context, d *common.Deps, wsID, userID, taskID, productName string,
	squarePNG []byte, existingBackAssetID string, steps, durationSec, outputSize int, lighting, direction string, seed *int64, frameSpec product360FrameSpec,
) (*savedAsset, *savedAsset, error) {
	var backAsset *savedAsset
	var backBytes []byte
	backStatus := "auto_generated"

	if existingBackAssetID != "" {
		if part, _, lErr := loadAssetFilePart(ctx, d, wsID, existingBackAssetID); lErr == nil && len(part.Data) > 0 {
			if padded, pErr := padImageToWhiteSquareWithDeps(ctx, d, part.Data, outputSize); pErr == nil {
				backBytes = padded
			} else {
				backBytes = part.Data
			}
			backAsset = &savedAsset{
				ID:        existingBackAssetID,
				AssetType: "image",
				SignedURL: fmt.Sprintf("/api/v1/assets/%s/download?inline=1", existingBackAssetID),
			}
			backStatus = "confirmed"
		}
	}
	if len(backBytes) == 0 {
		updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, 20, 1, 3, "正在用 Qwen-Image-Edit + multi-angles 生成反面/侧面参考视角", "", "", nil)
		if ba, bb, bErr := generateProduct360BackView(ctx, d, wsID, userID, taskID, productName, squarePNG, outputSize, lighting, "", seed); bErr == nil {
			backAsset = ba
			backBytes = bb
		}
	}
	return runProduct360VideoWithBack(ctx, d, wsID, userID, taskID, productName, squarePNG, backAsset, backBytes, backStatus, steps, durationSec, outputSize, lighting, direction, seed, frameSpec)
}

func runProduct360VideoWithBack(
	ctx context.Context, d *common.Deps, wsID, userID, taskID, productName string,
	squarePNG []byte, backAsset *savedAsset, backBytes []byte, backStatus string,
	steps, durationSec, outputSize int, lighting, direction string, seed *int64, frameSpec product360FrameSpec,
) (*savedAsset, *savedAsset, error) {
	lightPrompt, dirPrompt := resolveOrbitLightingAndDir(lighting, direction)
	frontPart := srvor.FilePart{Filename: "front_square.png", Data: squarePNG}
	inputImages := []srvor.FilePart{frontPart, frontPart}

	updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, 50, 2, 3,
		fmt.Sprintf("正在调用 MiniMax-H3 (%d步, %d×%d, 24fps/%d帧) 生成无声 360° 环绕短片", steps, outputSize, outputSize, frameSpec.TargetFrames), "", "", nil)
	mute := false
	h3Req := srvor.H3VideoRequest{
		Prompt:            fmt.Sprintf("bullet-time smooth seamless 360-degree %s studio turntable orbit rotation around the centered product %s, %s, zero distortion, exact logo and structure fidelity, loopable end matching start frame", dirPrompt, productName, lightPrompt),
		Task:              "fl2va",
		Duration:          durationSec,
		FPS:               24,
		Width:             outputSize,
		Height:            outputSize,
		NumInferenceSteps: steps,
		Seed:              seed,
		GenerateSound:     &mute,
		InputImages:       inputImages,
	}
	if steps == 4 {
		h3Req.TurboMode = "fl2v_turbo4"
	} else if steps == 8 && len(backBytes) > 0 {
		h3Req.Task = "ref2va"
		h3Req.TurboMode = "ref2v_turbo8"
		h3Req.InputImages = []srvor.FilePart{frontPart, {Filename: "back_square.png", Data: backBytes}}
	} else {
		h3Req.SamplerMode = "res_multistep"
		bulletLoRA := &srvor.LoRAConfig{Name: "h3-bullet-time", LocalPath: srvor.LoRABulletTimePath, Scale: 0.9}
		if cfg, _, lErr := resolveLoRAConfig(d, "h3-bullet-time", "video", nil); lErr == nil && cfg != nil {
			bulletLoRA = cfg
		}
		h3Req.LoRA = bulletLoRA
	}

	h3Res, err := d.SRVOR.GenerateH3VideoSync(ctx, h3Req)
	if err != nil {
		return nil, backAsset, fmt.Errorf("360° 环绕视频生成失败: %w", err)
	}
	mutedMP4, audioStripped := stripAudioTrackLossless(ctx, h3Res.MP4Bytes)
	suffix := taskID
	if len(suffix) > 6 {
		suffix = suffix[len(suffix)-6:]
	}
	videoAsset, err := saveAndRegisterAsset(ctx, d, wsID, userID, "video", "orbit_360",
		fmt.Sprintf("orbit360_%d_%s.mp4", outputSize, suffix), "video/mp4", taskID, "orbit_360", mutedMP4, map[string]any{
			"task_id": taskID, "steps": steps, "output_size": outputSize, "duration_sec": durationSec,
			"fps": 24, "target_frames": frameSpec.TargetFrames, "strict_24fps_frames": frameSpec.Strict24FPSFrame,
			"mute": true, "audio_stripped": audioStripped,
		})
	if err != nil {
		return nil, backAsset, err
	}
	outURL := fmt.Sprintf("/api/v1/assets/%s/download?inline=1", videoAsset.ID)
	rec := map[string]any{
		"id": taskID, "task_id": taskID, "workspace_id": wsID, "product_name": productName,
		"steps": steps, "output_size": outputSize, "duration_sec": durationSec,
		"fps": 24, "target_frames": frameSpec.TargetFrames, "strict_24fps_frames": frameSpec.Strict24FPSFrame,
		"frame_validation_notice": frameSpec.Notice,
		"status":                  queue.StatusCompleted, "output_url": outURL, "audio_stripped": audioStripped,
		"video": videoAsset, "back_view_preview": backAsset, "back_view_status": backStatus,
		"created_at": time.Now(),
	}
	if backAsset != nil {
		rec["back_view_asset_id"] = backAsset.ID
	}
	upsertMemOrbitTask(rec)
	updateTaskProgress(ctx, d, wsID, taskID, queue.StatusCompleted, 100, 3, 3, "360°商品展示短片生成完成", "", videoAsset.ID, rec)
	return videoAsset, backAsset, nil
}

func upsertMemOrbitTask(rec map[string]any) {
	tid, _ := rec["task_id"].(string)
	if tid == "" {
		tid, _ = rec["id"].(string)
	}
	memOrbitTasks.Lock()
	defer memOrbitTasks.Unlock()
	for i, existing := range memOrbitTasks.items {
		eid, _ := existing["task_id"].(string)
		if eid == "" {
			eid, _ = existing["id"].(string)
		}
		if eid == tid && tid != "" {
			merged := map[string]any{}
			for k, v := range existing {
				merged[k] = v
			}
			for k, v := range rec {
				merged[k] = v
			}
			merged["id"] = tid
			merged["task_id"] = tid
			memOrbitTasks.items[i] = merged
			return
		}
	}
	rec["id"] = tid
	rec["task_id"] = tid
	memOrbitTasks.items = append([]map[string]any{rec}, memOrbitTasks.items...)
}

type product360TaskInfo struct {
	TaskID         string
	WorkspaceID    string
	UserID         string
	AssetID        string
	BackAssetID    string
	BackViewStatus string
	ProductName    string
	Steps          int
	DurationSec    int
	OutputSize     int
	Lighting       string
	Direction      string
	Seed           *int64
	Status         string
	Params         map[string]any
}

func loadProduct360TaskInfo(ctx context.Context, d *common.Deps, wsID, taskID string) (*product360TaskInfo, error) {
	var params, res map[string]any
	var status, userID string
	if !hasDB(d) {
		memOrbitTasks.RLock()
		var found map[string]any
		for _, it := range memOrbitTasks.items {
			if (it["task_id"] == taskID || it["id"] == taskID) && it["workspace_id"] == wsID {
				found = it
				break
			}
		}
		memOrbitTasks.RUnlock()
		if found == nil {
			return nil, fmt.Errorf("未找到 360° 展示任务")
		}
		params, _ = found["params_snapshot"].(map[string]any)
		if params == nil {
			params = found
		}
		res = found
		status, _ = found["status"].(string)
	} else {
		var pRaw, rRaw []byte
		err := d.DB.Pool.QueryRow(ctx, `
			SELECT user_id, status, params_snapshot, result_payload
			FROM generation_tasks WHERE id=$1 AND workspace_id=$2 AND module='orbit_360'
		`, taskID, wsID).Scan(&userID, &status, &pRaw, &rRaw)
		if err != nil {
			return nil, fmt.Errorf("未找到 360° 展示任务")
		}
		_ = json.Unmarshal(pRaw, &params)
		_ = json.Unmarshal(rRaw, &res)
	}
	return buildProduct360TaskInfo(taskID, wsID, userID, status, params, res), nil
}

func buildProduct360TaskInfo(taskID, wsID, userID, status string, params, res map[string]any) *product360TaskInfo {
	if params == nil {
		params = map[string]any{}
	}
	if res == nil {
		res = map[string]any{}
	}
	info := &product360TaskInfo{
		TaskID:         taskID,
		WorkspaceID:    wsID,
		UserID:         userID,
		AssetID:        firstNonEmptyStr(params, "asset_id"),
		BackAssetID:    firstNonEmptyStr(res, "back_view_asset_id"),
		BackViewStatus: firstNonEmptyStr(res, "back_view_status"),
		ProductName:    firstNonEmptyStr(params, "product_name"),
		Steps:          toInt(params["steps"]),
		DurationSec:    toInt(params["duration_sec"]),
		OutputSize:     toInt(params["output_size"]),
		Lighting:       firstNonEmptyStr(params, "lighting"),
		Direction:      firstNonEmptyStr(params, "direction"),
		Status:         status,
		Params:         params,
	}
	if info.BackAssetID == "" {
		info.BackAssetID = firstNonEmptyStr(params, "back_asset_id")
	}
	if info.Steps == 0 {
		info.Steps = 8
	}
	if info.DurationSec == 0 {
		info.DurationSec = 5
	}
	if info.OutputSize == 0 {
		info.OutputSize = 512
	}
	if rawSeed, ok := params["seed"]; ok && rawSeed != nil {
		if sv, okF := rawSeed.(float64); okF {
			s := int64(sv)
			info.Seed = &s
		} else if sv, okI := rawSeed.(int64); okI {
			info.Seed = &sv
		}
	}
	return info
}

func updateProduct360TaskSnapshot(ctx context.Context, d *common.Deps, wsID, taskID, backAssetID, backStatus string, extra map[string]any) {
	if !hasDB(d) {
		patch := map[string]any{"task_id": taskID, "workspace_id": wsID, "back_view_status": backStatus}
		if backAssetID != "" {
			patch["back_view_asset_id"] = backAssetID
		}
		for k, v := range extra {
			patch[k] = v
		}
		upsertMemOrbitTask(patch)
		return
	}
	patchMap := map[string]any{"back_view_status": backStatus}
	if backAssetID != "" {
		patchMap["back_asset_id"] = backAssetID
	}
	for k, v := range extra {
		patchMap[k] = v
	}
	b, _ := json.Marshal(patchMap)
	_, _ = d.DB.Pool.Exec(ctx, `
		UPDATE generation_tasks
		SET params_snapshot = COALESCE(params_snapshot, '{}'::jsonb) || $3::jsonb, updated_at = NOW()
		WHERE id=$1 AND workspace_id=$2
	`, taskID, wsID, string(b))
}

func handleListProduct360Tasks(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		page, size := common.ParsePagination(r)
		if !hasDB(d) {
			memOrbitTasks.RLock()
			items := make([]map[string]any, 0)
			for _, it := range memOrbitTasks.items {
				if it["workspace_id"] == claims.WorkspaceID {
					items = append(items, it)
				}
			}
			memOrbitTasks.RUnlock()
			common.OK(w, common.PageData{Items: items, Total: int64(len(items)), Page: page, PageSize: size})
			return
		}
		var total int64
		_ = d.DB.Pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM generation_tasks WHERE workspace_id=$1 AND module='orbit_360'`, claims.WorkspaceID).Scan(&total)
		rows, err := d.DB.Pool.Query(r.Context(), `
			SELECT id, title, sub_mode, status, progress, stage, error_message, output_asset_id, params_snapshot, result_payload, created_at, updated_at
			FROM generation_tasks
			WHERE workspace_id=$1 AND module='orbit_360'
			ORDER BY created_at DESC LIMIT $2 OFFSET $3
		`, claims.WorkspaceID, size, (page-1)*size)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		defer rows.Close()
		items := make([]map[string]any, 0)
		for rows.Next() {
			var id, title, subMode, status, stage, errMsg string
			var progress int
			var outAssetPtr *string
			var paramsRaw, resRaw []byte
			var createdAt, updatedAt time.Time
			if err := rows.Scan(&id, &title, &subMode, &status, &progress, &stage, &errMsg, &outAssetPtr, &paramsRaw, &resRaw, &createdAt, &updatedAt); err == nil {
				var params, res map[string]any
				_ = json.Unmarshal(paramsRaw, &params)
				_ = json.Unmarshal(resRaw, &res)
				outID := ""
				if outAssetPtr != nil {
					outID = *outAssetPtr
				}
				it := map[string]any{
					"id": id, "task_id": id, "module": "orbit_360", "title": title, "sub_mode": subMode,
					"status": status, "progress": progress, "stage": stage, "error_message": errMsg,
					"output_asset_id": outID, "params_snapshot": params, "result_payload": common.SanitizeResultPayload(res, outID),
					"created_at": createdAt, "updated_at": updatedAt,
				}
				if outID != "" {
					it["output_url"] = fmt.Sprintf("/api/v1/assets/%s/download?inline=1", outID)
				}
				items = append(items, it)
			}
		}
		common.OK(w, common.PageData{Items: items, Total: total, Page: page, PageSize: size})
	}
}

func handleProduct360BackRegenerate(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		taskID := strings.TrimSpace(chi.URLParam(r, "id"))
		info, err := loadProduct360TaskInfo(r.Context(), d, claims.WorkspaceID, taskID)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, err.Error())
			return
		}
		var req struct {
			Prompt   string `json:"prompt"`
			Lighting string `json:"lighting"`
			Seed     *int64 `json:"seed"`
			Sync     bool   `json:"sync"`
		}
		_ = common.DecodeJSON(r, &req)
		lighting := strings.TrimSpace(req.Lighting)
		if lighting == "" {
			lighting = info.Lighting
		}
		rawPart, _, err := loadAssetFilePart(r.Context(), d, claims.WorkspaceID, info.AssetID)
		if err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "加载原始商品正面图失败: "+err.Error())
			return
		}
		squarePNG, err := padImageToWhiteSquareWithDeps(r.Context(), d, rawPart.Data, info.OutputSize)
		if err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
			return
		}
		frameSpec, _ := resolveProduct360FrameSpec(info.DurationSec, 0)
		runFn := func(ctx context.Context) (*savedAsset, error) {
			return prepareProduct360BackPreview(ctx, d, claims.WorkspaceID, claims.UserID, taskID, info.ProductName, squarePNG, info.OutputSize, lighting, req.Prompt, req.Seed, frameSpec)
		}
		if req.Sync {
			backAsset, bErr := runFn(r.Context())
			if bErr != nil {
				common.Error(w, http.StatusBadGateway, common.CodeUpstream, bErr.Error())
				return
			}
			common.OK(w, map[string]any{
				"task_id": taskID, "status": queue.StatusPendingReview, "back_view_status": "pending_confirm",
				"back_view_preview": backAsset, "fps": frameSpec.ModelFPS, "target_frames": frameSpec.TargetFrames,
				"frame_validation_notice": frameSpec.Notice,
			})
			return
		}
		launchTaskRunner(d, claims.WorkspaceID, taskID, 15*time.Minute, func(ctx context.Context) error {
			_, bErr := runFn(ctx)
			return bErr
		})
		common.OK(w, map[string]any{
			"task_id": taskID, "status": queue.StatusRunning, "back_view_status": "regenerating",
			"fps": frameSpec.ModelFPS, "target_frames": frameSpec.TargetFrames, "frame_validation_notice": frameSpec.Notice,
		})
	}
}

func handleProduct360BackConfirm(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		taskID := strings.TrimSpace(chi.URLParam(r, "id"))
		info, err := loadProduct360TaskInfo(r.Context(), d, claims.WorkspaceID, taskID)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, err.Error())
			return
		}
		var req struct {
			Approved    *bool  `json:"approved"`
			BackAssetID string `json:"back_asset_id"`
			Sync        bool   `json:"sync"`
		}
		_ = common.DecodeJSON(r, &req)
		approved := true
		if req.Approved != nil {
			approved = *req.Approved
		}
		if !approved {
			updateProduct360TaskSnapshot(r.Context(), d, claims.WorkspaceID, taskID, info.BackAssetID, "rejected", nil)
			updateTaskProgress(r.Context(), d, claims.WorkspaceID, taskID, queue.StatusPendingReview, 45, 1, 3,
				"已驳回当前 180° 背面预测图，请重生成或上传自定义背面图", "", "", map[string]any{
					"back_view_status":   "rejected",
					"back_view_asset_id": info.BackAssetID,
				})
			common.OK(w, map[string]any{"task_id": taskID, "status": queue.StatusPendingReview, "back_view_status": "rejected", "back_view_asset_id": info.BackAssetID})
			return
		}
		backID := strings.TrimSpace(req.BackAssetID)
		if backID == "" {
			backID = info.BackAssetID
		}
		if backID == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少可确认的 180° 背面预测图资产 ID，请先生成或传入 back_asset_id")
			return
		}
		rawPart, _, err := loadAssetFilePart(r.Context(), d, claims.WorkspaceID, info.AssetID)
		if err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "加载原始商品正面图失败: "+err.Error())
			return
		}
		squarePNG, err := padImageToWhiteSquareWithDeps(r.Context(), d, rawPart.Data, info.OutputSize)
		if err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, err.Error())
			return
		}
		frameSpec, _ := resolveProduct360FrameSpec(info.DurationSec, 0)
		updateProduct360TaskSnapshot(r.Context(), d, claims.WorkspaceID, taskID, backID, "confirmed", nil)

		runFn := func(ctx context.Context) (*savedAsset, *savedAsset, error) {
			return executeProduct360WithConfirm(ctx, d, claims.WorkspaceID, claims.UserID, taskID, info.ProductName, squarePNG, backID, info.Steps, info.DurationSec, info.OutputSize, info.Lighting, info.Direction, info.Seed, frameSpec)
		}
		if req.Sync {
			videoAsset, backAsset, cErr := runFn(r.Context())
			if cErr != nil {
				updateTaskProgress(r.Context(), d, claims.WorkspaceID, taskID, queue.StatusFailed, 0, 2, 3, "360°生成失败", cErr.Error(), "", nil)
				common.Error(w, http.StatusBadGateway, common.CodeUpstream, cErr.Error())
				return
			}
			common.OK(w, map[string]any{
				"task_id": taskID, "status": queue.StatusCompleted, "back_view_status": "confirmed",
				"video": videoAsset, "back_view_preview": backAsset,
				"fps": frameSpec.ModelFPS, "target_frames": frameSpec.TargetFrames,
				"strict_24fps_frames": frameSpec.Strict24FPSFrame, "frame_validation_notice": frameSpec.Notice,
			})
			return
		}
		launchTaskRunner(d, claims.WorkspaceID, taskID, 35*time.Minute, func(ctx context.Context) error {
			_, _, cErr := runFn(ctx)
			return cErr
		})
		common.OK(w, map[string]any{
			"task_id": taskID, "status": queue.StatusRunning, "back_view_status": "confirmed",
			"back_view_asset_id": backID, "fps": frameSpec.ModelFPS,
			"target_frames": frameSpec.TargetFrames, "frame_validation_notice": frameSpec.Notice,
		})
	}
}
