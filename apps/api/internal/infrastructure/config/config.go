// Package config provides configuration loading from environment variables.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/capacity"
)

// SigningConfig holds request signing configuration.
type SigningConfig struct {
	TimestampWindow       int
	MaxCacheSize          int
	GracePeriod           int
	Enabled               bool
	AllowUnsignedFallback bool
}

// DefaultSigningConfig returns default signing configuration.
func DefaultSigningConfig() SigningConfig {
	return SigningConfig{
		Enabled:               false,
		TimestampWindow:       300,
		MaxCacheSize:          100000,
		GracePeriod:           86400,
		AllowUnsignedFallback: false,
	}
}

// LoadSigningConfig loads signing configuration from environment.
func LoadSigningConfig() SigningConfig {
	cfg := DefaultSigningConfig()

	if v := os.Getenv("REQUEST_SIGNING_ENABLED"); v != "" {
		cfg.Enabled = v == "true" || v == "1" || v == "yes"
	}

	if v := os.Getenv("SIGNING_TIMESTAMP_WINDOW"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.TimestampWindow = n
		}
	}

	if v := os.Getenv("SIGNING_MAX_CACHE_SIZE"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.MaxCacheSize = n
		}
	}

	if v := os.Getenv("SIGNING_GRACE_PERIOD"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.GracePeriod = n
		}
	}

	if v := os.Getenv("ALLOW_UNSIGNED_FALLBACK"); v != "" {
		cfg.AllowUnsignedFallback = v == "true" || v == "1" || v == "yes"
	}

	return cfg
}

// Config holds all application configuration loaded from environment variables.
type Config struct {
	APIKeys                       map[string]string
	SlackConfig                   SlackConfig
	PagerDutyAPIURL               string
	TelemetryDropPolicy           string
	GitHubWebhookSecret           string
	GitHubOAuthClientSecret       string
	FirebaseCreds                 string
	PublicDir                     string
	FrontendURL                   string
	BinDir                        string
	Port                          string
	BindAddr                      string
	BaseURL                       string
	EmailFrom                     string
	DataDir                       string
	GoogleOAuthClientSecret       string
	GoogleOAuthClientID           string
	FirebaseAppID                 string
	GitHubReleaseToken            string
	AuditLogPath                  string
	VAPIDPublicKey                string
	JWTSecret                     string
	GitHubOAuthClientID           string
	SlackOAuthClientID            string
	SlackOAuthClientSecret        string
	PagerDutyOAuthClientID        string
	PagerDutyOAuthClientSecret    string
	PagerDutyOAuthAuthorizeURL    string
	PagerDutyOAuthTokenURL        string
	PagerDutyOAuthRedirectURL     string
	InstanceAdmins                string
	MetricsBindAddr               string
	MetricsToken                  string
	VAPIDPrivateKey               string
	VAPIDSubject                  string
	Env                           string
	DatabaseURL                   string
	DatabaseBackend               string
	TursoDatabaseURL              string
	TursoAuthToken                string
	ServerSigningKey              string
	DeploymentMode                string
	ShardDatabaseDir              string
	DeviceSecret                  string
	SessionSecret                 string
	BrevoAPIKey                   string
	ServerAPIToken                string
	GitHubReleaseRepo             string
	EmailFromName                 string
	ComplianceCountryHeader       string
	DeploymentRegion              string
	DeploymentAllowedCountries    []string
	GeoIPDBPath                   string
	AuditLogSeparateDBPath        string
	APIKeyPrefix                  string
	TurnstileSecret               string
	ShardTokens                   []string
	ShardURLs                     []string
	PagerDutyOAuthScopes          []string
	AllowedOrigins                []string
	MetricsAllowedCIDRs           []string
	TrustedProxies                []string
	AlertConfig                   AlertConfig
	DiagnosticsConfig             DiagnosticsConfig
	JWTDuration                   time.Duration
	WSMaxConnections              int
	CacheTTLSeconds               int
	DatabaseConnMaxLifetime       time.Duration
	DatabaseConnMaxIdleTime       time.Duration
	DatabaseRequestTimeout        time.Duration
	DatabaseHealthCheckPeriod     time.Duration
	EmbeddedReplicaDir            string
	EmbeddedReplicaSyncInterval   time.Duration
	MaxAllOrigins                 int
	RateLimitPerMin               int
	AuthRateLimitMin              int
	TenantRateLimitMin            int
	MaxDevicesPerEstate           int
	MaxDevicesPerOrganization     int
	TelemetryBatchRows            int
	TelemetryFlushMS              int
	TelemetryQueueCap             int
	ShardCount                    int
	TelemetryWriteRetryMax        int
	NonceCacheTTL                 time.Duration
	TelemetryRollupInterval       time.Duration
	TelemetryRawRetention         time.Duration
	TelemetryRollup1mRetention    time.Duration
	TelemetryRollup15mRetention   time.Duration
	TelemetryRollup1hRetention    time.Duration
	TelemetryRollup1dRetention    time.Duration
	TelemetrySubscribeFlushMS     int
	MQMaxPerDevice                int
	MQGlobalCap                   int
	MQMaxAgeHours                 int
	WSReadBufferBytes             int
	WSWriteBufferBytes            int
	HMACWindow                    time.Duration
	ShardHealthInterval           time.Duration
	ShardBreakerThreshold         int
	ShardBreakerCooldown          time.Duration
	DBMaxOpenConnsPerShard        int
	DBMaxIdleConnsPerShard        int
	DatabaseMaxOpenConns          int
	MaxKeyNameLength              int
	DatabaseMaxIdleConns          int
	AuthMaxConcurrent             int
	PTYMaxSessions                int
	SubscriptionWorkers           int
	MonthlyKeyLimit               int
	SessionMaxAge                 int
	SessionTTL                    time.Duration
	DeviceDeletionIntervalMinutes int
	PasswordResetTokenExpiry      time.Duration
	EmailVerifyTokenExpiry        time.Duration
	AuthArgon2MemoryKB            uint32
	AuthArgon2Iterations          uint32
	AllowKeyRenaming              bool
	TelemetryShardingEnabled      bool
	ShardCountSet                 bool
	RequireKeyName                bool
	AuthArgon2Parallelism         uint8
	EnableUsageTracking           bool
	DeviceDeletionEnabled         bool
	EnforceHMAC                   bool
	RequireMFAForCriticalCommands bool
	MFATrustSSO                   bool
	AuditLogSeparateDB            bool
	EnablePprof                   bool
	AllowPrivateWebhooks          bool
	MetricsEnabled                bool
}

