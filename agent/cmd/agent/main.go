package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"github.com/accessguard/accessguard/agent/internal/agentcore"
	"github.com/google/uuid"
)

// Version is the running binary version (override with -ldflags "-X main.Version=...").
// Heartbeat always reports this — stale agent.json must not pin an old UI version.
var Version = "0.1.20"

func main() {
	cfgPath := flag.String("config", defaultConfigPath(), "path to agent.json")
	enrollOnly := flag.Bool("enroll", false, "enroll once using enrollment_token and exit")
	testLogin := flag.Bool("test-login", false, "simulate login approval request to server (requires approved device)")
	testUser := flag.String("username", "", "username for -test-login")
	testDomain := flag.String("domain", "", "domain for -test-login")
	testAuth := flag.String("auth-type", defaultAuthType(), "auth_type for -test-login")
	testIP := flag.String("source-ip", "127.0.0.1", "source_ip for -test-login")
	showVersion := flag.Bool("version", false, "print agent version and exit")
	doUninstall := flag.Bool("uninstall", false, "rollback PAM hooks and purge accessguard-agent package, then exit")
	flag.Parse()

	if *showVersion {
		fmt.Println(Version)
		return
	}
	if *doUninstall {
		if err := agentcore.UninstallHost(); err != nil && err != agentcore.ErrUninstallStarted {
			log.Fatalf("uninstall: %v", err)
		}
		return
	}

	cfg, err := agentcore.LoadConfig(*cfgPath)
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	cfg.ConfigPath = *cfgPath
	// Always use binary version for heartbeats / UI (ignore stale config value).
	if cfg.AgentVersion != Version {
		cfg.AgentVersion = Version
		_ = agentcore.SaveConfig(*cfgPath, cfg)
	}
	if cfg.OSFamily == "" {
		if runtime.GOOS == "windows" {
			cfg.OSFamily = "windows"
		} else {
			cfg.OSFamily = "linux"
		}
	}
	if cfg.StateDir == "" {
		cfg.StateDir = defaultStateDir()
	}

	client, err := agentcore.NewClient(cfg)
	if err != nil {
		log.Fatal(err)
	}

	needEnroll := *enrollOnly || (cfg.DeviceID == "" && cfg.EnrollmentToken != "")
	if needEnroll {
		host, _ := os.Hostname()
		if err := client.Enroll(context.Background(), host); err != nil {
			log.Fatalf("enroll: %v", err)
		}
		log.Printf("enrolled device_id=%s status=pending_until_admin_approve", client.Cfg.DeviceID)
		if *enrollOnly {
			return
		}
		cfg = client.Cfg
	}
	if cfg.DeviceID == "" || cfg.DeviceToken == "" {
		log.Fatal("device not enrolled — run with -enroll and enrollment_token in config")
	}

	if *testLogin {
		user := *testUser
		if user == "" {
			user = os.Getenv("USER")
			if user == "" {
				user = os.Getenv("USERNAME")
			}
		}
		if user == "" {
			log.Fatal("-username required for -test-login")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		session := uuid.NewString()
		log.Printf("requesting approval user=%s auth_type=%s session=%s", user, *testAuth, session)
		res, err := client.RequestApproval(ctx, session, *testAuth, *testIP, user, *testDomain)
		if err != nil {
			log.Fatalf("approval error: %v (fail-closed)", err)
		}
		fmt.Printf("status=%s id=%s\n", res.Status, res.ID)
		if res.Status != "APPROVED" {
			os.Exit(2)
		}
		return
	}

	bg := agentcore.NewBreakGlassStore(cfg.StateDir)
	ipc := &agentcore.IPCServer{
		Client:         client,
		BreakGlass:     bg,
		BreakGlassUser: os.Getenv("ACCESSGUARD_BREAKGLASS_USER"),
	}

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	restartCh := make(chan struct{}, 1)
	go heartbeatLoop(ctx, client, bg, restartCh)
	ln, err := listenIPC()
	if err != nil {
		log.Fatal(err)
	}
	defer ln.Close()
	log.Printf("AccessGuard agent listening ipc=%s device=%s", ln.Addr(), cfg.DeviceID)

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				select {
				case <-ctx.Done():
					return
				default:
					continue
				}
			}
			go ipc.HandleConn(conn)
		}
	}()

	select {
	case <-ctx.Done():
	case <-restartCh:
		log.Printf("exiting for binary update restart")
		os.Exit(0)
	}
}

func heartbeatLoop(ctx context.Context, client *agentcore.Client, bg *agentcore.BreakGlassStore, restartCh chan<- struct{}) {
	requestRestart := func() {
		select {
		case restartCh <- struct{}{}:
		default:
		}
	}
	run := func() {
		hb, err := client.Heartbeat(ctx)
		if err != nil {
			log.Printf("heartbeat: %v", err)
		} else {
			for _, cmd := range hb.Commands {
				switch cmd.Command {
				case "update":
					ver := agentcore.CommandVersion(cmd.Payload)
					if err := client.MaybeApplyUpdate(ctx, ver); err != nil {
						if err == agentcore.ErrRestartNeeded {
							requestRestart()
							return
						}
						log.Printf("update command: %v", err)
					}
				case "uninstall":
					log.Printf("uninstall command received — rolling back PAM + package")
					if err := agentcore.UninstallHost(); err != nil {
						if err == agentcore.ErrUninstallStarted {
							log.Printf("exiting after uninstall schedule")
							os.Exit(0)
						}
						log.Printf("uninstall command: %v", err)
					}
				default:
					log.Printf("unknown device command: %s", cmd.Command)
				}
			}
		}
		if events, err := bg.Pending(); err == nil && len(events) > 0 {
			if acked, err := client.SyncBreakGlass(ctx, events); err == nil {
				_ = bg.Ack(acked)
			}
		}
		// Auto-update when a newer package is published — no Admin login / Rollout.
		if err := client.MaybeApplyUpdate(ctx, ""); err != nil {
			if err == agentcore.ErrRestartNeeded {
				requestRestart()
				return
			}
			log.Printf("update check: %v", err)
		}
	}
	run()
	t := time.NewTicker(15 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			run()
		}
	}
}

func defaultConfigPath() string {
	if runtime.GOOS == "windows" {
		return `C:\ProgramData\AccessGuard\agent.json`
	}
	return "/etc/accessguard/agent.json"
}

func defaultStateDir() string {
	if runtime.GOOS == "windows" {
		return `C:\ProgramData\AccessGuard`
	}
	return "/var/lib/accessguard"
}

func defaultAuthType() string {
	if runtime.GOOS == "windows" {
		return "windows_logon"
	}
	return "linux_ssh"
}

func listenIPC() (net.Listener, error) {
	if runtime.GOOS == "windows" {
		return net.Listen("tcp", "127.0.0.1:27321")
	}
	path := "/var/run/accessguard/agent.sock"
	_ = os.MkdirAll(filepath.Dir(path), 0o750)
	_ = os.Remove(path)
	ln, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	_ = os.Chmod(path, 0o660)
	return ln, nil
}

func init() {
	log.SetFlags(log.LstdFlags | log.Lmsgprefix)
	log.SetPrefix("accessguard-agent: ")
}
