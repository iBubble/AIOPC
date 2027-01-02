package config

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/sms"
)

// SRVORConfig 封装本机 SRVOR 全模态大模型服务地址与可选密钥。
type SRVORConfig struct {
	GatewayURL     string
	WebUIKey       string
	APIKeysFile    string
	LLMURL         string
	T2IURL         string
	I2IURL         string
	H3ImageURL     string
	VideoURL       string
	MusicURL       string
	VoiceCloneURL  string
	CosyVoiceURL   string
	SubtitleURL     string
	LipsyncURL      string
	AvatarEngineURL string
	NPU5SwitchdURL  string
	ServiceAPIKeys map[string]string
}

// Config 为 OPC 后端全局不可变运行时配置。
type Config struct {
	ListenAddr         string
	PublicBaseURL      string
	FrontendDistDir    string
	StorageDir         string
	AssetsDir          string
	OutputDir          string
	BrandName          string
	BrandSubtitle      string
	CopyrightText      string
	AppVersion         string
	DatabaseURL        string
	RedisURL           string
	AESMasterKey       []byte
	JWTSecret          string
	JWTExpiry          time.Duration
	SignedURLSecret    string
	InternalMediaToken string
	MediaWorkerURL     string
	InitAdminUsername  string
	InitAdminPassword  string
	InitAdminNickname  string
	SMS                sms.Config
	SRVOR              SRVORConfig
}

