package agentcore

import (
	"bufio"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
)

type HostUser struct {
	Username string `json:"username"`
	UID      *int   `json:"uid,omitempty"`
}

// ListLocalLogins returns interactive local accounts + root/Administrator.
func ListLocalLogins() []HostUser {
	var out []HostUser
	if runtime.GOOS == "windows" {
		out = listWindowsUsers()
	} else {
		out = listUnixUsers()
	}
	return ensureRoot(out)
}

func ensureRoot(in []HostUser) []HostUser {
	need := "root"
	if runtime.GOOS == "windows" {
		need = "Administrator"
	}
	for _, u := range in {
		if strings.EqualFold(u.Username, need) {
			return in
		}
	}
	uid := 0
	return append([]HostUser{{Username: need, UID: &uid}}, in...)
}

func listUnixUsers() []HostUser {
	f, err := os.Open("/etc/passwd")
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []HostUser
	seen := map[string]bool{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.Split(line, ":")
		if len(parts) < 7 {
			continue
		}
		name := parts[0]
		uid, err := strconv.Atoi(parts[2])
		if err != nil {
			continue
		}
		shell := parts[6]
		// root always; human accounts typically uid >= 1000 with a real shell
		include := uid == 0 || (uid >= 1000 && !isNologinShell(shell))
		if !include || seen[name] {
			continue
		}
		seen[name] = true
		u := uid
		out = append(out, HostUser{Username: name, UID: &u})
	}
	return out
}

func isNologinShell(shell string) bool {
	s := strings.ToLower(shell)
	return strings.Contains(s, "nologin") || strings.HasSuffix(s, "/false") || s == "/bin/sync"
}

func listWindowsUsers() []HostUser {
	// Prefer PowerShell local accounts; fall back to `net user`.
	cmd := exec.Command("powershell", "-NoProfile", "-Command",
		"Get-LocalUser | Where-Object { $_.Enabled -eq $true } | Select-Object -ExpandProperty Name")
	out, err := cmd.Output()
	names := []string{}
	if err == nil {
		for _, line := range strings.Split(string(out), "\n") {
			n := strings.TrimSpace(line)
			if n != "" {
				names = append(names, n)
			}
		}
	}
	if len(names) == 0 {
		netOut, netErr := exec.Command("net", "user").Output()
		if netErr == nil {
			names = parseNetUser(string(netOut))
		}
	}
	var res []HostUser
	seen := map[string]bool{}
	for _, n := range names {
		if seen[strings.ToLower(n)] {
			continue
		}
		seen[strings.ToLower(n)] = true
		res = append(res, HostUser{Username: n})
	}
	return res
}

func parseNetUser(s string) []string {
	lines := strings.Split(s, "\n")
	var names []string
	inList := false
	for _, line := range lines {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "---") {
			inList = true
			continue
		}
		if !inList || trim == "" {
			continue
		}
		if strings.Contains(strings.ToLower(trim), "command completed") {
			break
		}
		for _, part := range strings.Fields(trim) {
			names = append(names, part)
		}
	}
	return names
}
