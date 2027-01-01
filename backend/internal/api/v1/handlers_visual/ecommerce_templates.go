package handlers_visual

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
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
	Index                int        `json:"index"`
	SlotKey              string     `json:"slot_key,omitempty"`
	Category             string     `json:"category"` // main | detail | buyer_show | long_poster
	DirName              string     `json:"dir_name"`
	Title                string     `json:"title"`
	VariantKey           string     `json:"variant_key,omitempty"`
	VariantLabel         string     `json:"variant_label,omitempty"`
	VisualBrief          string     `json:"visual_brief,omitempty"`
	Channel              string     `json:"channel,omitempty"`
	DeliveryAspect       string     `json:"delivery_aspect,omitempty"`
	DeliveryFormat       string     `json:"delivery_format,omitempty"`
	Size                 string     `json:"size"`
	Prompt               string     `json:"prompt"`
	CustomPrompt         string     `json:"custom_prompt,omitempty"`
	Disclosure           string     `json:"disclosure,omitempty"`
	Status               string     `json:"status"` // queued | running | completed | failed
	AssetID              string     `json:"asset_id,omitempty"`
	AssetURL             string     `json:"asset_url,omitempty"`
	StartedAt            *time.Time `json:"started_at,omitempty"`
	FinishedAt           *time.Time `json:"finished_at,omitempty"`
	GenerationDurationMs int64      `json:"generation_duration_ms,omitempty"`
	Error                string     `json:"error,omitempty"`
	ErrorCode            string     `json:"error_code,omitempty"`
	Retryable            *bool      `json:"retryable,omitempty"`
	BatchFatal           bool       `json:"batch_fatal,omitempty"`
	BatchHalted          bool       `json:"batch_halted,omitempty"`
	RetryCount           int        `json:"retry_count"`
}

type ecommerceMainVariant struct {
	Key            string `json:"key"`
	Label          string `json:"label"`
	Camera         string `json:"camera"`
	Composition    string `json:"composition"`
	Purpose        string `json:"purpose"`
	Environment    string `json:"environment"`
	Index          int    `json:"index"`
	DeliveryAspect string `json:"deliveryAspect"`
	Size           string `json:"size"`
}

type ecommerceDetailVariant struct {
	Key                string `json:"key"`
	Label              string `json:"label"`
	Module             string `json:"module"`
	Layout             string `json:"layout"`
	Theme              string `json:"theme"`
	Visual             string `json:"visual"`
	Index              int    `json:"index"`
	DeliveryAspect     string `json:"deliveryAspect"`
	Size               string `json:"size"`
	DeliveryResolution string `json:"deliveryResolution"`
}

type ecommerceBuyerVariant struct {
	Key                string `json:"key"`
	Label              string `json:"label"`
	Visual             string `json:"visual"`
	Index              int    `json:"index"`
	DeliveryAspect     string `json:"deliveryAspect"`
	Size               string `json:"size"`
	DeliveryResolution string `json:"deliveryResolution"`
}

type ecommerceVariantsCatalog struct {
	Schema            string                   `json:"schema"`
	MainVariants      []ecommerceMainVariant   `json:"mainVariants"`
	DetailVariants    []ecommerceDetailVariant `json:"detailVariants"`
	BuyerVariants     []ecommerceBuyerVariant  `json:"buyerVariants"`
	CopySections      []map[string]any         `json:"copySections"`
	LongImageLayouts  map[string]any           `json:"longImageLayouts"`
	PlatformTemplates map[string]any           `json:"platformTemplates"`
}

