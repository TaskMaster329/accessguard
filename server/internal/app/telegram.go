package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/accessguard/accessguard/server/internal/crypto"
	"github.com/google/uuid"
)

type telegramChatHit struct {
	ChatID    string `json:"chat_id"`
	Username  string `json:"username,omitempty"`
	FirstName string `json:"first_name,omitempty"`
	LastName  string `json:"last_name,omitempty"`
	Text      string `json:"text,omitempty"`
	Date      int64  `json:"date,omitempty"`
}

type telegramProbeResult struct {
	OK       bool   `json:"ok"`
	Status   string `json:"status"` // delivered|answered|timeout|failed
	Action   string `json:"action,omitempty"`
	ChatID   string `json:"chat_id,omitempty"`
	Username string `json:"username,omitempty"`
	Message  string `json:"message,omitempty"`
	ElapsedMs int64 `json:"elapsed_ms"`
}

type telegramProbeWaiter struct {
	chatID string
	ch     chan telegramProbeResult
}

type telegramUpdate struct {
	UpdateID int64 `json:"update_id"`
	Message  *struct {
		MessageID int64  `json:"message_id"`
		Date      int64  `json:"date"`
		Text      string `json:"text"`
		Chat      struct {
			ID        int64  `json:"id"`
			Username  string `json:"username"`
			FirstName string `json:"first_name"`
			LastName  string `json:"last_name"`
			Type      string `json:"type"`
		} `json:"chat"`
		From *struct {
			ID        int64  `json:"id"`
			Username  string `json:"username"`
			FirstName string `json:"first_name"`
			LastName  string `json:"last_name"`
		} `json:"from"`
	} `json:"message"`
	CallbackQuery *struct {
		ID   string `json:"id"`
		Data string `json:"data"`
		From struct {
			ID        int64  `json:"id"`
			Username  string `json:"username"`
			FirstName string `json:"first_name"`
			LastName  string `json:"last_name"`
		} `json:"from"`
		Message *struct {
			MessageID int64 `json:"message_id"`
			Chat      struct {
				ID int64 `json:"id"`
			} `json:"chat"`
		} `json:"message"`
	} `json:"callback_query"`
}

func telegramHTTPClient() *http.Client {
	return &http.Client{Timeout: 35 * time.Second}
}

