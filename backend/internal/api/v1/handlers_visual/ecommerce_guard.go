package handlers_visual

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/srvor"
)

type ecommerceCopySection struct {
	ID             string `json:"id"`
	Title          string `json:"title"`
	Body           string `json:"body"`
	SourceBound    bool   `json:"sourceBound"`
	ReviewRequired bool   `json:"reviewRequired"`
}

type ecommerceCopyInput struct {
	ProductName         string
	CoreSellingPoints   string
	TargetAudience      string
	ProductIntroduction string
	DetailedDescription string
	Specifications      string
	RawText             string
	PlatformLabel       string
}

type ecommerceCopyDraft struct {
	CopyIntro           string   `json:"copy_intro"`
	CopyDetail          string   `json:"copy_detail"`
	CopySpecs           string   `json:"copy_specs"`
	IntroQuotes         []string `json:"intro_quotes"`
	DetailQuotes        []string `json:"detail_quotes"`
	SpecificationQuotes []string `json:"specification_quotes"`
	SellingPointQuotes  []string `json:"selling_point_quotes"`
	AudienceQuotes      []string `json:"audience_quotes"`
}

var ecommerceCopySectionDefs = []struct {
	ID          string
	Title       string
	SourceBound bool
}{
	{ID: "hero", Title: "首屏商品概览", SourceBound: true},
	{ID: "product-introduction", Title: "产品介绍", SourceBound: true},
	{ID: "core-selling-points", Title: "核心卖点", SourceBound: true},
	{ID: "detailed-description", Title: "详细说明", SourceBound: true},
	{ID: "specifications", Title: "规格参数", SourceBound: true},
	{ID: "audience", Title: "适用说明", SourceBound: true},
	{ID: "visual-matrix", Title: "视觉矩阵", SourceBound: false},
	{ID: "review", Title: "发布前复核", SourceBound: false},
}

var (
	ecomMultiNewlineRe = regexp.MustCompile(`\n{3,}`)
	ecomTrailSpaceRe   = regexp.MustCompile(`[ \t]+\n`)
	ecomCollapseWSRe   = regexp.MustCompile(`\s+`)
	ecomSplitDelimRe   = regexp.MustCompile(`(?:\n+|[；;。]+\s*)`)
	ecomBulletPrefixRe = regexp.MustCompile(`^(?:[•·\-—]\s*|\d{1,2}[.、)]\s*)`)
	ecomClientReqIDRe  = regexp.MustCompile(`^[a-zA-Z0-9_-]{8,100}$`)
)

func normalizeCommerceCopyText(value string, maxRunes int) string {
	s := strings.ReplaceAll(value, "\x00", "")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = ecomTrailSpaceRe.ReplaceAllString(s, "\n")
	s = ecomMultiNewlineRe.ReplaceAllString(s, "\n\n")
	s = strings.TrimSpace(s)
	if maxRunes > 0 && utf8.RuneCountInString(s) > maxRunes {
		return string([]rune(s)[:maxRunes])
	}
	return s
}

func splitCommerceCopyText(value string, maxItems int) []string {
	norm := normalizeCommerceCopyText(value, 6000)
	if norm == "" {
		return nil
	}
	if maxItems <= 0 {
		maxItems = 30
	}
	parts := ecomSplitDelimRe.Split(norm, -1)
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		p = strings.TrimSpace(ecomBulletPrefixRe.ReplaceAllString(p, ""))
		if p != "" {
			out = append(out, p)
			if len(out) >= maxItems {
				break
			}
		}
	}
	return out
}

// groundedCommerceQuotes 原文子串白名单防幻觉校验：仅允许真实存在于 source 中的候选引文通过，避免模型捏造参数或功效。
func groundedCommerceQuotes(candidates []string, source string, fallbackItems []string) ([]string, bool) {
	normSrc := ecomCollapseWSRe.ReplaceAllString(normalizeCommerceCopyText(source, 8000), " ")
	if normSrc == "" {
		return nil, false
	}
	grounded := make([]string, 0, len(candidates))
	seen := make(map[string]struct{}, len(candidates))
	rejected := false
	for _, raw := range candidates {
		cand := ecomCollapseWSRe.ReplaceAllString(normalizeCommerceCopyText(raw, 500), " ")
		if cand == "" {
			continue
		}
		if !strings.Contains(normSrc, cand) {
			rejected = true
			continue
		}
		if _, dup := seen[cand]; dup {
			continue
		}
		seen[cand] = struct{}{}
		grounded = append(grounded, cand)
	}
	if len(grounded) > 0 {
		return grounded, rejected
	}
	return fallbackItems, rejected && len(candidates) > 0
}

