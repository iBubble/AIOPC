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

	// 1. 剧情拆镜 /plan（返回严格 6 镜及 motion_prompt / visual_prompt）
	env.onChat = func(idx int, req srvor.ChatRequest) (string, string, int) {
		shots := make([]map[string]any, 0, 6)
		for i := 1; i <= 6; i++ {
			shots = append(shots, map[string]any{
				"index": i, "title": "镜" + string(rune('0'+i)), "shot_size": "中景",
				"camera_movement": "推镜", "duration_sec": 2,
				"visual_prompt": "Cinematic neon cafe detective shot " + string(rune('0'+i)),
				"motion_prompt": "Slow camera dolly forward while character lifts cup smoothly.",
			})
		}
		b, _ := json.Marshal(map[string]any{"title": "霓虹咖啡馆悬疑", "style_bible": "赛博雨夜冷暖对比", "shots": shots})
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

	// 3. 保存修改每镜提示词 + 单格重绘 + 素材库查询
	recPatch, envPatch := env.doJSON(t, http.MethodPatch, "/api/v1/images/grid-storyboard/"+sheetID+"/shots", map[string]any{
		"shots": []map[string]any{{"index": 2, "motion_prompt": "Updated subtle pan right across espresso machine."}},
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
	if !strings.Contains(insShots[1].(map[string]any)["motion_prompt"].(string), "Updated subtle pan right") {
		t.Fatalf("未调出已保存的第2镜提示词: %+v", insShots[1])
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
