package agentcore

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"
)

type Config struct {
	ServerURL       string `yaml:"server_url" json:"server_url"`
	CABundle        string `yaml:"ca_bundle" json:"ca_bundle"`
	ProxyURL        string `yaml:"proxy_url" json:"proxy_url"`
	EnrollmentToken string `yaml:"enrollment_token" json:"enrollment_token"`
	DeviceID        string `yaml:"device_id" json:"device_id"`
	DeviceToken     string `yaml:"device_token" json:"device_token"`
	StateDir        string `yaml:"state_dir" json:"state_dir"`
	AgentVersion    string `yaml:"agent_version" json:"agent_version"`
	OSFamily        string `yaml:"os_family" json:"os_family"`
	InsecureTLS     bool   `yaml:"insecure_tls" json:"insecure_tls"`
	// ConfigPath is runtime-only (not persisted) — where agent.json was loaded from.
	ConfigPath string `yaml:"-" json:"-"`
}

type Client struct {
	Cfg    Config
	HTTP   *http.Client
}

func NewClient(cfg Config) (*Client, error) {
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: cfg.InsecureTLS}, //nolint:gosec
	}
	if cfg.ProxyURL != "" {
		u, err := url.Parse(cfg.ProxyURL)
		if err != nil {
			return nil, err
		}
		transport.Proxy = http.ProxyURL(u)
	}
	return &Client{
		Cfg: cfg,
		HTTP: &http.Client{
			Timeout:   130 * time.Second,
			Transport: transport,
		},
	}, nil
}

func (c *Client) Enroll(ctx context.Context, hostname string) error {
	body := map[string]string{
		"token":         c.Cfg.EnrollmentToken,
		"hostname":      hostname,
		"os_family":     c.Cfg.OSFamily,
		"agent_version": c.Cfg.AgentVersion,
	}
	var resp struct {
		DeviceID    string `json:"device_id"`
		DeviceToken string `json:"device_token"`
		Status      string `json:"status"`
	}
	if err := c.do(ctx, http.MethodPost, "/api/v1/agent/enroll", body, &resp, false); err != nil {
		return err
	}
	c.Cfg.DeviceID = resp.DeviceID
	c.Cfg.DeviceToken = resp.DeviceToken
	c.Cfg.EnrollmentToken = ""
	path := c.Cfg.ConfigPath
	if path == "" {
		path = filepath.Join(c.Cfg.StateDir, "agent.json")
	}
	return SaveConfig(path, c.Cfg)
}

type ApprovalResult struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

// RequestApproval creates an approval and waits until terminal or local timeout.
// Fail-closed: any transport/error returns DENIED-equivalent ERROR.
func (c *Client) RequestApproval(ctx context.Context, sessionID, authType, sourceIP, username, domain string) (ApprovalResult, error) {
	var created ApprovalResult
	err := c.do(ctx, http.MethodPost, "/api/v1/agent/approvals", map[string]string{
		"session_id":    sessionID,
		"auth_type":     authType,
		"source_ip":     sourceIP,
		"username":      username,
		"domain":        domain,
		"agent_version": c.Cfg.AgentVersion,
	}, &created, true)
	if err != nil {
		return ApprovalResult{Status: "ERROR"}, err
	}
	switch created.Status {
	case "APPROVED", "DENIED", "EXPIRED", "CANCELLED":
		return created, nil
	}
	deadline, ok := ctx.Deadline()
	if !ok {
		deadline = time.Now().Add(2 * time.Minute)
	}
	for time.Now().Before(deadline) {
		remaining := time.Until(deadline)
		if remaining > 25*time.Second {
			remaining = 25 * time.Second
		}
		var waited ApprovalResult
		path := fmt.Sprintf("/api/v1/agent/approvals/%s/wait?timeout=%d", created.ID, int(remaining.Seconds()))
		if err := c.do(ctx, http.MethodGet, path, nil, &waited, true); err != nil {
			return ApprovalResult{ID: created.ID, Status: "ERROR"}, err
		}
		switch waited.Status {
		case "APPROVED", "DENIED", "EXPIRED", "CANCELLED":
			return waited, nil
		}
	}
	return ApprovalResult{ID: created.ID, Status: "TIMEOUT"}, nil
}

