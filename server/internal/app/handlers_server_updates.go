package app

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func (a *App) githubRepo() string {
	if v := os.Getenv("GITHUB_REPO"); v != "" {
		return v
	}
	return "TaskMaster329/accessguard"
}

func (a *App) githubToken() string {
	return os.Getenv("GITHUB_TOKEN")
}

func semverNewer(latest, current string) bool {
	l := strings.TrimPrefix(strings.TrimSpace(latest), "v")
	c := strings.TrimPrefix(strings.TrimSpace(current), "v")
	lp := strings.Split(l, ".")
	cp := strings.Split(c, ".")
	for len(lp) < 3 {
		lp = append(lp, "0")
	}
	for len(cp) < 3 {
		cp = append(cp, "0")
	}
	for i := 0; i < 3; i++ {
		var li, ci int
		fmt.Sscanf(lp[i], "%d", &li)
		fmt.Sscanf(cp[i], "%d", &ci)
		if li > ci {
			return true
		}
		if li < ci {
			return false
		}
	}
	return false
}

func (a *App) checkGitHubUpdate() map[string]any {
	repo := a.githubRepo()
	cur := a.Cfg.AppVersion
	out := map[string]any{
		"configured":       repo != "",
		"current_version":  cur,
		"update_available": false,
		"repository":       repo,
	}
	if repo == "" {
		out["message"] = "GITHUB_REPO not set"
		return out
	}
	req, err := http.NewRequest(http.MethodGet, "https://api.github.com/repos/"+repo+"/releases?per_page=20", nil)
	if err != nil {
		out["error"] = err.Error()
		return out
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "accessguard-server")
	if t := a.githubToken(); t != "" {
		req.Header.Set("Authorization", "Bearer "+t)
	}
	client := &http.Client{Timeout: 20 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		out["error"] = err.Error()
		out["message"] = "GitHub check failed"
		return out
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode >= 300 {
		out["error"] = fmt.Sprintf("GitHub API %d", res.StatusCode)
		out["message"] = "GitHub check failed"
		return out
	}
	var releases []map[string]any
	if err := json.Unmarshal(body, &releases); err != nil {
		out["error"] = err.Error()
		return out
	}
	var latest map[string]any
	for _, r := range releases {
		if pr, _ := r["prerelease"].(bool); pr {
			continue
		}
		if dr, _ := r["draft"].(bool); dr {
			continue
		}
		latest = r
		break
	}
	if latest == nil {
		out["message"] = "No stable releases"
		return out
	}
	tag, _ := latest["tag_name"].(string)
	ver := strings.TrimPrefix(tag, "v")
	out["latest_tag"] = tag
	out["latest_version"] = ver
	out["html_url"] = latest["html_url"]
	out["published_at"] = latest["published_at"]
	out["release_notes"] = latest["body"]
	out["update_available"] = semverNewer(tag, cur)
	if out["update_available"].(bool) {
		out["message"] = "Update available"
	} else {
		out["message"] = "Already on latest stable"
	}
	return out
}

func (a *App) handleServerUpdatesStatus(w http.ResponseWriter, r *http.Request, _ *adminCtx) {
	payload := a.checkGitHubUpdate()
	marker := filepath.Join(a.Cfg.DataDir, "update.requested")
	progressPath := filepath.Join(a.Cfg.DataDir, "update.progress")
	_, err := os.Stat(marker)
	payload["update_pending"] = err == nil
	if b, err := os.ReadFile(progressPath); err == nil {
		var prog any
		_ = json.Unmarshal(b, &prog)
		payload["progress"] = prog
	}
	writeJSON(w, http.StatusOK, payload)
}

func (a *App) handleServerUpdatesCheck(w http.ResponseWriter, r *http.Request, ac *adminCtx) {
	_, _ = a.DB.Exec(r.Context(), `
		INSERT INTO audit_events(actor, action, object, source_ip, result)
		VALUES($1,'update.checked','server',$2,'ok')`, ac.Email, clientIP(r))
	a.handleServerUpdatesStatus(w, r, ac)
}

func (a *App) requestHostUpdate(w http.ResponseWriter, r *http.Request, ac *adminCtx, hard bool) {
	info := a.checkGitHubUpdate()
	if a.githubRepo() == "" {
		writeErr(w, http.StatusBadRequest, "GITHUB_REPO not set")
		return
	}
	var req struct {
		ToVersion string `json:"to_version"`
	}
	_ = decodeJSON(r, &req)
	target := strings.TrimPrefix(req.ToVersion, "v")
	if target == "" {
		if v, ok := info["latest_version"].(string); ok {
			target = v
		}
	}
	if target == "" {
		writeErr(w, http.StatusBadRequest, "no target version")
		return
	}
	if !hard {
		if avail, _ := info["update_available"].(bool); !avail {
			writeErr(w, http.StatusConflict, "no update available — use hard update if stuck")
			return
		}
	}
	_ = os.MkdirAll(a.Cfg.DataDir, 0o775)
	marker := filepath.Join(a.Cfg.DataDir, "update.requested")
	progress := filepath.Join(a.Cfg.DataDir, "update.progress")
	_ = os.Remove(marker)
	if hard {
		_ = os.Remove(progress)
	}
	mode := "normal"
	hardFlag := "0"
	if hard {
		mode = "hard"
		hardFlag = "1"
	}
	html, _ := info["html_url"].(string)
	body := fmt.Sprintf("requestedAt=%s\nfromVersion=%s\ntoVersion=%s\nmode=%s\nhard=%s\nlatestTag=v%s\nhtmlUrl=%s\n",
		time.Now().UTC().Format(time.RFC3339), a.Cfg.AppVersion, target, mode, hardFlag, target, html)
	if err := os.WriteFile(marker, []byte(body), 0o664); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	prog := map[string]any{
		"percent":   2,
		"phase":     "queued",
		"message":   "Waiting for host apply (systemd)…",
		"mode":      mode,
		"updatedAt": time.Now().UTC().Format(time.RFC3339),
		"done":      false,
	}
	if hard {
		prog["percent"] = 0
		prog["phase"] = "hard"
		prog["message"] = "Hard update queued…"
	}
	_ = os.WriteFile(progress, mustJSON(prog), 0o664)
	_, _ = a.DB.Exec(r.Context(), `
		INSERT INTO audit_events(actor, action, object, source_ip, result, detail)
		VALUES($1,'update.requested','server',$2,'ok',$3)`, ac.Email, clientIP(r), mustJSON(map[string]any{
		"to": target, "hard": hard,
	}))
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"hard":       hard,
		"to_version": target,
		"message":    "Update requested. Host will apply via systemd path unit.",
		"marker":     marker,
	})
}

func (a *App) handleServerUpdatesApply(w http.ResponseWriter, r *http.Request, ac *adminCtx) {
	a.requestHostUpdate(w, r, ac, false)
}

func (a *App) handleServerUpdatesApplyHard(w http.ResponseWriter, r *http.Request, ac *adminCtx) {
	a.requestHostUpdate(w, r, ac, true)
}
