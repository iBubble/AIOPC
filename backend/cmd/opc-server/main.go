package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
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

	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           v1.NewRouter(deps),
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

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("服务优雅关闭超时", "error", err)
	}
	slog.Info("AI-OPC Go 核心主服务已安全停止")
}
