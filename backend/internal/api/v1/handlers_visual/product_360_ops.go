package handlers_visual

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/srvor"
	"github.com/go-chi/chi/v5"
)

var product360TaskLocks struct {
	sync.Mutex
	locks map[string]*sync.Mutex
}

func getProduct360TaskLock(taskID string) *sync.Mutex {
	product360TaskLocks.Lock()
	defer product360TaskLocks.Unlock()
	if product360TaskLocks.locks == nil {
		product360TaskLocks.locks = map[string]*sync.Mutex{}
	}
	m := product360TaskLocks.locks[taskID]
	if m == nil {
		m = &sync.Mutex{}
		product360TaskLocks.locks[taskID] = m
	}
	return m
}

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
	prof := resolveOrbitLightingProfile(lighting)
	dirPrompt := "clockwise"
	switch strings.ToLower(strings.TrimSpace(direction)) {
	case "counterclockwise", "ccw", "left", "逆时针":
		dirPrompt = "counterclockwise"
	}
	return prof.Prompt, dirPrompt
}

const product360NegativePrompt = "reversing rotation, back-and-forth swing, pendulum oscillation, incomplete rotation, half turn, 2D planar image rotation, rotating flat picture frame, tilted canvas, Dutch angle, camera roll, barrel roll, upside-down product, tumbling, pitching, vertical flip, top-down bird-eye flip, rectangular photo border, white border frame, black letterbox bars, background color flicker, sudden scene cut, static freeze, distortion, morphing"

func buildProduct360VideoPrompt(productName, lighting, direction, segmentMode string) (string, string) {
	lightPrompt, dirPrompt := resolveOrbitLightingAndDir(lighting, direction)
	name := strings.TrimSpace(productName)
	if name == "" {
		name = "commercial product"
	}
	rotClause := "rotating smoothly and continuously left-to-right (clockwise when viewed from above) around its vertical Y-axis on an invisible horizontal motorized turntable"
	if dirPrompt == "counterclockwise" {
		rotClause = "rotating smoothly and continuously right-to-left (counterclockwise when viewed from above) around its vertical Y-axis on an invisible horizontal motorized turntable"
	}
	arcClause := "performing one full unidirectional 360-degree horizontal rotation in a single continuous direction without ever reversing or oscillating back and forth, progressively revealing all four sides (starting angle, side profile, opposite 180-degree view, opposite side profile) and returning seamlessly to the exact opening angle"
	switch segmentMode {
	case "first_half":
		arcClause = "completing a smooth steady unidirectional 180-degree horizontal half-revolution from the front view in the first frame to the rear view in the final frame without reversing"
	case "second_half":
		arcClause = "completing a smooth steady unidirectional 180-degree horizontal half-revolution from the rear view in the first frame back to the front view in the final frame without reversing"
	}
	prompt := fmt.Sprintf(
		"Commercial 360-degree turntable product showcase video. The centered product %s stays completely upright on a level horizontal studio surface, %s, %s. Fixed locked-off eye-level tripod camera, completely level horizon with zero camera roll, zero Dutch tilt, zero pitch change, and zero zoom. Constant steady angular speed from the first frame to the last frame with no pause at start or end. Set against a %s, keeping exact object proportions, consistent logos, crisp textures, and seamless uniform background throughout.",
		name, rotClause, arcClause, lightPrompt,
	)
	return prompt, product360NegativePrompt
}

func configureProduct360H3Request(base srvor.H3VideoRequest, steps int) srvor.H3VideoRequest {
	base.Task = "fl2va"
	base.FPS = 24
	base.NumInferenceSteps = steps
	base.LoRA = nil
	base.TurboMode = ""
	base.SamplerMode = ""
	switch steps {
	case 4:
		base.TurboMode = "fl2v_turbo4"
	case 8:
		base.NumInferenceSteps = 16
		base.SamplerMode = "res_multistep"
	default:
		base.SamplerMode = "res_multistep"
	}
	return base
}