var ecommercePlatforms = []ecommercePlatform{
	{ID: "universal", Badge: "通用", Name: "全平台通用", Ratio: "1:1 / 3:4", Desc: "兼顾主流电商平台的清晰信息层级、商业质感与移动端转化，画面现代耐看", StyleGuide: "干净通透商业摄影布光，突出主体比例与品牌高级感"},
	{ID: "taobao", Badge: "淘", Name: "淘宝", Ratio: "1:1 / 3:4", Desc: "生活化且有购买吸引力，信息层级清晰，适合淘宝商品浏览场景", StyleGuide: "高点击率明亮生活化氛围，主体饱满居中，清晰卖点呈现"},
	{ID: "tmall", Badge: "猫", Name: "天猫", Ratio: "1:1 / 3:4", Desc: "品牌旗舰店质感，高级克制、精致布光、留白充足，突出品质背书", StyleGuide: "极简高级棚拍质感，强调精工材质与旗舰品牌格调"},
	{ID: "jd", Badge: "京", Name: "京东", Ratio: "1:1", Desc: "理性专业、干净利落、参数与功能表达清晰，强调可靠品质", StyleGuide: "专业理性数码/品质棚拍，结构清晰、干净背景突出信赖感"},
	{ID: "pdd", Badge: "拼", Name: "拼多多", Ratio: "1:1", Desc: "高辨识度、高转化、卖点直观，画面鲜明但不廉价、不堆砌", StyleGuide: "高饱和明快视觉焦点，丰富场景展示高性价比与实用价值"},
	{ID: "douyin", Badge: "抖", Name: "抖音商城", Ratio: "3:4 / 9:16", Desc: "短视频电商审美，强视觉钩子、潮流场景、移动端首屏冲击力", StyleGuide: "电影感强对比种草构图，潮流年轻生活方式镜头"},
	{ID: "kuaishou", Badge: "快", Name: "快手小店", Ratio: "3:4 / 9:16", Desc: "真实可信、生活化、有亲和力，突出实际使用价值与口碑感", StyleGuide: "接地气真实家庭/日常实拍光影，亲切直观展示使用效果"},
	{ID: "channels", Badge: "视", Name: "视频号/微信", Ratio: "1:1 / 3:4", Desc: "可信赖的社交推荐感，简洁大方，适合朋友圈与视频号用户阅读", StyleGuide: "温润雅致轻奢质感，柔和自然光强调品质与社交分享欲"},
	{ID: "xiaohongshu", Badge: "红", Name: "小红书", Ratio: "3:4", Desc: "审美化生活方式笔记，高级自然、可收藏分享，避免硬广堆砌", StyleGuide: "审美化生活方式笔记质感，自然光影与克制留白，可收藏分享，严禁硬广牛皮癣堆砌"},
}

var ecommerceTiers = []ecommerceTier{
	{ID: "v1_flagship", Code: "V1", Name: "旗舰整案", Badge: "完整交付", Total: 25, Breakdown: map[string]int{"main": 9, "detail": 9, "buyer_show": 5, "long_poster": 2}, Desc: "新品首发与完整店铺视觉"},
	{ID: "v2_standard", Code: "V2", Name: "标准套图", Total: 15, Breakdown: map[string]int{"main": 5, "detail": 5, "buyer_show": 3, "long_poster": 2}, Desc: "日常上新与多平台铺货"},
	{ID: "v3_lite", Code: "V3", Name: "轻量套图", Total: 11, Breakdown: map[string]int{"main": 3, "detail": 3, "buyer_show": 3, "long_poster": 2}, Desc: "快速测款与内容投放"},
}

var ecommercePlatformAliases = map[string]string{
	"all": "universal", "common": "universal",
	"jingdong": "jd", "pinduoduo": "pdd",
	"wechat": "channels", "weixin": "channels", "shipinhao": "channels", "wx": "channels",
	"xhs": "xiaohongshu", "red": "xiaohongshu",
}

var ecommerceTierAliases = map[string]string{
	"full": "v1_flagship", "v1": "v1_flagship", "1": "v1_flagship", "9+9+5+2": "v1_flagship",
	"standard": "v2_standard", "v2": "v2_standard", "2": "v2_standard", "5+5+3+2": "v2_standard",
	"lite": "v3_lite", "v3": "v3_lite", "3": "v3_lite", "3+3+3+2": "v3_lite",
}

func findEcommercePlatform(id string) (ecommercePlatform, bool) {
	key := strings.ToLower(strings.TrimSpace(id))
	if key == "" {
		key = "universal"
	}
	if mapped, ok := ecommercePlatformAliases[key]; ok {
		key = mapped
	}
	for _, p := range ecommercePlatforms {
		if p.ID == key {
			return p, true
		}
	}
	return ecommercePlatform{}, false
}

