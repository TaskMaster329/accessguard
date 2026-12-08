package app

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/accessguard/accessguard/server/internal/crypto"
	"github.com/google/uuid"
)

type adminCtx struct {
	ID       uuid.UUID
	Email    string
	CSRF     string
	Perms    map[string]bool
	Roles    []string
	SessionID uuid.UUID
}

type ctxKey int

const adminKey ctxKey = 1

func (a *App) withAdmin(r *http.Request) (*adminCtx, error) {
	c, err := r.Cookie("ag_session")
	if err != nil || c.Value == "" {
		return nil, errUnauthorized
	}
	hash := crypto.SHA256Hex(c.Value)
	var ac adminCtx
	var status string
	err = a.DB.QueryRow(r.Context(), `
		SELECT s.id, s.csrf_secret, u.id, u.email, u.status
		FROM admin_sessions s
		JOIN admin_users u ON u.id = s.admin_id
		WHERE s.token_hash=$1 AND s.revoked_at IS NULL AND s.expires_at > now()`, hash).
		Scan(&ac.SessionID, &ac.CSRF, &ac.ID, &ac.Email, &status)
	if err != nil || status != "active" {
		return nil, errUnauthorized
	}
	rows, err := a.DB.Query(r.Context(), `
		SELECT p.code, r.name
		FROM admin_role_bindings b
		JOIN roles r ON r.id = b.role_id
		JOIN role_permissions rp ON rp.role_id = r.id
		JOIN permissions p ON p.id = rp.permission_id
		WHERE b.admin_id=$1`, ac.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ac.Perms = map[string]bool{}
	roleSet := map[string]bool{}
	for rows.Next() {
		var code, role string
		if err := rows.Scan(&code, &role); err != nil {
			return nil, err
		}
		ac.Perms[code] = true
		roleSet[role] = true
	}
	for r := range roleSet {
		ac.Roles = append(ac.Roles, r)
	}
	return &ac, nil
}

func (a *App) requirePerm(ac *adminCtx, codes ...string) bool {
	if ac.Perms["admin.full"] {
		return true
	}
	for _, c := range codes {
		if ac.Perms[c] {
			return true
		}
	}
	return false
}

func (a *App) adminHandler(perm string, fn func(http.ResponseWriter, *http.Request, *adminCtx)) http.HandlerFunc {
	if perm == "" {
		return a.adminHandlerMulti(nil, fn)
	}
	return a.adminHandlerMulti([]string{perm}, fn)
}

func (a *App) adminHandlerMulti(perms []string, fn func(http.ResponseWriter, *http.Request, *adminCtx)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, err := a.withAdmin(r)
		if err != nil {
			writeErr(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if r.Header.Get("X-CSRF-Token") == "" || r.Header.Get("X-CSRF-Token") != ac.CSRF {
				writeErr(w, http.StatusForbidden, "csrf")
				return
			}
		}
		if len(perms) > 0 && !a.requirePerm(ac, perms...) {
			writeErr(w, http.StatusForbidden, "forbidden")
			return
		}
		fn(w, r.WithContext(context.WithValue(r.Context(), adminKey, ac)), ac)
	}
}

var errUnauthorized = errStr("unauthorized")

type errStr string

func (e errStr) Error() string { return string(e) }

func (a *App) handleLogin(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	if !a.allowLogin(ip) {
		writeErr(w, http.StatusTooManyRequests, "rate limited")
		return
	}
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	var id uuid.UUID
	var hash, display, status string
	var mustReset bool
	err := a.DB.QueryRow(r.Context(), `
		SELECT id, password_hash, display_name, status, must_reset_password
		FROM admin_users WHERE email=$1`, strings.TrimSpace(strings.ToLower(req.Email))).
		Scan(&id, &hash, &display, &status, &mustReset)
	if err != nil || status != "active" || !crypto.CheckPassword(hash, req.Password) {
		_, _ = a.DB.Exec(r.Context(), `
			INSERT INTO audit_events(actor, action, object, source_ip, result)
			VALUES($1,'admin.login_failed',$1,$2,'denied')`, req.Email, ip)
		writeErr(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	token, err := crypto.RandomToken(32)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "token")
		return
	}
	csrf, err := crypto.RandomToken(24)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "csrf")
		return
	}
	sid := uuid.New()
	_, err = a.DB.Exec(r.Context(), `
		INSERT INTO admin_sessions(id, admin_id, token_hash, csrf_secret, expires_at, ip, user_agent)
		VALUES($1,$2,$3,$4,$5,$6,$7)`,
		sid, id, crypto.SHA256Hex(token), csrf, time.Now().UTC().Add(12*time.Hour), ip, r.UserAgent())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "session")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     "ag_session",
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   a.Cfg.CookieSecure,
		Expires:  time.Now().Add(12 * time.Hour),
	})
	ac := &adminCtx{ID: id, Email: req.Email}
	profile, _ := a.loadAdminProfile(r.Context(), id)
	_, _ = a.DB.Exec(r.Context(), `
		INSERT INTO audit_events(actor, action, object, source_ip, result)
		VALUES($1,'admin.login',$1,$2,'ok')`, profile.Email, ip)
	_ = ac
	writeJSON(w, http.StatusOK, map[string]any{
		"csrf_token": csrf,
		"admin":      profile,
	})
}