// DiagnosticsConfig holds configuration for the diagnostics API.
type DiagnosticsConfig struct {
	OfflineThresholdMinutes   int
	FCMTokenExpiryDays        int
	InspectionCacheTTLSeconds int
	TelemetryRetentionDays    int
}

type AlertConfig struct {
	WebhookSecret    string
	EvalIntervalSecs int
	MetricWindowSecs int
}

func DefaultAlertConfig() AlertConfig {
	return AlertConfig{EvalIntervalSecs: 60, MetricWindowSecs: 3600}
}

func LoadAlertConfig() AlertConfig {
	cfg := DefaultAlertConfig()
	cfg.WebhookSecret = os.Getenv("ALERT_WEBHOOK_SECRET")
	if v := os.Getenv("ALERT_EVAL_INTERVAL_SECONDS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			cfg.EvalIntervalSecs = n
		}
	}
	if v := os.Getenv("ALERT_METRIC_WINDOW_SECONDS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			cfg.MetricWindowSecs = n
		}
	}
	return cfg
}

// SlackConfig holds a single org-wide Slack contact point; if WebhookURL is
// set, the server registers it at boot (see api_main.go) so alerts flow to
// Slack without manual provisioning.
type SlackConfig struct {
	WebhookURL string
	Channel    string
	Username   string
	OrgName    string
}

func LoadSlackConfig() SlackConfig {
	return SlackConfig{
		WebhookURL: os.Getenv("SLACK_WEBHOOK_URL"),
		Channel:    os.Getenv("SLACK_CHANNEL"),
		Username:   os.Getenv("SLACK_USERNAME"),
		OrgName:    os.Getenv("SLACK_ORG_NAME"),
	}
}

// DefaultSlackConfig returns the default Slack config (empty = not configured).
func DefaultSlackConfig() SlackConfig {
	return SlackConfig{}
}

// DefaultDiagnosticsConfig returns default diagnostics configuration.
func DefaultDiagnosticsConfig() DiagnosticsConfig {
	return DiagnosticsConfig{
		OfflineThresholdMinutes:   5,
		FCMTokenExpiryDays:        30,
		InspectionCacheTTLSeconds: 10,
		TelemetryRetentionDays:    7,
	}
}