func findEcommerceTier(id string) (ecommerceTier, bool) {
	key := strings.ToLower(strings.TrimSpace(id))
	if key == "" {
		key = "v2_standard"
	}
	if mapped, ok := ecommerceTierAliases[key]; ok {
		key = mapped
	}
	for _, t := range ecommerceTiers {
		if t.ID == key || strings.EqualFold(t.Code, key) {
			return t, true
		}
	}
	return ecommerceTier{}, false
}

var builtinMainVariants = []ecommerceMainVariant{
	{Key: "MAIN_01_FRONT_HERO", Label: "正面标准英雄主图", Camera: "与商品正面平齐的标准视角", Composition: "单一英雄主体居中、完整轮廓、充足留白", Purpose: "首屏识别与品牌记忆", Environment: "纯净棚拍或克制渐变背景；不得使用山水场景、人物或拼贴", Index: 1, DeliveryAspect: "1:1", Size: "1024x1024"},
	{Key: "MAIN_02_LEFT_45", Label: "左前方 45° 立体主图", Camera: "左前方约 45°、略高于主体中心", Composition: "主体落在右侧三分线，左侧为文案安全区", Purpose: "展示立体结构与左侧外观", Environment: "具有纵深的现代室内光影；不得复用正面居中构图", Index: 2, DeliveryAspect: "1:1", Size: "1024x1024"},
	{Key: "MAIN_03_RIGHT_45", Label: "右前方 45° 对照主图", Camera: "右前方约 45°、与主体中心平齐", Composition: "主体落在左侧三分线，右侧形成明确负空间", Purpose: "补足右侧结构与轮廓信息", Environment: "明暗反差棚拍背景；不得镜像上一张或沿用同一背景", Index: 3, DeliveryAspect: "1:1", Size: "1024x1024"},
	{Key: "MAIN_04_SIDE_PROFILE", Label: "侧面结构主图", Camera: "严格侧视或最接近参考图可验证的侧向视角", Composition: "横向视觉动线、突出厚度与侧边结构", Purpose: "说明商品侧面比例和结构层次", Environment: "理性几何背景；看不见的接口与结构留空，禁止臆造", Index: 4, DeliveryAspect: "1:1", Size: "1024x1024"},
	{Key: "MAIN_05_TOP_FLATLAY", Label: "俯拍陈列主图", Camera: "接近 90° 俯拍", Composition: "平铺陈列或顶部结构特写，物件间距清楚", Purpose: "展示顶部、包装与已知组成", Environment: "材质桌面或极简平面；只出现原图可确认的包装与配件", Index: 5, DeliveryAspect: "1:1", Size: "1024x1024"},
	{Key: "MAIN_06_LOW_PEDESTAL", Label: "低机位质感主图", Camera: "低机位轻微仰拍", Composition: "主体置于简洁台座，垂直动势明显", Purpose: "强化份量感、材质和高端气质", Environment: "戏剧化轮廓光与克制暗背景；不得复制其他主图的明亮场景", Index: 6, DeliveryAspect: "1:1", Size: "1024x1024"},
	{Key: "MAIN_07_PACKAGE_SET", Label: "商品与包装全家福", Camera: "轻俯视的商品陈列视角", Composition: "商品、原图中可确认的包装和组成形成有序组合", Purpose: "让用户快速确认交付组成", Environment: "目录式陈列背景；若原图无包装或配件则改为同一商品的尺度层次组合，禁止虚构", Index: 7, DeliveryAspect: "1:1", Size: "1024x1024"},
	{Key: "MAIN_08_USAGE_CONTEXT", Label: "真实使用情境主图", Camera: "中近景环境视角", Composition: "商品仍占画面核心，环境只解释使用方式", Purpose: "建立使用联想与场景价值", Environment: "符合目标人群的真实生活或工作环境；不得做成纯棚拍或买家评价截图", Index: 8, DeliveryAspect: "1:1", Size: "1024x1024"},
	{Key: "MAIN_09_BRAND_FINALE", Label: "品牌收束概念主图", Camera: "正侧结合的电影感产品肖像", Composition: "大面积品牌留白、单一视觉焦点、轮廓光收束", Purpose: "作为整组末张完成品牌调性总结", Environment: "抽象光影而非具象山水；不得复用前八张的机位、台座或信息布局", Index: 9, DeliveryAspect: "1:1", Size: "1024x1024"},
}

