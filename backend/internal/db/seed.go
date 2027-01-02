package db

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/ai-opc/opc-server/internal/config"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/google/uuid"
)

// BootstrapAdminAndSeeds 初始化默认管理员账号、系统品牌设置、内置口播模板与外部种子资产目录。
func (d *Database) BootstrapAdminAndSeeds(ctx context.Context, cfg *config.Config) error {
	if err := d.ensureAdminAccount(ctx, cfg); err != nil {
		return err
	}
	if err := d.seedSystemSettings(ctx, cfg); err != nil {
		return err
	}
	if err := d.seedAdminRBACAndPolicies(ctx); err != nil {
		return err
	}
	if err := d.seedBuiltinTalkingTemplates(ctx); err != nil {
		return err
	}
	// 仅在缺失真实主播清单时兜底注入占位数据；存在 avatars.json 时直接以带图实拍主播为准
	if _, err := os.Stat(filepath.Join(cfg.AssetsDir, "characters", "avatars.json")); err != nil {
		if err := d.seedBuiltinPublicAvatars(ctx); err != nil {
			return err
		}
	}
	// 从 assets/catalog 与 assets/characters 幂等同步最新生成资产
	d.syncJSONSeedFiles(ctx, cfg.AssetsDir)
	return nil
}

func (d *Database) ensureAdminAccount(ctx context.Context, cfg *config.Config) error {
	var existingID string
	err := d.Pool.QueryRow(ctx, `SELECT id FROM users WHERE username=$1`, cfg.InitAdminUsername).Scan(&existingID)
	if err == nil && existingID != "" {
		return nil
	}

	hash, err := security.HashPassword(cfg.InitAdminPassword)
	if err != nil {
		return fmt.Errorf("初始化管理员密码不符合安全策略: %w", err)
	}
	uid := "usr_admin_" + uuid.NewString()[:8]
	wid := "ws_admin_" + uuid.NewString()[:8]
	mid := "mem_" + uuid.NewString()[:8]

	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `
		INSERT INTO users(id, username, nickname, password_hash, role, status)
		VALUES($1, $2, $3, $4, 'admin', 'active')
		ON CONFLICT (username) DO NOTHING
	`, uid, cfg.InitAdminUsername, cfg.InitAdminNickname, hash); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO workspaces(id, owner_user_id, name)
		VALUES($1, $2, '默认总控工作空间')
	`, wid, uid); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO memberships(id, user_id, tier, points_balance)
		VALUES($1, $2, 'enterprise', 999999)
	`, mid, uid); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	slog.Info("已初始化默认管理员账号与工作空间", "username", cfg.InitAdminUsername, "workspace_id", wid)
	return nil
}

func (d *Database) seedSystemSettings(ctx context.Context, cfg *config.Config) error {
	brandVal, _ := json.Marshal(map[string]string{
		"brand_name":     cfg.BrandName,
		"brand_subtitle": cfg.BrandSubtitle,
		"copyright_text": cfg.CopyrightText,
	})
	if _, err := d.Pool.Exec(ctx, `
		INSERT INTO system_settings(key, value, description)
		VALUES('branding', $1::jsonb, '动态品牌名称、副标题与版权文案')
		ON CONFLICT (key) DO NOTHING
	`, string(brandVal)); err != nil {
		return err
	}
	// 幂等清洗历史库中可能残留的旧基础设施版权文案（含 SRVOR / Powered by）
	_, _ = d.Pool.Exec(ctx, `
		UPDATE system_settings
		SET value = jsonb_set(value, '{copyright_text}', to_jsonb($1::text), true), updated_at = NOW()
		WHERE key = 'branding'
		  AND (UPPER(COALESCE(value->>'copyright_text', '')) LIKE '%SRVOR%' OR UPPER(COALESCE(value->>'copyright_text', '')) LIKE '%POWERED BY%')
	`, cfg.CopyrightText)
	return nil
}

