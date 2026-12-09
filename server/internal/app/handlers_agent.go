package app

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/accessguard/accessguard/server/internal/crypto"
	"github.com/google/uuid"
)

type deviceAuth struct {
	ID     uuid.UUID
	Status string
}

func (a *App) withDevice(r *http.Request) (*deviceAuth, error) {
	idStr := r.Header.Get("X-Device-ID")
	token := r.Header.Get("X-Device-Token")
	if idStr == "" || token == "" {
		return nil, errUnauthorized
	}
	id, err := uuid.Parse(idStr)
	if err != nil {
		return nil, errUnauthorized
	}
	var status, fp string
	err = a.DB.QueryRow(r.Context(), `SELECT status, COALESCE(cert_fingerprint,'') FROM devices WHERE id=$1`, id).Scan(&status, &fp)
	if err != nil {
		return nil, errUnauthorized
	}
	if status == "revoked" || status == "disabled" || status == "rejected" {
		return nil, errUnauthorized
	}
	if fp == "" || fp != crypto.SHA256Hex(token) {
		// device token is hashed into cert_fingerprint field after enroll
		return nil, errUnauthorized
	}
	return &deviceAuth{ID: id, Status: status}, nil
}

func (a *App) handleAgentEnroll(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token       string `json:"token"`
		Hostname    string `json:"hostname"`
		OSFamily    string `json:"os_family"`
		AgentVersion string `json:"agent_version"`
	}
	if err := decodeJSON(r, &req); err != nil || req.Token == "" {
		writeErr(w, http.StatusBadRequest, "token required")
		return
	}
	tx, err := a.DB.Begin(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "tx")
		return
	}
	defer tx.Rollback(r.Context())

	var tokenID, deviceID uuid.UUID
	var exp time.Time
	var consumed *time.Time
	err = tx.QueryRow(r.Context(), `
		SELECT id, device_id, expires_at, consumed_at FROM device_enrollment_tokens
		WHERE token_hash=$1 FOR UPDATE`, crypto.SHA256Hex(req.Token)).
		Scan(&tokenID, &deviceID, &exp, &consumed)
	if err != nil {
		writeErr(w, http.StatusForbidden, "invalid enrollment token")
		return
	}
	if consumed != nil {
		writeErr(w, http.StatusForbidden, "enrollment token already used")
		return
	}
	if time.Now().After(exp) {
		writeErr(w, http.StatusForbidden, "enrollment token expired")
		return
	}
	var status string
	_ = tx.QueryRow(r.Context(), `SELECT status FROM devices WHERE id=$1 FOR UPDATE`, deviceID).Scan(&status)
	if status == "revoked" || status == "disabled" {
		writeErr(w, http.StatusForbidden, "device not eligible")
		return
	}

	deviceToken, err := crypto.RandomToken(32)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "token")
		return
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "keygen")
		return
	}
	pubDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "marshal")
		return
	}
	pubPEM := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER})
	privPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	fp := crypto.SHA256Hex(deviceToken)

	_, err = tx.Exec(r.Context(), `
		UPDATE device_enrollment_tokens SET consumed_at=now() WHERE id=$1`, tokenID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	newStatus := "pending"
	if status == "approved" {
		newStatus = "approved"
	}
	_, err = tx.Exec(r.Context(), `
		UPDATE devices SET hostname=COALESCE(NULLIF($2,''), hostname),
			os_family=COALESCE(NULLIF($3,''), os_family),
			agent_version=$4, cert_fingerprint=$5, public_key_pem=$6,
			status=$7, last_seen_at=now(), updated_at=now()
		WHERE id=$1`, deviceID, req.Hostname, req.OSFamily, req.AgentVersion, fp, string(pubPEM), newStatus)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	_, _ = tx.Exec(r.Context(), `
		INSERT INTO audit_events(actor, action, object, source_ip, result)
		VALUES($1,'device.enroll',$2,$3,'ok')`, req.Hostname, deviceID.String(), clientIP(r))
	if err := tx.Commit(r.Context()); err != nil {
		writeErr(w, http.StatusInternalServerError, "commit")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"device_id":       deviceID.String(),
		"device_token":    deviceToken,
		"private_key_pem": string(privPEM),
		"status":          newStatus,
		"message":         "awaiting admin approval if pending",
	})
}