// LoadDiagnosticsConfig loads diagnostics configuration from environment.
func LoadDiagnosticsConfig() DiagnosticsConfig {
	cfg := DefaultDiagnosticsConfig()

	if v := os.Getenv("DIAG_OFFLINE_THRESHOLD_MINUTES"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			cfg.OfflineThresholdMinutes = n
		}
	}

	if v := os.Getenv("DIAG_FCM_TOKEN_EXPIRY_DAYS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			cfg.FCMTokenExpiryDays = n
		}
	}

	if v := os.Getenv("DIAG_INSPECTION_CACHE_TTL_SECONDS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			cfg.InspectionCacheTTLSeconds = n
		}
	}

	if v := os.Getenv("DIAG_TELEMETRY_RETENTION_DAYS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			cfg.TelemetryRetentionDays = n
		}
	}

	return cfg
}

// Load reads configuration from environment variables and returns a Config struct.

// rather than failing on first request.
//
//nolint:funlen // the configuration table is intentionally linear.
func Load() (Config, error) {
	// Raise the fd soft limit and set GOMEMLIMIT from the VM before any limit is
	// derived, so auto-sized caps reflect the host rather than the process default.
	capacity.Configure()

	jwtDuration, err := parseJWTDuration()
	if err != nil {
		return Config{}, err
	}

	sessionMaxAge, err := parseSessionMaxAge()
	if err != nil {
		return Config{}, err
	}

	sessionTTL, err := parseSessionTTL()
	if err != nil {
		return Config{}, err
	}

	emailVerifyExpiry, err := parseEmailVerifyExpiry()
	if err != nil {
		return Config{}, err
	}

	passwordResetExpiry, err := parsePasswordResetExpiry()
	if err != nil {
		return Config{}, err
	}

	c := Config{
		Port: get("PORT", "3000"),
		// BindAddr is the interface the API listens on. Default 0.0.0.0 so a
		// container/behind-proxy deployment works out of the box; set BIND_ADDR to
		// a specific address (e.g. 127.0.0.1) when a local reverse proxy is the only
		// intended entry point, or to a private interface address on a multi-homed host.
		BindAddr:                   get("BIND_ADDR", "0.0.0.0"),
		Env:                        get("NODE_ENV", get("GO_ENV", "development")),
		DatabaseURL:                get("DATABASE_URL", "./data/vyzorix.db"),
		DatabaseBackend:            get("DATABASE_BACKEND", "auto"),
		TursoDatabaseURL:           os.Getenv("TURSO_DB_URL"),
		TursoAuthToken:             os.Getenv("TURSO_AUTH_TOKEN"),
		DatabaseMaxOpenConns:       getenvInt("DATABASE_MAX_OPEN_CONNS", 16),
		DatabaseMaxIdleConns:       getenvInt("DATABASE_MAX_IDLE_CONNS", 8),
		DatabaseConnMaxLifetime:    parseDurationEnv("DATABASE_CONN_MAX_LIFETIME", 30*time.Minute),
		DatabaseConnMaxIdleTime:    parseDurationEnv("DATABASE_CONN_MAX_IDLE_TIME", 5*time.Minute),
		DatabaseRequestTimeout:     parseDurationEnv("DATABASE_REQUEST_TIMEOUT", 15*time.Second),
		DatabaseHealthCheckPeriod:  parseDurationEnv("DATABASE_HEALTH_CHECK_PERIOD", 30*time.Second),
		EmbeddedReplicaDir:         os.Getenv("EMBEDDED_REPLICA_DIR"),
		EmbeddedReplicaSyncInterval: parseDurationEnv("EMBEDDED_REPLICA_SYNC_INTERVAL", 5*time.Second),
		DataDir:                    get("VYZORIX_API_DIR", "./data"),
		BinDir:                     get("VYZORIX_BIN_DIR", "./bin"),
		PublicDir:                  get("VYZORIX_PUBLIC_DIR", "./public"),
		FirebaseCreds:              os.Getenv("FIREBASE_CREDENTIALS"),
		ServerAPIToken:             os.Getenv("SERVER_API_TOKEN"),
		APIKeyPrefix:               get("API_KEY_PREFIX", "vxyz"),
		MonthlyKeyLimit:            20,
		MaxKeyNameLength:           64,
		RequireKeyName:             true,
		AllowKeyRenaming:           true,
		EnableUsageTracking:        true,
		JWTSecret:                  os.Getenv("JWT_SECRET"),
		SessionSecret:              os.Getenv("SESSION_SECRET"),
		SessionMaxAge:              sessionMaxAge,
		SessionTTL:                 sessionTTL,
		AllowedOrigins:             splitCSV(get("ALLOWED_ORIGINS", "")), // Default empty: fail-closed. Set ALLOWED_ORIGINS explicitly in production.
		HMACWindow:                 30 * time.Second,
		NonceCacheTTL:              1 * time.Hour,
		GoogleOAuthClientID:        os.Getenv("GOOGLE_OAUTH_CLIENT_ID"),
		GoogleOAuthClientSecret:    os.Getenv("GOOGLE_OAUTH_CLIENT_SECRET"),
		GitHubOAuthClientID:        os.Getenv("GITHUB_OAUTH_CLIENT_ID"),
		GitHubOAuthClientSecret:    os.Getenv("GITHUB_OAUTH_CLIENT_SECRET"),
		SlackOAuthClientID:         os.Getenv("SLACK_OAUTH_CLIENT_ID"),
		SlackOAuthClientSecret:     os.Getenv("SLACK_OAUTH_CLIENT_SECRET"),
		PagerDutyOAuthClientID:     os.Getenv("PAGERDUTY_OAUTH_CLIENT_ID"),
		PagerDutyOAuthClientSecret: os.Getenv("PAGERDUTY_OAUTH_CLIENT_SECRET"),
		PagerDutyOAuthAuthorizeURL: os.Getenv("PAGERDUTY_OAUTH_AUTHORIZE_URL"),
		PagerDutyOAuthTokenURL:     os.Getenv("PAGERDUTY_OAUTH_TOKEN_URL"),
		PagerDutyOAuthRedirectURL:  os.Getenv("PAGERDUTY_OAUTH_REDIRECT_URL"),
		PagerDutyAPIURL:            os.Getenv("PAGERDUTY_API_URL"),
		PagerDutyOAuthScopes:       splitCSV(os.Getenv("PAGERDUTY_OAUTH_SCOPES")),
		VAPIDPublicKey:             os.Getenv("VAPID_PUBLIC_KEY"),
		VAPIDPrivateKey:            os.Getenv("VAPID_PRIVATE_KEY"),
		VAPIDSubject:               os.Getenv("VAPID_SUBJECT"),
		GitHubReleaseRepo:          os.Getenv("GITHUB_RELEASE_REPO"),
		// GITHUB_RELEASE_TOKEN, falling back to GITHUB_TOKEN. A public release repo
		// needs no token (the anonymous GitHub API works); a private one does, and
		// the deployment sets GITHUB_TOKEN, so both names are accepted.
		GitHubReleaseToken:         firstNonEmpty(os.Getenv("GITHUB_RELEASE_TOKEN"), os.Getenv("GITHUB_TOKEN")),
		GitHubWebhookSecret:        os.Getenv("GITHUB_WEBHOOK_SECRET"),
		BaseURL:                    get("BASE_URL", "http://localhost:3000"),
		FrontendURL:                get("FRONTEND_URL", "http://localhost:5173"),
		InstanceAdmins:             os.Getenv("VYZORIX_INSTANCE_ADMINS"),
		BrevoAPIKey:                os.Getenv("BREVO_API_KEY"),
		EmailFrom:                  get("EMAIL_FROM", "noreply@api-vyzorix.de5.net"),
		EmailFromName:              get("EMAIL_FROM_NAME", "Vyzorix"),
		ComplianceCountryHeader:    get("COMPLIANCE_COUNTRY_HEADER", "CF-IPCountry"),
		DeploymentRegion:           os.Getenv("DEPLOYMENT_REGION"),
		DeploymentAllowedCountries: splitCSV(os.Getenv("DEPLOYMENT_ALLOWED_COUNTRIES")),
		GeoIPDBPath:                os.Getenv("GEOIP_DB_PATH"),
		JWTDuration:                jwtDuration,
		EmailVerifyTokenExpiry:     emailVerifyExpiry,
		PasswordResetTokenExpiry:   passwordResetExpiry,
		EnablePprof:                getBool("ENABLE_PPROF", false),
		AllowPrivateWebhooks:       getBool("ALLOW_PRIVATE_WEBHOOKS", false) && !strings.EqualFold(get("NODE_ENV", get("GO_ENV", "development")), "production"),
		MetricsEnabled:             getBool("METRICS_ENABLED", true),
		MetricsToken:               get("METRICS_TOKEN", ""),
		MetricsAllowedCIDRs:        splitCSV(get("METRICS_ALLOWED_CIDRS", "")),
		MetricsBindAddr:            get("METRICS_BIND_ADDR", "127.0.0.1"),
		// Empty trusts no proxy, so ClientIP is the real peer (not spoofable via XFF).
		TrustedProxies:         splitCSV(get("TRUSTED_PROXIES", "")),
		CacheTTLSeconds:        getInt("CACHE_TTL_SECONDS", 30),
		AuditLogPath:           get("AUDIT_LOG_PATH", "./data/audit.log"),
		AuditLogSeparateDB:     getBool("AUDIT_LOG_SEPARATE_DB", false),
		AuditLogSeparateDBPath: get("AUDIT_LOG_SEPARATE_DB_PATH", "./data/audit/audit.db"),
		DiagnosticsConfig:      LoadDiagnosticsConfig(),
		AlertConfig:            LoadAlertConfig(),
		SlackConfig:            LoadSlackConfig(),
		RateLimitPerMin:        getenvInt("RATE_LIMIT_REQUESTS", 6000),
		AuthRateLimitMin:       getenvInt("AUTH_RATE_LIMIT_REQUESTS", 300),
		// Authenticated tenant routes are a browser's normal traffic, not a login
		// attempt, so they get their own budget well above the auth one.
		TenantRateLimitMin:          getenvInt("TENANT_RATE_LIMIT_REQUESTS", 6000),
		MaxDevicesPerEstate:         getenvInt("MAX_DEVICES_PER_ESTATE", 100),
		MaxDevicesPerOrganization:   deviceOrgLimit(),
		TelemetryBatchRows:          getenvInt("TELEMETRY_BATCH_ROWS", 500),
		TelemetryFlushMS:            getenvInt("TELEMETRY_FLUSH_MS", 100),
		TelemetryQueueCap:           getenvInt("TELEMETRY_QUEUE_CAP", 300000),
		TelemetryDropPolicy:         get("TELEMETRY_DROP_POLICY", "oldest"),
		TelemetryWriteRetryMax:      getenvInt("TELEMETRY_WRITE_RETRY_MAX", 5),
		TelemetryShardingEnabled:    getBool("TELEMETRY_SHARDING_ENABLED", true),
		TelemetryRollupInterval:     time.Duration(getenvInt("TELEMETRY_ROLLUP_INTERVAL_SECONDS", 60)) * time.Second,
		TelemetryRawRetention:       time.Duration(getenvInt("TELEMETRY_RAW_RETENTION_HOURS", 2)) * time.Hour,
		TelemetryRollup1mRetention:  time.Duration(getenvInt("TELEMETRY_ROLLUP_1M_RETENTION_HOURS", 24)) * time.Hour,
		TelemetryRollup15mRetention: time.Duration(getenvInt("TELEMETRY_ROLLUP_15M_RETENTION_DAYS", 30)) * 24 * time.Hour,
		TelemetryRollup1hRetention:  time.Duration(getenvInt("TELEMETRY_ROLLUP_1H_RETENTION_DAYS", 90)) * 24 * time.Hour,
		TelemetryRollup1dRetention:  time.Duration(getenvInt("TELEMETRY_ROLLUP_1D_RETENTION_DAYS", 730)) * 24 * time.Hour,
		TelemetrySubscribeFlushMS:   getenvInt("TELEMETRY_SUBSCRIBE_FLUSH_MS", 1000),
		MQMaxPerDevice:              getenvInt("MQ_MAX_PER_DEVICE", 1000),
		MQMaxAgeHours:               getenvInt("MQ_MAX_AGE_HOURS", 168),
		WSReadBufferBytes:           getenvInt("WS_READ_BUFFER_BYTES", 4096),
		WSWriteBufferBytes:          getenvInt("WS_WRITE_BUFFER_BYTES", 4096),
		WSMaxConnections:            getenvInt("WS_MAX_CONNECTIONS", 0),
		ShardHealthInterval:         time.Duration(getenvInt("SHARD_HEALTH_INTERVAL_MS", 5000)) * time.Millisecond,
		ShardBreakerThreshold:       getenvInt("SHARD_BREAKER_THRESHOLD", 5),
		ShardBreakerCooldown:        time.Duration(getenvInt("SHARD_BREAKER_COOLDOWN_MS", 30000)) * time.Millisecond,
		DBMaxOpenConnsPerShard:      getenvInt("DB_MAX_OPEN_CONNS_PER_SHARD", 50),
		DBMaxIdleConnsPerShard:      getenvInt("DB_MAX_IDLE_CONNS_PER_SHARD", 25),
		AuthArgon2MemoryKB:          uint32(getenvInt("AUTH_ARGON2_MEMORY_KB", 65536)),
		AuthArgon2Iterations:        uint32(getenvInt("AUTH_ARGON2_ITERATIONS", 3)),
		AuthArgon2Parallelism:       uint8(getenvInt("AUTH_ARGON2_PARALLELISM", 4)),
		AuthMaxConcurrent:           getenvInt("AUTH_MAX_CONCURRENT", 0),
		PTYMaxSessions:              getenvInt("PTY_MAX_SESSIONS", 0),
		SubscriptionWorkers:         getenvInt("SUBSCRIPTION_WORKERS", 0),
	}

	c.APIKeys = loadAPIKeys()

	// Auto-sized caps: 0 means "derive from the VM". An explicit value always wins.
	if c.WSMaxConnections <= 0 {
		c.WSMaxConnections = capacity.MaxWSConnections()
	}
	if c.AuthMaxConcurrent <= 0 {
		c.AuthMaxConcurrent = capacity.AuthConcurrency(c.AuthArgon2MemoryKB)
	}
	if c.PTYMaxSessions <= 0 {
		c.PTYMaxSessions = capacity.MaxPTYSessions()
	}
	if c.SubscriptionWorkers <= 0 {
		c.SubscriptionWorkers = capacity.SubscriptionWorkers()
	}

	enforceDefault := strings.EqualFold(c.Env, "production")
	c.EnforceHMAC = getBool("ENFORCE_HMAC", enforceDefault)

	// Critical-tier commands require an MFA-verified session by default. A
	// deployment can opt out with REQUIRE_MFA_FOR_CRITICAL=false — the case this
	// exists for is a self-hosted user with no second factor, for whom the
	// terminal (PTY_SESSION_OPEN is critical) would otherwise be unreachable.
	c.RequireMFAForCriticalCommands = getBool("REQUIRE_MFA_FOR_CRITICAL", true)
	// SSO providers are treated as the second factor by default: Google, GitHub
	// and organisation OIDC already authenticated the person. Set
	// MFA_TRUST_SSO=false to require the app TOTP step after SSO too.
	c.MFATrustSSO = getBool("MFA_TRUST_SSO", true)

	hmacWindow, err := parseHMACWindow()
	if err != nil {
		return c, err
	}
	c.HMACWindow = hmacWindow

	if err := Err(ValidateConfig(&c)); err != nil {
		return c, err
	}

	if err := parseDeviceDeletionConfig(&c); err != nil {
		return c, err
	}

	c.DeviceSecret = os.Getenv("DEVICE_SECRET")

	// The server's signing key. Loaded from a file path rather than an env var:
	// a PEM key is multi-line, and an env var holding one is awkward to set and
	// easy to mangle. An unset path leaves it empty, which disables keypair signing
	// rather than failing startup — see the note in ServerSigningKey.
	if keyPath := os.Getenv("SERVER_SIGNING_KEY_PATH"); keyPath != "" {
		if pem, readErr := os.ReadFile(keyPath); readErr == nil {
			c.ServerSigningKey = string(pem)
		}
	}
	if c.ServerSigningKey == "" {
		c.ServerSigningKey = os.Getenv("SERVER_SIGNING_KEY")
	}
	c.FirebaseAppID = os.Getenv("FIREBASE_APP_ID")

	// Sharding. SHARD_COUNT is required at API startup; Load keeps a default of 1
	// so unit tests and tooling that do not start the API still work. The wire
	// layer refuses to start when ShardCountSet is false.
	shardCount, shardSet, shardErr := parseShardCount()
	if shardErr != nil {
		return c, shardErr
	}
	c.ShardCount = shardCount
	c.ShardCountSet = shardSet
	c.ShardDatabaseDir = os.Getenv("SHARD_DATABASE_DIR")
	c.ShardURLs, c.ShardTokens = parseShardEndpoints(shardCount)

	return c, nil
}

