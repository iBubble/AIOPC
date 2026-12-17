package handlers_visual

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/srvor"
)

type ecommercePlatform struct {
	ID         string `json:"id"`
	Badge      string `json:"badge"`
	Name       string `json:"name"`
	Ratio      string `json:"ratio"`
	Desc       string `json:"desc"`
	StyleGuide string `json:"style_guide"`
}

type ecommerceTier struct {
	ID        string         `json:"id"`
	Code      string         `json:"code"`
	Name      string         `json:"name"`
	Badge     string         `json:"badge,omitempty"`
	Total     int            `json:"total"`
	Breakdown map[string]int `json:"breakdown"`
	Desc      string         `json:"desc"`
}

type ecommerceSlot struct {
	Index      int    `json:"index"`
	Category   string `json:"category"` // main | detail | buyer_show | long_poster
	DirName    string `json:"dir_name"`
	Title      string `json:"title"`
	Size       string `json:"size"`
	Prompt     string `json:"prompt"`
	Status     string `json:"status"` // queued | running | completed | failed
	AssetID    string `json:"asset_id,omitempty"`
	AssetURL   string `json:"asset_url,omitempty"`
	Error      string `json:"error,omitempty"`
	RetryCount int    `json:"retry_count"`
}

var ecommercePlatforms = []ecommercePlatform{
	{ID: "universal", Badge: "通用", Name: "全平台通用", Ratio: "1:1 / 3:4", Desc: "兼顾货架与内容电商", StyleGuide: "干净通透商业摄影布光，突出主体比例与品牌高级感"},
	{ID: "taobao", Badge: "淘", Name: "淘宝", Ratio: "1:1 / 3:4", Desc: "生活场景与搜索点击", StyleGuide: "高点击率明亮生活化氛围，主体饱满居中，清晰卖点呈现"},
	{ID: "tmall", Badge: "猫", Name: "天猫", Ratio: "1:1 / 3:4", Desc: "品牌感与品质表达", StyleGuide: "极简高级棚拍质感，强调精工材质与旗舰品牌格调"},
	{ID: "jd", Badge: "京", Name: "京东", Ratio: "1:1", Desc: "清晰参数与信赖感", StyleGuide: "专业理性数码/品质棚拍，结构清晰、干净背景突出信赖感"},
	{ID: "pdd", Badge: "拼", Name: "拼多多", Ratio: "1:1", Desc: "利益点突出、高转化", StyleGuide: "高饱和明快视觉焦点，丰富场景展示高性价比与实用价值"},
	{ID: "douyin", Badge: "抖", Name: "抖音", Ratio: "3:4 / 9:16", Desc: "视觉冲击与内容种草", StyleGuide: "电影感强对比种草构图，潮流年轻生活方式镜头"},
	{ID: "kuaishou", Badge: "快", Name: "快手", Ratio: "3:4 / 9:16", Desc: "真实亲和与使用场景", StyleGuide: "接地气真实家庭/日常实拍光影，亲切直观展示使用效果"},
	{ID: "channels", Badge: "视", Name: "视频号", Ratio: "1:1 / 3:4", Desc: "社交信任与分享传播", StyleGuide: "温润雅致轻奢质感，柔和自然光强调品质与社交分享欲"},
}

var ecommerceTiers = []ecommerceTier{
	{ID: "v1_flagship", Code: "V1", Name: "旗舰整案", Badge: "完整交付", Total: 25, Breakdown: map[string]int{"main": 9, "detail": 9, "buyer_show": 5, "long_poster": 2}, Desc: "新品首发与完整店铺视觉"},
	{ID: "v2_standard", Code: "V2", Name: "标准套图", Total: 15, Breakdown: map[string]int{"main": 5, "detail": 5, "buyer_show": 3, "long_poster": 2}, Desc: "日常上新与多平台铺货"},
	{ID: "v3_lite", Code: "V3", Name: "轻量套图", Total: 11, Breakdown: map[string]int{"main": 3, "detail": 3, "buyer_show": 3, "long_poster": 2}, Desc: "快速测款与内容投放"},
}

func findEcommercePlatform(id string) (ecommercePlatform, bool) {
	id = strings.ToLower(strings.TrimSpace(id))
	if id == "" {
		id = "universal"
	}
	for _, p := range ecommercePlatforms {
		if p.ID == id {
			return p, true
		}
	}
	return ecommercePlatform{}, false
}

func findEcommerceTier(id string) (ecommerceTier, bool) {
	id = strings.ToLower(strings.TrimSpace(id))
	if id == "" {
		id = "v2_standard"
	}
	for _, t := range ecommerceTiers {
		if t.ID == id || strings.EqualFold(t.Code, id) {
			return t, true
		}
	}
	return ecommerceTier{}, false
}