type adminProfile struct {
	ID                 string   `json:"id"`
	Email              string   `json:"email"`
	DisplayName        string   `json:"display_name"`
	Status             string   `json:"status"`
	MustResetPassword  bool     `json:"must_reset_password"`
	Roles              []string `json:"roles"`
}

func (a *App) loadAdminProfile(ctx context.Context, id uuid.UUID) (adminProfile, error) {
	var p adminProfile
	var uid uuid.UUID
	err := a.DB.QueryRow(ctx, `
		SELECT id, email, display_name, status, must_reset_password FROM admin_users WHERE id=$1`, id).
		Scan(&uid, &p.Email, &p.DisplayName, &p.Status, &p.MustResetPassword)
	if err != nil {
		return p, err
	}
	p.ID = uid.String()
	rows, err := a.DB.Query(ctx, `
		SELECT r.name FROM admin_role_bindings b JOIN roles r ON r.id=b.role_id WHERE b.admin_id=$1`, id)
	if err != nil {
		return p, err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		_ = rows.Scan(&name)
		p.Roles = append(p.Roles, name)
	}
	if p.Roles == nil {
		p.Roles = []string{}
	}
	return p, nil
}

func (a *App) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie("ag_session"); err == nil {
		_, _ = a.DB.Exec(r.Context(), `
			UPDATE admin_sessions SET revoked_at=now() WHERE token_hash=$1`, crypto.SHA256Hex(c.Value))
	}
	http.SetCookie(w, &http.Cookie{Name: "ag_session", Value: "", Path: "/", MaxAge: -1})
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (a *App) handleMe(w http.ResponseWriter, r *http.Request, ac *adminCtx) {
	p, err := a.loadAdminProfile(r.Context(), ac.ID)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id":                  p.ID,
		"email":               p.Email,
		"display_name":        p.DisplayName,
		"status":              p.Status,
		"must_reset_password": p.MustResetPassword,
		"roles":               p.Roles,
		"csrf_token":          ac.CSRF,
	})
}

func (a *App) handleRecovery(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Code     string `json:"code"`
		NewPassword string `json:"new_password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if len(req.NewPassword) < 12 {
		writeErr(w, http.StatusBadRequest, "password too short")
		return
	}
	var adminID uuid.UUID
	err := a.DB.QueryRow(r.Context(), `SELECT id FROM admin_users WHERE email=$1`, strings.ToLower(req.Email)).Scan(&adminID)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "invalid")
		return
	}
	var codeID uuid.UUID
	err = a.DB.QueryRow(r.Context(), `
		SELECT id FROM admin_recovery_codes
		WHERE admin_id=$1 AND code_hash=$2 AND used_at IS NULL`, adminID, crypto.SHA256Hex(req.Code)).Scan(&codeID)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "invalid recovery code")
		return
	}
	hash, err := crypto.HashPassword(req.NewPassword)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "hash")
		return
	}
	tx, err := a.DB.Begin(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "tx")
		return
	}
	defer tx.Rollback(r.Context())
	_, _ = tx.Exec(r.Context(), `UPDATE admin_recovery_codes SET used_at=now() WHERE id=$1`, codeID)
	_, _ = tx.Exec(r.Context(), `UPDATE admin_users SET password_hash=$1, must_reset_password=false, updated_at=now() WHERE id=$2`, hash, adminID)
	_, _ = tx.Exec(r.Context(), `UPDATE admin_sessions SET revoked_at=now() WHERE admin_id=$1 AND revoked_at IS NULL`, adminID)
	_, _ = tx.Exec(r.Context(), `
		INSERT INTO audit_events(actor, action, object, source_ip, result)
		VALUES($1,'admin.recovery',$1,$2,'ok')`, req.Email, clientIP(r))
	if err := tx.Commit(r.Context()); err != nil {
		writeErr(w, http.StatusInternalServerError, "commit")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "password_reset"})
}

func clientIP(r *http.Request) string {
	if x := r.Header.Get("X-Forwarded-For"); x != "" {
		parts := strings.Split(x, ",")
		return strings.TrimSpace(parts[0])
	}
	host := r.RemoteAddr
	if i := strings.LastIndex(host, ":"); i > 0 {
		return host[:i]
	}
	return host
}
