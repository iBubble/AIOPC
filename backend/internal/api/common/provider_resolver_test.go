package common

import (
	"context"
	"testing"

	"github.com/ai-opc/opc-server/internal/config"
	"github.com/ai-opc/opc-server/internal/security"
)

func TestProviderResolverLocalFallbackAndBuildHelper(t *testing.T) {
	cfg := &config.Config{
		SRVOR: config.SRVORConfig{
			GatewayURL:    "http://127.0.0.1:29104",
			LLMURL:        "http://127.0.0.1:29101",
			T2IURL:        "http://127.0.0.1:29102",
			I2IURL:        "http://127.0.0.1:29103",
			VideoURL:      "http://127.0.0.1:29105",
			VoiceCloneURL: "http://127.0.0.1:29107",
		},
	}
	cipher, err := security.NewCipher([]byte("0123456789abcdef0123456789abcdef"))
	if err != nil {
		t.Fatalf("创建加密器失败: %v", err)
	}
	d := &Deps{Config: cfg, Cipher: cipher}
	ctx := context.Background()

	if !AllowUserProviderOverride(ctx, d) {
		t.Fatalf("无数据库时 AllowUserProviderOverride 应默认返回 true")
	}

	res, err := ResolveProvider(ctx, d, "ws_1", "director_m4")
	if err != nil || res.IsExternal || res.Source != "local" || res.External.BaseURL != cfg.SRVOR.LLMURL {
		t.Fatalf("无数据库 ResolveProvider 本地回退异常: res=%+v err=%v", res, err)
	}
	if ch, ok := ResolveAvatarChannel(ctx, d, "ws_1", "main"); ok || ch != nil {
		t.Fatalf("无数据库 ResolveAvatarChannel 应返回 false")
	}

	// 验证火山 TTS 缺少 key 时忽略、有 key 且无 base_url 时自动补默认地址
	encKey, _ := cipher.Encrypt("volc-secret-1234")
	if _, ok, bErr := buildResolvedProvider(d, "system", "p1", "volc_tts_v3", "火山", "", "", "async_task", "", "", []byte(`{"app_id":"100"}`)); ok || bErr != nil {
		t.Fatalf("无 API Key 的火山渠道不应被视为可用: ok=%v err=%v", ok, bErr)
	}
	volcRes, ok, bErr := buildResolvedProvider(d, "system", "p1", "volc_tts_v3", "火山", "", "", "async_task", encKey, "volc****1234", []byte(`{"app_id":"100"}`))
	if bErr != nil || !ok || volcRes.External.BaseURL != defaultVolcTTSV3URL || volcRes.External.APIKey != "volc-secret-1234" {
		t.Fatalf("火山渠道构建异常: ok=%v err=%v res=%+v", ok, bErr, volcRes)
	}

	// 验证 OpenClaw extra_config.openclaw_url 允许 base_url 为空
	ocRes, ok, bErr := buildResolvedProvider(d, "user", "", "super_agent", "OpenClaw", "", "custom", "chat_completions", encKey, "volc****1234", []byte(`{"openclaw_url":"https://claw.example.com"}`))
	if bErr != nil || !ok || ocRes.ExtraConfig["openclaw_url"] != "https://claw.example.com" {
		t.Fatalf("OpenClaw extra_config 解析异常: ok=%v err=%v res=%+v", ok, bErr, ocRes)
	}
}
