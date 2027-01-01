package media

import (
	"context"
	"fmt"
)

// WhiteModelRequest 定义 /internal/v1/white-model（粘土白模/人体动作序列）请求体。
type WhiteModelRequest struct {
	InputPath          string  `json:"input_path"`
	OutputPath         string  `json:"output_path"`
	Mode               string  `json:"mode,omitempty"`
	MaxWidth           int     `json:"max_width,omitempty"`
	FPS                float64 `json:"fps,omitempty"`
	Stride             int     `json:"stride,omitempty"`
	Duration           float64 `json:"duration,omitempty"`
	EnableRMBG         bool    `json:"enable_rmbg"`
	UseSRVOR           *bool   `json:"use_srvor,omitempty"`
	PreferCPU          bool    `json:"prefer_cpu,omitempty"`
	RmbgEndpoint       string  `json:"rmbg_endpoint,omitempty"`
	SubtitleEndpoint   string  `json:"subtitle_endpoint,omitempty"`
	WhitemodelEndpoint string  `json:"whitemodel_endpoint,omitempty"`
	ClayContrast       float64 `json:"clay_contrast,omitempty"`
	AOStrength         float64 `json:"ao_strength,omitempty"`
	KeepAudio          bool    `json:"keep_audio,omitempty"`
	CRF                int     `json:"crf,omitempty"`
}

// DepthExtractRequest 定义 /internal/v1/depth（时序深度图）请求体。
type DepthExtractRequest struct {
	InputPath          string  `json:"input_path"`
	OutputPath         string  `json:"output_path"`
	MaxWidth           int     `json:"max_width,omitempty"`
	FPS                float64 `json:"fps,omitempty"`
	Stride             int     `json:"stride,omitempty"`
	EnableRMBG         bool    `json:"enable_rmbg"`
	UseSRVOR           *bool   `json:"use_srvor,omitempty"`
	PreferCPU          bool    `json:"prefer_cpu,omitempty"`
	RmbgEndpoint       string  `json:"rmbg_endpoint,omitempty"`
	SubtitleEndpoint   string  `json:"subtitle_endpoint,omitempty"`
	WhitemodelEndpoint string  `json:"whitemodel_endpoint,omitempty"`
	CRF                int     `json:"crf,omitempty"`
}

// VideoDownloadURLRequest 定义 /internal/v1/video/download-url（yt-dlp 安全下载）请求体。
type VideoDownloadURLRequest struct {
	URL              string `json:"url"`
	OutputPath       string `json:"output_path,omitempty"`
	OutputDir        string `json:"output_dir,omitempty"`
	Filename         string `json:"filename,omitempty"`
	MaxDurationSec   int    `json:"max_duration_sec,omitempty"`
	MaxSizeMB        int    `json:"max_size_mb,omitempty"`
	TimeoutSec       int    `json:"timeout_sec,omitempty"`
	FormatPreference string `json:"format_preference,omitempty"`
}

// EditRenderRangeSpec 定义单候选切片内的多区间片段参数。
type EditRenderRangeSpec struct {
	ID          string  `json:"id,omitempty"`
	InputPath   string  `json:"input_path,omitempty"`
	StartSec    float64 `json:"start_sec"`
	EndSec      float64 `json:"end_sec"`
	FramingMode string  `json:"framing_mode,omitempty"`
	CropMode    string  `json:"crop_mode,omitempty"`
	Volume      float64 `json:"volume,omitempty"`
	Label       string  `json:"label,omitempty"`
}

// EditRenderClipSpec 定义 /internal/v1/video/edit-render 单个片段渲染入参。
type EditRenderClipSpec struct {
	InputPath     string                `json:"input_path"`
	StartSec      float64               `json:"start_sec"`
	EndSec        float64               `json:"end_sec"`
	CropMode      string                `json:"crop_mode"`
	FramingMode   string                `json:"framing_mode,omitempty"`
	FaceTrackMeta map[string]any        `json:"face_track_meta,omitempty"`
	Ranges        []EditRenderRangeSpec `json:"ranges,omitempty"`
	Volume        float64               `json:"volume"`
	Speed         float64               `json:"speed,omitempty"`
	Subtitles     []map[string]any      `json:"subtitles"`
}