func (a *App) handleAgentHeartbeat(w http.ResponseWriter, r *http.Request) {
	dev, err := a.withDevice(r)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var req struct {
		AgentVersion string `json:"agent_version"`
		Status       string `json:"status"`
		LocalUsers   []string `json:"local_users"`
		HostUsers    []struct {
			Username string `json:"username"`
			UID      *int   `json:"uid"`
		} `json:"host_users"`
	}
	_ = decodeJSON(r, &req)
	_, _ = a.DB.Exec(r.Context(), `
		UPDATE devices SET last_seen_at=now(), agent_version=COALESCE(NULLIF($2,''), agent_version),
			status=CASE WHEN status='approved' THEN status ELSE status END, updated_at=now()
		WHERE id=$1`, dev.ID, req.AgentVersion)
	a.syncDeviceHostUsers(r.Context(), dev.ID, req.LocalUsers, req.HostUsers)
	// pull pending commands
	rows, _ := a.DB.Query(r.Context(), `
		SELECT id::text, command, payload FROM device_commands WHERE device_id=$1 AND status='pending' ORDER BY created_at LIMIT 20`, dev.ID)
	cmds := []map[string]any{}
	if rows != nil {
		defer rows.Close()
		for rows.Next() {
			var id, cmd string
			var payload []byte
			_ = rows.Scan(&id, &cmd, &payload)
			var p any
			_ = json.Unmarshal(payload, &p)
			cmds = append(cmds, map[string]any{"id": id, "command": cmd, "payload": p})
			_, _ = a.DB.Exec(r.Context(), `UPDATE device_commands SET status='acked', acked_at=now() WHERE id=$1`, id)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "device_status": dev.Status, "commands": cmds})
}

func (a *App) syncDeviceHostUsers(ctx context.Context, deviceID uuid.UUID, localUsers []string, hostUsers []struct {
	Username string `json:"username"`
	UID      *int   `json:"uid"`
}) {
	type row struct {
		name string
		uid  *int
	}
	seen := map[string]row{}
	for _, u := range hostUsers {
		name := strings.TrimSpace(u.Username)
		if name == "" {
			continue
		}
		key := strings.ToLower(name)
		seen[key] = row{name: name, uid: u.UID}
	}
	for _, name := range localUsers {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		key := strings.ToLower(name)
		if _, ok := seen[key]; !ok {
			seen[key] = row{name: name}
		}
	}
	if len(seen) == 0 {
		return
	}
	names := make([]string, 0, len(seen))
	for _, r := range seen {
		names = append(names, r.name)
		_, _ = a.DB.Exec(ctx, `
			INSERT INTO device_host_users(device_id, local_username, uid, reported_at)
			VALUES($1,$2,$3,now())
			ON CONFLICT (device_id, local_username) DO UPDATE
			SET uid=COALESCE(EXCLUDED.uid, device_host_users.uid), reported_at=now()`,
			deviceID, r.name, r.uid)
	}
	// Drop stale host users that disappeared (keep bindings — admin can rebind).
	_, _ = a.DB.Exec(ctx, `
		DELETE FROM device_host_users
		WHERE device_id=$1 AND NOT (lower(local_username) = ANY($2::text[]))`,
		deviceID, lowerStrings(names))
}

func lowerStrings(in []string) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = strings.ToLower(s)
	}
	return out
}

func (a *App) handleAgentCreateApproval(w http.ResponseWriter, r *http.Request) {
	dev, err := a.withDevice(r)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if dev.Status != "approved" {
		writeErr(w, http.StatusForbidden, "device not approved")
		return
	}
	var req struct {
		SessionID    string `json:"session_id"`
		AuthType     string `json:"auth_type"`
		SourceIP     string `json:"source_ip"`
		Username     string `json:"username"`
		Domain       string `json:"domain"`
		AgentVersion string `json:"agent_version"`
	}
	if err := decodeJSON(r, &req); err != nil || req.SessionID == "" || req.AuthType == "" {
		writeErr(w, http.StatusBadRequest, "session_id and auth_type required")
		return
	}
	id, exp, status, err := a.CreateApproval(r.Context(), dev.ID, req.SessionID, req.AuthType, req.SourceIP, req.AgentVersion, req.Username, req.Domain)
	if err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id": id.String(), "status": status, "expires_at": exp,
	})
}

