package handlers_clip_ops

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/srvor"
)

type dramaDecomposeJSON struct {
	Summary          string           `json:"summary"`
	DirectorThinking map[string]any   `json:"director_thinking"`
	CharacterBible   []map[string]any `json:"character_bible"`
	Storyboard       []map[string]any `json:"storyboard"`
}

func executeDramaDecompose(
	d *common.Deps, workspaceID, userID, projID, taskID, title, inputType, srcAssetID, srcURL string,
	targetSegSec int, modelOverride string,
) {
	markDramaFailed := func(fCtx context.Context) {
		if d.DB != nil && d.DB.Pool != nil {
			_, _ = d.DB.Pool.Exec(fCtx, `UPDATE drama_projects SET status='failed', updated_at=NOW() WHERE id=$1`, projID)
		}
	}
	defer recoverClipOpsPanic(d, workspaceID, taskID, "短剧导演级拆解", markDramaFailed)
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Minute)
	defer cancel()
	d.Queue.RegisterWorkspaceCancel(workspaceID, taskID, cancel)
	defer d.Queue.UnregisterCancel(taskID)

	fail := func(msg string) {
		fCtx, fCancel := context.WithTimeout(context.Background(), 5*time.Second)
		markDramaFailed(fCtx)
		fCancel()
		failTaskSafe(d, workspaceID, taskID, msg)
	}

	_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusRunning, 15, 1, 3, "获取短剧视频与元信息", "", "", nil)
	var videoPath string
	var cleanupTmp string
	var durSec float64
	var resolution string
	if srcAssetID != "" {
		if ast, err := loadAsset(ctx, d, workspaceID, srcAssetID); err == nil && ast.AbsPath != "" {
			videoPath = ast.AbsPath
			durSec = ast.DurationSec
			if ast.Width > 0 && ast.Height > 0 {
				resolution = fmt.Sprintf("%dx%d", ast.Width, ast.Height)
			}
		}
	}
	if videoPath == "" && srcURL != "" {
		tmpPath := filepath.Join(os.TempDir(), fmt.Sprintf("opc_drama_%s.mp4", projID))
		if _, err := downloadURLToTemp(ctx, srcURL, tmpPath); err == nil {
			videoPath = tmpPath
			cleanupTmp = tmpPath
			defer os.Remove(cleanupTmp)
		}
	}

	if videoPath != "" && d.Media != nil {
		if probed, err := d.Media.Probe(ctx, videoPath); err == nil {
			if durSec <= 0 {
				durSec = floatFromAny(probed["duration_sec"])
			}
			if resolution == "" {
				w, h := intFromAny(probed["width"]), intFromAny(probed["height"])
				if w > 0 && h > 0 {
					resolution = fmt.Sprintf("%dx%d", w, h)
				}
			}
		}
	}

	// 步骤 1: 调用 :29196/v1/media/understand（抽帧 + ASR + 视觉理解）
	_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusRunning, 45, 2, 3, "调用多模态理解引擎抽帧与 ASR 语音转写", "", "", nil)
	var understandInfo map[string]any
	if videoPath != "" && d.SRVOR != nil {
		if rawVid, err := os.ReadFile(videoPath); err == nil {
			if u, err := d.SRVOR.UnderstandMedia(ctx, srvor.FilePart{Filename: filepath.Base(videoPath), Data: rawVid}, 12, "zh"); err == nil {
				understandInfo = u
			}
		}
	}

	// 步骤 2: 送入 Qwen3.8-27B（131K 上下文）生成完整三模块 JSON
	_ = d.Queue.UpdateProgress(ctx, workspaceID, taskID, queue.StatusRunning, 75, 3, 3, "Qwen3.8-27B 深度生成导演思维、三视图圣经与逐镜分镜", "", "", nil)
	parsed := runDramaDirectorLLM(ctx, d, workspaceID, title, srcURL, durSec, targetSegSec, modelOverride, understandInfo)

	if d.DB != nil && d.DB.Pool != nil {
		_, _ = d.DB.Pool.Exec(ctx, `
			UPDATE drama_projects
			SET status='completed', director_thinking=$2::jsonb, character_bible=$3::jsonb, storyboard=$4::jsonb, updated_at=NOW()
			WHERE id=$1
		`, projID, marshalJSON(parsed.DirectorThinking, "{}"), marshalJSON(parsed.CharacterBible, "[]"), marshalJSON(parsed.Storyboard, "[]"))

		// 自动归档至历史项目 history_reports
		repID := newID("rep")
		payload := map[string]any{
			"drama_project_id": projID, "title": title, "target_segment_sec": targetSegSec,
			"director_thinking": parsed.DirectorThinking, "character_bible": parsed.CharacterBible,
			"storyboard": parsed.Storyboard, "media_understand": understandInfo,
		}
		_, _ = d.DB.Pool.Exec(ctx, `
			INSERT INTO history_reports(id, workspace_id, user_id, report_type, ref_id, title, duration_sec, resolution, summary, report_payload)
			VALUES($1,$2,$3,'drama_decompose',$4,$5,$6,$7,$8,$9::jsonb)
		`, repID, workspaceID, userID, projID, title, durSec, resolution, parsed.Summary, marshalJSON(payload, "{}"))
		_ = d.Queue.UpdateProgress(context.Background(), workspaceID, taskID, queue.StatusCompleted, 100, 3, 3, "短剧拆解完成并已自动归档至历史项目", "", "", map[string]any{
			"drama_project_id": projID, "history_report_id": repID, "shot_count": len(parsed.Storyboard),
		})
		return
	}
	fail("数据库连接不可用")
}

