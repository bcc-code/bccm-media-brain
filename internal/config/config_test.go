package config

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func env(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) { v, ok := m[k]; return v, ok }
}

func TestLoadFrom(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		want    Config
		wantErr error
		anyErr  bool
	}{
		{name: "missing url", env: map[string]string{}, wantErr: ErrMissingDatabaseURL},
		{name: "empty url", env: map[string]string{"DATABASE_URL": ""}, wantErr: ErrMissingDatabaseURL},
		{
			name: "defaults",
			env:  map[string]string{"DATABASE_URL": "postgres://x"},
			want: Config{DatabaseURL: "postgres://x", HTTPAddr: ":8080", AutoMigrate: true, LogFormat: "text", AuthHeader: "X-authentik-jwt", AuthGroupsClaim: "groups"},
		},
		{
			name: "overrides",
			env: map[string]string{
				"DATABASE_URL": "postgres://x", "HTTP_ADDR": ":9000",
				"AUTO_MIGRATE": "false", "GRAPHQL_PLAYGROUND": "1", "DEBUG": "true", "DEBUG_USER": "dev@example.test", "DEBUG_ALLOW_REMOTE": "true",
				"LOG_FORMAT": "json", "LOG_LEVEL": "debug",
				"AUTH_HEADER": "X-Token", "AUTH_USER_GROUP": "people", "AUTH_SERVICE_GROUP": "machines", "AUTH_TRUSTED_PROXIES": "10.0.0.0/8", "AUTH_ISSUER": "https://idp",
				"AUTH_AUDIENCE": "mb", "AUTH_JWKS_URL": "https://idp/keys", "AUTH_GROUPS_CLAIM": "roles", "AUTH_CLIENT_HEADER": "X-Real-IP",
				"AUTH_HS256_SECRET": "shared",
			},
			want: Config{
				DatabaseURL: "postgres://x", HTTPAddr: ":9000", Debug: true, DebugUser: "dev@example.test", DebugAllowRemote: true, Playground: true, LogFormat: "json", LogLevel: slog.LevelDebug,
				AuthHeader: "X-Token", AuthUserGroup: "people", AuthServiceGroup: "machines", AuthTrustedProxies: "10.0.0.0/8", AuthIssuer: "https://idp",
				AuthAudience: "mb", AuthJWKSURL: "https://idp/keys", AuthGroupsClaim: "roles", AuthClientHeader: "X-Real-IP",
				AuthHS256Secret: "shared",
			},
		},
		{name: "bad auto migrate", env: map[string]string{"DATABASE_URL": "x", "AUTO_MIGRATE": "nope"}, anyErr: true},
		{name: "bad log level", env: map[string]string{"DATABASE_URL": "x", "LOG_LEVEL": "loud"}, anyErr: true},
		{name: "bad debug", env: map[string]string{"DATABASE_URL": "x", "DEBUG": "nope"}, anyErr: true},
		{name: "bad debug allow remote", env: map[string]string{"DATABASE_URL": "x", "DEBUG_ALLOW_REMOTE": "nope"}, anyErr: true},
		{name: "bad playground", env: map[string]string{"DATABASE_URL": "x", "GRAPHQL_PLAYGROUND": "nope"}, anyErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := LoadFrom(env(tt.env))
			switch {
			case tt.wantErr != nil:
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("err = %v, want %v", err, tt.wantErr)
				}
			case tt.anyErr:
				if err == nil {
					t.Fatal("expected error")
				}
			default:
				if err != nil {
					t.Fatal(err)
				}
				if got != tt.want {
					t.Fatalf("got %+v, want %+v", got, tt.want)
				}
			}
		})
	}
}

func TestValidate(t *testing.T) {
	full := Config{AuthIssuer: "i", AuthAudience: "a", AuthJWKSURL: "j", AuthTrustedProxies: "127.0.0.1", AuthUserGroup: "people"}
	if err := full.Validate(); err != nil {
		t.Fatalf("configured auth: %v", err)
	}
	if err := (Config{Debug: true, HTTPAddr: "127.0.0.1:8080"}).Validate(); err != nil {
		t.Fatalf("debug without auth: %v", err)
	}
	// An issuer that signs with a shared secret publishes no keys, so the secret stands in for
	// the key URL.
	secret := full
	secret.AuthJWKSURL, secret.AuthHS256Secret = "", strings.Repeat("s", MinHS256Secret)
	if err := secret.Validate(); err != nil {
		t.Fatalf("a secret instead of a key URL: %v", err)
	}
	secret.AuthHS256Secret = strings.Repeat("s", MinHS256Secret-1)
	if err := secret.Validate(); !errors.Is(err, ErrAuthSecretShort) {
		t.Fatalf("a short secret: err = %v", err)
	}
	neither := full
	neither.AuthJWKSURL = ""
	if err := neither.Validate(); !errors.Is(err, ErrAuthNotConfigured) {
		t.Fatalf("neither a key URL nor a secret: err = %v", err)
	}
	partial := full
	partial.AuthTrustedProxies = ""
	// Without a group of people nobody could be told from a stranger with a valid token.
	same := full
	same.AuthServiceGroup = full.AuthUserGroup
	if err := same.Validate(); !errors.Is(err, ErrAuthGroupsEqual) {
		t.Fatalf("one group for both: err = %v", err)
	}
	open := full
	open.AuthUserGroup = ""
	for _, c := range []Config{{}, partial, open} {
		if err := c.Validate(); !errors.Is(err, ErrAuthNotConfigured) {
			t.Fatalf("%+v: err = %v", c, err)
		}
	}
}

