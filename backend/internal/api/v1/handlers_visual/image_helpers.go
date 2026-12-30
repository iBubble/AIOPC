package handlers_visual

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/srvor"
)

func generateSingleImage(
	ctx context.Context, d *common.Deps, prompt, size, channel string,
	seed *int64, loraCfg *srvor.LoRAConfig, extProv *srvor.ExternalProvider,
) ([]byte, error) {
	switch channel {
	case "h3_image_4k":
		resp, err := d.SRVOR.GenerateH3Image4K(ctx, prompt, size, seed)
		if err != nil {
			return nil, err
		}
		return extractFirstImageBytes(ctx, resp)
	case "image_std", "image_26":
		return callExternalSyncImage(ctx, d, extProv, prompt, size)
	case "image_async":
		return callExternalAsyncImage(ctx, d, extProv, prompt, size)
	default:
		// 默认直连 Z-Image-Turbo，强制显式 9 步与 0.0 引导以防退化至 50 步
		resp, err := d.SRVOR.GenerateZImage(ctx, srvor.ZImageRequest{
			Model:             "Z-Image-Turbo",
			Prompt:            prompt,
			N:                 1,
			Size:              size,
			NumInferenceSteps: 9,
			GuidanceScale:     0.0,
			Seed:              seed,
			ResponseFormat:    "b64_json",
			OutputFormat:      "png",
			LoRA:              loraCfg,
		})
		if err != nil {
			return nil, err
		}
		return extractFirstImageBytes(ctx, resp)
	}
}

func extractFirstImageBytes(ctx context.Context, resp *srvor.ImageGenResponse) ([]byte, error) {
	if resp == nil || len(resp.Data) == 0 {
		return nil, errors.New("图像模型未返回任何图片数据")
	}
	item := resp.Data[0]
	if item.B64JSON != "" {
		return decodeBase64Payload(item.B64JSON)
	}
	if item.URL != "" {
		return downloadRemoteBytes(ctx, item.URL, 64*1024*1024)
	}
	return nil, errors.New("图像响应缺少 b64_json 与 url")
}

func callExternalSyncImage(ctx context.Context, d *common.Deps, prov *srvor.ExternalProvider, prompt, size string) ([]byte, error) {
	return callExternalImageWithRefs(ctx, d, prov, "image_std", prompt, size, nil)
}

func callExternalImageWithRefs(ctx context.Context, d *common.Deps, prov *srvor.ExternalProvider, channel, prompt, size string, refs []srvor.FilePart) ([]byte, error) {
	return callExternalImageWithMask(ctx, d, prov, channel, prompt, size, refs, nil)
}

func callExternalImageWithMask(ctx context.Context, d *common.Deps, prov *srvor.ExternalProvider, channel, prompt, size string, refs []srvor.FilePart, maskBytes []byte) ([]byte, error) {
	if channel == "image_async" && len(maskBytes) > 0 {
		return nil, errors.New("当前异步图片渠道未接入蒙版字段，请选择同步图片服务或使用本机 Qwen-Image-Edit")
	}
	if channel == "image_async" && len(refs) == 0 {
		return callExternalAsyncImage(ctx, d, prov, prompt, size)
	}
	modelID := prov.ModelID
	if modelID == "" {
		modelID = "gpt-image-2.6-flare"
	}
	if size == "" || size == "auto" {
		size = "1024x1024"
	}
	if strings.HasPrefix(strings.ToLower(modelID), "gpt-image") {
		if size == "1344x768" {
			size = "1536x1024"
		} else if size == "768x1344" {
			size = "1024x1536"
		}
	}
	// 有参考图或局部 Mask 时，对齐 OpenAI 标准 multipart/form-data 发送至 /images/edits（透传 image[] 与 mask）
	if len(refs) > 0 || len(maskBytes) > 0 {
		return callExternalEditsMultipart(ctx, prov, modelID, prompt, size, refs, maskBytes)
	}
	endpoint := strings.TrimRight(prov.BaseURL, "/")
	if !strings.HasSuffix(endpoint, "/images/generations") && !strings.HasSuffix(endpoint, "/images/edits") {
		if strings.HasSuffix(endpoint, "/v1") {
			endpoint += "/images/generations"
		} else {
			endpoint += "/v1/images/generations"
		}
	}
	body := map[string]any{
		"model": modelID, "prompt": prompt, "n": 1, "size": size, "response_format": "b64_json",
	}
	out, err := d.SRVOR.ExternalJSONCall(ctx, http.MethodPost, endpoint, prov.APIKey, nil, body)
	if err != nil {
		return nil, err
	}
	return extractBytesFromGenericMap(ctx, out)
}

func resolveExternalEditsURL(baseURL string) string {
	ep := strings.TrimRight(baseURL, "/")
	if strings.HasSuffix(ep, "/images/generations") {
		return strings.TrimSuffix(ep, "/images/generations") + "/images/edits"
	}
	if strings.HasSuffix(ep, "/images/edits") {
		return ep
	}
	if strings.HasSuffix(ep, "/v1") {
		return ep + "/images/edits"
	}
	return ep + "/v1/images/edits"
}

