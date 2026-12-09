package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/accessguard/accessguard/server/internal/crypto"
	"github.com/google/uuid"
)

func (a *App) handleListProviders(w http.ResponseWriter, r *http.Request, _ *adminCtx) {
	rows, err := a.DB.Query(r.Context(), `
		SELECT id::text, kind, name, enabled, last_health, last_checked_at, config_enc, created_at, updated_at
		FROM notification_providers ORDER BY created_at`)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	items := make([]map[string]any, 0)
	for rows.Next() {
		var id, kind, name, health string
		var enabled bool
		var checked *time.Time
		var enc []byte
		var created, updated time.Time
		_ = rows.Scan(&id, &kind, &name, &enabled, &health, &checked, &enc, &created, &updated)
		items = append(items, map[string]any{
			"id": id, "kind": kind, "name": name, "enabled": enabled,
			"last_health": health, "last_checked_at": checked,
			"config": publicProviderConfig(kind, enc, a.MasterKey),
			"created_at": created, "updated_at": updated,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": len(items)})
}

func publicProviderConfig(kind string, enc, key []byte) map[string]any {
	out := map[string]any{}
	plain, err := crypto.Decrypt(key, enc)
	if err != nil {
		return out
	}
	var cfg map[string]any
	_ = json.Unmarshal(plain, &cfg)
	switch kind {
	case "telegram":
		if u, ok := cfg["bot_username"]; ok {
			out["bot_username"] = u
		}
		if t, ok := cfg["bot_token"].(string); ok && t != "" {
			out["has_bot_token"] = true
		}
	case "smtp":
		out["smtp_host"] = cfg["smtp_host"]
		out["smtp_port"] = cfg["smtp_port"]
		out["smtp_from"] = cfg["smtp_from"]
		out["smtp_tls"] = cfg["smtp_tls"]
		if p, ok := cfg["smtp_password"].(string); ok && p != "" {
			out["has_smtp_password"] = true
		}
	}
	return out
}

func (a *App) handleCreateProvider(w http.ResponseWriter, r *http.Request, ac *adminCtx) {
	var req struct {
		Kind    string         `json:"kind"`
		Name    string         `json:"name"`
		Enabled bool           `json:"enabled"`
		Config  map[string]any `json:"config"`
	}
	if err := decodeJSON(r, &req); err != nil || req.Name == "" || (req.Kind != "telegram" && req.Kind != "smtp") {
		writeErr(w, http.StatusBadRequest, "invalid payload")
		return
	}
	raw, _ := json.Marshal(req.Config)
	enc, err := crypto.Encrypt(a.MasterKey, raw)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "encrypt")
		return
	}
	id := uuid.New()
	_, err = a.DB.Exec(r.Context(), `
		INSERT INTO notification_providers(id, kind, name, config_enc, enabled)
		VALUES($1,$2,$3,$4,$5)`, id, req.Kind, req.Name, enc, req.Enabled)
	if err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	_, _ = a.DB.Exec(r.Context(), `
		INSERT INTO audit_events(actor, action, object, source_ip, result)
		VALUES($1,'provider.create',$2,$3,'ok')`, ac.Email, id.String(), clientIP(r))
	writeJSON(w, http.StatusOK, map[string]any{
		"id": id.String(), "kind": req.Kind, "name": req.Name, "enabled": req.Enabled,
		"last_health": "unknown", "config": publicProviderConfig(req.Kind, enc, a.MasterKey),
		"created_at": time.Now().UTC(), "updated_at": time.Now().UTC(),
	})
}

func (a *App) handlePatchProvider(w http.ResponseWriter, r *http.Request, ac *adminCtx) {
	id := r.PathValue("id")
	var req struct {
		Name    *string        `json:"name"`
		Enabled *bool          `json:"enabled"`
		Config  map[string]any `json:"config"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if req.Name != nil {
		_, _ = a.DB.Exec(r.Context(), `UPDATE notification_providers SET name=$2, updated_at=now() WHERE id=$1`, id, *req.Name)
	}
	if req.Enabled != nil {
		_, _ = a.DB.Exec(r.Context(), `UPDATE notification_providers SET enabled=$2, updated_at=now() WHERE id=$1`, id, *req.Enabled)
	}
	if req.Config != nil {
		var enc []byte
		var kind string
		_ = a.DB.QueryRow(r.Context(), `SELECT kind, config_enc FROM notification_providers WHERE id=$1`, id).Scan(&kind, &enc)
		existing := map[string]any{}
		if plain, err := crypto.Decrypt(a.MasterKey, enc); err == nil {
			_ = json.Unmarshal(plain, &existing)
		}
		for k, v := range req.Config {
			// empty secret means keep previous
			if s, ok := v.(string); ok && s == "" {
				continue
			}
			existing[k] = v
		}
		raw, _ := json.Marshal(existing)
		newEnc, err := crypto.Encrypt(a.MasterKey, raw)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "encrypt")
			return
		}
		_, _ = a.DB.Exec(r.Context(), `UPDATE notification_providers SET config_enc=$2, updated_at=now() WHERE id=$1`, id, newEnc)
	}
	_, _ = a.DB.Exec(r.Context(), `
		INSERT INTO audit_events(actor, action, object, source_ip, result)
		VALUES($1,'provider.update',$2,$3,'ok')`, ac.Email, id, clientIP(r))
	// reuse list item
	var kind, name, health string
	var enabled bool
	var checked *time.Time
	var enc []byte
	var created, updated time.Time
	_ = a.DB.QueryRow(r.Context(), `
		SELECT kind, name, enabled, last_health, last_checked_at, config_enc, created_at, updated_at
		FROM notification_providers WHERE id=$1`, id).
		Scan(&kind, &name, &enabled, &health, &checked, &enc, &created, &updated)
	writeJSON(w, http.StatusOK, map[string]any{
		"id": id, "kind": kind, "name": name, "enabled": enabled, "last_health": health,
		"last_checked_at": checked, "config": publicProviderConfig(kind, enc, a.MasterKey),
		"created_at": created, "updated_at": updated,
	})
}

func (a *App) handleTestProvider(w http.ResponseWriter, r *http.Request, ac *adminCtx) {
	id := r.PathValue("id")
	var kind string
	var enc []byte
	err := a.DB.QueryRow(r.Context(), `SELECT kind, config_enc FROM notification_providers WHERE id=$1`, id).Scan(&kind, &enc)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	plain, err := crypto.Decrypt(a.MasterKey, enc)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "message": "cannot decrypt config"})
		return
	}
	var cfg map[string]any
	_ = json.Unmarshal(plain, &cfg)
	var st string
	switch kind {
	case "telegram":
		st = sendTelegram(cfg, "0", "AccessGuard test notification", a.Log)
		if st == "DeliveryFailed" {
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": "Telegram API reachable"})
			_, _ = a.DB.Exec(r.Context(), `UPDATE notification_providers SET last_health='ok', last_checked_at=now() WHERE id=$1`, id)
			return
		}
	case "smtp":
		to, _ := cfg["smtp_from"].(string)
		st = sendSMTP(cfg, to, "AccessGuard SMTP test")
	default:
		st = "ProviderUnavailable"
	}
	ok := st == "Delivered"
	_, _ = a.DB.Exec(r.Context(), `UPDATE notification_providers SET last_health=$2, last_checked_at=now() WHERE id=$1`, id, st)
	_, _ = a.DB.Exec(r.Context(), `
		INSERT INTO audit_events(actor, action, object, source_ip, result)
		VALUES($1,'provider.test',$2,$3,$4)`, ac.Email, id, clientIP(r), st)
	writeJSON(w, http.StatusOK, map[string]any{"ok": ok, "message": st})
}

func (a *App) handleTelegramChats(w http.ResponseWriter, r *http.Request, ac *adminCtx) {
	id := r.PathValue("id")
	var kind string
	var enc []byte
	err := a.DB.QueryRow(r.Context(), `SELECT kind, config_enc FROM notification_providers WHERE id=$1`, id).Scan(&kind, &enc)
	if err != nil || kind != "telegram" {
		writeErr(w, http.StatusNotFound, "telegram provider not found")
		return
	}
	plain, err := crypto.Decrypt(a.MasterKey, enc)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "decrypt")
		return
	}
	var cfg map[string]any
	_ = json.Unmarshal(plain, &cfg)
	token, _ := cfg["bot_token"].(string)
	if token == "" {
		writeErr(w, http.StatusBadRequest, "bot_token missing")
		return
	}
	offset := a.loadTelegramOffset(r.Context(), id)
	chats, next := a.processTelegramUpdates(id, token, offset, true)
	if next > offset {
		a.saveTelegramOffset(r.Context(), id, next)
	}
	_, _ = a.DB.Exec(r.Context(), `
		INSERT INTO audit_events(actor, action, object, source_ip, result, detail)
		VALUES($1,'provider.telegram.chats',$2,$3,'ok',$4)`,
		ac.Email, id, clientIP(r), mustJSON(map[string]any{"count": len(chats)}))
	writeJSON(w, http.StatusOK, map[string]any{"items": chats, "total": len(chats)})
}

func (a *App) handleListRoles(w http.ResponseWriter, r *http.Request, _ *adminCtx) {
	rows, err := a.DB.Query(r.Context(), `SELECT id::text, name, description, is_system, created_at FROM roles ORDER BY name`)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	items := make([]map[string]any, 0)
	for rows.Next() {
		var id, name, desc string
		var sys bool
		var created time.Time
		_ = rows.Scan(&id, &name, &desc, &sys, &created)
		perms := []string{}
		pr, _ := a.DB.Query(r.Context(), `
			SELECT p.code FROM role_permissions rp JOIN permissions p ON p.id=rp.permission_id WHERE rp.role_id=$1`, id)
		if pr != nil {
			for pr.Next() {
				var c string
				_ = pr.Scan(&c)
				perms = append(perms, c)
			}
			pr.Close()
		}
		items = append(items, map[string]any{
			"id": id, "name": name, "description": desc, "is_system": sys,
			"permissions": perms, "created_at": created,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": len(items)})
}

func (a *App) handleListPermissions(w http.ResponseWriter, r *http.Request, _ *adminCtx) {
	rows, err := a.DB.Query(r.Context(), `SELECT code, description FROM permissions ORDER BY code`)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	items := make([]map[string]any, 0)
	for rows.Next() {
		var code, desc string
		_ = rows.Scan(&code, &desc)
		items = append(items, map[string]any{"code": code, "description": desc})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": len(items)})
}

func (a *App) handleCreateRole(w http.ResponseWriter, r *http.Request, ac *adminCtx) {
	var req struct {
		Name        string   `json:"name"`
		Description string   `json:"description"`
		Permissions []string `json:"permissions"`
	}
	if err := decodeJSON(r, &req); err != nil || req.Name == "" {
		writeErr(w, http.StatusBadRequest, "invalid")
		return
	}
	id := uuid.New()
	_, err := a.DB.Exec(r.Context(), `INSERT INTO roles(id, name, description) VALUES($1,$2,$3)`, id, req.Name, req.Description)
	if err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	for _, code := range req.Permissions {
		_, _ = a.DB.Exec(r.Context(), `
			INSERT INTO role_permissions(role_id, permission_id)
			SELECT $1, id FROM permissions WHERE code=$2`, id, code)
	}
	_, _ = a.DB.Exec(r.Context(), `
		INSERT INTO audit_events(actor, action, object, source_ip, result)
		VALUES($1,'role.create',$2,$3,'ok')`, ac.Email, id.String(), clientIP(r))
	writeJSON(w, http.StatusOK, map[string]any{
		"id": id.String(), "name": req.Name, "description": req.Description,
		"is_system": false, "permissions": req.Permissions, "created_at": time.Now().UTC(),
	})
}

func (a *App) handlePatchRole(w http.ResponseWriter, r *http.Request, ac *adminCtx) {
	id := r.PathValue("id")
	var sys bool
	if err := a.DB.QueryRow(r.Context(), `SELECT is_system FROM roles WHERE id=$1`, id).Scan(&sys); err != nil {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	var req struct {
		Name        *string  `json:"name"`
		Description *string  `json:"description"`
		Permissions []string `json:"permissions"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid")
		return
	}
	if !sys {
		if req.Name != nil {
			_, _ = a.DB.Exec(r.Context(), `UPDATE roles SET name=$2 WHERE id=$1`, id, *req.Name)
		}
		if req.Description != nil {
			_, _ = a.DB.Exec(r.Context(), `UPDATE roles SET description=$2 WHERE id=$1`, id, *req.Description)
		}
	}
	if req.Permissions != nil && !sys {
		_, _ = a.DB.Exec(r.Context(), `DELETE FROM role_permissions WHERE role_id=$1`, id)
		for _, code := range req.Permissions {
			_, _ = a.DB.Exec(r.Context(), `
				INSERT INTO role_permissions(role_id, permission_id)
				SELECT $1, id FROM permissions WHERE code=$2`, id, code)
		}
	}
	_, _ = a.DB.Exec(r.Context(), `
		INSERT INTO audit_events(actor, action, object, source_ip, result)
		VALUES($1,'role.update',$2,$3,'ok')`, ac.Email, id, clientIP(r))
	a.handleListRoles(w, r, ac)
}

func (a *App) handleGetSettings(w http.ResponseWriter, r *http.Request, _ *adminCtx) {
	var ttl, retries, enrollTTL, rateLimit int
	var minAgent, publicURL string
	var requireLogin bool
	var updated time.Time
	_ = a.DB.QueryRow(r.Context(), `
		SELECT approval_ttl_seconds, max_notification_retries, enrollment_token_ttl_minutes,
		       rate_limit_login_per_min, min_agent_version, coalesce(public_base_url,''),
		       coalesce(require_login_approval,true), updated_at
		FROM security_settings WHERE id=1`).
		Scan(&ttl, &retries, &enrollTTL, &rateLimit, &minAgent, &publicURL, &requireLogin, &updated)
	if strings.TrimSpace(publicURL) == "" {
		publicURL = a.Cfg.PublicBaseURL
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"approval_ttl_seconds":         ttl,
		"max_notification_retries":     retries,
		"enrollment_token_ttl_minutes": enrollTTL,
		"rate_limit_login_per_min":     rateLimit,
		"min_agent_version":            minAgent,
		"public_base_url":              strings.TrimRight(strings.TrimSpace(publicURL), "/"),
		"require_login_approval":       requireLogin,
		"updated_at":                   updated,
	})
}

