package handlers_visual

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/ai-opc/opc-server/internal/config"
	"github.com/ai-opc/opc-server/internal/srvor"
)

func TestResolvePromptMentionsImageTokenFallsBackToPoseSeed(t *testing.T) {
	env := newV2TestEnv(t, "ws_pose_mention")
	t.Cleanup(env.closeFn)

	prompt := "参考 @[image:pose_042|图1·斜侧45度前脚点地显高穿搭展示] 生成自然站姿"
	cleanPrompt, refs, parts := resolvePromptMentions(context.Background(), env.deps, env.wsID, prompt)
	if len(refs) != 1 || refs[0].ID != "pose_042" || refs[0].Type != "image" {
		t.Fatalf("期望解析出 pose_042 引用，实际: %+v", refs)
	}
	if len(parts) != 1 || len(parts[0].Data) == 0 {
		t.Fatalf("期望 @[image:pose_042|...] 回退加载真实姿势图字节，实际 parts=%d", len(parts))
	}
	if !strings.Contains(cleanPrompt, "斜侧45度") {
		t.Fatalf("清洗后提示词应保留姿势标签及描述: %s", cleanPrompt)
	}
}

func TestHandleImageEditDedupesSamePoseRefFromSlotsAndMention(t *testing.T) {
	env := newV2TestEnv(t, "ws_pose_dedupe")
	t.Cleanup(env.closeFn)

	sampleB64 := base64.StdEncoding.EncodeToString(makeOpaqueRGBPNG(t, 64, 48))
	var mu sync.Mutex
	imagePartCounts := []int{}

	editSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/images/edits" {
			http.NotFound(w, r)
			return
		}
		if err := r.ParseMultipartForm(32 << 20); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		mu.Lock()
		imagePartCounts = append(imagePartCounts, len(r.MultipartForm.File["image"]))
		mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{
			"output_format": "png",
			"data":          []map[string]any{{"b64_json": sampleB64}},
		})
	}))
	defer editSrv.Close()

	env.deps.SRVOR = srvor.NewClient(config.SRVORConfig{I2IURL: editSrv.URL})

	rec, resp := env.doJSON(t, http.MethodPost, "/api/v1/images/edit", map[string]any{
		"prompt":              "@[image:pose_042|图1·斜侧45度前脚点地显高穿搭展示] 换室内商业影棚背景",
		"reference_asset_ids": []string{"pose_042"},
		"n":                   1,
		"sync":                true,
	})
	if rec.Code != http.StatusOK || resp.Code != 0 {
		t.Fatalf("期望 /api/v1/images/edit 200 成功，实际 status=%d body=%s", rec.Code, rec.Body.String())
	}

	mu.Lock()
	defer mu.Unlock()
	if len(imagePartCounts) != 1 || imagePartCounts[0] != 1 {
		t.Fatalf("同一姿势图在 reference_asset_ids 与 @提及 中应去重仅传 1 张，实际: %v", imagePartCounts)
	}
	dataMap, _ := resp.Data.(map[string]any)
	if refTotal, ok := dataMap["ref_total"].(float64); !ok || refTotal != 1 {
		t.Fatalf("期望响应 ref_total=1（已去重），实际: %v", dataMap["ref_total"])
	}
}