// Load 从环境变量加载配置，并为开发与生产算力节点环境提供一致默认值。
func Load() (*Config, error) {
	aesRaw := envOrDefault("AES_MASTER_KEY", "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	aesKey, err := decodeAESKey(aesRaw)
	if err != nil {
		return nil, fmt.Errorf("解析 AES_MASTER_KEY 失败: %w", err)
	}

	jwtHours := envInt("JWT_EXPIRY_HOURS", 168)
	cfg := &Config{
		ListenAddr:         envOrDefault("OPC_LISTEN_ADDR", "127.0.0.1:29130"),
		PublicBaseURL:      strings.TrimRight(envOrDefault("OPC_PUBLIC_BASE_URL", "https://opc.liukun.com"), "/"),
		FrontendDistDir:    envOrDefault("OPC_FRONTEND_DIST", "./frontend-dist"),
		StorageDir:         envOrDefault("OPC_STORAGE_DIR", "./storage"),
		AssetsDir:          envOrDefault("OPC_ASSETS_DIR", "../assets"),
		OutputDir:          envOrDefault("OPC_OUTPUT_DIR", "../output"),
		BrandName:          envOrDefault("BRAND_NAME", "OPC工作站"),
		BrandSubtitle:      envOrDefault("BRAND_SUBTITLE", "新媒体 Agent 智能创作平台"),
		CopyrightText:      envOrDefault("COPYRIGHT_TEXT", "© 2026 OPC工作站 · 全模态 AI 创作平台"),
		AppVersion:         envOrDefault("OPC_APP_VERSION", "0.1.0"),
		DatabaseURL:        envOrDefault("DATABASE_URL", "postgres://opc:opc@127.0.0.1:29233/opc?sslmode=disable"),
		RedisURL:           envOrDefault("REDIS_URL", "redis://127.0.0.1:29280/0"),
		AESMasterKey:       aesKey,
		JWTSecret:          envOrDefault("JWT_SECRET", "opc-dev-jwt-secret-must-override-in-production-32bytes"),
		JWTExpiry:          time.Duration(jwtHours) * time.Hour,
		SignedURLSecret:    envOrDefault("SIGNED_URL_SECRET", "opc-dev-signed-url-secret-override-in-production"),
		InternalMediaToken: envOrDefault("INTERNAL_MEDIA_TOKEN", "opc-dev-internal-media-token"),
		MediaWorkerURL:     strings.TrimRight(envOrDefault("MEDIA_WORKER_URL", "http://127.0.0.1:29131"), "/"),
		InitAdminUsername:  envOrDefault("INIT_ADMIN_USERNAME", "admin"),
		InitAdminPassword:  envOrDefault("INIT_ADMIN_PASSWORD", "OpcAdmin2026!Secure"),
		InitAdminNickname:  envOrDefault("INIT_ADMIN_NICKNAME", "平台总控管理员"),
		SMS: sms.Config{
			AccessKeyID:       envOrDefault("SMS_ACCESS_KEY_ID", sms.DefaultAccessKeyID),
			AccessKeySecret:   envOrDefault("SMS_ACCESS_KEY_SECRET", sms.DefaultAccessKeySecret),
			Endpoint:          envOrDefault("SMS_ENDPOINT", sms.DefaultEndpoint),
			SignName:          envOrDefault("SMS_SIGN_NAME", sms.DefaultSignName),
			TemplateCode:      envOrDefault("SMS_TEMPLATE_CODE", sms.DefaultTemplateCode),
			ResetTemplateCode: envOrDefault("SMS_RESET_TEMPLATE_CODE", ""),
			ParamName:         envOrDefault("SMS_PARAM_NAME", sms.DefaultParamName),
		},
		SRVOR: SRVORConfig{
			GatewayURL:     strings.TrimRight(envOrDefault("SRVOR_GATEWAY_URL", "http://127.0.0.1:29104"), "/"),
			WebUIKey:       os.Getenv("SRVOR_WEBUI_KEY"),
			APIKeysFile:    envOrDefault("SRVOR_API_KEYS_FILE", "/mnt/data/srvor/webui/data/api_keys.json"),
			LLMURL:         strings.TrimRight(envOrDefault("SRVOR_LLM_URL", "http://127.0.0.1:29101"), "/"),
			T2IURL:         strings.TrimRight(envOrDefault("SRVOR_T2I_URL", "http://127.0.0.1:29103"), "/"),
			I2IURL:         strings.TrimRight(envOrDefault("SRVOR_I2I_URL", "http://127.0.0.1:29105"), "/"),
			H3ImageURL:     strings.TrimRight(envOrDefault("SRVOR_H3_IMAGE_URL", "http://127.0.0.1:29106"), "/"),
			VideoURL:       strings.TrimRight(envOrDefault("SRVOR_VIDEO_URL", "http://127.0.0.1:29102"), "/"),
			MusicURL:       strings.TrimRight(envOrDefault("SRVOR_MUSIC_URL", "http://127.0.0.1:29109"), "/"),
			VoiceCloneURL:  strings.TrimRight(envOrDefault("SRVOR_VOICECLONE_URL", "http://127.0.0.1:29110"), "/"),
			CosyVoiceURL:   strings.TrimRight(envOrDefault("SRVOR_COSYVOICE_URL", "http://127.0.0.1:29111"), "/"),
			SubtitleURL:     strings.TrimRight(envOrDefault("SRVOR_SUBTITLE_URL", "http://127.0.0.1:29196"), "/"),
			LipsyncURL:      strings.TrimRight(envOrDefault("SRVOR_LIPSYNC_URL", "http://127.0.0.1:29198"), "/"),
			AvatarEngineURL: strings.TrimRight(envOrDefault("OPC_AVATAR_ENGINE_URL", "http://127.0.0.1:29132"), "/"),
			NPU5SwitchdURL:  strings.TrimRight(envOrDefault("SRVOR_NPU5_SWITCHD_URL", "http://127.0.0.1:29195"), "/"),
			ServiceAPIKeys: map[string]string{},
		},
	}

	// 兜底净化环境变量中遗留的旧基础设施版权文案
	if ctUp := strings.ToUpper(cfg.CopyrightText); strings.Contains(ctUp, "SRVOR") || strings.Contains(ctUp, "POWERED BY") {
		cfg.CopyrightText = "© 2026 OPC工作站 · 全模态 AI 创作平台"
	}
	// 可选只读加载宿主机 SRVOR 网关热密钥文件（本地开发不存在则跳过）
	cfg.SRVOR.ServiceAPIKeys = loadSRVORKeys(cfg.SRVOR.APIKeysFile)
	return cfg, nil
}

func loadSRVORKeys(path string) map[string]string {
	res := map[string]string{}
	if path == "" {
		return res
	}
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return res
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return res
	}
	for k, v := range parsed {
		if s, ok := v.(string); ok && s != "" && k != "updated_at" {
			res[k] = s
		}
	}
	return res
}

func decodeAESKey(raw string) ([]byte, error) {
	raw = strings.TrimSpace(raw)
	if len(raw) == 64 {
		if b, err := hex.DecodeString(raw); err == nil && len(b) == 32 {
			return b, nil
		}
	}
	if b, err := base64.StdEncoding.DecodeString(raw); err == nil && len(b) == 32 {
		return b, nil
	}
	if len(raw) == 32 {
		return []byte(raw), nil
	}
	return nil, fmt.Errorf("AES-256 密钥长度必须为 32 字节（支持 64 位 hex、base64 或 32 字节原串）")
}

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return fallback
	}
	return n
}
