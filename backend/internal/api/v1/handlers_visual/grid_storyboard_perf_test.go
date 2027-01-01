package handlers_visual

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/ai-opc/opc-server/internal/config"
	"github.com/ai-opc/opc-server/internal/srvor"
)

func TestGridStoryboardQwenEditStepsAndSizeOptimization(t *testing.T) {
	if got := resolveCellSizeForGridEdit("1344x768", 2); got != "1344x768" {
		t.Fatalf("<=2 张参考图应保持 1344x768 高清画布，实际 %s", got)
	}
	if got := resolveCellSizeForGridEdit("1344x768", 4); got != "1024x576" {
		t.Fatalf("3-4 张参考图应自动切为轻量 1024x576 防 Token 悬崖，实际 %s", got)
	}
	if s := resolveGridQwenEditSteps(4, false, 6); s != 20 {
		t.Fatalf("4 图满载期望 20 步，实际 %d", s)
	}
	if s := resolveGridQwenEditSteps(3, false, 6); s != 24 {
		t.Fatalf("3 图场景期望 24 步，实际 %d", s)
	}
	if s := resolveGridQwenEditSteps(1, false, 6); s != 28 {
		t.Fatalf("单图场景期望 28 步，实际 %d", s)
	}

	env := newV2TestEnv(t, "ws_grid_perf_steps")
	defer env.closeFn()
	ctx := context.Background()

	type editCall struct {
		Size       string
		Steps      string
		ImageCount int
	}
	var (
		mu        sync.Mutex
		editCalls []editCall
	)
	imgB64 := base64.StdEncoding.EncodeToString(makeOpaqueRGBPNG(t, 64, 48))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/images/generations":
			_ = json.NewEncoder(w).Encode(map[string]any{"output_format": "png", "data": []map[string]any{{"b64_json": imgB64}}})
		case "/v1/images/edits":
			_ = r.ParseMultipartForm(32 << 20)
			mu.Lock()
			editCalls = append(editCalls, editCall{
				Size:       r.FormValue("size"),
				Steps:      r.FormValue("num_inference_steps"),
				ImageCount: len(r.MultipartForm.File["image"]),
			})
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"output_format": "png", "data": []map[string]any{{"b64_json": imgB64}}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	env.deps.SRVOR = srvor.NewClient(config.SRVORConfig{T2IURL: srv.URL, I2IURL: srv.URL})

	raw1 := makeOpaqueRGBPNG(t, 64, 48)
	raw2 := makeOpaqueRGBPNG(t, 64, 48)
	scenePart := &srvor.FilePart{Filename: "scene.png", Data: makeOpaqueRGBPNG(t, 64, 48)}
	propPart := &srvor.FilePart{Filename: "prop.png", Data: makeOpaqueRGBPNG(t, 64, 48)}
	lock := gridVisualLock{
		ArtStyle: "写实电影实拍", KeyProps: "日本武士刀、半自动手枪",
		Characters: []gridCharacterBinding{
			{RefIndex: 1, Name: "图1角色", Design: "银灰短发女", Prop: "日本武士刀"},
			{RefIndex: 2, Name: "图2角色", Design: "黑长发女", Prop: "紧凑短管半自动手枪"},
		},
	}
	userRefs := []srvor.FilePart{{Filename: "u1.png", Data: raw1}, {Filename: "u2.png", Data: raw2}}

	// 1) 4 图双主角同框 -> image_count=4, size=1024x576, steps=20
	if _, err := generateSingleGridCellImageWithOptions(ctx, env.deps, "两名角色在林中持械对峙", "", "1344x768", nil, userRefs, nil, nil, nil, gridCellGenOptions{
		VisualLock: lock, SceneAnchor: scenePart, PropAnchor: propPart, ActiveRefIndices: []int{1, 2}, MultiCharacter: true, GridCount: 6,
	}); err != nil {
		t.Fatalf("4图调用失败: %v", err)
	}
	// 2) 3 图单主角独立镜 -> image_count=3, size=1024x576, steps=24
	if _, err := generateSingleGridCellImageWithOptions(ctx, env.deps, "黑长发女举半自动手枪瞄准", "", "1344x768", nil, userRefs, nil, nil, nil, gridCellGenOptions{
		VisualLock: lock, SceneAnchor: scenePart, PropAnchor: propPart, ActiveRefIndices: []int{2}, MultiCharacter: true, GridCount: 6,
	}); err != nil {
		t.Fatalf("3图调用失败: %v", err)
	}
	// 3) 2 图普通单主角+空镜 -> image_count=2, size=1344x768, steps=28
	if _, err := generateSingleGridCellImageWithOptions(ctx, env.deps, "银灰短发女站在月下", "", "1344x768", nil, userRefs[:1], nil, nil, nil, gridCellGenOptions{
		VisualLock: gridVisualLock{ArtStyle: "写实电影实拍"}, SceneAnchor: scenePart, GridCount: 6,
	}); err != nil {
		t.Fatalf("2图调用失败: %v", err)
	}

	mu.Lock()
	got := append([]editCall(nil), editCalls...)
	mu.Unlock()
	if len(got) != 3 {
		t.Fatalf("期望 3 次 EditQwenImage 调用，实际 %d", len(got))
	}
	if got[0].ImageCount != 4 || got[0].Size != "1024x576" || got[0].Steps != "20" {
		t.Fatalf("4图双人镜契约异常: %+v", got[0])
	}
	if got[1].ImageCount != 3 || got[1].Size != "1024x576" || got[1].Steps != "24" {
		t.Fatalf("3图单人镜契约异常: %+v", got[1])
	}
	if got[2].ImageCount != 2 || got[2].Size != "1344x768" || got[2].Steps != "28" {
		t.Fatalf("2图普通镜契约异常: %+v", got[2])
	}
}

