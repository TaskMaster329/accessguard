package app

import (
	"context"
	"net/http"
	"time"

	"github.com/accessguard/accessguard/server/internal/crypto"
	"github.com/google/uuid"
)

func (a *App) handleListApprovals(w http.ResponseWriter, r *http.Request, _ *adminCtx) {
	status := r.URL.Query().Get("status")
	sql := `
		SELECT ar.id::text, ar.user_id::text, ar.device_id::text, d.name, ar.session_id, ar.auth_type,
		       ar.source_ip, ar.status, ar.username_hint, ar.domain_hint, ar.expires_at, ar.created_at
		FROM approval_requests ar
		JOIN devices d ON d.id = ar.device_id WHERE 1=1`
	args := []any{}
	if status != "" {
		args = append(args, status)
		sql += ` AND ar.status=$1`
	}
	sql += ` ORDER BY ar.created_at DESC LIMIT 200`
	rows, err := a.DB.Query(r.Context(), sql, args...)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	items := make([]map[string]any, 0)
	for rows.Next() {
		var id, deviceID, sessionID, authType, sourceIP, st, userHint, domainHint, deviceName string
		var userID *string
		var exp, created time.Time
		_ = rows.Scan(&id, &userID, &deviceID, &deviceName, &sessionID, &authType, &sourceIP, &st, &userHint, &domainHint, &exp, &created)
		items = append(items, map[string]any{
			"id": id, "user_id": userID, "device_id": deviceID, "device_name": deviceName,
			"session_id": sessionID, "auth_type": authType, "source_ip": sourceIP, "status": st,
			"username_hint": userHint, "domain_hint": domainHint, "expires_at": exp, "created_at": created,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": len(items)})
}

func (a *App) handleApproveApproval(w http.ResponseWriter, r *http.Request, ac *adminCtx) {
	a.adminDecide(w, r, ac, "APPROVED")
}

func (a *App) handleDenyApproval(w http.ResponseWriter, r *http.Request, ac *adminCtx) {
	a.adminDecide(w, r, ac, "DENIED")
}

func (a *App) adminDecide(w http.ResponseWriter, r *http.Request, ac *adminCtx, decision string) {
	id := r.PathValue("id")
	var req struct {
		Reason string `json:"reason"`
	}
	_ = decodeJSON(r, &req)
	if err := a.Decide(r.Context(), id, decision, "admin", ac.Email, req.Reason); err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	a.writeApproval(w, r, id)
}

func (a *App) writeApproval(w http.ResponseWriter, r *http.Request, id string) {
	var deviceID, sessionID, authType, sourceIP, st, userHint, domainHint, deviceName string
	var userID *string
	var exp, created time.Time
	err := a.DB.QueryRow(r.Context(), `
		SELECT ar.id::text, ar.user_id::text, ar.device_id::text, d.name, ar.session_id, ar.auth_type,
		       ar.source_ip, ar.status, ar.username_hint, ar.domain_hint, ar.expires_at, ar.created_at
		FROM approval_requests ar JOIN devices d ON d.id=ar.device_id WHERE ar.id=$1`, id).
		Scan(&id, &userID, &deviceID, &deviceName, &sessionID, &authType, &sourceIP, &st, &userHint, &domainHint, &exp, &created)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id": id, "user_id": userID, "device_id": deviceID, "device_name": deviceName,
		"session_id": sessionID, "auth_type": authType, "source_ip": sourceIP, "status": st,
		"username_hint": userHint, "domain_hint": domainHint, "expires_at": exp, "created_at": created,
	})
}

// Decide applies a terminal decision exactly once (idempotent conflict on second call).
func (a *App) Decide(ctx context.Context, requestID, decision, actorType, actorID, reason string) error {
	tx, err := a.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var status string
	var expires time.Time
	err = tx.QueryRow(ctx, `
		SELECT status, expires_at FROM approval_requests WHERE id=$1 FOR UPDATE`, requestID).
		Scan(&status, &expires)
	if err != nil {
		return err
	}
	if status != "PENDING" {
		return errStr("already decided")
	}
	if time.Now().UTC().After(expires.UTC()) {
		decision = "EXPIRED"
		actorType = "system"
		actorID = "ttl"
		reason = "ttl"
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO approval_decisions(request_id, decision, actor_type, actor_id, reason)
		VALUES($1,$2,$3,$4,$5)`, requestID, decision, actorType, actorID, reason)
	if err != nil {
		return errStr("decision conflict")
	}
	_, err = tx.Exec(ctx, `
		UPDATE approval_requests SET status=$2, decided_at=now(), decided_by=$3, decision_reason=$4
		WHERE id=$1`, requestID, decision, actorType+":"+actorID, reason)
	if err != nil {
		return err
	}
	_, _ = tx.Exec(ctx, `
		INSERT INTO audit_events(actor, action, object, result, detail)
		VALUES($1,'approval.decide',$2,$3,$4)`, actorID, requestID, decision, mustJSON(map[string]string{"reason": reason}))
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	metricApprovals.WithLabelValues(decision).Inc()
	a.NotifyApproval(requestID)
	return nil
}

func (a *App) CreateApproval(ctx context.Context, deviceID uuid.UUID, sessionID, authType, sourceIP, agentVersion, username, domain string) (uuid.UUID, time.Time, string, error) {
	var ttl int
	_ = a.DB.QueryRow(ctx, `SELECT approval_ttl_seconds FROM security_settings WHERE id=1`).Scan(&ttl)
	if ttl <= 0 {
		ttl = int(a.Cfg.ApprovalDefaultTTL.Seconds())
	}
	exp := time.Now().UTC().Add(time.Duration(ttl) * time.Second)
	id := uuid.New()

	var userID *uuid.UUID
	var uid uuid.UUID
	// Prefer explicit device binding: local OS user → AccessGuard user (Telegram).
	err := a.DB.QueryRow(ctx, `
		SELECT b.user_id FROM device_user_bindings b
		JOIN users u ON u.id=b.user_id
		WHERE b.device_id=$1 AND lower(b.local_username)=lower($2) AND u.status='active'
		LIMIT 1`, deviceID, username).Scan(&uid)
	if err == nil {
		userID = &uid
	} else {
		err = a.DB.QueryRow(ctx, `
			SELECT id FROM users WHERE lower(username)=lower($1) AND lower(domain)=lower($2) AND status='active' LIMIT 1`,
			username, domain).Scan(&uid)
		if err == nil {
			userID = &uid
		}
	}

	var policyID uuid.UUID
	_ = a.DB.QueryRow(ctx, `SELECT id FROM approval_policies WHERE name='default'`).Scan(&policyID)

	require := true
	_ = a.DB.QueryRow(ctx, `
		SELECT COALESCE(s.require_login_approval, true) AND COALESCE(d.require_approval, true)
		FROM devices d CROSS JOIN security_settings s
		WHERE d.id=$1 AND s.id=1`, deviceID).Scan(&require)

	status := "PENDING"
	if !require {
		status = "APPROVED"
	}

	if status == "PENDING" {
		_, err = a.DB.Exec(ctx, `
			INSERT INTO approval_requests(id, user_id, device_id, session_id, auth_type, source_ip, agent_version, policy_id, status, username_hint, domain_hint, expires_at)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,'PENDING',$9,$10,$11)`,
			id, userID, deviceID, sessionID, authType, sourceIP, agentVersion, policyID, username, domain, exp)
	} else {
		_, err = a.DB.Exec(ctx, `
			INSERT INTO approval_requests(id, user_id, device_id, session_id, auth_type, source_ip, agent_version, policy_id, status, username_hint, domain_hint, expires_at, decided_at, decided_by, decision_reason)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,'APPROVED',$9,$10,$11,now(),'system','auto:require_approval=false')`,
			id, userID, deviceID, sessionID, authType, sourceIP, agentVersion, policyID, username, domain, exp)
	}
	if err != nil {
		return uuid.Nil, time.Time{}, "", err
	}
	a.WaitChannel(id.String())
	if status == "PENDING" {
		go a.dispatchNotifications(context.Background(), id, userID, username, domain, authType, sourceIP, deviceID)
		a.Hub.Broadcast("approval", map[string]string{"id": id.String(), "status": "PENDING"})
	} else {
		_, _ = a.DB.Exec(ctx, `
			INSERT INTO approval_decisions(request_id, decision, actor_type, actor_id, reason)
			VALUES($1,'APPROVED','system','policy','auto:require_approval=false')
			ON CONFLICT (request_id) DO NOTHING`, id)
		metricApprovals.WithLabelValues("APPROVED").Inc()
		a.NotifyApproval(id.String())
		a.Hub.Broadcast("approval", map[string]string{"id": id.String(), "status": "APPROVED"})
	}
	_, _ = a.DB.Exec(ctx, `
		INSERT INTO audit_events(actor, action, object, source_ip, result, detail)
		VALUES($1,'approval.create',$2,$3,$4,$5)`, username, id.String(), sourceIP, status,
		mustJSON(map[string]any{"auth_type": authType, "device_id": deviceID.String(), "require_approval": require}))
	return id, exp, status, nil
}

func (a *App) handlePublicDecide(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Token    string `json:"token"`
		Decision string `json:"decision"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if req.Decision != "APPROVED" && req.Decision != "DENIED" {
		writeErr(w, http.StatusBadRequest, "invalid decision")
		return
	}
	var tokenID uuid.UUID
	var expected string
	var exp time.Time
	var consumed *time.Time
	err := a.DB.QueryRow(r.Context(), `
		SELECT id, decision, expires_at, consumed_at FROM approval_action_tokens
		WHERE request_id=$1 AND token_hash=$2`, id, crypto.SHA256Hex(req.Token)).
		Scan(&tokenID, &expected, &exp, &consumed)
	if err != nil || consumed != nil || time.Now().After(exp) || expected != req.Decision {
		writeErr(w, http.StatusForbidden, "invalid or expired token")
		return
	}
	tag, err := a.DB.Exec(r.Context(), `
		UPDATE approval_action_tokens SET consumed_at=now() WHERE id=$1 AND consumed_at IS NULL`, tokenID)
	if err != nil || tag.RowsAffected() == 0 {
		writeErr(w, http.StatusConflict, "token already used")
		return
	}
	if err := a.Decide(r.Context(), id, req.Decision, "user", "action_token", "notification"); err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": req.Decision})
}
