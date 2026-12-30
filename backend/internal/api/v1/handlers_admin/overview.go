package handlers_admin

import (
	"context"
	"encoding/json"
	"net/http"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/jackc/pgx/v5/pgxpool"
)

// coreOverviewDailyStat 描述近 7 日按天统计的任务、积分与新用户趋势项。
type coreOverviewDailyStat struct {
	Date        string `json:"date"`
	TasksCount  int64  `json:"tasks_count"`
	PointsSpent int64  `json:"points_spent"`
	NewUsers    int64  `json:"new_users"`
}

// coreOverviewData 对齐管理后台总览看板完整数据契约。
type coreOverviewData struct {
	UsersTotal           int64                   `json:"users_total"`
	UsersActive          int64                   `json:"users_active"`
	TasksTotal           int64                   `json:"tasks_total"`
	TasksRunning         int64                   `json:"tasks_running"`
	TasksCompleted       int64                   `json:"tasks_completed"`
	TasksFailed          int64                   `json:"tasks_failed"`
	AssetsTotal          int64                   `json:"assets_total"`
	StorageUsedBytes     int64                   `json:"storage_used_bytes"`
	PointsBillingEnabled bool                    `json:"points_billing_enabled"`
	PointsTotalBalance   int64                   `json:"points_total_balance"`
	PointsConsumedToday  int64                   `json:"points_consumed_today"`
	SrvorOnline          bool                    `json:"srvor_online"`
	NPUCount             int                     `json:"npu_count"`
	DailyStats           []coreOverviewDailyStat `json:"daily_stats"`
	RecentAudits         []coreAuditLogItem      `json:"recent_audits"`
}

type coreOverviewStore interface {
	LoadOverviewMetrics(ctx context.Context) (*coreOverviewData, error)
}

type corePgOverviewStore struct {
	pool *pgxpool.Pool
}

func coreNewOverviewStore(d *common.Deps) coreOverviewStore {
	if d == nil || d.DB == nil || d.DB.Pool == nil {
		return nil
	}
	return &corePgOverviewStore{pool: d.DB.Pool}
}

func coreBuildEmptyDailyStats() []coreOverviewDailyStat {
	loc := time.FixedZone("CST", 8*3600)
	today := time.Now().In(loc)
	out := make([]coreOverviewDailyStat, 0, 7)
	for offset := 6; offset >= 0; offset-- {
		out = append(out, coreOverviewDailyStat{
			Date: today.AddDate(0, 0, -offset).Format("2006-01-02"),
		})
	}
	return out
}

func coreDefaultOverviewData() coreOverviewData {
	return coreOverviewData{
		DailyStats:   coreBuildEmptyDailyStats(),
		RecentAudits: []coreAuditLogItem{},
	}
}

var coreNPULineRe = regexp.MustCompile(`^\|\s*(\d+)\s+[A-Za-z0-9\-]+\s+\|`)

func coreDetectNPUCount(ctx context.Context) int {
	npuBin, err := exec.LookPath("npu-smi")
	if err != nil {
		return 0
	}
	cmdCtx, cancel := context.WithTimeout(ctx, 800*time.Millisecond)
	defer cancel()
	raw, err := exec.CommandContext(cmdCtx, npuBin, "info").Output()
	if err != nil {
		return 0
	}
	cnt := 0
	for _, line := range strings.Split(string(raw), "\n") {
		if m := coreNPULineRe.FindStringSubmatch(strings.TrimSpace(line)); len(m) == 2 {
			if id, convErr := strconv.Atoi(m[1]); convErr == nil && id >= 2 {
				cnt++
			}
		}
	}
	return cnt
}

func coreProbeSRVOROnline(ctx context.Context, d *common.Deps) bool {
	if d == nil || d.Config == nil {
		return false
	}
	gw := strings.TrimRight(coreStr(d.Config.SRVOR.GatewayURL), "/")
	if gw == "" {
		return false
	}
	probeCtx, cancel := context.WithTimeout(ctx, 400*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, gw+"/healthz", nil)
	if err != nil {
		return false
	}
	resp, err := (&http.Client{Timeout: 400 * time.Millisecond}).Do(req)
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode >= 200 && resp.StatusCode < 300
}

