package app

import (
	"net/http"

	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func (a *App) Routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "version": a.Cfg.AppVersion})
	})
	mux.HandleFunc("GET /api/live", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "live"})
	})
	mux.HandleFunc("GET /api/ready", func(w http.ResponseWriter, r *http.Request) {
		if err := a.DB.Ping(r.Context()); err != nil {
			writeErr(w, http.StatusServiceUnavailable, "db not ready")
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})
	mux.Handle("GET /metrics", promhttp.Handler())

	// Admin auth (no CSRF on login)
	mux.HandleFunc("POST /api/v1/admin/auth/login", a.handleLogin)
	mux.HandleFunc("POST /api/v1/admin/auth/recovery", a.handleRecovery)
	mux.HandleFunc("POST /api/v1/admin/auth/logout", a.adminHandler("", func(w http.ResponseWriter, r *http.Request, ac *adminCtx) {
		a.handleLogout(w, r)
	}))
	mux.HandleFunc("GET /api/v1/admin/auth/me", a.adminHandler("", a.handleMe))

	mux.HandleFunc("GET /api/v1/admin/dashboard", a.adminHandler("dashboard.read", a.handleDashboard))

	mux.HandleFunc("GET /api/v1/admin/devices", a.adminHandler("devices.read", a.handleListDevices))
	mux.HandleFunc("POST /api/v1/admin/devices", a.adminHandler("devices.write", a.handleCreateDevice))
	mux.HandleFunc("GET /api/v1/admin/devices/{id}", a.adminHandler("devices.read", a.handleGetDevice))
	mux.HandleFunc("PATCH /api/v1/admin/devices/{id}", a.adminHandler("devices.write", a.handlePatchDevice))
	mux.HandleFunc("POST /api/v1/admin/devices/{id}/enrollment-tokens", a.adminHandler("devices.write", a.handleEnrollmentTokenWithCommands))
	mux.HandleFunc("POST /api/v1/admin/devices/{id}/approve", a.adminHandler("devices.write", a.handleApproveDevice))
	mux.HandleFunc("POST /api/v1/admin/devices/{id}/reject", a.adminHandler("devices.write", a.handleRejectDevice))
	mux.HandleFunc("DELETE /api/v1/admin/devices/{id}", a.adminHandler("devices.write", a.handleDeleteDevice))
	mux.HandleFunc("POST /api/v1/admin/devices/{id}/bindings", a.adminHandler("devices.write", a.handleBindDeviceUser))
	mux.HandleFunc("DELETE /api/v1/admin/devices/{id}/bindings", a.adminHandler("devices.write", a.handleUnbindDeviceUser))
	mux.HandleFunc("POST /api/v1/admin/devices/deploy", a.adminHandler("devices.write", a.handleDeployDevice))
	mux.HandleFunc("GET /api/v1/admin/deploy/info", a.adminHandlerMulti([]string{"devices.read", "dashboard.read"}, a.handleDeployInfo))

	mux.HandleFunc("GET /api/v1/admin/users", a.adminHandler("users.read", a.handleListUsers))
	mux.HandleFunc("POST /api/v1/admin/users", a.adminHandler("users.write", a.handleCreateUser))
	mux.HandleFunc("GET /api/v1/admin/users/{id}", a.adminHandler("users.read", a.handleGetUser))
	mux.HandleFunc("PATCH /api/v1/admin/users/{id}", a.adminHandler("users.write", a.handlePatchUser))
	mux.HandleFunc("POST /api/v1/admin/users/{id}/notification-channels", a.adminHandler("users.write", a.handleSetUserChannel))
	mux.HandleFunc("POST /api/v1/admin/users/{id}/telegram/test", a.adminHandler("users.write", a.handleUserTelegramTest))

	mux.HandleFunc("GET /api/v1/admin/approvals", a.adminHandler("approvals.read", a.handleListApprovals))
	mux.HandleFunc("POST /api/v1/admin/approvals/{id}/approve", a.adminHandler("approvals.decide", a.handleApproveApproval))
	mux.HandleFunc("POST /api/v1/admin/approvals/{id}/deny", a.adminHandler("approvals.decide", a.handleDenyApproval))
	mux.HandleFunc("GET /api/v1/admin/approvals/stream", a.adminHandler("approvals.read", a.handleApprovalsStream))

	mux.HandleFunc("GET /api/v1/admin/notification-providers", a.adminHandlerMulti([]string{"providers.write", "dashboard.read"}, a.handleListProviders))
	mux.HandleFunc("POST /api/v1/admin/notification-providers", a.adminHandler("providers.write", a.handleCreateProvider))
	mux.HandleFunc("PATCH /api/v1/admin/notification-providers/{id}", a.adminHandler("providers.write", a.handlePatchProvider))
	mux.HandleFunc("POST /api/v1/admin/notification-providers/{id}/test", a.adminHandler("providers.write", a.handleTestProvider))
	mux.HandleFunc("GET /api/v1/admin/notification-providers/{id}/telegram/chats", a.adminHandler("providers.write", a.handleTelegramChats))

	mux.HandleFunc("GET /api/v1/admin/roles", a.adminHandlerMulti([]string{"roles.write", "dashboard.read"}, a.handleListRoles))
	mux.HandleFunc("POST /api/v1/admin/roles", a.adminHandler("roles.write", a.handleCreateRole))
	mux.HandleFunc("PATCH /api/v1/admin/roles/{id}", a.adminHandler("roles.write", a.handlePatchRole))
	mux.HandleFunc("GET /api/v1/admin/permissions", a.adminHandlerMulti([]string{"roles.write", "dashboard.read"}, a.handleListPermissions))

	mux.HandleFunc("GET /api/v1/admin/security-settings", a.adminHandlerMulti([]string{"settings.write", "dashboard.read"}, a.handleGetSettings))
	mux.HandleFunc("PATCH /api/v1/admin/security-settings", a.adminHandler("settings.write", a.handlePatchSettings))

	mux.HandleFunc("GET /api/v1/admin/audit/events", a.adminHandler("audit.read", a.handleAuditExport))
	mux.HandleFunc("GET /api/v1/admin/agent-releases", a.adminHandlerMulti([]string{"updates.write", "dashboard.read"}, a.handleListReleases))
	mux.HandleFunc("POST /api/v1/admin/agent-releases", a.adminHandler("updates.write", a.handleCreateAgentRelease))
	mux.HandleFunc("GET /api/v1/admin/agent-fleet", a.adminHandlerMulti([]string{"updates.write", "devices.read", "dashboard.read"}, a.handleAgentFleet))
	mux.HandleFunc("POST /api/v1/admin/agent-updates/rollout", a.adminHandler("updates.write", a.handleAgentUpdateRollout))

	mux.HandleFunc("GET /api/v1/admin/server-updates", a.adminHandlerMulti([]string{"updates.write", "dashboard.read"}, a.handleServerUpdatesStatus))
	mux.HandleFunc("POST /api/v1/admin/server-updates/check", a.adminHandler("updates.write", a.handleServerUpdatesCheck))
	mux.HandleFunc("POST /api/v1/admin/server-updates/apply", a.adminHandler("updates.write", a.handleServerUpdatesApply))
	mux.HandleFunc("POST /api/v1/admin/server-updates/apply-hard", a.adminHandler("updates.write", a.handleServerUpdatesApplyHard))

	// Public
	mux.HandleFunc("POST /api/v1/public/approvals/{id}/decide", a.handlePublicDecide)

	// Agent
	mux.HandleFunc("POST /api/v1/agent/enroll", a.handleAgentEnroll)
	mux.HandleFunc("POST /api/v1/agent/heartbeat", a.handleAgentHeartbeat)
	mux.HandleFunc("POST /api/v1/agent/approvals", a.handleAgentCreateApproval)
	mux.HandleFunc("GET /api/v1/agent/approvals/{id}/wait", a.handleAgentWaitApproval)
	mux.HandleFunc("POST /api/v1/agent/break-glass/events", a.handleAgentBreakGlass)
	mux.HandleFunc("GET /api/v1/agent/updates/check", a.handleAgentUpdateCheck)
	mux.HandleFunc("GET /api/v1/agent/updates/download/{version}", a.handleAgentUpdateDownload)

	return withSecurityHeaders(mux)
}

func withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}