func handleEcommerceTemplates(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		common.OK(w, map[string]any{
			"platforms": ecommercePlatforms,
			"tiers":     ecommerceTiers,
			"categories": []map[string]any{
				{"id": "main", "dir_name": "01_商品主图", "title": "商品主图 · 差异化视角"},
				{"id": "detail", "dir_name": "02_商品详情页", "title": "商品详情页 · 独立版式"},
				{"id": "buyer_show", "dir_name": "03_AI买家秀", "title": "AI 买家秀场景（展示效果，不代表真实消费者评价）"},
				{"id": "long_poster", "dir_name": "04_电商超长图", "title": "电商超长图（微信朋友圈版 / 小红书版）"},
			},
			"master_image_max_mb": 20,
		})
	}
}

func handleEcommerceOrganizeCopy(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := mustClaims(w, r); !ok {
			return
		}
		var req struct {
			ProductName       string `json:"product_name"`
			RawText           string `json:"raw_text"`
			CoreSellingPoints string `json:"core_selling_points"`
			TargetAudience    string `json:"target_audience"`
			PlatformTemplate  string `json:"platform_template"`
		}
		if err := common.DecodeJSON(r, &req); err != nil {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请求 JSON 格式错误")
			return
		}
		sourceText := strings.TrimSpace(req.RawText)
		if sourceText == "" {
			sourceText = strings.TrimSpace(req.ProductName + " " + req.CoreSellingPoints)
		}
		if sourceText == "" {
			common.Error(w, http.StatusBadRequest, common.CodeBadRequest, "请提供商品名称或待整理的原始文案信息")
			return
		}
		plat, _ := findEcommercePlatform(req.PlatformTemplate)
		sysPrompt := "你是资深电商品牌视觉策划与详情页文案总监。请严格依据用户提供的真实信息（严禁虚构认证或夸张违禁词），输出严格 JSON 对象，仅包含三个字符串字段：copy_intro（产品介绍，100-180字）、copy_detail（详细说明，分点阐述核心卖点与使用场景）、copy_specs（规格参数，按条列出材质/尺寸/包装/注意事项）。严禁输出除 JSON 以外的多余解释。"
		userPrompt := fmt.Sprintf("目标平台：%s（%s）\n商品名称：%s\n目标受众：%s\n核心卖点：%s\n原始资料：%s",
			plat.Name, plat.Desc, req.ProductName, req.TargetAudience, req.CoreSellingPoints, req.RawText)

		temp := 0.3
		resp, err := d.SRVOR.ChatCompletions(r.Context(), srvor.ChatRequest{
			Model: "qwen3.8-27b",
			Messages: []srvor.ChatMessage{
				{Role: "system", Content: sysPrompt},
				{Role: "user", Content: userPrompt},
			},
			Temperature:     &temp,
			MaxTokens:       4096,
			DisableThinking: true,
		}, false)
		if err != nil {
			common.Error(w, http.StatusBadGateway, common.CodeUpstream, "调用 Qwen3.8-27B 整理文案失败: "+err.Error())
			return
		}
		content := extractChatReplyText(resp)
		var parsed struct {
			CopyIntro  string `json:"copy_intro"`
			CopyDetail string `json:"copy_detail"`
			CopySpecs  string `json:"copy_specs"`
		}
		if err := json.Unmarshal([]byte(extractJSONObject(content)), &parsed); err != nil {
			// 若 Content 解析失败但 ReasoningContent 中包含合法 JSON，再做一次兜底提取
			if len(resp.Choices) > 0 && strings.TrimSpace(resp.Choices[0].Message.ReasoningContent) != "" {
				_ = json.Unmarshal([]byte(extractJSONObject(resp.Choices[0].Message.ReasoningContent)), &parsed)
			}
		}
		parsed.CopyIntro = strings.TrimSpace(parsed.CopyIntro)
		parsed.CopyDetail = strings.TrimSpace(parsed.CopyDetail)
		parsed.CopySpecs = strings.TrimSpace(parsed.CopySpecs)
		if parsed.CopyIntro == "" {
			if trimmed := strings.TrimSpace(thinkTagPattern.ReplaceAllString(content, "")); trimmed != "" {
				parsed.CopyIntro = truncateRunes(trimmed, 180)
			} else {
				parsed.CopyIntro = fmt.Sprintf("%s：%s", strings.TrimSpace(req.ProductName), sourceText)
			}
		}
		if parsed.CopyDetail == "" {
			if strings.TrimSpace(req.CoreSellingPoints) != "" {
				parsed.CopyDetail = strings.TrimSpace(req.CoreSellingPoints)
			} else {
				parsed.CopyDetail = sourceText
			}
		}
		if parsed.CopySpecs == "" {
			parsed.CopySpecs = fmt.Sprintf("适用平台：%s；目标受众：%s（请核对并补充商品实测规格参数）",
				plat.Name, fallbackStr(req.TargetAudience, "大众消费群体"))
		}
		common.OK(w, map[string]any{
			"copy_intro":    parsed.CopyIntro,
			"copy_detail":   parsed.CopyDetail,
			"copy_specs":    parsed.CopySpecs,
			"product_intro": parsed.CopyIntro,
			"detail_desc":   parsed.CopyDetail,
			"spec_params":   parsed.CopySpecs,
			"model":         "qwen3.8-27b",
		})
	}
}