func writeMultipartImageField(mw *multipart.Writer, fieldName, filename, contentType string, data []byte) error {
	h := make(textproto.MIMEHeader)
	escName := strings.NewReplacer("\\", "\\\\", `"`, `\"`).Replace(filename)
	h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="%s"; filename="%s"`, fieldName, escName))
	h.Set("Content-Type", contentType)
	part, err := mw.CreatePart(h)
	if err != nil {
		return err
	}
	_, err = part.Write(data)
	return err
}

func callExternalEditsMultipart(ctx context.Context, prov *srvor.ExternalProvider, modelID, prompt, size string, refs []srvor.FilePart, maskBytes []byte) ([]byte, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("model", modelID)
	_ = mw.WriteField("prompt", prompt)
	_ = mw.WriteField("n", "1")
	_ = mw.WriteField("size", size)
	_ = mw.WriteField("response_format", "b64_json")

	for i, ref := range refs {
		if len(ref.Data) == 0 {
			continue
		}
		ct := http.DetectContentType(ref.Data)
		ext := "png"
		if ct == "image/jpeg" {
			ext = "jpg"
		} else if ct == "image/webp" {
			ext = "webp"
		} else {
			ct = "image/png"
		}
		fname := fmt.Sprintf("reference-%d.%s", i+1, ext)
		if err := writeMultipartImageField(mw, "image[]", fname, ct, ref.Data); err != nil {
			return nil, err
		}
	}
	if len(maskBytes) > 0 {
		if err := writeMultipartImageField(mw, "mask", "edit-mask.png", "image/png", maskBytes); err != nil {
			return nil, err
		}
	}
	if err := mw.Close(); err != nil {
		return nil, err
	}

	endpoint := resolveExternalEditsURL(prov.BaseURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(buf.Bytes()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if prov.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+prov.APIKey)
	}
	cli := &http.Client{Timeout: 3 * time.Minute}
	resp, err := cli.Do(req)
	if err != nil {
		return nil, fmt.Errorf("外部图片编辑请求失败: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 32*1024*1024))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("外部图片编辑渠道返回 %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("解析外部图片编辑响应失败: %w", err)
	}
	return extractBytesFromGenericMap(ctx, out)
}

func callExternalAsyncImage(ctx context.Context, d *common.Deps, prov *srvor.ExternalProvider, prompt, size string) ([]byte, error) {
	endpoint := prov.BaseURL
	if !strings.Contains(endpoint, "/images/tasks") {
		if strings.HasSuffix(endpoint, "/v1") {
			endpoint += "/images/tasks"
		} else {
			endpoint += "/v1/images/tasks"
		}
	}
	modelID := prov.ModelID
	if modelID == "" {
		modelID = "gpt-image-2"
	}
	created, err := d.SRVOR.ExternalJSONCall(ctx, http.MethodPost, endpoint, prov.APIKey, nil, map[string]any{
		"model": modelID, "prompt": prompt, "size": size,
	})
	if err != nil {
		return nil, err
	}
	if b, okErr := extractBytesFromGenericMap(ctx, created); okErr == nil && len(b) > 0 {
		return b, nil
	}
	taskID := firstNonEmptyStr(created, "task_id", "id")
	if taskID == "" {
		return nil, errors.New("外部异步生图渠道未返回 task_id")
	}
	pollURL := strings.TrimRight(endpoint, "/") + "/" + taskID
	for attempt := 0; attempt < 90; attempt++ {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(2 * time.Second):
		}
		res, err := d.SRVOR.ExternalJSONCall(ctx, http.MethodGet, pollURL, prov.APIKey, nil, nil)
		if err != nil {
			return nil, err
		}
		st := strings.ToLower(firstNonEmptyStr(res, "status", "state"))
		if st == "failed" || st == "error" || st == "cancelled" {
			return nil, fmt.Errorf("外部异步生图任务失败: %v", res["error"])
		}
		if b, okErr := extractBytesFromGenericMap(ctx, res); okErr == nil && len(b) > 0 {
			return b, nil
		}
	}
	return nil, errors.New("外部异步生图轮询超时")
}

func extractBytesFromGenericMap(ctx context.Context, m map[string]any) ([]byte, error) {
	if dataArr, ok := m["data"].([]any); ok && len(dataArr) > 0 {
		if item, ok := dataArr[0].(map[string]any); ok {
			if b64, _ := item["b64_json"].(string); b64 != "" {
				return decodeBase64Payload(b64)
			}
			if u, _ := item["url"].(string); u != "" {
				return downloadRemoteBytes(ctx, u, 64*1024*1024)
			}
		}
	}
	for _, k := range []string{"image_url", "url", "output_url"} {
		if u, _ := m[k].(string); strings.HasPrefix(u, "http") {
			return downloadRemoteBytes(ctx, u, 64*1024*1024)
		}
	}
	if b64, _ := m["b64_json"].(string); b64 != "" {
		return decodeBase64Payload(b64)
	}
	return nil, errors.New("未在响应中解析到图像数据")
}

func firstNonEmptyStr(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if s, ok := m[k].(string); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

func truncateRunes(s string, maxLen int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= maxLen {
		return string(r)
	}
	return string(r[:maxLen]) + "…"
}

// handleListImageLoRAs 读取 assets/catalog/lora_catalog.json 返回实测 LoRA 目录。
func handleListImageLoRAs(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cat, err := loadLoRACatalog(d)
		if err != nil {
			common.Error(w, http.StatusInternalServerError, common.CodeInternal, err.Error())
			return
		}
		targetFilter := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("target")))
		verifiedOnly := strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("verified")), "true")
		items := make([]loraCatalogRow, 0, len(cat.PeftLoRAs))
		for _, row := range cat.PeftLoRAs {
			if targetFilter != "" && !strings.EqualFold(row.Target, targetFilter) {
				continue
			}
			if verifiedOnly && !row.Verified {
				continue
			}
			items = append(items, row)
		}
		common.OK(w, map[string]any{
			"items":              items,
			"total":              len(items),
			"turbo_accelerators": cat.TurboAccelerators,
			"summary":            cat.Summary,
			"source_grounding":   cat.SourceGrounding,
		})
	}
}
