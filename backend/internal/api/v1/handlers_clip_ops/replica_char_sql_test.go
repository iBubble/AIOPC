package handlers_clip_ops

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/config"
)

func TestFindLocalCatalogCharacterIncludesPoseStructures(t *testing.T) {
	assetsDir := "/Users/gemini/Projects/Own/OPC/assets"
	if _, err := os.Stat(filepath.Join(assetsDir, "catalog", "pose_structures.json")); err != nil {
		cand := filepath.Clean(filepath.Join("..", "..", "..", "..", "..", "assets"))
		assetsDir = cand
	}
	deps := &common.Deps{Config: &config.Config{AssetsDir: assetsDir}}

	id, imgPath := findLocalCatalogCharacter(deps, "pose_042")
	if id != "pose_042" || !strings.Contains(imgPath, "pose_struct_042.png") {
		t.Fatalf("期望命中 pose_042 姿态结构项，实际 id=%q imgPath=%q", id, imgPath)
	}

	resolved, ok := resolveReplicaCharDetail(context.Background(), deps, "ws_test", "pose_042")
	if !ok || len(resolved.File.Data) == 0 || resolved.CharID != "pose_042" {
		t.Fatalf("期望通过 pose_042 加载本地姿势图字节，实际 ok=%v charID=%q bytes=%d", ok, resolved.CharID, len(resolved.File.Data))
	}
}
