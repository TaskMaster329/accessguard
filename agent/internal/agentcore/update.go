package agentcore

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// ErrRestartNeeded signals systemd/service should restart the process.
var ErrRestartNeeded = fmt.Errorf("agent binary updated; restart required")

// MaybeApplyUpdate downloads and installs a newer package when available.
// Linux prefers .deb via dpkg; falls back to binary replace.
func (c *Client) MaybeApplyUpdate(ctx context.Context, forceVersion string) error {
	info, err := c.CheckUpdate(ctx)
	if err != nil {
		return err
	}
	available, _ := info["update_available"].(bool)
	version, _ := info["version"].(string)
	sum, _ := info["checksum_sha256"].(string)
	filePath, _ := info["file_path"].(string)

	if forceVersion != "" {
		meta, merr := c.CheckUpdateWant(ctx, forceVersion)
		if merr != nil {
			return merr
		}
		version = forceVersion
		if s, ok := meta["checksum_sha256"].(string); ok {
			sum = s
		}
		if fp, ok := meta["file_path"].(string); ok {
			filePath = fp
		}
		available = sum != ""
	}

	if !available || version == "" {
		return nil
	}
	if forceVersion == "" && version == c.Cfg.AgentVersion {
		return nil
	}
	if sum == "" {
		return fmt.Errorf("update missing checksum")
	}

	stateDir := c.Cfg.StateDir
	if stateDir == "" {
		stateDir = "/var/lib/accessguard"
	}
	_ = os.MkdirAll(stateDir, 0o750)

	useDeb := runtime.GOOS == "linux" && (strings.HasSuffix(strings.ToLower(filePath), ".deb") || filePath == "")
	if useDeb && strings.HasSuffix(strings.ToLower(filePath), ".deb") {
		dest := filepath.Join(stateDir, "pending-update.deb")
		log.Printf("downloading agent deb version=%s → %s", version, dest)
		if err := c.DownloadUpdate(ctx, version, dest, sum); err != nil {
			_ = os.Remove(dest)
			return err
		}
		log.Printf("installing deb: dpkg -i %s", dest)
		if out, err := exec.CommandContext(ctx, "dpkg", "-i", dest).CombinedOutput(); err != nil {
			log.Printf("dpkg output: %s", string(out))
			_ = exec.CommandContext(ctx, "apt-get", "install", "-yf").Run()
			if out2, err2 := exec.CommandContext(ctx, "dpkg", "-i", dest).CombinedOutput(); err2 != nil {
				return fmt.Errorf("dpkg -i: %w (%s)", err2, string(out2))
			}
		}
		c.Cfg.AgentVersion = version
		if c.Cfg.ConfigPath != "" {
			_ = SaveConfig(c.Cfg.ConfigPath, c.Cfg)
		}
		_ = os.Remove(dest)
		log.Printf("agent deb %s installed — exiting for service restart", version)
		return ErrRestartNeeded
	}

	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	dest := exe + ".new"
	log.Printf("downloading agent binary version=%s → %s", version, dest)
	if err := c.DownloadUpdate(ctx, version, dest, sum); err != nil {
		_ = os.Remove(dest)
		return err
	}
	if runtime.GOOS != "windows" {
		_ = os.Chmod(dest, 0o755)
	}
	backup := exe + ".bak"
	_ = os.Remove(backup)
	if err := os.Rename(exe, backup); err != nil {
		_ = os.Remove(dest)
		return fmt.Errorf("backup current binary: %w", err)
	}
	if err := os.Rename(dest, exe); err != nil {
		_ = os.Rename(backup, exe)
		_ = os.Remove(dest)
		return fmt.Errorf("install new binary: %w", err)
	}
	if runtime.GOOS != "windows" {
		_ = os.Chmod(exe, 0o755)
	}
	c.Cfg.AgentVersion = version
	if c.Cfg.ConfigPath != "" {
		_ = SaveConfig(c.Cfg.ConfigPath, c.Cfg)
	}
	log.Printf("agent updated to %s — exiting for service restart", version)
	return ErrRestartNeeded
}

// CommandVersion extracts version from a device command payload.
func CommandVersion(payload any) string {
	switch p := payload.(type) {
	case map[string]any:
		if v, ok := p["version"].(string); ok {
			return strings.TrimSpace(v)
		}
	case string:
		return strings.TrimSpace(p)
	}
	return ""
}
