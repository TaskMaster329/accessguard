package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/accessguard/accessguard/server/internal/crypto"
)

type telegramChatHit struct {
	ChatID    string `json:"chat_id"`
	Username  string `json:"username,omitempty"`
	FirstName string `json:"first_name,omitempty"`
	LastName  string `json:"last_name,omitempty"`
	Text      string `json:"text,omitempty"`
	Date      int64  `json:"date,omitempty"`
}

type telegramUpdate struct {
	UpdateID int64 `json:"update_id"`
	Message  *struct {
		Date int64 `json:"date"`
		Text string `json:"text"`
		Chat struct {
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
}

func telegramHTTPClient() *http.Client {
	return &http.Client{Timeout: 12 * time.Second}
}

func fetchTelegramUpdates(token string, offset int64) ([]telegramUpdate, error) {
	url := "https://api.telegram.org/bot" + token + "/getUpdates?timeout=0&limit=50"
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
	updates, err := fetchTelegramUpdates(token, offset)
	if err != nil {
		a.Log.Warn("telegram getUpdates failed", "provider_id", providerID, "err", err)
		return nil, offset
	}
	seen := map[string]struct{}{}
	for _, u := range updates {
		if u.UpdateID+1 > nextOffset {
			nextOffset = u.UpdateID + 1
		}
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
		plain, err := crypto.Decrypt(a.MasterKey, enc)
		if err != nil {
			continue
		}
		var cfg map[string]any
		if err := json.Unmarshal(plain, &cfg); err != nil {
			continue
		}
		token, _ := cfg["bot_token"].(string)
		if token == "" {
			continue
		}
		var offset int64
		if v, ok := a.telegramOffset.Load(id); ok {
			offset = v.(int64)
		}
		_, next := a.processTelegramUpdates(id, token, offset, true)
		if next > offset {
			a.telegramOffset.Store(id, next)
		}
	}
}

func sendTelegram(cfg map[string]any, chatID, text string, log *slog.Logger) string {
	token, _ := cfg["bot_token"].(string)
	if token == "" {
		return "ProviderUnavailable"
	}
	body, _ := json.Marshal(map[string]any{"chat_id": chatID, "text": text})
	resp, err := telegramHTTPClient().Post("https://api.telegram.org/bot"+token+"/sendMessage", "application/json", bytes.NewReader(body))
	if err != nil {
		if log != nil {
			log.Warn("telegram send error", "chat_id", chatID, "err", err)
		}
		return "ProviderUnavailable"
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode >= 500 {
		if log != nil {
			log.Warn("telegram send unavailable", "chat_id", chatID, "status", resp.StatusCode, "body", strings.TrimSpace(string(respBody)))
		}
		return "ProviderUnavailable"
	}
	if resp.StatusCode >= 400 {
		if log != nil {
			log.Warn("telegram send failed", "chat_id", chatID, "status", resp.StatusCode, "body", strings.TrimSpace(string(respBody)))
		}
		return "DeliveryFailed"
	}
	return "Delivered"
}