// parseJWTDuration parses JWT_DURATION_HOURS environment variable.
func parseJWTDuration() (time.Duration, error) {
	v := os.Getenv("JWT_DURATION_HOURS")
	if v == "" {
		return 7 * 24 * time.Hour, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("JWT_DURATION_HOURS must be a valid integer: %w", err)
	}
	if n <= 0 {
		return 0, errors.New("JWT_DURATION_HOURS must be positive")
	}
	if n > 8760 {
		return 0, errors.New("JWT_DURATION_HOURS exceeds maximum of 8760 (1 year)")
	}
	return time.Duration(n) * time.Hour, nil
}

// parseSessionMaxAge parses SESSION_MAX_AGE_SECONDS environment variable.
func parseSessionMaxAge() (int, error) {
	v := os.Getenv("SESSION_MAX_AGE_SECONDS")
	if v == "" {
		return 86400, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("SESSION_MAX_AGE_SECONDS must be a valid integer: %w", err)
	}
	if n <= 0 {
		return 0, errors.New("SESSION_MAX_AGE_SECONDS must be positive")
	}
	if n > 1209600 {
		return 0, errors.New("SESSION_MAX_AGE_SECONDS exceeds maximum of 1209600 (14 days)")
	}
	return n, nil
}

// defaultSessionTTL is the absolute session lifetime when SESSION_TTL_HOURS is
// unset. Seven days matches the historical hard-coded value.
const defaultSessionTTL = 7 * 24 * time.Hour

