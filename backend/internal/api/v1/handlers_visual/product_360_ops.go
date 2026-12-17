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

// stripAudioTrackLossless 使用 ffmpeg 无损流拷贝（-c:v copy -an）毫秒级剥离 MiniMax-H3 自带的 32kHz 噪声轨，
// 使 360° 商品环绕展示产出真正静音 MP4；遇到非标准字节（如单测 mock）或环境缺失 ffmpeg 时安全降级保留原字节。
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
		"-i", inPath,
		"-c:v", "copy", "-an",
		"-movflags", "+faststart",
		outPath,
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
	case "warm_luxury", "warm", "luxury", "暖光奢华":
		lightPrompt = "warm golden commercial studio rim lighting with crisp specular reflections on clean ivory-white cyclorama"
	case "cool_tech", "cool", "tech", "科技冷光":
		lightPrompt = "crisp cool-blue high-tech studio key and rim lighting with metallic edge highlights on clean bright studio cyclorama"
	case "natural_daylight", "natural", "daylight", "自然柔光":
		lightPrompt = "soft natural window daylight studio illumination with gentle realistic contact shadows on clean light backdrop"
	}
	dirPrompt := "clockwise"
	switch strings.ToLower(strings.TrimSpace(direction)) {
	case "counterclockwise", "ccw", "left", "逆时针":
		dirPrompt = "counterclockwise"
	}
	return lightPrompt, dirPrompt
}

func executeProduct360(
	ctx context.Context, d *common.Deps, wsID, userID, taskID, productName string,
	squarePNG []byte, steps, durationSec, outputSize int, lighting, direction string, seed *int64,
) (*savedAsset, *savedAsset, error) {
	lightPrompt, dirPrompt := resolveOrbitLightingAndDir(lighting, direction)
	frontPart := srvor.FilePart{Filename: "front_square.png", Data: squarePNG}
	updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, 20, 1, 3, "正在用 Qwen-Image-Edit + multi-angles 生成反面/侧面参考视角", "", "", nil)

	multiAnglesLoRA := &srvor.LoRAConfig{
		Name:      "qwen2511-multi-angles",
		LocalPath: srvor.LoRAMultiAnglesPath,
		Scale:     0.9,
	}
	if cfg, _, err := resolveLoRAConfig(d, "qwen2511-multi-angles", "i2i", nil); err == nil && cfg != nil {
		multiAnglesLoRA = cfg
	}
	backPrompt := fmt.Sprintf("Rotate camera 180 degrees to show rear three-quarter angle view of the product %s, %s, keeping exact shape, color, material and proportions", productName, lightPrompt)
	editResp, err := d.SRVOR.EditQwenImage(ctx, srvor.QwenEditRequest{
		Prompt: backPrompt,
		Images: []srvor.FilePart{frontPart},
		Size:   fmt.Sprintf("%dx%d", outputSize, outputSize),
		N:      1,
		Seed:   seed,
		LoRA:   multiAnglesLoRA,
	})
	var backAsset *savedAsset
	var backPart *srvor.FilePart
	inputImages := []srvor.FilePart{frontPart, frontPart} // fl2va 默认首尾同图确保 360° 无缝闭环
	if err == nil {
		if backBytes, bErr := extractFirstImageBytes(ctx, editResp); bErr == nil && len(backBytes) > 0 {
			if paddedBack, pErr := padImageToWhiteSquare(backBytes, outputSize); pErr == nil {
				backBytes = paddedBack
			}
			bp := srvor.FilePart{Filename: "back_square.png", Data: backBytes}
			backPart = &bp
			backAsset, _ = saveAndRegisterAsset(ctx, d, wsID, userID, "image", "orbit_360_ref",
				fmt.Sprintf("orbit_back_%s.png", taskID[len(taskID)-6:]), "image/png", taskID, "back_view", backBytes, nil)
		}
	}

	updateTaskProgress(ctx, d, wsID, taskID, queue.StatusRunning, 50, 2, 3,
		fmt.Sprintf("正在调用 MiniMax-H3 (%d步, %d×%d) 生成无声 360° 环绕短片", steps, outputSize, outputSize), "", "", nil)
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
	} else if steps == 8 && backPart != nil {
		// 8 步均衡档结合正面+180°背面双参考图，走 ref2va + ref2v_turbo8 (9-sigma) 兼顾背面结构一致性与极速画质
		h3Req.Task = "ref2va"
		h3Req.TurboMode = "ref2v_turbo8"
		h3Req.InputImages = []srvor.FilePart{frontPart, *backPart}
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
	// MiniMax-H3 原声音画联合扩散默认带 32kHz 噪声轨，无损剥离音轨确保 360° 环绕短片真正静音
	mutedMP4, audioStripped := stripAudioTrackLossless(ctx, h3Res.MP4Bytes)
	videoAsset, err := saveAndRegisterAsset(ctx, d, wsID, userID, "video", "orbit_360",
		fmt.Sprintf("orbit360_%d_%s.mp4", outputSize, taskID[len(taskID)-6:]), "video/mp4", taskID, "orbit_360", mutedMP4, map[string]any{
			"task_id": taskID, "steps": steps, "output_size": outputSize, "duration_sec": durationSec,
			"mute": true, "audio_stripped": audioStripped,
		})
	if err != nil {
		return nil, backAsset, err
	}
	outURL := videoAsset.SignedURL
	if outURL == "" {
		outURL = "/api/v1/assets/" + videoAsset.ID + "/download?inline=1"
	}
	rec := map[string]any{
		"task_id": taskID, "workspace_id": wsID, "product_name": productName,
		"steps": steps, "output_size": outputSize, "duration_sec": durationSec,
		"status": queue.StatusCompleted, "output_url": outURL, "audio_stripped": audioStripped,
		"video": videoAsset, "back_view_preview": backAsset, "created_at": time.Now(),
	}
	memOrbitTasks.Lock()
	memOrbitTasks.items = append([]map[string]any{rec}, memOrbitTasks.items...)
	memOrbitTasks.Unlock()

	updateTaskProgress(ctx, d, wsID, taskID, queue.StatusCompleted, 100, 3, 3, "360°商品展示短片生成完成", "", videoAsset.ID, rec)
	return videoAsset, backAsset, nil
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
					"output_asset_id": outID, "params_snapshot": params, "result_payload": res,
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
