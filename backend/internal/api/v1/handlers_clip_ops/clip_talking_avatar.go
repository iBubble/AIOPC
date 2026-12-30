package handlers_clip_ops

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/srvor"
)

const (
	talkingDriverWan22  = "wan22_s2v"
	talkingDriverDitto  = "ditto_fullhead"
	talkingDriverStatic = "static"
)

func normalizeTalkingAvatarDriver(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "auto", "wan22_s2v", "wan2.2", "wan22", "s2v":
		return talkingDriverWan22
	case "ditto_fullhead", "ditto", "fullhead":
		return talkingDriverDitto
	case "static", "none", "off":
		return talkingDriverStatic
	default:
		return talkingDriverWan22
	}
}

func normalizeTalkingAvatarFraming(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "full_body", "full", "全身":
		return "full_body"
	case "portrait", "head_shoulders", "特写":
		return "portrait"
	default:
		return "half_body"
	}
}

func normalizeTalkingAvatarResolution(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "512p", "720p", "480p":
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		return "480p"
	}
}

func talkingAvatarPrompt(framing string) string {
	poseDesc := "half-body framing with natural expressive hand gestures while speaking"
	switch framing {
	case "full_body":
		poseDesc = "full-body standing posture with natural balanced gestures while speaking"
	case "portrait":
		poseDesc = "close-up head and shoulders portrait framing with focused natural facial expressions"
	}
	return "A natural living presenter speaking directly to camera with warm eye contact, realistic eye blinking, subtle natural head tilts and nods, " +
		poseDesc + ", clean studio background, high clarity, strictly no text, no subtitles, no captions, no watermark"
}

func invokeTalkingLivingDriver(
	ctx context.Context, d *common.Deps, targetEngine, framing, resolution, imagePath, audioPath string,
	imgBytes, audioBytes []byte,
) (*srvor.BinaryOrJSONResult, error) {
	fps, steps := 16, 6
	if targetEngine == talkingDriverDitto {
		fps, steps = 24, 8
	}
	return d.SRVOR.GenerateLivingAvatar(ctx, srvor.AvatarGenerateRequest{
		Image:      srvor.FilePart{Filename: filepath.Base(imagePath), Data: imgBytes},
		Audio:      srvor.FilePart{Filename: filepath.Base(audioPath), Data: audioBytes},
		Engine:     targetEngine,
		Framing:    framing,
		Prompt:     talkingAvatarPrompt(framing),
		FPS:        fps,
		Resolution: resolution,
		NumSteps:   steps,
		Emo:        4,
	})
}

// driveTalkingPortraitIfNeeded 在「人物图配音」模式下优先调用本机 Wan2.2-S2V-14B 将静态图+配音驱动成开口说话的动态视频。
func driveTalkingPortraitIfNeeded(
	ctx context.Context, d *common.Deps, workspaceID, userID, taskID string,
	req *talkingRenderPayload, imagePath, audioPath string,
) (drivenAbsPath, drivenAssetID, usedEngine, fallbackReason string, elapsedMS int64) {
	if req == nil || imagePath == "" || audioPath == "" || req.IsPureMusic {
		return "", "", talkingDriverStatic, "", 0
	}
	driver := normalizeTalkingAvatarDriver(req.AvatarDriver)
	if driver == talkingDriverStatic || d == nil || d.SRVOR == nil || d.Storage == nil {
		return "", "", talkingDriverStatic, "", 0
	}
	imgInfo, imgStatErr := os.Stat(imagePath)
	audInfo, audStatErr := os.Stat(audioPath)
	if imgStatErr != nil || audStatErr != nil || imgInfo.Size() > (30<<20) || audInfo.Size() > (64<<20) {
		return "", "", talkingDriverStatic, "人像或音频大小异常或不可读，降级静态图合成", 0
	}
	imgBytes, iErr := os.ReadFile(imagePath)
	audioBytes, aErr := os.ReadFile(audioPath)
	if iErr != nil || aErr != nil || len(imgBytes) == 0 || len(audioBytes) == 0 {
		return "", "", talkingDriverStatic, "读取人像或音频字节失败，降级静态图合成", 0
	}

	framing := normalizeTalkingAvatarFraming(req.AvatarFraming)
	resMode := normalizeTalkingAvatarResolution(req.AvatarResolution)
	label := "Wan2.2-S2V-14B"
	if driver == talkingDriverDitto {
		label = "Ditto 6DoF Full-Head"
	}
	if d.Queue != nil {
		_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusRunning, 30, 2, 5, "正在调用 "+label+" 将人物图与配音驱动为动态口播视频", "", "", nil)
	}

	res, err := invokeTalkingLivingDriver(ctx, d, driver, framing, resMode, imagePath, audioPath, imgBytes, audioBytes)
	if (err != nil || res == nil || !res.IsBinary || len(res.BinaryData) == 0) && driver == talkingDriverWan22 && ctx.Err() == nil {
		fallbackReason = fmt.Sprintf("首选 Wan2.2 失败(%v)，已尝试降级 Ditto", err)
		res, err = invokeTalkingLivingDriver(ctx, d, talkingDriverDitto, framing, resMode, imagePath, audioPath, imgBytes, audioBytes)
	}
	if err != nil || res == nil || !res.IsBinary || len(res.BinaryData) == 0 {
		reason := fmt.Sprintf("活体驱动失败，已平滑降级静态图合成: %v", err)
		slog.Warn("口播人物图活体驱动降级静态图", "task_id", taskID, "error", err)
		return "", "", talkingDriverStatic, reason, 0
	}

	effEngine := strings.TrimSpace(res.Headers["X-Avatar-Engine"])
	if effEngine == "" {
		effEngine = driver
	}
	_ = parseElapsedHeaders(res.Headers, &elapsedMS)

	drivenRel := filepath.Join("assets", workspaceID, "clip_output", fmt.Sprintf("avatar_driven_%s.mp4", taskID))
	absOut, sErr := d.Storage.SafePath(drivenRel)
	if sErr != nil {
		return "", "", talkingDriverStatic, "构造驱动视频安全路径失败，降级静态图", 0
	}
	_ = os.MkdirAll(filepath.Dir(absOut), 0o755)
	if wErr := os.WriteFile(absOut, res.BinaryData, 0o644); wErr != nil {
		return "", "", talkingDriverStatic, "写入驱动视频失败，降级静态图", 0
	}
	assetRec, rErr := registerAssetAtPath(ctx, d, workspaceID, userID, "video", "clip_output", filepath.Base(absOut), "video/mp4", req.ProjectID, drivenRel, absOut, int64(len(res.BinaryData)), "", map[string]any{
		"source": "talking_portrait_driver", "driver_engine": effEngine, "framing": framing,
	})
	if rErr != nil {
		return absOut, "", effEngine, fallbackReason, elapsedMS
	}
	return absOut, assetRec.ID, effEngine, fallbackReason, elapsedMS
}

func parseElapsedHeaders(headers map[string]string, dst *int64) bool {
	if headers == nil || dst == nil {
		return false
	}
	raw := strings.TrimSpace(headers["X-Avatar-Elapsed-Ms"])
	if raw == "" {
		return false
	}
	var val int64
	if _, err := fmt.Sscanf(raw, "%d", &val); err == nil && val > 0 {
		*dst = val
		return true
	}
	return false
}
