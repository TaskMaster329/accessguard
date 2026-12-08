package config

import (
	"os"
	"strconv"
	"time"
)

type Config struct {
	ListenAddr           string
	DatabaseURL          string
	JWTSecret            string
	SecretsMasterKeyHex  string
	BootstrapAdminEmail  string
	BootstrapAdminPass   string
	AppVersion           string
	LogLevel             string
	DataDir              string
	MigrationsPath       string
	ApprovalDefaultTTL   time.Duration
	CookieSecure         bool
	PublicBaseURL        string
	InsecureTLSHint      bool
	GitHubRepo           string
}

func Load() Config {
	ttlSec, _ := strconv.Atoi(getenv("APPROVAL_DEFAULT_TTL_SECONDS", "120"))
	host := getenv("AG_PUBLIC_HOST", getenv("PUBLIC_HOST", "localhost"))
	port := getenv("AG_PORT", "443")
	public := getenv("PUBLIC_BASE_URL", "")
	if public == "" {
		if port == "443" {
			public = "https://" + host
		} else {
			public = "https://" + host + ":" + port
		}
	}
	return Config{
		ListenAddr:          getenv("LISTEN_ADDR", ":8080"),
		DatabaseURL:         getenv("DATABASE_URL", "postgres://accessguard:accessguard@localhost:5432/accessguard?sslmode=disable"),
		JWTSecret:           getenv("JWT_SECRET", "dev-only-change-me-jwt-secret-32b"),
		SecretsMasterKeyHex: getenv("SECRETS_MASTER_KEY", "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"),
		BootstrapAdminEmail: getenv("BOOTSTRAP_ADMIN_EMAIL", "admin@accessguard.local"),
		BootstrapAdminPass:  os.Getenv("BOOTSTRAP_ADMIN_PASSWORD"),
		AppVersion:          getenv("APP_VERSION", "0.1.0"),
		LogLevel:            getenv("LOG_LEVEL", "INFO"),
		DataDir:             getenv("DATA_DIR", "./data"),
		MigrationsPath:      getenv("MIGRATIONS_PATH", "migrations"),
		ApprovalDefaultTTL:  time.Duration(ttlSec) * time.Second,
		CookieSecure:        getenv("COOKIE_SECURE", "false") == "true",
		PublicBaseURL:       stringsTrimRightSlash(public),
		InsecureTLSHint:     getenv("AGENT_INSECURE_TLS_HINT", "true") == "true",
		GitHubRepo:          getenv("GITHUB_REPO", "TaskMaster329/accessguard"),
	}
}

func stringsTrimRightSlash(s string) string {
	for len(s) > 0 && s[len(s)-1] == '/' {
		s = s[:len(s)-1]
	}
	return s
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
