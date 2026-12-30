package handlers_visual

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"strings"
	"testing"

	"github.com/ai-opc/opc-server/internal/srvor"
)

func makePatternedCellPNG(t *testing.T, w, h, seed int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	baseR := uint8((seed*47 + 30) % 210)
	baseG := uint8((seed*73 + 60) % 210)
	baseB := uint8((seed*97 + 90) % 210)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			dx := uint8((x * 2) % 35)
			dy := uint8((y * 2) % 35)
			img.SetRGBA(x, y, color.RGBA{R: baseR + dx, G: baseG + dy, B: baseB + (dx^dy)%30, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("生成分格图失败: %v", err)
	}
	return buf.Bytes()
}

func TestStitchAndDetectGridCounts(t *testing.T) {
	for _, gridCnt := range []int{6, 9, 18, 25} {
		cells := make([][]byte, gridCnt)
		for i := 0; i < gridCnt; i++ {
			cells[i] = makePatternedCellPNG(t, 128, 72, i+1)
		}
		sheetPNG, w, h, err := stitchGridStoryboardPNG(cells, gridCnt, "16:9", "seamless")
		if err != nil || len(sheetPNG) == 0 || w <= 0 || h <= 0 {
			t.Fatalf("%d宫格拼接失败: w=%d h=%d err=%v", gridCnt, w, h, err)
		}
		got, conf, src := detectGridCountFromImage(sheetPNG, "upload_board.png")
		if got != gridCnt || conf < 0.5 || src != "pixel_grid" {
			t.Fatalf("%d宫格像素自动识格偏差: got=%d conf=%.2f src=%s", gridCnt, got, conf, src)
		}
	}
	if got, conf, src := detectGridCountFromImage(nil, "25宫格_商业短片.png"); got != 25 || conf < 0.9 || src != "filename" {
		t.Fatalf("文件名识格失败: got=%d conf=%.2f src=%s", got, conf, src)
	}
}

func TestGridStoryboardGenLibraryRegenAndInspectV2(t *testing.T) {
	env := newV2TestEnv(t, "ws_v2_grid_gen")
	defer env.closeFn()
	ctx := context.Background()

	// 1. 剧情拆镜 /plan（返回严格 6 镜、清晰 story_beat 及互异 motion_prompt / visual_prompt）
	env.onChat = func(idx int, req srvor.ChatRequest) (string, string, int) {
		distinctShots := []map[string]any{
			{"index": 1, "story_beat": "起·推门入店", "title": "推门入店", "shot_size": "全景", "camera_movement": "跟拍", "duration_sec": 2, "visual_prompt": "【全景仰拍】霓虹雨夜咖啡馆门口，男子推开玻璃门步入暖光室内，面部表情专注", "motion_prompt": "Smooth tracking shot as the door swings open and warm steam drifts past."},
			{"index": 2, "story_beat": "起·神情对视", "title": "神情对视", "shot_size": "特写", "camera_movement": "推镜", "duration_sec": 2, "visual_prompt": "【特写平视】侦探冷峻面部线条与微皱眉头，镜片反光闪烁青色光晕", "motion_prompt": "Slow dolly-in capturing subtle brow furrow while eyes glance toward the corner booth."},
			{"index": 3, "story_beat": "承·拿取咖啡", "title": "拿取咖啡", "shot_size": "中景", "camera_movement": "横摇", "duration_sec": 1, "visual_prompt": "【中景过肩】男子面部侧影落座木桌前，伸手端起吧台递来的白瓷浓缩杯", "motion_prompt": "Gentle lateral pan following the hand lifting the steaming ceramic cup effortlessly."},
			{"index": 4, "story_beat": "转·对话试探", "title": "对话试探", "shot_size": "近景", "camera_movement": "定机", "duration_sec": 2, "visual_prompt": "【近景正面】咖啡热气后方男子冷静五官与低沉凝视，昏暗台灯勾勒下颌阴影", "motion_prompt": "Steady hold as white vapor curls upward between his face and the warm table lamp."},
			{"index": 5, "story_beat": "高潮·翻阅卷宗", "title": "翻阅卷宗", "shot_size": "近景", "camera_movement": "俯拍", "duration_sec": 1, "visual_prompt": "【高机位斜拍】侦探低头注视泛黄牛皮档案袋，侧脸轮廓在雨窗逆光中若隐若现", "motion_prompt": "Subtle downward tilt while fingers unfasten the twine and slide documents out smoothly."},
			{"index": 6, "story_beat": "合·起身离席", "title": "起身离席", "shot_size": "中景", "camera_movement": "拉镜", "duration_sec": 2, "visual_prompt": "【中景收尾】男子合上笔记本微笑抬头看向镜头方向，随后转身朝霓虹街道迈步", "motion_prompt": "Gradual pull-back framing his decisive turn toward the rain-slicked neon window."},
		}
		b, _ := json.Marshal(map[string]any{"title": "霓虹咖啡馆悬疑", "style_bible": "赛博雨夜冷暖对比，黑色风衣侦探在暖光复古咖啡馆内", "shots": distinctShots})
		return string(b), "stop", http.StatusOK
	}
	recPlan, envPlan := env.doJSON(t, http.MethodPost, "/api/v1/images/grid-storyboard/plan", map[string]any{
		"story_prompt": "雨夜侦探推开霓虹咖啡馆玻璃门坐下点单", "grid_count": 6, "aspect_ratio": "16:9",
	})
	if recPlan.Code != http.StatusOK {
		t.Fatalf("/plan 失败: %d %s", recPlan.Code, recPlan.Body.String())
	}
	planData := envPlan.Data.(map[string]any)
	planShots := planData["shots"].([]any)
	if len(planShots) != 6 || planData["used_fallback"] != false {
		t.Fatalf("规划返回格数异常: %+v", planData)
	}

	// 2. 同步一键生成 6 宫格整图（开启 consistency_anchor：首格 Z-Image，2~6 格携带首格锚定图走 Qwen-Edit）
	recGen, envGen := env.doJSON(t, http.MethodPost, "/api/v1/images/grid-storyboard/generate", map[string]any{
		"title": "霓虹咖啡馆", "story_prompt": "雨夜侦探", "grid_count": 6, "aspect_ratio": "16:9",
		"layout_mode": "seamless", "consistency_anchor": true, "shots": planShots, "sync": true,
	})
	if recGen.Code != http.StatusOK {
		t.Fatalf("/generate 失败: %d %s", recGen.Code, recGen.Body.String())
	}
	genData := envGen.Data.(map[string]any)
	sheetAsset := genData["sheet_asset"].(map[string]any)
	sheetID := sheetAsset["id"].(string)
	env.mu.Lock()
	zCnt, qCnt := len(env.zCalls), len(env.qEditLogs)
	env.mu.Unlock()
	if zCnt != 1 || qCnt != 5 {
		t.Fatalf("方案A+可选锚定期望 1 次 Z-Image + 5 次 Qwen-Edit，实际 z=%d q=%d", zCnt, qCnt)
	}

	// 3. 保存修改每镜提示词与节拍 + 单格重绘 + 素材库查询
	recPatch, envPatch := env.doJSON(t, http.MethodPatch, "/api/v1/images/grid-storyboard/"+sheetID+"/shots", map[string]any{
		"shots": []map[string]any{{"index": 2, "story_beat": "起·发现暗记", "motion_prompt": "Updated subtle pan right across espresso machine."}},
	})
	if recPatch.Code != http.StatusOK || len(envPatch.Data.(map[string]any)["shots"].([]any)) != 6 {
		t.Fatalf("PATCH /shots 失败: %d %s", recPatch.Code, recPatch.Body.String())
	}
	recRegen, _ := env.doJSON(t, http.MethodPost, "/api/v1/images/grid-storyboard/"+sheetID+"/regenerate-cell", map[string]any{
		"shot_index": 2, "visual_prompt": "Tight close-up of rain droplets on neon window",
	})
	if recRegen.Code != http.StatusOK {
		t.Fatalf("/regenerate-cell 失败: %d %s", recRegen.Code, recRegen.Body.String())
	}

	// 4. 工作台导入素材库 inspect-asset：系统生成整图直接命中 metadata 调出全部单格与更新后提示词；外部上传拼图自动识别 9 宫格
	recIns, envIns := env.doJSON(t, http.MethodPost, "/api/v1/videos/grid-storyboard/inspect-asset", map[string]any{"asset_id": sheetID})
	if recIns.Code != http.StatusOK {
		t.Fatalf("/inspect-asset 系统整图失败: %d %s", recIns.Code, recIns.Body.String())
	}
	insD := envIns.Data.(map[string]any)
	if toInt(insD["detected_grid_count"]) != 6 || insD["detection_source"] != "metadata" || insD["has_saved_cells"] != true {
		t.Fatalf("系统整图识格/直出异常: %+v", insD)
	}
	insShots := insD["shots"].([]any)
	shot2Map := insShots[1].(map[string]any)
	if !strings.Contains(shot2Map["motion_prompt"].(string), "Updated subtle pan right") || shot2Map["story_beat"] != "起·发现暗记" {
		t.Fatalf("未调出已保存的第2镜提示词或 story_beat: %+v", shot2Map)
	}

	extCells := make([][]byte, 9)
	for i := range extCells {
		extCells[i] = makePatternedCellPNG(t, 96, 96, i+10)
	}
	extPNG, _, _, _ := stitchGridStoryboardPNG(extCells, 9, "1:1", "annotated")
	extAst, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_v2", "image", "upload", "custom_board.png", "image/png", "", "", extPNG, nil)

	recLib, envLib := env.doJSON(t, http.MethodGet, "/api/v1/images/grid-storyboard/library?include_all=1", nil)
	if recLib.Code != http.StatusOK || len(envLib.Data.(map[string]any)["items"].([]any)) < 2 {
		t.Fatalf("/library?include_all=1 异常: %d %s", recLib.Code, recLib.Body.String())
	}
	recExtIns, envExtIns := env.doJSON(t, http.MethodPost, "/api/v1/videos/grid-storyboard/inspect-asset", map[string]any{"asset_id": extAst.ID})
	if recExtIns.Code != http.StatusOK {
		t.Fatalf("外部上传拼图 inspect-asset 失败: %d %s", recExtIns.Code, recExtIns.Body.String())
	}
	extD := envExtIns.Data.(map[string]any)
	if toInt(extD["detected_grid_count"]) != 9 || extD["has_saved_cells"] != false {
		t.Fatalf("外部上传 9 宫格自动识别异常: %+v", extD)
	}
}

func TestGridPlanDiversityCheckAndSelfRepair(t *testing.T) {
	env := newV2TestEnv(t, "ws_v2_grid_div")
	defer env.closeFn()

	// 1. 首轮 LLM 返回 9 镜完全重复的中文人设与英文复读模板 -> 必须自动触发第 2 轮重写并标记 repaired=true
	env.onChat = func(idx int, req srvor.ChatRequest) (string, string, int) {
		if idx == 0 {
			dupShots := make([]map[string]any, 0, 9)
			for i := 1; i <= 9; i++ {
				dupShots = append(dupShots, map[string]any{
					"index": i, "title": "重复镜", "shot_size": "中景", "camera_movement": "定机", "duration_sec": 1,
					"visual_prompt": "25岁东亚女性，清冷克制的面部轮廓，黑长发被雨水打湿，身穿剪裁利落的深炭灰长款防水风衣站在霓虹雨夜城市街道中，积水倒影闪烁。",
					"motion_prompt": "Wide shot of a 25-year-old East Asian woman in a dark charcoal trench coat standing still in a rainy neon-lit city street.",
				})
			}
			b, _ := json.Marshal(map[string]any{"title": "雨夜漫步", "style_bible": "赛博雨夜", "shots": dupShots})
			return string(b), "stop", http.StatusOK
		}
		goodShots := []map[string]any{
			{"index": 1, "story_beat": "起·街口驻足", "title": "雨夜街口驻足", "shot_size": "大远景", "camera_movement": "缓慢推进", "duration_sec": 2, "visual_prompt": "【大远景仰拍】霓虹雨夜十字路口，黑湿发深炭灰风衣东亚女子站在灯牌下停步抬头", "motion_prompt": "Slow descending push-in framing the opening arrival as heavy rain streaks down."},
			{"index": 2, "story_beat": "起·手机亮屏", "title": "手部手机亮屏", "shot_size": "近景", "camera_movement": "定机", "duration_sec": 1, "visual_prompt": "【微距近景】深色袖口指尖取出亮屏手机，雨滴落在玻璃屏显示未接来电通知", "motion_prompt": "Tight macro focus rack onto glowing phone screen as raindrops strike wet glass."},
			{"index": 3, "story_beat": "承·决意迈步", "title": "侧脸神情决意", "shot_size": "特写", "camera_movement": "推镜", "duration_sec": 2, "visual_prompt": "【特写平视】冷白侧脸贴着湿润黑发，眼神由犹豫转为坚定后望向街对面老楼", "motion_prompt": "Intimate dolly-in holding while eyes sharpen decisively and chin turns forward."},
			{"index": 4, "story_beat": "承·踩水穿街", "title": "踩水穿街背影", "shot_size": "全景", "camera_movement": "跟拍", "duration_sec": 2, "visual_prompt": "【低角全景】长靴踩入积水洼倒影溅起水花，车灯掠过路面，深灰风衣身影大步穿行", "motion_prompt": "Low lateral tracking glide following brisk footsteps splashing through neon puddles."},
			{"index": 5, "story_beat": "转·橱窗线索", "title": "橱窗旧影线索", "shot_size": "微距", "camera_movement": "横摇", "duration_sec": 1, "visual_prompt": "【微距空镜】街边老照相馆橱窗玻璃贴着泛黄旧合影，冷雨沿玻璃外侧蜿蜒滑落", "motion_prompt": "Controlled macro pan tracing slow rainwater rivulets over vintage showcase glass."},
			{"index": 6, "story_beat": "转·推门入暖光", "title": "背面推门入暖光", "shot_size": "过肩视角", "camera_movement": "推进", "duration_sec": 2, "visual_prompt": "【背面过肩跟拍】风衣背影伸手推开老木门步入暖光室内，黄铜门铃轻晃透出暖意", "motion_prompt": "Over-the-shoulder push-in as the wooden door swings open into warm golden light."},
			{"index": 7, "story_beat": "高潮·暖灯重逢", "title": "暖灯微笑重逢", "shot_size": "特写", "camera_movement": "推镜", "duration_sec": 2, "visual_prompt": "【特写平视】温暖台灯下女子湿发微乱神情动容，泛红眼眶露出释怀微笑望向对面", "motion_prompt": "Warm close-up hold as tense shoulders relax and a gentle smile blooms quietly."},
			{"index": 8, "story_beat": "高潮·递交信物", "title": "桌前翻阅信物", "shot_size": "近景", "camera_movement": "俯拍", "duration_sec": 1, "visual_prompt": "【高机位近景】木桌上推过泛黄旧相册，指尖轻触纸页掀开尘封往事", "motion_prompt": "Gentle downward tilt framing hesitant fingers lifting brittle album pages slowly."},
			{"index": 9, "story_beat": "合·雨窗余韵", "title": "窗外拉镜收束", "shot_size": "远景", "camera_movement": "拉镜", "duration_sec": 2, "visual_prompt": "【远景正背收束】温暖玻璃窗内两人对坐交谈剪影清晰，窗外雨夜长街霓虹渐暖", "motion_prompt": "Gradual receding pull-back leaving the illuminated window glowing softly inside night mist."},
		}
		b, _ := json.Marshal(map[string]any{"title": "雨夜漫步", "style_bible": "赛博雨夜冷青品红高对比，深炭灰长风衣冷峻东亚女子", "shots": goodShots})
		return string(b), "stop", http.StatusOK
	}
	recPlan, envPlan := env.doJSON(t, http.MethodPost, "/api/v1/images/grid-storyboard/plan", map[string]any{
		"story_prompt": "25岁东亚女性雨夜漫步城市霓虹街区", "grid_count": 9, "aspect_ratio": "16:9",
	})
	if recPlan.Code != http.StatusOK {
		t.Fatalf("/plan 失败: %d %s", recPlan.Code, recPlan.Body.String())
	}
	pData := envPlan.Data.(map[string]any)
	if pData["repaired"] != true {
		t.Fatalf("期望首轮雷同触发 repaired=true 自修，实际: %+v", pData["repaired"])
	}
	env.mu.Lock()
	llmCnt := len(env.llmCalls)
	env.mu.Unlock()
	if llmCnt != 2 {
		t.Fatalf("期望 LLM 调用 2 次（首轮+二轮去重重写），实际 %d 次", llmCnt)
	}

	// 2. 默认关闭 consistency_anchor：6 镜全部走 Z-Image-Turbo 多机位且每格 seed 互异
	sixShots := pData["shots"].([]any)[:6]
	env.mu.Lock()
	env.zCalls = nil
	env.qEditLogs = nil
	env.mu.Unlock()
	recGenDefault, _ := env.doJSON(t, http.MethodPost, "/api/v1/images/grid-storyboard/generate", map[string]any{
		"title": "默认多机位", "story_prompt": "雨夜漫步", "grid_count": 6, "aspect_ratio": "16:9", "shots": sixShots, "sync": true,
	})
	if recGenDefault.Code != http.StatusOK {
		t.Fatalf("默认多机位生成失败: %d %s", recGenDefault.Code, recGenDefault.Body.String())
	}
	env.mu.Lock()
	zCalls := append([]map[string]any(nil), env.zCalls...)
	qLen := len(env.qEditLogs)
	env.mu.Unlock()
	if len(zCalls) != 6 || qLen != 0 {
		t.Fatalf("默认模式应全走 Z-Image-Turbo 多机位 (z=6, q=0)，实际 z=%d q=%d", len(zCalls), qLen)
	}
	seenSeeds := map[float64]bool{}
	for _, zc := range zCalls {
		sd, ok := zc["seed"].(float64)
		if !ok || seenSeeds[sd] {
			t.Fatalf("各格必须传递互异 seed，当前重复或缺失: %+v", zCalls)
		}
		seenSeeds[sd] = true
	}

	// 3. 开启 consistency_anchor=true：雨滴水洼、微距、空镜/远景等非人脸镜自动跳过 Qwen-Edit 人脸锚定
	env.mu.Lock()
	env.zCalls = nil
	env.qEditLogs = nil
	env.mu.Unlock()
	recAnchor, _ := env.doJSON(t, http.MethodPost, "/api/v1/images/grid-storyboard/generate", map[string]any{
		"title": "部分锚定", "story_prompt": "雨夜漫步", "grid_count": 6, "aspect_ratio": "16:9", "consistency_anchor": true, "shots": sixShots, "sync": true,
	})
	if recAnchor.Code != http.StatusOK {
		t.Fatalf("锚定生成失败: %d", recAnchor.Code)
	}
	env.mu.Lock()
	zAnchorCnt, qAnchorCnt := len(env.zCalls), len(env.qEditLogs)
	env.mu.Unlock()
	// sixShots 中：#1(街口驻足锚点来源, Z-Image), #2(手部手机亮屏, Z-Image), #3(侧脸神情决意, Qwen-Edit), #4(踩水穿街背影, Z-Image), #5(橱窗线索空镜, Z-Image), #6(背面推门, Z-Image) => z=5, q=1
	if zAnchorCnt != 5 || qAnchorCnt != 1 {
		t.Fatalf("非人脸镜头应自动跳过锚定（期望 z=5 q=1），实际 z=%d q=%d", zAnchorCnt, qAnchorCnt)
	}
}

func TestGridPlanNarrativeStallTriggersSelfRepair(t *testing.T) {
	env := newV2TestEnv(t, "ws_v2_grid_arc")
	defer env.closeFn()

	var secondReqUserMsg string
	env.onChat = func(idx int, req srvor.ChatRequest) (string, string, int) {
		if idx == 0 {
			// 首轮虽然字面完全互异（能通过去重检验），但全部都在原地静止摆拍写真且缺少 story_beat
			stalledShots := []map[string]any{
				{"index": 1, "title": "霓虹路灯下静站", "shot_size": "大远景", "camera_movement": "定机", "duration_sec": 2, "visual_prompt": "【大远景】女子在冷青色路灯下静止矗立不动，MARKER_STALLED_SEED", "motion_prompt": "Static wide angle framing misty asphalt reflections."},
				{"index": 2, "title": "侧颜凝立写真", "shot_size": "特写", "camera_movement": "定机", "duration_sec": 2, "visual_prompt": "【特写】湿润鬓发垂落冷白耳畔原地站立，眼神茫然", "motion_prompt": "Steady tight frame holding on damp eyelashes softly."},
				{"index": 3, "title": "肩线布料静止", "shot_size": "微距", "camera_movement": "定机", "duration_sec": 1, "visual_prompt": "【微距】深炭灰风衣肩部防水纹理凝立反光，雨珠悬挂", "motion_prompt": "Macro shot resting quietly on waterproof wool seam."},
				{"index": 4, "title": "街角原地久站", "shot_size": "中景", "camera_movement": "定机", "duration_sec": 2, "visual_prompt": "【中景】红绿灯路口原地久站不动，周围空气冷冽", "motion_prompt": "Fixed medium frame watching street steam swirl gently."},
				{"index": 5, "title": "裙摆腰带细节", "shot_size": "近景", "camera_movement": "定机", "duration_sec": 1, "visual_prompt": "【近景】黑色金属腰带扣凝立正中，布面湿润反光", "motion_prompt": "Close lens resting firmly upon polished coat buckle."},
				{"index": 6, "title": "背光剪影静止", "shot_size": "全景", "camera_movement": "定机", "duration_sec": 2, "visual_prompt": "【全景】逆光招牌前方长风衣剪影原地站立未移动", "motion_prompt": "Locked full shot capturing glowing pink sign bokeh."},
				{"index": 7, "title": "领口微距写照", "shot_size": "微距", "camera_movement": "定机", "duration_sec": 2, "visual_prompt": "【微距】立领褶皱处几滴冷水停驻，丝毫未见晃动", "motion_prompt": "Crisp collar close-up showing still water beads gleaming."},
				{"index": 8, "title": "鞋尖静止点地", "shot_size": "低角", "camera_movement": "定机", "duration_sec": 1, "visual_prompt": "【低角】亮面黑色短靴原地站在斑马线白漆旁未动", "motion_prompt": "Low ground camera resting silently on wet leather toes."},
				{"index": 9, "title": "长街尾声独站", "shot_size": "远景", "camera_movement": "定机", "duration_sec": 2, "visual_prompt": "【远景】雨雾末端独自凝立保持同一姿势直到画面暗下", "motion_prompt": "Distant fade holding over lonely soaked intersection."},
			}
			b, _ := json.Marshal(map[string]any{"title": "静止写真误区", "style_bible": "赛博雨夜", "shots": stalledShots})
			return string(b), "stop", http.StatusOK
		}
		if len(req.Messages) > 1 {
			if s, ok := req.Messages[1].Content.(string); ok {
				secondReqUserMsg = s
			}
		}
		progressedShots := []map[string]any{
			{"index": 1, "story_beat": "起·雨夜驻足", "title": "十字路口停步", "shot_size": "大远景", "camera_movement": "推进", "duration_sec": 2, "visual_prompt": "【大远景】女子在霓虹十字路口短暂停步仰望高楼灯海", "motion_prompt": "Slow descending push-in tracking cold mist drifting over soaked crossroad."},
			{"index": 2, "story_beat": "起·来电亮屏", "title": "口袋震动取机", "shot_size": "特写", "camera_movement": "定机", "duration_sec": 2, "visual_prompt": "【微距特写】手掌抽出震动手机，屏幕亮起陌生旧址导航提示", "motion_prompt": "Tight focus onto bright screen notifications flickering under falling drops."},
			{"index": 3, "story_beat": "承·决意转身", "title": "收起手机迈步", "shot_size": "中景", "camera_movement": "跟拍", "duration_sec": 1, "visual_prompt": "【中景侧拍】女子锁屏收起手机，果断转身沿人行道快步前行", "motion_prompt": "Side tracking pan as the protagonist turns briskly down the rain-slicked sidewalk."},
			{"index": 4, "story_beat": "承·穿街过巷", "title": "穿过斑马线车流", "shot_size": "全景", "camera_movement": "横摇", "duration_sec": 2, "visual_prompt": "【全景跟拍】身影穿过斑马线与黄色出租车前灯交错，风衣随步伐掀开", "motion_prompt": "Wide lateral dolly pacing hurried steps past glowing passing headlights."},
			{"index": 5, "story_beat": "转·发现书店", "title": "巷尾暖窗线索", "shot_size": "远景", "camera_movement": "推镜", "duration_sec": 1, "visual_prompt": "【远景推进】黑暗小巷尽头一扇透出橙黄灯火的旧书店橱窗映入视线", "motion_prompt": "Steady forward push drawing near an inviting amber storefront down the alley."},
			{"index": 6, "story_beat": "转·推门入室", "title": "推开挂铃木门", "shot_size": "过肩视角", "camera_movement": "跟拍", "duration_sec": 2, "visual_prompt": "【过肩跟拍】右手推开挂着铜铃的木门步入干燥温暖的书香空间", "motion_prompt": "Over-the-shoulder glide crossing threshold as warm tungsten glow wraps the coat."},
			{"index": 7, "story_beat": "高潮·旧物重逢", "title": "柜台翻开笔记本", "shot_size": "近景", "camera_movement": "俯拍", "duration_sec": 2, "visual_prompt": "【近景俯拍】女子走到原木柜台伸手翻开桌上留存的泛黄手写笔记本", "motion_prompt": "Downward close shot framing damp fingers turning aged ink-stained pages slowly."},
			{"index": 8, "story_beat": "高潮·释怀微笑", "title": "抬头舒眉落泪微笑", "shot_size": "特写", "camera_movement": "定机", "duration_sec": 1, "visual_prompt": "【面部特写】暖光照亮泛红眼角，她读完末页终于释怀舒展眉宇微笑", "motion_prompt": "Intimate facial hold as tense brow softens into a quiet relieved smile."},
			{"index": 9, "story_beat": "合·暖窗收束", "title": "倚窗喝热茶望雨", "shot_size": "远景", "camera_movement": "拉镜", "duration_sec": 2, "visual_prompt": "【远景拉镜】店内暖灯下女子捧热茶落座靠窗，窗外蓝色夜雨安静滑落", "motion_prompt": "Slow backward pull-away revealing calm warm interior glowing beside pouring blue rain."},
		}
		b, _ := json.Marshal(map[string]any{"title": "雨夜旧书店寻踪", "style_bible": "赛博冷雨对比暖黄书店室内光", "shots": progressedShots})
		return string(b), "stop", http.StatusOK
	}

	recPlan, envPlan := env.doJSON(t, http.MethodPost, "/api/v1/images/grid-storyboard/plan", map[string]any{
		"story_prompt": "25岁东亚女性，黑湿发深炭灰防水风衣，站在霓虹雨夜城市街道中，孤独抽离感", "grid_count": 9, "aspect_ratio": "16:9",
	})
	if recPlan.Code != http.StatusOK {
		t.Fatalf("/plan 失败: %d %s", recPlan.Code, recPlan.Body.String())
	}
	pData := envPlan.Data.(map[string]any)
	if pData["repaired"] != true {
		t.Fatalf("全原地静态摆拍+缺 story_beat 应触发 repaired=true 自修，实际: %+v", pData["repaired"])
	}
	if strings.Contains(secondReqUserMsg, "MARKER_STALLED_SEED") {
		t.Fatalf("二轮重写禁止附带首轮未达标种子镜头，避免模型惯性复读！")
	}
	shots := pData["shots"].([]any)
	if sb0 := shots[0].(map[string]any)["story_beat"]; sb0 != "起·雨夜驻足" {
		t.Fatalf("期望返回 story_beat，实际: %+v", shots[0])
	}
}
