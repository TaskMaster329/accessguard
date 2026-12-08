package app

import (
	"context"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/accessguard/accessguard/server/internal/config"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

type App struct {
	Cfg            config.Config
	DB             *pgxpool.Pool
	Log            *slog.Logger
	MasterKey      []byte
	Hub            *SSEHub
	loginMu        sync.Mutex
	loginHits      map[string][]time.Time
	approvalCh     sync.Map // requestID -> chan struct{}
	telegramOffset sync.Map // providerID -> int64 update offset
	telegramProbes sync.Map // probeID -> *telegramProbeWaiter
	telegramPollMu sync.Mutex
	githubCache    githubReleaseCache
}

func New(cfg config.Config, db *pgxpool.Pool, log *slog.Logger, masterKey []byte) *App {
	return &App{
		Cfg:       cfg,
		DB:        db,
		Log:       log,
		MasterKey: masterKey,
		Hub:       NewSSEHub(),
		loginHits: map[string][]time.Time{},
	}
}

var (
	metricApprovals = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "accessguard_approvals_total",
		Help: "Approval decisions",
	}, []string{"status"})
	metricActivePending = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "accessguard_approvals_pending",
		Help: "Pending approval requests",
	})
)

func (a *App) NotifyApproval(requestID string) {
	if v, ok := a.approvalCh.Load(requestID); ok {
		ch := v.(chan struct{})
		select {
		case ch <- struct{}{}:
		default:
		}
	}
	a.Hub.Broadcast("approval", map[string]string{"id": requestID})
}

func (a *App) WaitChannel(requestID string) chan struct{} {
	ch := make(chan struct{}, 1)
	actual, _ := a.approvalCh.LoadOrStore(requestID, ch)
	return actual.(chan struct{})
}

func (a *App) StartWorkers(ctx context.Context) {
	go func() {
		t := time.NewTicker(5 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				a.expireApprovals(ctx)
				a.refreshPendingGauge(ctx)
			}
		}
	}()
	go func() {
		t := time.NewTicker(20 * time.Second)
		defer t.Stop()
		a.pollTelegramProviders(ctx)
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				a.pollTelegramProviders(ctx)
			}
		}
	}()
}

func (a *App) expireApprovals(ctx context.Context) {
	rows, err := a.DB.Query(ctx, `
		UPDATE approval_requests SET status='EXPIRED', decided_at=now(), decided_by='system', decision_reason='ttl'
		WHERE status='PENDING' AND expires_at < now()
		RETURNING id`)
	if err != nil {
		a.Log.Error("expire approvals", "err", err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			continue
		}
		_, _ = a.DB.Exec(ctx, `
			INSERT INTO approval_decisions(request_id, decision, actor_type, actor_id, reason)
			VALUES($1,'EXPIRED','system','expire_worker','ttl')
			ON CONFLICT (request_id) DO NOTHING`, id)
		_, _ = a.DB.Exec(ctx, `
			INSERT INTO audit_events(actor, action, object, result, detail)
			VALUES('system','approval.expired',$1,'EXPIRED','{}')`, id)
		metricApprovals.WithLabelValues("EXPIRED").Inc()
		a.NotifyApproval(id)
	}
}

func (a *App) refreshPendingGauge(ctx context.Context) {
	var n int
	_ = a.DB.QueryRow(ctx, `SELECT COUNT(*) FROM approval_requests WHERE status='PENDING'`).Scan(&n)
	metricActivePending.Set(float64(n))
}

func (a *App) allowLogin(ip string) bool {
	a.loginMu.Lock()
	defer a.loginMu.Unlock()
	now := time.Now()
	cut := now.Add(-time.Minute)
	hits := a.loginHits[ip]
	filtered := hits[:0]
	for _, t := range hits {
		if t.After(cut) {
			filtered = append(filtered, t)
		}
	}
	if len(filtered) >= 20 {
		a.loginHits[ip] = filtered
		return false
	}
	a.loginHits[ip] = append(filtered, now)
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	enc := jsonEncoder(w)
	_ = enc.Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg, "message": msg})
}