// parseSessionTTL parses SESSION_TTL_HOURS, the absolute lifetime of a session.
// A value of 0 is rejected: "never expire" is a per-session setting, not a
// deployment-wide one.
func parseSessionTTL() (time.Duration, error) {
	v := strings.TrimSpace(os.Getenv("SESSION_TTL_HOURS"))
	if v == "" {
		return defaultSessionTTL, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("SESSION_TTL_HOURS must be a valid integer: %w", err)
	}
	if n <= 0 {
		return 0, errors.New("SESSION_TTL_HOURS must be positive")
	}
	return time.Duration(n) * time.Hour, nil
}

// parseEmailVerifyExpiry parses EMAIL_VERIFY_TOKEN_EXPIRY_HOURS environment variable.
func parseEmailVerifyExpiry() (time.Duration, error) {
	v := os.Getenv("EMAIL_VERIFY_TOKEN_EXPIRY_HOURS")
	if v == "" {
		return 24 * time.Hour, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("EMAIL_VERIFY_TOKEN_EXPIRY_HOURS must be a valid integer: %w", err)
	}
	if n <= 0 {
		return 0, errors.New("EMAIL_VERIFY_TOKEN_EXPIRY_HOURS must be positive")
	}
	if n > 168 {
		return 0, errors.New("EMAIL_VERIFY_TOKEN_EXPIRY_HOURS exceeds maximum of 168 (7 days)")
	}
	return time.Duration(n) * time.Hour, nil
}

