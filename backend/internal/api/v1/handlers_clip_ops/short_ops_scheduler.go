package handlers_clip_ops

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
)

const (
	maxDouyinSingleUploadBytes int64   = 300 * 1024 * 1024
	maxDouyinDurationSec       float64 = 15 * 60
	maxDouyinDailyPublishes            = 75
	douyinUploadVideoPath              = "/api/douyin/v1/video/upload_video/"
	douyinCreateVideoPath              = "/api/douyin/v1/video/create_video/"
)

var (
	publishSchedulerInterval = 30 * time.Second
	douyinAPIBaseURL         = "https://open.douyin.com"
	publishSchedMu           sync.Mutex
	publishSchedStarted      = map[*common.Deps]bool{}
)

func sha256FileHex(absPath string) (string, int64, error) {
	f, err := os.Open(absPath)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

func validateLocalDouyinVideo(ctx context.Context, d *common.Deps, ast *assetRecord, expectedSHA, dbSHA string) (string, int64, error) {
	if ast == nil || ast.AbsPath == "" {
		return "", 0, errors.New("缺少待发布成片视频资产路径")
	}
	st, err := os.Stat(ast.AbsPath)
	if err != nil || !st.Mode().IsRegular() {
		return "", 0, errors.New("待发布视频文件不存在或不是普通文件")
	}
	if st.Size() <= 0 {
		return "", 0, errors.New("待发布视频文件为空")
	}
	if st.Size() > maxDouyinSingleUploadBytes {
		return "", 0, fmt.Errorf("视频体积 %.1fMB 超过 300MB 单次上传限制，暂不允许直传", float64(st.Size())/(1024*1024))
	}
	dur := ast.DurationSec
	if dur <= 0 && d != nil && d.Media != nil {
		if probed, pErr := d.Media.Probe(ctx, ast.AbsPath); pErr == nil {
			dur = floatFromAny(probed["duration_sec"])
		}
	}
	if dur > maxDouyinDurationSec {
		return "", 0, fmt.Errorf("视频时长 %.1fs 超过抖音 15 分钟（900s）限制", dur)
	}
	actualSHA, fileSize, err := sha256FileHex(ast.AbsPath)
	if err != nil {
		return "", 0, fmt.Errorf("计算视频 SHA-256 失败: %w", err)
	}
	if expectedSHA != "" && !strings.EqualFold(strings.TrimSpace(expectedSHA), actualSHA) {
		return "", 0, errors.New("发布前源文件 SHA-256 完整性校验失败，视频内容已发生变更")
	}
	if strings.TrimSpace(dbSHA) != "" && !strings.EqualFold(strings.TrimSpace(dbSHA), actualSHA) {
		return "", 0, errors.New("源文件 SHA-256 与资产库校验和不一致，已中止发布")
	}
	return actualSHA, fileSize, nil
}

func validateAndHashDouyinVideo(ctx context.Context, d *common.Deps, workspaceID, videoAssetID, expectedSHA string) (*assetRecord, string, int64, error) {
	if strings.TrimSpace(videoAssetID) == "" {
		return nil, "", 0, errors.New("缺少待发布成片视频资产")
	}
	ast, err := loadAsset(ctx, d, workspaceID, videoAssetID)
	if err != nil || ast.AbsPath == "" {
		return nil, "", 0, fmt.Errorf("加载待发布视频失败: %v", err)
	}
	var dbSHA string
	if d != nil && d.DB != nil && d.DB.Pool != nil {
		_ = d.DB.Pool.QueryRow(ctx, `SELECT COALESCE(checksum_sha256,'') FROM media_assets WHERE id=$1 AND workspace_id=$2`, videoAssetID, workspaceID).Scan(&dbSHA)
	}
	actualSHA, fileSize, err := validateLocalDouyinVideo(ctx, d, ast, expectedSHA, dbSHA)
	if err != nil {
		return nil, "", 0, err
	}
	return ast, actualSHA, fileSize, nil
}

func checkDouyinDailyPublishLimit(ctx context.Context, d *common.Deps, workspaceID, accountID, excludeTaskID string) error {
	if d == nil || d.DB == nil || d.DB.Pool == nil || accountID == "" {
		return nil
	}
	var cnt int
	err := d.DB.Pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM publish_tasks
		WHERE workspace_id=$1 AND account_id=$2 AND platform='douyin'
		  AND id <> $3
		  AND (created_at AT TIME ZONE 'UTC')::date = (NOW() AT TIME ZONE 'UTC')::date
	`, workspaceID, accountID, excludeTaskID).Scan(&cnt)
	if err == nil && cnt >= maxDouyinDailyPublishes {
		return fmt.Errorf("该抖音账号今日已达到 %d 条每日发布上限", maxDouyinDailyPublishes)
	}
	return nil
}

func checkAndRecordPublishLedger(ctx context.Context, d *common.Deps, workspaceID, platform, accountID, contentSHA, taskID string) error {
	if d == nil || d.DB == nil || d.DB.Pool == nil || !strings.EqualFold(platform, "douyin") || strings.TrimSpace(contentSHA) == "" || strings.TrimSpace(accountID) == "" {
		return nil
	}
	var prevAccountID string
	err := d.DB.Pool.QueryRow(ctx, `
		SELECT account_id FROM social_publish_ledger
		WHERE workspace_id=$1 AND platform='douyin' AND content_sha256=$2 AND account_id <> $3
		ORDER BY created_at DESC LIMIT 1
	`, workspaceID, contentSHA, accountID).Scan(&prevAccountID)
	if err == nil && prevAccountID != "" {
		return fmt.Errorf("防搬运校验拦截：同视频内容（SHA-256: %s）已在工作空间内由另一抖音账号（%s）发布，请先生成差异化版本", contentSHA[:12], prevAccountID)
	}
	_, iErr := d.DB.Pool.Exec(ctx, `
		INSERT INTO social_publish_ledger(id, workspace_id, platform, account_id, content_sha256, publish_task_id)
		VALUES($1,$2,'douyin',$3,$4,$5)
		ON CONFLICT (workspace_id, platform, account_id, content_sha256) WHERE content_sha256 <> ''
		DO UPDATE SET publish_task_id = EXCLUDED.publish_task_id
	`, newID("spl"), workspaceID, accountID, contentSHA, taskID)
	if iErr != nil {
		return fmt.Errorf("写入防搬运发布账本失败: %w", iErr)
	}
	return nil
}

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

	// 1. 抖音官方渠道发布：强校验 OAuth 权限与临期自动续期 + 视频<=300MB/<=15分钟/SHA-256 + 防搬运账本 + 每日75条上限
	if strings.EqualFold(plat, "douyin") && accID != "" && d.Cipher != nil {
		failDouyin := func(err error) bool {
			errMsg := err.Error()
			meta["douyin_api_error"] = errMsg
			_, _ = d.DB.Pool.Exec(ctx, `
				UPDATE publish_tasks SET status='failed', error_message=$2, meta=$3::jsonb, updated_at=NOW()
				WHERE id=$1
			`, taskID, errMsg, marshalJSON(meta, "{}"))
			return true
		}

		openID, accessToken, tokErr := ensureDouyinAccountFreshToken(ctx, d, wsID, accID)
		if tokErr != nil {
			return failDouyin(tokErr)
		}
		ast, actualSHA, fileSize, vidErr := validateAndHashDouyinVideo(ctx, d, wsID, vidID, strFromAny(meta["source_content_sha256"]))
		if vidErr != nil {
			return failDouyin(vidErr)
		}
		if limErr := checkDouyinDailyPublishLimit(ctx, d, wsID, accID, taskID); limErr != nil {
			return failDouyin(limErr)
		}
		if ledErr := checkAndRecordPublishLedger(ctx, d, wsID, "douyin", accID, actualSHA, taskID); ledErr != nil {
			return failDouyin(ledErr)
		}
		itemID, pubErr := publishDouyinVideoWithValidated(ctx, openID, accessToken, title, tags, ast, fileSize)
		if pubErr != nil {
			if strings.Contains(pubErr.Error(), "code=10008") || strings.Contains(pubErr.Error(), "code=10010") || strings.Contains(pubErr.Error(), "http=401") {
				markDouyinAccountReauthRequired(ctx, d, wsID, accID, pubErr.Error())
			}
			return failDouyin(pubErr)
		}
		meta["published_via"] = "douyin_oauth"
		meta["published_at"] = time.Now().Format(time.RFC3339)
		meta["source_content_sha256"] = actualSHA
		delete(meta, "douyin_api_error")
		_, _ = d.DB.Pool.Exec(ctx, `
			UPDATE publish_tasks SET status='published', remote_item_id=$2, error_message='', meta=$3::jsonb, updated_at=NOW()
			WHERE id=$1
		`, taskID, itemID, marshalJSON(meta, "{}"))
		return true
	}

	// 2. 视频号或未绑定账号任务：生成含成片 MP4 + 文案话题 + 封面图 + 指引的标准化可下载发布包 ZIP
	pkgAsset, pkgErr := buildStandardPublishPackageZIP(ctx, d, wsID, userID, taskID, plat, title, tags, vidID)
	if pkgErr != nil || pkgAsset == nil {
		errText := "打包发布包失败"
		if pkgErr != nil {
			errText += ": " + pkgErr.Error()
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
	meta["publish_mode"] = "package_ready"
	_, _ = d.DB.Pool.Exec(ctx, `
		UPDATE publish_tasks SET status='ready_to_publish', error_message='', meta=$2::jsonb, updated_at=NOW()
		WHERE id=$1
	`, taskID, marshalJSON(meta, "{}"))
	return true
}

func safeDouyinVideoMime(raw string) string {
	mt := strings.ToLower(strings.TrimSpace(strings.Split(raw, ";")[0]))
	if strings.HasPrefix(mt, "video/") {
		return mt
	}
	return "video/mp4"
}

func parseDouyinVideoAPIResponse(raw []byte, httpStatus int, opName string) (map[string]any, error) {
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("抖音%s返回了无效 JSON (HTTP %d)", opName, httpStatus)
	}
	dataMap := out
	if nested, ok := out["data"].(map[string]any); ok {
		dataMap = nested
	}
	errCode := intFromAny(dataMap["error_code"])
	if errCode == 0 {
		errCode = intFromAny(out["error_code"])
	}
	if errCode != 0 {
		desc := strFromAny(dataMap["description"])
		if desc == "" {
			desc = strFromAny(dataMap["error_description"])
		}
		return nil, fmt.Errorf("抖音%s返回错误 code=%d: %s", opName, errCode, desc)
	}
	if httpStatus >= 400 {
		return nil, fmt.Errorf("抖音%s接口返回 http=%d: %s", opName, httpStatus, strings.TrimSpace(string(raw)))
	}
	return dataMap, nil
}

func uploadDouyinVideoStream(ctx context.Context, openID, accessToken string, ast *assetRecord, fileSize int64) (string, error) {
	var hdrBuf bytes.Buffer
	mw := multipart.NewWriter(&hdrBuf)
	safeName := strings.NewReplacer(`"`, "_", "\r", "_", "\n", "_").Replace(filepath.Base(ast.Filename))
	if safeName == "" || safeName == "." {
		safeName = "video.mp4"
	}
	hdr := make(textproto.MIMEHeader)
	hdr.Set("Content-Disposition", fmt.Sprintf(`form-data; name="video"; filename="%s"`, safeName))
	hdr.Set("Content-Type", safeDouyinVideoMime(ast.MimeType))
	if _, err := mw.CreatePart(hdr); err != nil {
		return "", err
	}
	headerBytes := hdrBuf.Bytes()
	footerBytes := []byte("\r\n--" + mw.Boundary() + "--\r\n")

	pr, pw := io.Pipe()
	pipeDone := make(chan struct{})
	go func() {
		defer close(pipeDone)
		defer pw.Close()
		f, err := os.Open(ast.AbsPath)
		if err != nil {
			_ = pw.CloseWithError(err)
			return
		}
		defer f.Close()
		if _, err := pw.Write(headerBytes); err != nil {
			_ = pw.CloseWithError(err)
			return
		}
		if _, err := io.Copy(pw, f); err != nil {
			_ = pw.CloseWithError(err)
			return
		}
		if _, err := pw.Write(footerBytes); err != nil {
			_ = pw.CloseWithError(err)
			return
		}
	}()

	upURL := strings.TrimRight(douyinAPIBaseURL, "/") + douyinUploadVideoPath + "?open_id=" + url.QueryEscape(openID)
	upReq, err := http.NewRequestWithContext(ctx, http.MethodPost, upURL, pr)
	if err != nil {
		_ = pr.Close()
		<-pipeDone
		return "", err
	}
	upReq.ContentLength = int64(len(headerBytes)) + fileSize + int64(len(footerBytes))
	upReq.Header.Set("Content-Type", "multipart/form-data; boundary="+mw.Boundary())
	upReq.Header.Set("access-token", accessToken)

	client := &http.Client{Timeout: 15 * time.Minute}
	upResp, err := client.Do(upReq)
	_ = pr.Close()
	<-pipeDone
	if err != nil {
		return "", fmt.Errorf("抖音视频流式上传请求失败: %w", err)
	}
	upRaw, _ := io.ReadAll(io.LimitReader(upResp.Body, 4<<20))
	_ = upResp.Body.Close()

	dataMap, err := parseDouyinVideoAPIResponse(upRaw, upResp.StatusCode, "上传")
	if err != nil {
		return "", err
	}
	videoID := ""
	if vMap, ok := dataMap["video"].(map[string]any); ok {
		videoID = strFromAny(vMap["video_id"])
	}
	if videoID == "" {
		videoID = strFromAny(dataMap["video_id"])
	}
	if videoID == "" {
		return "", errors.New("抖音上传成功但未返回 video_id")
	}
	return videoID, nil
}

func publishDouyinVideoWithValidated(ctx context.Context, openID, accessToken, title string, tags []string, ast *assetRecord, fileSize int64) (string, error) {
	videoID, err := uploadDouyinVideoStream(ctx, openID, accessToken, ast, fileSize)
	if err != nil {
		return "", err
	}
	caption := strings.TrimSpace(title)
	for _, t := range tags {
		clean := strings.TrimPrefix(strings.TrimSpace(t), "#")
		if clean != "" {
			caption += " #" + clean
		}
	}
	caption = strings.TrimSpace(caption)
	if len([]rune(caption)) > 1000 {
		caption = string([]rune(caption)[:1000])
	}
	createBody, _ := json.Marshal(map[string]any{"video_id": videoID, "text": caption})
	createURL := strings.TrimRight(douyinAPIBaseURL, "/") + douyinCreateVideoPath + "?open_id=" + url.QueryEscape(openID)
	cReq, err := http.NewRequestWithContext(ctx, http.MethodPost, createURL, bytes.NewReader(createBody))
	if err != nil {
		return "", err
	}
	cReq.Header.Set("Content-Type", "application/json")
	cReq.Header.Set("access-token", accessToken)
	cResp, err := (&http.Client{Timeout: 60 * time.Second}).Do(cReq)
	if err != nil {
		return "", fmt.Errorf("抖音发布请求失败: %w", err)
	}
	cRaw, _ := io.ReadAll(io.LimitReader(cResp.Body, 4<<20))
	_ = cResp.Body.Close()
	dataMap, err := parseDouyinVideoAPIResponse(cRaw, cResp.StatusCode, "发布")
	if err != nil {
		return "", err
	}
	if itemID := strFromAny(dataMap["item_id"]); itemID != "" {
		return itemID, nil
	}
	return videoID, nil
}

// publishToDouyinOfficial 调用抖音开放平台官方 OAuth 视频流式上传与发布接口。
func publishToDouyinOfficial(ctx context.Context, d *common.Deps, workspaceID, openID, accessToken, title string, tags []string, videoAssetID string) (string, error) {
	ast, _, fileSize, err := validateAndHashDouyinVideo(ctx, d, workspaceID, videoAssetID, "")
	if err != nil {
		return "", err
	}
	return publishDouyinVideoWithValidated(ctx, openID, accessToken, title, tags, ast, fileSize)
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
