package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/smtp"

	"github.com/accessguard/accessguard/server/internal/crypto"
	"github.com/google/uuid"
)

// dispatchNotifications implements ADR-001 PRIMARY WITH FALLBACK.
func (a *App) dispatchNotifications(ctx context.Context, requestID uuid.UUID, userID *uuid.UUID, username, domain, authType, sourceIP string, deviceID uuid.UUID) {
	if userID == nil {
		_, _ = a.DB.Exec(ctx, `
			INSERT INTO notification_deliveries(request_id, channel_role, status, detail)
			VALUES($1,'','DeliveryFailed','no user mapping')`, requestID)
		return
	}
	type ch struct {
		role       string
		providerID uuid.UUID
		kind       string
		address    string
		configEnc  []byte
	}
	rows, err := a.DB.Query(ctx, `
		SELECT c.role, c.provider_id, p.kind, c.address, p.config_enc
		FROM user_notification_channels c
		JOIN notification_providers p ON p.id=c.provider_id
		WHERE c.user_id=$1 AND p.enabled=true
		ORDER BY CASE c.role WHEN 'primary' THEN 0 ELSE 1 END`, *userID)
	if err != nil {
		return
	}
	defer rows.Close()
	var channels []ch
	for rows.Next() {
		var c ch
		_ = rows.Scan(&c.role, &c.providerID, &c.kind, &c.address, &c.configEnc)
		channels = append(channels, c)
	}
	if len(channels) == 0 {
		_, _ = a.DB.Exec(ctx, `
			INSERT INTO notification_deliveries(request_id, channel_role, status, detail)
			VALUES($1,'','DeliveryFailed','no channels configured')`, requestID)
		return
	}

	var deviceName string
	_ = a.DB.QueryRow(ctx, `SELECT name FROM devices WHERE id=$1`, deviceID).Scan(&deviceName)

	approveTok, _ := a.createActionToken(ctx, requestID, "APPROVED")
	denyTok, _ := a.createActionToken(ctx, requestID, "DENIED")
	who := username
	if domain != "" {
		who = domain + `\` + username
	}
	var ttl int
	_ = a.DB.QueryRow(ctx, `SELECT approval_ttl_seconds FROM security_settings WHERE id=1`).Scan(&ttl)
	msg := formatTelegramLoginHTML(who, deviceName, authType, sourceIP, ttl)
	smtpMsg := fmt.Sprintf("AccessGuard: login request\nUser: %s\nDevice: %s\nType: %s\nIP: %s\nApprove token: %s\nDeny token: %s",
		who, deviceName, authType, sourceIP, approveTok, denyTok)

	send := func(c ch) string {
		plain, err := crypto.Decrypt(a.MasterKey, c.configEnc)
		if err != nil {
			return "ProviderUnavailable"
		}
		var cfg map[string]any
		_ = json.Unmarshal(plain, &cfg)
		switch c.kind {
		case "telegram":
			return sendTelegramApproval(cfg, c.address, msg, approveTok, denyTok, a.Log)
		case "smtp":
			return sendSMTP(cfg, c.address, smtpMsg)
		default:
			return "ProviderUnavailable"
		}
	}

	var primary *ch
	var fallback *ch
	for i := range channels {
		if channels[i].role == "primary" {
			primary = &channels[i]
		}
		if channels[i].role == "fallback" {
			fallback = &channels[i]
		}
	}

	try := func(c *ch) string {
		if c == nil {
			return "ProviderUnavailable"
		}
		st := send(*c)
		_, _ = a.DB.Exec(ctx, `
			INSERT INTO notification_deliveries(request_id, provider_id, channel_role, status, detail)
			VALUES($1,$2,$3,$4,'')`, requestID, c.providerID, c.role, st)
		_, _ = a.DB.Exec(ctx, `UPDATE notification_providers SET last_health=$2, last_checked_at=now() WHERE id=$1`,
			c.providerID, st)
		return st
	}

	if primary == nil {
		_ = try(fallback)
		return
	}
	st := try(primary)
	if st == "ProviderUnavailable" && fallback != nil {
		_ = try(fallback)
	}
}

func (a *App) createActionToken(ctx context.Context, requestID uuid.UUID, decision string) (string, error) {
	tok, err := crypto.RandomToken(24)
	if err != nil {
		return "", err
	}
	var ttl int
	_ = a.DB.QueryRow(ctx, `SELECT approval_ttl_seconds FROM security_settings WHERE id=1`).Scan(&ttl)
	if ttl <= 0 {
		ttl = 120
	}
	_, err = a.DB.Exec(ctx, `
		INSERT INTO approval_action_tokens(request_id, token_hash, decision, expires_at)
		VALUES($1,$2,$3, now() + make_interval(secs => $4))`,
		requestID, crypto.SHA256Hex(tok), decision, ttl)
	return tok, err
}

func sendSMTP(cfg map[string]any, to, text string) string {
	host, _ := cfg["smtp_host"].(string)
	from, _ := cfg["smtp_from"].(string)
	user, _ := cfg["smtp_user"].(string)
	pass, _ := cfg["smtp_password"].(string)
	port := 587
	switch v := cfg["smtp_port"].(type) {
	case float64:
		port = int(v)
	case int:
		port = v
	}
	if host == "" || from == "" {
		return "ProviderUnavailable"
	}
	addr := fmt.Sprintf("%s:%d", host, port)
	msg := []byte("To: " + to + "\r\nSubject: AccessGuard approval request\r\n\r\n" + text + "\r\n")
	var auth smtp.Auth
	if user != "" {
		auth = smtp.PlainAuth("", user, pass, host)
	}
	err := smtp.SendMail(addr, auth, from, []string{to}, msg)
	if err != nil {
		return "ProviderUnavailable"
	}
	return "Delivered"
}