// parsePasswordResetExpiry parses PASSWORD_RESET_TOKEN_EXPIRY_MINUTES environment variable.
func parsePasswordResetExpiry() (time.Duration, error) {
	v := os.Getenv("PASSWORD_RESET_TOKEN_EXPIRY_MINUTES")
	if v == "" {
		return time.Hour, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("PASSWORD_RESET_TOKEN_EXPIRY_MINUTES must be a valid integer: %w", err)
	}
	if n <= 0 {
		return 0, errors.New("PASSWORD_RESET_TOKEN_EXPIRY_MINUTES must be positive")
	}
	if n > 1440 {
		return 0, errors.New("PASSWORD_RESET_TOKEN_EXPIRY_MINUTES exceeds maximum of 1440 (24 hours)")
	}
	return time.Duration(n) * time.Minute, nil
}

// parseHMACWindow parses HMAC_WINDOW_SECONDS environment variable.
func parseHMACWindow() (time.Duration, error) {
	v := os.Getenv("HMAC_WINDOW_SECONDS")
	if v == "" {
		return 30 * time.Second, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("invalid HMAC_WINDOW_SECONDS: %q", v)
	}
	if n > 300 {
		return 0, fmt.Errorf("HMAC_WINDOW_SECONDS exceeds maximum of 300 (5 minutes)")
	}
	return time.Duration(n) * time.Second, nil
}