func (a *App) handlePatchSettings(w http.ResponseWriter, r *http.Request, ac *adminCtx) {
	var req map[string]any
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid")
		return
	}
	fields := map[string]string{
		"approval_ttl_seconds":         "approval_ttl_seconds",
		"max_notification_retries":     "max_notification_retries",
		"enrollment_token_ttl_minutes": "enrollment_token_ttl_minutes",
		"rate_limit_login_per_min":     "rate_limit_login_per_min",
		"min_agent_version":            "min_agent_version",
		"public_base_url":              "public_base_url",
		"require_login_approval":       "require_login_approval",
	}
	for jsonKey, col := range fields {
		if v, ok := req[jsonKey]; ok {
			if jsonKey == "public_base_url" {
				if s, ok := v.(string); ok {
					v = strings.TrimRight(strings.TrimSpace(s), "/")
				}
			}
			_, _ = a.DB.Exec(r.Context(), `UPDATE security_settings SET `+col+`=$1, updated_at=now() WHERE id=1`, v)
		}
	}
	_, _ = a.DB.Exec(r.Context(), `
		INSERT INTO audit_events(actor, action, object, source_ip, result, detail)
		VALUES($1,'settings.update','security',$2,'ok',$3)`, ac.Email, clientIP(r), mustJSON(req))
	a.handleGetSettings(w, r, ac)
}

