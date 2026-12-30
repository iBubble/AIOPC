package handlers_clip_ops

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/ai-opc/opc-server/internal/srvor"
	"github.com/go-chi/chi/v5"
)

func TestWaveC_Analysis_FourDimClayWhiteModelAndLicenses(t *testing.T) {
	srvorOnline := false
	srvorMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/whitemodel/generate":
			if !srvorOnline {
				http.Error(w, "offline", http.StatusServiceUnavailable)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"engine":    "srvor_whitemodel_onnx",
				"video_b64": base64.StdEncoding.EncodeToString([]byte("CLAY_ONNX_MP4")),
			})
		case "/v1/media/understand":
			_ = json.NewEncoder(w).Encode(map[string]any{"summary": "推镜头切换"})
		case "/v1/subtitles/extract":
			_ = json.NewEncoder(w).Encode(map[string]any{"text": "旁白测试", "segments": []any{map[string]any{"text": "旁白测试"}}})
		case "/v1/chat/completions":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"model": "qwen3.8-27b",
				"choices": []map[string]any{{"message": map[string]any{
					"content": `{"summary":"四维拆解完成","camera_timeline":[{"start_sec":0,"end_sec":3,"camera_move":"推镜头"}],"motion_curve":[{"t":0,"intensity":0.8}],"shots":[{"shot_no":1,"visual":"特写"}]}`,
				}}},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srvorMock.Close()

	mwMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]any
		_ = json.NewDecoder(r.Body).Decode(&req)
		outPath := strFromAny(req["output_path"])
		if outPath != "" {
			_ = os.WriteFile(outPath, []byte("FAKE_MP4_"+r.URL.Path), 0o644)
		}
		switch r.URL.Path {
		case "/internal/v1/white-model":
			_ = json.NewEncoder(w).Encode(map[string]any{"engine": "cpu_clay_normal_ao", "degraded": true, "degraded_reason": "srvor_offline"})
		case "/internal/v1/depth":
			_ = json.NewEncoder(w).Encode(map[string]any{"engine": "cpu_temporal_depth", "degraded": true, "degraded_reason": "srvor_offline"})
		case "/internal/v1/scene/detect":
			_ = json.NewEncoder(w).Encode(map[string]any{"cuts": []float64{1.2, 3.8}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer mwMock.Close()

	deps, tok := buildTestDeps(t, mwMock.URL, srvorMock.URL)
	deps.Config.SRVOR.SubtitleURL = srvorMock.URL
	deps.SRVOR = srvor.NewClient(deps.Config.SRVOR)

	r := chi.NewRouter()
	RegisterRoutes(r, deps)

	// 1. 路由挂载 + GET /analysis/open-licenses
	for _, rt := range [][2]string{
		{http.MethodGet, "/analysis/open-licenses"},
		{http.MethodGet, "/history/reports/rep_1/lineage"},
		{http.MethodGet, "/prompt-library/packs/dpk_1/revisions"},
		{http.MethodPost, "/prompt-library/packs/dpk_1/revisions/rev_1/rollback"},
	} {
		unauth := httptest.NewRecorder()
		r.ServeHTTP(unauth, httptest.NewRequest(rt[0], rt[1], nil))
		if unauth.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s 未鉴权期望 401，实际 %d", rt[0], rt[1], unauth.Code)
		}
	}
	reqLic := httptest.NewRequest(http.MethodGet, "/analysis/open-licenses", nil)
	reqLic.Header.Set("Authorization", "Bearer "+tok)
	recLic := httptest.NewRecorder()
	r.ServeHTTP(recLic, reqLic)
	if recLic.Code != http.StatusOK || !strings.Contains(recLic.Body.String(), "hardware_capabilities") {
		t.Fatalf("/analysis/open-licenses 异常: %d %s", recLic.Code, recLic.Body.String())
	}

	// 2. 四维拆解：离线降级 cpu_clay_normal_ao + 深度 cpu_temporal_depth + 运镜曲线 + 声音分镜；在线切换 srvor_whitemodel_onnx
	srcVid := t.TempDir() + "/src_demo.mp4"
	_ = os.WriteFile(srcVid, []byte("SOURCE_VIDEO_BYTES"), 0o644)
	srcRec := &assetRecord{ID: "ast_src", WorkspaceID: "ws_test", Filename: "src_demo.mp4", AbsPath: srcVid, DurationSec: 6.0}

	_, _, wmMetaOff, err := runWhiteModelExtraction(context.Background(), deps, "ws_test", "usr_test", "tsk_wm1", srcRec, "动作", 512, 5, 5.0, false, false, 3)
	if err != nil || wmMetaOff["engine"] != "cpu_clay_normal_ao" || wmMetaOff["degraded"] != true {
		t.Fatalf("离线粘土白模降级失败: err=%v meta=%+v", err, wmMetaOff)
	}
	srvorOnline = true
	_, _, wmMetaOn, err := runWhiteModelExtraction(context.Background(), deps, "ws_test", "usr_test", "tsk_wm2", srcRec, "动作", 512, 5, 5.0, false, false, 3)
	if err != nil || wmMetaOn["engine"] != "srvor_whitemodel_onnx" || wmMetaOn["degraded"] != false {
		t.Fatalf("在线粘土白模主链路失败: err=%v meta=%+v", err, wmMetaOn)
	}
	_, _, dpMeta, err := runDepthExtraction(context.Background(), deps, "ws_test", "usr_test", "tsk_dp1", srcRec, "深度", 512, 5)
	if err != nil || dpMeta["engine"] != "cpu_temporal_depth" {
		t.Fatalf("时序深度提取失败: err=%v meta=%+v", err, dpMeta)
	}
	cam := extractCameraMotionDimension(context.Background(), deps, "ws_test", srcRec)
	aud := extractAudioStoryboardDimension(context.Background(), deps, "ws_test", srcRec)
	if cam["camera_timeline"] == nil || aud["asr_text"] != "旁白测试" || aud["shots"] == nil {
		t.Fatalf("运镜或声音分镜拆解结果异常: cam=%+v aud=%+v", cam, aud)
	}
}

func TestWaveC_Replica_MentionsSegmentsHistoryAndDirectorPacks(t *testing.T) {
	parsed := parseReplicaPromptMentions("使用 @[character:chr_01|沈晚] 与 @[motion:mot_02|剑舞] 配音 @[audio:aud_03|古筝] 再加 @白模2")
	if len(parsed.RoleIDs) != 1 || parsed.RoleIDs[0] != "chr_01" || len(parsed.MotionIDs) != 2 || len(parsed.AudioIDs) != 1 {
		t.Fatalf("多模态芯片解析异常: %+v", parsed)
	}
	plans := buildReplicaSegmentPlans(nil, []float64{3.5, 7.0}, 10.0, "替换主体")
	if len(plans) != 3 || plans[0].StartSec != 0 || plans[0].EndSec != 3.5 || plans[2].EndSec != 10.0 {
		t.Fatalf("分段计划切分异常: %+v", plans)
	}

	norm := normalizeHistoryDramaPayload("drama_decompose", map[string]any{
		"title": "短剧复刻", "director_thinking": map[string]any{"golden_hook": "反转开场"},
		"character_bible": []any{map[string]any{"name": "林夏", "front_prompt": "正面定妆"}},
		"storyboard":      []any{map[string]any{"camera": "缓推", "visual": "特写"}},
	})
	if len(norm) == 0 || norm["director_thinking"].(map[string]any)["golden_hook_3s"] != "反转开场" {
		t.Fatalf("历史短剧载荷规范化异常: %+v", norm)
	}

	deps, _ := buildTestDeps(t, "", "")
	packs := loadDiskPublicDirectorPacks(deps)
	if len(packs) == 0 || !packs[0].IsPublic || packs[0].Deletable {
		t.Fatalf("磁盘公共导演包加载或防删标记异常: %+v", packs)
	}

	// 验证 #160/#164 修复：chr_* 角色库文件解析、路径遍历阻断与非 ast_ 血缘参数 UTF-8 安全截断
	tmpAssets := t.TempDir()
	_ = os.MkdirAll(filepath.Join(tmpAssets, "characters"), 0o755)
	charPNG := filepath.Join(tmpAssets, "characters", "chr_demo.png")
	_ = os.WriteFile(charPNG, []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}, 0o644)
	_ = os.WriteFile(filepath.Join(tmpAssets, "characters", "portraits.json"),
		[]byte(`{"items":[{"id":"chr_seed_99","code":"EXEC99","name":"沈晚","image_path":"assets/characters/chr_demo.png"}]}`), 0o644)
	deps.Config.AssetsDir = tmpAssets

	charFile, okChar := resolveReplicaCharImage(context.Background(), deps, "ws_test", "chr_seed_99")
	if !okChar || charFile.Filename != "chr_demo.png" || len(charFile.Data) == 0 {
		t.Fatalf("resolveReplicaCharImage 应支持加载 chr_* 本地角色图: ok=%v file=%+v", okChar, charFile)
	}
	if _, okTrav := readReplicaLocalImageFile(deps, "../../etc/passwd"); okTrav {
		t.Fatalf("readReplicaLocalImageFile 必须阻断路径遍历")
	}
	pID, pMeta := buildReplicaCharacterLineageParams(context.Background(), deps, "ws_test", "EXEC99", map[string]any{"seg": 1})
	if pID != "chr_seed_99" || pMeta["character_source_kind"] != "local_catalog" || pMeta["raw_character_ref"] != "EXEC99" {
		t.Fatalf("非 ast_ 角色血缘元数据解析异常: parentID=%s meta=%+v", pID, pMeta)
	}
	longCN := strings.Repeat("角色", 20) // 120 bytes -> 截断至 <=64 bytes 且保持 UTF-8 合法
	truncID, _ := buildReplicaCharacterLineageParams(context.Background(), deps, "ws_test", longCN, nil)
	if len(truncID) > 64 || !utf8.ValidString(truncID) {
		t.Fatalf("超长中文角色 ID 截断破坏 UTF-8 或超长: len=%d valid=%v", len(truncID), utf8.ValidString(truncID))
	}
}