func TestImageEditAppliesDefault28StepsWhenUnset(t *testing.T) {
	env := newV2TestEnv(t, "ws_edit_default_steps")
	defer env.closeFn()
	ctx := context.Background()

	var mu sync.Mutex
	var gotSteps []string
	imgB64 := base64.StdEncoding.EncodeToString(makeOpaqueRGBPNG(t, 64, 48))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/images/edits" {
			_ = r.ParseMultipartForm(32 << 20)
			mu.Lock()
			gotSteps = append(gotSteps, r.FormValue("num_inference_steps"))
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"output_format": "png", "data": []map[string]any{{"b64_json": imgB64}}})
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	env.deps.SRVOR = srvor.NewClient(config.SRVORConfig{I2IURL: srv.URL})

	ast, _ := saveAndRegisterAsset(ctx, env.deps, env.wsID, "usr_ed", "image", "upload", "src.png", "image/png", "", "", makeOpaqueRGBPNG(t, 64, 48), nil)
	if rec, _ := env.doJSON(t, http.MethodPost, "/api/v1/images/edit", map[string]any{
		"prompt": "保持原人物，把背景改为夕阳海滩", "reference_asset_ids": []string{ast.ID}, "sync": true,
	}); rec.Code != http.StatusOK {
		t.Fatalf("默认步数图生图失败: %d %s", rec.Code, rec.Body.String())
	}
	if rec2, _ := env.doJSON(t, http.MethodPost, "/api/v1/images/edit", map[string]any{
		"prompt": "保持原人物", "reference_asset_ids": []string{ast.ID}, "num_inference_steps": 35, "sync": true,
	}); rec2.Code != http.StatusOK {
		t.Fatalf("显式步数图生图失败: %d %s", rec2.Code, rec2.Body.String())
	}

	mu.Lock()
	defer mu.Unlock()
	if len(gotSteps) != 2 || gotSteps[0] != "28" || gotSteps[1] != "35" {
		t.Fatalf("期望未传默认 28 步、显式传 35 步保持不变，实际: %+v", gotSteps)
	}
}
