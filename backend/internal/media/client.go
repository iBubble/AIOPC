package media

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Client 为 Python 媒体侧车 (127.0.0.1:29131) 的强类型客户端，统一附加 X-Internal-Token。
type Client struct {
	baseURL       string
	internalToken string
	httpClient    *http.Client
}

// NewClient 初始化媒体侧车客户端。
func NewClient(baseURL, internalToken string) *Client {
	return &Client{
		baseURL:       strings.TrimRight(baseURL, "/"),
		internalToken: internalToken,
		httpClient: &http.Client{
			Timeout: 30 * time.Minute, // 支持 4K 超分与长视频动效渲染
		},
	}
}

// Healthz 免鉴权探活媒体侧车。
func (c *Client) Healthz(ctx context.Context) (map[string]any, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/healthz", nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return out, nil
}

// CallJSON 通用调用 /internal/v1/* JSON 接口并自动附加 X-Internal-Token。
func (c *Client) CallJSON(ctx context.Context, path string, payload any, out any) error {
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("序列化媒体请求失败: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(bodyBytes))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Internal-Token", c.internalToken)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("请求媒体侧车 %s 失败: %w", path, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16*1024*1024))
	if err != nil {
		return err
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("媒体侧车 %s 返回错误 %d: %s", path, resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("解析媒体侧车响应失败: %w", err)
		}
	}
	return nil
}

// Probe 提取视频/音频/图片元数据。
func (c *Client) Probe(ctx context.Context, inputPath string) (map[string]any, error) {
	var out map[string]any
	err := c.CallJSON(ctx, "/internal/v1/probe", map[string]any{"input_path": inputPath}, &out)
	return out, err
}

// Thumbnail 抽取视频/图片缩略图。
func (c *Client) Thumbnail(ctx context.Context, inputPath, outputPath string, timeSec float64, maxSide int) (map[string]any, error) {
	var out map[string]any
	err := c.CallJSON(ctx, "/internal/v1/thumbnail", map[string]any{
		"input_path": inputPath, "output_path": outputPath, "time_sec": timeSec, "max_side": maxSide,
	}, &out)
	return out, err
}

// ExtractFrames 关键帧抽帧或 6/9/18/25 宫格拆格。
func (c *Client) ExtractFrames(ctx context.Context, req map[string]any) (map[string]any, error) {
	var out map[string]any
	return out, c.CallJSON(ctx, "/internal/v1/frames", req, &out)
}

// SceneDetect 换镜切点检测。
func (c *Client) SceneDetect(ctx context.Context, inputPath string, threshold float64) (map[string]any, error) {
	var out map[string]any
	return out, c.CallJSON(ctx, "/internal/v1/scene-detect", map[string]any{
		"input_path": inputPath, "threshold": threshold,
	}, &out)
}

// Upscale 视频 720P/1080P/4K 画质增强。
func (c *Client) Upscale(ctx context.Context, req map[string]any) (map[string]any, error) {
	var out map[string]any
	return out, c.CallJSON(ctx, "/internal/v1/upscale", req, &out)
}

// SegmentAudio 长音频分段切分。
func (c *Client) SegmentAudio(ctx context.Context, req map[string]any) (map[string]any, error) {
	var out map[string]any
	return out, c.CallJSON(ctx, "/internal/v1/audio/segment", req, &out)
}

// ConcatVideo 多段数字人拼接或不露脸音画对齐。
func (c *Client) ConcatVideo(ctx context.Context, req map[string]any) (map[string]any, error) {
	var out map[string]any
	return out, c.CallJSON(ctx, "/internal/v1/video/concat", req, &out)
}

// RenderTemplate 数据驱动口播动效模板渲染。
func (c *Client) RenderTemplate(ctx context.Context, req map[string]any) (map[string]any, error) {
	var out map[string]any
	return out, c.CallJSON(ctx, "/internal/v1/template/render", req, &out)
}

// ExportJianying 导出标准化剪映专业版草稿 ZIP。
func (c *Client) ExportJianying(ctx context.Context, req map[string]any) (map[string]any, error) {
	var out map[string]any
	return out, c.CallJSON(ctx, "/internal/v1/export/jianying", req, &out)
}

// ExportOTIO 导出标准 OpenTimelineIO (.otio) 文件。
func (c *Client) ExportOTIO(ctx context.Context, req map[string]any) (map[string]any, error) {
	var out map[string]any
	return out, c.CallJSON(ctx, "/internal/v1/export/otio", req, &out)
}

// GridSplit 宫格分镜高级拆格（支持 0~0.30 上下说明条裁边及左上角圆形镜号平滑擦除）。
func (c *Client) GridSplit(ctx context.Context, req map[string]any) (map[string]any, error) {
	var out map[string]any
	return out, c.CallJSON(ctx, "/internal/v1/media/grid-split", req, &out)
}

// InpaintPrepare 局部重绘预处理：校验 PNG Alpha 遮罩并擦除遮罩区域供局部重绘模型使用。
func (c *Client) InpaintPrepare(ctx context.Context, req map[string]any) (map[string]any, error) {
	var out map[string]any
	return out, c.CallJSON(ctx, "/internal/v1/media/inpaint-prepare", req, &out)
}

// InpaintComposite 局部重绘羽化合成与低变化(low_change) MAD 拦截。
func (c *Client) InpaintComposite(ctx context.Context, req map[string]any) (map[string]any, error) {
	var out map[string]any
	return out, c.CallJSON(ctx, "/internal/v1/media/inpaint-composite", req, &out)
}

// EcommerceLongImage 纯 CPU 排版拼合 1080xauto 微信暗金/小红书暖粉电商真超长图。
func (c *Client) EcommerceLongImage(ctx context.Context, req map[string]any) (map[string]any, error) {
	var out map[string]any
	return out, c.CallJSON(ctx, "/internal/v1/media/ecommerce-long-image", req, &out)
}

// EcommerceDeliveryPad 纯 CPU 将 3:4 电商交付图高斯模糊无裁剪延展为 1080x1440 PNG。
func (c *Client) EcommerceDeliveryPad(ctx context.Context, req map[string]any) (map[string]any, error) {
	var out map[string]any
	return out, c.CallJSON(ctx, "/internal/v1/media/ecommerce-delivery-pad", req, &out)
}
