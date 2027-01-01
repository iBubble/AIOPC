package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	v1 "github.com/ai-opc/opc-server/internal/api/v1"
	"github.com/ai-opc/opc-server/internal/config"
	"github.com/ai-opc/opc-server/internal/db"
	"github.com/ai-opc/opc-server/internal/media"
	"github.com/ai-opc/opc-server/internal/points"
	"github.com/ai-opc/opc-server/internal/queue"
	"github.com/ai-opc/opc-server/internal/security"
	"github.com/ai-opc/opc-server/internal/sms"
	"github.com/ai-opc/opc-server/internal/srvor"
	"github.com/ai-opc/opc-server/internal/sse"
	"github.com/ai-opc/opc-server/internal/storage"
	"github.com/redis/go-redis/v9"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))

	cfg, err := config.Load()
	if err != nil {
		slog.Error("加载运行时配置失败", "error", err)
		os.Exit(1)
	}

	cipher, err := security.NewCipher(cfg.AESMasterKey)
	if err != nil {
		slog.Error("初始化 AES-256-GCM 加密器失败", "error", err)
		os.Exit(1)
	}

	store, err := storage.NewLocalStore(cfg.StorageDir, cfg.PublicBaseURL, cfg.SignedURLSecret)
	if err != nil {
		slog.Error("初始化本地大盘存储失败", "error", err)
		os.Exit(1)
	}

	// 初始化数据库连接池并自动执行迁移与种子数据同步
	ctx := context.Background()
	database, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("连接 PostgreSQL 失败", "error", err)
		os.Exit(1)
	}
	defer database.Close()

	if err := database.Migrate(ctx); err != nil {
		slog.Error("执行数据库迁移失败", "error", err)
		os.Exit(1)
	}
	if err := database.BootstrapAdminAndSeeds(ctx, cfg); err != nil {
		slog.Warn("种子数据或初始管理员同步存在告警", "error", err)
	}

	// 初始化 Redis 客户端（会话版本、SSE Pub/Sub）
	var rdb *redis.Client
	if opts, err := redis.ParseURL(cfg.RedisURL); err == nil {
		rdb = redis.NewClient(opts)
		pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		if err := rdb.Ping(pingCtx).Err(); err != nil {
			slog.Warn("Redis 探活失败，将以降级内存模式运行 SSE 与会话缓存", "error", err)
			_ = rdb.Close()
			rdb = nil
		}
		cancel()
	}
	if rdb != nil {
		defer rdb.Close()
	}

	sessions := security.NewSessionManager(cfg.JWTSecret, cfg.JWTExpiry, rdb)
	rbacService := security.NewRBACService(database.Pool, rdb)
	pointsService := points.NewService(database.Pool)
	broker := sse.NewBroker(rdb)
	pointsService.SetBalanceChangedCallback(func(cbCtx context.Context, userID, workspaceID string, balanceAfter, delta int64, changeType, reason string) {
		if workspaceID == "" || broker == nil {
			return
		}
		pubCtx, cancel := context.WithTimeout(context.WithoutCancel(cbCtx), 2*time.Second)
		defer cancel()
		_ = broker.Publish(pubCtx, sse.WorkspaceChannel(workspaceID), sse.Event{
			Type: "points.updated",
			Data: map[string]any{
				"user_id":       userID,
				"workspace_id":  workspaceID,
				"balance_after": balanceAfter,
				"delta":         delta,
				"change_type":   changeType,
				"reason":        reason,
				"updated_at":    time.Now(),
			},
		})
	})
	taskQueue := queue.NewManager(database.Pool, broker)
	taskQueue.SetPointsHook(pointsService)
	srvorClient := srvor.NewClient(cfg.SRVOR)
	mediaClient := media.NewClient(cfg.MediaWorkerURL, cfg.InternalMediaToken)
	smsService := sms.NewService(cfg.SMS, rdb)

	deps := &common.Deps{
		Config:   cfg,
		DB:       database,
		Redis:    rdb,
		Cipher:   cipher,
		Sessions: sessions,
		RBAC:     rbacService,
		Points:   pointsService,
		SMS:      smsService,
		SRVOR:    srvorClient,
		Storage:  store,
		Media:    mediaClient,
		SSE:      broker,
		Queue:    taskQueue,
	}

	router := v1.NewRouter(deps)
	recCtx, recCancel := context.WithTimeout(ctx, 15*time.Second)
	if recReport, recErr := taskQueue.RecoverStaleTasks(recCtx); recErr != nil {
		slog.Warn("启动僵尸任务自愈执行存在告警", "error", recErr)
	} else if recReport.TotalRecovered() > 0 {
		slog.Info("启动僵尸任务自愈完成",
			"recovered_tasks", recReport.RecoveredTasks,
			"recovered_segments", recReport.RecoveredSegments,
			"recovered_auxiliary", recReport.RecoveredAuxiliary,
			"refunded_tasks", recReport.RefundedTasks,
			"refund_errors", recReport.RefundErrors,
			"task_ids", recReport.TaskIDs,
		)
	}
	recCancel()

	recoveryCtx, recoveryCancel := context.WithCancel(context.Background())
	taskQueue.StartAutoRecoveryLoop(recoveryCtx, queue.AutoRecoveryOptions{
		StartupDelay:   3 * time.Second,
		Interval:       15 * time.Second,
		Cooldown:       20 * time.Second,
		MaxAttempts:    3,
		MaxPerTick:     3,
		MaxConcurrent:  4,
		ReadinessProbe: buildAutoResumeProbe(srvorClient, mediaClient),
	})

	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           router,
		ReadHeaderTimeout: 15 * time.Second,
		WriteTimeout:      0, // 必须为 0 以支持 SSE 长推流与大体积视频流式下载
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		slog.Info("AI-OPC Go 核心主服务已启动", "addr", cfg.ListenAddr, "brand", cfg.BrandName)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("HTTP 服务异常退出", "error", err)
			os.Exit(1)
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh
	slog.Info("收到退出信号，开始优雅关闭服务...")
	recoveryCancel()
	taskQueue.BeginShutdown()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("服务优雅关闭超时", "error", err)
	}
	slog.Info("AI-OPC Go 核心主服务已安全停止")
}

