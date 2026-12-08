package config

import (
	"strings"
	"testing"
)

// env builds a fake os.Getenv from a map, so tests never touch the real environment.
func env(vars map[string]string) func(string) string {
	return func(k string) string { return vars[k] }
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load(env(map[string]string{"DATABASE_URL": "x", "APP_ENV": "development"}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Port != "8080" {
		t.Errorf("Port = %q, want 8080", cfg.Port)
	}
	if cfg.AppEnv != "development" {
		t.Errorf("AppEnv = %q, want development", cfg.AppEnv)
	}
}

func TestLoadPortFromEnv(t *testing.T) {
	cfg, err := Load(env(map[string]string{"DATABASE_URL": "x", "PORT": "10000", "APP_ENV": "development"}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Port != "10000" {
		t.Errorf("Port = %q, want 10000", cfg.Port)
	}
}

func TestLoadMissingDatabaseURL(t *testing.T) {
	const secretish = "super-secret-value"
	_, err := Load(env(map[string]string{"PORT": secretish, "APP_ENV": secretish}))
	if err == nil {
		t.Fatal("expected an error when DATABASE_URL is missing")
	}
	if !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Errorf("error %q should name DATABASE_URL", err)
	}
	if strings.Contains(err.Error(), secretish) {
		t.Errorf("error %q leaks an environment value", err)
	}
}

func TestLoadDevelopmentDefaults(t *testing.T) {
	cfg, err := Load(env(map[string]string{"DATABASE_URL": "x", "APP_ENV": "development"}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AppBaseURL != "http://localhost:5173" || cfg.IsProduction() {
		t.Fatalf("AppBaseURL = %q, IsProduction = %v", cfg.AppBaseURL, cfg.IsProduction())
	}
}

func TestLoadProductionRequiresBrevoAndBaseURL(t *testing.T) {
	const secretish = "postgres://user:hunter2@db/x"
	_, err := Load(env(map[string]string{"DATABASE_URL": secretish, "APP_ENV": "production"}))
	if err == nil {
		t.Fatal("production without Brevo/base URL must fail to start")
	}
	for _, name := range []string{"APP_BASE_URL", "BREVO_API_KEY", "MAIL_FROM"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error %q should name %s", err, name)
		}
	}
	if strings.Contains(err.Error(), "hunter2") {
		t.Errorf("error leaks a value: %q", err)
	}

	cfg, err := Load(env(map[string]string{
		"DATABASE_URL": "x", "APP_ENV": "production", "APP_BASE_URL": "https://paysplit.example/",
		"BREVO_API_KEY": "k", "MAIL_FROM": "noreply@paysplit.example",
		"DOJAH_APP_ID": "a", "DOJAH_SECRET_KEY": "s", "ID_HASH_KEY": strings.Repeat("k", 32),
		"MONNIFY_API_KEY": "mk", "MONNIFY_SECRET_KEY": "ms", "MONNIFY_CONTRACT_CODE": "mc", "PAYOUTS_SIMULATED": "true",
	}))
	if err != nil || !cfg.IsProduction() || cfg.AppBaseURL != "https://paysplit.example" {
		t.Fatalf("cfg = %+v, %v (trailing slash should be trimmed)", cfg, err)
	}
}

// TRUSTED_PROXY_HOPS says how many proxies in front of us append to
// X-Forwarded-For. 0 (default) means "trust none, use the TCP peer".
func TestLoadTrustedProxyHops(t *testing.T) {
	cfg, err := Load(env(map[string]string{"DATABASE_URL": "x", "APP_ENV": "development"}))
	if err != nil || cfg.TrustedProxyHops != 0 {
		t.Fatalf("default hops = %d, %v; want 0", cfg.TrustedProxyHops, err)
	}
	cfg, err = Load(env(map[string]string{"DATABASE_URL": "x", "TRUSTED_PROXY_HOPS": "2", "APP_ENV": "development"}))
	if err != nil || cfg.TrustedProxyHops != 2 {
		t.Fatalf("hops = %d, %v; want 2", cfg.TrustedProxyHops, err)
	}
	for _, bad := range []string{"-1", "abc", "11"} {
		if _, err := Load(env(map[string]string{"DATABASE_URL": "x", "TRUSTED_PROXY_HOPS": bad, "APP_ENV": "development"})); err == nil || !strings.Contains(err.Error(), "TRUSTED_PROXY_HOPS") {
			t.Errorf("TRUSTED_PROXY_HOPS=%q err = %v, want error naming it", bad, err)
		}
	}
}

// Production verifies real identities, so it must not fall back to the fake
// KYC provider: missing Dojah keys stop startup.
func TestLoadProductionRequiresDojah(t *testing.T) {
	_, err := Load(env(map[string]string{
		"DATABASE_URL": "x", "APP_ENV": "production", "APP_BASE_URL": "https://p.example",
		"BREVO_API_KEY": "k", "MAIL_FROM": "m@p.example",
	}))
	if err == nil || !strings.Contains(err.Error(), "DOJAH_APP_ID") || !strings.Contains(err.Error(), "DOJAH_SECRET_KEY") {
		t.Fatalf("err = %v, want both Dojah variables named", err)
	}
	cfg, err := Load(env(map[string]string{"DATABASE_URL": "x", "APP_ENV": "development"}))
	if err != nil || cfg.DojahBaseURL != "https://sandbox.dojah.io" || cfg.DojahAppID != "" {
		t.Fatalf("dev defaults: %+v, %v", cfg, err)
	}
}

// ID fingerprints are only as secret as this key: production must have a
// real one (32+ characters), never the development default.
func TestLoadProductionRequiresIDHashKey(t *testing.T) {
	base := map[string]string{
		"DATABASE_URL": "x", "APP_ENV": "production", "APP_BASE_URL": "https://p.example",
		"BREVO_API_KEY": "k", "MAIL_FROM": "m@p.example", "DOJAH_APP_ID": "a", "DOJAH_SECRET_KEY": "s",
		"MONNIFY_API_KEY": "mk", "MONNIFY_SECRET_KEY": "ms", "MONNIFY_CONTRACT_CODE": "mc", "PAYOUTS_SIMULATED": "true",
	}
	if _, err := Load(env(base)); err == nil || !strings.Contains(err.Error(), "ID_HASH_KEY") {
		t.Fatalf("missing key: err = %v", err)
	}
	base["ID_HASH_KEY"] = "too-short"
	if _, err := Load(env(base)); err == nil || !strings.Contains(err.Error(), "ID_HASH_KEY") || strings.Contains(err.Error(), "too-short") {
		t.Fatalf("short key: err = %v (must name the variable, never echo the value)", err)
	}
	base["ID_HASH_KEY"] = strings.Repeat("k", 32)
	if cfg, err := Load(env(base)); err != nil || string(cfg.IDHashKey) != strings.Repeat("k", 32) {
		t.Fatalf("good key: %v", err)
	}
	dev, err := Load(env(map[string]string{"DATABASE_URL": "x", "APP_ENV": "development"}))
	if err != nil || len(dev.IDHashKey) == 0 {
		t.Fatalf("development needs a default key: %v", err)
	}
}

// Audit M5: a missing APP_ENV used to mean "development", so a service that
// lost the variable silently ran with the fake KYC provider, a non-Secure
// cookie and no HSTS. Now the environment must be stated.
func TestLoadRequiresExplicitAppEnv(t *testing.T) {
	for _, v := range []string{"", "prod", "Production "} {
		_, err := Load(env(map[string]string{"DATABASE_URL": "x", "APP_ENV": v}))
		if err == nil || !strings.Contains(err.Error(), "APP_ENV") {
			t.Errorf("APP_ENV=%q: err = %v, want an error naming APP_ENV", v, err)
		}
	}
}

func TestLoadProductionRequiresHTTPSDojah(t *testing.T) {
	vars := map[string]string{
		"DATABASE_URL": "x", "APP_ENV": "production", "APP_BASE_URL": "https://p.example",
		"BREVO_API_KEY": "k", "MAIL_FROM": "m@p.example", "DOJAH_APP_ID": "a", "DOJAH_SECRET_KEY": "s",
		"ID_HASH_KEY": strings.Repeat("k", 32), "DOJAH_BASE_URL": "http://api.dojah.io",
	}
	if _, err := Load(env(vars)); err == nil || !strings.Contains(err.Error(), "DOJAH_BASE_URL") {
		t.Fatalf("plain-http Dojah in production: err = %v", err)
	}
}

func TestDojahSandboxDetected(t *testing.T) {
	for url, want := range map[string]bool{"https://sandbox.dojah.io": true, "https://api.dojah.io": false} {
		if got := (Config{DojahBaseURL: url}).DojahSandbox(); got != want {
			t.Errorf("%s: DojahSandbox = %v, want %v", url, got, want)
		}
	}
}

// Production moves real money records, so it must not fall back to the fake
// bank or the development webhook secret.
func TestLoadProductionRequiresMonnify(t *testing.T) {
	base := map[string]string{
		"DATABASE_URL": "x", "APP_ENV": "production", "APP_BASE_URL": "https://p.example",
		"BREVO_API_KEY": "k", "MAIL_FROM": "m@p.example", "DOJAH_APP_ID": "a", "DOJAH_SECRET_KEY": "s",
		"ID_HASH_KEY": strings.Repeat("k", 32),
	}
	_, err := Load(env(base))
	for _, name := range []string{"MONNIFY_API_KEY", "MONNIFY_SECRET_KEY", "MONNIFY_CONTRACT_CODE"} {
		if err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("err = %v; want %s named", err, name)
		}
	}
	base["MONNIFY_API_KEY"], base["MONNIFY_SECRET_KEY"], base["MONNIFY_CONTRACT_CODE"] = "mk", "ms", "mc"
	base["PAYOUTS_SIMULATED"] = "true"
	base["MONNIFY_BASE_URL"] = "http://sandbox.monnify.com"
	if _, err := Load(env(base)); err == nil || !strings.Contains(err.Error(), "MONNIFY_BASE_URL") {
		t.Fatalf("http base URL: err = %v", err)
	}
	delete(base, "MONNIFY_BASE_URL")
	cfg, err := Load(env(base))
	if err != nil || cfg.MonnifyBaseURL != "https://sandbox.monnify.com" || cfg.MonnifySecretKey != "ms" {
		t.Fatalf("cfg = %+v, %v", cfg, err)
	}
	dev, err := Load(env(map[string]string{"DATABASE_URL": "x", "APP_ENV": "development"}))
	if err != nil || dev.MonnifyAPIKey != "" {
		t.Fatalf("development must run without Monnify: %v", err)
	}
}

// Payouts in production need our Monnify wallet (the source account), or
// an explicit PAYOUTS_SIMULATED=true: never a silent fallback.
func TestLoadPayoutsSetting(t *testing.T) {
	base := map[string]string{
		"DATABASE_URL": "x", "APP_ENV": "production", "APP_BASE_URL": "https://p.example",
		"BREVO_API_KEY": "k", "MAIL_FROM": "m@p.example", "DOJAH_APP_ID": "a", "DOJAH_SECRET_KEY": "s",
		"ID_HASH_KEY":     strings.Repeat("k", 32),
		"MONNIFY_API_KEY": "mk", "MONNIFY_SECRET_KEY": "ms", "MONNIFY_CONTRACT_CODE": "mc",
	}
	if _, err := Load(env(base)); err == nil || !strings.Contains(err.Error(), "MONNIFY_WALLET_ACCOUNT") {
		t.Fatalf("no wallet, not simulated: err = %v", err)
	}
	base["PAYOUTS_SIMULATED"] = "maybe"
	if _, err := Load(env(base)); err == nil || !strings.Contains(err.Error(), "PAYOUTS_SIMULATED") {
		t.Fatalf("bad flag: err = %v", err)
	}
	base["PAYOUTS_SIMULATED"] = "true"
	if cfg, err := Load(env(base)); err != nil || !cfg.PayoutsSimulated || cfg.RealPayouts() {
		t.Fatalf("simulated: %+v, %v", cfg, err)
	}
	base["PAYOUTS_SIMULATED"], base["MONNIFY_WALLET_ACCOUNT"] = "", "8000000001"
	if cfg, err := Load(env(base)); err != nil || !cfg.RealPayouts() || cfg.MonnifyWalletAccount != "8000000001" {
		t.Fatalf("real: %+v, %v", cfg, err)
	}
	dev, err := Load(env(map[string]string{"DATABASE_URL": "x", "APP_ENV": "development"}))
	if err != nil || dev.RealPayouts() {
		t.Fatalf("dev without Monnify must simulate: %+v, %v", dev, err)
	}
}

// Web push needs both VAPID keys or neither; push is on only with both.
func TestLoadVAPIDKeysTogether(t *testing.T) {
	base := map[string]string{"DATABASE_URL": "x", "APP_ENV": "development"}
	if cfg, err := Load(env(base)); err != nil || cfg.Push() {
		t.Fatalf("no keys: push %v, %v", cfg.Push(), err)
	}
	base["VAPID_PUBLIC_KEY"] = "pub"
	if _, err := Load(env(base)); err == nil || !strings.Contains(err.Error(), "VAPID_PUBLIC_KEY and VAPID_PRIVATE_KEY") || strings.Contains(err.Error(), "pub") {
		t.Fatalf("one key: err = %v", err)
	}
	base["VAPID_PRIVATE_KEY"] = "priv"
	if cfg, err := Load(env(base)); err != nil || !cfg.Push() || cfg.VAPIDPublicKey != "pub" || cfg.VAPIDPrivateKey != "priv" {
		t.Fatalf("both keys: %v", err)
	}
}

func TestLoadSMSEnabled(t *testing.T) {
	base := map[string]string{"DATABASE_URL": "x", "APP_ENV": "development"}
	if cfg, err := Load(env(base)); err != nil || cfg.SMSEnabled {
		t.Fatalf("default: %v, %v", cfg.SMSEnabled, err)
	}
	base["SMS_ENABLED"] = "true"
	if cfg, err := Load(env(base)); err != nil || !cfg.SMSEnabled {
		t.Fatalf("true: %v, %v", cfg.SMSEnabled, err)
	}
	base["SMS_ENABLED"] = "yes"
	if _, err := Load(env(base)); err == nil || !strings.Contains(err.Error(), "SMS_ENABLED must be true or false") {
		t.Fatalf("bad value: %v", err)
	}
}
