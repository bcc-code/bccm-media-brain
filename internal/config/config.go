// Package config loads runtime configuration from environment variables.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"strconv"
	"strings"
)

// Config is the application configuration.
type Config struct {
	DatabaseURL string     // DATABASE_URL (required)
	HTTPAddr    string     // HTTP_ADDR (default ":8080")
	AutoMigrate bool       // AUTO_MIGRATE (default true)
	Playground  bool       // GRAPHQL_PLAYGROUND (default false): playground at / and schema introspection
	Debug       bool       // DEBUG (default false): enables /debug UI and dev-data API. Never in production.
	DebugUser   string     // DEBUG_USER: with DEBUG, requests that name no user act as this email (created as admin if missing)
	LogFormat   string     // LOG_FORMAT: "text" (default) or "json"
	LogLevel    slog.Level // LOG_LEVEL: debug|info|warn|error (default info)

	DebugAllowRemote bool // DEBUG_ALLOW_REMOTE (default false): with DEBUG, HTTP_ADDR may be reachable from other machines

	// Sign-in is done by a proxy in front of MediaBrain that forwards a signed JWT. The defaults
	// are what authentik's forward auth sends.
	AuthHeader         string // AUTH_HEADER (default "X-authentik-jwt"): header carrying the JWT
	AuthClientHeader   string // AUTH_CLIENT_HEADER: header in which the proxy reports its client's address, for the logs
	AuthTrustedProxies string // AUTH_TRUSTED_PROXIES: comma-separated IPs/CIDRs allowed to call /query
	AuthIssuer         string // AUTH_ISSUER: expected "iss"
	AuthAudience       string // AUTH_AUDIENCE: expected "aud"
	AuthJWKSURL        string // AUTH_JWKS_URL: where the proxy's signing keys are published
	AuthHS256Secret    string // AUTH_HS256_SECRET: shared secret of an issuer that signs with HS256 and publishes no keys
	AuthGroupsClaim    string // AUTH_GROUPS_CLAIM (default "groups"): claim listing SSO groups
	AuthUserGroup      string // AUTH_USER_GROUP: group whose members are let in as people
	AuthServiceGroup   string // AUTH_SERVICE_GROUP: group whose members are service accounts (optional: without it none can sign in)

	// Vidispine, from which assets are imported. Optional as a group.
	VidispineURL      string // VIDISPINE_URL: root of the Vidispine API, e.g. https://vidispine.example.com/API
	VidispineUsername string // VIDISPINE_USERNAME
	VidispinePassword string // VIDISPINE_PASSWORD

	// FlowsURL is flows' httpin, which starts workflows (scrub sheets). Optional: without it,
	// nothing is started. httpin has no sign-in, so it must only be reachable inside the network.
	FlowsURL string // FLOWS_URL: e.g. http://httpin:8083
}

// ErrVidispineIncomplete is returned when VIDISPINE_URL is set without credentials.
var ErrVidispineIncomplete = errors.New("config: VIDISPINE_URL needs VIDISPINE_USERNAME and VIDISPINE_PASSWORD")

// ErrAuthNotConfigured is returned when the AUTH_* settings are missing outside debug mode.
var ErrAuthNotConfigured = errors.New("config: AUTH_ISSUER, AUTH_AUDIENCE, AUTH_TRUSTED_PROXIES, AUTH_USER_GROUP and one of AUTH_JWKS_URL and AUTH_HS256_SECRET are required unless DEBUG=true")

// MinHS256Secret is the length of the HS256 key itself: a shorter secret can be guessed from
// one token.
const MinHS256Secret = 32

// ErrAuthSecretShort is returned for an AUTH_HS256_SECRET that is too short to sign with.
var ErrAuthSecretShort = errors.New("config: AUTH_HS256_SECRET must be at least 32 characters")

// ErrAuthGroupsEqual is returned when one group is named for both people and service accounts.
// The service group wins, so everyone would need an account made in advance.
var ErrAuthGroupsEqual = errors.New("config: AUTH_USER_GROUP and AUTH_SERVICE_GROUP must be different groups")

// AuthConfigured reports whether tokens can be verified.
func (c Config) AuthConfigured() bool {
	return c.AuthIssuer != "" && c.AuthAudience != "" && (c.AuthJWKSURL != "" || c.AuthHS256Secret != "") && c.AuthTrustedProxies != "" && c.AuthUserGroup != ""
}

// ErrDebugNotLocal is returned when debug mode would be reachable from other machines.
var ErrDebugNotLocal = errors.New("config: DEBUG=true needs HTTP_ADDR on a loopback address (for example 127.0.0.1:8080); set DEBUG_ALLOW_REMOTE=true to expose the debug API and the token-less sign-in to the network")

