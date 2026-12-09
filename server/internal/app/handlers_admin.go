package app

import (
	"context"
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
		DevicesTotal         int
		DevicesPending       int
		DevicesOnline        int
		DevicesOffline       int
		UsersTotal           int
		UsersActive          int
		ApprovalsPending     int
		ApprovalsApproved24h int
		ApprovalsDenied24h   int
		AuditEvents24h       int
	}
	_ = a.DB.QueryRow(ctx, `SELECT COUNT(*) FROM devices`).Scan(&stats.DevicesTotal)
	_ = a.DB.QueryRow(ctx, `SELECT COUNT(*) FROM devices WHERE status='pending'`).Scan(&stats.DevicesPending)
	_ = a.DB.QueryRow(ctx, `
		SELECT COUNT(*) FROM devices
		WHERE status='approved' AND last_seen_at IS NOT NULL AND last_seen_at > now() - interval '10 minutes'`).Scan(&stats.DevicesOnline)
	_ = a.DB.QueryRow(ctx, `
		SELECT COUNT(*) FROM devices
		WHERE status='offline' OR (status='approved' AND (last_seen_at IS NULL OR last_seen_at < now() - interval '10 minutes'))`).Scan(&stats.DevicesOffline)
	_ = a.DB.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE status<>'deleted'`).Scan(&stats.UsersTotal)
	_ = a.DB.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE status='active'`).Scan(&stats.UsersActive)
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

	onlineDevices := a.dashboardDeviceRows(ctx, `
		SELECT id::text, name, hostname, os_family, status, agent_version, last_seen_at
		FROM devices
		WHERE status='approved' AND last_seen_at IS NOT NULL AND last_seen_at > now() - interval '10 minutes'
		ORDER BY last_seen_at DESC LIMIT 20`)
	pendingDevices := a.dashboardDeviceRows(ctx, `
		SELECT id::text, name, hostname, os_family, status, agent_version, last_seen_at
		FROM devices WHERE status='pending'
		ORDER BY created_at DESC LIMIT 20`)
	offlineDevices := a.dashboardDeviceRows(ctx, `
		SELECT id::text, name, hostname, os_family, status, agent_version, last_seen_at
		FROM devices
		WHERE status='offline' OR (status='approved' AND (last_seen_at IS NULL OR last_seen_at < now() - interval '10 minutes'))
		ORDER BY COALESCE(last_seen_at, created_at) DESC LIMIT 20`)

	pendingApprovals := []map[string]any{}
	arows, err := a.DB.Query(ctx, `
		SELECT ar.id::text, ar.status, ar.auth_type, ar.source_ip, ar.expires_at, ar.created_at,
		       d.id::text, d.name, COALESCE(u.username,''), COALESCE(u.domain,''), COALESCE(u.telegram_chat_id,'')
		FROM approval_requests ar
		JOIN devices d ON d.id = ar.device_id
		LEFT JOIN users u ON u.id = ar.user_id
		WHERE ar.status='PENDING'
		ORDER BY ar.created_at DESC LIMIT 20`)
	if err == nil {
		defer arows.Close()
		for arows.Next() {
			var id, status, authType, ip, devID, devName, username, domain, tg string
			var exp, created time.Time
			_ = arows.Scan(&id, &status, &authType, &ip, &exp, &created, &devID, &devName, &username, &domain, &tg)
			pendingApprovals = append(pendingApprovals, map[string]any{
				"id": id, "status": status, "auth_type": authType, "source_ip": ip,
				"expires_at": exp, "created_at": created,
				"device_id": devID, "device_name": devName,
				"username": username, "domain": domain, "telegram_chat_id": tg,
			})
		}
	}

	users := []map[string]any{}
	urows, err := a.DB.Query(ctx, `
		SELECT id::text, username, domain, display_name, coalesce(telegram_chat_id,''), status, updated_at
		FROM users WHERE status<>'deleted'
		ORDER BY CASE status WHEN 'active' THEN 0 ELSE 1 END, updated_at DESC
		LIMIT 30`)
	if err == nil {
		defer urows.Close()
		for urows.Next() {
			var id, username, domain, display, tg, status string
			var updated time.Time
			_ = urows.Scan(&id, &username, &domain, &display, &tg, &status, &updated)
			users = append(users, map[string]any{
				"id": id, "username": username, "domain": domain, "display_name": display,
				"telegram_chat_id": tg, "status": status, "updated_at": updated,
			})
		}
	}

	recent := []map[string]any{}
	rrows, err := a.DB.Query(ctx, `
		SELECT ar.id::text, ar.status, ar.auth_type, ar.source_ip, ar.decided_at, ar.created_at,
		       d.name, COALESCE(u.username,'')
		FROM approval_requests ar
		JOIN devices d ON d.id = ar.device_id
		LEFT JOIN users u ON u.id = ar.user_id
		WHERE ar.status IN ('APPROVED','DENIED','EXPIRED')
		ORDER BY COALESCE(ar.decided_at, ar.created_at) DESC
		LIMIT 20`)
	if err == nil {
		defer rrows.Close()
		for rrows.Next() {
			var id, status, authType, ip, devName, username string
			var decided *time.Time
			var created time.Time
			_ = rrows.Scan(&id, &status, &authType, &ip, &decided, &created, &devName, &username)
			recent = append(recent, map[string]any{
				"id": id, "status": status, "auth_type": authType, "source_ip": ip,
				"decided_at": decided, "created_at": created, "device_name": devName, "username": username,
			})
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"devices_total":           stats.DevicesTotal,
		"devices_pending":         stats.DevicesPending,
		"devices_online":          stats.DevicesOnline,
		"devices_offline":         stats.DevicesOffline,
		"users_total":             stats.UsersTotal,
		"users_active":            stats.UsersActive,
		"approvals_pending":       stats.ApprovalsPending,
		"approvals_approved_24h":  stats.ApprovalsApproved24h,
		"approvals_denied_24h":    stats.ApprovalsDenied24h,
		"audit_events_24h":        stats.AuditEvents24h,
		"approvals_by_hour":       hours,
		"devices_by_status":       byStatus,
		"online_devices":          onlineDevices,
		"pending_devices":         pendingDevices,
		"offline_devices":         offlineDevices,
		"pending_approvals":       pendingApprovals,
		"users":                   users,
		"recent_decisions":        recent,
	})
}