func firstNonEmptyCopySource(primary string, fallbacks ...string) string {
	if s := normalizeCommerceCopyText(primary, 8000); s != "" {
		return s
	}
	for _, fb := range fallbacks {
		if s := normalizeCommerceCopyText(fb, 8000); s != "" {
			return s
		}
	}
	return ""
}

func organizeCommerceCopyData(input ecommerceCopyInput, draft *ecommerceCopyDraft, engine string, usedModel, isFallback bool, warnings []string) map[string]any {
	name := normalizeCommerceCopyText(input.ProductName, 120)
	if name == "" {
		name = "未命名商品"
	}
	rawSrc := normalizeCommerceCopyText(input.RawText, 6000)
	sellingSrc := normalizeCommerceCopyText(input.CoreSellingPoints, 3000)
	audSrc := normalizeCommerceCopyText(input.TargetAudience, 1200)
	introSrc := firstNonEmptyCopySource(input.ProductIntroduction, rawSrc, sellingSrc)
	detailSrc := firstNonEmptyCopySource(input.DetailedDescription, sellingSrc, rawSrc)
	specsSrc := normalizeCommerceCopyText(input.Specifications, 6000)
	fullPool := strings.Join([]string{name, rawSrc, sellingSrc, audSrc, introSrc, detailSrc, specsSrc}, "\n")

	pick := func(quotes []string, textAlt, src string, maxItems int) ([]string, bool) {
		cands := quotes
		if len(cands) == 0 && strings.TrimSpace(textAlt) != "" {
			cands = splitCommerceCopyText(textAlt, maxItems)
		}
		return groundedCommerceQuotes(cands, fullPool, splitCommerceCopyText(src, maxItems))
	}

	var qIntro, qDetail, qSpecs, qSelling, qAud []string
	var rejAny bool
	if draft != nil {
		var r1, r2, r3, r4, r5 bool
		qIntro, r1 = pick(draft.IntroQuotes, draft.CopyIntro, introSrc, 30)
		qDetail, r2 = pick(draft.DetailQuotes, draft.CopyDetail, detailSrc, 30)
		qSpecs, r3 = pick(draft.SpecificationQuotes, draft.CopySpecs, specsSrc, 50)
		qSelling, r4 = pick(draft.SellingPointQuotes, "", sellingSrc, 30)
		qAud, r5 = pick(draft.AudienceQuotes, "", audSrc, 20)
		rejAny = r1 || r2 || r3 || r4 || r5
	} else {
		qIntro = splitCommerceCopyText(introSrc, 30)
		qDetail = splitCommerceCopyText(detailSrc, 30)
		qSpecs = splitCommerceCopyText(specsSrc, 50)
		qSelling = splitCommerceCopyText(sellingSrc, 30)
		qAud = splitCommerceCopyText(audSrc, 20)
	}

	introStr := strings.Join(qIntro, "；")
	detailStr := formatBulletLines(qDetail)
	specsStr := formatBulletLines(qSpecs)
	sellingStr := formatBulletLines(qSelling)
	audStr := strings.Join(qAud, "；")
	if specsStr == "" {
		specsStr = fmt.Sprintf("适用平台：%s；目标受众：%s（请核对并补充商品实测规格参数）",
			fallbackStr(input.PlatformLabel, "全平台通用"), fallbackStr(audStr, "大众消费群体"))
	}
	heroLine := name
	if len(qSelling) > 0 {
		heroLine = name + "\n" + qSelling[0]
	} else if len(qIntro) > 0 {
		heroLine = name + "\n" + qIntro[0]
	}
	bodies := map[string]string{
		"hero":                 heroLine,
		"product-introduction": introStr,
		"core-selling-points":  sellingStr,
		"detailed-description": detailStr,
		"specifications":       normalizeCommerceCopyText(strings.Join(qSpecs, "\n"), 6000),
		"audience":             audStr,
		"visual-matrix":        "使用本项目已生成的差异化主图与独立详情模块展示商品；商品外观以用户上传原图为唯一事实来源。",
		"review":               "发布前请人工复核商品名称、文字、规格、功效、认证、价格、包装清单和平台规则。",
	}
	sections := make([]ecommerceCopySection, 0, len(ecommerceCopySectionDefs))
	for _, def := range ecommerceCopySectionDefs {
		revReq := def.ID == "review" || (def.ID == "specifications" && specsSrc == "")
		sections = append(sections, ecommerceCopySection{
			ID: def.ID, Title: def.Title, Body: bodies[def.ID], SourceBound: def.SourceBound, ReviewRequired: revReq,
		})
	}
	warnOut := dedupeStrings(append(warnings, buildCopyMissingWarnings(input.ProductIntroduction, input.DetailedDescription, specsSrc, rejAny)...))
	return map[string]any{
		"schema": "ai-opc.commerce-product-copy/v1", "product_name": name,
		"copy_intro": introStr, "copy_detail": detailStr, "copy_specs": specsStr,
		"product_intro": introStr, "detail_desc": detailStr, "spec_params": specsStr,
		"intro": introStr, "details": detailStr, "specs": specsStr,
		"sections": sections, "engine": engine, "used_local_model": usedModel, "fallback": isFallback,
		"warnings": warnOut,
		"safety": map[string]any{
			"source_bound": true,
			"rule":         "商品事实仅来自用户填写资料；本地模型只允许选择和编排原文子串，未提供的功效、认证与数字参数已拦截不补写。",
		},
	}
}