// Validate refuses to run without authentication unless debug mode provides the bypass, and
// refuses to offer that bypass to other machines unless that was asked for.
func (c Config) Validate() error {
	if !c.Debug && !c.AuthConfigured() {
		return ErrAuthNotConfigured
	}
	if c.AuthUserGroup != "" && c.AuthUserGroup == c.AuthServiceGroup {
		return ErrAuthGroupsEqual
	}
	if c.AuthHS256Secret != "" && len(c.AuthHS256Secret) < MinHS256Secret {
		return ErrAuthSecretShort
	}
	if c.Debug && !c.DebugAllowRemote && !LoopbackHost(c.HTTPAddr) {
		return ErrDebugNotLocal
	}
	return nil
}

// LoopbackHost reports whether a host or host:port names this machine only: "localhost" or a
// loopback IP. An empty host (":8080") listens on every interface, so it does not.
func LoopbackHost(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	addr, err := netip.ParseAddr(host)
	return err == nil && addr.Unmap().IsLoopback()
}

// ErrMissingDatabaseURL is returned when DATABASE_URL is not set.
var ErrMissingDatabaseURL = errors.New("config: DATABASE_URL is required")

// Load reads configuration from the process environment, falling back to a
// dotenv file (".env" in the working directory, or $MEDIABRAIN_ENV_FILE).
// Real environment variables always win over the file.
func Load() (Config, error) {
	path := ".env"
	if p, ok := os.LookupEnv(EnvFileVar); ok && p != "" {
		path = p
	}
	lookup, err := dotenvLookup(os.LookupEnv, path)
	if err != nil {
		return Config{}, err
	}
	return LoadFrom(lookup)
}

// LoadFrom reads configuration using the given lookup function.
func LoadFrom(lookup func(string) (string, bool)) (Config, error) {
	cfg := Config{HTTPAddr: ":8080", AutoMigrate: true, LogFormat: "text", AuthHeader: "X-authentik-jwt", AuthGroupsClaim: "groups"}

	url, ok := lookup("DATABASE_URL")
	if !ok || url == "" {
		return Config{}, ErrMissingDatabaseURL
	}
	cfg.DatabaseURL = url

	if v, ok := lookup("HTTP_ADDR"); ok && v != "" {
		cfg.HTTPAddr = v
	}
	var err error
	if cfg.AutoMigrate, err = boolEnv(lookup, "AUTO_MIGRATE", cfg.AutoMigrate); err != nil {
		return Config{}, err
	}
	if cfg.Playground, err = boolEnv(lookup, "GRAPHQL_PLAYGROUND", cfg.Playground); err != nil {
		return Config{}, err
	}
	if cfg.Debug, err = boolEnv(lookup, "DEBUG", cfg.Debug); err != nil {
		return Config{}, err
	}
	if cfg.DebugAllowRemote, err = boolEnv(lookup, "DEBUG_ALLOW_REMOTE", cfg.DebugAllowRemote); err != nil {
		return Config{}, err
	}
	if v, ok := lookup("LOG_FORMAT"); ok && v != "" {
		cfg.LogFormat = v
	}
	if v, ok := lookup("LOG_LEVEL"); ok && v != "" {
		if err := cfg.LogLevel.UnmarshalText([]byte(v)); err != nil {
			return Config{}, fmt.Errorf("config: LOG_LEVEL: %w", err)
		}
	}
	for key, dst := range map[string]*string{
		"DEBUG_USER":  &cfg.DebugUser,
		"AUTH_HEADER": &cfg.AuthHeader, "AUTH_CLIENT_HEADER": &cfg.AuthClientHeader, "AUTH_TRUSTED_PROXIES": &cfg.AuthTrustedProxies,
		"AUTH_ISSUER": &cfg.AuthIssuer, "AUTH_AUDIENCE": &cfg.AuthAudience,
		"AUTH_JWKS_URL": &cfg.AuthJWKSURL, "AUTH_HS256_SECRET": &cfg.AuthHS256Secret, "AUTH_GROUPS_CLAIM": &cfg.AuthGroupsClaim,
		"AUTH_USER_GROUP": &cfg.AuthUserGroup, "AUTH_SERVICE_GROUP": &cfg.AuthServiceGroup,
		"VIDISPINE_URL": &cfg.VidispineURL, "VIDISPINE_USERNAME": &cfg.VidispineUsername, "VIDISPINE_PASSWORD": &cfg.VidispinePassword,
		"FLOWS_URL": &cfg.FlowsURL,
	} {
		if v, ok := lookup(key); ok && v != "" {
			*dst = v
		}
	}
	if cfg.VidispineURL != "" && (cfg.VidispineUsername == "" || cfg.VidispinePassword == "") {
		return Config{}, ErrVidispineIncomplete
	}
	return cfg, nil
}

func boolEnv(lookup func(string) (string, bool), key string, def bool) (bool, error) {
	v, ok := lookup(key)
	if !ok || v == "" {
		return def, nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return false, fmt.Errorf("config: %s: %w", key, err)
	}
	return b, nil
}
