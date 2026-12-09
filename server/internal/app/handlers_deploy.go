package app

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/accessguard/accessguard/server/internal/crypto"
	"github.com/google/uuid"
)

func (a *App) publicBaseURL(ctx context.Context) string {
	var url string
	_ = a.DB.QueryRow(ctx, `SELECT coalesce(public_base_url,'') FROM security_settings WHERE id=1`).Scan(&url)
	url = strings.TrimRight(strings.TrimSpace(url), "/")
	if url != "" {
		return url
	}
	return strings.TrimRight(strings.TrimSpace(a.Cfg.PublicBaseURL), "/")
}

func (a *App) handleDeployInfo(w http.ResponseWriter, r *http.Request, _ *adminCtx) {
	repo := a.Cfg.GitHubRepo
	if repo == "" {
		repo = "TaskMaster329/accessguard"
	}
	rawBase := "https://raw.githubusercontent.com/" + repo + "/main"
	ver, debURL := a.latestLinuxAgentDeb(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"public_base_url":     a.publicBaseURL(r.Context()),
		"insecure_tls_hint":   a.Cfg.InsecureTLSHint,
		"github_repo":         repo,
		"linux_install_url":   rawBase + "/scripts/install-agent-linux.sh",
		"linux_deb_url":       debURL,
		"linux_agent_version": ver,
		"windows_install_url": rawBase + "/scripts/install-agent-windows.ps1",
		"docs_linux":          "https://github.com/" + repo + "/blob/main/docs/linux-agent.md",
		"docs_rollout":        "https://github.com/" + repo + "/blob/main/docs/rollout.md",
	})
}

func (a *App) latestLinuxAgentDeb(ctx context.Context) (version, debURL string) {
	repo := a.githubRepo()
	var ver string
	_ = a.DB.QueryRow(ctx, `
		SELECT version FROM agent_releases
		WHERE os_family='linux' AND channel='stable'
		ORDER BY created_at DESC LIMIT 1`).Scan(&ver)
	if ver == "" {
		ver = strings.TrimSpace(a.Cfg.AppVersion)
	}
	if ver == "" || ver == "0.1.0" {
		ver = "0.1.19"
	}
	debURL = fmt.Sprintf(
		"https://github.com/%s/releases/download/v%s/accessguard-agent_%s_amd64.deb",
		repo, ver, ver,
	)
	return ver, debURL
}

