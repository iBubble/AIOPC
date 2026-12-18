package handlers_admin

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ai-opc/opc-server/internal/config"
)

// resSrvorNodeItem 对齐前端 SrvorNodeItem 接口，只读展示本机 SRVOR 节点在线状态与模型名。
type resSrvorNodeItem struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Port       int    `json:"port"`
	Endpoint   string `json:"endpoint"`
	Role       string `json:"role"`
	Category   string `json:"category"`
	Online     bool   `json:"online"`
	LatencyMs  int64  `json:"latency_ms"`
	Status     string `json:"status"`
	ModelName  string `json:"model_name"`
	NPUIndices []int  `json:"npu_indices"`
	Note       string `json:"note,omitempty"`
}

type resSrvorTargetDef struct {
	id, name, role, cat, model, baseURL, probePath string
	npus                                           []int
}

func resExtractPort(rawURL string) int {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return 0
	}
	if p := u.Port(); p != "" {
		n, _ := strconv.Atoi(p)
		return n
	}
	return 0
}

func resProbeSRVORNodes(ctx context.Context, cfg *config.SRVORConfig) []resSrvorNodeItem {
	if cfg == nil {
		return []resSrvorNodeItem{}
	}
	avatarBase := strings.TrimRight(strings.TrimSpace(cfg.AvatarEngineURL), "/")
	if avatarBase == "" {
		avatarBase = "http://127.0.0.1:29132"
	}
	defs := []resSrvorTargetDef{
		{"gateway", "本地 SRVOR 统一网关", "全模态推理入口网关", "gateway", "srvor-gateway", cfg.GatewayURL, "/healthz", []int{}},
		{"llm_qwen", "Qwen3.8-27B 通用大模型", "超级智能体 / 客服 / 导演", "llm", "qwen3.8-27b", cfg.LLMURL, "/v1/models", []int{4}},
		{"llm_deepseek", "DeepSeek-R1-70B 推理大模型", "深度思考 / 复杂推理", "llm", "deepseek-r1-distill-llama-70b", cfg.DeepSeekURL, "/v1/models", []int{0, 1}},
		{"t2i_zimage", "Z-Image-Turbo 文生图", "极速文生图引擎", "image", "Z-Image-Turbo", cfg.T2IURL, "/v1/models", []int{2}},
		{"i2i_qwen", "Qwen-Image-Edit-2511", "多图参考编辑与 2K 超分", "image", "Qwen-Image-Edit-2511", cfg.I2IURL, "/v1/models", []int{5}},
		{"h3_image", "H3 图像参考加速节点", "视频参考首帧图像节点", "image", "H3-Image", cfg.H3ImageURL, "/healthz", []int{}},
		{"video_h3", "MiniMax-H3 视频引擎", "音画同步视频生成", "video", "MiniMax-H3", cfg.VideoURL, "/v1/models", []int{6, 7}},
		{"music_yue2", "YuE2-3B AI 音乐创作", "歌曲生成与扒谱", "audio", "YuE2-3B", cfg.MusicURL, "/healthz", []int{3}},
		{"voiceclone", "VoiceClone 声音克隆", "方言合成与声纹克隆", "audio", "srvor-voiceclone", cfg.VoiceCloneURL, "/healthz", []int{3}},
		{"cosyvoice3", "CosyVoice3 方言语音", "19 种方言语音合成", "audio", "CosyVoice3", cfg.CosyVoiceURL, "/healthz", []int{3}},
		{"subtitle", "Faster-Whisper / WhiteModel", "ASR 字幕与白模提取", "clip", "srvor-subtitle", cfg.SubtitleURL, "/healthz", []int{}},
		{"lipsync", "MuseTalk / Ditto 口型同步", "数字人口型对齐引擎", "avatar", "Ditto/MuseTalk", cfg.LipsyncURL, "/health", []int{3}},
		{"avatar_engine", "Wan2.2-S2V-14B 全身数字人", "全身动作与 6DoF 数字人", "avatar", "Wan2.2-S2V-14B", avatarBase, "/healthz", []int{}},
	}
	probeCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	cli := &http.Client{Timeout: 2 * time.Second}
	out := make([]resSrvorNodeItem, len(defs))
	var wg sync.WaitGroup
	for idx, def := range defs {
		wg.Add(1)
		go func(i int, d resSrvorTargetDef) {
			defer wg.Done()
			base := strings.TrimRight(strings.TrimSpace(d.baseURL), "/")
			item := resSrvorNodeItem{
				ID: d.id, Name: d.name, Port: resExtractPort(base), Endpoint: base,
				Role: d.role, Category: d.cat, Status: "offline", ModelName: d.model, NPUIndices: d.npus,
			}
			if base == "" {
				item.Note = "未配置节点地址"
				out[i] = item
				return
			}
			start := time.Now()
			req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, base+d.probePath, nil)
			if err != nil {
				item.Note = err.Error()
				out[i] = item
				return
			}
			resp, err := cli.Do(req)
			item.LatencyMs = time.Since(start).Milliseconds()
			if err != nil {
				item.Note = err.Error()
				out[i] = item
				return
			}
			defer resp.Body.Close()
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				item.Online = true
				item.Status = "online"
				if d.probePath == "/v1/models" {
					if raw, rErr := io.ReadAll(io.LimitReader(resp.Body, 256*1024)); rErr == nil {
						var parsed struct {
							Data []struct {
								ID string `json:"id"`
							} `json:"data"`
						}
						if json.Unmarshal(raw, &parsed) == nil && len(parsed.Data) > 0 && parsed.Data[0].ID != "" {
							item.ModelName = parsed.Data[0].ID
						}
					}
				}
			} else {
				item.Note = "HTTP " + strconv.Itoa(resp.StatusCode)
			}
			out[i] = item
		}(idx, def)
	}
	wg.Wait()
	return out
}