// ResolvedDatabaseBackend determines which storage backend will be used given.
// the configured DATABASE_BACKEND and the presence of Turso credentials.
// "auto" selects turso when TURSO_DB_URL is set, otherwise sqlite.
func (c *Config) ResolvedDatabaseBackend() string {
	switch strings.ToLower(strings.TrimSpace(c.DatabaseBackend)) {
	case "sqlite":
		return "sqlite"
	case "turso":
		return "turso"
	default: // "auto" or unset.
		if c.TursoDatabaseURL != "" {
			return "turso"
		}
		return "sqlite"
	}
}

// validateDatabaseConfig validates the database backend selection and the.
// credentials required by the chosen backend.

// validatePort validates the port configuration.

// parseDeviceDeletionConfig parses device deletion configuration.
func parseDeviceDeletionConfig(c *Config) error {
	c.DeviceDeletionEnabled = getBool("DEVICE_DELETION_ENABLED", false)
	c.DeviceDeletionIntervalMinutes = getenvInt("DEVICE_DELETION_INTERVAL_MINUTES", 5)

	if c.DeviceDeletionIntervalMinutes < 1 {
		return errors.New("DEVICE_DELETION_INTERVAL_MINUTES must be at least 1")
	}
	if c.DeviceDeletionIntervalMinutes > 60 {
		return errors.New("DEVICE_DELETION_INTERVAL_MINUTES exceeds maximum of 60 (1 hour)")
	}
	return nil
}