// POST /devices/deploy
// Creates device + enrollment token and returns ready-to-run install commands (Wazuh-style).
func (a *App) handleDeployDevice(w http.ResponseWriter, r *http.Request, ac *adminCtx) {
	var req struct {
		Name     string `json:"name"`
		Hostname string `json:"hostname"`
		OSFamily string `json:"os_family"` // windows|linux
		Method   string `json:"method"`    // server|manual
	}
	if err := decodeJSON(r, &req); err != nil || req.Name == "" {
		writeErr(w, http.StatusBadRequest, "name required")
		return
	}
	if req.OSFamily != "windows" && req.OSFamily != "linux" {
		writeErr(w, http.StatusBadRequest, "os_family must be windows or linux")
		return
	}
	if req.Method == "" {
		req.Method = "server"
	}
	if req.Method != "server" && req.Method != "manual" {
		writeErr(w, http.StatusBadRequest, "method must be server or manual")
		return
	}

	id := uuid.New()
	_, err := a.DB.Exec(r.Context(), `
		INSERT INTO devices(id, name, hostname, os_family, status) VALUES($1,$2,$3,$4,'pending')`,
		id, req.Name, req.Hostname, req.OSFamily)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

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
		INSERT INTO audit_events(actor, action, object, source_ip, result, detail)
		VALUES($1,'device.deploy',$2,$3,'ok',$4)`, ac.Email, id.String(), clientIP(r),
		mustJSON(map[string]string{"method": req.Method, "os": req.OSFamily}))

	cmds := a.buildInstallCommands(r.Context(), req.OSFamily, req.Method, token)
	writeJSON(w, http.StatusOK, map[string]any{
		"device": map[string]any{
			"id": id.String(), "name": req.Name, "hostname": req.Hostname,
			"os_family": req.OSFamily, "status": "pending",
			"created_at": time.Now().UTC(), "updated_at": time.Now().UTC(),
		},
		"enrollment": map[string]any{
			"token":      token,
			"expires_at": exp,
		},
		"method":     req.Method,
		"commands":   cmds,
		"next_steps": []string{},
	})
}

func (a *App) buildInstallCommands(ctx context.Context, osFamily, method, token string) map[string]string {
	repo := a.githubRepo()
	raw := "https://raw.githubusercontent.com/" + repo + "/main"
	server := a.publicBaseURL(ctx)
	insecure := "0"
	if a.Cfg.InsecureTLSHint {
		insecure = "1"
	}
	agentVer, debURL := a.latestLinuxAgentDeb(ctx)

	out := map[string]string{}
	switch osFamily {
	case "linux":
		// Install via .deb from GitHub Releases (no local go build).
		if method == "server" {
			out["one_liner"] = fmt.Sprintf(
				"curl -fsSL '%s' -o /tmp/accessguard-agent.deb && sudo AG_DEB_FILE=/tmp/accessguard-agent.deb AG_VERSION='%s' AG_SERVER_URL='%s' AG_ENROLLMENT_TOKEN='%s' AG_INSECURE_TLS='%s' bash <(curl -fsSL %s/scripts/install-agent-linux.sh)",
				debURL, agentVer, server, token, insecure, raw,
			)
			out["download_then_run"] = fmt.Sprintf(
				"curl -fsSL '%s' -o /tmp/accessguard-agent.deb && curl -fsSL %s/scripts/install-agent-linux.sh -o /tmp/ag-install.sh && sudo AG_DEB_FILE=/tmp/accessguard-agent.deb AG_VERSION='%s' AG_SERVER_URL='%s' AG_ENROLLMENT_TOKEN='%s' AG_INSECURE_TLS='%s' bash /tmp/ag-install.sh",
				debURL, raw, agentVer, server, token, insecure,
			)
			out["deb_url"] = debURL
			out["dpkg_only"] = fmt.Sprintf(
				"curl -fsSL '%s' -o /tmp/accessguard-agent.deb && sudo dpkg -i /tmp/accessguard-agent.deb",
				debURL,
			)
		} else {
			out["one_liner"] = fmt.Sprintf(
				"curl -fsSL '%s' -o /tmp/accessguard-agent.deb && sudo AG_DEB_FILE=/tmp/accessguard-agent.deb AG_VERSION='%s' AG_SERVER_URL='https://YOUR_SERVER' AG_ENROLLMENT_TOKEN='%s' AG_INSECURE_TLS='%s' bash <(curl -fsSL %s/scripts/install-agent-linux.sh)",
				debURL, agentVer, token, insecure, raw,
			)
			out["enroll_only"] = fmt.Sprintf(
				"sudo /usr/bin/accessguard-agent -config /etc/accessguard/agent.json -enroll\n# put token into agent.json enrollment_token first: %s",
				token,
			)
			out["deb_url"] = debURL
		}
		out["approve_hint"] = "After enroll: Admin UI → Devices → Approve"
	case "windows":
		psURL := raw + "/scripts/install-agent-windows.ps1"
		if method == "server" {
			out["one_liner"] = fmt.Sprintf(
				"powershell -NoProfile -ExecutionPolicy Bypass -Command \"irm '%s' | iex\" -Args \"-ServerUrl '%s' -EnrollmentToken '%s' -InsecureTLS:$%s\"",
				psURL, server, token, boolStr(a.Cfg.InsecureTLSHint),
			)
			out["download_then_run"] = fmt.Sprintf(
				"powershell -NoProfile -ExecutionPolicy Bypass -File .\\install-agent-windows.ps1 -ServerUrl '%s' -EnrollmentToken '%s' -InsecureTLS:$%s",
				server, token, boolStr(a.Cfg.InsecureTLSHint),
			)
			out["powershell"] = fmt.Sprintf(
				"$ Progressive = Invoke-WebRequest -Uri '%s' -UseBasicParsing; Invoke-Expression $ Progressive.Content\n# Or save script and run:\n# .\\install-agent-windows.ps1 -ServerUrl '%s' -EnrollmentToken '%s' -InsecureTLS:$%s",
				psURL, server, token, boolStr(a.Cfg.InsecureTLSHint),
			)
			// cleaner command
			out["powershell"] = fmt.Sprintf(
				"Invoke-WebRequest -Uri '%s' -OutFile \"$env:TEMP\\ag-agent.ps1\"; powershell -NoProfile -ExecutionPolicy Bypass -File \"$env:TEMP\\ag-agent.ps1\" -ServerUrl '%s' -EnrollmentToken '%s' -InsecureTLS:$%s",
				psURL, server, token, boolStr(a.Cfg.InsecureTLSHint),
			)
		} else {
			out["powershell"] = fmt.Sprintf(
				"# Manual install — replace YOUR_SERVER if needed\nInvoke-WebRequest -Uri '%s' -OutFile \"$env:TEMP\\ag-agent.ps1\"; powershell -NoProfile -ExecutionPolicy Bypass -File \"$env:TEMP\\ag-agent.ps1\" -ServerUrl 'https://YOUR_SERVER' -EnrollmentToken '%s' -InsecureTLS:$%s",
				psURL, token, boolStr(a.Cfg.InsecureTLSHint),
			)
		}
		out["approve_hint"] = "After enroll: Admin UI → Devices → Approve"
	}
	out["server_url"] = server
	out["token"] = token
	return out
}

func boolStr(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

func (a *App) handleEnrollmentTokenWithCommands(w http.ResponseWriter, r *http.Request, ac *adminCtx) {
	// Extend existing enrollment token endpoint behavior when called via deploy helper.
	id := r.PathValue("id")
	var osFamily string
	if err := a.DB.QueryRow(r.Context(), `SELECT os_family FROM devices WHERE id=$1`, id).Scan(&osFamily); err != nil {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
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
	method := r.URL.Query().Get("method")
	if method == "" {
		method = "server"
	}
	if osFamily != "windows" && osFamily != "linux" {
		osFamily = "linux"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"token":      token,
		"expires_at": exp,
		"commands":   a.buildInstallCommands(r.Context(), osFamily, method, token),
	})
}

func (a *App) ensureTelegramPrimaryChannel(r *http.Request, userID, chatID string) {
	chatID = strings.TrimSpace(chatID)
	if chatID == "" {
		return
	}
	var providerID string
	err := a.DB.QueryRow(r.Context(), `
		SELECT id::text FROM notification_providers
		WHERE kind='telegram' AND enabled=true ORDER BY created_at LIMIT 1`).Scan(&providerID)
	if err != nil {
		return
	}
	_, _ = a.DB.Exec(r.Context(), `
		INSERT INTO user_notification_channels(user_id, provider_id, role, address)
		VALUES($1,$2,'primary',$3)
		ON CONFLICT (user_id, role) DO UPDATE SET provider_id=EXCLUDED.provider_id, address=EXCLUDED.address`,
		userID, providerID, chatID)
}
