package handlers_clip_ops

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
)

var (
	publishSchedulerInterval = 30 * time.Second
	douyinAPIBaseURL         = "https://open.douyin.com"
	publishSchedMu           sync.Mutex
	publishSchedStarted      = map[*common.Deps]bool{}
)

// startPublishTaskScheduler 启动轻量级后台定时任务扫描协程（每 30s 查到点 scheduled/queued 任务并自动执行发布或打包）。
func startPublishTaskScheduler(d *common.Deps) {
	if d == nil || d.DB == nil || d.DB.Pool == nil {
		return
	}
	publishSchedMu.Lock()
	if publishSchedStarted[d] {
		publishSchedMu.Unlock()
		return
	}
	publishSchedStarted[d] = true
	publishSchedMu.Unlock()

	go func() {
		ticker := time.NewTicker(publishSchedulerInterval)
		defer ticker.Stop()
		// 启动后稍等 3 秒扫描一次遗留到点任务
		time.Sleep(3 * time.Second)
		runPublishScanOnce(d)
		for range ticker.C {
			runPublishScanOnce(d)
		}
	}()
}

func runPublishScanOnce(d *common.Deps) {
	defer func() {
		if r := recover(); r != nil {
			slog.Error("短视频定时发布扫描协程异常恢复", "panic", r)
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	_ = scanAndProcessDuePublishTasks(ctx, d)
}

// scanAndProcessDuePublishTasks 扫描所有到点（schedule_at <= NOW()）或已排队的发布任务并执行真实发布/打包流程。
func scanAndProcessDuePublishTasks(ctx context.Context, d *common.Deps) int {
	if d == nil || d.DB == nil || d.DB.Pool == nil {
		return 0
	}
	rows, err := d.DB.Pool.Query(ctx, `
		SELECT id FROM publish_tasks
		WHERE status IN ('scheduled', 'queued')
		  AND (schedule_at IS NULL OR schedule_at <= NOW())
		ORDER BY COALESCE(schedule_at, created_at) ASC
		LIMIT 20
	`)
	if err != nil {
		return 0
	}
	var ids []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil && id != "" {
			ids = append(ids, id)
		}
	}
	rows.Close()

	processed := 0
	for _, id := range ids {
		if processSinglePublishTask(ctx, d, id) {
			processed++
		}
	}
	return processed
}

// processSinglePublishTask 原子认领并执行单条发布任务：若账号含有效抖音 OAuth Token 调官方接口，否则生成标准化可下载发布包 ZIP。
func processSinglePublishTask(ctx context.Context, d *common.Deps, taskID string) bool {
	if d == nil || d.DB == nil || d.DB.Pool == nil || taskID == "" {
		return false
	}
	tag, err := d.DB.Pool.Exec(ctx, `
		UPDATE publish_tasks SET status='publishing', updated_at=NOW()
		WHERE id=$1 AND status IN ('scheduled', 'queued')
	`, taskID)
	if err != nil || tag.RowsAffected() == 0 {
		return false
	}

	var wsID, userID, accID, plat, title, srcID, renID string
	var tagsRaw, metaRaw []byte
	err = d.DB.Pool.QueryRow(ctx, `
		SELECT workspace_id, COALESCE(user_id,''), COALESCE(account_id,''), platform, title, tags,
		       COALESCE(source_asset_id,''), COALESCE(rendered_asset_id,''), meta
		FROM publish_tasks WHERE id=$1
	`, taskID).Scan(&wsID, &userID, &accID, &plat, &title, &tagsRaw, &srcID, &renID, &metaRaw)
	if err != nil {
		return false
	}
	tags := unmarshalJSONOr(tagsRaw, []string{})
	meta := unmarshalJSONOr(metaRaw, map[string]any{})
	vidID := renID
	if vidID == "" {
		vidID = srcID
	}

	// 1. 若平台为抖音且关联账号配置了有效 OAuth AccessToken，则调用抖音开放平台官方接口发布
	var douyinErrMsg string
	if strings.EqualFold(plat, "douyin") && accID != "" && d.Cipher != nil {
		var openID, encTok string
		var expAt *time.Time
		qErr := d.DB.Pool.QueryRow(ctx, `
			SELECT COALESCE(open_id,''), COALESCE(access_token_encrypted,''), token_expires_at
			FROM social_accounts WHERE id=$1 AND workspace_id=$2
		`, accID, wsID).Scan(&openID, &encTok, &expAt)
		if qErr == nil && encTok != "" && (expAt == nil || expAt.After(time.Now())) {
			if accessToken, decErr := d.Cipher.Decrypt(encTok); decErr == nil && strings.TrimSpace(accessToken) != "" {
				itemID, pubErr := publishToDouyinOfficial(ctx, d, wsID, openID, strings.TrimSpace(accessToken), title, tags, vidID)
				if pubErr == nil && itemID != "" {
					meta["published_via"] = "douyin_oauth"
					meta["published_at"] = time.Now().Format(time.RFC3339)
					_, _ = d.DB.Pool.Exec(ctx, `
						UPDATE publish_tasks SET status='published', remote_item_id=$2, error_message='', meta=$3::jsonb, updated_at=NOW()
						WHERE id=$1
					`, taskID, itemID, marshalJSON(meta, "{}"))
					return true
				}
				if pubErr != nil {
					douyinErrMsg = pubErr.Error()
					meta["douyin_api_error"] = douyinErrMsg
				}
			}
		}
	}

	// 2. 无有效 OAuth Token 或非直发渠道：生成含成片 MP4 + 文案话题 + 封面图 + 指引的标准化可下载发布包 ZIP
	pkgAsset, pkgErr := buildStandardPublishPackageZIP(ctx, d, wsID, userID, taskID, plat, title, tags, vidID)
	if pkgErr != nil || pkgAsset == nil {
		errText := douyinErrMsg
		if pkgErr != nil {
			if errText != "" {
				errText += "；"
			}
			errText += "打包发布包失败: " + pkgErr.Error()
		}
		_, _ = d.DB.Pool.Exec(ctx, `
			UPDATE publish_tasks SET status='failed', error_message=$2, meta=$3::jsonb, updated_at=NOW()
			WHERE id=$1
		`, taskID, errText, marshalJSON(meta, "{}"))
		return true
	}

	meta["package_asset_id"] = pkgAsset.ID
	meta["package_download_url"] = "/api/v1/assets/" + pkgAsset.ID + "/download"
	meta["ready_at"] = time.Now().Format(time.RFC3339)
	if douyinErrMsg == "" {
		meta["publish_mode"] = "package_ready"
	} else {
		meta["publish_mode"] = "package_fallback"
	}
	_, _ = d.DB.Pool.Exec(ctx, `
		UPDATE publish_tasks SET status='ready_to_publish', error_message=$2, meta=$3::jsonb, updated_at=NOW()
		WHERE id=$1
	`, taskID, douyinErrMsg, marshalJSON(meta, "{}"))
	return true
}

// publishToDouyinOfficial 调用抖音开放平台官方 OAuth 视频上传与发布接口。
func publishToDouyinOfficial(ctx context.Context, d *common.Deps, workspaceID, openID, accessToken, title string, tags []string, videoAssetID string) (string, error) {
	if videoAssetID == "" {
		return "", errors.New("缺少待发布成片视频资产")
	}
	ast, err := loadAsset(ctx, d, workspaceID, videoAssetID)
	if err != nil || ast.AbsPath == "" {
		return "", fmt.Errorf("加载待发布视频失败: %v", err)
	}
	vidBytes, err := os.ReadFile(ast.AbsPath)
	if err != nil || len(vidBytes) == 0 {
		return "", fmt.Errorf("读取视频文件失败: %v", err)
	}
	client := &http.Client{Timeout: 120 * time.Second}

	// Step 1: 上传视频至抖音开放平台获取 video_id
	var upBuf bytes.Buffer
	mw := multipart.NewWriter(&upBuf)
	fw, err := mw.CreateFormFile("video", filepath.Base(ast.Filename))
	if err != nil {
		return "", err
	}
	_, _ = fw.Write(vidBytes)
	_ = mw.Close()

	upURL := strings.TrimRight(douyinAPIBaseURL, "/") + "/api/douyin/v1/video/upload/?open_id=" + url.QueryEscape(openID)
	upReq, err := http.NewRequestWithContext(ctx, http.MethodPost, upURL, &upBuf)
	if err != nil {
		return "", err
	}
	upReq.Header.Set("Content-Type", mw.FormDataContentType())
	upReq.Header.Set("access-token", accessToken)
	upResp, err := client.Do(upReq)
	if err != nil {
		return "", fmt.Errorf("抖音视频上传请求失败: %w", err)
	}
	upRaw, _ := io.ReadAll(io.LimitReader(upResp.Body, 4<<20))
	_ = upResp.Body.Close()
	if upResp.StatusCode >= 400 {
		return "", fmt.Errorf("抖音上传接口返回 HTTP %d: %s", upResp.StatusCode, strings.TrimSpace(string(upRaw)))
	}
	var upOut map[string]any
	_ = json.Unmarshal(upRaw, &upOut)
	videoID := ""
	if dataMap, ok := upOut["data"].(map[string]any); ok {
		if code := intFromAny(dataMap["error_code"]); code != 0 {
			return "", fmt.Errorf("抖音上传返回错误 %d: %s", code, strFromAny(dataMap["description"]))
		}
		if vMap, ok := dataMap["video"].(map[string]any); ok {
			videoID = strFromAny(vMap["video_id"])
		}
		if videoID == "" {
			videoID = strFromAny(dataMap["video_id"])
		}
	}
	if videoID == "" {
		return "", errors.New("抖音上传成功但未返回 video_id")
	}

	// Step 2: 创建并发布抖音视频
	caption := strings.TrimSpace(title)
	for _, t := range tags {
		clean := strings.TrimPrefix(strings.TrimSpace(t), "#")
		if clean != "" {
			caption += " #" + clean
		}
	}
	createBody, _ := json.Marshal(map[string]any{"video_id": videoID, "text": strings.TrimSpace(caption)})
	createURL := strings.TrimRight(douyinAPIBaseURL, "/") + "/api/douyin/v1/video/create/?open_id=" + url.QueryEscape(openID)
	cReq, err := http.NewRequestWithContext(ctx, http.MethodPost, createURL, bytes.NewReader(createBody))
	if err != nil {
		return "", err
	}
	cReq.Header.Set("Content-Type", "application/json")
	cReq.Header.Set("access-token", accessToken)
	cResp, err := client.Do(cReq)
	if err != nil {
		return "", fmt.Errorf("抖音发布请求失败: %w", err)
	}
	cRaw, _ := io.ReadAll(io.LimitReader(cResp.Body, 4<<20))
	_ = cResp.Body.Close()
	if cResp.StatusCode >= 400 {
		return "", fmt.Errorf("抖音发布接口返回 HTTP %d: %s", cResp.StatusCode, strings.TrimSpace(string(cRaw)))
	}
	var cOut map[string]any
	_ = json.Unmarshal(cRaw, &cOut)
	if dataMap, ok := cOut["data"].(map[string]any); ok {
		if code := intFromAny(dataMap["error_code"]); code != 0 {
			return "", fmt.Errorf("抖音发布返回错误 %d: %s", code, strFromAny(dataMap["description"]))
		}
		if itemID := strFromAny(dataMap["item_id"]); itemID != "" {
			return itemID, nil
		}
	}
	return videoID, nil
}

// buildStandardPublishPackageZIP 打包标准化可下载发布包 ZIP（含成片 MP4 + 标题/话题文案 + 封面图 + 发布指引）。
func buildStandardPublishPackageZIP(ctx context.Context, d *common.Deps, workspaceID, userID, taskID, platform, title string, tags []string, videoAssetID string) (*assetRecord, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	platLabel := "抖音创作者服务平台"
	if strings.EqualFold(platform, "wechat_channels") {
		platLabel = "微信视频号助手"
	}
	tagTokens := make([]string, 0, len(tags))
	for _, t := range tags {
		clean := strings.TrimPrefix(strings.TrimSpace(t), "#")
		if clean != "" {
			tagTokens = append(tagTokens, "#"+clean)
		}
	}
	tagLine := strings.Join(tagTokens, " ")

	metaJSON, _ := json.MarshalIndent(map[string]any{
		"task_id": taskID, "platform": platform, "title": title, "tags": tags,
		"caption": strings.TrimSpace(title + " " + tagLine), "created_at": time.Now().Format(time.RFC3339),
	}, "", "  ")
	if w, err := zw.Create("publish_metadata.json"); err == nil {
		_, _ = w.Write(metaJSON)
	}
	if w, err := zw.Create("发布文案与指引.txt"); err == nil {
		_, _ = io.WriteString(w, fmt.Sprintf(
			"目标平台：%s (%s)\n发布标题与正文：\n%s\n\n话题标签：\n%s\n\n标准发布指引：\n1. 解压本发布包，获取成片视频文件与 cover 封面图；\n2. 登录 %s 上传成片视频，选择包内封面图；\n3. 复制粘贴上方标题与话题标签，确认发布时间并提交发布。\n",
			platLabel, platform, title, tagLine, platLabel,
		))
	}

	if videoAssetID != "" {
		if ast, err := loadAsset(ctx, d, workspaceID, videoAssetID); err == nil && ast.AbsPath != "" {
			if f, oErr := os.Open(ast.AbsPath); oErr == nil {
				if w, cErr := zw.Create("video_" + filepath.Base(ast.Filename)); cErr == nil {
					_, _ = io.Copy(w, f)
				}
				_ = f.Close()
			}
			// 抽取真实视频封面图打包入 cover.jpg
			if d.Media != nil {
				if tmpDir, mErr := os.MkdirTemp("", "opc-cover-*"); mErr == nil {
					coverPath := filepath.Join(tmpDir, "cover.jpg")
					if _, tErr := d.Media.Thumbnail(ctx, ast.AbsPath, coverPath, 0.5, 1080); tErr == nil {
						if cb, rErr := os.ReadFile(coverPath); rErr == nil && len(cb) > 0 {
							if cw, wErr := zw.Create("cover.jpg"); wErr == nil {
								_, _ = cw.Write(cb)
							}
						}
					}
					_ = os.RemoveAll(tmpDir)
				}
			}
		}
	}
	_ = zw.Close()
	return registerAssetFromBytes(ctx, d, workspaceID, userID, "archive", "clip_output",
		fmt.Sprintf("publish_pkg_%s_%s.zip", defaultClipStr(platform, "ops"), taskID),
		"application/zip", "", buf.Bytes(), map[string]any{
			"publish_task_id": taskID, "platform": platform, "package_kind": "standard_publish_zip",
		})
}