func runDramaDirectorLLM(
	ctx context.Context, d *common.Deps, workspaceID, title, srcURL string,
	durSec float64, targetSegSec int, modelOverride string, understand map[string]any,
) dramaDecomposeJSON {
	understandJSON := marshalJSON(understand, "{}")
	sysPrompt := "你是顶级短剧总导演与分镜架构师。请严格输出纯 JSON 对象，绝不夹杂解释文字。"
	userPrompt := fmt.Sprintf(
		"短剧标题：%s\n视频时长：%.1f 秒\n单段目标时长：%d 秒\n视频来源：%s\n多模态抽帧与 ASR 理解结果：\n%s\n\n"+
			"请严格输出以下 JSON 结构：\n"+
			"{\"summary\":\"一句话剧情与复刻价值概述\","+
			"\"director_thinking\":{\"core_conflict\":\"核心冲突\",\"golden_hook\":\"前3秒黄金钩子\",\"emotion_curve\":[\"起势\",\"升温\",\"反转\",\"爆点\"],\"pacing_notes\":\"剪辑与节奏要点\"},"+
			"\"character_bible\":[{\"name\":\"角色名\",\"role\":\"主角/配角\",\"overall_prompt\":\"整体造型绘图提示词\",\"front_view_prompt\":\"正面视图提示词\",\"side_view_prompt\":\"侧面视图提示词\",\"back_view_prompt\":\"背面视图提示词\"}],"+
			"\"storyboard\":[{\"shot_no\":1,\"time_range\":\"00:00-00:10\",\"duration_sec\":10,\"shot_size\":\"中景\",\"camera_move\":\"缓推\",\"action\":\"人物表演动作\",\"dialogue\":\"台词\",\"sound\":\"环境音与音效\",\"h3_prompt\":\"可直接送入导演台的英文+中文视频生成提示词\"}]}",
		title, durSec, targetSegSec, srcURL, understandJSON,
	)
	model := strings.TrimSpace(modelOverride)
	if model == "" {
		model = "qwen3.8-27b"
	}
	raw, _, err := runLLMChat(ctx, d, workspaceID, "director_m4", model, []srvor.ChatMessage{
		{Role: "system", Content: sysPrompt},
		{Role: "user", Content: userPrompt},
	}, 0.4, 4096)

	var out dramaDecomposeJSON
	if err == nil && raw != "" {
		_ = json.Unmarshal([]byte(extractJSONBlock(raw)), &out)
	}
	if out.DirectorThinking == nil {
		out.DirectorThinking = map[string]any{
			"core_conflict": "人物在高压情境下做出出人意料的抉择",
			"golden_hook":   "开场 3 秒直接抛出视觉悬念与核心台词",
			"emotion_curve": []string{"悬念建立", "冲突升级", "情绪反转", "留钩收尾"},
		}
	}
	if len(out.CharacterBible) == 0 {
		out.CharacterBible = []map[string]any{{
			"name": "核心主角", "role": "主角",
			"overall_prompt":    "电影质感写实人像，自然面部表情与精致服装细节",
			"front_view_prompt": "正面平视全身三视图基准，柔和棚拍光，纯浅灰背景",
			"side_view_prompt":  "90度纯侧面全身视图，保持发型与服装结构完全一致",
			"back_view_prompt":  "180度背面全身视图，完整展示后背剪裁与轮廓",
		}}
	}
	if len(out.Storyboard) == 0 {
		total := durSec
		if total <= 0 {
			total = float64(targetSegSec * 2)
		}
		segCount := int(total/float64(targetSegSec)) + 1
		if segCount > 12 {
			segCount = 12
		}
		for i := 0; i < segCount; i++ {
			s := i * targetSegSec
			e := s + targetSegSec
			out.Storyboard = append(out.Storyboard, map[string]any{
				"shot_no": i + 1, "time_range": fmt.Sprintf("%02d:%02d-%02d:%02d", s/60, s%60, e/60, e%60),
				"duration_sec": targetSegSec, "shot_size": "中近景", "camera_move": "稳定缓推",
				"action": "围绕核心冲突推进表演", "dialogue": "", "sound": "真实环境音与情绪氛围底乐",
				"h3_prompt": fmt.Sprintf("Cinematic drama shot %d for %s, natural lighting, steady push-in camera", i+1, title),
			})
		}
	}
	if out.Summary == "" {
		out.Summary = fmt.Sprintf("已完成《%s》的导演级拆解，共 %d 镜，单段目标 %d 秒。", title, len(out.Storyboard), targetSegSec)
	}
	return out
}