func (a *App) dashboardDeviceRows(ctx context.Context, sql string) []map[string]any {
	items := make([]map[string]any, 0)
	rows, err := a.DB.Query(ctx, sql)
	if err != nil {
		return items
	}
	defer rows.Close()
	for rows.Next() {
		var id, name, hostname, osFamily, status, agentVer string
		var lastSeen *time.Time
		if err := rows.Scan(&id, &name, &hostname, &osFamily, &status, &agentVer, &lastSeen); err != nil {
			continue
		}
		items = append(items, map[string]any{
			"id": id, "name": name, "hostname": hostname, "os_family": osFamily,
			"status": status, "agent_version": agentVer, "last_seen_at": lastSeen,
		})
	}
	return items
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
	var requireApproval bool
	err := a.DB.QueryRow(r.Context(), `
		SELECT id::text, name, hostname, os_family, status, agent_version, cert_fingerprint,
		last_seen_at, group_id::text, enrollment_approved_at, coalesce(require_approval,true), created_at, updated_at
		FROM devices WHERE id=$1`, id).
		Scan(&id, &name, &hostname, &osFamily, &status, &agentVer, &cert, &lastSeen, &groupID, &enrollAt, &requireApproval, &created, &updated)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}

	online := false
	if lastSeen != nil && status == "approved" && time.Since(*lastSeen) < 10*time.Minute {
		online = true
	}

	var globalRequire bool
	_ = a.DB.QueryRow(r.Context(), `SELECT coalesce(require_login_approval,true) FROM security_settings WHERE id=1`).Scan(&globalRequire)

	var approvalsTotal, approvalsPending, approvalsApproved24h, approvalsDenied24h int
	_ = a.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM approval_requests WHERE device_id=$1`, id).Scan(&approvalsTotal)
	_ = a.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM approval_requests WHERE device_id=$1 AND status='PENDING'`, id).Scan(&approvalsPending)
	_ = a.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM approval_requests WHERE device_id=$1 AND status='APPROVED' AND decided_at > now() - interval '24 hours'`, id).Scan(&approvalsApproved24h)
	_ = a.DB.QueryRow(r.Context(), `SELECT COUNT(*) FROM approval_requests WHERE device_id=$1 AND status='DENIED' AND decided_at > now() - interval '24 hours'`, id).Scan(&approvalsDenied24h)

	recent := []map[string]any{}
	rows, qerr := a.DB.Query(r.Context(), `
		SELECT id::text, status, auth_type, source_ip, username_hint, domain_hint, created_at, decided_at, expires_at
		FROM approval_requests WHERE device_id=$1
		ORDER BY created_at DESC LIMIT 15`, id)
	if qerr == nil {
		defer rows.Close()
		for rows.Next() {
			var rid, st, auth, ip, user, domain string
			var createdAt, exp time.Time
			var decided *time.Time
			_ = rows.Scan(&rid, &st, &auth, &ip, &user, &domain, &createdAt, &decided, &exp)
			recent = append(recent, map[string]any{
				"id": rid, "status": st, "auth_type": auth, "source_ip": ip,
				"username_hint": user, "domain_hint": domain,
				"created_at": createdAt, "decided_at": decided, "expires_at": exp,
			})
		}
	}

	hostUsers := []map[string]any{}
	hrows, herr := a.DB.Query(r.Context(), `
		SELECT h.local_username, h.uid, h.reported_at,
			b.user_id::text, coalesce(u.username,''), coalesce(u.domain,''), coalesce(u.display_name,''),
			coalesce(u.telegram_chat_id,''), coalesce(u.status,'')
		FROM device_host_users h
		LEFT JOIN device_user_bindings b ON b.device_id=h.device_id AND lower(b.local_username)=lower(h.local_username)
		LEFT JOIN users u ON u.id=b.user_id
		WHERE h.device_id=$1
		ORDER BY CASE WHEN lower(h.local_username) IN ('root','administrator') THEN 0 ELSE 1 END, h.local_username`, id)
	if herr == nil {
		defer hrows.Close()
		for hrows.Next() {
			var local string
			var uid *int
			var reported time.Time
			var boundID *string
			var buname, bdomain, bdisplay, btg, bstatus string
			_ = hrows.Scan(&local, &uid, &reported, &boundID, &buname, &bdomain, &bdisplay, &btg, &bstatus)
			row := map[string]any{
				"local_username": local, "uid": uid, "reported_at": reported,
			}
			if boundID != nil && *boundID != "" {
				row["bound_user"] = map[string]any{
					"id": *boundID, "username": buname, "domain": bdomain,
					"display_name": bdisplay, "telegram_chat_id": btg, "status": bstatus,
				}
			} else {
				row["bound_user"] = nil
			}
			hostUsers = append(hostUsers, row)
		}
	}

	users := []map[string]any{}
	urows, uerr := a.DB.Query(r.Context(), `
		SELECT b.local_username, u.id::text, u.username, u.domain, u.display_name, u.status, coalesce(u.telegram_chat_id,'')
		FROM device_user_bindings b JOIN users u ON u.id=b.user_id
		WHERE b.device_id=$1 ORDER BY b.local_username`, id)
	if uerr == nil {
		defer urows.Close()
		for urows.Next() {
			var local, uid, uname, domain, display, ustatus, tg string
			_ = urows.Scan(&local, &uid, &uname, &domain, &display, &ustatus, &tg)
			users = append(users, map[string]any{
				"local_username": local,
				"id": uid, "username": uname, "domain": domain, "display_name": display,
				"status": ustatus, "telegram_chat_id": tg,
			})
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"id": id, "name": name, "hostname": hostname, "os_family": osFamily, "status": status,
		"agent_version": agentVer, "cert_fingerprint": cert, "last_seen_at": lastSeen,
		"group_id": groupID, "enrollment_approved_at": enrollAt, "created_at": created, "updated_at": updated,
		"require_approval":         requireApproval,
		"global_require_approval":  globalRequire,
		"effective_require_approval": globalRequire && requireApproval,
		"online":                   online,
		"stats": map[string]any{
			"approvals_total":         approvalsTotal,
			"approvals_pending":       approvalsPending,
			"approvals_approved_24h":  approvalsApproved24h,
			"approvals_denied_24h":    approvalsDenied24h,
		},
		"recent_approvals": recent,
		"host_users":       hostUsers,
		"bound_users":      users,
	})
}

func (a *App) handleBindDeviceUser(w http.ResponseWriter, r *http.Request, ac *adminCtx) {
	id := r.PathValue("id")
	deviceID, err := uuid.Parse(id)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad id")
		return
	}
	var req struct {
		LocalUsername string `json:"local_username"`
		UserID        string `json:"user_id"`
	}
	if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.LocalUsername) == "" || req.UserID == "" {
		writeErr(w, http.StatusBadRequest, "local_username and user_id required")
		return
	}
	userID, err := uuid.Parse(req.UserID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad user_id")
		return
	}
	local := strings.TrimSpace(req.LocalUsername)
	var exists bool
	_ = a.DB.QueryRow(r.Context(), `
		SELECT EXISTS(SELECT 1 FROM devices WHERE id=$1)`, deviceID).Scan(&exists)
	if !exists {
		writeErr(w, http.StatusNotFound, "device not found")
		return
	}
	_ = a.DB.QueryRow(r.Context(), `
		SELECT EXISTS(SELECT 1 FROM users WHERE id=$1 AND status='active')`, userID).Scan(&exists)
	if !exists {
		writeErr(w, http.StatusBadRequest, "user not found or inactive")
		return
	}
	// Ensure host user row exists (manual bind before first heartbeat).
	_, _ = a.DB.Exec(r.Context(), `
		INSERT INTO device_host_users(device_id, local_username, reported_at)
		VALUES($1,$2,now())
		ON CONFLICT (device_id, local_username) DO NOTHING`, deviceID, local)
	_, err = a.DB.Exec(r.Context(), `
		INSERT INTO device_user_bindings(device_id, local_username, user_id)
		VALUES($1,$2,$3)
		ON CONFLICT (device_id, local_username) DO UPDATE SET user_id=EXCLUDED.user_id`,
		deviceID, local, userID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	_, _ = a.DB.Exec(r.Context(), `
		INSERT INTO audit_events(actor, action, object, source_ip, result, detail)
		VALUES($1,'device.bind_user',$2,$3,'ok',$4)`,
		ac.Email, deviceID.String(), clientIP(r),
		mustJSON(map[string]any{"local_username": local, "user_id": userID.String()}))
	a.handleGetDeviceID(w, r, id)
}

func (a *App) handleUnbindDeviceUser(w http.ResponseWriter, r *http.Request, ac *adminCtx) {
	id := r.PathValue("id")
	deviceID, err := uuid.Parse(id)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad id")
		return
	}
	var req struct {
		LocalUsername string `json:"local_username"`
	}
	if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.LocalUsername) == "" {
		writeErr(w, http.StatusBadRequest, "local_username required")
		return
	}
	local := strings.TrimSpace(req.LocalUsername)
	_, err = a.DB.Exec(r.Context(), `
		DELETE FROM device_user_bindings WHERE device_id=$1 AND lower(local_username)=lower($2)`,
		deviceID, local)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	_, _ = a.DB.Exec(r.Context(), `
		INSERT INTO audit_events(actor, action, object, source_ip, result, detail)
		VALUES($1,'device.unbind_user',$2,$3,'ok',$4)`,
		ac.Email, deviceID.String(), clientIP(r),
		mustJSON(map[string]any{"local_username": local}))
	a.handleGetDeviceID(w, r, id)
}

func (a *App) handlePatchDevice(w http.ResponseWriter, r *http.Request, ac *adminCtx) {
	id := r.PathValue("id")
	var req map[string]any
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	allowed := map[string]string{
		"name": "name", "hostname": "hostname", "status": "status", "os_family": "os_family",
		"require_approval": "require_approval",
	}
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

func (a *App) handleDeleteDevice(w http.ResponseWriter, r *http.Request, ac *adminCtx) {
	id := r.PathValue("id")
	// Default: queue remote uninstall (PAM rollback + package purge) before DB delete.
	purgeAgent := r.URL.Query().Get("purge_agent") != "0" && r.URL.Query().Get("purge_agent") != "false"

	var enrolled bool
	var lastSeen *time.Time
	err := a.DB.QueryRow(r.Context(), `
		SELECT coalesce(cert_fingerprint,'') <> '', last_seen_at
		FROM devices WHERE id=$1`, id).Scan(&enrolled, &lastSeen)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}

	uninstall := map[string]any{"queued": false, "acked": false, "skipped": !purgeAgent || !enrolled}
	if purgeAgent && enrolled {
		_, err = a.DB.Exec(r.Context(), `
			INSERT INTO device_commands(device_id, command, payload, status)
			VALUES($1,'uninstall','{}'::jsonb,'pending')`, id)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		uninstall["queued"] = true
		// Wait for agent heartbeat to pull the command (acked = delivered).
		// Online agents usually heartbeat within ~60s; nginx read timeout is 130s.
		wait := 95 * time.Second
		if lastSeen == nil || time.Since(*lastSeen) > 10*time.Minute {
			wait = 8 * time.Second // offline: don't block the UI long
		}
		deadline := time.Now().Add(wait)
		for time.Now().Before(deadline) {
			var st string
			qerr := a.DB.QueryRow(r.Context(), `
				SELECT status FROM device_commands
				WHERE device_id=$1 AND command='uninstall'
				ORDER BY created_at DESC LIMIT 1`, id).Scan(&st)
			if qerr == nil && st == "acked" {
				uninstall["acked"] = true
				break
			}
			select {
			case <-r.Context().Done():
				deadline = time.Now()
			case <-time.After(2 * time.Second):
			}
		}
	}

	tx, err := a.DB.Begin(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "tx")
		return
	}
	defer tx.Rollback(r.Context())

	_, _ = tx.Exec(r.Context(), `
		DELETE FROM notification_deliveries
		WHERE request_id IN (SELECT id FROM approval_requests WHERE device_id=$1)`, id)
	_, _ = tx.Exec(r.Context(), `
		DELETE FROM approval_action_tokens
		WHERE request_id IN (SELECT id FROM approval_requests WHERE device_id=$1)`, id)
	_, _ = tx.Exec(r.Context(), `
		DELETE FROM approval_decisions
		WHERE request_id IN (SELECT id FROM approval_requests WHERE device_id=$1)`, id)
	_, _ = tx.Exec(r.Context(), `DELETE FROM approval_requests WHERE device_id=$1`, id)
	_, _ = tx.Exec(r.Context(), `DELETE FROM break_glass_events WHERE device_id=$1`, id)
	tag, err := tx.Exec(r.Context(), `DELETE FROM devices WHERE id=$1`, id)
	if err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	if tag.RowsAffected() == 0 {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeErr(w, http.StatusInternalServerError, "commit")
		return
	}
	_, _ = a.DB.Exec(r.Context(), `
		INSERT INTO audit_events(actor, action, object, source_ip, result, detail)
		VALUES($1,'device.delete',$2,$3,'ok',$4)`, ac.Email, id, clientIP(r), mustJSON(uninstall))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id, "uninstall": uninstall})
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

// POST /users/{id}/telegram/test — send inline buttons, wait ≤30s for callback.
func (a *App) handleUserTelegramTest(w http.ResponseWriter, r *http.Request, ac *adminCtx) {
	userID := r.PathValue("id")
	var chatID string
	err := a.DB.QueryRow(r.Context(), `SELECT coalesce(telegram_chat_id,'') FROM users WHERE id=$1`, userID).Scan(&chatID)
	if err != nil {
		writeErr(w, http.StatusNotFound, "user not found")
		return
	}
	chatID = strings.TrimSpace(chatID)
	if chatID == "" {
		writeErr(w, http.StatusBadRequest, "telegram_chat_id empty")
		return
	}

	var providerID string
	var enc []byte
	err = a.DB.QueryRow(r.Context(), `
		SELECT id::text, config_enc FROM notification_providers
		WHERE kind='telegram' AND enabled=true ORDER BY created_at LIMIT 1`).Scan(&providerID, &enc)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "telegram provider not configured")
		return
	}
	token, err := a.telegramTokenFromEnc(enc)
	if err != nil || token == "" {
		writeErr(w, http.StatusInternalServerError, "bot_token missing")
		return
	}

	probeID, err := crypto.RandomToken(8)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "probe id")
		return
	}
	waiter := &telegramProbeWaiter{
		chatID: chatID,
		ch:     make(chan telegramProbeResult, 1),
	}
	a.telegramProbes.Store(probeID, waiter)
	defer a.telegramProbes.Delete(probeID)

	started := time.Now()
	_, st := sendTelegramProbe(token, chatID, probeID, a.Log)
	if st != "Delivered" {
		writeJSON(w, http.StatusOK, telegramProbeResult{
			OK:        false,
			Status:    "failed",
			ChatID:    chatID,
			Message:   st,
			ElapsedMs: time.Since(started).Milliseconds(),
		})
		return
	}

	res := a.waitTelegramProbe(providerID, token, probeID, 30*time.Second)
	res.ChatID = chatID
	res.ElapsedMs = time.Since(started).Milliseconds()
	if res.Status == "" {
		res.Status = "answered"
	}
	if res.Status == "timeout" {
		res.OK = false
	}

	_, _ = a.DB.Exec(r.Context(), `
		INSERT INTO audit_events(actor, action, object, source_ip, result, detail)
		VALUES($1,'user.telegram.test',$2,$3,$4,$5)`,
		ac.Email, userID, clientIP(r), res.Status, mustJSON(res))

	a.Log.Info("telegram probe",
		"user_id", userID,
		"chat_id", chatID,
		"status", res.Status,
		"action", res.Action,
		"elapsed_ms", res.ElapsedMs,
	)
	writeJSON(w, http.StatusOK, res)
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
