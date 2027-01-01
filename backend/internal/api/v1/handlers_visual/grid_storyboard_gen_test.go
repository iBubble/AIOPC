package handlers_visual

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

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

	// 2. 同步一键生成 6 宫格整图（默认开启 consistency_anchor：生成 1 张 Z-Image master_anchor，6 个含主角格全走 Qwen-Edit）
	recGen, envGen := env.doJSON(t, http.MethodPost, "/api/v1/images/grid-storyboard/generate", map[string]any{
		"title": "霓虹咖啡馆", "story_prompt": "雨夜侦探", "grid_count": 6, "aspect_ratio": "16:9",
		"layout_mode": "seamless", "shots": planShots, "sync": true,
	})
	if recGen.Code != http.StatusOK {
		t.Fatalf("/generate 失败: %d %s", recGen.Code, recGen.Body.String())
	}
	genData := envGen.Data.(map[string]any)
	sheetAsset := genData["sheet_asset"].(map[string]any)
	sheetID := sheetAsset["id"].(string)
	if genData["master_anchor_asset_id"] == "" {
		t.Fatalf("无参考图默认锚定必须生成 master_anchor_asset_id: %+v", genData)
	}
	vl, _ := genData["visual_lock"].(map[string]any)
	if vl == nil || vl["art_style"] == "" {
		t.Fatalf("应返回结构化 visual_lock.art_style: %+v", genData)
	}
	env.mu.Lock()
	zCnt, qCnt := len(env.zCalls), len(env.qEditLogs)
	env.mu.Unlock()
	if zCnt != 1 || qCnt != 6 {
		t.Fatalf("定妆主视觉锚定期望 1 次 Z-Image(master_anchor) + 6 次 Qwen-Edit，实际 z=%d q=%d", zCnt, qCnt)
	}

	// 3. 保存修改每镜提示词与节拍 + 单格重绘（需继续复用 master_anchor 走 Qwen-Edit） + 素材库查询不暴露 anchor 资产
	recPatch, envPatch := env.doJSON(t, http.MethodPatch, "/api/v1/images/grid-storyboard/"+sheetID+"/shots", map[string]any{
		"shots": []map[string]any{{"index": 2, "story_beat": "起·发现暗记", "motion_prompt": "Updated subtle pan right across espresso machine."}},
	})
	if recPatch.Code != http.StatusOK || len(envPatch.Data.(map[string]any)["shots"].([]any)) != 6 {
		t.Fatalf("PATCH /shots 失败: %d %s", recPatch.Code, recPatch.Body.String())
	}
	env.mu.Lock()
	qBeforeRegen := len(env.qEditLogs)
	env.mu.Unlock()
	recRegen, _ := env.doJSON(t, http.MethodPost, "/api/v1/images/grid-storyboard/"+sheetID+"/regenerate-cell", map[string]any{
		"shot_index": 2, "visual_prompt": "Tight close-up of detective's eyes reflecting neon espresso glow",
	})
	if recRegen.Code != http.StatusOK {
		t.Fatalf("/regenerate-cell 失败: %d %s", recRegen.Code, recRegen.Body.String())
	}
	env.mu.Lock()
	qAfterRegen := len(env.qEditLogs)
	env.mu.Unlock()
	if qAfterRegen != qBeforeRegen+1 {
		t.Fatalf("单格重绘含主角镜必须复用 master_anchor 走 Qwen-Edit，实际 qBefore=%d qAfter=%d", qBeforeRegen, qAfterRegen)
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
	for _, rawItem := range envLib.Data.(map[string]any)["items"].([]any) {
		it := rawItem.(map[string]any)
		if it["source_tag"] == "grid_storyboard_anchor" || it["source_tag"] == "grid_storyboard_cell" {
			t.Fatalf("宫格素材库列表严禁暴露内部 anchor/cell 资产: %+v", it)
		}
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

	// 2. 显式关闭 consistency_anchor=false：6 镜全部走 Z-Image-Turbo 多机位且每格 seed 互异并注入视觉锁
	sixShots := pData["shots"].([]any)[:6]
	env.mu.Lock()
	env.zCalls = nil
	env.qEditLogs = nil
	env.mu.Unlock()
	recGenDefault, _ := env.doJSON(t, http.MethodPost, "/api/v1/images/grid-storyboard/generate", map[string]any{
		"title": "关闭锚定多机位", "story_prompt": "雨夜漫步", "grid_count": 6, "aspect_ratio": "16:9", "consistency_anchor": false, "shots": sixShots, "sync": true,
	})
	if recGenDefault.Code != http.StatusOK {
		t.Fatalf("关闭锚定生成失败: %d %s", recGenDefault.Code, recGenDefault.Body.String())
	}
	env.mu.Lock()
	zCalls := append([]map[string]any(nil), env.zCalls...)
	qLen := len(env.qEditLogs)
	env.mu.Unlock()
	if len(zCalls) != 6 || qLen != 0 {
		t.Fatalf("关闭锚定时应全走 Z-Image-Turbo 多机位 (z=6, q=0)，实际 z=%d q=%d", len(zCalls), qLen)
	}
	seenSeeds := map[float64]bool{}
	for _, zc := range zCalls {
		sd, ok := zc["seed"].(float64)
		if !ok || seenSeeds[sd] {
			t.Fatalf("各格必须传递互异 seed，当前重复或缺失: %+v", zCalls)
		}
		seenSeeds[sd] = true
	}

	// 3. 默认开启强一致锚定（不传 consistency_anchor）：先生成 1 张 master_anchor，纯空镜(#5 橱窗微距)不传主角锚点走 Z-Image，其余 5 格含动作/背影/特写全走 Qwen-Edit 保证画风场景形象统一
	env.mu.Lock()
	env.zCalls = nil
	env.qEditLogs = nil
	env.mu.Unlock()
	recAnchor, _ := env.doJSON(t, http.MethodPost, "/api/v1/images/grid-storyboard/generate", map[string]any{
		"title": "默认全片强锚定", "story_prompt": "雨夜漫步", "grid_count": 6, "aspect_ratio": "16:9", "shots": sixShots, "sync": true,
	})
	if recAnchor.Code != http.StatusOK {
		t.Fatalf("默认强锚定生成失败: %d", recAnchor.Code)
	}
	env.mu.Lock()
	zAnchorCnt, qAnchorCnt := len(env.zCalls), len(env.qEditLogs)
	qLogs := append([]map[string]any(nil), env.qEditLogs...)
	env.mu.Unlock()
	// sixShots 中：1 次 master_anchor(Z-Image) + #2(手部手机微距, Z-Image) + #5(橱窗微距空镜, Z-Image) = 3 次 Z-Image；#1,#3,#4,#6 共 4 格走 Qwen-Edit
	if zAnchorCnt != 3 || qAnchorCnt != 4 {
		t.Fatalf("默认强锚定仅纯空镜/道具微距跳过人物锚点（期望 z=3 q=4），实际 z=%d q=%d", zAnchorCnt, qAnchorCnt)
	}
	trueVal := true
	if !shotNeedsProtagonistAnchor(gridStoryboardShotMeta{Title: "手部手机亮屏", VisualPrompt: "【微距近景】手机屏幕", HasProtagonist: &trueVal}) {
		t.Fatalf("显式标定 has_protagonist=true 时应尊重用户/VLM 切换走锚定路径")
	}
	for _, ql := range qLogs {
		if pr, _ := ql["prompt"].(string); strings.Contains(pr, "彻底改变参考图的背景布局") {
			t.Fatalf("editPrompt 不得再出现冲突的彻底改变背景布局指令: %s", pr)
		}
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

func TestGridPlanConsistencyCheckDetectsDriftAndRepairs(t *testing.T) {
	env := newV2TestEnv(t, "ws_v2_grid_cons")
	defer env.closeFn()

	var secondReqUserMsg string
	env.onChat = func(idx int, req srvor.ChatRequest) (string, string, int) {
		if idx == 0 {
			// 首轮虽然故事线完整且互异，但第4/7镜擅自切到海滩、第6镜混入美漫肌肉画风、第3镜背心短裤变裙摆
			driftShots := []map[string]any{
				{"index": 1, "story_beat": "起·起跑器蓄势", "title": "起跑器预备", "shot_size": "全景", "camera_movement": "跟拍", "duration_sec": 2, "visual_prompt": "【全景低机位】红褐色体育场塑胶跑道起点，银灰短发年轻女子穿荧光黄运动背心与黑色运动短裤俯身起跑", "motion_prompt": "Low-angle tracking hold as the sprinter tenses over starting blocks."},
				{"index": 2, "story_beat": "承·起跑加速", "title": "蹬离起跑器", "shot_size": "中景", "camera_movement": "横摇", "duration_sec": 2, "visual_prompt": "【中景侧面】同一红色塑胶跑道上女子奋力蹬地冲出，发丝微扬，阳光照亮手臂", "motion_prompt": "Crisp lateral pan following explosive launch forward from the blocks."},
				{"index": 3, "story_beat": "承·摆臂提速", "title": "换装飘逸瞬间", "shot_size": "近景", "camera_movement": "推进", "duration_sec": 1, "visual_prompt": "【近景跟拍】女跑者突然身穿荧光黄裙摆在跑道飞奔，发尾高高扬起", "motion_prompt": "Forward dolly-in tracking rapid arm swing down the straight track."},
				{"index": 4, "story_beat": "转·沙滩长跑", "title": "海滩人群奔跑", "shot_size": "全景", "camera_movement": "跟拍", "duration_sec": 2, "visual_prompt": "【全景正面】海滩细软金色沙滩上女子在海浪椰树旁奔跑，身后大批跑者追赶", "motion_prompt": "Wide tracking pull-back across sandy shore under bright coastal sunlight."},
				{"index": 5, "story_beat": "转·汗水特写", "title": "直道面部坚持", "shot_size": "特写", "camera_movement": "定机", "duration_sec": 1, "visual_prompt": "【面部特写】塑胶跑道上女跑者眉头微蹙汗珠顺脸颊滑落，眼神聚焦前方", "motion_prompt": "Tight steady facial close-up holding focused determination during sprint."},
				{"index": 6, "story_beat": "高潮·弯道并肩", "title": "弯道对抗", "shot_size": "中景", "camera_movement": "横摇", "duration_sec": 2, "visual_prompt": "【中景侧面】美漫粗黑线条夸张肌肉男跑者与女子在弯道并肩竞速冲刺", "motion_prompt": "Dynamic side tracking glide matching stride intensity along the curve."},
			}
			b, _ := json.Marshal(map[string]any{
				"title":       "塑胶跑道冲刺",
				"style_bible": "写实实拍体育场红色塑胶跑道",
				"visual_lock": map[string]any{
					"art_style":        defaultPhotorealGridArtStyle,
					"character_design": "银灰齐肩短发青年女性，穿荧光黄紧身运动背心与黑色运动短裤、白跑鞋",
					"primary_scene":    "阳光明媚的室外标准体育场红色塑胶跑道与白色分道线、看台",
					"lighting_palette": "午后温暖自然日光逆光，高真实度摄影对比",
				},
				"shots": driftShots,
			})
			return string(b), "stop", http.StatusOK
		}
		if len(req.Messages) > 1 {
			if s, ok := req.Messages[1].Content.(string); ok {
				secondReqUserMsg = s
			}
		}
		cleanShots := []map[string]any{
			{"index": 1, "story_beat": "起·起跑器蓄势", "title": "起跑器蓄势", "shot_size": "全景", "camera_movement": "定机", "duration_sec": 2, "has_protagonist": true, "scene_zone": "起点区", "visual_prompt": "【全景低机位】红色塑胶跑道起点线，银灰短发女跑者穿荧光黄背心黑短裤踩稳起跑器", "motion_prompt": "Low hold framing focused starting stance on red synthetic track."},
			{"index": 2, "story_beat": "起·起跑冲出", "title": "蹬离起跑瞬间", "shot_size": "中景", "camera_movement": "横摇", "duration_sec": 2, "has_protagonist": true, "scene_zone": "加速段", "visual_prompt": "【中景侧面】同一体育场塑胶跑道起点前方，女跑者爆发蹬地腾空跃出，尘粒微扬", "motion_prompt": "Crisp pan following explosive drive out of starting blocks."},
			{"index": 3, "story_beat": "承·高速直道", "title": "直道摆臂提速", "shot_size": "近景", "camera_movement": "跟拍", "duration_sec": 1, "has_protagonist": true, "scene_zone": "直道中段", "visual_prompt": "【近景侧面】体育场看台虚化背景前，荧光黄背心女跑者稳步高速摆臂前进", "motion_prompt": "Smooth parallel dolly tracking steady rhythmic arm swing."},
			{"index": 4, "story_beat": "转·跑道耐力", "title": "迈步压线特写", "shot_size": "微距", "camera_movement": "跟拍", "duration_sec": 2, "has_protagonist": false, "scene_zone": "白色分道线", "visual_prompt": "【微距仰拍】白色跑鞋高速踩踏红色塑胶跑道白漆边线，颗粒质感与阳光阴影清晰", "motion_prompt": "Low tracking macro gliding beside rapid running shoes on red track."},
			{"index": 5, "story_beat": "高潮·全力冲刺", "title": "汗水神情冲刺", "shot_size": "特写", "camera_movement": "推镜", "duration_sec": 1, "has_protagonist": true, "scene_zone": "最后三十米", "visual_prompt": "【面部特写】跑道暖阳逆光下，银灰短发湿贴额角，女跑者内眉微蹙咬牙冲向终点", "motion_prompt": "Gentle push-in capturing sweat sheen and resolute sprint gaze."},
			{"index": 6, "story_beat": "合·撞线余韵", "title": "撞线抬头微笑", "shot_size": "远景", "camera_movement": "拉镜", "duration_sec": 2, "has_protagonist": true, "scene_zone": "终点线", "visual_prompt": "【远景拉镜】红色跑道终点白线前，女跑者减速慢走抬头迎向金色夕阳舒展微笑", "motion_prompt": "Slow pull-back revealing full stadium track bathed in warm golden light."},
		}
		b, _ := json.Marshal(map[string]any{
			"title": "体育场冲刺短片",
			"visual_lock": map[string]any{
				"art_style":        defaultPhotorealGridArtStyle,
				"character_design": "银灰齐肩短发青年女性，荧光黄运动背心与黑色运动短裤",
				"primary_scene":    "室外体育场红色塑胶跑道",
				"lighting_palette": "午后晴朗暖日光",
			},
			"shots": cleanShots,
		})
		return string(b), "stop", http.StatusOK
	}

	recPlan, envPlan := env.doJSON(t, http.MethodPost, "/api/v1/images/grid-storyboard/plan", map[string]any{
		"story_prompt": "跑步", "grid_count": 6, "aspect_ratio": "16:9",
	})
	if recPlan.Code != http.StatusOK {
		t.Fatalf("/plan 失败: %d %s", recPlan.Code, recPlan.Body.String())
	}
	pData := envPlan.Data.(map[string]any)
	if pData["repaired"] != true {
		t.Fatalf("跨画风+跳海滩+换裙装必须触发 consistency 自修 repaired=true，实际: %+v", pData["repaired"])
	}
	if !strings.Contains(secondReqUserMsg, "沙滩") && !strings.Contains(secondReqUserMsg, "海滩") {
		t.Fatalf("二轮修正指令应明确指出海滩异地漂移问题: %s", secondReqUserMsg)
	}
	if !strings.Contains(secondReqUserMsg, "美漫") {
		t.Fatalf("二轮修正指令应明确指出美漫冲突画风问题: %s", secondReqUserMsg)
	}
}

func TestGridGenerateWithUserRefsUsesSceneAnchorAndPreservesOnRegen(t *testing.T) {
	env := newV2TestEnv(t, "ws_v2_grid_refs")
	defer env.closeFn()
	ctx := context.Background()

	refPNG := makeOpaqueRGBPNG(t, 96, 96)
	refAst, err := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_ref", "image", "upload", "runner_ref.png", "image/png", "", "", refPNG, nil)
	if err != nil {
		t.Fatalf("预置参考图资产失败: %v", err)
	}

	var planUserMsgHasImage bool
	env.onChat = func(idx int, req srvor.ChatRequest) (string, string, int) {
		if len(req.Messages) > 1 {
			if parts, ok := req.Messages[1].Content.([]any); ok {
				for _, p := range parts {
					if mp, ok := p.(map[string]any); ok && mp["type"] == "image_url" {
						planUserMsgHasImage = true
					}
				}
			}
		}
		shots := []map[string]any{
			{"index": 1, "story_beat": "起·备跑", "title": "起点准备", "shot_size": "全景", "camera_movement": "定机", "duration_sec": 2, "has_protagonist": true, "visual_prompt": "【全景】体育场塑胶跑道起点女跑者预备起跑", "motion_prompt": "Wide static hold framing runner poised on red track."},
			{"index": 2, "story_beat": "承·起跑", "title": "加速冲刺", "shot_size": "中景", "camera_movement": "跟拍", "duration_sec": 2, "has_protagonist": true, "visual_prompt": "【中景】同跑道上女跑者快速摆臂冲刺向前", "motion_prompt": "Smooth side tracking following runner along same straightaway."},
			{"index": 3, "story_beat": "合·收束", "title": "终点微笑", "shot_size": "近景", "camera_movement": "推镜", "duration_sec": 2, "has_protagonist": true, "visual_prompt": "【近景】冲过白线后女跑者呼吸平稳舒展微笑", "motion_prompt": "Slow push-in as runner slows past finish line calmly."},
		}
		// 填充至 6 镜以满足 grid_count=6
		for i := 4; i <= 6; i++ {
			shots = append(shots, map[string]any{
				"index": i, "story_beat": fmt.Sprintf("转·第%d拍", i), "title": fmt.Sprintf("镜%02d", i),
				"shot_size": "中景", "camera_movement": "横摇", "duration_sec": 1, "has_protagonist": true,
				"visual_prompt": fmt.Sprintf("【中景第%d视角】跑道不同方位展示统一女跑者姿态与光影变化", i),
				"motion_prompt": fmt.Sprintf("Smooth camera move number %d across track lanes.", i),
			})
		}
		b, _ := json.Marshal(map[string]any{
			"title": "参考图一致性冲刺",
			"visual_lock": map[string]any{
				"art_style":        defaultPhotorealGridArtStyle,
				"character_design": "参考图银发运动背心女性",
				"primary_scene":    "红色塑胶跑道体育场",
				"lighting_palette": "晴朗自然午后日光",
			},
			"shots": shots,
		})
		return string(b), "stop", http.StatusOK
	}

	recPlan, envPlan := env.doJSON(t, http.MethodPost, "/api/v1/images/grid-storyboard/plan", map[string]any{
		"story_prompt": "延续参考图人物在塑胶跑道跑步", "grid_count": 6, "aspect_ratio": "16:9", "reference_asset_ids": []string{refAst.ID},
	})
	if recPlan.Code != http.StatusOK || !planUserMsgHasImage {
		t.Fatalf("/plan 应接收参考图发起多模态 VLM 请求: code=%d hasImg=%v", recPlan.Code, planUserMsgHasImage)
	}
	planShots := envPlan.Data.(map[string]any)["shots"].([]any)

	recGen, envGen := env.doJSON(t, http.MethodPost, "/api/v1/images/grid-storyboard/generate", map[string]any{
		"title": "带参考图宫格", "story_prompt": "延续参考图人物在塑胶跑道跑步", "grid_count": 6, "aspect_ratio": "16:9",
		"reference_asset_ids": []string{refAst.ID}, "shots": planShots, "sync": true,
	})
	if recGen.Code != http.StatusOK {
		t.Fatalf("/generate 失败: %d %s", recGen.Code, recGen.Body.String())
	}
	genData := envGen.Data.(map[string]any)
	sheetID := genData["sheet_asset"].(map[string]any)["id"].(string)
	if genData["scene_anchor_asset_id"] == "" || genData["scene_anchor_is_empty"] != true {
		t.Fatalf("带用户参考图模式应生成纯无人空镜 scene_anchor 并标记 scene_anchor_is_empty=true: %+v", genData)
	}
	doneShots, _ := genData["shots"].([]any)
	if len(doneShots) > 0 && doneShots[0].(map[string]any)["asset_id"] == genData["scene_anchor_asset_id"] {
		t.Fatalf("scene_anchor_asset_id 绝不能复用第 1 格人物动作图: %+v", genData["scene_anchor_asset_id"])
	}
	env.mu.Lock()
	zCnt := len(env.zCalls)
	qLogs := append([]map[string]any(nil), env.qEditLogs...)
	env.mu.Unlock()
	if zCnt != 1 || len(qLogs) != 6 {
		t.Fatalf("带参考图应先调 1 次 Z-Image 生成纯空镜环境板，再 6 格全走 Qwen-Edit，期望 z=1 q=6，实际 z=%d q=%d", zCnt, len(qLogs))
	}
	if toInt(qLogs[0]["image_count"]) != 2 || toInt(qLogs[1]["image_count"]) != 2 {
		t.Fatalf("带参考图第1~6格均应传 2 图(用户参考+纯无人空镜板)，实际: %+v", qLogs[:2])
	}
	if p0, _ := qLogs[0]["prompt"].(string); !strings.HasPrefix(p0, "【全新分镜动态重拍") || !strings.Contains(p0, "起点准备") && !strings.Contains(p0, "预备起跑") {
		t.Fatalf("Qwen-Edit 提示词必须动作置顶优先于锚点尾注，实际: %s", p0)
	}

	// 单格重绘第 3 格必须恢复 userRefs + sceneAnchor 两张图走 Qwen-Edit
	env.mu.Lock()
	env.qEditLogs = nil
	env.mu.Unlock()
	recRegen, _ := env.doJSON(t, http.MethodPost, "/api/v1/images/grid-storyboard/"+sheetID+"/regenerate-cell", map[string]any{
		"shot_index": 3, "visual_prompt": "【近景】冲过白线后女跑者呼吸平稳舒展微笑",
	})
	if recRegen.Code != http.StatusOK {
		t.Fatalf("带参考图单格重绘失败: %d %s", recRegen.Code, recRegen.Body.String())
	}
	env.mu.Lock()
	regenLogs := append([]map[string]any(nil), env.qEditLogs...)
	env.mu.Unlock()
	if len(regenLogs) != 1 || toInt(regenLogs[0]["image_count"]) != 2 {
		t.Fatalf("带参考图单格重绘必须自动恢复原用户参考图+scene_anchor (image_count=2)，实际: %+v", regenLogs)
	}
}

func TestNormalizeVisualLockNoDoubleNesting(t *testing.T) {
	nestedBible := "画风：写实电影实拍；主角定妆：银灰短发年轻女性，白运动背心深灰短裤；主场景：红色塑胶跑道；光影色调：午后暖阳逆光"
	lock, outBible := normalizeVisualLock(gridVisualLock{}, nestedBible, "", "跑步", "")
	if strings.Contains(lock.CharacterDesign, "画风：") || strings.Contains(lock.PrimaryScene, "主角定妆：") {
		t.Fatalf("normalizeVisualLock 不得发生前缀套娃污染: %+v", lock)
	}
	if lock.CharacterDesign != "银灰短发年轻女性，白运动背心深灰短裤" || lock.PrimaryScene != "红色塑胶跑道" {
		t.Fatalf("未能正确从 style_bible 解析结构化字段: %+v", lock)
	}
	if strings.Count(outBible, "主角定妆：") != 1 {
		t.Fatalf("格式化输出不应重复包含多个主角定妆标签: %s", outBible)
	}
}

func TestGridGenerateWithRefImageAutoReplansConflictingShots(t *testing.T) {
	env := newV2TestEnv(t, "ws_v2_grid_ref_conflict")
	defer env.closeFn()
	ctx := context.Background()

	refPNG := makeOpaqueRGBPNG(t, 96, 96)
	refAst, err := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_rc", "image", "upload", "silver_girl.png", "image/png", "", "", refPNG, nil)
	if err != nil {
		t.Fatalf("预置参考图失败: %v", err)
	}

	env.onChat = func(idx int, req srvor.ChatRequest) (string, string, int) {
		sys := ""
		if len(req.Messages) > 0 {
			sys, _ = req.Messages[0].Content.(string)
		}
		if strings.Contains(sys, "视觉资产分析员") {
			return `{"summary":"20岁银灰色短发年轻女性，白丝带发饰","gender":"female","hair_desc":"银灰色齐肩短发","original_outfit":"白色比基尼","original_scene":"热带海滩"}`, "stop", http.StatusOK
		}
		var good []map[string]any
		for i := 1; i <= 6; i++ {
			good = append(good, map[string]any{
				"index": i, "story_beat": fmt.Sprintf("第%d拍", i), "title": fmt.Sprintf("女跑者镜%d", i),
				"shot_size": "中景", "camera_movement": "跟拍", "duration_sec": 2, "has_protagonist": true,
				"visual_prompt": fmt.Sprintf("【中景第%d机位】红色塑胶跑道体育场，保留图1银灰色短发年轻女性五官发型，穿白色运动背心与黑色运动短裤奔跑", i),
				"motion_prompt": fmt.Sprintf("Smooth tracking shot %d of female sprinter along red track.", i),
			})
		}
		b, _ := json.Marshal(map[string]any{
			"title": "银发女跑者百米冲刺",
			"visual_lock": map[string]any{
				"art_style":        defaultPhotorealGridArtStyle,
				"character_design": "图1银灰色短发年轻女性，五官精致，穿白色运动背心与黑色运动短裤",
				"primary_scene":    "标准体育场红色塑胶跑道",
				"lighting_palette": "午后自然暖阳",
			},
			"shots": good,
		})
		return string(b), "stop", http.StatusOK
	}

	// 模拟传入冲突旧分镜（把参考图女性错写成了“男性22岁黑色短碎发”）且传入 consistency_anchor=false
	staleMaleShots := make([]map[string]any, 0, 6)
	for i := 1; i <= 6; i++ {
		staleMaleShots = append(staleMaleShots, map[string]any{
			"index": i, "story_beat": fmt.Sprintf("旧第%d拍", i), "title": fmt.Sprintf("男子镜%d", i),
			"shot_size": "中景", "camera_movement": "定机", "duration_sec": 2,
			"visual_prompt": fmt.Sprintf("【中景%d】男性22岁黑色短碎发穿白背心红短裤在红色塑胶跑道奔跑", i),
			"motion_prompt": fmt.Sprintf("Tracking shot %d of male runner on track.", i),
		})
	}
	recGen, envGen := env.doJSON(t, http.MethodPost, "/api/v1/images/grid-storyboard/generate", map[string]any{
		"title": "测试防变脸", "story_prompt": "图1人物百米赛跑，最后夺冠", "style_bible": "男性22岁黑色短碎发",
		"grid_count": 6, "aspect_ratio": "16:9", "consistency_anchor": false,
		"reference_asset_ids": []string{refAst.ID}, "shots": staleMaleShots, "sync": true,
	})
	if recGen.Code != http.StatusOK {
		t.Fatalf("/generate 失败: %d %s", recGen.Code, recGen.Body.String())
	}
	genData := envGen.Data.(map[string]any)
	if genData["scene_anchor_asset_id"] == "" || genData["scene_anchor_is_empty"] != true {
		t.Fatalf("传入参考图时必须强制开启双锚定并生成纯无人空镜 scene_anchor: %+v", genData)
	}
	env.mu.Lock()
	zCnt2 := len(env.zCalls)
	qLogs := append([]map[string]any(nil), env.qEditLogs...)
	env.mu.Unlock()
	if zCnt2 != 1 || len(qLogs) != 6 {
		t.Fatalf("期望 1 次 Z-Image(纯空镜) + 6 格 Qwen-Edit，实际 z=%d q=%d", zCnt2, len(qLogs))
	}
	for i, ql := range qLogs {
		p, _ := ql["prompt"].(string)
		if strings.Contains(p, "黑色短碎发") || !strings.Contains(p, "银灰色短发年轻女性") {
			t.Fatalf("第 %d 格未能触发防变脸自动重拆仍携带错误男性黑发提示词: %s", i+1, p)
		}
	}
}

func TestGridPlanKeepOriginalOutfitNotBlockedByStaleStyleNotes(t *testing.T) {
	keepPrompt := "此主角参加百米赛跑，不要修改原本服装，最后超越成为第一名"
	if !userRequestsKeepOriginalOutfit(keepPrompt) {
		t.Fatalf("期望识别出保留原服装意图: %s", keepPrompt)
	}
	if userRequestsKeepOriginalOutfit("主角参加百米赛跑，最后夺冠") {
		t.Fatalf("普通剧情提示不应误判为保留原服装")
	}

	staleStyleNotes := "主角身着荧光黄运动背心与黑色短裤，脚踩白色钉鞋"
	lock := gridVisualLock{
		ArtStyle:        defaultPhotorealGridArtStyle,
		CharacterDesign: "银灰色短发年轻女性，保留图1原本白色比基尼与薄纱罩衫",
		PrimaryScene:    "标准体育场红色塑胶跑道",
		LightingPalette: "清晨柔和阳光",
	}
	shots := []gridStoryboardShotMeta{
		{
			Index:          1,
			Title:          "起点俯身蓄势",
			ShotSize:       "中景",
			CameraMovement: "推镜",
			VisualPrompt:   "【中景俯拍】红色塑胶跑道起跑器旁，银灰短发年轻女性身着白色比基尼与薄纱罩衫准备起跑",
			MotionPrompt:   "Slow push-in as runner prepares at starting blocks.",
		},
	}
	refID := &gridRefIdentity{
		Summary:        "20岁银灰色短发年轻女性",
		Gender:         "female",
		HairDesc:       "银灰色短发",
		OriginalOutfit: "白色比基尼与薄纱罩衫",
		OriginalScene:  "热带海滩",
	}
	ok, reasons := validateGridPlanConsistency(shots, lock, keepPrompt, staleStyleNotes, refID)
	if !ok {
		t.Fatalf("用户明确要求不要修改原本服装时不应因残留旧短裤提示而误拦比基尼原服，reasons=%v", reasons)
	}

	_, userMsg := buildGridPlanMessages(context.Background(), nil, keepPrompt, staleStyleNotes, "16:9", "", true, []*gridRefIdentity{refID}, false, 9, nil, nil)
	if !strings.Contains(userMsg, "保留原服装") || !strings.Contains(userMsg, "严禁擅自换装") || !strings.Contains(userMsg, "白色比基尼与薄纱罩衫") {
		t.Fatalf("buildGridPlanMessages 未生成最高优先级保留原服装约束: %s", userMsg)
	}
}

func TestGridResumeDiscardsLegacyPoseSceneAnchor(t *testing.T) {
	existing := map[int]gridStoryboardShotMeta{
		1: {Index: 1, AssetID: "ast_shot_01"},
		2: {Index: 2, AssetID: "ast_shot_02"},
	}
	// 1. 旧版任务将第 1 格人物动作图作为 scene_anchor 且无 scene_anchor_is_empty 标记 -> 必须抛弃
	legacyPayload := map[string]any{
		"scene_anchor_asset_id": "ast_shot_01",
	}
	if got := resolveSceneAnchorIDForResume(legacyPayload, existing); got != "" {
		t.Fatalf("旧版人物动作第1格 scene_anchor 必须被丢弃，实际返回=%q", got)
	}

	// 2. 即使带有 is_empty=true，只要 ID 与任何已生成单格资产相同，仍必须丢弃防混淆
	conflictedPayload := map[string]any{
		"scene_anchor_asset_id": "ast_shot_01",
		"scene_anchor_is_empty": true,
	}
	if got := resolveSceneAnchorIDForResume(conflictedPayload, existing); got != "" {
		t.Fatalf("与单格成图冲突的 scene_anchor 必须被丢弃，实际返回=%q", got)
	}

	// 3. 合法纯无人空镜环境板 -> 允许断点复用
	validPayload := map[string]any{
		"scene_anchor_asset_id": "ast_empty_scene_anchor",
		"scene_anchor_is_empty": true,
	}
	if got := resolveSceneAnchorIDForResume(validPayload, existing); got != "ast_empty_scene_anchor" {
		t.Fatalf("合法纯无人空镜锚点期望被复用，实际返回=%q", got)
	}
}

func TestGridStoryboardDynamicDurationAndContinuityPersistence(t *testing.T) {
	env := newV2TestEnv(t, "ws_v2_grid_dyn_dur")
	defer env.closeFn()

	env.onChat = func(_ int, _ srvor.ChatRequest) (string, string, int) {
		shots := []map[string]any{
			{"index": 1, "story_beat": "起·起跑预备", "title": "蓄势待发", "shot_size": "全景", "camera_movement": "推进", "duration_sec": 4, "continuous_with_prev": true, "visual_prompt": "【全景平视】阳光沙滩起点，银灰短发少女白色薄纱罩衫呈起跑预备姿", "motion_prompt": "Smooth dolly-in as hair flutters gently in the ocean breeze."},
			{"index": 2, "story_beat": "承·奋力起跑", "title": "爆发加速", "shot_size": "中景", "camera_movement": "跟拍", "duration_sec": 6, "continuous_with_prev": true, "visual_prompt": "【中景侧面】银灰短发少女蹬沙飞奔而出，沙粒在脚后扬起", "motion_prompt": "Dynamic side tracking glide following explosive forward sprint."},
			{"index": 3, "story_beat": "承·踩沙微距", "title": "足迹特写", "shot_size": "微距", "camera_movement": "横摇", "duration_sec": 3, "continuous_with_prev": false, "visual_prompt": "【微距空镜】赤足踩过金黄细沙泛起浪花水雾", "motion_prompt": "Crisp low macro pan over wet sand footprints."},
			{"index": 4, "story_beat": "转·全力追赶", "title": "疾跑追击", "shot_size": "中景", "camera_movement": "跟拍", "duration_sec": 4, "continuous_with_prev": false, "visual_prompt": "【中景正面】少女迎风疾跑，眼神坚定向前望", "motion_prompt": "Forward steadicam tracking holding steady gaze."},
			{"index": 5, "story_beat": "高潮·冲线跃起", "title": "极限超越", "shot_size": "特写", "camera_movement": "推镜", "duration_sec": 5, "continuous_with_prev": true, "visual_prompt": "【近景仰拍】少女奋力冲过白色终点线，发丝迎阳光飞舞", "motion_prompt": "Heroic upward tracking shot crossing the finish ribbon."},
			{"index": 6, "story_beat": "合·沙滩微笑", "title": "喜极而泣", "shot_size": "近景", "camera_movement": "拉镜", "duration_sec": 4, "continuous_with_prev": false, "visual_prompt": "【近景收尾】夕阳海岸前少女停步微笑喘息，眼中闪烁感动泪光", "motion_prompt": "Gentle pull-back resting on warm joyful expression at sunset."},
		}
		b, _ := json.Marshal(map[string]any{"title": "动态时长海滩冲刺", "style_bible": "阳光海滩银发少女实拍电影质感", "shots": shots})
		return string(b), "stop", http.StatusOK
	}

	recPlan, envPlan := env.doJSON(t, http.MethodPost, "/api/v1/images/grid-storyboard/plan", map[string]any{
		"story_prompt": "银发少女沙滩百米赛跑夺冠", "grid_count": 6, "aspect_ratio": "16:9",
	})
	if recPlan.Code != http.StatusOK {
		t.Fatalf("/plan 动态时长失败: %d %s", recPlan.Code, recPlan.Body.String())
	}
	pd := envPlan.Data.(map[string]any)
	if toInt(pd["recommended_duration_sec"]) != 26 {
		t.Fatalf("期望汇总动态总时长 26s(4+6+3+4+5+4)，实际 %v", pd["recommended_duration_sec"])
	}
	pShots := pd["shots"].([]any)
	if pShots[0].(map[string]any)["continuous_with_prev"] != false || pShots[1].(map[string]any)["continuous_with_prev"] != true || pShots[2].(map[string]any)["continuous_with_prev"] != false {
		t.Fatalf("continuous_with_prev 第1镜应强制false且其余透传: s1=%+v s2=%+v s3=%+v", pShots[0], pShots[1], pShots[2])
	}

	recGen, envGen := env.doJSON(t, http.MethodPost, "/api/v1/images/grid-storyboard/generate", map[string]any{
		"title": "动态时长宫格", "story_prompt": "银发少女沙滩赛跑", "grid_count": 6, "aspect_ratio": "16:9", "shots": pShots, "sync": true,
	})
	if recGen.Code != http.StatusOK {
		t.Fatalf("/generate 失败: %d %s", recGen.Code, recGen.Body.String())
	}
	sheetID := envGen.Data.(map[string]any)["sheet_asset"].(map[string]any)["id"].(string)

	contFalse := false
	recPatch, envPatch := env.doJSON(t, http.MethodPatch, "/api/v1/images/grid-storyboard/"+sheetID+"/shots", map[string]any{
		"shots": []map[string]any{{"index": 2, "duration_sec": 5, "continuous_with_prev": contFalse}},
	})
	if recPatch.Code != http.StatusOK || toInt(envPatch.Data.(map[string]any)["recommended_duration_sec"]) != 25 {
		t.Fatalf("PATCH 放开动态时长更新失败: %d %s", recPatch.Code, recPatch.Body.String())
	}

	recIns, envIns := env.doJSON(t, http.MethodPost, "/api/v1/videos/grid-storyboard/inspect-asset", map[string]any{"asset_id": sheetID})
	if recIns.Code != http.StatusOK || toInt(envIns.Data.(map[string]any)["recommended_duration_sec"]) != 25 {
		t.Fatalf("inspect-asset 期望回显动态总时长 25s: %d %s", recIns.Code, recIns.Body.String())
	}
}

func TestGridStoryboardRegenUpdatesVersionAndThumbCache(t *testing.T) {
	env := newV2TestEnv(t, "ws_v2_grid_ver")
	defer env.closeFn()

	env.onChat = func(_ int, _ srvor.ChatRequest) (string, string, int) {
		shots := make([]map[string]any, 0, 6)
		for i := 1; i <= 6; i++ {
			shots = append(shots, map[string]any{
				"index": i, "story_beat": "起·镜头", "title": fmt.Sprintf("镜%d", i),
				"shot_size": "中景", "camera_movement": "跟拍", "duration_sec": 4,
				"visual_prompt": fmt.Sprintf("阳光海滩第%d镜构图描述", i),
				"motion_prompt": fmt.Sprintf("Smooth beach shot %d", i),
			})
		}
		b, _ := json.Marshal(map[string]any{"title": "版本缓存验证", "style_bible": "电影实拍", "shots": shots})
		return string(b), "stop", http.StatusOK
	}
	_, envPlan := env.doJSON(t, http.MethodPost, "/api/v1/images/grid-storyboard/plan", map[string]any{
		"story_prompt": "沙滩跑步测试", "grid_count": 6, "aspect_ratio": "16:9",
	})
	planShots := envPlan.Data.(map[string]any)["shots"].([]any)

	recGen, envGen := env.doJSON(t, http.MethodPost, "/api/v1/images/grid-storyboard/generate", map[string]any{
		"title": "版本缓存测试图", "story_prompt": "沙滩跑步", "grid_count": 6, "aspect_ratio": "16:9", "shots": planShots, "sync": true,
	})
	if recGen.Code != http.StatusOK {
		t.Fatalf("/generate 失败: %d %s", recGen.Code, recGen.Body.String())
	}
	sheetID := envGen.Data.(map[string]any)["sheet_asset"].(map[string]any)["id"].(string)

	memGridMetaStore.RLock()
	rec := memGridMetaStore.items[sheetID]
	sheetAbsPath := ""
	if rec != nil {
		sheetAbsPath = rec.AbsPath
	}
	memGridMetaStore.RUnlock()
	if sheetAbsPath == "" {
		t.Fatalf("未找到整图物理路径: %s", sheetID)
	}
	thumbBefore, err := env.deps.Storage.EnsureImageThumbnail(sheetAbsPath, 480)
	if err != nil {
		t.Fatalf("首次缩略图生成失败: %v", err)
	}

	time.Sleep(5 * time.Millisecond)
	recRegen, envRegen := env.doJSON(t, http.MethodPost, "/api/v1/images/grid-storyboard/"+sheetID+"/regenerate-cell", map[string]any{
		"shot_index": 3, "visual_prompt": "阳光海滩第3镜重绘构图与动作",
	})
	if recRegen.Code != http.StatusOK {
		t.Fatalf("/regenerate-cell 失败: %d %s", recRegen.Code, recRegen.Body.String())
	}
	regenData := envRegen.Data.(map[string]any)
	verMs := toInt64(regenData["updated_at"])
	verStr := fmt.Sprintf("%d", verMs)
	if verMs <= 0 {
		t.Fatalf("/regenerate-cell 应返回正数 updated_at: %+v", regenData)
	}
	regenURL, _ := regenData["url"].(string)
	regenThumb, _ := regenData["thumbnail_url"].(string)
	if !strings.Contains(regenURL, "v="+verStr) || !strings.Contains(regenThumb, "v="+verStr) {
		t.Fatalf("/regenerate-cell URL 与缩略图必须包含版本戳 v=%s: url=%q thumb=%q", verStr, regenURL, regenThumb)
	}

	thumbAfter, err := env.deps.Storage.EnsureImageThumbnail(sheetAbsPath, 480)
	if err != nil || thumbAfter == thumbBefore {
		t.Fatalf("覆写整图 PNG 后 EnsureImageThumbnail 应生成新缓存缩略图路径: before=%q after=%q err=%v", thumbBefore, thumbAfter, err)
	}
	if _, stErr := os.Stat(thumbAfter); stErr != nil {
		t.Fatalf("新缩略图文件应存在: %v", stErr)
	}

	recLib, envLib := env.doJSON(t, http.MethodGet, "/api/v1/images/grid-storyboard/library", nil)
	if recLib.Code != http.StatusOK {
		t.Fatalf("/library 失败: %d %s", recLib.Code, recLib.Body.String())
	}
	libItems := envLib.Data.(map[string]any)["items"].([]any)
	var found map[string]any
	for _, raw := range libItems {
		it := raw.(map[string]any)
		if it["id"] == sheetID {
			found = it
			break
		}
	}
	if found == nil {
		t.Fatalf("/library 中未找到整图 %s", sheetID)
	}
	libURL, _ := found["url"].(string)
	libThumb, _ := found["thumbnail_url"].(string)
	if toInt64(found["updated_at"]) != toInt64(regenData["updated_at"]) ||
		!strings.Contains(libURL, "v="+verStr) || !strings.Contains(libThumb, "v="+verStr) {
		t.Fatalf("/library 返回版本戳与 URL 不一致: got updated_at=%v url=%q thumb=%q (期望 v=%s)", found["updated_at"], libURL, libThumb, verStr)
	}
}

func TestGridStoryboardLibraryPaginationNoCap(t *testing.T) {
	env := newV2TestEnv(t, "ws_v2_grid_page")
	defer env.closeFn()
	ctx := context.Background()

	var targetID string
	for i := 1; i <= 3; i++ {
		pngBytes := makePatternedCellPNG(t, 64, 64, i+20)
		ast, err := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_v2", "image", "upload", fmt.Sprintf("ref_sample_%02d.png", i), "image/png", "", "", pngBytes, nil)
		if err != nil {
			t.Fatalf("注入测试资产失败: %v", err)
		}
		if i == 2 {
			targetID = ast.ID
		}
	}

	rec1, env1 := env.doJSON(t, http.MethodGet, "/api/v1/images/grid-storyboard/library?include_all=1&page=1&page_size=2", nil)
	if rec1.Code != http.StatusOK {
		t.Fatalf("第 1 页查询失败: %d %s", rec1.Code, rec1.Body.String())
	}
	d1 := env1.Data.(map[string]any)
	if toInt64(d1["total"]) != 3 || len(d1["items"].([]any)) != 2 {
		t.Fatalf("第 1 页期望 total=3 items=2，实际 total=%v len=%d", d1["total"], len(d1["items"].([]any)))
	}

	rec2, env2 := env.doJSON(t, http.MethodGet, "/api/v1/images/grid-storyboard/library?include_all=1&page=2&page_size=2", nil)
	if rec2.Code != http.StatusOK {
		t.Fatalf("第 2 页查询失败: %d %s", rec2.Code, rec2.Body.String())
	}
	d2 := env2.Data.(map[string]any)
	if toInt64(d2["total"]) != 3 || len(d2["items"].([]any)) != 1 {
		t.Fatalf("第 2 页期望 total=3 items=1，实际 total=%v len=%d", d2["total"], len(d2["items"].([]any)))
	}

	recQ, envQ := env.doJSON(t, http.MethodGet, "/api/v1/images/grid-storyboard/library?include_all=1&q="+targetID, nil)
	if recQ.Code != http.StatusOK {
		t.Fatalf("按 ID 搜索失败: %d %s", recQ.Code, recQ.Body.String())
	}
	qItems := envQ.Data.(map[string]any)["items"].([]any)
	if len(qItems) != 1 || qItems[0].(map[string]any)["id"] != targetID {
		t.Fatalf("按 ID 搜索应精准命中 %s，实际: %+v", targetID, qItems)
	}
}

func TestGridStoryboardMultiCharacterDualRefsBinding(t *testing.T) {
	env := newV2TestEnv(t, "ws_v2_grid_multi")
	defer env.closeFn()
	ctx := context.Background()

	ref1, err := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_mc", "image", "upload", "silver_girl.png", "image/png", "", "", makeOpaqueRGBPNG(t, 96, 96), nil)
	if err != nil {
		t.Fatalf("写入参考图1失败: %v", err)
	}
	ref2, err := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_mc", "image", "upload", "black_warrior.png", "image/png", "", "", makePatternedCellPNG(t, 96, 96, 3), nil)
	if err != nil {
		t.Fatalf("写入参考图2失败: %v", err)
	}

	var planRound, verifyGunRetry int
	var secondUserMsg string
	env.onChat = func(_ int, req srvor.ChatRequest) (string, string, int) {
		sys := ""
		if len(req.Messages) > 0 {
			sys, _ = req.Messages[0].Content.(string)
		}
		if strings.Contains(sys, "视觉资产分析员") {
			return `{"identities":[{"ref_index":1,"summary":"20岁银灰色齐肩短发年轻女性，清冷鹅蛋脸","gender":"female","hair_desc":"银灰色齐肩短发","original_outfit":"黑色高领战术紧身衣","original_scene":"夜晚"},{"ref_index":2,"summary":"24岁黑色长发冷峻女侠，修身古风深色劲装","gender":"female","hair_desc":"黑色长发高马尾","original_outfit":"黑色古风劲装","original_scene":"夜晚"}]}`, "stop", http.StatusOK
		}
		if strings.Contains(sys, "道具与角色一致性核验员") {
			var uText string
			if len(req.Messages) > 1 {
				if rawU, mErr := json.Marshal(req.Messages[1].Content); mErr == nil {
					uText = string(rawU)
				}
			}
			if strings.Contains(uText, "半自动手枪") && !strings.Contains(uText, "银发刀手") && verifyGunRetry == 0 {
				verifyGunRetry++
				return `{"ok":false,"issue":"黑发女错持匕首而非手枪，必须改用紧凑短管半自动手枪"}`, "stop", http.StatusOK
			}
			return `{"ok":true,"issue":""}`, "stop", http.StatusOK
		}
		planRound++
		if planRound == 1 {
			vagueShots := []map[string]any{
				{"index": 1, "title": "林间对峙", "story_beat": "起·夜林对峙", "duration_sec": 4, "shot_size": "全景", "has_protagonist": true, "active_ref_indices": []int{1, 2}, "visual_prompt": "写实电影实拍，全景，夜晚针叶树林空地，持刀女与持枪女各自身穿黑衣立于左右对峙", "motion_prompt": "Wide static shot framing both fighters facing off in night forest."},
				{"index": 2, "title": "拔刀出鞘", "story_beat": "承·拔刀", "duration_sec": 3, "shot_size": "中景", "has_protagonist": true, "active_ref_indices": []int{1}, "visual_prompt": "写实电影实拍，中景，银灰齐肩短发女性伸手拔刀，寒光映照树影", "motion_prompt": "Dolly-in toward silver-haired swordswoman drawing her blade."},
				{"index": 3, "title": "举枪瞄准", "story_beat": "承·举枪", "duration_sec": 3, "shot_size": "近景", "has_protagonist": true, "active_ref_indices": []int{2}, "visual_prompt": "写实电影实拍，近景，黑长发女性举枪指向左侧持刀女，神色冷峻", "motion_prompt": "Track pistol barrel aiming steadily toward opponent offscreen."},
				{"index": 4, "title": "林中闪避", "story_beat": "转·交锋", "duration_sec": 4, "shot_size": "中近景", "has_protagonist": true, "active_ref_indices": []int{1, 2}, "visual_prompt": "写实电影实拍，中近景，银灰短发女性挥动刀锋向前劈砍，黑发女性抬枪侧步", "motion_prompt": "Orbiting push capturing rapid melee advance under moonlight."},
				{"index": 5, "title": "俯拍对决", "story_beat": "高潮·交错", "duration_sec": 4, "shot_size": "中景", "has_protagonist": true, "active_ref_indices": []int{1, 2}, "visual_prompt": "写实电影实拍，中景俯拍，林雾中银灰短发女性持长刀低伏，黑长发女性握枪点射", "motion_prompt": "Crisp whip pan across pine roots during close skirmish."},
				{"index": 6, "title": "月下定格", "story_beat": "合·收束", "duration_sec": 5, "shot_size": "远景", "has_protagonist": true, "active_ref_indices": []int{1, 2}, "visual_prompt": "写实电影实拍，远景，月光林地左侧持刀女与右侧持枪女再次停步对望", "motion_prompt": "Slow crane pullback across misty pines ending standoff."},
			}
			b, _ := json.Marshal(map[string]any{
				"title": "两人对战",
				"visual_lock": map[string]any{
					"art_style": "写实电影实拍",
					"characters": []map[string]any{
						{"ref_index": 1, "name": "银发刀手", "design": "20岁银灰色齐肩短发女性，黑色高领战术紧身衣与战术裤", "prop": "刀"},
						{"ref_index": 2, "name": "黑发枪手", "design": "24岁黑色长发高马尾女性，黑色高领战术紧身衣与战术裤", "prop": "枪"},
					},
					"primary_scene": "夜晚幽深针叶树林空地", "lighting_palette": "冷调月光侧逆光",
				},
				"shots": vagueShots,
			})
			return string(b), "stop", http.StatusOK
		}
		if len(req.Messages) > 1 {
			if raw, mErr := json.Marshal(req.Messages[1].Content); mErr == nil {
				secondUserMsg = string(raw)
			}
		}
		repairedShots := []map[string]any{
			{"index": 1, "title": "林间对峙", "story_beat": "起·夜林对峙", "duration_sec": 4, "shot_size": "全景", "has_protagonist": true, "active_ref_indices": []int{1, 2}, "visual_prompt": "写实电影实拍，全景，夜晚针叶树林空地，左侧图1银灰齐肩短发女性着深墨青战术装双手握持90厘米微弯银刃日本武士刀，右侧图2黑长发高马尾女性着暗红织金古风劲装单手平举紧凑短管半自动手枪，两人分立对峙", "motion_prompt": "Slow dolly sideways across clearing framing katana fighter on left and compact pistol fighter on right."},
			{"index": 2, "title": "拔刀出鞘", "story_beat": "承·银发挥刀突进", "duration_sec": 4, "shot_size": "中景", "has_protagonist": true, "active_ref_indices": []int{1}, "visual_prompt": "写实电影实拍，中景低角度仰拍，图1银灰齐肩短发女性着深墨青战术装双手握90厘米微弯日本武士刀黑缠绳刀柄缓缓抽刀出鞘，冷冽刀刃映出月光并盯紧画外对手", "motion_prompt": "Slow dolly-in on silver-haired blade wielder drawing long katana steadily toward offscreen rival."},
			{"index": 3, "title": "举枪瞄准", "story_beat": "承·黑发扣动扳机", "duration_sec": 4, "shot_size": "近景", "has_protagonist": true, "active_ref_indices": []int{2}, "visual_prompt": "写实电影实拍，近景侧拍，图2黑长发高马尾女性着暗红织金古风劲装双手稳握哑光黑紧凑短管半自动手枪，方形套筒枪口水平锁定画外对手，指腹扣在扳机", "motion_prompt": "Steady tracking shot locking onto compact semi-automatic pistol aimed cleanly at offscreen target."},
			{"index": 4, "title": "刃枪交错", "story_beat": "转·近身刃枪交锋", "duration_sec": 4, "shot_size": "中近景", "has_protagonist": true, "active_ref_indices": []int{1, 2}, "visual_prompt": "写实电影实拍，中近景平视双人同框，左侧图1银灰齐肩短发女性斜挥90厘米日本武士刀长刃逼近，右侧图2黑长发高马尾女性急退抬起紧凑短管半自动手枪开火迸出火花", "motion_prompt": "Dynamic orbit capturing katana arc clashing near muzzle spark of compact pistol amidst swirling leaves."},
			{"index": 5, "title": "林雾跃退", "story_beat": "转·空中错身变位", "duration_sec": 4, "shot_size": "中景", "has_protagonist": true, "active_ref_indices": []int{1, 2}, "visual_prompt": "写实电影实拍，中景俯拍，夜雾中左侧图1银灰短发女性单膝伏地横持90厘米微弯日本武士刀戒备，右侧图2黑长发女性跃上苔藓树根单手举紧凑短管半自动手枪居高连瞄", "motion_prompt": "Crisp whip-pan from crouching katana fighter to elevated pistol fighter perched on mossy pine roots."},
			{"index": 6, "title": "月下定格", "story_beat": "合·月下对峙余韵", "duration_sec": 5, "shot_size": "远景", "has_protagonist": true, "active_ref_indices": []int{1, 2}, "visual_prompt": "写实电影实拍，远景宽画幅，月光下左侧图1银灰短发女性垂握90厘米长刃日本武士刀喘息肃立，右侧图2黑长发女性收拢紧凑短管半自动手枪枪口余烟散尽", "motion_prompt": "Slow crane pullback under cold moonlight framing both swordswoman and pistol fighter across misty clearing."},
		}
		b, _ := json.Marshal(map[string]any{
			"title": "两人对战",
			"visual_lock": map[string]any{
				"art_style": "写实电影实拍质感",
				"characters": []map[string]any{
					{"ref_index": 1, "name": "银发刀手", "design": "20岁银灰色齐肩短发女性，着深墨青高领立领战术紧身装与战术靴", "prop": "90厘米微弯银刃日本武士刀，黑菱形缠绳长柄与圆形暗金护手及黑漆鞘"},
					{"ref_index": 2, "name": "黑发枪手", "design": "24岁黑色长发高马尾女性，着暗红织金对襟古风窄袖劲装与长靴", "prop": "紧凑型哑光黑金属短管半自动手枪，方形套筒、无枪托无瞄准镜"},
				},
				"primary_scene": "夜晚幽深针叶树林空地", "lighting_palette": "冷调月光侧逆光与暖色火光交织",
			},
			"shots": repairedShots,
		})
		return string(b), "stop", http.StatusOK
	}

	storyPrompt := fmt.Sprintf("@[image:%s|图1] 用刀，@[image:%s|图2] 用枪，两人在夜晚树林中古法对战", ref1.ID, ref2.ID)
	recPlan, envPlan := env.doJSON(t, http.MethodPost, "/api/v1/images/grid-storyboard/plan", map[string]any{
		"title": "两人对战", "story_prompt": storyPrompt, "grid_count": 6, "aspect_ratio": "16:9",
		"reference_asset_ids": []string{ref1.ID, ref2.ID},
	})
	if recPlan.Code != http.StatusOK {
		t.Fatalf("双主角 /plan 失败: %d %s", recPlan.Code, recPlan.Body.String())
	}
	pData := envPlan.Data.(map[string]any)
	if pData["repaired"] != true || !strings.Contains(secondUserMsg, "15-35字") {
		t.Fatalf("道具笼统或单人镜串词时必须触发二轮自修并附具象道具规则，repaired=%v secondUserMsg=%q", pData["repaired"], secondUserMsg)
	}
	vlMap, _ := pData["visual_lock"].(map[string]any)
	chars, _ := vlMap["characters"].([]any)
	if len(chars) != 2 {
		t.Fatalf("visual_lock.characters 期望 2 名角色，实际: %+v", vlMap)
	}

	env.mu.Lock()
	env.zCalls = nil
	env.qEditLogs = nil
	env.mu.Unlock()
	recGen, envGen := env.doJSON(t, http.MethodPost, "/api/v1/images/grid-storyboard/generate", map[string]any{
		"title": "两人对战", "story_prompt": storyPrompt, "grid_count": 6, "aspect_ratio": "16:9",
		"style_bible": pData["style_bible"], "visual_lock": vlMap,
		"reference_asset_ids": []string{ref1.ID, ref2.ID}, "planned_ref_asset_ids": []string{ref1.ID, ref2.ID},
		"shots": pData["shots"], "sync": true,
	})
	if recGen.Code != http.StatusOK {
		t.Fatalf("双主角 /generate 失败: %d %s", recGen.Code, recGen.Body.String())
	}
	genData := envGen.Data.(map[string]any)
	sheetID, _ := genData["sheet_asset"].(map[string]any)["id"].(string)
	if genData["prop_anchor_asset_id"] == "" {
		t.Fatalf("含具象专属武器时必须生成 prop_anchor_asset_id: %+v", genData)
	}

	env.mu.Lock()
	zCnt := len(env.zCalls)
	qLogs := append([]map[string]any(nil), env.qEditLogs...)
	env.mu.Unlock()
	if zCnt != 2 || len(qLogs) != 7 || verifyGunRetry != 1 {
		t.Fatalf("期望 2 次 Z-Image(空镜+道具板) 与 7 次 Qwen-Edit(含#3一次VLM纠错重绘)，实际 z=%d q=%d verify=%d", zCnt, len(qLogs), verifyGunRetry)
	}
	if toInt(qLogs[0]["image_count"]) != 4 || !strings.Contains(fmt.Sprint(qLogs[0]["negative_prompt"]), "突击步枪") || strings.Contains(fmt.Sprint(qLogs[0]["negative_prompt"]), "双人分身") {
		t.Fatalf("#1双人镜应传4图(2人物+空镜+道具板)且含防步枪负向词，实际: %+v", qLogs[0])
	}
	if toInt(qLogs[2]["image_count"]) != 3 || strings.Contains(fmt.Sprint(qLogs[2]["prompt"]), "武士刀") || !strings.Contains(fmt.Sprint(qLogs[2]["negative_prompt"]), "武士刀") {
		t.Fatalf("#3单人枪手镜应隔离仅传3图(图2+空镜+道具板)、正文去刀并在负向拦刀，实际: %+v", qLogs[2])
	}
	if !strings.Contains(fmt.Sprint(qLogs[3]["prompt"]), "纠错重绘最高优先级：黑发女错持匕首而非手枪") {
		t.Fatalf("#3第2次重绘应前置 VLM 纠错指令，实际: %+v", qLogs[3]["prompt"])
	}

	env.mu.Lock()
	env.qEditLogs = nil
	env.mu.Unlock()
	recRegen, _ := env.doJSON(t, http.MethodPost, "/api/v1/images/grid-storyboard/"+sheetID+"/regenerate-cell", map[string]any{
		"shot_index": 3, "visual_prompt": "写实电影实拍，近景，黑长发女性单手举紧凑短管半自动手枪瞄准画外对手",
	})
	if recRegen.Code != http.StatusOK {
		t.Fatalf("双主角单格重绘失败: %d %s", recRegen.Code, recRegen.Body.String())
	}
	env.mu.Lock()
	regenLogs := append([]map[string]any(nil), env.qEditLogs...)
	env.mu.Unlock()
	if len(regenLogs) != 1 || toInt(regenLogs[0]["image_count"]) != 3 || !strings.Contains(fmt.Sprint(regenLogs[0]["negative_prompt"]), "武士刀") || strings.Contains(fmt.Sprint(regenLogs[0]["negative_prompt"]), "双人分身") {
		t.Fatalf("单格重绘#3应恢复 prop_anchor 且保持单人3图与防刀负向词: %+v", regenLogs)
	}
}