func buildAutoResumeProbe(srvorClient *srvor.Client, mediaClient *media.Client) queue.ReadinessProbe {
	var mu sync.Mutex
	var lastCheck time.Time
	var cachedSnap map[string]any
	var cachedMediaOK bool

	isOnline := func(snap map[string]any, keys ...string) bool {
		if len(snap) == 0 {
			return false
		}
		services := snap
		if nested, ok := snap["services"].(map[string]any); ok {
			services = nested
		}
		for _, k := range keys {
			if entry, ok := services[k].(map[string]any); ok {
				if online, ok := entry["online"].(bool); ok && online {
					return true
				}
			}
		}
		return false
	}

	hasAnyOnline := func(snap map[string]any) bool {
		if len(snap) == 0 {
			return false
		}
		switch v := snap["online_count"].(type) {
		case int:
			if v > 0 {
				return true
			}
		case float64:
			if v > 0 {
				return true
			}
		}
		if nested, ok := snap["services"].(map[string]any); ok {
			for _, raw := range nested {
				if entry, ok := raw.(map[string]any); ok {
					if online, ok := entry["online"].(bool); ok && online {
						return true
					}
				}
			}
		}
		return false
	}

	return func(ctx context.Context, module, engine, subMode string) bool {
		eng := strings.ToLower(strings.TrimSpace(engine))
		if eng == "cloud_api" || eng == "avatar_api" {
			return true
		}
		mu.Lock()
		if time.Since(lastCheck) >= 5*time.Second {
			pCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
			if srvorClient != nil {
				cachedSnap = srvorClient.HealthSnapshot(pCtx)
			}
			if mediaClient != nil {
				mRes, mErr := mediaClient.Healthz(pCtx)
				if mErr != nil {
					cachedMediaOK = false
				} else if okFlag, hasOK := mRes["ok"].(bool); hasOK {
					cachedMediaOK = okFlag
				} else {
					cachedMediaOK = true
				}
			} else {
				cachedMediaOK = true
			}
			cancel()
			lastCheck = time.Now()
		}
		snap := cachedSnap
		mediaOK := cachedMediaOK
		mu.Unlock()

		switch module {
		case "upscale":
			return mediaOK
		case "clip":
			if !mediaOK {
				return false
			}
			if subMode == "short_ops_render" {
				return true
			}
			return isOnline(snap, "llm_qwen", "video_h3")
		case "image":
			if strings.HasPrefix(subMode, "i2i_") || subMode == "edit" || subMode == "mask_edit" {
				return isOnline(snap, "i2i_qwen")
			}
			return isOnline(snap, "t2i_zimage", "i2i_qwen")
		case "ecommerce", "orbit_360":
			return isOnline(snap, "i2i_qwen", "t2i_zimage")
		case "video", "director":
			if strings.HasPrefix(subMode, "director_") || subMode == "grid_storyboard_compose" {
				return mediaOK && isOnline(snap, "video_h3")
			}
			if subMode == "fast_t2v" {
				return isOnline(snap, "video_h3") && isOnline(snap, "t2i_zimage")
			}
			return isOnline(snap, "video_h3")
		case "music":
			return isOnline(snap, "music_yue2")
		case "digital_human":
			return isOnline(snap, "avatar_engine", "lipsync")
		case "drama":
			return isOnline(snap, "llm_qwen")
		case "analysis", "replica", "character_lib":
			return mediaOK && isOnline(snap, "video_h3", "llm_qwen")
		default:
			return hasAnyOnline(snap)
		}
	}
}
