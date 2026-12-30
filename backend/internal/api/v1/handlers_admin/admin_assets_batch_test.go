package handlers_admin

import (
	"fmt"
	"net/http"
	"testing"
)

func TestAdminAssetsBatchHelpersAndRBAC(t *testing.T) {
	if _, msg := resNormalizeBatchIDs([]string{" ", ""}); msg == "" {
		t.Fatal("空列表应校验失败")
	}
	ids, msg := resNormalizeBatchIDs([]string{"a1", "a2", "a1"})
	if msg != "" || len(ids) != 2 {
		t.Fatalf("去重失败: ids=%v msg=%q", ids, msg)
	}
	if missing := resDiffNotFound([]string{"a1", "a2", "a3"}, []string{"a2"}); len(missing) != 2 || missing[0] != "a1" || missing[1] != "a3" {
		t.Fatalf("resDiffNotFound 结果错误: %v", missing)
	}
	many := make([]string, 201)
	for i := range many {
		many[i] = fmt.Sprintf("id_%d", i)
	}
	if _, msg := resNormalizeBatchIDs(many); msg == "" {
		t.Fatal("超过 200 项应拒绝")
	}
	if trimmed := resLimitAuditIDs(many); len(trimmed) != 50 {
		t.Fatalf("审计 ID 截断期望 50，实际 %d", len(trimmed))
	}

	r, admTok, crtTok := resBuildTestRouter(t, "", nil)
	endpoints := []struct{ path, body string }{
		{"/api/v1/admin/assets/media/batch-delete", `{"ids":["m1"],"force":false}`},
		{"/api/v1/admin/assets/media/batch-zip", `{"ids":["m1"]}`},
		{"/api/v1/admin/assets/characters/batch", `{"ids":["c1"],"action":"delete"}`},
		{"/api/v1/admin/assets/motions/batch", `{"ids":["mt1"],"action":"approve"}`},
		{"/api/v1/admin/assets/voices/batch", `{"ids":["v1"],"action":"delete"}`},
		{"/api/v1/admin/assets/avatars/batch", `{"ids":["av1"],"action":"set_public"}`},
		{"/api/v1/admin/assets/talking-templates/batch", `{"ids":["t1"],"action":"disable"}`},
	}
	for _, ep := range endpoints {
		recCrt := resDoReq(r, http.MethodPost, ep.path, crtTok, ep.body)
		if recCrt.Code != http.StatusForbidden {
			t.Fatalf("创作者访问 %s 期望 403，实际 %d", ep.path, recCrt.Code)
		}
		recBad := resDoReq(r, http.MethodPost, ep.path, admTok, `{"ids":[],"action":"delete"}`)
		if recBad.Code != http.StatusBadRequest {
			t.Fatalf("空列表访问 %s 期望 400，实际 %d", ep.path, recBad.Code)
		}
		recNoDB := resDoReq(r, http.MethodPost, ep.path, admTok, ep.body)
		if recNoDB.Code != http.StatusServiceUnavailable {
			t.Fatalf("无 DB 访问 %s 期望 503，实际 %d: %s", ep.path, recNoDB.Code, recNoDB.Body.String())
		}
	}

	// 非法 action 返回 400
	recBadAct := resDoReq(r, http.MethodPost, "/api/v1/admin/assets/motions/batch", admTok, `{"ids":["mt1"],"action":"hack"}`)
	if recBadAct.Code != http.StatusBadRequest {
		t.Fatalf("非法 action 期望 400，实际 %d", recBadAct.Code)
	}

	// 单删与批删携带级联清理参数：创作者仍受 RBAC 拦截返回 403，管理员放行至 DB 检查返回 503
	for _, tc := range []struct {
		method, path, body string
	}{
		{http.MethodDelete, "/api/v1/admin/assets/media/m1?force=1&cascade_output=1", ""},
		{http.MethodPost, "/api/v1/admin/assets/media/batch-delete", `{"ids":["m1"],"force":true,"cascade_outputs":true}`},
	} {
		recCrt := resDoReq(r, tc.method, tc.path, crtTok, tc.body)
		if recCrt.Code != http.StatusForbidden {
			t.Fatalf("创作者越权访问 %s %s 期望 403，实际 %d", tc.method, tc.path, recCrt.Code)
		}
		recAdm := resDoReq(r, tc.method, tc.path, admTok, tc.body)
		if recAdm.Code != http.StatusServiceUnavailable {
			t.Fatalf("管理员访问 %s %s 期望 503（无 DB），实际 %d", tc.method, tc.path, recAdm.Code)
		}
	}
}

