package app

import (
	"encoding/csv"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/accessguard/accessguard/server/internal/crypto"
	"github.com/google/uuid"
	)

func (a *App) handleDashboard(w http.ResponseWriter, r *http.Request, _ *adminCtx) {
	ctx := r.Context()
	var stats struct {
		DevicesTotal         int `json:"devices_total"`
		DevicesPending       int `json:"devices_pending"`
		DevicesOffline       int `json:"devices_offline"`
		UsersTotal           int `json:"users_total"`
		ApprovalsPending     int `json:"approvals_pending"`
		ApprovalsApproved24h int `json:"approvals_approved_24h"`
		ApprovalsDenied24h   int `json:"approvals_denied_24h"`
		AuditEvents24h       int `json:"audit_events_24h"`
	}
	_ = a.DB.QueryRow(ctx, `SELECT COUNT(*) FROM devices`).Scan(&stats.DevicesTotal)
	_ = a.DB.QueryRow(ctx, `SELECT COUNT(*) FROM devices WHERE status='pending'`).Scan(&stats.DevicesPending)
	_ = a.DB.QueryRow(ctx, `SELECT COUNT(*) FROM devices WHERE status='offline' OR (status='approved' AND (last_seen_at IS NULL OR last_seen_at < now() - interval '10 minutes'))`).Scan(&stats.DevicesOffline)
	_ = a.DB.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE status<>'deleted'`).Scan(&stats.UsersTotal)
	_ = a.DB.QueryRow(ctx, `SELECT COUNT(*) FROM approval_requests WHERE status='PENDING'`).Scan(&stats.ApprovalsPending)
	_ = a.DB.QueryRow(ctx, `SELECT COUNT(*) FROM approval_requests WHERE status='APPROVED' AND decided_at > now() - interval '24 hours'`).Scan(&stats.ApprovalsApproved24h)
	_ = a.DB.QueryRow(ctx, `SELECT COUNT(*) FROM approval_requests WHERE status='DENIED' AND decided_at > now() - interval '24 hours'`).Scan(&stats.ApprovalsDenied24h)
	_ = a.DB.QueryRow(ctx, `SELECT COUNT(*) FROM audit_events WHERE ts_utc > now() - interval '24 hours'`).Scan(&stats.AuditEvents24h)

	type hourRow struct {
		Hour     string `json:"hour"`
		Approved int    `json:"approved"`
		Denied   int    `json:"denied"`
	}
	hours := []hourRow{}
	rows, err := a.DB.Query(ctx, `
		SELECT to_char(date_trunc('hour', decided_at), 'YYYY-MM-DD"T"HH24:00:00"Z"') AS h,
		       COUNT(*) FILTER (WHERE status='APPROVED'),
		       COUNT(*) FILTER (WHERE status='DENIED')
		FROM approval_requests
		WHERE decided_at > now() - interval '24 hours'
		GROUP BY 1 ORDER BY 1`)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var hr hourRow
			_ = rows.Scan(&hr.Hour, &hr.Approved, &hr.Denied)
			hours = append(hours, hr)
		}
	}
	type stRow struct {
		Status string `json:"status"`
		Count  int    `json:"count"`
	}
	byStatus := []stRow{}
	rows2, err := a.DB.Query(ctx, `SELECT status, COUNT(*) FROM devices GROUP BY status`)
	if err == nil {
		defer rows2.Close()
		for rows2.Next() {
			var s stRow
			_ = rows2.Scan(&s.Status, &s.Count)
			byStatus = append(byStatus, s)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"devices_total":           stats.DevicesTotal,
		"devices_pending":         stats.DevicesPending,
		"devices_offline":         stats.DevicesOffline,
		"users_total":             stats.UsersTotal,
		"approvals_pending":       stats.ApprovalsPending,
		"approvals_approved_24h":  stats.ApprovalsApproved24h,
		"approvals_denied_24h":    stats.ApprovalsDenied24h,
		"audit_events_24h":        stats.AuditEvents24h,
		"approvals_by_hour":       hours,
		"devices_by_status":       byStatus,
	})
}

func (a *App) handleListDevices(w http.ResponseWriter, r *http.Request, _ *adminCtx) {
	q := r.URL.Query().Get("q")
	status := r.URL.Query().Get("status")
	sql := `SELECT id::text, name, hostname, os_family, status, agent_version, cert_fingerprint,
		last_seen_at, group_id::text, enrollment_approved_at, created_at, updated_at
		FROM devices WHERE 1=1`
	args := []any{}
	n := 0
	if status != "" {
		n++
		args = append(args, status)
		sql += ` AND status=$` + strconv.Itoa(n)
	}
	if q != "" {
		n++
		args = append(args, "%"+q+"%")
		sql += ` AND (name ILIKE $` + strconv.Itoa(n) + ` OR hostname ILIKE $` + strconv.Itoa(n) + `)`
	}
	sql += ` ORDER BY created_at DESC LIMIT 500`
	rows, err := a.DB.Query(r.Context(), sql, args...)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	items := make([]map[string]any, 0)
	for rows.Next() {
		var id, name, hostname, osFamily, status, agentVer string
		var cert, groupID *string
		var lastSeen, enrollAt *time.Time
		var created, updated time.Time
		if err := rows.Scan(&id, &name, &hostname, &osFamily, &status, &agentVer, &cert, &lastSeen, &groupID, &enrollAt, &created, &updated); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		items = append(items, map[string]any{
			"id": id, "name": name, "hostname": hostname, "os_family": osFamily, "status": status,
			"agent_version": agentVer, "cert_fingerprint": cert, "last_seen_at": lastSeen,
			"group_id": groupID, "enrollment_approved_at": enrollAt, "created_at": created, "updated_at": updated,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": len(items)})
}

func (a *App) handleCreateDevice(w http.ResponseWriter, r *http.Request, ac *adminCtx) {
	var req struct {
		Name      string `json:"name"`
		Hostname  string `json:"hostname"`
		OSFamily  string `json:"os_family"`
	}
	if err := decodeJSON(r, &req); err != nil || req.Name == "" {
		writeErr(w, http.StatusBadRequest, "name required")
		return
	}
	if req.OSFamily == "" {
		req.OSFamily = ""
	}
	id := uuid.New()
	_, err := a.DB.Exec(r.Context(), `
		INSERT INTO devices(id, name, hostname, os_family, status) VALUES($1,$2,$3,$4,'pending')`,
		id, req.Name, req.Hostname, req.OSFamily)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	_, _ = a.DB.Exec(r.Context(), `
		INSERT INTO audit_events(actor, action, object, source_ip, result)
		VALUES($1,'device.create',$2,$3,'ok')`, ac.Email, id.String(), clientIP(r))
	a.handleGetDeviceID(w, r, id.String())
}

func (a *App) handleGetDevice(w http.ResponseWriter, r *http.Request, _ *adminCtx) {
	id := r.PathValue("id")
	a.handleGetDeviceID(w, r, id)
}

func (a *App) handleGetDeviceID(w http.ResponseWriter, r *http.Request, id string) {
	var name, hostname, osFamily, status, agentVer string
	var cert, groupID *string
	var lastSeen, enrollAt *time.Time
	var created, updated time.Time
	err := a.DB.QueryRow(r.Context(), `
		SELECT id::text, name, hostname, os_family, status, agent_version, cert_fingerprint,
		last_seen_at, group_id::text, enrollment_approved_at, created_at, updated_at
		FROM devices WHERE id=$1`, id).
		Scan(&id, &name, &hostname, &osFamily, &status, &agentVer, &cert, &lastSeen, &groupID, &enrollAt, &created, &updated)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id": id, "name": name, "hostname": hostname, "os_family": osFamily, "status": status,
		"agent_version": agentVer, "cert_fingerprint": cert, "last_seen_at": lastSeen,
		"group_id": groupID, "enrollment_approved_at": enrollAt, "created_at": created, "updated_at": updated,
	})
}

func (a *App) handlePatchDevice(w http.ResponseWriter, r *http.Request, ac *adminCtx) {
	id := r.PathValue("id")
	var req map[string]any
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	allowed := map[string]string{"name": "name", "hostname": "hostname", "status": "status", "os_family": "os_family"}
	sets := []string{}
	args := []any{}
	i := 1
	for k, col := range allowed {
		if v, ok := req[k]; ok {
			sets = append(sets, col+"=$"+strconv.Itoa(i))
			args = append(args, v)
			i++
		}
	}
	if len(sets) == 0 {
		a.handleGetDeviceID(w, r, id)
		return
	}
	sets = append(sets, "updated_at=now()")
	args = append(args, id)
	sql := `UPDATE devices SET ` + strings.Join(sets, ",") + ` WHERE id=$` + strconv.Itoa(i)
	if _, err := a.DB.Exec(r.Context(), sql, args...); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	_, _ = a.DB.Exec(r.Context(), `
		INSERT INTO audit_events(actor, action, object, source_ip, result, detail)
		VALUES($1,'device.update',$2,$3,'ok',$4)`, ac.Email, id, clientIP(r), mustJSON(req))
	a.handleGetDeviceID(w, r, id)
}

func (a *App) handleEnrollmentToken(w http.ResponseWriter, r *http.Request, ac *adminCtx) {
	id := r.PathValue("id")
	token, err := crypto.RandomToken(24)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "token")
		return
	}
	var ttlMin int
	_ = a.DB.QueryRow(r.Context(), `SELECT enrollment_token_ttl_minutes FROM security_settings WHERE id=1`).Scan(&ttlMin)
	if ttlMin <= 0 {
		ttlMin = 60
	}
	exp := time.Now().UTC().Add(time.Duration(ttlMin) * time.Minute)
	_, err = a.DB.Exec(r.Context(), `
		INSERT INTO device_enrollment_tokens(device_id, token_hash, expires_at, created_by)
		VALUES($1,$2,$3,$4)`, id, crypto.SHA256Hex(token), exp, ac.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	_, _ = a.DB.Exec(r.Context(), `
		INSERT INTO audit_events(actor, action, object, source_ip, result)
		VALUES($1,'device.enrollment_token',$2,$3,'ok')`, ac.Email, id, clientIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"token": token, "expires_at": exp})
}

func (a *App) handleApproveDevice(w http.ResponseWriter, r *http.Request, ac *adminCtx) {
	id := r.PathValue("id")
	_, err := a.DB.Exec(r.Context(), `
		UPDATE devices SET status='approved', enrollment_approved_at=now(), updated_at=now()
		WHERE id=$1 AND status IN ('pending','rejected')`, id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	_, _ = a.DB.Exec(r.Context(), `
		INSERT INTO audit_events(actor, action, object, source_ip, result)
		VALUES($1,'device.approve',$2,$3,'ok')`, ac.Email, id, clientIP(r))
	a.handleGetDeviceID(w, r, id)
}

func (a *App) handleRejectDevice(w http.ResponseWriter, r *http.Request, ac *adminCtx) {
	id := r.PathValue("id")
	_, _ = a.DB.Exec(r.Context(), `UPDATE devices SET status='rejected', updated_at=now() WHERE id=$1`, id)
	_, _ = a.DB.Exec(r.Context(), `
		INSERT INTO audit_events(actor, action, object, source_ip, result)
		VALUES($1,'device.reject',$2,$3,'ok')`, ac.Email, id, clientIP(r))
	a.handleGetDeviceID(w, r, id)
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

func (a *App) handleListUsers(w http.ResponseWriter, r *http.Request, _ *adminCtx) {
	q := r.URL.Query().Get("q")
	status := r.URL.Query().Get("status")
	sql := `
		SELECT u.id::text, u.username, u.domain, u.display_name, u.email, u.telegram_chat_id, u.status,
		       s.name, u.created_at, u.updated_at
		FROM users u JOIN identity_sources s ON s.id=u.source_id WHERE u.status<>'deleted'`
	args := []any{}
	n := 0
	if status != "" {
		n++
		args = append(args, status)
		sql += ` AND u.status=$` + strconv.Itoa(n)
	}
	if q != "" {
		n++
		args = append(args, "%"+q+"%")
		sql += ` AND (u.username ILIKE $` + strconv.Itoa(n) + ` OR u.display_name ILIKE $` + strconv.Itoa(n) + `)`
	}
	sql += ` ORDER BY u.created_at DESC LIMIT 500`
	rows, err := a.DB.Query(r.Context(), sql, args...)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	items := make([]map[string]any, 0)
	for rows.Next() {
		var id, username, domain, display, status, source string
		var email, tg *string
		var created, updated time.Time
		_ = rows.Scan(&id, &username, &domain, &display, &email, &tg, &status, &source, &created, &updated)
		items = append(items, map[string]any{
			"id": id, "username": username, "domain": domain, "display_name": display,
			"email": email, "telegram_chat_id": tg, "status": status, "source_name": source,
			"created_at": created, "updated_at": updated,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": len(items)})
}

func (a *App) handleCreateUser(w http.ResponseWriter, r *http.Request, ac *adminCtx) {
	var req struct {
		Username       string `json:"username"`
		Domain         string `json:"domain"`
		DisplayName    string `json:"display_name"`
		Email          string `json:"email"`
		TelegramChatID string `json:"telegram_chat_id"`
		SourceKind     string `json:"source_kind"`
	}
	if err := decodeJSON(r, &req); err != nil || req.Username == "" {
		writeErr(w, http.StatusBadRequest, "username required")
		return
	}
	if req.SourceKind == "" {
		req.SourceKind = "local"
	}
	var sourceID uuid.UUID
	if err := a.DB.QueryRow(r.Context(), `SELECT id FROM identity_sources WHERE kind=$1 LIMIT 1`, req.SourceKind).Scan(&sourceID); err != nil {
		writeErr(w, http.StatusBadRequest, "unknown source")
		return
	}
	id := uuid.New()
	ext := req.Domain + `\` + req.Username
	if req.Domain == "" {
		ext = req.Username
	}
	_, err := a.DB.Exec(r.Context(), `
		INSERT INTO users(id, source_id, external_id, username, domain, display_name, email, telegram_chat_id)
		VALUES($1,$2,$3,$4,$5,$6, NULLIF($7,''), NULLIF($8,''))`,
		id, sourceID, ext, req.Username, req.Domain, req.DisplayName, req.Email, req.TelegramChatID)
	if err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	a.ensureTelegramPrimaryChannel(r, id.String(), req.TelegramChatID)
	_, _ = a.DB.Exec(r.Context(), `
		INSERT INTO audit_events(actor, action, object, source_ip, result)
		VALUES($1,'user.create',$2,$3,'ok')`, ac.Email, id.String(), clientIP(r))
	writeJSON(w, http.StatusOK, map[string]any{
		"id": id.String(), "username": req.Username, "domain": req.Domain,
		"display_name": req.DisplayName, "email": req.Email,
		"telegram_chat_id": req.TelegramChatID, "status": "active",
		"created_at": time.Now().UTC(), "updated_at": time.Now().UTC(),
	})
}

func (a *App) handleGetUser(w http.ResponseWriter, r *http.Request, _ *adminCtx) {
	id := r.PathValue("id")
	var username, domain, display, status, source string
	var email, tg *string
	var created, updated time.Time
	err := a.DB.QueryRow(r.Context(), `
		SELECT u.id::text, u.username, u.domain, u.display_name, u.email, u.telegram_chat_id, u.status, s.name, u.created_at, u.updated_at
		FROM users u JOIN identity_sources s ON s.id=u.source_id WHERE u.id=$1`, id).
		Scan(&id, &username, &domain, &display, &email, &tg, &status, &source, &created, &updated)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id": id, "username": username, "domain": domain, "display_name": display,
		"email": email, "telegram_chat_id": tg, "status": status, "source_name": source,
		"created_at": created, "updated_at": updated,
	})
}

func (a *App) handlePatchUser(w http.ResponseWriter, r *http.Request, ac *adminCtx) {
	id := r.PathValue("id")
	var req map[string]any
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	allowed := []string{"status", "display_name", "email", "telegram_chat_id"}
	sets := []string{}
	args := []any{}
	i := 1
	for _, k := range allowed {
		if v, ok := req[k]; ok {
			sets = append(sets, k+"=$"+strconv.Itoa(i))
			args = append(args, v)
			i++
		}
	}
	if len(sets) == 0 {
		a.handleGetUser(w, r, ac)
		return
	}
	sets = append(sets, "updated_at=now()")
	args = append(args, id)
	_, err := a.DB.Exec(r.Context(), `UPDATE users SET `+strings.Join(sets, ",")+` WHERE id=$`+strconv.Itoa(i), args...)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if v, ok := req["telegram_chat_id"]; ok {
		if s, ok := v.(string); ok {
			a.ensureTelegramPrimaryChannel(r, id, s)
		}
	}
	_, _ = a.DB.Exec(r.Context(), `
		INSERT INTO audit_events(actor, action, object, source_ip, result)
		VALUES($1,'user.update',$2,$3,'ok')`, ac.Email, id, clientIP(r))
	a.handleGetUser(w, r, ac)
}

// POST /users/{id}/notification-channels  {role: primary|fallback, provider_id, address}
func (a *App) handleSetUserChannel(w http.ResponseWriter, r *http.Request, ac *adminCtx) {
	userID := r.PathValue("id")
	var req struct {
		Role       string `json:"role"`
		ProviderID string `json:"provider_id"`
		Address    string `json:"address"`
	}
	if err := decodeJSON(r, &req); err != nil || (req.Role != "primary" && req.Role != "fallback") || req.ProviderID == "" || req.Address == "" {
		writeErr(w, http.StatusBadRequest, "role, provider_id, address required")
		return
	}
	_, err := a.DB.Exec(r.Context(), `
		INSERT INTO user_notification_channels(user_id, provider_id, role, address)
		VALUES($1,$2,$3,$4)
		ON CONFLICT (user_id, role) DO UPDATE SET provider_id=EXCLUDED.provider_id, address=EXCLUDED.address`,
		userID, req.ProviderID, req.Role, req.Address)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	_, _ = a.DB.Exec(r.Context(), `
		INSERT INTO audit_events(actor, action, object, source_ip, result, detail)
		VALUES($1,'user.channel',$2,$3,'ok',$4)`, ac.Email, userID, clientIP(r), mustJSON(req))
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (a *App) handleAuditExport(w http.ResponseWriter, r *http.Request, _ *adminCtx) {
	limit := 200
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 5000 {
			limit = n
		}
	}
	action := r.URL.Query().Get("action")
	sql := `SELECT id::text, ts_utc, actor, action, object, source_ip, result, correlation_id, detail
		FROM audit_events WHERE 1=1`
	args := []any{}
	if action != "" {
		args = append(args, action)
		sql += ` AND action=$1`
	}
	sql += ` ORDER BY ts_utc DESC LIMIT ` + strconv.Itoa(limit)
	rows, err := a.DB.Query(r.Context(), sql, args...)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	if r.URL.Query().Get("format") == "csv" {
		w.Header().Set("Content-Type", "text/csv")
		w.Header().Set("Content-Disposition", "attachment; filename=audit.csv")
		cw := csv.NewWriter(w)
		_ = cw.Write([]string{"id", "ts_utc", "actor", "action", "object", "source_ip", "result", "correlation_id"})
		for rows.Next() {
			var id, actor, action, object, ip, result, corr string
			var ts time.Time
			var detail []byte
			_ = rows.Scan(&id, &ts, &actor, &action, &object, &ip, &result, &corr, &detail)
			_ = cw.Write([]string{id, ts.UTC().Format(time.RFC3339), actor, action, object, ip, result, corr})
		}
		cw.Flush()
		return
	}
	items := make([]map[string]any, 0)
	for rows.Next() {
		var id, actor, action, object, ip, result, corr string
		var ts time.Time
		var detail []byte
		_ = rows.Scan(&id, &ts, &actor, &action, &object, &ip, &result, &corr, &detail)
		var d any
		_ = json.Unmarshal(detail, &d)
		items = append(items, map[string]any{
			"id": id, "ts_utc": ts, "actor": actor, "action": action, "object": object,
			"source_ip": ip, "result": result, "correlation_id": corr, "detail": d,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": len(items)})
}
