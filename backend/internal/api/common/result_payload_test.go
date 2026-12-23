package common

import (
	"testing"
)

func TestSanitizeResultPayload_NestedAssetsAndModules(t *testing.T) {
	in := map[string]any{
		"abs_path": "/mnt/data/opc/storage/root_leak.png",
		"assets": []any{
			map[string]any{
				"id":           "ast_img_1",
				"url":          "https://opc.liukun.com/media/s/expired_1/img_01.png",
				"thumbnail_url": "https://opc.liukun.com/media/s/expired_1/thumb_01.png",
				"abs_path":     "/mnt/data/opc/storage/img_01.png",
			},
			map[string]any{
				"id":       "ast_img_2",
				"url":      "https://opc.liukun.com/media/s/expired_2/img_02.png",
				"AbsPath":  "/mnt/data/opc/storage/img_02.png",
			},
			map[string]any{
				"asset_id": "ast_img_3",
				"url":      "https://opc.liukun.com/media/s/expired_3/img_03.png",
			},
		},
		"back_view_preview": map[string]any{
			"id":  "ast_back_1",
			"url": "https://opc.liukun.com/media/s/expired_back/back.png",
		},
		"video": map[string]any{
			"id":  "ast_vid_1",
			"url": "https://opc.liukun.com/media/s/expired_vid/orbit.mp4",
		},
		"download_url":         "https://opc.liukun.com/media/s/expired_dl/hd.mp4",
		"output_url":           "https://opc.liukun.com/media/s/expired_out/orbit.mp4",
		"keyframe_2k_asset_id": "ast_kf_2k",
		"keyframe_2k_url":      "https://opc.liukun.com/media/s/expired_kf/kf.png",
	}

	got := SanitizeResultPayload(in, "ast_top_main")

	if _, ok := got["abs_path"]; ok {
		t.Fatalf("顶层 abs_path 未剥离")
	}
	assets := got["assets"].([]any)
	expAssetURLs := []string{
		"/api/v1/assets/ast_img_1/download?inline=1",
		"/api/v1/assets/ast_img_2/download?inline=1",
		"/api/v1/assets/ast_img_3/download?inline=1",
	}
	for i, exp := range expAssetURLs {
		item := assets[i].(map[string]any)
		if item["url"] != exp {
			t.Fatalf("assets[%d].url 期望 %q，实际 %v", i, exp, item["url"])
		}
		if _, ok := item["abs_path"]; ok {
			t.Fatalf("assets[%d] 仍残留 abs_path", i)
		}
		if _, ok := item["AbsPath"]; ok {
			t.Fatalf("assets[%d] 仍残留 AbsPath", i)
		}
	}
	if assets[0].(map[string]any)["thumbnail_url"] != "/api/v1/assets/ast_img_1/download?thumb=1&inline=1" {
		t.Fatalf("thumbnail_url 重写错误: %v", assets[0].(map[string]any)["thumbnail_url"])
	}
	if got["back_view_preview"].(map[string]any)["url"] != "/api/v1/assets/ast_back_1/download?inline=1" {
		t.Fatalf("back_view_preview.url 重写错误")
	}
	if got["video"].(map[string]any)["url"] != "/api/v1/assets/ast_vid_1/download?inline=1" {
		t.Fatalf("video.url 重写错误")
	}
	if got["download_url"] != "/api/v1/assets/ast_top_main/download?inline=1" {
		t.Fatalf("download_url 重写错误: %v", got["download_url"])
	}
	if got["output_url"] != "/api/v1/assets/ast_top_main/download?inline=1" {
		t.Fatalf("output_url 重写错误: %v", got["output_url"])
	}
	if got["keyframe_2k_url"] != "/api/v1/assets/ast_kf_2k/download?inline=1" {
		t.Fatalf("keyframe_2k_url 重写错误: %v", got["keyframe_2k_url"])
	}
}

func TestSanitizeResultPayload_MusicDigitalHumanAndNoFalseRewrite(t *testing.T) {
	musicIn := map[string]any{
		"audio_url": "https://opc.liukun.com/media/s/expired_mus/song.mp3",
	}
	gotMusic := SanitizeResultPayload(musicIn, "ast_music_9")
	if gotMusic["audio_url"] != "/api/v1/assets/ast_music_9/download?inline=1" {
		t.Fatalf("音乐主任务 audio_url 期望重写为 ast_music_9，实际: %v", gotMusic["audio_url"])
	}

	dhIn := map[string]any{
		"video_url":      "https://opc.liukun.com/media/s/expired_dh/vid.mp4",
		"audio_url":      "https://opc.liukun.com/media/s/expired_dh_aud/tts.wav",
		"audio_asset_id": "ast_tts_88",
	}
	gotDH := SanitizeResultPayload(dhIn, "ast_dh_77")
	if gotDH["video_url"] != "/api/v1/assets/ast_dh_77/download?inline=1" {
		t.Fatalf("数字人 video_url 重写错误: %v", gotDH["video_url"])
	}
	if gotDH["audio_url"] != "/api/v1/assets/ast_tts_88/download?inline=1" {
		t.Fatalf("数字人 audio_url 应使用 audio_asset_id，实际: %v", gotDH["audio_url"])
	}

	// 非资产 ID (tsk_...) 与外部真实链接不得被误重写
	safeIn := map[string]any{
		"id":         "tsk_orbit_1",
		"output_url": "https://cdn.example.com/public/demo.mp4",
		"nested": map[string]any{
			"id":  "tsk_sub_2",
			"url": "https://opc.liukun.com/media/s/keep_when_task_id/x.png",
		},
	}
	gotSafe := SanitizeResultPayload(safeIn, "")
	if gotSafe["output_url"] != "https://cdn.example.com/public/demo.mp4" {
		t.Fatalf("外部真实 URL 不应被重写: %v", gotSafe["output_url"])
	}
	if gotSafe["nested"].(map[string]any)["url"] != "https://opc.liukun.com/media/s/keep_when_task_id/x.png" {
		t.Fatalf("非资产主键 tsk_ 不应被误重写为资产链接")
	}
}