func (a *App) importAgentReleaseManifests(ctx context.Context) {
	dir := filepath.Join(a.Cfg.DataDir, "updates")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".json") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		var m struct {
			Version        string `json:"version"`
			OSFamily       string `json:"os_family"`
			ChecksumSHA256 string `json:"checksum_sha256"`
			FilePath       string `json:"file_path"`
			Channel        string `json:"channel"`
			SignatureB64   string `json:"signature_b64"`
			MinServer      string `json:"min_server"`
		}
		if json.Unmarshal(b, &m) != nil || m.Version == "" || m.OSFamily == "" || m.ChecksumSHA256 == "" || m.FilePath == "" {
			continue
		}
		if m.Channel == "" {
			m.Channel = "stable"
		}
		if m.SignatureB64 == "" {
			m.SignatureB64 = "unsigned"
		}
		if m.MinServer == "" {
			m.MinServer = "0.1.0"
		}
		bin := filepath.Join(dir, m.FilePath)
		if _, err := os.Stat(bin); err != nil {
			continue
		}
		_, _ = a.DB.Exec(ctx, `DELETE FROM agent_releases WHERE version=$1 AND os_family=$2`, m.Version, m.OSFamily)
		_, _ = a.DB.Exec(ctx, `
			INSERT INTO agent_releases(version, os_family, checksum_sha256, signature_b64, min_server, channel, file_path)
			VALUES($1,$2,$3,$4,$5,$6,$7)`,
			m.Version, m.OSFamily, m.ChecksumSHA256, m.SignatureB64, m.MinServer, m.Channel, m.FilePath)
	}
}

