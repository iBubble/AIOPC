package db

import (
	"context"
	"io/fs"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/ai-opc/opc-server/migrations"
)

// stripSQLCommentsAndStrings 剔除 SQL 注释与单引号字面量，避免括号统计与关键字校验受字面量干扰。
func stripSQLCommentsAndStrings(src string) string {
	var b strings.Builder
	b.Grow(len(src))
	inSingleQuote := false
	inLineComment := false
	inBlockComment := false

	for i := 0; i < len(src); i++ {
		ch := src[i]
		next := byte(0)
		if i+1 < len(src) {
			next = src[i+1]
		}
		if inLineComment {
			if ch == '\n' {
				inLineComment = false
				b.WriteByte('\n')
			}
			continue
		}
		if inBlockComment {
			if ch == '*' && next == '/' {
				inBlockComment = false
				i++
			}
			continue
		}
		if inSingleQuote {
			if ch == '\'' && next == '\'' {
				i++
				continue
			}
			if ch == '\'' {
				inSingleQuote = false
				b.WriteByte(' ')
			}
			continue
		}
		if ch == '-' && next == '-' {
			inLineComment = true
			i++
			continue
		}
		if ch == '/' && next == '*' {
			inBlockComment = true
			i++
			continue
		}
		if ch == '\'' {
			inSingleQuote = true
			b.WriteByte(' ')
			continue
		}
		b.WriteByte(ch)
	}
	return b.String()
}

// splitSQLStatements 按顶层分号拆分 SQL 语句（忽略注释与字符串内分号）。
func splitSQLStatements(src string) []string {
	cleaned := stripSQLCommentsAndStrings(src)
	parts := strings.Split(cleaned, ";")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func TestEmbeddedMigrationsOrderAndSQLSafety(t *testing.T) {
	entries, err := fs.ReadDir(migrations.FS, ".")
	if err != nil {
		t.Fatalf("读取内嵌迁移目录失败: %v", err)
	}
	var got []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".sql") {
			got = append(got, e.Name())
		}
	}
	sort.Strings(got)
	want := []string{
		"001_init.sql",
		"002_widen_task_stage.sql",
		"003_admin_rbac_points.sql",
		"004_points_system_full.sql",
		"005_v2_protocol_director_assets.sql",
		"006_v2_clip_ranges_revisions.sql",
		"007_rbac_front_menus_and_phone.sql",
		"008_prompt_craft_skills.sql",
		"009_task_generation_timing.sql",
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("内嵌 SQL 迁移序列表不一致: got=%v want=%v", got, want)
	}
	for _, name := range got {
		raw, err := fs.ReadFile(migrations.FS, name)
		if err != nil {
			t.Fatalf("读取 %s 失败: %v", name, err)
		}
		cleaned := stripSQLCommentsAndStrings(string(raw))
		depth := 0
		for i := 0; i < len(cleaned); i++ {
			switch cleaned[i] {
			case '(':
				depth++
			case ')':
				depth--
				if depth < 0 {
					t.Fatalf("%s 存在多余右括号", name)
				}
			}
		}
		if depth != 0 {
			t.Fatalf("%s 括号未闭合: depth=%d", name, depth)
		}
		if strings.Contains(strings.ToUpper(cleaned), "CONCURRENTLY") {
			t.Fatalf("%s 不得包含 CONCURRENTLY（Database.Migrate 在单事务内执行）", name)
		}
	}
}

