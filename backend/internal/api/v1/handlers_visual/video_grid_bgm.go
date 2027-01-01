package handlers_visual

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/api/v1/handlers_avatar_audio"
)

// generateGridAutoBGM 在后台 NPU 3（YuE2-3B）为宫格成片并行生成覆盖全片的纯器乐 BGM，任何异常均平滑返回不阻断视频渲染。
func generateGridAutoBGM(ctx context.Context, d *common.Deps, wsID, userID, taskID string, targetDurSec int, bgmStyleEn string) (*savedAsset, error) {
	if d == nil || d.SRVOR == nil || d.Config == nil || strings.TrimSpace(d.Config.SRVOR.MusicURL) == "" {
		return nil, nil
	}
	bgmDur := targetDurSec + 4
	if bgmDur < 18 {
		bgmDur = 18
	}
	if bgmDur > 45 {
		bgmDur = 45
	}
	maxTokens := bgmDur*25 + 75
	if maxTokens < 450 {
		maxTokens = 450
	}
	actualStyle := sanitizeGridBGMStyleEn(bgmStyleEn)

	plannedABC := ""
	planCtx, planCancel := context.WithTimeout(ctx, 25*time.Second)
	if planResp, pErr := d.SRVOR.PlanMusic(planCtx, map[string]any{
		"model":  "YuE2-3B",
		"style":  actualStyle,
		"lyrics": "[Instrumental]",
		"cot":    "full",
	}); pErr == nil {
		if rawABC, _ := planResp["abc"].(string); strings.TrimSpace(rawABC) != "" {
			plannedABC = handlers_avatar_audio.ConvertABCToPureInstrumental(strings.TrimSpace(rawABC))
		}
	}
	planCancel()

	payload := map[string]any{
		"model":           "YuE2-3B",
		"style":           actualStyle,
		"lyrics":          "[Instrumental]",
		"instrumental":    true,
		"cot":             "full",
		"response_format": "wav",
		"max_new_tokens":  maxTokens,
	}
	if plannedABC != "" {
		payload["abc"] = plannedABC
	}
	created, err := d.SRVOR.CreateMusicTask(ctx, payload)
	if err != nil {
		return nil, fmt.Errorf("提交 YuE2 自动配乐失败: %w", err)
	}
	remoteID, _ := created["id"].(string)
	remoteID = strings.TrimSpace(remoteID)
	if remoteID == "" {
		return nil, fmt.Errorf("YuE2 自动配乐未返回任务 ID")
	}

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	consecutiveErrs := 0
	for {
		select {
		case <-ctx.Done():
			cCtx, cCancel := context.WithTimeout(context.Background(), 5*time.Second)
			_, _ = d.SRVOR.CancelMusicTask(cCtx, remoteID)
			cCancel()
			return nil, ctx.Err()
		case <-ticker.C:
			snap, sErr := d.SRVOR.GetMusicTask(ctx, remoteID)
			if sErr != nil {
				consecutiveErrs++
				if consecutiveErrs >= 10 {
					return nil, sErr
				}
				continue
			}
			consecutiveErrs = 0
			st := strings.ToLower(strings.TrimSpace(fmt.Sprint(snap["status"])))
			switch st {
			case "failed", "canceled", "cancelled":
				errStr, _ := snap["error"].(string)
				return nil, fmt.Errorf("YuE2 自动配乐 %s: %s", st, fallbackStr(errStr, "未知错误"))
			case "completed":
				content, cErr := d.SRVOR.GetMusicTaskContent(ctx, remoteID, "wav")
				if cErr != nil {
					return nil, cErr
				}
				var audioBytes []byte
				if content.IsBinary {
					audioBytes = content.BinaryData
				} else if b64, _ := content.JSONPayload["audio_b64"].(string); b64 != "" {
					audioBytes, _ = base64.StdEncoding.DecodeString(b64)
				}
				if len(audioBytes) == 0 {
					return nil, fmt.Errorf("YuE2 返回空音频流")
				}
				bgmMeta := map[string]any{
					"task_id":      taskID,
					"remote_id":    remoteID,
					"style":        actualStyle,
					"instrumental": true,
					"kind":         "grid_compose_bgm",
				}
				return saveAndRegisterAsset(ctx, d, wsID, userID, "audio", "grid_compose_bgm",
					fmt.Sprintf("grid_bgm_%s.wav", taskID), "audio/wav", taskID, "bgm", audioBytes, bgmMeta)
			}
		}
	}
}