func TestAdminMediaScopeClassifyAndPromptExtraction(t *testing.T) {
	if !resIsMaterialAsset("upload", nil) {
		t.Fatal("upload 应归属素材库")
	}
	if !resIsMaterialAsset("digital_human", map[string]any{"usage": "hd_fixed_main"}) {
		t.Fatal("数字人上传参考图应归属素材库")
	}
	if resIsMaterialAsset("clip_output", map[string]any{"usage": "hd_fixed_main"}) {
		t.Fatal("clip_output 应短路归属成品库")
	}
	if resIsMaterialAsset("digital_human", map[string]any{"usage": "final_output"}) {
		t.Fatal("数字人生成成品应归属成品库")
	}
	if resIsMaterialAsset("gen_image", map[string]any{"prompt": "赛博少女"}) {
		t.Fatal("gen_image 应归属成品库")
	}

	if resBuildModuleFilterSQL("invalid;drop table") != "" {
		t.Fatal("非法模块参数应被安全忽略")
	}
	if sql := resBuildModuleFilterSQL("image"); sql == "" {
		t.Fatal("image 应生成有效过滤 SQL")
	}

	mod, modLabel, subLabel := resClassifyMediaModule("gen_video", "", "director", "director_seg", nil)
	if mod != "video" || modLabel != "视频生成" || subLabel != "导演台分镜" {
		t.Fatalf("模块分类异常: mod=%q label=%q sub=%q", mod, modLabel, subLabel)
	}

	// 1. 直接生图提示词
	p1, np1 := resExtractOutputPrompt("gen_image", "image", "标题",
		map[string]any{"prompt": "高定白裙海边"},
		map[string]any{"negative_prompt": "blurry"}, "", "", nil)
	if p1 != "高定白裙海边" || np1 != "blurry" {
		t.Fatalf("生图提示词提取错误: p=%q np=%q", p1, np1)
	}

	// 2. 导演台多段分镜拼接
	p2, _ := resExtractOutputPrompt("gen_video", "video", "", nil, map[string]any{
		"segments": []any{
			map[string]any{"prompt": "镜头一特写"},
			map[string]any{"prompt": "镜头二拉远"},
		},
	}, "", "", nil)
	if p2 != "[分镜1] 镜头一特写；[分镜2] 镜头二拉远" {
		t.Fatalf("导演台分镜提示词提取错误: %q", p2)
	}

	// 3. 音乐创作曲风与歌词
	p3, _ := resExtractOutputPrompt("music", "music", "", map[string]any{"actual_style": "国风流行"},
		map[string]any{"lyrics": "江南烟雨落花时"}, "", "", nil)
	if p3 != "曲风：国风流行 歌词：江南烟雨落花时" {
		t.Fatalf("音乐提示词提取错误: %q", p3)
	}

	// 4. 电商槽位精准匹配
	p4, _ := resExtractOutputPrompt("ecommerce", "ecommerce", "", map[string]any{"slot_index": float64(2)}, nil,
		"蓝牙耳机", "降噪长续航", []map[string]any{
			{"index": float64(1), "prompt": "主图1"},
			{"index": float64(2), "prompt": "场景主图：通勤地铁降噪特写"},
		})
	if p4 != "场景主图：通勤地铁降噪特写" {
		t.Fatalf("电商槽位提示词提取错误: %q", p4)
	}

	// 5. 无任何提示词或标题时返回空串
	if p5, _ := resExtractOutputPrompt("clip_output", "clip", "", nil, nil, "", "", nil); p5 != "" {
		t.Fatalf("无提示词应返回空串，实际 %q", p5)
	}
}
