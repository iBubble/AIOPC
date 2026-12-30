package media

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// TalkingRenderRequest 定义口播 19 套及扩展模板渲染请求，完整透传渲染引擎、动效包、调色板与译中参数。
type TalkingRenderRequest struct {
	TemplateID   string         `json:"template_id"`
	BasePreset   string         `json:"base_preset,omitempty"`
	Renderer     string         `json:"renderer,omitempty"`
	Pack         string         `json:"pack,omitempty"`
	Scene        int            `json:"scene"`
	Palette      map[string]any `json:"palette,omitempty"`
	RenderSpec   map[string]any `json:"render_spec,omitempty"`
	TranslateZH  bool           `json:"translate_zh,omitempty"`
	SourceLang   string         `json:"source_lang,omitempty"`
	Title        string         `json:"title,omitempty"`
	Eyebrow      string         `json:"eyebrow,omitempty"`
	Stages       []string       `json:"stages,omitempty"`
	Points       []any          `json:"points,omitempty"`
	AspectRatio  string         `json:"aspect_ratio,omitempty"`
	VideoPath    string         `json:"video_path,omitempty"`
	ImagePath    string         `json:"image_path,omitempty"`
	AudioPath    string         `json:"audio_path,omitempty"`
	OutputPath   string         `json:"output_path"`
	Width        int            `json:"width,omitempty"`
	Height       int            `json:"height,omitempty"`
	FPS          float64        `json:"fps,omitempty"`
	DurationSec  float64        `json:"duration_sec,omitempty"`
	EnableRMBG   bool           `json:"enable_rmbg"`
	RmbgEndpoint string         `json:"rmbg_endpoint,omitempty"`
	CRF          int            `json:"crf,omitempty"`
	Config       map[string]any `json:"config"`
}

func cloneTalkingConfig(src map[string]any) map[string]any {
	cfg := make(map[string]any, len(src)+8)
	for k, v := range src {
		cfg[k] = v
	}
	if cfg["subtitles"] == nil {
		cfg["subtitles"] = []any{}
	}
	return cfg
}

func buildTalkingPayload(req TalkingRenderRequest, legacy bool) map[string]any {
	cfg := cloneTalkingConfig(req.Config)
	if !legacy {
		if len(req.Palette) > 0 && cfg["palette"] == nil {
			cfg["palette"] = req.Palette
		}
		if len(req.RenderSpec) > 0 && cfg["render_spec"] == nil {
			cfg["render_spec"] = req.RenderSpec
		}
		if req.Renderer != "" && cfg["renderer"] == nil {
			cfg["renderer"] = req.Renderer
		}
		if req.Pack != "" && cfg["pack"] == nil {
			cfg["pack"] = req.Pack
		}
		if cfg["scene"] == nil {
			cfg["scene"] = req.Scene
		}
		if req.TranslateZH && cfg["translate_zh"] == nil {
			cfg["translate_zh"] = true
		}
		if req.SourceLang != "" && cfg["source_lang"] == nil {
			cfg["source_lang"] = req.SourceLang
		}
	}

	tplID := strings.TrimSpace(req.TemplateID)
	if legacy && strings.TrimSpace(req.BasePreset) != "" {
		tplID = strings.TrimSpace(req.BasePreset)
	}
	if tplID == "" {
		tplID = "glass_star_orbit"
	}

	body := map[string]any{
		"template_id": tplID,
		"output_path": req.OutputPath,
		"enable_rmbg": req.EnableRMBG,
		"config":      cfg,
	}
	if req.VideoPath != "" {
		body["video_path"] = req.VideoPath
	}
	if req.ImagePath != "" {
		body["image_path"] = req.ImagePath
	}
	if req.AudioPath != "" {
		body["audio_path"] = req.AudioPath
	}
	if req.Width > 0 {
		body["width"] = req.Width
	}
	if req.Height > 0 {
		body["height"] = req.Height
	}
	if req.FPS > 0 {
		body["fps"] = req.FPS
	}
	if req.DurationSec > 0 {
		body["duration_sec"] = req.DurationSec
	}
	if req.RmbgEndpoint != "" {
		body["rmbg_endpoint"] = req.RmbgEndpoint
	}
	if req.CRF > 0 {
		body["crf"] = req.CRF
	}
	if !legacy {
		if req.BasePreset != "" {
			body["base_preset"] = req.BasePreset
		}
		if req.Renderer != "" {
			body["renderer"] = req.Renderer
		}
		if req.Pack != "" {
			body["pack"] = req.Pack
		}
		body["scene"] = req.Scene
		if len(req.Palette) > 0 {
			body["palette"] = req.Palette
		}
		if len(req.RenderSpec) > 0 {
			body["render_spec"] = req.RenderSpec
		}
		if req.TranslateZH {
			body["translate_zh"] = true
		}
		if req.SourceLang != "" {
			body["source_lang"] = req.SourceLang
		}
		if req.Title != "" {
			body["title"] = req.Title
		}
		if req.Eyebrow != "" {
			body["eyebrow"] = req.Eyebrow
		}
		if len(req.Stages) > 0 {
			body["stages"] = req.Stages
		}
		if len(req.Points) > 0 {
			body["points"] = req.Points
		}
		if req.AspectRatio != "" {
			body["aspect_ratio"] = req.AspectRatio
		}
	}
	return body
}

// RenderTalkingTemplate 调用 /internal/v1/template/render，完整透传 19 套与扩展参数；遇旧版 422 校验则自动回退兼容模式重试。
func (c *Client) RenderTalkingTemplate(ctx context.Context, req TalkingRenderRequest) (map[string]any, error) {
	if c == nil {
		return nil, fmt.Errorf("媒体侧车客户端未初始化")
	}
	var out map[string]any
	err := c.CallJSON(ctx, "/internal/v1/template/render", buildTalkingPayload(req, false), &out)
	if err != nil && strings.Contains(err.Error(), "返回错误 422") && strings.TrimSpace(req.BasePreset) != "" {
		var fallbackOut map[string]any
		if fbErr := c.CallJSON(ctx, "/internal/v1/template/render", buildTalkingPayload(req, true), &fallbackOut); fbErr == nil {
			fallbackOut["legacy_preset_fallback"] = req.BasePreset
			return fallbackOut, nil
		}
	}
	return out, err
}

// FetchTalkingTemplates 查询 media-worker 实时支持的模板清单（带 2s 短超时，不影响主流程）。
func (c *Client) FetchTalkingTemplates(ctx context.Context) ([]map[string]any, error) {
	if c == nil || c.baseURL == "" {
		return nil, fmt.Errorf("媒体侧车地址未配置")
	}
	reqCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, c.baseURL+"/internal/v1/templates", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Internal-Token", c.internalToken)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("模板清单接口返回 %d", resp.StatusCode)
	}
	var body struct {
		Templates []map[string]any `json:"templates"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, err
	}
	return body.Templates, nil
}