type DeviceCommand struct {
	ID      string `json:"id"`
	Command string `json:"command"`
	Payload any    `json:"payload"`
}

type HeartbeatResult struct {
	Status       string          `json:"status"`
	DeviceStatus string          `json:"device_status"`
	Commands     []DeviceCommand `json:"commands"`
}

func (c *Client) Heartbeat(ctx context.Context) (HeartbeatResult, error) {
	users := ListLocalLogins()
	names := make([]string, 0, len(users))
	payloadUsers := make([]map[string]any, 0, len(users))
	for _, u := range users {
		names = append(names, u.Username)
		row := map[string]any{"username": u.Username}
		if u.UID != nil {
			row["uid"] = *u.UID
		}
		payloadUsers = append(payloadUsers, row)
	}
	var resp HeartbeatResult
	err := c.do(ctx, http.MethodPost, "/api/v1/agent/heartbeat", map[string]any{
		"agent_version": c.Cfg.AgentVersion,
		"status":        "ok",
		"local_users":   names,
		"host_users":    payloadUsers,
	}, &resp, true)
	return resp, err
}

func (c *Client) SyncBreakGlass(ctx context.Context, events []map[string]any) ([]string, error) {
	var resp struct {
		Acked []string `json:"acked"`
	}
	err := c.do(ctx, http.MethodPost, "/api/v1/agent/break-glass/events", map[string]any{"events": events}, &resp, true)
	return resp.Acked, err
}

func (c *Client) CheckUpdate(ctx context.Context) (map[string]any, error) {
	var resp map[string]any
	path := "/api/v1/agent/updates/check?current=" + url.QueryEscape(c.Cfg.AgentVersion)
	err := c.do(ctx, http.MethodGet, path, nil, &resp, true)
	return resp, err
}

// CheckUpdateWant returns metadata for a specific version.
func (c *Client) CheckUpdateWant(ctx context.Context, version string) (map[string]any, error) {
	var resp map[string]any
	path := "/api/v1/agent/updates/check?current=__force__&want=" + url.QueryEscape(version)
	err := c.do(ctx, http.MethodGet, path, nil, &resp, true)
	return resp, err
}

// FetchReleaseMeta returns checksum for a specific version (used by forced update).
func (c *Client) FetchReleaseMeta(ctx context.Context, version string) (checksum string, err error) {
	resp, err := c.CheckUpdateWant(ctx, version)
	if err != nil {
		return "", err
	}
	sum, _ := resp["checksum_sha256"].(string)
	ver, _ := resp["version"].(string)
	if sum == "" || (version != "" && ver != "" && ver != version) {
		return "", fmt.Errorf("release meta missing for %s", version)
	}
	return sum, nil
}

func (c *Client) DownloadUpdate(ctx context.Context, version, dest string, expectSHA string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.Cfg.ServerURL+"/api/v1/agent/updates/download/"+version, nil)
	if err != nil {
		return err
	}
	c.auth(req)
	res, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return fmt.Errorf("download status %d", res.StatusCode)
	}
	f, err := os.OpenFile(dest, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(f, h), res.Body); err != nil {
		return err
	}
	sum := hex.EncodeToString(h.Sum(nil))
	if expectSHA != "" && sum != expectSHA {
		_ = os.Remove(dest)
		return fmt.Errorf("checksum mismatch")
	}
	return nil
}

func (c *Client) auth(req *http.Request) {
	req.Header.Set("X-Device-ID", c.Cfg.DeviceID)
	req.Header.Set("X-Device-Token", c.Cfg.DeviceToken)
	req.Header.Set("X-AccessGuard-Protocol", "1")
	req.Header.Set("X-AccessGuard-Agent-Version", c.Cfg.AgentVersion)
}

func (c *Client) do(ctx context.Context, method, path string, body any, out any, authed bool) error {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.Cfg.ServerURL+path, rdr)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if authed {
		c.auth(req)
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(res.Body)
	if res.StatusCode >= 300 {
		return fmt.Errorf("http %d: %s", res.StatusCode, string(data))
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(data, out)
}