// EditRenderRequest 定义 /internal/v1/video/edit-render 整工程渲染入参。
type EditRenderRequest struct {
	Clips       []EditRenderClipSpec `json:"clips"`
	OutputPath  string               `json:"output_path"`
	Width       int                  `json:"width,omitempty"`
	Height      int                  `json:"height,omitempty"`
	AspectRatio string               `json:"aspect_ratio,omitempty"`
	FPS         float64              `json:"fps,omitempty"`
	Volume      float64              `json:"volume,omitempty"`
	Denoise     bool                 `json:"denoise"`
	Loudnorm    bool                 `json:"loudnorm"`
	Subtitles   []map[string]any     `json:"subtitles,omitempty"`
	BGMPath     string               `json:"bgm_path,omitempty"`
	BGMVolume   float64              `json:"bgm_volume,omitempty"`
	CRF         int                  `json:"crf,omitempty"`
}

// TimelineClipV2 定义剪映 / OTIO v2 多轨时间线片段结构。
type TimelineClipV2 struct {
	ID               string           `json:"id,omitempty"`
	Name             string           `json:"name"`
	MediaPath        string           `json:"media_path"`
	TrackType        string           `json:"track_type"`
	TrackIndex       int              `json:"track_index,omitempty"`
	SourceInSec      float64          `json:"source_in_sec"`
	DurationSec      float64          `json:"duration_sec"`
	TimelineStartSec float64          `json:"timeline_start_sec"`
	Volume           float64          `json:"volume"`
	Speed            float64          `json:"speed,omitempty"`
	FramingMode      string           `json:"framing_mode,omitempty"`
	Keyframes        []map[string]any `json:"keyframes,omitempty"`
	Metadata         map[string]any   `json:"metadata,omitempty"`
}

// JianyingExportV2Request 定义 /internal/v1/export/jianying 请求体。
type JianyingExportV2Request struct {
	ProjectName   string           `json:"project_name"`
	OutputZipPath string           `json:"output_zip_path"`
	Width         int              `json:"width"`
	Height        int              `json:"height"`
	FPS           float64          `json:"fps"`
	Clips         []TimelineClipV2 `json:"clips"`
	Subtitles     []map[string]any `json:"subtitles"`
	BundleMedia   bool             `json:"bundle_media"`
	StrictBundle  bool             `json:"strict_bundle,omitempty"`
	Metadata      map[string]any   `json:"metadata,omitempty"`
}

// OTIOExportV2Request 定义 /internal/v1/export/otio 请求体。
type OTIOExportV2Request struct {
	ProjectName string           `json:"project_name"`
	OutputPath  string           `json:"output_path"`
	FPS         float64          `json:"fps"`
	Clips       []TimelineClipV2 `json:"clips"`
	Subtitles   []map[string]any `json:"subtitles"`
	Markers     []map[string]any `json:"markers,omitempty"`
	Metadata    map[string]any   `json:"metadata,omitempty"`
}

func (c *Client) ensureInitialized() error {
	if c == nil {
		return fmt.Errorf("媒体侧车客户端未初始化")
	}
	return nil
}

// GenerateWhiteModel 调用 /internal/v1/white-model 生成粘土白模/动作引导视频。
func (c *Client) GenerateWhiteModel(ctx context.Context, req WhiteModelRequest) (map[string]any, error) {
	if err := c.ensureInitialized(); err != nil {
		return nil, err
	}
	var out map[string]any
	return out, c.CallJSON(ctx, "/internal/v1/white-model", req, &out)
}

// ExtractDepth 调用 /internal/v1/depth 生成时序深度图视频。
func (c *Client) ExtractDepth(ctx context.Context, req DepthExtractRequest) (map[string]any, error) {
	if err := c.ensureInitialized(); err != nil {
		return nil, err
	}
	var out map[string]any
	return out, c.CallJSON(ctx, "/internal/v1/depth", req, &out)
}