func (d *Database) seedBuiltinTalkingTemplates(ctx context.Context) error {
	templates := []struct {
		id, code, name, category, ratio, desc string
		fps                                   int
		spec                                  map[string]any
	}{
		{"tpl_glass_star", "glass_star_orbit", "流光环绕口播", "full_motion", "16:9", "开场人物前景压字标题、阶段胶囊进度条、3D 椭圆流光轨道与通透要点浮卡", 30, map[string]any{"stages": []string{"01素材", "02包装", "03成片", "04场景"}, "orbit": true, "rmbg_hero": true}},
		{"tpl_talking_notes", "talking_notes", "口播笔记", "full_motion", "16:9", "左上角双行主题标、左右交替编号毛玻璃笔记卡与黑底圆角条字幕", 30, map[string]any{"note_cards": true, "subtitle_bar": "rounded_dark"}},
		{"tpl_knowledge_blue", "knowledge_blue_card", "知识蓝卡", "short_ops", "9:16", "清爽靛蓝知识标题卡片、重点关键词高亮与结构化步骤条", 30, map[string]any{"accent": "#4F46E5", "card_position": "top"}},
		{"tpl_beauty_fast", "beauty_fast", "美妆快节奏", "full_motion", "16:9", "快节奏开场压头大字、环绕小窗与右侧毛玻璃勾选清单浮卡", 30, map[string]any{"checklist": true, "accent": "#EC4899"}},
		{"tpl_minimal_sub", "minimal_subtitle", "极简字幕", "basic_pack", "9:16", "干净高对比无干扰双行硬字幕，适配口播与纪实画面", 30, map[string]any{"subtitle_style": "clean_stroke"}},
		{"tpl_cinema_margin", "cinema_margin", "电影留白", "short_ops", "9:16", "2.35:1 电影感上下黑边留白与极简衬线居中字幕", 24, map[string]any{"letterbox": true}},
	}
	for _, t := range templates {
		specBytes, _ := json.Marshal(t.spec)
		if _, err := d.Pool.Exec(ctx, `
			INSERT INTO talking_templates(id, code, name, category, aspect_ratio, target_fps, description, layout_spec, is_builtin)
			VALUES($1, $2, $3, $4, $5, $6, $7, $8::jsonb, TRUE)
			ON CONFLICT (code) DO NOTHING
		`, t.id, t.code, t.name, t.category, t.ratio, t.fps, t.desc, string(specBytes)); err != nil {
			return err
		}
	}
	// 幂等清洗历史库中旧版预设名称与描述（不覆盖用户自定义改名）
	_, _ = d.Pool.Exec(ctx, `
		UPDATE talking_templates
		SET name = $1, description = $2
		WHERE code = 'glass_star_orbit' AND name = '玻璃星轨口播'
	`, "流光环绕口播", "开场人物前景压字标题、阶段胶囊进度条、3D 椭圆流光轨道与通透要点浮卡")
	return nil
}

func (d *Database) seedBuiltinPublicAvatars(ctx context.Context) error {
	defaults := []struct{ id, name, scene string }{
		{"pub_beauty_host", "美妆主播", "精致明亮书房直播间，白色针织上衣、丸子头、领夹麦"},
		{"pub_fitness_coach", "健身教练", "现代办公书房坐姿，浅灰蓝针织上衣、自然双手讲解"},
		{"pub_finance_blogger", "财经博主", "大理石桌直播间，浅粉针织上衣、专业手势与清晰口播"},
		{"pub_home_blogger", "居家博主", "温暖米色客厅沙发背景，米白短袖针织衫、亲切居家感"},
		{"pub_education_blogger", "教育博主", "书架与绿植窗边书桌，米色针织马甲配浅蓝衬衫、细框眼镜"},
	}
	for _, a := range defaults {
		if _, err := d.Pool.Exec(ctx, `
			INSERT INTO avatar_custom_roles(id, workspace_id, name, scene_desc, is_public)
			VALUES($1, NULL, $2, $3, TRUE)
			ON CONFLICT (id) DO NOTHING
		`, a.id, a.name, a.scene); err != nil {
			return err
		}
	}
	return nil
}