func TestDebugIsLocalUnlessAllowed(t *testing.T) {
	for addr, local := range map[string]bool{
		"127.0.0.1:8080": true, "localhost:8080": true, "LOCALHOST:8080": true, "[::1]:8080": true,
		"127.0.0.2:0": true, "[::ffff:127.0.0.1]:8080": true, "localhost": true, "[::1]": true,
		":8080": false, "0.0.0.0:8080": false, "[::]:8080": false, "192.168.1.5:8080": false,
		"example.com:8080": false, "localhost.example.com:8080": false, "": false,
	} {
		err := Config{Debug: true, HTTPAddr: addr}.Validate()
		if local && err != nil || !local && !errors.Is(err, ErrDebugNotLocal) {
			t.Errorf("DEBUG on %q: err = %v, local = %v", addr, err, local)
		}
		if err := (Config{Debug: true, DebugAllowRemote: true, HTTPAddr: addr}).Validate(); err != nil {
			t.Errorf("DEBUG_ALLOW_REMOTE on %q: %v", addr, err)
		}
	}
	// The rule is about debug mode only: with real authentication any address is fine.
	prod := Config{HTTPAddr: ":8080", AuthIssuer: "i", AuthAudience: "a", AuthJWKSURL: "j", AuthTrustedProxies: "10.0.0.0/8", AuthUserGroup: "people"}
	if err := prod.Validate(); err != nil {
		t.Fatalf("without debug: %v", err)
	}
}

func TestLoadFromEnv(t *testing.T) {
	t.Chdir(t.TempDir()) // no .env here
	t.Setenv("DATABASE_URL", "postgres://env")
	cfg, err := Load()
	if err != nil || cfg.DatabaseURL != "postgres://env" {
		t.Fatalf("Load() = %+v, %v", cfg, err)
	}
}

func TestLoadDotenvFile(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	writeFile(t, filepath.Join(dir, ".env"), "DATABASE_URL=postgres://file\nHTTP_ADDR=:7000\n")

	// File provides values when env is unset...
	t.Setenv("DATABASE_URL", "") // registers restore on cleanup
	t.Setenv("HTTP_ADDR", "")
	os.Unsetenv("DATABASE_URL")
	os.Unsetenv("HTTP_ADDR")
	cfg, err := Load()
	if err != nil || cfg.DatabaseURL != "postgres://file" || cfg.HTTPAddr != ":7000" {
		t.Fatalf("Load() = %+v, %v", cfg, err)
	}
	// ...but real env vars win.
	t.Setenv("HTTP_ADDR", ":7001")
	if cfg, _ := Load(); cfg.HTTPAddr != ":7001" {
		t.Fatalf("env should override file, got %q", cfg.HTTPAddr)
	}
}

func TestLoadCustomEnvFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "custom.env")
	writeFile(t, path, "DATABASE_URL=postgres://custom\n")
	t.Setenv("DATABASE_URL", "")
	os.Unsetenv("DATABASE_URL")
	t.Setenv(EnvFileVar, path)
	if cfg, err := Load(); err != nil || cfg.DatabaseURL != "postgres://custom" {
		t.Fatalf("Load() = %+v, %v", cfg, err)
	}
}

func TestLoadBadEnvFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(EnvFileVar, filepath.Join(dir, "bad.env"))
	writeFile(t, filepath.Join(dir, "bad.env"), "not a pair\n")
	if _, err := Load(); err == nil {
		t.Fatal("expected parse error")
	}
	t.Setenv(EnvFileVar, dir) // a directory: open succeeds, read fails
	if _, err := Load(); err == nil {
		t.Fatal("expected read error")
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestVidispineSettings(t *testing.T) {
	base := map[string]string{"DATABASE_URL": "postgres://x"}
	with := func(extra map[string]string) func(string) (string, bool) {
		all := map[string]string{}
		for _, m := range []map[string]string{base, extra} {
			for k, v := range m {
				all[k] = v
			}
		}
		return env(all)
	}

	cfg, err := LoadFrom(with(nil))
	if err != nil || cfg.VidispineURL != "" {
		t.Fatalf("unset: %+v, %v", cfg, err)
	}
	cfg, err = LoadFrom(with(map[string]string{"VIDISPINE_URL": "https://c.example/API", "VIDISPINE_USERNAME": "u", "VIDISPINE_PASSWORD": "p", "FLOWS_URL": "http://httpin:8083"}))
	if err != nil || cfg.VidispineURL != "https://c.example/API" || cfg.VidispineUsername != "u" || cfg.VidispinePassword != "p" || cfg.FlowsURL != "http://httpin:8083" {
		t.Fatalf("set: %+v, %v", cfg, err)
	}
	for _, partial := range []map[string]string{
		{"VIDISPINE_URL": "https://c.example/API"},
		{"VIDISPINE_URL": "https://c.example/API", "VIDISPINE_USERNAME": "u"},
		{"VIDISPINE_URL": "https://c.example/API", "VIDISPINE_PASSWORD": "p"},
	} {
		if _, err := LoadFrom(with(partial)); !errors.Is(err, ErrVidispineIncomplete) {
			t.Errorf("%v: err = %v", partial, err)
		}
	}
	// Credentials without a URL configure nothing.
	if _, err := LoadFrom(with(map[string]string{"VIDISPINE_USERNAME": "u"})); err != nil {
		t.Fatal(err)
	}
}
