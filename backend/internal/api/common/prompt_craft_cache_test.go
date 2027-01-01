package common

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ai-opc/opc-server/internal/config"
)

func TestPromptCraftMtimeCacheAndWorkspaceIsolation(t *testing.T) {
	InvalidatePromptCraftCache()
	t.Cleanup(InvalidatePromptCraftCache)

	tmpAssets := t.TempDir()
	catDir := filepath.Join(tmpAssets, "catalog")
	if err := os.MkdirAll(catDir, 0o755); err != nil {
		t.Fatalf("创建临时目录失败: %v", err)
	}
	catPath := filepath.Join(catDir, "prompt_craft_library.json")
	writeItems := func(title string) {
		payload := map[string]any{
			"items": []map[string]any{
				{
					"id":           "craft_ws_pub",
					"workspace_id": "",
					"category":     "performance",
					"sub_category": "facial",
					"title":        title,
					"prompt_zh":    "测试公共描述",
					"prompt_en":    "public test guidance",
					"enabled":      true,
				},
				{
					"id":           "craft_ws_a",
					"workspace_id": "ws_alpha",
					"category":     "camera",
					"title":        "Alpha专属运镜",
					"prompt_zh":    "仅 Alpha 可见",
					"prompt_en":    "alpha camera only",
					"enabled":      true,
				},
			},
		}
		b, _ := json.Marshal(payload)
		if err := os.WriteFile(catPath, b, 0o644); err != nil {
			t.Fatalf("写入测试目录文件失败: %v", err)
		}
	}

	writeItems("初始公共标题")
	d := &Deps{Config: &config.Config{AssetsDir: tmpAssets}}

	snap1 := loadPromptCraftSnapshotFromDisk(d)
	if snap1 == nil || len(snap1.allSorted) != 2 {
		t.Fatalf("首次加载异常: %+v", snap1)
	}
	// 相同 mtime 与文件大小必须命中同一内存快照指针
	snap2 := loadPromptCraftSnapshotFromDisk(d)
	if snap1 != snap2 {
		t.Fatalf("mtime 未变化时应命中读写锁缓存")
	}

	// 修改文件并推进 mtime，验证缓存自动刷新
	writeItems("更新后公共标题")
	future := time.Now().Add(2 * time.Second)
	_ = os.Chtimes(catPath, future, future)
	snap3 := loadPromptCraftSnapshotFromDisk(d)
	if snap3 == snap1 || snap3.byID["craft_ws_pub"].Title != "更新后公共标题" {
		t.Fatalf("mtime 变化后应刷新缓存: got=%q", snap3.byID["craft_ws_pub"].Title)
	}

	// 验证按工作空间租户查询与隔离
	ctx := context.Background()
	alphaRes := SearchPromptCraftItems(ctx, d, PromptCraftFilter{WorkspaceID: "ws_alpha", IncludeDisabled: true})
	if len(alphaRes.Items) != 2 {
		t.Fatalf("ws_alpha 应同时看到公共与专属条目，实际=%d", len(alphaRes.Items))
	}
	betaRes := SearchPromptCraftItems(ctx, d, PromptCraftFilter{WorkspaceID: "ws_beta", IncludeDisabled: true})
	if len(betaRes.Items) != 1 || betaRes.Items[0].ID != "craft_ws_pub" {
		t.Fatalf("ws_beta 不应越权看到 ws_alpha 私有条目: %+v", betaRes.Items)
	}
	if _, ok := FindPromptCraftByIDForWorkspace(ctx, d, "ws_beta", "craft_ws_a"); ok {
		t.Fatal("跨工作空间按 ID 检索不应命中他租户条目")
	}
	if _, ok := FindPromptCraftByIDForWorkspace(ctx, d, "ws_alpha", "craft_ws_a"); !ok {
		t.Fatal("同工作空间 O(1) 检索应命中")
	}
}