func generateProduct360BackView(
	ctx context.Context, d *common.Deps, wsID, userID, taskID, productName string,
	squarePNG []byte, outputSize int, lighting, customPrompt string, seed *int64,
) (*savedAsset, []byte, error) {
	prof := resolveOrbitLightingProfile(lighting)
	frontPart := srvor.FilePart{Filename: "front_square.png", Data: squarePNG}
	multiAnglesLoRA := &srvor.LoRAConfig{Name: "qwen2511-multi-angles", LocalPath: srvor.LoRAMultiAnglesPath, Scale: 0.9}
	if cfg, _, err := resolveLoRAConfig(d, "qwen2511-multi-angles", "i2i", nil); err == nil && cfg != nil {
		multiAnglesLoRA = cfg
	}
	backPrompt := fmt.Sprintf(
		"<sks> back view eye-level shot medium shot. Commercial studio photograph showing the exact opposite 180-degree rear view of the centered product %s on %s, upright on a level horizontal surface, keeping identical scale, proportions, color, material finish, and lighting with zero border frame",
		productName, prof.Prompt,
	)
	if strings.TrimSpace(customPrompt) != "" {
		backPrompt = backPrompt + ". Additional user instruction: " + strings.TrimSpace(customPrompt)
	}
	editResp, err := d.SRVOR.EditQwenImage(ctx, srvor.QwenEditRequest{
		Prompt:         backPrompt,
		NegativePrompt: "tilted camera, top-down view, overhead angle, rectangular photo border, white frame, deformed geometry, cropped product",
		Images:         []srvor.FilePart{frontPart},
		Size:           fmt.Sprintf("%dx%d", outputSize, outputSize),
		N:              1,
		Seed:           seed,
		LoRA:           multiAnglesLoRA,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("180° 背面预测图生成失败: %w", err)
	}
	backBytes, bErr := extractFirstImageBytes(ctx, editResp)
	if bErr != nil || len(backBytes) == 0 {
		return nil, nil, fmt.Errorf("180° 背面预测图读取失败: %v", bErr)
	}
	if normBack, nErr := ensureExactSquarePNG(ctx, d, backBytes, outputSize, prof.BgColor); nErr == nil {
		backBytes = normBack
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
	backStatus := "skipped_single_pass"
	prof := resolveOrbitLightingProfile(lighting)

	if existingBackAssetID != "" {
		if part, _, lErr := loadAssetFilePart(ctx, d, wsID, existingBackAssetID); lErr == nil && len(part.Data) > 0 {
			if strings.HasPrefix(part.Filename, "orbit_back_") {
				if norm, nErr := ensureExactSquarePNG(ctx, d, part.Data, outputSize, prof.BgColor); nErr == nil {
					backBytes = norm
				} else {
					backBytes = part.Data
				}
			} else if prepped, pErr := prepareProduct360Canvas(ctx, d, part.Data, outputSize, lighting); pErr == nil {
				backBytes = prepped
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
	return runProduct360VideoWithBack(ctx, d, wsID, userID, taskID, productName, squarePNG, backAsset, backBytes, backStatus, steps, durationSec, outputSize, lighting, direction, seed, frameSpec)
}

// stitchTwoHalfOrbitMP4 使用本地 ffmpeg 拼接前后半周 360° 短片；任何错误均明确返回 error，严禁静默返回 seg1Bytes 半圈视频。
func stitchTwoHalfOrbitMP4(ctx context.Context, seg1Bytes, seg2Bytes []byte, durationSec int) ([]byte, error) {
	ffBin := resolveFFmpegBinary()
	if ffBin == "" {
		return nil, fmt.Errorf("未找到可用的 ffmpeg 可执行程序，无法拼接 360° 前后半周视频")
	}
	if len(seg1Bytes) < 256 || len(seg2Bytes) < 256 {
		return nil, fmt.Errorf("360° 半周视频数据不完整（seg1=%dB, seg2=%dB），拒绝静默交付半圈视频", len(seg1Bytes), len(seg2Bytes))
	}
	tmpDir, err := os.MkdirTemp("", "opc_orbit_stitch_*")
	if err != nil {
		return nil, fmt.Errorf("创建 360° 拼接临时目录失败: %w", err)
	}
	defer os.RemoveAll(tmpDir)
	p1 := filepath.Join(tmpDir, "seg1.mp4")
	p2 := filepath.Join(tmpDir, "seg2.mp4")
	out := filepath.Join(tmpDir, "stitched.mp4")
	if wErr := os.WriteFile(p1, seg1Bytes, 0o600); wErr != nil {
		return nil, fmt.Errorf("写入前半周临时视频失败: %w", wErr)
	}
	if wErr := os.WriteFile(p2, seg2Bytes, 0o600); wErr != nil {
		return nil, fmt.Errorf("写入后半周临时视频失败: %w", wErr)
	}
	ffCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	filter := "[0:v]setpts=PTS-STARTPTS[v0];[1:v]trim=start_frame=1,setpts=PTS-STARTPTS[v1];[v0][v1]concat=n=2:v=1:a=0,fps=24[outv]"
	if durationSec >= 5 && durationSec <= 8 {
		halfDur := max(4, (durationSec+1)/2)
		estTotal := float64(halfDur*2) - (1.0 / 24.0)
		if estTotal > float64(durationSec)+0.2 {
			scale := float64(durationSec) / estTotal
			filter = fmt.Sprintf("[0:v]setpts=PTS-STARTPTS[v0];[1:v]trim=start_frame=1,setpts=PTS-STARTPTS[v1];[v0][v1]concat=n=2:v=1:a=0,setpts=%.4f*PTS,fps=24[outv]", scale)
		}
	}
	var errBuf bytes.Buffer
	cmd := exec.CommandContext(ffCtx, ffBin,
		"-hide_banner", "-loglevel", "error", "-y",
		"-i", p1, "-i", p2,
		"-filter_complex", filter,
		"-map", "[outv]", "-an",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-preset", "veryfast", "-crf", "16",
		"-movflags", "+faststart", out,
	)
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		detail := strings.TrimSpace(errBuf.String())
		if detail != "" {
			return nil, fmt.Errorf("360° 前后半周拼接失败: %w (%s)", err, detail)
		}
		return nil, fmt.Errorf("360° 前后半周拼接失败: %w", err)
	}
	merged, rErr := os.ReadFile(out)
	if rErr != nil || len(merged) < 256 {
		return nil, fmt.Errorf("读取 360° 拼接成片失败: %v", rErr)
	}
	return merged, nil
}

func stitchTwoHalfOrbitViaMediaWorker(ctx context.Context, d *common.Deps, seg1Bytes, seg2Bytes []byte, durationSec int) ([]byte, error) {
	if d == nil || d.Media == nil {
		return nil, fmt.Errorf("媒体侧车未配置，无法拼接 360° 视频")
	}
	tmpDir, err := os.MkdirTemp("", "opc_orbit_mw_*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)
	p1 := filepath.Join(tmpDir, "seg1.mp4")
	p2 := filepath.Join(tmpDir, "seg2.mp4")
	out := filepath.Join(tmpDir, "stitched.mp4")
	if wErr := os.WriteFile(p1, seg1Bytes, 0o600); wErr != nil {
		return nil, wErr
	}
	if wErr := os.WriteFile(p2, seg2Bytes, 0o600); wErr != nil {
		return nil, wErr
	}
	halfTarget := float64(max(5, durationSec)) / 2.0
	if _, err := d.Media.ConcatVideo(ctx, map[string]any{
		"input_paths":       []string{p1, p2},
		"output_path":       out,
		"mode":              "concat",
		"target_fps":        24.0,
		"crf":               16,
		"mute":              true,
		"trim_start_frames": []int{0, 1},
		"fit_modes":         []string{"speed", "speed"},
		"trim_durations":    []float64{halfTarget, halfTarget},
	}); err != nil {
		return nil, fmt.Errorf("360° 媒体侧车拼接失败: %w", err)
	}
	merged, rErr := os.ReadFile(out)
	if rErr != nil || len(merged) == 0 {
		return nil, fmt.Errorf("读取 360° 媒体侧车拼接成片失败: %v", rErr)
	}
	return merged, nil
}

func runProduct360VideoWithBack(
	ctx context.Context, d *common.Deps, wsID, userID, taskID, productName string,
	squarePNG []byte, backAsset *savedAsset, backBytes []byte, backStatus string,
	steps, durationSec, outputSize int, lighting, direction string, seed *int64, frameSpec product360FrameSpec,
) (*savedAsset, *savedAsset, error) {
	frontPart := srvor.FilePart{Filename: "front_square.png", Data: squarePNG}
	mute := false
	var rawMP4 []byte

	if len(backBytes) == 0 {
		prompt, negPrompt := buildProduct360VideoPrompt(productName, lighting, direction, "full")
		h3Req := configureProduct360H3Request(srvor.H3VideoRequest{
			Prompt:         prompt,
			NegativePrompt: negPrompt,
			Duration:       durationSec,
			Width:          outputSize,
			Height:         outputSize,
			Seed:           seed,
			GenerateSound:  &mute,
			InputImages:    []srvor.FilePart{frontPart, frontPart},
		}, steps)
		stageMsg := fmt.Sprintf("正在调用 MiniMax-H3 (%d步, %d×%d, 24fps/%d帧) 生成无声 360° 水平环绕短片", steps, outputSize, outputSize, frameSpec.TargetFrames)
		updateTaskProgress(ctx, d, wsID, taskID, queue.StatusQueued, 45, 2, 3, "正在提交 MiniMax-H3 360° 环绕视频队列", "", "", nil)
		h3Ctx := attachH3QueueTimingHook(ctx, d, wsID, taskID, 50, 2, 3, stageMsg)
		h3Res, err := d.SRVOR.GenerateH3VideoSync(h3Ctx, h3Req)
		if err != nil {
			return nil, backAsset, fmt.Errorf("360° 环绕视频生成失败: %w", err)
		}
		rawMP4 = h3Res.MP4Bytes
	} else {
		halfDur := max(4, (durationSec+1)/2)
		backPart := srvor.FilePart{Filename: "back_square.png", Data: backBytes}
		prompt1, negPrompt := buildProduct360VideoPrompt(productName, lighting, direction, "first_half")
		h3Req1 := configureProduct360H3Request(srvor.H3VideoRequest{
			Prompt:         prompt1,
			NegativePrompt: negPrompt,
			Duration:       halfDur,
			Width:          outputSize,
			Height:         outputSize,
			Seed:           seed,
			GenerateSound:  &mute,
			InputImages:    []srvor.FilePart{frontPart, backPart},
		}, steps)
		updateTaskProgress(ctx, d, wsID, taskID, queue.StatusQueued, 45, 2, 3, "正在提交前半周 (0°→180°) 360° 环绕队列", "", "", nil)
		h3Ctx1 := attachH3QueueTimingHook(ctx, d, wsID, taskID, 55, 2, 3, "正在生成前半周 (0°→180°) 水平环绕镜头")
		res1, err := d.SRVOR.GenerateH3VideoSync(h3Ctx1, h3Req1)
		if err != nil {
			return nil, backAsset, fmt.Errorf("360° 前半周生成失败: %w", err)
		}
		prompt2, _ := buildProduct360VideoPrompt(productName, lighting, direction, "second_half")
		h3Req2 := configureProduct360H3Request(srvor.H3VideoRequest{
			Prompt:         prompt2,
			NegativePrompt: negPrompt,
			Duration:       halfDur,
			Width:          outputSize,
			Height:         outputSize,
			Seed:           seed,
			GenerateSound:  &mute,
			InputImages:    []srvor.FilePart{backPart, frontPart},
		}, steps)
		h3Ctx2 := attachH3QueueTimingHook(ctx, d, wsID, taskID, 75, 2, 3, "正在生成后半周 (180°→360°) 水平环绕镜头")
		res2, err := d.SRVOR.GenerateH3VideoSync(h3Ctx2, h3Req2)
		if err != nil {
			return nil, backAsset, fmt.Errorf("360° 后半周生成失败: %w", err)
		}
		var stitchErr error
		if d != nil && d.Media != nil && (resolveFFmpegBinary() == "" || len(res1.MP4Bytes) < 256 || len(res2.MP4Bytes) < 256) {
			rawMP4, stitchErr = stitchTwoHalfOrbitViaMediaWorker(ctx, d, res1.MP4Bytes, res2.MP4Bytes, durationSec)
		} else {
			rawMP4, stitchErr = stitchTwoHalfOrbitMP4(ctx, res1.MP4Bytes, res2.MP4Bytes, durationSec)
		}
		if stitchErr != nil {
			return nil, backAsset, stitchErr
		}
	}
	mutedMP4, audioStripped := stripAudioTrackLossless(ctx, rawMP4)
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
		BackViewStatus: firstNonEmptyStr(params, "back_view_status"),
		ProductName:    firstNonEmptyStr(params, "product_name"),
		Steps:          toInt(params["steps"]),
		DurationSec:    toInt(params["duration_sec"]),
		OutputSize:     toInt(params["output_size"]),
		Lighting:       firstNonEmptyStr(params, "lighting"),
		Direction:      firstNonEmptyStr(params, "direction"),
		Status:         status,
		Params:         params,
	}
	if info.BackViewStatus == "" {
		info.BackViewStatus = firstNonEmptyStr(res, "back_view_status")
	}
	if info.BackAssetID == "" {
		info.BackAssetID = firstNonEmptyStr(params, "back_asset_id")
	}
	for _, k := range []string{"prepared_front_asset_id", "prepared_front_lighting", "prepared_front_size"} {
		if _, exists := info.Params[k]; !exists {
			if v, ok := res[k]; ok {
				info.Params[k] = v
			}
		}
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
		patch := map[string]any{"task_id": taskID, "workspace_id": wsID}
		if backStatus != "" {
			patch["back_view_status"] = backStatus
		}
		if backAssetID != "" {
			patch["back_view_asset_id"] = backAssetID
		}
		for k, v := range extra {
			patch[k] = v
		}
		upsertMemOrbitTask(patch)
		return
	}
	patchMap := map[string]any{}
	if backStatus != "" {
		patchMap["back_view_status"] = backStatus
	}
	if backAssetID != "" {
		patchMap["back_asset_id"] = backAssetID
	}
	for k, v := range extra {
		patchMap[k] = v
	}
	if len(patchMap) == 0 {
		return
	}
	b, _ := json.Marshal(patchMap)
	_, _ = d.DB.Pool.Exec(ctx, `
		UPDATE generation_tasks
		SET params_snapshot = COALESCE(params_snapshot, '{}'::jsonb) || $3::jsonb,
		    result_payload = COALESCE(result_payload, '{}'::jsonb) || $3::jsonb,
		    updated_at = NOW()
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
			SELECT id, title, sub_mode, status, progress, stage, error_message, output_asset_id, params_snapshot, result_payload,
			       started_at, finished_at, active_started_at, COALESCE(active_duration_ms, 0), created_at, updated_at
			FROM generation_tasks
			WHERE workspace_id=$1 AND module='orbit_360'
			ORDER BY created_at DESC LIMIT $2 OFFSET $3
		`, claims.WorkspaceID, size, (page-1)*size)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		defer rows.Close()
		now := time.Now()
		items := make([]map[string]any, 0)
		for rows.Next() {
			var id, title, subMode, status, stage, errMsg string
			var progress int
			var outAssetPtr *string
			var paramsRaw, resRaw []byte
			var startedAt, finishedAt, activeStartedAt *time.Time
			var activeDurMs int64
			var createdAt, updatedAt time.Time
			if err := rows.Scan(&id, &title, &subMode, &status, &progress, &stage, &errMsg, &outAssetPtr, &paramsRaw, &resRaw, &startedAt, &finishedAt, &activeStartedAt, &activeDurMs, &createdAt, &updatedAt); err == nil {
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
					"started_at": startedAt, "finished_at": finishedAt,
					"active_started_at": activeStartedAt, "active_duration_ms": activeDurMs,
					"generation_duration_ms": queue.ComputeGenerationDurationMs(status, activeDurMs, activeStartedAt, now),
					"created_at":             createdAt, "updated_at": updatedAt,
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
		var req struct {
			Prompt   string `json:"prompt"`
			Lighting string `json:"lighting"`
			Seed     *int64 `json:"seed"`
			Sync     bool   `json:"sync"`
		}
		_ = common.DecodeJSON(r, &req)

		mu := getProduct360TaskLock(taskID)
		mu.Lock()
		info, err := loadProduct360TaskInfo(r.Context(), d, claims.WorkspaceID, taskID)
		if err != nil {
			mu.Unlock()
			common.Error(w, http.StatusNotFound, common.CodeNotFound, err.Error())
			return
		}
		if info.Status == queue.StatusQueued || info.Status == queue.StatusRunning || info.Status == queue.StatusSegmented || info.BackViewStatus == "regenerating" {
			mu.Unlock()
			common.Error(w, http.StatusConflict, common.CodeConflict, "该 360° 任务正在执行中，请勿重复重生成背面图")
			return
		}
		if info.Status == queue.StatusCompleted {
			mu.Unlock()
			common.Error(w, http.StatusConflict, common.CodeConflict, "该 360° 展示成片已完成，请勿修改背面图")
			return
		}
		if info.Status == queue.StatusFailed || info.Status == queue.StatusCancelled {
			mu.Unlock()
			common.Error(w, http.StatusConflict, common.CodeConflict, "该任务已结束或已退还积分，请重新创建 360° 展示任务")
			return
		}
		if _, _, _, aErr := resolveAssetRecord(r.Context(), d, claims.WorkspaceID, info.AssetID); aErr != nil {
			mu.Unlock()
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "加载原始商品正面图失败: "+aErr.Error())
			return
		}
		lighting := strings.TrimSpace(req.Lighting)
		if lighting == "" {
			lighting = info.Lighting
		}
		frameSpec, _ := resolveProduct360FrameSpec(info.DurationSec, 0)
		// 在互斥锁内原子占坑，阻止并发双跑与重复扣分
		updateProduct360TaskSnapshot(r.Context(), d, claims.WorkspaceID, taskID, "", "regenerating", map[string]any{"status": queue.StatusRunning})
		updateTaskProgress(r.Context(), d, claims.WorkspaceID, taskID, queue.StatusRunning, 20, 1, 3, "排队重生成 180° 背面预测图", "", "", map[string]any{"back_view_status": "regenerating"})
		mu.Unlock()

		runFn := func(ctx context.Context) (*savedAsset, error) {
			squarePNG, _, prepErr := ensurePreparedProduct360Front(ctx, d, claims.WorkspaceID, claims.UserID, taskID, info.AssetID, info.OutputSize, lighting)
			if prepErr != nil {
				return nil, prepErr
			}
			return prepareProduct360BackPreview(ctx, d, claims.WorkspaceID, claims.UserID, taskID, info.ProductName, squarePNG, info.OutputSize, lighting, req.Prompt, req.Seed, frameSpec)
		}
		recoverPendingOnFail := func(bErr error) {
			persistCtx, cancel := context.WithTimeout(context.WithoutCancel(context.Background()), 8*time.Second)
			defer cancel()
			updateProduct360TaskSnapshot(persistCtx, d, claims.WorkspaceID, taskID, "", "failed", map[string]any{"status": queue.StatusPendingReview})
			updateTaskProgress(persistCtx, d, claims.WorkspaceID, taskID, queue.StatusPendingReview, 45, 1, 3,
				"180° 背面预测重生成失败，请调整提示词后重试", bErr.Error(), "", map[string]any{
					"back_view_status":   "failed",
					"back_view_asset_id": info.BackAssetID,
				})
		}
		if req.Sync {
			backAsset, bErr := runFn(r.Context())
			if bErr != nil {
				recoverPendingOnFail(bErr)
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
			if bErr != nil {
				if ctx.Err() != nil {
					return bErr
				}
				recoverPendingOnFail(bErr)
				return nil
			}
			return nil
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

		mu := getProduct360TaskLock(taskID)
		mu.Lock()
		info, err := loadProduct360TaskInfo(r.Context(), d, claims.WorkspaceID, taskID)
		if err != nil {
			mu.Unlock()
			common.Error(w, http.StatusNotFound, common.CodeNotFound, err.Error())
			return
		}
		if info.Status == queue.StatusQueued || info.Status == queue.StatusRunning || info.Status == queue.StatusSegmented || info.BackViewStatus == "regenerating" {
			mu.Unlock()
			common.Error(w, http.StatusConflict, common.CodeConflict, "该 360° 任务正在执行中，请勿重复确认或提交")
			return
		}
		if info.Status == queue.StatusCompleted {
			mu.Unlock()
			common.Error(w, http.StatusConflict, common.CodeConflict, "该 360° 展示成片已完成，请勿重复确认")
			return
		}
		if info.Status == queue.StatusFailed || info.Status == queue.StatusCancelled {
			mu.Unlock()
			common.Error(w, http.StatusConflict, common.CodeConflict, "该任务已结束或已退还积分，请重新创建 360° 展示任务")
			return
		}
		if !approved {
			updateProduct360TaskSnapshot(r.Context(), d, claims.WorkspaceID, taskID, info.BackAssetID, "rejected", map[string]any{"status": queue.StatusPendingReview})
			updateTaskProgress(r.Context(), d, claims.WorkspaceID, taskID, queue.StatusPendingReview, 45, 1, 3,
				"已驳回当前 180° 背面预测图，请重生成或上传自定义背面图", "", "", map[string]any{
					"back_view_status":   "rejected",
					"back_view_asset_id": info.BackAssetID,
				})
			mu.Unlock()
			common.OK(w, map[string]any{"task_id": taskID, "status": queue.StatusPendingReview, "back_view_status": "rejected", "back_view_asset_id": info.BackAssetID})
			return
		}
		if info.BackViewStatus == "confirmed" {
			mu.Unlock()
			common.Error(w, http.StatusConflict, common.CodeConflict, "背面图已确认正在生成成片，请勿重复点击")
			return
		}
		backID := strings.TrimSpace(req.BackAssetID)
		if backID == "" {
			backID = info.BackAssetID
		}
		if backID == "" {
			mu.Unlock()
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "缺少可确认的 180° 背面预测图资产 ID，请先生成或传入 back_asset_id")
			return
		}
		if _, _, _, aErr := resolveAssetRecord(r.Context(), d, claims.WorkspaceID, info.AssetID); aErr != nil {
			mu.Unlock()
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "加载原始商品正面图失败: "+aErr.Error())
			return
		}
		frameSpec, _ := resolveProduct360FrameSpec(info.DurationSec, 0)
		// 互斥锁内原子占坑，阻止连点 confirm 并发双跑与重复扣分
		updateProduct360TaskSnapshot(r.Context(), d, claims.WorkspaceID, taskID, backID, "confirmed", map[string]any{"status": queue.StatusRunning})
		updateTaskProgress(r.Context(), d, claims.WorkspaceID, taskID, queue.StatusRunning, 45, 2, 3, "已确认 180° 背面图，准备生成 360° 环绕短片", "", "", map[string]any{
			"back_view_status":   "confirmed",
			"back_view_asset_id": backID,
		})
		mu.Unlock()

		runFn := func(ctx context.Context) (*savedAsset, *savedAsset, error) {
			squarePNG, _, prepErr := ensurePreparedProduct360Front(ctx, d, claims.WorkspaceID, claims.UserID, taskID, info.AssetID, info.OutputSize, info.Lighting)
			if prepErr != nil {
				return nil, nil, prepErr
			}
			return executeProduct360WithConfirm(ctx, d, claims.WorkspaceID, claims.UserID, taskID, info.ProductName, squarePNG, backID, info.Steps, info.DurationSec, info.OutputSize, info.Lighting, info.Direction, info.Seed, frameSpec)
		}
		if req.Sync {
			videoAsset, backAsset, cErr := runFn(r.Context())
			if cErr != nil {
				failCtx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 8*time.Second)
				updateProduct360TaskSnapshot(failCtx, d, claims.WorkspaceID, taskID, backID, "failed", map[string]any{"status": queue.StatusFailed})
				updateTaskProgress(failCtx, d, claims.WorkspaceID, taskID, queue.StatusFailed, 0, 2, 3, "360°生成失败", cErr.Error(), "", nil)
				cancel()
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
			if cErr != nil {
				failCtx, cancel := context.WithTimeout(context.WithoutCancel(context.Background()), 8*time.Second)
				updateProduct360TaskSnapshot(failCtx, d, claims.WorkspaceID, taskID, backID, "failed", map[string]any{"status": queue.StatusFailed})
				cancel()
			}
			return cErr
		})
		common.OK(w, map[string]any{
			"task_id": taskID, "status": queue.StatusRunning, "back_view_status": "confirmed",
			"back_view_asset_id": backID, "fps": frameSpec.ModelFPS,
			"target_frames": frameSpec.TargetFrames, "frame_validation_notice": frameSpec.Notice,
		})
	}
}