func (a *App) handleListReleases(w http.ResponseWriter, r *http.Request, _ *adminCtx) {
	a.importAgentReleaseManifests(r.Context())
	rows, err := a.DB.Query(r.Context(), `
		SELECT id::text, version, os_family, checksum_sha256, signature_b64, min_server, channel, file_path, created_at
		FROM agent_releases ORDER BY created_at DESC`)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	items := make([]map[string]any, 0)
	for rows.Next() {
		var id, ver, os, sum, sig, minS, ch, path string
		var created time.Time
		_ = rows.Scan(&id, &ver, &os, &sum, &sig, &minS, &ch, &path, &created)
		items = append(items, map[string]any{
			"id": id, "version": ver, "os_family": os, "checksum_sha256": sum,
			"signature_b64": sig, "min_server": minS, "channel": ch, "file_path": path, "created_at": created,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": len(items)})
}

func (a *App) handleCreateAgentRelease(w http.ResponseWriter, r *http.Request, ac *adminCtx) {
	var req struct {
		Version        string `json:"version"`
		OSFamily       string `json:"os_family"`
		ChecksumSHA256 string `json:"checksum_sha256"`
		SignatureB64   string `json:"signature_b64"`
		MinServer      string `json:"min_server"`
		Channel        string `json:"channel"`
		FilePath       string `json:"file_path"`
	}
	if err := decodeJSON(r, &req); err != nil || req.Version == "" || req.ChecksumSHA256 == "" || req.FilePath == "" {
		writeErr(w, http.StatusBadRequest, "version, checksum_sha256, file_path required")
		return
	}
	if req.OSFamily != "linux" && req.OSFamily != "windows" {
		writeErr(w, http.StatusBadRequest, "os_family must be linux|windows")
		return
	}
	if req.Channel == "" {
		req.Channel = "stable"
	}
	if req.MinServer == "" {
		req.MinServer = "0.1.0"
	}
	if req.SignatureB64 == "" {
		req.SignatureB64 = "unsigned"
	}
	full := req.FilePath
	if !filepath.IsAbs(full) {
		full = filepath.Join(a.Cfg.DataDir, "updates", req.FilePath)
	}
	if _, err := os.Stat(full); err != nil {
		writeErr(w, http.StatusBadRequest, "package file missing on server: "+full)
		return
	}
	_, _ = a.DB.Exec(r.Context(), `
		DELETE FROM agent_releases WHERE version=$1 AND os_family=$2`, req.Version, req.OSFamily)
	_, err := a.DB.Exec(r.Context(), `
		INSERT INTO agent_releases(version, os_family, checksum_sha256, signature_b64, min_server, channel, file_path)
		VALUES($1,$2,$3,$4,$5,$6,$7)`,
		req.Version, req.OSFamily, req.ChecksumSHA256, req.SignatureB64, req.MinServer, req.Channel, req.FilePath)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	_, _ = a.DB.Exec(r.Context(), `
		INSERT INTO audit_events(actor, action, object, source_ip, result, detail)
		VALUES($1,'agent_release.publish',$2,$3,'ok',$4)`,
		ac.Email, req.Version, clientIP(r), mustJSON(map[string]any{
			"os_family": req.OSFamily, "file_path": req.FilePath, "channel": req.Channel,
		}))
	a.handleListReleases(w, r, ac)
}

func (a *App) handleAgentFleet(w http.ResponseWriter, r *http.Request, _ *adminCtx) {
	// Only devices that actually ran the host agent (enroll/heartbeat), not UI draft rows.
	rows, err := a.DB.Query(r.Context(), `
		SELECT id::text, name, hostname, os_family, status, coalesce(agent_version,''), last_seen_at
		FROM devices
		WHERE status IN ('approved','pending','offline')
		  AND (
		    last_seen_at IS NOT NULL
		    OR coalesce(cert_fingerprint,'') <> ''
		  )
		ORDER BY os_family, name`)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()

	type updCmd struct {
		status  string
		target  string
		created time.Time
		acked   *time.Time
	}
	cmds := map[string]updCmd{}
	crows, _ := a.DB.Query(r.Context(), `
		SELECT DISTINCT ON (device_id)
			device_id::text, status, coalesce(payload->>'version',''), created_at, acked_at
		FROM device_commands
		WHERE command='update' AND created_at > now() - interval '2 hours'
		ORDER BY device_id, created_at DESC`)
	if crows != nil {
		defer crows.Close()
		for crows.Next() {
			var did, st, ver string
			var created time.Time
			var acked *time.Time
			if crows.Scan(&did, &st, &ver, &created, &acked) == nil {
				cmds[did] = updCmd{status: st, target: ver, created: created, acked: acked}
			}
		}
	}

	items := make([]map[string]any, 0)
	summary := map[string]int{
		"queued": 0, "delivered": 0, "applying": 0, "done": 0, "failed": 0, "active": 0, "outdated": 0,
	}
	for rows.Next() {
		var id, name, host, os, status, ver string
		var last *time.Time
		_ = rows.Scan(&id, &name, &host, &os, &status, &ver, &last)
		latest := ""
		_ = a.DB.QueryRow(r.Context(), `
			SELECT version FROM agent_releases WHERE os_family=$1 AND channel='stable'
			ORDER BY created_at DESC LIMIT 1`, os).Scan(&latest)
		outdated := latest != "" && ver != "" && ver != latest
		online := last != nil && status == "approved" && time.Since(*last) < 10*time.Minute
		if outdated {
			summary["outdated"]++
		}

		upd := map[string]any{"phase": "idle", "active": false}
		if cmd, ok := cmds[id]; ok {
			target := cmd.target
			if target == "" {
				target = latest
			}
			upd["target_version"] = target
			upd["command_status"] = cmd.status
			upd["queued_at"] = cmd.created
			if cmd.acked != nil {
				upd["acked_at"] = cmd.acked
			}
			phase := "queued"
			active := true
			switch {
			case cmd.status == "pending":
				phase = "queued"
				summary["queued"]++
			case cmd.status == "failed":
				phase = "failed"
				active = false
				summary["failed"]++
			case ver != "" && target != "" && ver == target:
				phase = "done"
				active = false
				summary["done"]++
			case cmd.acked != nil && time.Since(*cmd.acked) > 20*time.Minute && ver != target:
				phase = "failed"
				active = false
				summary["failed"]++
			case cmd.status == "acked" && (ver == "" || ver != target):
				// Just pulled vs already restarting / dpkg in progress.
				if cmd.acked != nil && time.Since(*cmd.acked) < 45*time.Second {
					phase = "delivered"
					summary["delivered"]++
				} else {
					phase = "applying"
					summary["applying"]++
				}
			default:
				phase = "delivered"
				summary["delivered"]++
			}
			upd["phase"] = phase
			upd["active"] = active
			if active {
				summary["active"]++
			}
		}

		items = append(items, map[string]any{
			"id": id, "name": name, "hostname": host, "os_family": os, "status": status,
			"agent_version": ver, "latest_version": latest, "outdated": outdated,
			"online": online, "last_seen_at": last, "update": upd,
		})
	}

	// Fleet toolbar percent: weight phases toward completion.
	activeOrRecent := summary["queued"] + summary["delivered"] + summary["applying"] + summary["done"] + summary["failed"]
	percent := 0
	phase := "idle"
	msg := ""
	if activeOrRecent > 0 {
		// done=100, applying=66, delivered=40, queued=15, failed counted as terminal
		score := summary["done"]*100 + summary["applying"]*66 + summary["delivered"]*40 + summary["queued"]*15 + summary["failed"]*100
		percent = score / activeOrRecent
		switch {
		case summary["active"] > 0 && summary["queued"] > 0 && summary["delivered"]+summary["applying"]+summary["done"] == 0:
			phase = "queued"
		case summary["active"] > 0 && summary["applying"] > 0:
			phase = "applying"
		case summary["active"] > 0 && summary["delivered"] > 0:
			phase = "delivered"
		case summary["active"] == 0 && summary["failed"] > 0 && summary["done"] == 0:
			phase = "failed"
			percent = 100
		case summary["active"] == 0:
			phase = "done"
			percent = 100
		default:
			phase = "applying"
		}
		msg = fmt.Sprintf("queued=%d delivered=%d applying=%d done=%d failed=%d",
			summary["queued"], summary["delivered"], summary["applying"], summary["done"], summary["failed"])
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"items": items, "total": len(items),
		"progress": map[string]any{
			"percent": percent, "phase": phase, "message": msg,
			"active": summary["active"], "outdated": summary["outdated"],
			"queued": summary["queued"], "delivered": summary["delivered"],
			"applying": summary["applying"], "done": summary["done"], "failed": summary["failed"],
			"done_flag": summary["active"] == 0 && activeOrRecent > 0,
		},
	})
}

func (a *App) handleAgentUpdateRollout(w http.ResponseWriter, r *http.Request, ac *adminCtx) {
	var req struct {
		OSFamily string `json:"os_family"`
		Version  string `json:"version"`
		DeviceID string `json:"device_id"`
	}
	_ = decodeJSON(r, &req)
	osFilter := req.OSFamily
	target := req.Version

	type targetDev struct {
		ID       uuid.UUID
		OSFamily string
	}
	devs := []targetDev{}
	if req.DeviceID != "" {
		id, err := uuid.Parse(req.DeviceID)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "bad device_id")
			return
		}
		var osFam, ver string
		err = a.DB.QueryRow(r.Context(), `
			SELECT os_family, coalesce(agent_version,'') FROM devices WHERE id=$1 AND status='approved'`, id).
			Scan(&osFam, &ver)
		if err != nil {
			writeErr(w, http.StatusNotFound, "device not found")
			return
		}
		devs = append(devs, targetDev{ID: id, OSFamily: osFam})
		if target == "" {
			_ = a.DB.QueryRow(r.Context(), `
				SELECT version FROM agent_releases WHERE os_family=$1 AND channel='stable'
				ORDER BY created_at DESC LIMIT 1`, osFam).Scan(&target)
		}
	} else {
		q := `SELECT id, os_family, coalesce(agent_version,'') FROM devices WHERE status='approved'`
		args := []any{}
		if osFilter != "" {
			q += ` AND os_family=$1`
			args = append(args, osFilter)
		}
		rows, err := a.DB.Query(r.Context(), q, args...)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		defer rows.Close()
		for rows.Next() {
			var id uuid.UUID
			var osFam, ver string
			_ = rows.Scan(&id, &osFam, &ver)
			latest := target
			if latest == "" {
				_ = a.DB.QueryRow(r.Context(), `
					SELECT version FROM agent_releases WHERE os_family=$1 AND channel='stable'
					ORDER BY created_at DESC LIMIT 1`, osFam).Scan(&latest)
			}
			if latest == "" || ver == latest {
				continue
			}
			devs = append(devs, targetDev{ID: id, OSFamily: osFam})
		}
	}
	queued := 0
	for _, d := range devs {
		ver := target
		if ver == "" {
			_ = a.DB.QueryRow(r.Context(), `
				SELECT version FROM agent_releases WHERE os_family=$1 AND channel='stable'
				ORDER BY created_at DESC LIMIT 1`, d.OSFamily).Scan(&ver)
		}
		if ver == "" {
			continue
		}
		_, err := a.DB.Exec(r.Context(), `
			INSERT INTO device_commands(device_id, command, payload, status)
			VALUES($1,'update',$2::jsonb,'pending')`,
			d.ID, mustJSON(map[string]any{"version": ver}))
		if err == nil {
			queued++
		}
	}
	_, _ = a.DB.Exec(r.Context(), `
		INSERT INTO audit_events(actor, action, object, source_ip, result, detail)
		VALUES($1,'agent_update.rollout','fleet',$2,'ok',$3)`,
		ac.Email, clientIP(r), mustJSON(map[string]any{"queued": queued, "os_family": osFilter, "version": target}))
	writeJSON(w, http.StatusOK, map[string]any{"queued": queued, "version": target})
}
