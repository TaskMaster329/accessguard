package agentcore

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// ErrUninstallStarted means local rollback was scheduled; process should exit.
var ErrUninstallStarted = fmt.Errorf("agent uninstall started")

// UninstallHost rolls back PAM hooks and schedules package purge (Linux).
// PAM is stripped first so SSH never depends on a removed .so.
func UninstallHost() error {
	if runtime.GOOS != "linux" {
		return fmt.Errorf("uninstall supported on linux only (got %s)", runtime.GOOS)
	}
	log.Printf("uninstall: stripping PAM hooks")
	if err := stripAccessGuardPAM(); err != nil {
		log.Printf("uninstall: pam strip warning: %v", err)
	}
	// Detach purge so systemd stop from prerm does not kill the purge mid-flight.
	script := `#!/bin/bash
set -euo pipefail
sleep 2
strip() {
  for f in /etc/pam.d/sshd /etc/pam.d/login /etc/pam.d/common-auth /etc/pam.d/common-account; do
    [[ -f "$f" ]] || continue
    if grep -q 'pam_accessguard\.so' "$f" 2>/dev/null; then
      cp -a "$f" "${f}.accessguard-uninstall.bak.$(date +%s)" 2>/dev/null || true
      sed -i '/pam_accessguard\.so/d' "$f" || true
    fi
  done
}
strip
systemctl stop accessguard-agent.service >/dev/null 2>&1 || true
systemctl disable accessguard-agent.service >/dev/null 2>&1 || true
if dpkg -l accessguard-agent >/dev/null 2>&1; then
  DEBIAN_FRONTEND=noninteractive dpkg --purge accessguard-agent || \
    DEBIAN_FRONTEND=noninteractive apt-get purge -y accessguard-agent || true
fi
strip
rm -rf /etc/accessguard /var/lib/accessguard /var/run/accessguard
rm -f /usr/local/bin/accessguard-agent 2>/dev/null || true
rm -f /lib/x86_64-linux-gnu/security/pam_accessguard.so /lib/security/pam_accessguard.so 2>/dev/null || true
systemctl daemon-reload >/dev/null 2>&1 || true
`
	path := filepath.Join(os.TempDir(), fmt.Sprintf("accessguard-uninstall-%d.sh", time.Now().UnixNano()))
	if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
		return err
	}
	cmd := exec.Command("/bin/bash", path)
	cmd.Stdout = nil
	cmd.Stderr = nil
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start uninstall script: %w", err)
	}
	_ = cmd.Process.Release()
	log.Printf("uninstall: purge scheduled via %s — exiting", path)
	return ErrUninstallStarted
}

func stripAccessGuardPAM() error {
	files := []string{
		"/etc/pam.d/sshd",
		"/etc/pam.d/login",
		"/etc/pam.d/common-auth",
		"/etc/pam.d/common-account",
	}
	var last error
	for _, f := range files {
		if err := stripPAMFile(f); err != nil {
			last = err
		}
	}
	return last
}

func stripPAMFile(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	text := string(b)
	if !strings.Contains(text, "pam_accessguard.so") {
		return nil
	}
	bak := fmt.Sprintf("%s.accessguard-uninstall.bak.%d", path, time.Now().Unix())
	_ = os.WriteFile(bak, b, 0o644)
	var out []string
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, "pam_accessguard.so") {
			continue
		}
		out = append(out, line)
	}
	joined := strings.Join(out, "\n")
	if !strings.HasSuffix(joined, "\n") {
		joined += "\n"
	}
	return os.WriteFile(path, []byte(joined), 0o644)
}
