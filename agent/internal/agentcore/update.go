package agentcore

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// ErrRestartNeeded signals systemd/service should restart the process.
var ErrRestartNeeded = fmt.Errorf("agent binary updated; restart required")

// MaybeApplyUpdate downloads and replaces the running binary when a newer release exists
// or when forceVersion is set (from device command).
func (c *Client) MaybeApplyUpdate(ctx context.Context, forceVersion string) error {
	info, err := c.CheckUpdate(ctx)
	if err != nil {
		return err
	}
	available, _ := info["update_available"].(bool)
	version, _ := info["version"].(string)
	sum, _ := info["checksum_sha256"].(string)
	if forceVersion != "" {
		version = forceVersion
		if s, err := c.FetchReleaseMeta(ctx, forceVersion); err == nil {
			sum = s
		} else if v, ok := info["version"].(string); ok && v == forceVersion {
			sum, _ = info["checksum_sha256"].(string)
		}
		available = version != ""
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

	exe, err := os.Executable()
	if err != nil {
		return err
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		exe, _ = os.Executable()
	}
	dest := exe + ".new"
	log.Printf("downloading agent update version=%s → %s", version, dest)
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
