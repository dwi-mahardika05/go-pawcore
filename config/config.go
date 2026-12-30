package config

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// Config is read from environment variables (a .env file is loaded if present).
type Config struct {
	AppName string
	// ShutdownTimeout bounds graceful shutdown; ShutdownDrain is the wait between
	// "not ready" and closing listeners so load balancers can drain traffic.
	ShutdownTimeout time.Duration
	ShutdownDrain   time.Duration
	HTTPPort        string
	TLSCertFile     string // both empty = plain HTTP
	TLSKeyFile      string
	// PublicBaseURL is the browser-facing URL of this service. It builds the OAuth redirect URLs,
	// and an https URL turns on the Secure flag of the OAuth state cookie.
	PublicBaseURL string

	DatabaseURL        string
	DatabaseReadURL    string // optional read replica; empty means reads use DatabaseURL
	DBMaxOpen          int
	DBMaxIdle          int
	DBConnMaxLifetime  time.Duration
	DBStatementTimeout time.Duration // statement_timeout; 0 leaves the server default
	AutoMigrate        bool          // apply db/migrations at startup (otherwise use `make migrate-up`)

	RedisAddr     string
	RedisPassword string
	RedisDB       int
	RedisTLS      bool
	RedisCAFile   string // PEM CA bundle; empty means system roots

	// Tokens.
	JWTSecret          string
	JWTPreviousSecrets []string // still accepted for verification, never for signing
	JWTIssuer          string
	AccessTokenTTL     time.Duration
	RefreshTokenTTL    time.Duration

	// Sign-in policy.
	MaxLoginAttempts     int
	LoginLockFor         time.Duration
	RegistrationDisabled bool
	AuthFromPrimary      bool

	// OAuth client credentials. A provider without credentials stays disabled.
	GoogleClientID     string
	GoogleClientSecret string
	GithubClientID     string
	GithubClientSecret string

	// Bootstrap of administrator accounts at startup.
	BootstrapAdminEmail    string
	BootstrapAdminPassword string
	DisableDefaultAdmin    bool

	// ContactPerHour limits the public contact form per IP address.
	ContactPerHour int
	// TrustProxyHeaders reads the caller's address from X-Forwarded-For / X-Real-IP. Turn it off
	// when the service is reachable without a trusted proxy in front.
	TrustProxyHeaders bool

	// CORSAllowedOrigins are the browser origins that may call the API from another address, e.g.
	// "https://admin.example.com". Empty turns CORS off (same-origin only).
	CORSAllowedOrigins []string

	// Plugins are separate programs started by this service (see core/plugin).
	// PluginDir holds the unpacked plugins and must be on a persistent volume.
	// PluginRunDir holds their unix sockets; keep the path short (OS limit ~100 bytes).
	PluginDir          string
	PluginRunDir       string
	PluginStartTimeout time.Duration

	// File service (MinIO file manager). Without these the file menu and image upload answer
	// with a "not configured" error. Project and secret are an entry of its projects.json;
	// the secret signs short-lived tokens and stays on the server.
	FileServiceURL     string
	FileServiceProject string
	FileServiceSecret  string
	FilePublicBucket   string // bucket for landing images; created on first upload

	// Janitor removes old refresh tokens and audit entries. JanitorInterval 0 disables it;
	// AuditRetention 0 keeps the audit log forever.
	JanitorInterval time.Duration
	TokenRetention  time.Duration
	AuditRetention  time.Duration
}

