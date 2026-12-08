package main

import (
	"context"
	"flag"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"github.com/accessguard/accessguard/agent/internal/agentcore"
)

func main() {
	cfgPath := flag.String("config", defaultConfigPath(), "path to agent.json")
	enroll := flag.Bool("enroll", false, "run enrollment using enrollment_token in config")
	flag.Parse()

	cfg, err := agentcore.LoadConfig(*cfgPath)
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	if cfg.AgentVersion == "" {
		cfg.AgentVersion = "0.1.0"
	}
	if cfg.OSFamily == "" {
		if runtime.GOOS == "windows" {
			cfg.OSFamily = "windows"
		} else {
			cfg.OSFamily = "linux"
		}
	}
	if cfg.StateDir == "" {
		cfg.StateDir = filepath.Dir(*cfgPath)
	}

	client, err := agentcore.NewClient(cfg)
	if err != nil {
		log.Fatal(err)
	}

	if *enroll || (cfg.DeviceID == "" && cfg.EnrollmentToken != "") {
		host, _ := os.Hostname()
		if err := client.Enroll(context.Background(), host); err != nil {
			log.Fatalf("enroll: %v", err)
		}
		log.Printf("enrolled device_id=%s", client.Cfg.DeviceID)
		cfg = client.Cfg
	}
	if cfg.DeviceID == "" || cfg.DeviceToken == "" {
		log.Fatal("device not enrolled")
	}

	bg := agentcore.NewBreakGlassStore(cfg.StateDir)
	ipc := &agentcore.IPCServer{
		Client:         client,
		BreakGlass:     bg,
		BreakGlassUser: os.Getenv("ACCESSGUARD_BREAKGLASS_USER"),
	}

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	go heartbeatLoop(ctx, client, bg)
	ln, err := listenIPC()
	if err != nil {
		log.Fatal(err)
	}
	defer ln.Close()
	log.Printf("AccessGuard agent listening on %s", ln.Addr())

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

	<-ctx.Done()
}

func heartbeatLoop(ctx context.Context, client *agentcore.Client, bg *agentcore.BreakGlassStore) {
	t := time.NewTicker(60 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			_ = client.Heartbeat(ctx)
			if events, err := bg.Pending(); err == nil && len(events) > 0 {
				if acked, err := client.SyncBreakGlass(ctx, events); err == nil {
					_ = bg.Ack(acked)
				}
			}
		}
	}
}

func defaultConfigPath() string {
	if runtime.GOOS == "windows" {
		return `C:\ProgramData\AccessGuard\agent.json`
	}
	return "/etc/accessguard/agent.json"
}

func listenIPC() (net.Listener, error) {
	if runtime.GOOS == "windows" {
		// TCP localhost loopback for CP IPC (named pipes can be added later)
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
