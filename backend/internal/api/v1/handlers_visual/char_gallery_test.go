package handlers_visual

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/ai-opc/opc-server/internal/api/common"
)

func TestReferenceGallery4070FilterAndNSFWGuard(t *testing.T) {
	common.ResetReferenceGalleryMemForTest()
	defer common.ResetReferenceGalleryMemForTest()

	env := newV2TestEnv(t, "ws_v2_gallery")
	defer env.closeFn()

	// 1. 4,070 索引加载与默认屏蔽 nsfw_flag=true
	rec, envResp := env.doJSON(t, http.MethodGet, "/api/v1/characters/gallery?type=all&page=1&page_size=20", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /characters/gallery 失败: %d %s", rec.Code, rec.Body.String())
	}
	gd := envResp.Data.(map[string]any)
	counts := gd["counts"].(map[string]any)
	if toInt(counts["total"]) != 4070 || toInt(counts["faces"]) != 1499 ||
		toInt(counts["pose_variants"]) != 1164 || toInt(counts["costumes"]) != 1407 {
		t.Fatalf("4,070 索引汇总统计不符: %+v", counts)
	}
	if gd["hide_sensitive"] != true {
		t.Fatalf("默认 hide_sensitive 应为 true: %+v", gd)
	}
	// 普通用户传 nsfw=1 / include_sensitive=1 也不应返回敏感姿势图，且直访敏感条目必须 403
	recNSFW, envNSFW := env.doJSON(t, http.MethodGet, "/api/v1/characters/gallery?type=pose&nsfw=1&include_sensitive=1", nil)
	if recNSFW.Code != http.StatusOK || toInt(envNSFW.Data.(map[string]any)["total"]) != 0 {
		t.Fatalf("hide_sensitive=true 时普通用户不应检索到 nsfw 项: %s", recNSFW.Body.String())
	}
	recPose, envPose := env.doJSON(t, http.MethodGet, "/api/v1/characters/gallery?type=pose&angle="+url.QueryEscape("正面"), nil)
	if recPose.Code != http.StatusOK || toInt(envPose.Data.(map[string]any)["total"]) == 0 || envPose.Data.(map[string]any)["facets"] == nil {
		t.Fatalf("按中文正面视角检索姿态或 facets 缺失: %s", recPose.Body.String())
	}
	imgNSFWReq := httptest.NewRequest(http.MethodGet, "/api/v1/characters/gallery/image?id="+url.QueryEscape("pose:full_sexy_P001")+"&angle=front", nil)
	imgNSFWReq.Header.Set("Authorization", "Bearer "+env.token)
	imgNSFWRec := httptest.NewRecorder()
	env.router.ServeHTTP(imgNSFWRec, imgNSFWReq)
	if imgNSFWRec.Code != http.StatusForbidden {
		t.Fatalf("屏蔽敏感项时直访 nsfw 条目期望 403，实际 %d", imgNSFWRec.Code)
	}

	// 1b. 构图系列 group=upper 筛选（隐藏敏感下应精确返回 25 组上半身姿态，且 pose_categories 联动过滤掉纯全身分类）
	recUpper, envUpper := env.doJSON(t, http.MethodGet, "/api/v1/characters/gallery?type=pose&group=upper&angle=front", nil)
	if recUpper.Code != http.StatusOK {
		t.Fatalf("按 group=upper 检索上半身姿态失败: %d %s", recUpper.Code, recUpper.Body.String())
	}
	ud := envUpper.Data.(map[string]any)
	if toInt(ud["total"]) != 25 {
		t.Fatalf("hide_sensitive=true 时上半身姿态期望 25 项，实际 %v", ud["total"])
	}
	uItems, _ := ud["items"].([]any)
	if len(uItems) == 0 || uItems[0].(map[string]any)["series"] != "upper" {
		t.Fatalf("上半身检索结果缺少 series=upper: %+v", uItems)
	}
	uFacets, _ := ud["facets"].(map[string]any)
	rawSeries, _ := json.Marshal(uFacets["pose_series"])
	if !strings.Contains(string(rawSeries), "full_std") || !strings.Contains(string(rawSeries), "upper") {
		t.Fatalf("pose_series 应完整保留全身与上半身系列统计: %s", string(rawSeries))
	}
	rawCats, _ := json.Marshal(uFacets["pose_categories"])
	if strings.Contains(string(rawCats), "坐姿") || !strings.Contains(string(rawCats), "可爱系") {
		t.Fatalf("group=upper 下 pose_categories 应联动仅保留上半身分类: %s", string(rawCats))
	}

	// 2. 停用图库总开关时非管理员返回空并拦截代理访问
	common.SaveReferenceGallerySettingsMem(common.ReferenceGallerySettings{Enabled: false, HideSensitive: true})
	recDis, envDis := env.doJSON(t, http.MethodGet, "/api/v1/characters/gallery?type=face", nil)
	if recDis.Code != http.StatusOK || envDis.Data.(map[string]any)["enabled"] != false || toInt(envDis.Data.(map[string]any)["total"]) != 0 {
		t.Fatalf("停用图库时应返回 enabled=false, total=0: %s", recDis.Body.String())
	}
	imgDisReq := httptest.NewRequest(http.MethodGet, "/api/v1/characters/gallery/image?id="+url.QueryEscape("face:f71f980dde3"), nil)
	imgDisReq.Header.Set("Authorization", "Bearer "+env.token)
	imgDisRec := httptest.NewRecorder()
	env.router.ServeHTTP(imgDisRec, imgDisReq)
	if imgDisRec.Code != http.StatusForbidden {
		t.Fatalf("停用图库时访问图片期望 403，实际 %d", imgDisRec.Code)
	}

	// 3. validateRefGalleryUpstreamURL 白名单与 SSRF 防护校验
	badURLs := []string{
		"http://ai-pose-gallery.pages.dev/img/P001.png",
		"https://127.0.0.1/img/P001.png",
		"https://evil.example.com/img/P001.png",
		"https://ai-pose-gallery.pages.dev/img/P001.png?redirect=http://10.0.0.1",
		"https://ai-pose-gallery.pages.dev/etc/passwd",
	}
	for _, u := range badURLs {
		if err := validateRefGalleryUpstreamURL(u, "pose", "full"); err == nil {
			t.Fatalf("上游 URL 白名单未拦截高危地址: %s", u)
		}
	}
	if err := validateRefGalleryUpstreamURL("https://ai-pose-gallery.pages.dev/img/full_single_P001.png", "pose", "full"); err != nil {
		t.Fatalf("合法白名单姿态 URL 误拦截: %v", err)
	}
}