func Load() (*Config, error) {
	_ = godotenv.Load()

	var errs []string
	dur := func(key string, def time.Duration) time.Duration {
		d, err := getenvDuration(key, def)
		if err != nil {
			errs = append(errs, err.Error())
		}
		return d
	}

	c := &Config{
		AppName:         getenv("APP_NAME", "go-pawcore"),
		ShutdownTimeout: dur("SHUTDOWN_TIMEOUT", 15*time.Second),
		ShutdownDrain:   dur("SHUTDOWN_DRAIN", 0),
		HTTPPort:        getenv("HTTP_PORT", "8080"),
		TLSCertFile:     os.Getenv("TLS_CERT_FILE"),
		TLSKeyFile:      os.Getenv("TLS_KEY_FILE"),
		PublicBaseURL:   getenv("PUBLIC_BASE_URL", "http://localhost:8080"),

		DatabaseURL:        getenv("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/go_pawcore?sslmode=disable"),
		DatabaseReadURL:    os.Getenv("DATABASE_READ_URL"),
		DBMaxOpen:          getenvInt("DB_MAX_OPEN", 20),
		DBMaxIdle:          getenvInt("DB_MAX_IDLE", 5),
		DBConnMaxLifetime:  dur("DB_CONN_MAX_LIFETIME", 30*time.Minute),
		DBStatementTimeout: dur("DB_STATEMENT_TIMEOUT", 10*time.Second),
		AutoMigrate:        getenvBool("AUTO_MIGRATE", false),

		RedisAddr:     getenv("REDIS_ADDR", "localhost:6379"),
		RedisPassword: getenv("REDIS_PASSWORD", ""),
		RedisDB:       getenvInt("REDIS_DB", 0),
		RedisTLS:      getenvBool("REDIS_TLS", false),
		RedisCAFile:   os.Getenv("REDIS_CA_FILE"),

		JWTSecret:          os.Getenv("JWT_SECRET"),
		JWTPreviousSecrets: getenvList("JWT_PREVIOUS_SECRETS"),
		AccessTokenTTL:     dur("ACCESS_TOKEN_TTL", 15*time.Minute),
		RefreshTokenTTL:    dur("REFRESH_TOKEN_TTL", 30*24*time.Hour),

		MaxLoginAttempts:     getenvInt("MAX_LOGIN_ATTEMPTS", 5),
		LoginLockFor:         dur("LOGIN_LOCK_FOR", 15*time.Minute),
		RegistrationDisabled: getenvBool("REGISTRATION_DISABLED", false),
		AuthFromPrimary:      getenvBool("AUTH_FROM_PRIMARY", false),

		GoogleClientID:     os.Getenv("GOOGLE_CLIENT_ID"),
		GoogleClientSecret: os.Getenv("GOOGLE_CLIENT_SECRET"),
		GithubClientID:     os.Getenv("GITHUB_CLIENT_ID"),
		GithubClientSecret: os.Getenv("GITHUB_CLIENT_SECRET"),

		BootstrapAdminEmail:    os.Getenv("BOOTSTRAP_ADMIN_EMAIL"),
		BootstrapAdminPassword: os.Getenv("BOOTSTRAP_ADMIN_PASSWORD"),
		DisableDefaultAdmin:    getenvBool("DISABLE_DEFAULT_ADMIN", false),

		ContactPerHour:    getenvInt("CONTACT_MAX_PER_HOUR", 5),
		TrustProxyHeaders: getenvBool("TRUST_PROXY_HEADERS", true),

		CORSAllowedOrigins: getenvList("CORS_ALLOWED_ORIGINS"),

		PluginDir:          getenv("PLUGIN_DIR", "./data/plugins"),
		PluginRunDir:       getenv("PLUGIN_RUN_DIR", filepath.Join(os.TempDir(), "pawcore-plugins")),
		PluginStartTimeout: dur("PLUGIN_START_TIMEOUT", 15*time.Second),

		FileServiceURL:     strings.TrimRight(os.Getenv("FILE_SERVICE_URL"), "/"),
		FileServiceProject: os.Getenv("FILE_SERVICE_PROJECT"),
		FileServiceSecret:  os.Getenv("FILE_SERVICE_SECRET"),
		FilePublicBucket:   getenv("FILE_PUBLIC_BUCKET", "pawcore-public"),

		JanitorInterval: dur("JANITOR_INTERVAL", time.Hour),
		TokenRetention:  dur("TOKEN_RETENTION", 7*24*time.Hour),
		AuditRetention:  dur("AUDIT_RETENTION", 0),
	}
	c.JWTIssuer = getenv("JWT_ISSUER", c.AppName)

	if len(c.JWTSecret) < 32 {
		errs = append(errs, "JWT_SECRET must be set to at least 32 characters (try: openssl rand -base64 48)")
	}
	if c.ContactPerHour < 1 {
		errs = append(errs, "CONTACT_MAX_PER_HOUR must be at least 1")
	}
	for i, o := range c.CORSAllowedOrigins {
		origin, err := normalizeOrigin(o)
		if err != nil {
			errs = append(errs, "CORS_ALLOWED_ORIGINS: "+err.Error())
			continue
		}
		c.CORSAllowedOrigins[i] = origin
	}
	if len(errs) > 0 {
		return nil, fmt.Errorf("config: %s", strings.Join(errs, "; "))
	}
	return c, nil
}

// normalizeOrigin accepts "*" or an origin (scheme, host and optional port, nothing else) and
// returns it lower-cased without a trailing slash. A browser sends exactly that form in its
// Origin header, so anything with a path, query or other scheme could never match.
func normalizeOrigin(s string) (string, error) {
	if s == "*" {
		return s, nil
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil ||
		(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("%q must look like https://admin.example.com (scheme, host, optional port, no path)", s)
	}
	return strings.ToLower(u.Scheme + "://" + u.Host), nil
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func getenvInt(key string, def int) int {
	if v, err := strconv.Atoi(os.Getenv(key)); err == nil {
		return v
	}
	return def
}

func getenvBool(key string, def bool) bool {
	if v, err := strconv.ParseBool(os.Getenv(key)); err == nil {
		return v
	}
	return def
}

// getenvList reads a comma separated list and drops empty items.
func getenvList(key string) []string {
	var out []string
	for _, v := range strings.Split(os.Getenv(key), ",") {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func getenvDuration(key string, def time.Duration) (time.Duration, error) {
	v := os.Getenv(key)
	if v == "" {
		return def, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil || d < 0 {
		return 0, fmt.Errorf("%s must be a duration such as 15s or 1m", key)
	}
	return d, nil
}
