package app

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type githubReleaseCache struct {
	mu      sync.Mutex
	at      time.Time
	payload map[string]any
}

func (a *App) githubRepo() string {
	if a.Cfg.GitHubRepo != "" {
		return a.Cfg.GitHubRepo
	}
	if v := os.Getenv("GITHUB_REPO"); v != "" {
		return v
	}
	return "TaskMaster329/accessguard"
}

func (a *App) githubToken() string {
	if t := os.Getenv("GITHUB_TOKEN"); t != "" {
		return t
	}
	return ""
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

func cloneUpdateMap(in map[string]any) map[string]any {
	out := make(map[string]any, len(in)+4)
	for k, v := range in {
		out[k] = v
	}
	return out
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

	client := &http.Client{Timeout: 20 * time.Second}
	do := func(url string) (*http.Response, []byte, error) {
		req, err := http.NewRequest(http.MethodGet, url, nil)
		if err != nil {
			return nil, nil, err
		}
		req.Header.Set("Accept", "application/vnd.github+json")
		req.Header.Set("User-Agent", "accessguard-server")
		if t := a.githubToken(); t != "" {
			req.Header.Set("Authorization", "Bearer "+t)
		}
		res, err := client.Do(req)
		if err != nil {
			return nil, nil, err
		}
		body, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
		_ = res.Body.Close()
		return res, body, nil
	}

	// Prefer /releases/latest (1 call) then fall back to list.
	res, body, err := do("https://api.github.com/repos/" + repo + "/releases/latest")
	var latest map[string]any
	if err != nil {
		out["error"] = err.Error()
		out["message"] = "GitHub unreachable"
		return out
	}
	if res.StatusCode == http.StatusOK {
		_ = json.Unmarshal(body, &latest)
	} else if res.StatusCode == http.StatusNotFound {
		res2, body2, err2 := do("https://api.github.com/repos/" + repo + "/releases?per_page=20")
		if err2 != nil {
			out["error"] = err2.Error()
			out["message"] = "GitHub unreachable"
			return out
		}
		if res2.StatusCode >= 300 {
			out["error"] = fmt.Sprintf("GitHub API %d: %s", res2.StatusCode, strings.TrimSpace(string(body2)))
			out["message"] = githubFailMessage(res2.StatusCode)
			return out
		}
		var releases []map[string]any
		if err := json.Unmarshal(body2, &releases); err != nil {
			out["error"] = err.Error()
			out["message"] = "GitHub parse failed"
			return out
		}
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
	} else {
		out["error"] = fmt.Sprintf("GitHub API %d: %s", res.StatusCode, strings.TrimSpace(string(body)))
		out["message"] = githubFailMessage(res.StatusCode)
		return out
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

func githubFailMessage(code int) string {
	switch code {
	case http.StatusForbidden, http.StatusTooManyRequests:
		return "GitHub rate limit — set GITHUB_TOKEN or wait"
	case http.StatusNotFound:
		return "GitHub repo/releases not found"
	default:
		return "GitHub check failed"
	}
}

func (a *App) checkGitHubUpdateCached(force bool) map[string]any {
	a.githubCache.mu.Lock()
	defer a.githubCache.mu.Unlock()

	fresh := a.githubCache.payload != nil && time.Since(a.githubCache.at) < 5*time.Minute
	if !force && fresh {
		return cloneUpdateMap(a.githubCache.payload)
	}

	payload := a.checkGitHubUpdate()
	if _, hasErr := payload["error"]; !hasErr {
		a.githubCache.payload = cloneUpdateMap(payload)
		a.githubCache.at = time.Now()
		return cloneUpdateMap(payload)
	}

	// Keep last good result so Apply still works under rate limit.
	if a.githubCache.payload != nil {
		out := cloneUpdateMap(a.githubCache.payload)
		out["warning"] = payload["message"]
		out["error"] = payload["error"]
		out["cached"] = true
		out["cache_age_sec"] = int(time.Since(a.githubCache.at).Seconds())
		if out["message"] == nil || out["message"] == "" {
			out["message"] = a.githubCache.payload["message"]
		}
		return out
	}
	return payload
}

func (a *App) attachUpdateProgress(payload map[string]any) {
	marker := filepath.Join(a.Cfg.DataDir, "update.requested")
	progressPath := filepath.Join(a.Cfg.DataDir, "update.progress")
	_, err := os.Stat(marker)
	payload["update_pending"] = err == nil
	if b, err := os.ReadFile(progressPath); err == nil {
		var prog map[string]any
		if json.Unmarshal(b, &prog) == nil {
			payload["progress"] = prog
		}
	}
}

func (a *App) handleServerUpdatesStatus(w http.ResponseWriter, r *http.Request, _ *adminCtx) {
	payload := a.checkGitHubUpdateCached(false)
	a.attachUpdateProgress(payload)
	writeJSON(w, http.StatusOK, payload)
}

func (a *App) handleServerUpdatesCheck(w http.ResponseWriter, r *http.Request, ac *adminCtx) {
	_, _ = a.DB.Exec(r.Context(), `
		INSERT INTO audit_events(actor, action, object, source_ip, result)
		VALUES($1,'update.checked','server',$2,'ok')`, ac.Email, clientIP(r))
	payload := a.checkGitHubUpdateCached(true)
	a.attachUpdateProgress(payload)
	writeJSON(w, http.StatusOK, payload)
}

func (a *App) requestHostUpdate(w http.ResponseWriter, r *http.Request, ac *adminCtx, hard bool) {
	info := a.checkGitHubUpdateCached(false)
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
	if target == "" && !hard {
		writeErr(w, http.StatusBadRequest, "no target version — press Check first")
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
	_ = os.Remove(progress)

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
		"message":   "В очереди systemd…",
		"step":      1,
		"steps":     updateStepsJSON(),
		"mode":      mode,
		"toVersion": target,
		"updatedAt": time.Now().UTC().Format(time.RFC3339),
		"done":      false,
	}
	if hard {
		prog["percent"] = 0
		prog["phase"] = "hard"
		prog["message"] = "Hard update в очереди…"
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
		"message":    "Update requested",
		"marker":     marker,
	})
}

func updateStepsJSON() []map[string]string {
	return []map[string]string{
		{"id": "queued", "title": "Очередь", "desc": "Маркер update.requested, ждём systemd"},
		{"id": "backup", "title": "Бэкап", "desc": "Дамп PostgreSQL в backups/"},
		{"id": "fetch", "title": "Код", "desc": "git fetch / checkout релиза"},
		{"id": "build", "title": "Сборка", "desc": "docker compose build"},
		{"id": "tls", "title": "TLS", "desc": "Проверка сертификата nginx"},
		{"id": "restart", "title": "Рестарт", "desc": "Перезапуск accessguard.service"},
		{"id": "health", "title": "Health", "desc": "Проверка /api/health"},
		{"id": "complete", "title": "Готово", "desc": "Обновление завершено"},
	}
}

func (a *App) handleServerUpdatesApply(w http.ResponseWriter, r *http.Request, ac *adminCtx) {
	a.requestHostUpdate(w, r, ac, false)
}

func (a *App) handleServerUpdatesApplyHard(w http.ResponseWriter, r *http.Request, ac *adminCtx) {
	a.requestHostUpdate(w, r, ac, true)
}