// syncJSONSeedFiles 自动扫描 assets/catalog、assets/characters 与 assets/templates 目录并幂等导入数据库。
func (d *Database) syncJSONSeedFiles(ctx context.Context, assetsDir string) {
	if assetsDir == "" {
		return
	}
	d.importCatalogArray(ctx, filepath.Join(assetsDir, "catalog", "lora_catalog.json"), "lora_catalog")
	d.importCharactersJSON(ctx, filepath.Join(assetsDir, "characters", "avatars.json"), "avatar")
	d.cleanupEmptyLegacyPublicAvatars(ctx)
	d.importCharactersJSON(ctx, filepath.Join(assetsDir, "characters", "portraits.json"), "portrait")
	d.importCharactersJSON(ctx, filepath.Join(assetsDir, "characters", "outfits.json"), "outfit")
	d.importCharactersJSON(ctx, filepath.Join(assetsDir, "characters", "poses.json"), "pose")
	d.importPoseStructuresJSON(ctx, filepath.Join(assetsDir, "catalog", "pose_structures.json"))
	d.importDirectorScriptsJSON(ctx, filepath.Join(assetsDir, "catalog", "director_scripts.json"))
	d.importPromptLibraryJSON(ctx, filepath.Join(assetsDir, "catalog", "prompt_library.json"))
	d.importPromptCraftJSON(ctx, filepath.Join(assetsDir, "catalog", "prompt_craft_library.json"))
	d.importMotionTemplatesJSON(ctx, filepath.Join(assetsDir, "catalog", "motion_templates.json"))
	d.importDirectorPacksJSON(ctx, filepath.Join(assetsDir, "catalog", "director_packs.json"))
	d.importTalkingTemplatesJSON(ctx, filepath.Join(assetsDir, "templates", "talking_templates.json"))
}