var builtinDetailVariants = []ecommerceDetailVariant{
	{Key: "DETAIL_01_OVERVIEW", Label: "核心卖点总览页", Module: "卖点总览", Layout: "顶部大标题 + 中央商品全貌 + 3 至 5 个短卖点卡片", Theme: "先建立商品是什么、适合谁、核心价值是什么", Visual: "信息卡片清楚分区，禁止只放一张商品大图", Index: 1, DeliveryAspect: "3:4", Size: "896x1152", DeliveryResolution: "1080x1440"},
	{Key: "DETAIL_02_MATERIAL", Label: "材质与工艺页", Module: "材质工艺", Layout: "一张主微距 + 两到三张局部放大窗 + 简短标注", Theme: "展示真实纹理、表面工艺、边缘与触感线索", Visual: "微距占主导，不得沿用卖点总览卡片布局", Index: 2, DeliveryAspect: "3:4", Size: "896x1152", DeliveryResolution: "1080x1440"},
	{Key: "DETAIL_03_STRUCTURE", Label: "结构功能解析页", Module: "结构解析", Layout: "商品居中 + 引导线标注可验证结构区域", Theme: "说明关键结构、部位和使用逻辑", Visual: "技术说明式版面；看不见的内部零件、接口与参数不得臆造", Index: 3, DeliveryAspect: "3:4", Size: "896x1152", DeliveryResolution: "1080x1440"},
	{Key: "DETAIL_04_SCALE", Label: "尺寸比例感知页", Module: "比例尺度", Layout: "商品与手持、桌面或常见空间参照形成对比", Theme: "让用户理解大小、占用空间和握持感", Visual: "使用视觉参照而非虚构厘米、重量等数值", Index: 4, DeliveryAspect: "3:4", Size: "896x1152", DeliveryResolution: "1080x1440"},
	{Key: "DETAIL_05_BENEFIT", Label: "核心卖点场景解释页", Module: "卖点解释", Layout: "左右对照或上下因果叙事，场景与商品细节各占一半", Theme: "把用户提供的首要卖点转化为可理解的使用价值", Visual: "不得伪造功效对比、检测数据或使用前后结果", Index: 5, DeliveryAspect: "3:4", Size: "896x1152", DeliveryResolution: "1080x1440"},
	{Key: "DETAIL_06_STEPS", Label: "使用步骤页", Module: "使用方法", Layout: "横向或纵向 3 步流程，步骤编号醒目、动作连续", Theme: "展示开始、使用、完成的正确顺序", Visual: "流程图式版面，避免与结构标注页重复", Index: 6, DeliveryAspect: "3:4", Size: "896x1152", DeliveryResolution: "1080x1440"},
	{Key: "DETAIL_07_SCENARIOS", Label: "多场景适用页", Module: "适用场景", Layout: "三联画或四宫格场景矩阵，商品在每格保持一致", Theme: "展示商品融入不同真实生活或工作环境", Visual: "场景矩阵为主，不得做成单场景主图", Index: 7, DeliveryAspect: "3:4", Size: "896x1152", DeliveryResolution: "1080x1440"},
	{Key: "DETAIL_08_PACKAGE", Label: "包装与交付清单页", Module: "包装清单", Layout: "目录式平铺 + 名称标签 + 收纳关系", Theme: "确认包装、随附物与交付组成", Visual: "只呈现参考图或用户明确提供的信息；资料不足时改为商品外观档案，不得虚构配件", Index: 8, DeliveryAspect: "3:4", Size: "896x1152", DeliveryResolution: "1080x1440"},
	{Key: "DETAIL_09_SUMMARY", Label: "品质信任收束页", Module: "品质总结", Layout: "品牌式大标题 + 商品全貌 + 材质细节条带 + 卖点摘要", Theme: "统一回顾商品身份、适用人群和已提供卖点", Visual: "作为详情末页形成收束，不得复刻首页总览版式", Index: 9, DeliveryAspect: "3:4", Size: "896x1152", DeliveryResolution: "1080x1440"},
}