func get(k, fallback string) string {
	v := os.Getenv(k)
	if v != "" {
		return strings.TrimSpace(v)
	}

	return fallback
}

// parseDurationEnv parses a Go duration string (e.g. "30s", "5m", "1h") with a.
// fallback default. Falls back when unset or unparseable.
func parseDurationEnv(k string, fallback time.Duration) time.Duration {
	v := strings.TrimSpace(os.Getenv(k))
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return fallback
	}
	return d
}

func getInt(k string, fallback int) int {
	v := strings.TrimSpace(os.Getenv(k))
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

// firstNonEmpty returns the first non-empty value, for an env var with a
// preferred name and a fallback name.
func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}

	return ""
}

func getBool(k string, fallback bool) bool {
	v := strings.TrimSpace(os.Getenv(k))
	if v == "" {
		return fallback
	}

	b, err := strconv.ParseBool(v)
	if err != nil {
		return fallback
	}

	return b
}

func getenvInt(k string, fallback int) int {
	v := strings.TrimSpace(os.Getenv(k))
	if v == "" {
		return fallback
	}

	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}

	return n
}

func splitCSV(v string) []string {
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))

	for _, p := range parts {
		if s := strings.TrimSpace(p); s != "" {
			out = append(out, s)
		}
	}

	return out
}

// loadAPIKeys loads API keys from environment variables.
// Supports multiple keys for rotation: API_KEY_<id>=<value>.
// Example: API_KEY_primary=abc123, API_KEY_backup=def456.
func loadAPIKeys() map[string]string {
	keys := make(map[string]string)
	prefix := "API_KEY_"

	for _, env := range os.Environ() {
		if !strings.HasPrefix(env, prefix) {
			continue
		}
		// Parse KEY=VALUE.
		if idx := strings.Index(env, "="); idx > 0 {
			keyID := env[len(prefix):idx]
			keyValue := env[idx+1:]
			if keyID != "" && keyValue != "" {
				keys[keyID] = keyValue
			}
		}
	}

	return keys
}

// deviceOrgLimit resolves the per-organisation device cap. The explicit
// MAX_DEVICES_PER_ORGANIZATION wins; QUOTA_MAX_DEVICES is kept as the legacy
// alias. 0 means unlimited. The default is 500 so an estate that includes a
// farm can hold a full farm per organisation.
func deviceOrgLimit() int {
	if v := getenvInt("MAX_DEVICES_PER_ORGANIZATION", -1); v >= 0 {
		return v
	}
	return getenvInt("QUOTA_MAX_DEVICES", 500)
}

// parseShardCount reads SHARD_COUNT. Unset means "not configured" (default 1);
// the API refuses to start unless it is set explicitly.
func parseShardCount() (int, bool, error) {
	raw := strings.TrimSpace(os.Getenv("SHARD_COUNT"))
	if raw == "" {
		return 1, false, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > 64 {
		return 0, true, fmt.Errorf("SHARD_COUNT must be an integer between 1 and 64, got %q", raw)
	}
	return n, true, nil
}

// parseShardEndpoints reads the optional per-shard Turso endpoints.
func parseShardEndpoints(n int) ([]string, []string) {
	urls := make([]string, n)
	tokens := make([]string, n)
	for i := 0; i < n; i++ {
		urls[i] = os.Getenv(fmt.Sprintf("TURSO_SHARD_%d_URL", i))
		tokens[i] = os.Getenv(fmt.Sprintf("TURSO_SHARD_%d_TOKEN", i))
	}
	return urls, tokens
}
