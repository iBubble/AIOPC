package handlers_avatar_audio

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/ai-opc/opc-server/internal/srvor"
)

var reStyleExplicitGender = regexp.MustCompile(`(?i)\b(?:female|male|soprano|tenor|baritone|alto|bass)\b|女声|男声|少女音|大叔音|童声`)

func normalizeMusicVoiceSource(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "auto", "default":
		return ""
	case "shared", "system", "temp":
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		return strings.ToLower(strings.TrimSpace(raw))
	}
}

func isMusicCustomVoiceActive(req musicGenerateReq) bool {
	if req.Instrumental {
		return false
	}
	vs := normalizeMusicVoiceSource(req.VoiceSource)
	switch vs {
	case "shared", "system":
		return strings.TrimSpace(req.VoiceID) != ""
	case "temp":
		return strings.TrimSpace(req.TempAudioAssetID) != ""
	default:
		return false
	}
}

func isFemaleGenderLabel(gender string) bool {
	g := strings.ToLower(strings.TrimSpace(gender))
	return g == "女" || g == "女性" || g == "female" || g == "f"
}

func isMaleGenderLabel(gender string) bool {
	g := strings.ToLower(strings.TrimSpace(gender))
	return g == "男" || g == "男性" || g == "male" || g == "m"
}

// applyMusicVoiceGenderHint 若目标音色性别明确且曲风尚未指定男女声，则自动补充性别标签减少跨性别变声失真。
func applyMusicVoiceGenderHint(style, gender string) string {
	s := strings.TrimSpace(style)
	if reStyleExplicitGender.MatchString(s) {
		return s
	}
	hint := ""
	if isFemaleGenderLabel(gender) {
		hint = "clear female vocal"
	} else if isMaleGenderLabel(gender) {
		hint = "expressive male vocal"
	}
	if hint == "" {
		return s
	}
	if s == "" {
		return hint
	}
	return s + ", " + hint
}

func (h *Handler) resolveMusicTargetVoice(ctx context.Context, claims *security.Claims, req musicGenerateReq) (string, func(), error) {
	noop := func() {}
	vs := normalizeMusicVoiceSource(req.VoiceSource)
	if vs == "temp" {
		a, err := h.loadAsset(ctx, claims.WorkspaceID, req.TempAudioAssetID)
		if err != nil {
			return "", noop, fmt.Errorf("读取临时参考音色资产失败: %w", err)
		}
		raw, err := os.ReadFile(a.AbsPath)
		if err != nil || len(raw) == 0 {
			return "", noop, errors.New("读取临时参考音色文件失败")
		}
		learned, err := h.d.SRVOR.LearnVoice(ctx, srvor.FilePart{Filename: a.Filename, Data: raw}, "music_tmp_"+time.Now().Format("150405"))
		if err != nil {
			return "", noop, fmt.Errorf("临时参考音色声纹提取失败: %w", err)
		}
		tmpID := extractVoiceIDFromLearn(learned)
		if tmpID == "" {
			return "", noop, errors.New("临时参考音色未返回有效声纹 ID")
		}
		cleanup := func() {
			cCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			_, _ = h.d.SRVOR.DeleteVoice(cCtx, tmpID)
			cancel()
		}
		return tmpID, cleanup, nil
	}

	remoteID, samplePath, err := h.resolveRemoteVoiceID(ctx, claims.WorkspaceID, req.VoiceID)
	if err != nil {
		return "", noop, err
	}
	if remoteID == "" && samplePath != "" && h.d != nil && h.d.Storage != nil {
		if abs, sErr := h.d.Storage.SafePath(samplePath); sErr == nil {
			if raw, rErr := os.ReadFile(abs); rErr == nil && len(raw) > 0 {
				learned, lErr := h.d.SRVOR.LearnVoice(ctx, srvor.FilePart{Filename: filepath.Base(abs), Data: raw}, "music_ref_"+time.Now().Format("150405"))
				if lErr == nil {
					if tmpID := extractVoiceIDFromLearn(learned); tmpID != "" {
						cleanup := func() {
							cCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
							_, _ = h.d.SRVOR.DeleteVoice(cCtx, tmpID)
							cancel()
						}
						return tmpID, cleanup, nil
					}
				}
			}
		}
	}
	if remoteID == "" || remoteID == "default" {
		return "", noop, errors.New("未能解析目标音色的上游声纹 ID")
	}
	return remoteID, noop, nil
}

func (h *Handler) convertMusicAudioWithVoice(
	ctx context.Context, claims *security.Claims, taskID string,
	req musicGenerateReq, voiceLabel, outFmt string, audioBytes []byte,
) ([]byte, string, error) {
	if h.d == nil || h.d.SRVOR == nil {
		return nil, "", errors.New("语音音色转换服务未初始化")
	}
	display := defaultStr(voiceLabel, defaultStr(req.VoiceID, "所选音色"))
	h.updateTaskProgress(context.Background(), claims.WorkspaceID, taskID, queue.StatusRunning, 78, 0, 0,
		fmt.Sprintf("正在使用音色「%s」转换主唱歌声并保留原伴奏", display), "", "", nil)

	remoteID, cleanup, err := h.resolveMusicTargetVoice(ctx, claims, req)
	if err != nil {
		return nil, "", err
	}
	defer cleanup()

	steps := req.VoiceDiffusionSteps
	if steps <= 0 {
		steps = 16
	}
	res, err := h.d.SRVOR.ConvertVoice(ctx, srvor.FilePart{
		Filename: "yue2_raw." + outFmt,
		Data:     audioBytes,
	}, remoteID, outFmt, true, steps)
	if err != nil {
		return nil, remoteID, fmt.Errorf("歌声换声处理失败: %w", err)
	}
	if !res.IsBinary || len(res.BinaryData) == 0 {
		return nil, remoteID, errors.New("歌声换声未返回有效音频数据")
	}
	return res.BinaryData, remoteID, nil
}