// cleanupEmptyLegacyPublicAvatars 在已存在带图公共主播的前提下，清理早期残留的无图 pub_* 重复脏记录。
func (d *Database) cleanupEmptyLegacyPublicAvatars(ctx context.Context) {
	var validCount int
	if err := d.Pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM avatar_custom_roles
		WHERE is_public = TRUE AND workspace_id IS NULL AND COALESCE(image_path, '') <> ''
	`).Scan(&validCount); err != nil || validCount == 0 {
		return
	}
	_, _ = d.Pool.Exec(ctx, `
		DELETE FROM avatar_custom_roles
		WHERE is_public = TRUE AND workspace_id IS NULL
		  AND id LIKE 'pub_%'
		  AND asset_id IS NULL
		  AND COALESCE(image_path, '') = ''
		  AND COALESCE(public_image_url, '') = ''
	`)
}

func (d *Database) importCatalogArray(ctx context.Context, filePath, settingKey string) {
	raw, err := os.ReadFile(filePath)
	if err != nil || !json.Valid(raw) {
		return
	}
	_, _ = d.Pool.Exec(ctx, `
		INSERT INTO system_settings(key, value, description)
		VALUES($1, $2::jsonb, '自动同步的资产目录快照')
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = NOW()
	`, settingKey, string(raw))
}

func (d *Database) importCharactersJSON(ctx context.Context, filePath, kind string) {
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return
	}
	var items []map[string]any
	if err := json.Unmarshal(raw, &items); err != nil {
		var wrapper struct {
			Items []map[string]any `json:"items"`
		}
		if err2 := json.Unmarshal(raw, &wrapper); err2 != nil {
			return
		}
		items = wrapper.Items
	}
	for i, item := range items {
		id := strField(item, "id", fmt.Sprintf("seed_%s_%03d", kind, i+1))
		name := strField(item, "name", id)
		imgPath := strField(item, "image_path", strField(item, "file", ""))
		metaBytes, _ := json.Marshal(item)
		if kind == "avatar" {
			_, _ = d.Pool.Exec(ctx, `
				INSERT INTO avatar_custom_roles(id, workspace_id, name, scene_desc, image_path, is_public, meta)
				VALUES($1, NULL, $2, $3, $4, TRUE, $5::jsonb)
				ON CONFLICT (id) DO UPDATE SET image_path = EXCLUDED.image_path, meta = EXCLUDED.meta, updated_at = NOW()
			`, id, name, strField(item, "scene", strField(item, "description", "")), imgPath, string(metaBytes))
			continue
		}
		_, _ = d.Pool.Exec(ctx, `
			INSERT INTO character_catalog(id, workspace_id, kind, code, name, category, view_angle, color_tone, region, hairstyle, gender, image_path, prompt_zh, prompt_en, meta, is_public)
			VALUES($1, NULL, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14::jsonb, TRUE)
			ON CONFLICT (id) DO UPDATE SET image_path = EXCLUDED.image_path, meta = EXCLUDED.meta
		`, id, kind, strField(item, "code", ""), name, strField(item, "category", ""),
			strField(item, "angle", strField(item, "view_angle", "")), strField(item, "color_tone", ""),
			strField(item, "region", ""), strField(item, "hairstyle", ""), strField(item, "gender", ""),
			imgPath, strField(item, "prompt_zh", strField(item, "prompt", "")), strField(item, "prompt_en", ""), string(metaBytes))
	}
}

func (d *Database) importPoseStructuresJSON(ctx context.Context, filePath string) {
	items, err := ParsePoseStructuresFile(filePath)
	if err != nil {
		return
	}
	for i, item := range items {
		id := strField(item, "id", fmt.Sprintf("pose_struct_%03d", i+1))
		imgPath := strField(item, "image_path", "")
		svgPath := strField(item, "svg_path", "")
		metaBytes, _ := json.Marshal(item)
		_, _ = d.Pool.Exec(ctx, `
			INSERT INTO character_catalog(id, workspace_id, kind, code, name, category, view_angle, image_path, svg_path, prompt_zh, prompt_en, meta, is_public)
			VALUES($1, NULL, 'pose', $2, $3, $4, $5, $6, $7, $8, $9, $10::jsonb, TRUE)
			ON CONFLICT (id) DO UPDATE SET
				image_path = EXCLUDED.image_path,
				svg_path = EXCLUDED.svg_path,
				prompt_zh = EXCLUDED.prompt_zh,
				prompt_en = EXCLUDED.prompt_en,
				meta = EXCLUDED.meta
		`, id, strField(item, "code", ""), strField(item, "name", id), strField(item, "category", ""),
			strField(item, "angle", strField(item, "view_angle", "")), imgPath, svgPath,
			strField(item, "prompt_zh", ""), strField(item, "prompt_en", ""), string(metaBytes))
	}
}

func (d *Database) importDirectorScriptsJSON(ctx context.Context, filePath string) {
	items, err := ParseDirectorScriptsFile(filePath)
	if err != nil {
		return
	}
	for i, item := range items {
		id := strField(item, "id", fmt.Sprintf("dir_seed_%03d", i+1))
		totalDur := intField(item, []string{"total_duration_sec", "duration_s", "total_sec"}, 20)
		segDur := intField(item, []string{"segment_duration_sec", "segment_duration_s", "segment_sec"}, 10)
		bibleJSON := marshalJSONOrDefault(item["asset_bible"], "{}")
		segsJSON := marshalJSONOrDefault(item["segments"], "[]")
		tagsJSON := marshalJSONOrDefault(item["tags"], "[]")
		_, _ = d.Pool.Exec(ctx, `
			INSERT INTO director_scripts(id, workspace_id, script_kind, title, category, total_duration_sec, segment_duration_sec, aspect_ratio, h3_mode, hook_strategy, asset_bible, segments, tags)
			VALUES($1, NULL, 'template', $2, $3, $4, $5, $6, $7, $8, $9::jsonb, $10::jsonb, $11::jsonb)
			ON CONFLICT (id) DO UPDATE SET
				total_duration_sec = EXCLUDED.total_duration_sec,
				segment_duration_sec = EXCLUDED.segment_duration_sec,
				asset_bible = EXCLUDED.asset_bible,
				segments = EXCLUDED.segments,
				updated_at = NOW()
		`, id, strField(item, "title", id), strField(item, "category", "通用"),
			totalDur, segDur, strField(item, "aspect_ratio", "9:16"), strField(item, "h3_mode", "t2va"),
			strField(item, "hook_strategy", ""), bibleJSON, segsJSON, tagsJSON)
	}
}

func marshalJSONOrDefault(v any, fallback string) string {
	if v == nil {
		return fallback
	}
	raw, err := json.Marshal(v)
	if err != nil || len(raw) == 0 || string(raw) == "null" {
		return fallback
	}
	return string(raw)
}

func intField(m map[string]any, keys []string, fallback int) int {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			switch n := v.(type) {
			case float64:
				if int(n) > 0 {
					return int(n)
				}
			case int:
				if n > 0 {
					return n
				}
			}
		}
	}
	return fallback
}

func (d *Database) importPromptLibraryJSON(ctx context.Context, filePath string) {
	items, err := ParsePromptLibraryFile(filePath)
	if err != nil {
		return
	}
	for i, item := range items {
		id := strField(item, "id", fmt.Sprintf("prm_seed_%03d", i+1))
		cat := strField(item, "sub_category", strField(item, "category", "通用"))
		loraName := ExtractLoRAName(item)
		promptZH, promptEN := ExtractPromptTexts(item)
		tagsJSON := marshalJSONOrDefault(item["tags"], "[]")
		metaBytes, _ := json.Marshal(item)
		_, _ = d.Pool.Exec(ctx, `
			INSERT INTO prompt_templates(id, workspace_id, modality, title, category, prompt_zh, prompt_en, negative_prompt, recommended_lora, tags, meta)
			VALUES($1, NULL, $2, $3, $4, $5, $6, $7, $8, $9::jsonb, $10::jsonb)
			ON CONFLICT (id) DO UPDATE SET
				category = EXCLUDED.category,
				prompt_zh = CASE WHEN COALESCE(prompt_templates.prompt_zh, '') = '' THEN EXCLUDED.prompt_zh ELSE prompt_templates.prompt_zh END,
				prompt_en = CASE WHEN COALESCE(prompt_templates.prompt_en, '') = '' THEN EXCLUDED.prompt_en ELSE prompt_templates.prompt_en END,
				recommended_lora = EXCLUDED.recommended_lora,
				tags = EXCLUDED.tags,
				meta = EXCLUDED.meta
		`, id, strField(item, "modality", "t2i"), strField(item, "title", id),
			cat, promptZH, promptEN, strField(item, "negative_prompt", ""),
			loraName, tagsJSON, string(metaBytes))
	}
}

func (d *Database) importPromptCraftJSON(ctx context.Context, filePath string) {
	items, err := ParsePromptCraftFile(filePath)
	if err != nil {
		return
	}
	for i, item := range items {
		id := strField(item, "id", fmt.Sprintf("craft_seed_%04d", i+1))
		domain := strField(item, "domain", "emotion_arc")
		cat := strField(item, "category", "通用")
		subCat := strField(item, "sub_category", cat)
		title := strField(item, "title", id)
		summary := strField(item, "summary", "")
		promptZH := strField(item, "prompt_zh", "")
		promptEN := strField(item, "prompt_en", "")
		neg := strField(item, "negative_prompt", "")
		modsJSON := marshalJSONOrDefault(item["applicable_modules"], "[]")
		tagsJSON := marshalJSONOrDefault(item["tags"], "[]")
		metaJSON := marshalJSONOrDefault(item["meta"], "{}")
		sortOrder := intField(item, []string{"sort_order"}, i+1)
		_, _ = d.Pool.Exec(ctx, `
			INSERT INTO prompt_craft_items(
				id, workspace_id, domain, category, sub_category, title, summary,
				prompt_zh, prompt_en, negative_prompt, applicable_modules, tags, meta, enabled, sort_order
			)
			VALUES($1, NULL, $2, $3, $4, $5, $6, $7, $8, $9, $10::jsonb, $11::jsonb, $12::jsonb, TRUE, $13)
			ON CONFLICT (id) DO UPDATE SET
				summary = EXCLUDED.summary,
				prompt_zh = EXCLUDED.prompt_zh,
				prompt_en = EXCLUDED.prompt_en,
				negative_prompt = EXCLUDED.negative_prompt,
				meta = EXCLUDED.meta,
				updated_at = NOW()
			WHERE prompt_craft_items.workspace_id IS NULL
			  AND COALESCE(EXCLUDED.meta->>'catalog_revision', '') <> ''
			  AND COALESCE(prompt_craft_items.meta->>'catalog_revision', '') <> COALESCE(EXCLUDED.meta->>'catalog_revision', '')
			  AND COALESCE(prompt_craft_items.meta->>'user_edited', 'false') <> 'true'
		`, id, domain, cat, subCat, title, summary, promptZH, promptEN, neg, modsJSON, tagsJSON, metaJSON, sortOrder)
	}
}

func (d *Database) importTalkingTemplatesJSON(ctx context.Context, filePath string) {
	items, err := ParseTalkingTemplatesFile(filePath)
	if err != nil {
		return
	}
	for i, item := range items {
		slug := strField(item, "id", fmt.Sprintf("tpl_ext_%03d", i+1))
		recID := "tpl_" + slug
		previewURL := strField(item, "preview_url", strField(item, "preview_image", ""))
		fps := intField(item, []string{"target_fps", "fps"}, 30)
		specJSON := marshalJSONOrDefault(item, "{}")
		_, _ = d.Pool.Exec(ctx, `
			INSERT INTO talking_templates(id, code, name, category, aspect_ratio, target_fps, preview_url, description, layout_spec, is_builtin)
			VALUES($1, $2, $3, $4, $5, $6, $7, $8, $9::jsonb, TRUE)
			ON CONFLICT (code) DO UPDATE SET
				name = EXCLUDED.name,
				category = EXCLUDED.category,
				aspect_ratio = EXCLUDED.aspect_ratio,
				target_fps = EXCLUDED.target_fps,
				preview_url = EXCLUDED.preview_url,
				description = EXCLUDED.description,
				layout_spec = EXCLUDED.layout_spec
		`, recID, slug, strField(item, "name", slug), strField(item, "category", "full_motion"),
			strField(item, "aspect_ratio", "16:9"), fps, previewURL, strField(item, "description", ""), specJSON)
	}
}

func normalizeSeedOutputURL(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "/") {
		return s
	}
	if strings.HasPrefix(s, "output/") {
		return "/" + s
	}
	return "/output/" + strings.TrimLeft(s, "/")
}

func (d *Database) importMotionTemplatesJSON(ctx context.Context, filePath string) {
	items, err := ParseMotionTemplatesFile(filePath)
	if err != nil {
		return
	}
	for i, item := range items {
		id := strField(item, "id", fmt.Sprintf("mt_seed_%03d", i+1))
		name := strField(item, "name", id)
		tplType := strField(item, "template_type", strField(item, "kind", "white_model"))
		srcType := strField(item, "source_type", "open_dataset")
		longSide := intField(item, []string{"long_side", "height", "width"}, 512)
		if longSide >= 700 {
			longSide = 768
		} else {
			longSide = 512
		}
		windowSec := intField(item, []string{"window_sec", "duration_sec"}, 5)
		if windowSec <= 0 {
			windowSec = 5
		}
		metaCopy := map[string]any{}
		for k, v := range item {
			metaCopy[k] = v
		}
		if vp := strField(item, "video_url", strField(item, "video_path", "")); vp != "" {
			metaCopy["video_url"] = normalizeSeedOutputURL(vp)
		}
		if svp := strField(item, "source_video_url", strField(item, "source_video_path", "")); svp != "" {
			metaCopy["source_video_url"] = normalizeSeedOutputURL(svp)
		}
		if tp := strField(item, "thumbnail_url", strField(item, "thumbnail_path", "")); tp != "" {
			metaCopy["thumbnail_url"] = normalizeSeedOutputURL(tp)
		}
		metaCopy["is_public"] = true
		metaJSON := marshalJSONOrDefault(metaCopy, "{}")
		chkJSON := marshalJSONOrDefault(map[string]any{"seeded_builtin": true, "motion_clean": true}, "{}")
		_, _ = d.Pool.Exec(ctx, `
			INSERT INTO motion_templates(
				id, workspace_id, name, template_type, source_type, long_side, window_sec,
				review_status, review_checklist, meta
			) VALUES($1, NULL, $2, $3, $4, $5, $6, 'approved', $7::jsonb, $8::jsonb)
			ON CONFLICT (id) DO UPDATE SET
				name = EXCLUDED.name,
				template_type = EXCLUDED.template_type,
				source_type = EXCLUDED.source_type,
				long_side = EXCLUDED.long_side,
				window_sec = EXCLUDED.window_sec,
				review_status = 'approved',
				meta = EXCLUDED.meta,
				updated_at = NOW()
		`, id, name, tplType, srcType, longSide, windowSec, chkJSON, metaJSON)
	}
}

func (d *Database) importDirectorPacksJSON(ctx context.Context, filePath string) {
	items, err := ParseDirectorPacksFile(filePath)
	if err != nil {
		return
	}
	// 放宽早期 NOT NULL 约束，幂等支持 workspace_id IS NULL 公共示范导演包
	_, _ = d.Pool.Exec(ctx, `ALTER TABLE director_packs ALTER COLUMN workspace_id DROP NOT NULL`)
	_, _ = d.Pool.Exec(ctx, `ALTER TABLE director_packs ALTER COLUMN user_id DROP NOT NULL`)
	for i, item := range items {
		id := strField(item, "id", fmt.Sprintf("pack_seed_%03d", i+1))
		name := strField(item, "name", strField(item, "title", id))
		desc := strField(item, "description", strField(item, "summary", ""))
		wfID := strField(item, "workflow_id", "DIRECTOR_TESTED8")
		commonJSON := marshalJSONOrDefault(item["common_params"], "{}")
		segsJSON := marshalJSONOrDefault(item["segments"], "[]")
		assetRefsRaw := item["asset_refs"]
		if assetRefsRaw == nil {
			assetRefsRaw = item["assets_manifest"]
		}
		if assetRefsRaw == nil {
			assetRefsRaw = item["reference_images"]
		}
		refsJSON := marshalJSONOrDefault(assetRefsRaw, "[]")
		_, _ = d.Pool.Exec(ctx, `
			INSERT INTO director_packs(
				id, workspace_id, user_id, name, description, workflow_id, common_params, segments, asset_refs
			) VALUES($1, NULL, NULL, $2, $3, $4, $5::jsonb, $6::jsonb, $7::jsonb)
			ON CONFLICT (id) DO UPDATE SET
				name = EXCLUDED.name,
				description = EXCLUDED.description,
				workflow_id = EXCLUDED.workflow_id,
				common_params = EXCLUDED.common_params,
				segments = EXCLUDED.segments,
				asset_refs = EXCLUDED.asset_refs,
				updated_at = NOW()
		`, id, name, desc, wfID, commonJSON, segsJSON, refsJSON)
	}
}

func strField(m map[string]any, key, fallback string) string {
	if v, ok := m[key]; ok {
		if s, ok := v.(string); ok && s != "" {
			return s
		}
	}
	return fallback
}