func fetchTelegramUpdates(token string, offset int64, timeoutSec int) ([]telegramUpdate, error) {
	if timeoutSec < 0 {
		timeoutSec = 0
	}
	url := fmt.Sprintf("https://api.telegram.org/bot%s/getUpdates?timeout=%d&limit=50", token, timeoutSec)
	if offset > 0 {
		url += "&offset=" + strconv.FormatInt(offset, 10)
	}
	resp, err := telegramHTTPClient().Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("telegram getUpdates status=%d body=%s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var parsed struct {
		OK     bool             `json:"ok"`
		Result []telegramUpdate `json:"result"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}
	if !parsed.OK {
		return nil, fmt.Errorf("telegram getUpdates not ok: %s", strings.TrimSpace(string(body)))
	}
	return parsed.Result, nil
}

func hitFromUpdate(u telegramUpdate) (telegramChatHit, bool) {
	if u.Message == nil {
		return telegramChatHit{}, false
	}
	m := u.Message
	chatID := m.Chat.ID
	username := m.Chat.Username
	first := m.Chat.FirstName
	last := m.Chat.LastName
	if m.From != nil {
		if username == "" {
			username = m.From.Username
		}
		if first == "" {
			first = m.From.FirstName
		}
		if last == "" {
			last = m.From.LastName
		}
		if chatID == 0 {
			chatID = m.From.ID
		}
	}
	if chatID == 0 {
		return telegramChatHit{}, false
	}
	return telegramChatHit{
		ChatID:    strconv.FormatInt(chatID, 10),
		Username:  username,
		FirstName: first,
		LastName:  last,
		Text:      m.Text,
		Date:      m.Date,
	}, true
}

func (a *App) processTelegramUpdates(providerID, token string, offset int64, reply bool) (chats []telegramChatHit, nextOffset int64) {
	nextOffset = offset
	updates, err := fetchTelegramUpdates(token, offset, 0)
	if err != nil {
		a.Log.Warn("telegram getUpdates failed", "provider_id", providerID, "err", err)
		return nil, offset
	}
	return a.handleTelegramUpdateBatch(providerID, token, updates, reply, offset)
}

func (a *App) handleTelegramUpdateBatch(providerID, token string, updates []telegramUpdate, reply bool, offset int64) (chats []telegramChatHit, nextOffset int64) {
	nextOffset = offset
	seen := map[string]struct{}{}
	for _, u := range updates {
		if u.UpdateID+1 > nextOffset {
			nextOffset = u.UpdateID + 1
		}
		a.routeTelegramCallback(token, u)

		hit, ok := hitFromUpdate(u)
		if !ok {
			continue
		}
		if _, dup := seen[hit.ChatID]; !dup {
			seen[hit.ChatID] = struct{}{}
			chats = append(chats, hit)
			a.Log.Info("telegram chat_id",
				"provider_id", providerID,
				"chat_id", hit.ChatID,
				"username", hit.Username,
				"first_name", hit.FirstName,
				"last_name", hit.LastName,
				"text", hit.Text,
			)
		}
		if reply && isChatIDCommand(hit.Text) {
			msg := "chat_id: " + hit.ChatID
			if st := sendTelegram(map[string]any{"bot_token": token}, hit.ChatID, msg, a.Log); st != "Delivered" {
				a.Log.Warn("telegram chat_id reply failed", "chat_id", hit.ChatID, "status", st)
			}
		}
	}
	return chats, nextOffset
}

func (a *App) routeTelegramCallback(token string, u telegramUpdate) {
	cq := u.CallbackQuery
	if cq == nil || cq.Data == "" {
		return
	}
	parts := strings.SplitN(cq.Data, ":", 3)
	if len(parts) != 3 {
		return
	}
	chatID := ""
	if cq.Message != nil {
		chatID = strconv.FormatInt(cq.Message.Chat.ID, 10)
	}
	if chatID == "" {
		chatID = strconv.FormatInt(cq.From.ID, 10)
	}

	switch parts[0] {
	case "agp":
		probeID, action := parts[1], parts[2]
		_ = answerTelegramCallback(token, cq.ID, "OK")
		if cq.Message != nil {
			text := "<b>🛡 AccessGuard</b>\n✅ Канал работает"
			if action != "ok" {
				text = "<b>🛡 AccessGuard</b>\n❌ Проверка не пройдена"
			}
			_ = editTelegramMessageHTML(token, chatID, cq.Message.MessageID, text)
		}
		if v, ok := a.telegramProbes.Load(probeID); ok {
			w := v.(*telegramProbeWaiter)
			res := telegramProbeResult{
				OK:       true,
				Status:   "answered",
				Action:   action,
				ChatID:   chatID,
				Username: cq.From.Username,
				Message:  "button:" + action,
			}
			select {
			case w.ch <- res:
			default:
			}
		}
	case "aga":
		// aga:A:<token> / aga:D:<token>
		decision := "APPROVED"
		if parts[1] == "D" {
			decision = "DENIED"
		}
		actionTok := parts[2]
		final, note, requestID := a.consumeTelegramActionToken(context.Background(), actionTok, decision)
		toast := "✅ Разрешено"
		switch final {
		case "DENIED":
			toast = "❌ Отклонено"
		case "EXPIRED":
			toast = "⌛ Истекло"
		case "":
			toast = "⚠️ " + note
		}
		_ = answerTelegramCallback(token, cq.ID, toast)
		if cq.Message != nil {
			text := formatTelegramDecisionHTML(context.Background(), a, requestID, final, note)
			_ = editTelegramMessageHTML(token, chatID, cq.Message.MessageID, text)
		}
	}
}

// consumeTelegramActionToken applies an inline-button decision.
// Returns final request status (APPROVED/DENIED/EXPIRED) on success / idempotent replay,
// or empty status + short note on hard failure.
func (a *App) consumeTelegramActionToken(ctx context.Context, rawToken, decision string) (finalStatus, note string, requestID uuid.UUID) {
	var tokenID uuid.UUID
	var exp time.Time
	var consumed *time.Time
	err := a.DB.QueryRow(ctx, `
		SELECT id, request_id, expires_at, consumed_at
		FROM approval_action_tokens
		WHERE token_hash=$1 AND decision=$2`, crypto.SHA256Hex(rawToken), decision).
		Scan(&tokenID, &requestID, &exp, &consumed)
	if err != nil {
		return "", "invalid token", uuid.Nil
	}
	statusOf := func() string {
		var st string
		_ = a.DB.QueryRow(ctx, `SELECT status FROM approval_requests WHERE id=$1`, requestID).Scan(&st)
		return st
	}
	// Idempotent: button pressed again / update replay after restart.
	if consumed != nil || time.Now().After(exp) {
		st := statusOf()
		switch st {
		case "APPROVED", "DENIED", "EXPIRED":
			return st, "", requestID
		}
		if time.Now().After(exp) {
			return "", "token expired", requestID
		}
		return "", "token already used", requestID
	}
	tag, err := a.DB.Exec(ctx, `
		UPDATE approval_action_tokens SET consumed_at=now() WHERE id=$1 AND consumed_at IS NULL`, tokenID)
	if err != nil || tag.RowsAffected() == 0 {
		st := statusOf()
		if st == "APPROVED" || st == "DENIED" || st == "EXPIRED" {
			return st, "", requestID
		}
		return "", "token already used", requestID
	}
	if err := a.Decide(ctx, requestID.String(), decision, "user", "telegram", "inline_button"); err != nil {
		st := statusOf()
		// Race with UI / second click: decision already applied — treat as success.
		if st == "APPROVED" || st == "DENIED" || st == "EXPIRED" {
			return st, "", requestID
		}
		a.Log.Warn("telegram approve decide failed", "request_id", requestID.String(), "err", err)
		return "", "decide failed", requestID
	}
	return decision, "", requestID
}

func isChatIDCommand(text string) bool {
	t := strings.TrimSpace(strings.ToLower(text))
	if t == "" {
		return false
	}
	cmd := strings.Fields(t)[0]
	cmd = strings.Split(cmd, "@")[0]
	switch cmd {
	case "/start", "/chatid", "/chat_id", "/id":
		return true
	default:
		return false
	}
}

func (a *App) pollTelegramProviders(ctx context.Context) {
	rows, err := a.DB.Query(ctx, `
		SELECT id::text, config_enc FROM notification_providers
		WHERE kind='telegram' AND enabled=true`)
	if err != nil {
		a.Log.Warn("telegram poll query", "err", err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var enc []byte
		if err := rows.Scan(&id, &enc); err != nil {
			continue
		}
		token, err := a.telegramTokenFromEnc(enc)
		if err != nil || token == "" {
			continue
		}
		// Short drain (timeout=0) — used as fallback / probe companion.
		a.drainTelegramProvider(id, token, true, 0)
	}
}

// runTelegramLongPoll blocks on getUpdates(timeout=25) so Approve/Deny feel instant.
func (a *App) runTelegramLongPoll(ctx context.Context) {
	for {
		if ctx.Err() != nil {
			return
		}
		rows, err := a.DB.Query(ctx, `
			SELECT id::text, config_enc FROM notification_providers
			WHERE kind='telegram' AND enabled=true`)
		if err != nil {
			a.Log.Warn("telegram long-poll query", "err", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(3 * time.Second):
			}
			continue
		}
		type prov struct{ id, token string }
		var list []prov
		for rows.Next() {
			var id string
			var enc []byte
			if err := rows.Scan(&id, &enc); err != nil {
				continue
			}
			tok, err := a.telegramTokenFromEnc(enc)
			if err != nil || tok == "" {
				continue
			}
			list = append(list, prov{id: id, token: tok})
		}
		rows.Close()
		if len(list) == 0 {
			select {
			case <-ctx.Done():
				return
			case <-time.After(5 * time.Second):
			}
			continue
		}
		for _, p := range list {
			if ctx.Err() != nil {
				return
			}
			a.drainTelegramProvider(p.id, p.token, true, 25)
		}
	}
}

func (a *App) loadTelegramOffset(ctx context.Context, providerID string) int64 {
	if v, ok := a.telegramOffset.Load(providerID); ok {
		return v.(int64)
	}
	var off int64
	_ = a.DB.QueryRow(ctx, `
		SELECT update_offset FROM telegram_provider_state WHERE provider_id=$1`, providerID).Scan(&off)
	if off > 0 {
		a.telegramOffset.Store(providerID, off)
	}
	return off
}

func (a *App) saveTelegramOffset(ctx context.Context, providerID string, offset int64) {
	a.telegramOffset.Store(providerID, offset)
	_, _ = a.DB.Exec(ctx, `
		INSERT INTO telegram_provider_state(provider_id, update_offset, updated_at)
		VALUES($1::uuid, $2, now())
		ON CONFLICT (provider_id) DO UPDATE
		SET update_offset=EXCLUDED.update_offset, updated_at=now()`, providerID, offset)
}

func (a *App) telegramTokenFromEnc(enc []byte) (string, error) {
	plain, err := crypto.Decrypt(a.MasterKey, enc)
	if err != nil {
		return "", err
	}
	var cfg map[string]any
	if err := json.Unmarshal(plain, &cfg); err != nil {
		return "", err
	}
	token, _ := cfg["bot_token"].(string)
	return token, nil
}

func (a *App) drainTelegramProvider(providerID, token string, reply bool, timeoutSec int) {
	a.telegramPollMu.Lock()
	defer a.telegramPollMu.Unlock()
	ctx := context.Background()
	offset := a.loadTelegramOffset(ctx, providerID)
	updates, err := fetchTelegramUpdates(token, offset, timeoutSec)
	if err != nil {
		a.Log.Warn("telegram getUpdates failed", "provider_id", providerID, "err", err)
		return
	}
	_, next := a.handleTelegramUpdateBatch(providerID, token, updates, reply, offset)
	if next > offset {
		a.saveTelegramOffset(ctx, providerID, next)
	}
}

func (a *App) waitTelegramProbe(providerID, token, probeID string, timeout time.Duration) telegramProbeResult {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		// Long-poll worker usually delivers the callback; just wait on the channel.
		if v, ok := a.telegramProbes.Load(probeID); ok {
			w := v.(*telegramProbeWaiter)
			remain := time.Until(deadline)
			if remain <= 0 {
				break
			}
			wait := 500 * time.Millisecond
			if remain < wait {
				wait = remain
			}
			select {
			case res := <-w.ch:
				return res
			case <-time.After(wait):
			}
		} else {
			time.Sleep(150 * time.Millisecond)
		}
	}
	// Last-chance short drain if long-poll is stuck.
	a.drainTelegramProvider(providerID, token, true, 0)
	if v, ok := a.telegramProbes.Load(probeID); ok {
		w := v.(*telegramProbeWaiter)
		select {
		case res := <-w.ch:
			return res
		default:
		}
	}
	return telegramProbeResult{OK: false, Status: "timeout", Message: "no response within 30s"}
}

func sendTelegram(cfg map[string]any, chatID, text string, log *slog.Logger) string {
	token, _ := cfg["bot_token"].(string)
	if token == "" {
		return "ProviderUnavailable"
	}
	return sendTelegramPayload(token, map[string]any{
		"chat_id": chatID, "text": text,
		"disable_web_page_preview": true,
	}, log)
}

// formatTelegramLoginHTML builds a rich HTML card for a login approval request.
func formatTelegramLoginHTML(who, device, authType, sourceIP string, ttlSec int) string {
	if ttlSec <= 0 {
		ttlSec = 120
	}
	ttl := fmt.Sprintf("%d сек", ttlSec)
	if ttlSec >= 60 {
		m := ttlSec / 60
		s := ttlSec % 60
		if s == 0 {
			ttl = fmt.Sprintf("%d мин", m)
		} else {
			ttl = fmt.Sprintf("%d мин %d сек", m, s)
		}
	}
	e := html.EscapeString
	return fmt.Sprintf(
		"<b>🛡 AccessGuard</b> · запрос на вход\n"+
			"━━━━━━━━━━━━━━━━\n"+
			"👤 <b>Пользователь</b>  <code>%s</code>\n"+
			"💻 <b>Устройство</b>   <code>%s</code>\n"+
			"🔐 <b>Тип</b>          <code>%s</code>\n"+
			"🌐 <b>IP</b>           <code>%s</code>\n"+
			"⏱ <b>TTL</b>          %s\n"+
			"━━━━━━━━━━━━━━━━\n"+
			"<i>Нажмите кнопку ниже</i>",
		e(who), e(device), e(authType), e(sourceIP), e(ttl),
	)
}

func formatTelegramDecisionHTML(ctx context.Context, a *App, requestID uuid.UUID, final, note string) string {
	e := html.EscapeString
	headline := "⚠️ Не удалось применить"
	if final == "APPROVED" {
		headline = "✅ Вход разрешён"
	} else if final == "DENIED" {
		headline = "❌ Вход отклонён"
	} else if final == "EXPIRED" {
		headline = "⌛ Запрос истёк"
	} else if note != "" {
		headline = "⚠️ " + e(note)
	}
	if requestID == uuid.Nil {
		return "<b>🛡 AccessGuard</b>\n" + headline
	}
	var user, domain, authType, ip, device string
	var decided *time.Time
	_ = a.DB.QueryRow(ctx, `
		SELECT coalesce(ar.username_hint,''), coalesce(ar.domain_hint,''),
		       coalesce(ar.auth_type,''), coalesce(ar.source_ip,''),
		       coalesce(d.name,''), ar.decided_at
		FROM approval_requests ar
		LEFT JOIN devices d ON d.id=ar.device_id
		WHERE ar.id=$1`, requestID).
		Scan(&user, &domain, &authType, &ip, &device, &decided)
	who := user
	if domain != "" {
		who = domain + `\` + user
	}
	when := time.Now().UTC().Format("15:04 UTC")
	if decided != nil {
		when = decided.UTC().Format("15:04 UTC")
	}
	return fmt.Sprintf(
		"<b>🛡 AccessGuard</b>\n"+
			"%s\n"+
			"━━━━━━━━━━━━━━━━\n"+
			"👤 <code>%s</code>\n"+
			"💻 <code>%s</code> · <code>%s</code>\n"+
			"🌐 <code>%s</code>\n"+
			"🕒 %s",
		headline, e(who), e(device), e(authType), e(ip), e(when),
	)
}

// sendTelegramApproval sends login request with Approve / Deny inline buttons.
// callback_data: aga:A:<token> / aga:D:<token> (≤64 bytes).
func sendTelegramApproval(cfg map[string]any, chatID, text, approveTok, denyTok string, log *slog.Logger) string {
	token, _ := cfg["bot_token"].(string)
	if token == "" {
		return "ProviderUnavailable"
	}
	payload := map[string]any{
		"chat_id":    chatID,
		"text":       text,
		"parse_mode": "HTML",
		"disable_web_page_preview": true,
		"reply_markup": map[string]any{
			"inline_keyboard": [][]map[string]string{
				{
					{"text": "✅ Разрешить", "callback_data": "aga:A:" + approveTok},
					{"text": "❌ Отклонить", "callback_data": "aga:D:" + denyTok},
				},
			},
		},
	}
	return sendTelegramPayload(token, payload, log)
}

func sendTelegramProbe(token, chatID, probeID string, log *slog.Logger) (messageID int64, status string) {
	payload := map[string]any{
		"chat_id":    chatID,
		"parse_mode": "HTML",
		"disable_web_page_preview": true,
		"text": "<b>🛡 AccessGuard</b> · проверка канала\n" +
			"━━━━━━━━━━━━━━━━\n" +
			"<i>Нажмите кнопку в течение 30 секунд</i>",
		"reply_markup": map[string]any{
			"inline_keyboard": [][]map[string]string{
				{
					{"text": "✅ OK", "callback_data": "agp:" + probeID + ":ok"},
					{"text": "❌ Fail", "callback_data": "agp:" + probeID + ":fail"},
				},
			},
		},
	}
	body, msgID, st := sendTelegramPayloadFull(token, payload, log)
	_ = body
	return msgID, st
}

func sendTelegramPayload(token string, payload map[string]any, log *slog.Logger) string {
	_, _, st := sendTelegramPayloadFull(token, payload, log)
	return st
}

func sendTelegramPayloadFull(token string, payload map[string]any, log *slog.Logger) (raw []byte, messageID int64, status string) {
	chatID, _ := payload["chat_id"].(string)
	body, _ := json.Marshal(payload)
	resp, err := telegramHTTPClient().Post("https://api.telegram.org/bot"+token+"/sendMessage", "application/json", bytes.NewReader(body))
	if err != nil {
		if log != nil {
			log.Warn("telegram send error", "chat_id", chatID, "err", err)
		}
		return nil, 0, "ProviderUnavailable"
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode >= 500 {
		if log != nil {
			log.Warn("telegram send unavailable", "chat_id", chatID, "status", resp.StatusCode, "body", strings.TrimSpace(string(respBody)))
		}
		return respBody, 0, "ProviderUnavailable"
	}
	if resp.StatusCode >= 400 {
		if log != nil {
			log.Warn("telegram send failed", "chat_id", chatID, "status", resp.StatusCode, "body", strings.TrimSpace(string(respBody)))
		}
		return respBody, 0, "DeliveryFailed"
	}
	var parsed struct {
		OK     bool `json:"ok"`
		Result struct {
			MessageID int64 `json:"message_id"`
		} `json:"result"`
	}
	_ = json.Unmarshal(respBody, &parsed)
	return respBody, parsed.Result.MessageID, "Delivered"
}

func answerTelegramCallback(token, callbackID, text string) error {
	body, _ := json.Marshal(map[string]any{
		"callback_query_id": callbackID,
		"text":              text,
		"show_alert":        false,
	})
	resp, err := telegramHTTPClient().Post("https://api.telegram.org/bot"+token+"/answerCallbackQuery", "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return nil
}

func editTelegramMessage(token, chatID string, messageID int64, text string) error {
	return editTelegramMessageHTML(token, chatID, messageID, html.EscapeString(text))
}

func editTelegramMessageHTML(token, chatID string, messageID int64, text string) error {
	body, _ := json.Marshal(map[string]any{
		"chat_id":    chatID,
		"message_id": messageID,
		"text":       text,
		"parse_mode": "HTML",
		"disable_web_page_preview": true,
		"reply_markup": map[string]any{
			"inline_keyboard": []any{},
		},
	})
	resp, err := telegramHTTPClient().Post("https://api.telegram.org/bot"+token+"/editMessageText", "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return nil
}
