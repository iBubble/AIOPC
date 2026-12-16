package handlers_avatar_audio

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/srvor"
)

// handleMusicPolishStyle POST /music/polish-style：调用 Qwen3.8-27B 仅整理曲风定调文本，严禁修改用户歌词。
func (h *Handler) handleMusicPolishStyle(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireClaims(w, r); !ok {
		return
	}
	var req struct {
		Style     string `json:"style"`
		Lyrics    string `json:"lyrics"`
		GenreHint string `json:"genre_hint"`
		Mood      string `json:"mood"`
	}
	if err := common.DecodeJSON(r, &req); err != nil {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体 JSON 格式非法")
		return
	}
	origStyle := strings.TrimSpace(req.Style)
	if origStyle == "" {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请先填写曲风定调文本（style）再进行整理")
		return
	}
	if h.d == nil || h.d.SRVOR == nil {
		common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "本地 Qwen3.8 模型客户端未就绪")
		return
	}
	userPrompt := fmt.Sprintf("原始曲风定调：%s", origStyle)
	if strings.TrimSpace(req.GenreHint) != "" {
		userPrompt += fmt.Sprintf("\n流派偏好：%s", strings.TrimSpace(req.GenreHint))
	}
	if strings.TrimSpace(req.Mood) != "" {
		userPrompt += fmt.Sprintf("\n情绪氛围：%s", strings.TrimSpace(req.Mood))
	}
	temp := 0.35
	resp, err := h.d.SRVOR.ChatCompletions(r.Context(), srvor.ChatRequest{
		Model: "qwen3.8-27b",
		Messages: []srvor.ChatMessage{
			{
				Role:    "system",
				Content: "你是资深音乐制作人与 YuE2-3B 风格提示词专家。你的唯一任务是将用户输入的曲风定调整理为结构清晰、适合音乐生成模型的风格标签与配器描述（包含流派、节奏 BPM、主奏乐器、人声质感、混音空间感）。严禁生成、改写或输出任何歌词内容，仅直接返回整理后的曲风定调文本。",
			},
			{Role: "user", Content: userPrompt},
		},
		Temperature: &temp,
		MaxTokens:   512,
	}, false)
	if err != nil {
		common.Error(w, http.StatusBadGateway, common.CodeUpstream, "调用 Qwen3.8 整理曲风失败: "+err.Error())
		return
	}
	polished := origStyle
	if len(resp.Choices) > 0 && strings.TrimSpace(resp.Choices[0].Message.Content) != "" {
		polished = strings.TrimSpace(resp.Choices[0].Message.Content)
	}
	common.OK(w, map[string]any{
		"original_style":   origStyle,
		"polished_style":   polished,
		"lyrics_untouched": true,
		"preview_only":     true,
	})
}

// handleMusicTranscribe POST /music/transcribe：对接 :29109/v1/music/transcribe (SheetSage2) 扒谱返回和弦与旋律 ABC 乐谱。
func (h *Handler) handleMusicTranscribe(w http.ResponseWriter, r *http.Request) {
	claims, ok := requireClaims(w, r)
	if !ok {
		return
	}
	var filename, audioAssetID string
	var melodyOnly bool
	var audioBytes []byte

	if isMultipart(r) {
		fn, data, found, err := readUploadedFile(r, []string{"audio", "file", "song"}, maxAudioBytes)
		if err != nil {
			status, code := http.StatusBadRequest, common.CodeBadRequest
			if isPayloadTooLargeErr(err) {
				status, code = http.StatusRequestEntityTooLarge, common.CodePayloadTooBig
			}
			common.Error(w, status, code, err.Error())
			return
		}
		if found {
			filename, audioBytes = fn, data
		}
		audioAssetID = strings.TrimSpace(r.FormValue("audio_asset_id"))
		melodyOnly = strings.EqualFold(strings.TrimSpace(r.FormValue("melody_only")), "true")
	} else {
		var req struct {
			AudioAssetID string `json:"audio_asset_id"`
			MelodyOnly   bool   `json:"melody_only"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求体 JSON 格式非法")
			return
		}
		audioAssetID, melodyOnly = strings.TrimSpace(req.AudioAssetID), req.MelodyOnly
	}

	if len(audioBytes) == 0 && audioAssetID != "" {
		a, err := h.loadAsset(r.Context(), claims.WorkspaceID, audioAssetID)
		if err != nil {
			common.Error(w, http.StatusNotFound, common.CodeNotFound, err.Error())
			return
		}
		b, err := os.ReadFile(a.AbsPath)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, "读取待扒谱音频失败")
			return
		}
		filename, audioBytes = a.Filename, b
	}
	if len(audioBytes) == 0 {
		common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请上传音频文件或提供 audio_asset_id")
		return
	}

	res, err := h.d.SRVOR.TranscribeMusic(r.Context(), srvor.FilePart{Filename: filename, Data: audioBytes}, melodyOnly)
	if err != nil {
		common.Error(w, http.StatusBadGateway, common.CodeUpstream, "SheetSage2 音频扒谱失败: "+err.Error())
		return
	}
	common.OK(w, map[string]any{
		"engine":      "SheetSage2",
		"melody_only": melodyOnly,
		"abc":         res["abc"],
		"chords":      res["chords"],
		"melody":      res["melody"],
		"result":      res,
	})
}

// handleMusicBackendStatus GET /music/backend-status：调 :29109/healthz 与 /v1/music/status，按角色返回脱敏摘要或完整详情。
func (h *Handler) handleMusicBackendStatus(w http.ResponseWriter, r *http.Request) {
	claims, ok := requireClaims(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	health := h.fetchMusicHealthz(ctx)
	statusMap, statusErr := map[string]any{}, error(nil)
	if h.d != nil && h.d.SRVOR != nil {
		statusMap, statusErr = h.d.SRVOR.MusicStatus(ctx)
	}
	online := (health != nil && health["ok"] == true) || statusErr == nil
	runningCount := toInt(statusMap["running_count"])
	queuedCount := toInt(statusMap["queued_count"])
	busy := runningCount > 0 || queuedCount > 0

	summary := "音乐创作引擎就绪（空闲）"
	if !online {
		summary = "音乐创作引擎暂不可达，请稍后重试"
	} else if busy {
		summary = fmt.Sprintf("音乐引擎运行中：当前 %d 个生成中，%d 个排队中", runningCount, queuedCount)
	}

	// 普通用户返回脱敏队列摘要，严禁暴露底层设备号或内部节点详情
	if !strings.EqualFold(claims.Role, "admin") {
		common.OK(w, map[string]any{
			"online":        online,
			"busy":          busy,
			"running_count": runningCount,
			"queued_count":  queuedCount,
			"summary":       summary,
			"role_view":     "creator_sanitized",
		})
		return
	}

	// 管理员返回完整设备与模型加载状态及队列详情
	common.OK(w, map[string]any{
		"online":        online,
		"busy":          busy,
		"running_count": runningCount,
		"queued_count":  queuedCount,
		"summary":       summary,
		"role_view":     "admin_detail",
		"healthz":       health,
		"queue_detail":  statusMap,
	})
}

func (h *Handler) fetchMusicHealthz(ctx context.Context) map[string]any {
	if h.d == nil || h.d.Config == nil || strings.TrimSpace(h.d.Config.SRVOR.MusicURL) == "" {
		return nil
	}
	u := strings.TrimRight(h.d.Config.SRVOR.MusicURL, "/") + "/healthz"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil
	}
	resp, err := h.extHTTP.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var out map[string]any
	if json.Unmarshal(raw, &out) != nil {
		return nil
	}
	return out
}