func TestMigration006SchemaCompletenessAndIdempotency(t *testing.T) {
	var priorBuf strings.Builder
	for _, name := range []string{
		"001_init.sql",
		"002_widen_task_stage.sql",
		"003_admin_rbac_points.sql",
		"004_points_system_full.sql",
		"005_v2_protocol_director_assets.sql",
	} {
		b, err := fs.ReadFile(migrations.FS, name)
		if err != nil {
			t.Fatalf("读取前置迁移 %s 失败: %v", name, err)
		}
		priorBuf.Write(b)
		priorBuf.WriteByte('\n')
	}
	priorCleaned := strings.ToUpper(stripSQLCommentsAndStrings(priorBuf.String()))

	raw006, err := fs.ReadFile(migrations.FS, "006_v2_clip_ranges_revisions.sql")
	if err != nil {
		t.Fatalf("读取 006_v2_clip_ranges_revisions.sql 失败: %v", err)
	}
	sql006 := string(raw006)
	cleaned006 := strings.ToUpper(stripSQLCommentsAndStrings(sql006))

	for _, forbidden := range []string{"DROP TABLE", "DROP COLUMN", "DROP INDEX", "TRUNCATE "} {
		if strings.Contains(cleaned006, forbidden) {
			t.Fatalf("006 迁移严禁包含破坏性 DDL %q", forbidden)
		}
	}

	stmts := splitSQLStatements(sql006)
	if len(stmts) < 12 {
		t.Fatalf("006 迁移语句数量异常过少: %d", len(stmts))
	}
	for _, stmt := range stmts {
		norm := strings.Join(strings.Fields(strings.ToUpper(stmt)), " ")
		switch {
		case strings.HasPrefix(norm, "CREATE TABLE "):
			if !strings.HasPrefix(norm, "CREATE TABLE IF NOT EXISTS ") {
				t.Fatalf("CREATE TABLE 必须使用 IF NOT EXISTS: %s", stmt)
			}
		case strings.HasPrefix(norm, "CREATE INDEX "), strings.HasPrefix(norm, "CREATE UNIQUE INDEX "):
			if !strings.Contains(norm, "IF NOT EXISTS ") {
				t.Fatalf("CREATE INDEX 必须使用 IF NOT EXISTS: %s", stmt)
			}
		case strings.HasPrefix(norm, "ALTER TABLE "):
			addCount := strings.Count(norm, " ADD ")
			ifNotExistsCount := strings.Count(norm, "ADD COLUMN IF NOT EXISTS ")
			if addCount == 0 || addCount != ifNotExistsCount {
				t.Fatalf("ALTER TABLE ADD 必须全部使用 ADD COLUMN IF NOT EXISTS: %s", stmt)
			}
		}
	}

	requiredPriorTables := []string{
		"WORKSPACES", "SOCIAL_ACCOUNTS", "DIRECTOR_PACKS", "CLIP_CANDIDATES",
		"CLIP_PROJECTS", "CLIP_VERSIONS", "PUBLISH_ANALYTICS",
		"WECHAT_KF_CHANNELS", "MEDIA_ASSETS", "POINTS_LEDGER",
	}
	for _, tbl := range requiredPriorTables {
		if !strings.Contains(priorCleaned, "CREATE TABLE IF NOT EXISTS "+tbl) {
			t.Fatalf("前置迁移未定义目标表 %s", tbl)
		}
	}

	raw003, err := fs.ReadFile(migrations.FS, "003_admin_rbac_points.sql")
	if err != nil {
		t.Fatalf("读取 003_admin_rbac_points.sql 失败: %v", err)
	}
	norm003 := strings.Join(strings.Fields(string(raw003)), " ")
	for _, col := range []string{"workspace_id VARCHAR(64) NOT NULL DEFAULT ''", "change_type VARCHAR(32) NOT NULL", "created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()"} {
		if !strings.Contains(norm003, col) {
			t.Fatalf("003 points_ledger 缺少预期列定义 %q", col)
		}
	}

	norm006 := strings.Join(strings.Fields(sql006), " ")
	requiredPatterns := []string{
		`ALTER TABLE clip_candidates [^;]*ADD COLUMN IF NOT EXISTS ranges_json JSONB NOT NULL DEFAULT '\[\]'::jsonb`,
		`ALTER TABLE clip_candidates [^;]*ADD COLUMN IF NOT EXISTS face_track_meta JSONB NOT NULL DEFAULT '\{\}'::jsonb`,
		`ALTER TABLE clip_candidates [^;]*ADD COLUMN IF NOT EXISTS review_notes TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE clip_candidates [^;]*ADD COLUMN IF NOT EXISTS version_tag VARCHAR\(32\) NOT NULL DEFAULT 'v1'`,
		`ALTER TABLE clip_projects [^;]*ADD COLUMN IF NOT EXISTS project_meta JSONB NOT NULL DEFAULT '\{\}'::jsonb`,
		`ALTER TABLE clip_projects [^;]*ADD COLUMN IF NOT EXISTS export_history JSONB NOT NULL DEFAULT '\[\]'::jsonb`,
		`ALTER TABLE clip_versions ADD COLUMN IF NOT EXISTS diff_summary JSONB NOT NULL DEFAULT '\{\}'::jsonb`,
		`ALTER TABLE publish_analytics [^;]*ADD COLUMN IF NOT EXISTS ctr_rate DOUBLE PRECISION NOT NULL DEFAULT 0`,
		`ALTER TABLE publish_analytics [^;]*ADD COLUMN IF NOT EXISTS completion_rate DOUBLE PRECISION NOT NULL DEFAULT 0`,
		`ALTER TABLE publish_analytics [^;]*ADD COLUMN IF NOT EXISTS conversion_count INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE publish_analytics [^;]*ADD COLUMN IF NOT EXISTS diagnosis_json JSONB NOT NULL DEFAULT '\{\}'::jsonb`,
		`ALTER TABLE wechat_kf_channels ADD COLUMN IF NOT EXISTS sync_error_count INTEGER NOT NULL DEFAULT 0`,
		`CREATE TABLE IF NOT EXISTS kf_sync_dead_letters \([^;]*channel_type[^;]*event_type[^;]*payload[^;]*retry_count[^;]*next_retry_at`,
		`CREATE TABLE IF NOT EXISTS social_token_refresh_jobs \([^;]*account_id[^;]*job_status[^;]*scheduled_at[^;]*alert_sent`,
		`CREATE TABLE IF NOT EXISTS director_pack_revisions \([^;]*pack_id[^;]*workspace_id[^;]*revision_no[^;]*payload[^;]*changelog`,
		`CREATE TABLE IF NOT EXISTS asset_lineage_edges \([^;]*workspace_id[^;]*parent_asset_id[^;]*child_asset_id[^;]*edge_type[^;]*task_id[^;]*meta JSONB`,
		`CREATE INDEX IF NOT EXISTS idx_asset_lineage_edges_ws_parent ON asset_lineage_edges\(workspace_id, parent_asset_id\)`,
		`CREATE INDEX IF NOT EXISTS idx_asset_lineage_edges_ws_child ON asset_lineage_edges\(workspace_id, child_asset_id\)`,
		`ALTER TABLE media_assets ADD COLUMN IF NOT EXISTS compliance_meta JSONB NOT NULL DEFAULT '\{\}'::jsonb`,
		`CREATE INDEX IF NOT EXISTS idx_points_ledger_ws_created_type ON points_ledger\(workspace_id, created_at DESC, change_type\)`,
	}
	for _, pat := range requiredPatterns {
		re := regexp.MustCompile(pat)
		if !re.MatchString(norm006) {
			t.Fatalf("006 迁移缺少或偏离预期模式: %s", pat)
		}
	}

	if dsn := strings.TrimSpace(os.Getenv("OPC_TEST_DATABASE_URL")); dsn != "" {
		verifyLivePostgres006(t, dsn, sql006)
	}
}