func formatBulletLines(items []string) string {
	if len(items) == 0 {
		return ""
	}
	lines := make([]string, 0, len(items))
	for _, it := range items {
		lines = append(lines, "• "+it)
	}
	return strings.Join(lines, "\n")
}

func buildCopyMissingWarnings(introSrc, detailSrc, specsSrc string, rejected bool) []string {
	var out []string
	if rejected {
		out = append(out, "已拦截模型未在原始资料中出现的编造引文，回退使用原文子串")
	}
	if strings.TrimSpace(introSrc) == "" {
		out = append(out, "尚未填写产品介绍")
	}
	if strings.TrimSpace(detailSrc) == "" {
		out = append(out, "尚未填写详细说明")
	}
	if strings.TrimSpace(specsSrc) == "" {
		out = append(out, "尚未填写规格参数")
	}
	return out
}

func dedupeStrings(items []string) []string {
	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for _, item := range items {
		t := strings.TrimSpace(item)
		if t == "" {
			continue
		}
		if _, ok := seen[t]; ok {
			continue
		}
		seen[t] = struct{}{}
		out = append(out, t)
	}
	return out
}

func handleEcommerceOrganizeCopy(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		claims, ok := mustClaims(w, r)
		if !ok {
			return
		}
		var req struct {
			ProductName       string `json:"product_name"`
			RawText           string `json:"raw_text"`
			CoreSellingPoints string `json:"core_selling_points"`
			TargetAudience    string `json:"target_audience"`
			PlatformTemplate  string `json:"platform_template"`
			CopyIntro         string `json:"copy_intro"`
			CopyDetail        string `json:"copy_detail"`
			CopySpecs         string `json:"copy_specs"`
			ProductIntro      string `json:"product_introduction"`
			DetailedDesc      string `json:"detailed_description"`
			Specifications    string `json:"specifications"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		introInput := firstNonEmptyCopySource(req.CopyIntro, req.ProductIntro)
		detailInput := firstNonEmptyCopySource(req.CopyDetail, req.DetailedDesc)
		specsInput := firstNonEmptyCopySource(req.CopySpecs, req.Specifications)
		sourceText := strings.TrimSpace(strings.Join([]string{req.RawText, introInput, req.CoreSellingPoints, detailInput, specsInput}, " "))
		if sourceText == "" && strings.TrimSpace(req.ProductName) == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请提供商品名称或待整理的原始文案信息")
			return
		}
		plat, _ := findEcommercePlatform(req.PlatformTemplate)
		if !common.PrecheckSyncPoints(w, r, d, claims, "ecommerce_copy", 1) {
			return
		}
		input := ecommerceCopyInput{
			ProductName: req.ProductName, CoreSellingPoints: req.CoreSellingPoints,
			TargetAudience: req.TargetAudience, ProductIntroduction: introInput,
			DetailedDescription: detailInput, Specifications: specsInput,
			RawText: req.RawText, PlatformLabel: plat.Name,
		}
		res, usedModel := runLocalCopyOrganize(r.Context(), d, plat, input)
		if usedModel {
			_ = common.CommitSyncPoints(r.Context(), d, claims, "ecommerce_copy", truncateRunes(fallbackStr(req.ProductName, sourceText), 40), 1)
		}
		common.OK(w, res)
	}
}

func runLocalCopyOrganize(ctx context.Context, d *common.Deps, plat ecommercePlatform, input ecommerceCopyInput) (map[string]any, bool) {
	if d == nil || d.SRVOR == nil {
		out := organizeCommerceCopyData(input, nil, "确定性安全文案整理器", false, true, []string{"本地模型未连接，已启用确定性规则安全整理"})
		out["model"] = "deterministic"
		return out, false
	}
	sysPrompt := "你是资深电商品牌视觉策划与详情页文案总监。请严格依据用户提供的真实信息（严禁虚构数字参数、认证或夸张违禁词），输出严格 JSON 对象，包含 copy_intro、copy_detail、copy_specs 以及从用户原文截取的原文子串数组 intro_quotes、detail_quotes、specification_quotes、selling_point_quotes、audience_quotes。严禁输出除 JSON 以外的多余解释。"
	userPrompt := fmt.Sprintf("目标平台：%s（%s）\n商品名称：%s\n目标受众：%s\n核心卖点：%s\n产品介绍：%s\n详细说明：%s\n规格参数：%s\n原始资料：%s",
		plat.Name, plat.Desc, input.ProductName, input.TargetAudience, input.CoreSellingPoints,
		input.ProductIntroduction, input.DetailedDescription, input.Specifications, input.RawText)
	temp := 0.2
	resp, err := d.SRVOR.ChatCompletions(ctx, srvor.ChatRequest{
		Model:           "qwen3.8-27b",
		Messages:        []srvor.ChatMessage{{Role: "system", Content: sysPrompt}, {Role: "user", Content: userPrompt}},
		Temperature:     &temp,
		MaxTokens:       4096,
		DisableThinking: true,
	}, false)
	if err != nil {
		out := organizeCommerceCopyData(input, nil, "确定性安全文案整理器", false, true, []string{"本地 Qwen3.8-27B 暂不可用，已降级为确定性规则安全整理: " + err.Error()})
		out["model"] = "deterministic"
		return out, false
	}
	content := extractChatReplyText(resp)
	var draft ecommerceCopyDraft
	if uErr := json.Unmarshal([]byte(extractJSONObject(content)), &draft); uErr != nil {
		if len(resp.Choices) > 0 && strings.TrimSpace(resp.Choices[0].Message.ReasoningContent) != "" {
			_ = json.Unmarshal([]byte(extractJSONObject(resp.Choices[0].Message.ReasoningContent)), &draft)
		}
	}
	if strings.TrimSpace(draft.CopyIntro) == "" && len(draft.IntroQuotes) == 0 && strings.TrimSpace(draft.CopyDetail) == "" && len(draft.DetailQuotes) == 0 {
		out := organizeCommerceCopyData(input, nil, "确定性安全文案整理器", false, true, []string{"模型输出未能解析为结构化文案，已启用确定性规则安全整理"})
		out["model"] = "qwen3.8-27b"
		return out, true
	}
	out := organizeCommerceCopyData(input, &draft, "Qwen3.8-27B · 原文绑定", true, false, nil)
	out["model"] = "qwen3.8-27b"
	return out, true
}

func computeProductSHA256(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func sniffImageRasterMime(data []byte) string {
	if len(data) < 12 {
		return ""
	}
	if bytes.Equal(data[:8], []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}) {
		return "image/png"
	}
	if data[0] == 0xff && data[1] == 0xd8 && data[2] == 0xff {
		return "image/jpeg"
	}
	if string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP" {
		return "image/webp"
	}
	return ""
}

func validateEcommerceMasterImage(part srvor.FilePart) (string, error) {
	if len(part.Data) == 0 {
		return "", errors.New("商品母图不能为空")
	}
	if len(part.Data) > 40*1024*1024 {
		return "", errors.New("商品母图体积不能超过 40MB")
	}
	mime := sniffImageRasterMime(part.Data)
	if mime == "" {
		return "", errors.New("商品母图不是有效的 PNG、JPG 或 WebP 图像")
	}
	return mime, nil
}

func validateEcommerceClientRequestID(raw string) (string, error) {
	id := strings.TrimSpace(raw)
	if id == "" {
		return "", nil
	}
	if !ecomClientReqIDRe.MatchString(id) {
		return "", errors.New("client_request_id 格式无效（须为 8-100 位字母、数字、下划线或短横线）")
	}
	return id, nil
}

type ecommerceClassifiedError struct {
	Code       string
	Message    string
	Retryable  bool
	BatchFatal bool
}

// classifyEcommerceError 错误分级：内容安全拒审单张跳过继续；401/402/429/超时/原图无效/5xx 立即熔断整批并标 retryable。
func classifyEcommerceError(err error) ecommerceClassifiedError {
	if err == nil {
		return ecommerceClassifiedError{}
	}
	msg := strings.TrimSpace(err.Error())
	low := strings.ToLower(msg)

	// 1) 内容安全拒审：仅单张失败跳过继续，不熔断整批
	if containsAny(low, "content_policy", "content policy", "moderation", "safety_violation", "safety violation",
		"safety_blocked", "prompt_rejected", "image_api_content_rejected", "审核未通过", "安全拒审", "内容安全", "违规内容") {
		return ecommerceClassifiedError{
			Code: "IMAGE_API_CONTENT_REJECTED", Message: msg, Retryable: false, BatchFatal: false,
		}
	}
	// 2) 401/403 鉴权失败 -> 立即熔断整批并标 retryable
	if containsAny(low, "返回 401", "返回 403", "http 401", "http 403", "status 401", "status 403", "状态码 401", "状态码 403",
		"unauthorized", "unauthorised", "invalid_api_key", "authentication", "permission_denied") {
		return ecommerceClassifiedError{
			Code: "IMAGE_API_AUTH_FAILED", Message: msg, Retryable: true, BatchFatal: true,
		}
	}
	// 3) 402 额度/余额不足 -> 立即熔断整批并标 retryable
	if containsAny(low, "返回 402", "http 402", "status 402", "状态码 402",
		"insufficient_quota", "quota_exceeded", "credit", "billing", "balance") {
		return ecommerceClassifiedError{
			Code: "IMAGE_API_QUOTA_EXCEEDED", Message: msg, Retryable: true, BatchFatal: true,
		}
	}
	// 4) 429 限流 -> 立即熔断整批并标 retryable
	if containsAny(low, "返回 429", "http 429", "status 429", "状态码 429", "rate_limit", "rate limit", "too many requests") {
		return ecommerceClassifiedError{
			Code: "IMAGE_API_RATE_LIMITED", Message: msg, Retryable: true, BatchFatal: true,
		}
	}
	// 5) 超时 (408/504/DeadlineExceeded) -> 立即熔断整批并标 retryable
	if errors.Is(err, context.DeadlineExceeded) || containsAny(low, "返回 408", "返回 504", "http 408", "http 504", "status 408", "status 504", "状态码 408", "状态码 504",
		"timeout", "timed out", "deadline exceeded") {
		return ecommerceClassifiedError{
			Code: "IMAGE_API_TIMEOUT", Message: msg, Retryable: true, BatchFatal: true,
		}
	}
	// 6) 原图无效 (413/415/invalid_image/unsupported_image) -> 立即熔断整批并标 retryable
	if containsAny(low, "返回 413", "返回 415", "http 413", "http 415", "status 413", "status 415", "状态码 413", "状态码 415",
		"invalid_image", "invalid_input_image", "unsupported_image", "image_invalid", "product_image_invalid", "原图无效", "图像解码失败") {
		return ecommerceClassifiedError{
			Code: "IMAGE_API_SOURCE_REJECTED", Message: msg, Retryable: true, BatchFatal: true,
		}
	}
	// 7) 5xx / 网络异常 / 配置错误 -> 立即熔断整批并标 retryable
	if containsAny(low, "返回 500", "返回 502", "返回 503", "http 500", "http 502", "http 503", "status 500", "status 502", "status 503", "状态码 500", "状态码 502", "状态码 503",
		"connection refused", "eof", "not configured") {
		return ecommerceClassifiedError{
			Code: "IMAGE_API_UNAVAILABLE", Message: msg, Retryable: true, BatchFatal: true,
		}
	}
	// 8) 其余普通 400/422 单张请求异常 -> 单张跳过继续
	if containsAny(low, "返回 400", "返回 409", "返回 422", "http 400", "http 409", "http 422", "invalid_request", "invalid_prompt") {
		return ecommerceClassifiedError{
			Code: "IMAGE_API_REQUEST_REJECTED", Message: msg, Retryable: false, BatchFatal: false,
		}
	}
	return ecommerceClassifiedError{
		Code: "COMMERCE_IMAGE_FAILED", Message: msg, Retryable: true, BatchFatal: false,
	}
}

func containsAny(haystack string, needles ...string) bool {
	for _, n := range needles {
		if strings.Contains(haystack, n) {
			return true
		}
	}
	return false
}