func (a *App) handleAgentWaitApproval(w http.ResponseWriter, r *http.Request) {
	dev, err := a.withDevice(r)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	id := r.PathValue("id")
	var deviceID uuid.UUID
	var status string
	var exp time.Time
	err = a.DB.QueryRow(r.Context(), `
		SELECT device_id, status, expires_at FROM approval_requests WHERE id=$1`, id).
		Scan(&deviceID, &status, &exp)
	if err != nil || deviceID != dev.ID {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	timeout := 25 * time.Second
	if v := r.URL.Query().Get("timeout"); v != "" {
		if d, err := time.ParseDuration(v + "s"); err == nil && d > 0 && d <= 120*time.Second {
			timeout = d
		}
	}
	deadline := time.Now().Add(timeout)
	ch := a.WaitChannel(id)
	for {
		if status != "PENDING" {
			writeJSON(w, http.StatusOK, map[string]any{"id": id, "status": status, "expires_at": exp})
			return
		}
		if time.Now().After(exp) {
			_ = a.Decide(r.Context(), id, "EXPIRED", "system", "ttl", "ttl")
			writeJSON(w, http.StatusOK, map[string]any{"id": id, "status": "EXPIRED", "expires_at": exp})
			return
		}
		if time.Now().After(deadline) {
			writeJSON(w, http.StatusOK, map[string]any{"id": id, "status": "PENDING", "expires_at": exp})
			return
		}
		select {
		case <-r.Context().Done():
			writeJSON(w, http.StatusOK, map[string]any{"id": id, "status": status, "expires_at": exp})
			return
		case <-ch:
		case <-time.After(time.Until(deadline)):
			writeJSON(w, http.StatusOK, map[string]any{"id": id, "status": "PENDING", "expires_at": exp})
			return
		}
		_ = a.DB.QueryRow(r.Context(), `SELECT status, expires_at FROM approval_requests WHERE id=$1`, id).Scan(&status, &exp)
	}
}

func (a *App) handleAgentBreakGlass(w http.ResponseWriter, r *http.Request) {
	dev, err := a.withDevice(r)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var req struct {
		Events []struct {
			LocalEventID string    `json:"local_event_id"`
			Username     string    `json:"username"`
			AuthType     string    `json:"auth_type"`
			Result       string    `json:"result"`
			OccurredAt   time.Time `json:"occurred_at"`
		} `json:"events"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	acked := []string{}
	for _, e := range req.Events {
		_, err := a.DB.Exec(r.Context(), `
			INSERT INTO break_glass_events(device_id, local_event_id, username, auth_type, result, occurred_at)
			VALUES($1,$2,$3,$4,$5,$6)
			ON CONFLICT (device_id, local_event_id) DO NOTHING`,
			dev.ID, e.LocalEventID, e.Username, e.AuthType, e.Result, e.OccurredAt)
		if err == nil {
			acked = append(acked, e.LocalEventID)
			_, _ = a.DB.Exec(r.Context(), `
				INSERT INTO audit_events(actor, action, object, result, detail)
				VALUES($1,'BREAK_GLASS_LOGIN',$2,'alert',$3)`,
				e.Username, dev.ID.String(), mustJSON(map[string]any{
					"local_event_id": e.LocalEventID, "auth_type": e.AuthType, "result": e.Result,
				}))
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"acked": acked})
}

func (a *App) handleAgentUpdateCheck(w http.ResponseWriter, r *http.Request) {
	dev, err := a.withDevice(r)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	a.importAgentReleaseManifests(r.Context())
	var osFamily string
	_ = a.DB.QueryRow(r.Context(), `SELECT os_family FROM devices WHERE id=$1`, dev.ID).Scan(&osFamily)
	current := r.URL.Query().Get("current")
	want := r.URL.Query().Get("want")
	var ver, sum, sig, minS, path string
	if want != "" {
		err = a.DB.QueryRow(r.Context(), `
			SELECT version, checksum_sha256, signature_b64, min_server, file_path
			FROM agent_releases WHERE os_family=$1 AND version=$2
			ORDER BY created_at DESC LIMIT 1`, osFamily, want).Scan(&ver, &sum, &sig, &minS, &path)
	} else {
		err = a.DB.QueryRow(r.Context(), `
			SELECT version, checksum_sha256, signature_b64, min_server, file_path
			FROM agent_releases WHERE os_family=$1 AND channel='stable'
			ORDER BY created_at DESC LIMIT 1`, osFamily).Scan(&ver, &sum, &sig, &minS, &path)
	}
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"update_available": false})
		return
	}
	available := want != "" || (current != "" && current != ver) || current == "" || current == "__force__"
	if current != "" && current != "__force__" && current == ver && want == "" {
		available = false
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"update_available": available,
		"version":          ver,
		"checksum_sha256":  sum,
		"signature_b64":    sig,
		"min_server":       minS,
		"file_path":        path,
	})
}

func (a *App) handleAgentUpdateDownload(w http.ResponseWriter, r *http.Request) {
	dev, err := a.withDevice(r)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	version := r.PathValue("version")
	var osFamily string
	_ = a.DB.QueryRow(r.Context(), `SELECT os_family FROM devices WHERE id=$1`, dev.ID).Scan(&osFamily)
	var path, sum string
	err = a.DB.QueryRow(r.Context(), `
		SELECT file_path, checksum_sha256 FROM agent_releases WHERE version=$1 AND os_family=$2`,
		version, osFamily).Scan(&path, &sum)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	full := path
	if !filepath.IsAbs(full) {
		full = filepath.Join(a.Cfg.DataDir, "updates", path)
	}
	f, err := os.Open(full)
	if err != nil {
		writeErr(w, http.StatusNotFound, "package missing")
		return
	}
	defer f.Close()
	h := sha256.New()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("X-Checksum-SHA256", sum)
	tee := io.TeeReader(f, h)
	_, _ = io.Copy(w, tee)
	_ = h
}