func verifyLivePostgres006(t *testing.T, dsn, sql006 string) {
	t.Helper()
	ctx := context.Background()
	database, err := Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("连接测试 PostgreSQL 失败: %v", err)
	}
	defer database.Close()

	if err := database.Migrate(ctx); err != nil {
		t.Fatalf("首次执行 Database.Migrate 失败: %v", err)
	}
	if err := database.Migrate(ctx); err != nil {
		t.Fatalf("重复执行 Database.Migrate 失败: %v", err)
	}
	// 直接重复执行 006 SQL 验证裸语句全幂等
	if _, err := database.Pool.Exec(ctx, sql006); err != nil {
		t.Fatalf("重复执行 006 SQL 非幂等: %v", err)
	}

	checks := []struct {
		table string
		col   string
	}{
		{"clip_candidates", "ranges_json"}, {"clip_candidates", "face_track_meta"},
		{"clip_candidates", "review_notes"}, {"clip_candidates", "version_tag"},
		{"clip_projects", "project_meta"}, {"clip_projects", "export_history"},
		{"clip_versions", "diff_summary"}, {"publish_analytics", "ctr_rate"},
		{"publish_analytics", "completion_rate"}, {"publish_analytics", "conversion_count"},
		{"publish_analytics", "diagnosis_json"}, {"wechat_kf_channels", "sync_error_count"},
		{"kf_sync_dead_letters", "retry_count"}, {"social_token_refresh_jobs", "job_status"},
		{"director_pack_revisions", "revision_no"}, {"asset_lineage_edges", "edge_type"},
		{"media_assets", "compliance_meta"},
	}
	for _, c := range checks {
		var ok bool
		if err := database.Pool.QueryRow(ctx, `
			SELECT EXISTS(
				SELECT 1 FROM information_schema.columns
				WHERE table_schema='public' AND table_name=$1 AND column_name=$2
			)
		`, c.table, c.col).Scan(&ok); err != nil || !ok {
			t.Fatalf("在线库缺少列 %s.%s (err=%v)", c.table, c.col, err)
		}
	}
}