func (s *corePgOverviewStore) LoadOverviewMetrics(ctx context.Context) (*coreOverviewData, error) {
	out := coreDefaultOverviewData()

	_ = s.pool.QueryRow(ctx, `
		SELECT COUNT(*), COUNT(*) FILTER (WHERE status = 'active')
		FROM users
	`).Scan(&out.UsersTotal, &out.UsersActive)

	_ = s.pool.QueryRow(ctx, `
		SELECT COUNT(*),
		       COUNT(*) FILTER (WHERE status IN ('queued','running','segmented','pending_review')),
		       COUNT(*) FILTER (WHERE status = 'completed'),
		       COUNT(*) FILTER (WHERE status = 'failed')
		FROM generation_tasks
	`).Scan(&out.TasksTotal, &out.TasksRunning, &out.TasksCompleted, &out.TasksFailed)

	_ = s.pool.QueryRow(ctx, `
		SELECT COUNT(*), COALESCE(SUM(file_size), 0)
		FROM media_assets WHERE deleted_at IS NULL
	`).Scan(&out.AssetsTotal, &out.StorageUsedBytes)

	_ = s.pool.QueryRow(ctx, `SELECT COALESCE(SUM(points_balance), 0) FROM memberships`).Scan(&out.PointsTotalBalance)

	_ = s.pool.QueryRow(ctx, `
		SELECT GREATEST(COALESCE(SUM(-delta), 0), 0)
		FROM points_ledger
		WHERE change_type IN ('task_charge', 'sync_charge', 'task_refund', 'task_partial_refund')
		  AND created_at >= (date_trunc('day', NOW() AT TIME ZONE 'Asia/Shanghai') AT TIME ZONE 'Asia/Shanghai')
	`).Scan(&out.PointsConsumedToday)

	var pbRaw []byte
	if err := s.pool.QueryRow(ctx, `SELECT value FROM system_settings WHERE key='points_billing'`).Scan(&pbRaw); err == nil {
		var pb struct {
			Enabled bool `json:"enabled"`
		}
		if json.Unmarshal(pbRaw, &pb) == nil {
			out.PointsBillingEnabled = pb.Enabled
		}
	}

	s.fillDailyStats(ctx, out.DailyStats)
	audits, _, err := (&corePgAuditStore{pool: s.pool}).ListAudits(ctx, coreAuditQuery{Page: 1, PageSize: 10})
	if err == nil {
		out.RecentAudits = audits
	}
	return &out, nil
}

func (s *corePgOverviewStore) fillDailyStats(ctx context.Context, stats []coreOverviewDailyStat) {
	dayIdx := make(map[string]int, len(stats))
	for i, item := range stats {
		dayIdx[item.Date] = i
	}
	if rows, err := s.pool.Query(ctx, `
		SELECT to_char(created_at AT TIME ZONE 'Asia/Shanghai', 'YYYY-MM-DD') AS day, COUNT(*)
		FROM generation_tasks
		WHERE created_at >= NOW() - INTERVAL '7 days'
		GROUP BY 1
	`); err == nil {
		for rows.Next() {
			var day string
			var cnt int64
			if rows.Scan(&day, &cnt) == nil {
				if idx, ok := dayIdx[day]; ok {
					stats[idx].TasksCount = cnt
				}
			}
		}
		rows.Close()
	}
	if rows, err := s.pool.Query(ctx, `
		SELECT to_char(created_at AT TIME ZONE 'Asia/Shanghai', 'YYYY-MM-DD') AS day, GREATEST(COALESCE(SUM(-delta), 0), 0)
		FROM points_ledger
		WHERE change_type IN ('task_charge', 'sync_charge', 'task_refund', 'task_partial_refund')
		  AND created_at >= NOW() - INTERVAL '7 days'
		GROUP BY 1
	`); err == nil {
		for rows.Next() {
			var day string
			var spent int64
			if rows.Scan(&day, &spent) == nil {
				if idx, ok := dayIdx[day]; ok {
					stats[idx].PointsSpent = spent
				}
			}
		}
		rows.Close()
	}
	if rows, err := s.pool.Query(ctx, `
		SELECT to_char(created_at AT TIME ZONE 'Asia/Shanghai', 'YYYY-MM-DD') AS day, COUNT(*)
		FROM users
		WHERE created_at >= NOW() - INTERVAL '7 days'
		GROUP BY 1
	`); err == nil {
		for rows.Next() {
			var day string
			var cnt int64
			if rows.Scan(&day, &cnt) == nil {
				if idx, ok := dayIdx[day]; ok {
					stats[idx].NewUsers = cnt
				}
			}
		}
		rows.Close()
	}
}

func handleAdminOverview(d *common.Deps) http.HandlerFunc {
	return coreHandleAdminOverview(d, coreNewOverviewStore(d))
}

func coreHandleAdminOverview(d *common.Deps, store coreOverviewStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		res := coreDefaultOverviewData()
		if store != nil {
			loaded, err := store.LoadOverviewMetrics(r.Context())
			if err != nil {
				common.Error(w, http.StatusInternalServerError, common.CodeInternal, "查询后台总览数据失败")
				return
			}
			if loaded != nil {
				res = *loaded
			}
		}
		if d != nil && d.Points != nil && d.DB != nil && d.DB.Pool != nil {
			res.PointsBillingEnabled = d.Points.IsBillingEnabled(r.Context())
		}
		res.SrvorOnline = coreProbeSRVOROnline(r.Context(), d)
		res.NPUCount = coreDetectNPUCount(r.Context())
		common.OK(w, res)
	}
}