func TestReferenceGalleryProxySecurityLocalFaceCacheAndSave(t *testing.T) {
	common.ResetReferenceGalleryMemForTest()
	defer common.ResetReferenceGalleryMemForTest()

	galleryDir := t.TempDir()
	t.Setenv("OPC_REFERENCE_GALLERY_DIR", galleryDir)

	env := newV2TestEnv(t, "ws_v2_gal_proxy")
	defer env.closeFn()

	// 0. 未鉴权访问期望 401，?token= 查询参数与 HEAD 请求正常放行
	noAuthReq := httptest.NewRequest(http.MethodGet, "/api/v1/characters/gallery/image?id="+url.QueryEscape("face:f71f980dde3"), nil)
	noAuthRec := httptest.NewRecorder()
	env.router.ServeHTTP(noAuthRec, noAuthReq)
	if noAuthRec.Code != http.StatusUnauthorized {
		t.Fatalf("未登录直访图库代理期望 401，实际 %d", noAuthRec.Code)
	}

	// 1. 本地人像目录直读零外网请求 + nosniff + inline=1 + ?token= 鉴权 + HEAD
	facePNG := makeOpaqueRGBPNG(t, 48, 48)
	faceFullPath := filepath.Join(galleryDir, "faces", "full", "f71f980dde3.png")
	_ = os.MkdirAll(filepath.Dir(faceFullPath), 0o755)
	if err := os.WriteFile(faceFullPath, facePNG, 0o600); err != nil {
		t.Fatal(err)
	}
	fReq := httptest.NewRequest(http.MethodGet, "/api/v1/characters/gallery/image?id="+url.QueryEscape("face:f71f980dde3")+"&inline=1&token="+url.QueryEscape(env.token), nil)
	fRec := httptest.NewRecorder()
	env.router.ServeHTTP(fRec, fReq)
	if fRec.Code != http.StatusOK || fRec.Header().Get("X-Gallery-Source") != "local_face" ||
		fRec.Header().Get("X-Content-Type-Options") != "nosniff" ||
		!strings.HasPrefix(fRec.Header().Get("Content-Disposition"), "inline;") {
		t.Fatalf("本地人像直读响应异常: code=%d headers=%+v", fRec.Code, fRec.Header())
	}
	hReq := httptest.NewRequest(http.MethodHead, "/api/v1/characters/gallery/image?id="+url.QueryEscape("face:f71f980dde3")+"&inline=1", nil)
	hReq.Header.Set("Authorization", "Bearer "+env.token)
	hRec := httptest.NewRecorder()
	env.router.ServeHTTP(hRec, hReq)
	if hRec.Code != http.StatusOK || hRec.Body.Len() != 0 {
		t.Fatalf("HEAD 图库代理期望 200 且空体: code=%d len=%d", hRec.Code, hRec.Body.Len())
	}

	// 2. 代理安全防护：禁用 HTTP 302 重定向、魔数校验拦截非图片 HTML、超 12MB 拦截
	var mode atomic.Int32
	var remoteHits atomic.Int32
	posePNG := makeOpaqueRGBPNG(t, 64, 64)
	poseMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		remoteHits.Add(1)
		switch mode.Load() {
		case 1:
			http.Redirect(w, r, "http://127.0.0.1:9999/secret", http.StatusFound)
		case 2:
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write([]byte("<html>not a png</html>"))
		case 3:
			w.Header().Set("Content-Length", "13631488") // 13MB > 12MB
			w.WriteHeader(http.StatusOK)
		default:
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(posePNG)
		}
	}))
	defer poseMock.Close()
	setRefGalleryOriginForTest("https://ai-pose-gallery.pages.dev", poseMock.URL)
	defer setRefGalleryOriginForTest("https://ai-pose-gallery.pages.dev", "")

	fetchPose := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/characters/gallery/image?id="+url.QueryEscape("pose:full_single_P001")+"&angle=front&inline=1", nil)
		req.Header.Set("Authorization", "Bearer "+env.token)
		rec := httptest.NewRecorder()
		env.router.ServeHTTP(rec, req)
		return rec
	}

	for _, tc := range []struct {
		m    int32
		want string
	}{
		{1, "重定向"},
		{2, "有效 PNG/JPEG/WebP"},
		{3, "12MB"},
	} {
		mode.Store(tc.m)
		rec := fetchPose()
		if rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), tc.want) {
			t.Fatalf("代理安全防护(mode=%d)期望 502 含 %q，实际 %d: %s", tc.m, tc.want, rec.Code, rec.Body.String())
		}
	}

	// 3. 首次代理成功写入磁盘缓存 -> 二次访问 zero external hit 走 disk_cache
	mode.Store(0)
	remoteHits.Store(0)
	rec1 := fetchPose()
	if rec1.Code != http.StatusOK || rec1.Header().Get("X-Gallery-Source") != "remote_proxy" || remoteHits.Load() != 1 {
		t.Fatalf("首次代理加载姿态失败: code=%d source=%s hits=%d", rec1.Code, rec1.Header().Get("X-Gallery-Source"), remoteHits.Load())
	}
	rec2 := fetchPose()
	if rec2.Code != http.StatusOK || rec2.Header().Get("X-Gallery-Source") != "disk_cache" || remoteHits.Load() != 1 {
		t.Fatalf("二次访问应命中磁盘缓存且零外网请求: code=%d source=%s hits=%d", rec2.Code, rec2.Header().Get("X-Gallery-Source"), remoteHits.Load())
	}

	// 4. 收藏并入库私有资产 + character_catalog
	recSave, envSave := env.doJSON(t, http.MethodPost, "/api/v1/characters/gallery/save", map[string]any{
		"id": "pose:full_single_P001", "angle": "front", "save_as_asset": true,
	})
	if recSave.Code != http.StatusOK {
		t.Fatalf("收藏参考图入库失败: %d %s", recSave.Code, recSave.Body.String())
	}
	sd := envSave.Data.(map[string]any)
	if sd["asset_id"] == "" || sd["character_id"] == "" {
		t.Fatalf("收藏入库返回缺少 asset_id/character_id: %+v", sd)
	}

	// 5. 同工作空间重复保存相同参考图+视角应幂等复用已有资产，不同视角应独立入库
	recDup, envDup := env.doJSON(t, http.MethodPost, "/api/v1/characters/gallery/save", map[string]any{
		"id": "pose:full_single_P001", "angle": "front", "save_as_asset": true,
	})
	if recDup.Code != http.StatusOK {
		t.Fatalf("重复收藏参考图失败: %d %s", recDup.Code, recDup.Body.String())
	}
	sdDup := envDup.Data.(map[string]any)
	if sdDup["asset_id"] != sd["asset_id"] || sdDup["character_id"] != sd["character_id"] || sdDup["reused"] != true {
		t.Fatalf("重复保存应幂等复用并标记 reused=true: first=%+v second=%+v", sd, sdDup)
	}

	recLow, envLow := env.doJSON(t, http.MethodPost, "/api/v1/characters/gallery/save", map[string]any{
		"id": "pose:full_single_P001", "angle": "low", "save_as_asset": true,
	})
	if recLow.Code != http.StatusOK {
		t.Fatalf("同 ID 不同视角保存失败: %d %s", recLow.Code, recLow.Body.String())
	}
	sdLow := envLow.Data.(map[string]any)
	if sdLow["asset_id"] == "" || sdLow["asset_id"] == sd["asset_id"] || sdLow["angle"] != "low" {
		t.Fatalf("不同视角应生成独立 asset_id: front=%+v low=%+v", sd, sdLow)
	}
}