// DownloadVideoURL 调用 /internal/v1/video/download-url 使用 yt-dlp 安全下载公网视频。
func (c *Client) DownloadVideoURL(ctx context.Context, req VideoDownloadURLRequest) (map[string]any, error) {
	if err := c.ensureInitialized(); err != nil {
		return nil, err
	}
	var out map[string]any
	return out, c.CallJSON(ctx, "/internal/v1/video/download-url", req, &out)
}

// EditRender 调用 /internal/v1/video/edit-render 执行多区间精确裁剪、构图跟随与字幕烧录成片。
func (c *Client) EditRender(ctx context.Context, req EditRenderRequest) (map[string]any, error) {
	if err := c.ensureInitialized(); err != nil {
		return nil, err
	}
	var out map[string]any
	return out, c.CallJSON(ctx, "/internal/v1/video/edit-render", req, &out)
}

// ExportJianyingV2 调用 /internal/v1/export/jianying 导出剪映专业版草稿 ZIP（支持 bundle_media 与多轨）。
func (c *Client) ExportJianyingV2(ctx context.Context, req JianyingExportV2Request) (map[string]any, error) {
	if err := c.ensureInitialized(); err != nil {
		return nil, err
	}
	var out map[string]any
	return out, c.CallJSON(ctx, "/internal/v1/export/jianying", req, &out)
}

// ExportOTIOV2 调用 /internal/v1/export/otio 导出标准化多轨 OpenTimelineIO (.otio) 文件。
func (c *Client) ExportOTIOV2(ctx context.Context, req OTIOExportV2Request) (map[string]any, error) {
	if err := c.ensureInitialized(); err != nil {
		return nil, err
	}
	var out map[string]any
	return out, c.CallJSON(ctx, "/internal/v1/export/otio", req, &out)
}

// ExtractDocumentText 调用 /internal/v1/doc/extract-text 安全提取文档纯文本。
func (c *Client) ExtractDocumentText(ctx context.Context, inputPath string, maxChars int) (map[string]any, error) {
	if err := c.ensureInitialized(); err != nil {
		return nil, err
	}
	if maxChars <= 0 {
		maxChars = 24000
	}
	var out map[string]any
	return out, c.CallJSON(ctx, "/internal/v1/doc/extract-text", map[string]any{
		"input_path": inputPath,
		"max_chars":  maxChars,
	}, &out)
}

// TailClipExtractRequest 定义 /internal/v1/video/extract-tail-clip（V3 动态尾片惯性接力裁切）请求体。
type TailClipExtractRequest struct {
	InputPath  string  `json:"input_path"`
	OutputPath string  `json:"output_path"`
	TailSec    float64 `json:"tail_sec,omitempty"`
	KeepAudio  bool    `json:"keep_audio"`
	MaxSizeMB  float64 `json:"max_size_mb,omitempty"`
}

// ExtractTailClip 调用 /internal/v1/video/extract-tail-clip 截取视频末尾 1.0s–1.5s MP4 片段（< 5MB）。
func (c *Client) ExtractTailClip(ctx context.Context, req TailClipExtractRequest) (map[string]any, error) {
	if err := c.ensureInitialized(); err != nil {
		return nil, err
	}
	var out map[string]any
	return out, c.CallJSON(ctx, "/internal/v1/video/extract-tail-clip", req, &out)
}

// AudioSyncOffset 调用 /internal/v1/audio/sync-offset 计算多机位音频相对偏移毫秒数。
func (c *Client) AudioSyncOffset(ctx context.Context, referencePath, targetPath string, maxAnalyzeSec, maxOffsetSec float64) (map[string]any, error) {
	if err := c.ensureInitialized(); err != nil {
		return nil, err
	}
	payload := map[string]any{
		"reference_path": referencePath,
		"target_path":    targetPath,
	}
	if maxAnalyzeSec > 0 {
		payload["max_analyze_sec"] = maxAnalyzeSec
	}
	if maxOffsetSec > 0 {
		payload["max_offset_sec"] = maxOffsetSec
	}
	var out map[string]any
	return out, c.CallJSON(ctx, "/internal/v1/audio/sync-offset", payload, &out)
}