var builtinBuyerVariants = []ecommerceBuyerVariant{
	{Key: "BUYER_01_WINDOW_LIGHT", Label: "自然窗光随手拍", Visual: "自然窗光下的真实用户随手拍，轻微手机摄影质感，产品清晰可信", Index: 1, DeliveryAspect: "3:4", Size: "896x1152", DeliveryResolution: "1080x1440"},
	{Key: "BUYER_02_UNBOXING", Label: "居家开箱体验", Visual: "居家环境中的开箱或首次使用画面，构图自然不过度商业化", Index: 2, DeliveryAspect: "3:4", Size: "896x1152", DeliveryResolution: "1080x1440"},
	{Key: "BUYER_03_DAILY_DESK", Label: "日常桌面分享", Visual: "桌面或日常场景中的产品分享照，保留真实空间细节", Index: 3, DeliveryAspect: "3:4", Size: "896x1152", DeliveryResolution: "1080x1440"},
	{Key: "BUYER_04_COMMUTE", Label: "户外通勤体验", Visual: "户外或通勤场景中的真实体验照，人物与产品比例合理", Index: 4, DeliveryAspect: "3:4", Size: "896x1152", DeliveryResolution: "1080x1440"},
	{Key: "BUYER_05_HANDHELD", Label: "近距离手持分享", Visual: "近距离手持分享照，突出产品真实尺寸、材质与使用感", Index: 5, DeliveryAspect: "3:4", Size: "896x1152", DeliveryResolution: "1080x1440"},
}

func loadEcommerceVariantsCatalog(d *common.Deps) ecommerceVariantsCatalog {
	cat := ecommerceVariantsCatalog{
		Schema:         "ai-opc.ecommerce-variants/v1",
		MainVariants:   builtinMainVariants,
		DetailVariants: builtinDetailVariants,
		BuyerVariants:  builtinBuyerVariants,
	}
	path := filepath.Join(resolveAssetsRoot(d), "catalog", "ecommerce_variants.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return cat
	}
	var parsed ecommerceVariantsCatalog
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return cat
	}
	if len(parsed.MainVariants) == 9 {
		cat.MainVariants = parsed.MainVariants
	}
	if len(parsed.DetailVariants) == 9 {
		// 统一使用与本机 Qwen-Image-Edit 兼容且与 media-worker 3:4 延展匹配的尺寸字段
		for i := range parsed.DetailVariants {
			if parsed.DetailVariants[i].DeliveryResolution == "" {
				parsed.DetailVariants[i].DeliveryResolution = "1080x1440"
			}
		}
		cat.DetailVariants = parsed.DetailVariants
	}
	if len(parsed.BuyerVariants) == 5 {
		cat.BuyerVariants = parsed.BuyerVariants
	}
	cat.CopySections = parsed.CopySections
	cat.LongImageLayouts = parsed.LongImageLayouts
	return cat
}

func handleEcommerceTemplates(d *common.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cat := loadEcommerceVariantsCatalog(d)
		common.OK(w, map[string]any{
			"platforms": ecommercePlatforms,
			"tiers":     ecommerceTiers,
			"categories": []map[string]any{
				{"id": "main", "dir_name": "01_商品主图", "title": "商品主图 · 差异化视角"},
				{"id": "detail", "dir_name": "02_商品详情页", "title": "商品详情页 · 独立版式"},
				{"id": "buyer_show", "dir_name": "03_AI买家秀", "title": "AI 买家秀场景（展示效果，不代表真实消费者评价）"},
				{"id": "long_poster", "dir_name": "04_电商超长图", "title": "电商超长图（微信朋友圈版 / 小红书版）"},
			},
			"main_variants":       cat.MainVariants,
			"detail_variants":     cat.DetailVariants,
			"buyer_variants":      cat.BuyerVariants,
			"copy_sections":       cat.CopySections,
			"long_layouts":        cat.LongImageLayouts,
			"master_image_max_mb": 20,
		})
	}
}
