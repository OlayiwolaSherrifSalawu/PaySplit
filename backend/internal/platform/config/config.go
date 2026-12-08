// Package config reads all runtime settings from environment variables
// (12-factor style): the same binary runs locally, in CI and on Render,
// and only the environment changes.
package config

import (
	"errors"
	"strconv"
	"strings"
)

type Config struct {
	Port        string // Render injects PORT; we must listen on it
	DatabaseURL string // Postgres connection string (contains a password, so never log it)
	AppEnv      string // "development" or "production"
	AppBaseURL  string // public URL used in email links, no trailing slash
	BrevoAPIKey string // secret
	MailFrom    string // verified Brevo sender address

	// Dojah KYC. Without keys (development only) the fake provider is used.
	DojahAppID     string
	DojahSecretKey string // secret
	DojahBaseURL   string

	// IDHashKey keys the KYC ID fingerprints (HMAC of the full ID number).
	// Secret; required in production. Changing it orphans existing
	// fingerprints, so set it once.
	IDHashKey []byte

	// Monnify: salary accounts, bank list, account-name lookup and the
	// webhook signature (MonnifySecretKey). Without keys (development only)
	// the fake bank and a development webhook secret are used.
	MonnifyAPIKey       string
	MonnifySecretKey    string // secret
	MonnifyContractCode string
	MonnifyBaseURL      string
	// MonnifyWalletAccount is the wallet payouts are sent from.
	MonnifyWalletAccount string
	// PayoutsSimulated (PAYOUTS_SIMULATED=true): transfer outcomes are
	// signed webhooks we send ourselves, because the Monnify sandbox wants
	// an OTP for every transfer. Nothing leaves Monnify.
	PayoutsSimulated bool

	// Web push (FR-24): the VAPID key pair from `go run ./cmd/vapidkeys`.
	// Both or neither; push is on only with both. The private key is secret.
	VAPIDPublicKey  string
	VAPIDPrivateKey string

	// SMSEnabled (SMS_ENABLED=true) offers the SMS channel. There is no SMS
	// provider yet: messages are logged (masked), never sent.
	SMSEnabled bool

	// TrustedProxyHops is how many proxies in front of the app append to
	// X-Forwarded-For (0 = trust none). Measured on Render, not guessed.
	TrustedProxyHops int
}

func (c Config) IsProduction() bool { return c.AppEnv == "production" }

// Load builds a Config from getenv (os.Getenv in production; a fake in tests).
// Errors name the missing variables but never echo any values, because
// values like DATABASE_URL contain secrets.
func Load(getenv func(string) string) (Config, error) {
	cfg := Config{
		Port:        withDefault(getenv("PORT"), "8080"),
		DatabaseURL: strings.TrimSpace(getenv("DATABASE_URL")),
		AppEnv:      strings.TrimSpace(getenv("APP_ENV")),
		AppBaseURL:  strings.TrimRight(strings.TrimSpace(getenv("APP_BASE_URL")), "/"),
		BrevoAPIKey: strings.TrimSpace(getenv("BREVO_API_KEY")),
		MailFrom:    strings.TrimSpace(getenv("MAIL_FROM")),

		DojahAppID:     strings.TrimSpace(getenv("DOJAH_APP_ID")),
		DojahSecretKey: strings.TrimSpace(getenv("DOJAH_SECRET_KEY")),
		DojahBaseURL:   strings.TrimRight(withDefault(getenv("DOJAH_BASE_URL"), "https://sandbox.dojah.io"), "/"),
		IDHashKey:      []byte(strings.TrimSpace(getenv("ID_HASH_KEY"))),

		MonnifyAPIKey:        strings.TrimSpace(getenv("MONNIFY_API_KEY")),
		MonnifySecretKey:     strings.TrimSpace(getenv("MONNIFY_SECRET_KEY")),
		MonnifyContractCode:  strings.TrimSpace(getenv("MONNIFY_CONTRACT_CODE")),
		MonnifyBaseURL:       strings.TrimRight(withDefault(getenv("MONNIFY_BASE_URL"), "https://sandbox.monnify.com"), "/"),
		MonnifyWalletAccount: strings.TrimSpace(getenv("MONNIFY_WALLET_ACCOUNT")),

		VAPIDPublicKey:  strings.TrimSpace(getenv("VAPID_PUBLIC_KEY")),
		VAPIDPrivateKey: strings.TrimSpace(getenv("VAPID_PRIVATE_KEY")),
	}

	var problems []string
	// No default: a missing APP_ENV must not quietly mean "development"
	// (fake KYC, a non-Secure cookie, no HSTS) on a production server.
	if cfg.AppEnv != "development" && cfg.AppEnv != "production" {
		problems = append(problems, `APP_ENV must be "development" or "production"`)
	}
	if v := strings.TrimSpace(getenv("TRUSTED_PROXY_HOPS")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > 10 {
			problems = append(problems, "TRUSTED_PROXY_HOPS must be a whole number from 0 to 10")
		}
		cfg.TrustedProxyHops = n
	}

	switch v := strings.TrimSpace(getenv("SMS_ENABLED")); v {
	case "", "false":
	case "true":
		cfg.SMSEnabled = true
	default:
		problems = append(problems, "SMS_ENABLED must be true or false")
	}
	if (cfg.VAPIDPublicKey == "") != (cfg.VAPIDPrivateKey == "") {
		problems = append(problems, "set both VAPID_PUBLIC_KEY and VAPID_PRIVATE_KEY, or neither")
	}

	var missing []string
	if cfg.DatabaseURL == "" {
		missing = append(missing, "DATABASE_URL")
	}
	switch v := strings.TrimSpace(getenv("PAYOUTS_SIMULATED")); v {
	case "", "false":
	case "true":
		cfg.PayoutsSimulated = true
	default:
		problems = append(problems, "PAYOUTS_SIMULATED must be true or false")
	}
	if cfg.IsProduction() {
		// Production must send real email to real links and verify real
		// identities, so refuse to start rather than silently falling back
		// to the dev log mailer or the fake KYC provider.
		// A slice, not a map, so the error lists names in a stable order.
		for _, req := range []struct{ name, v string }{
			{"APP_BASE_URL", cfg.AppBaseURL}, {"BREVO_API_KEY", cfg.BrevoAPIKey}, {"MAIL_FROM", cfg.MailFrom},
			{"DOJAH_APP_ID", cfg.DojahAppID}, {"DOJAH_SECRET_KEY", cfg.DojahSecretKey},
			{"ID_HASH_KEY", string(cfg.IDHashKey)},
			{"MONNIFY_API_KEY", cfg.MonnifyAPIKey}, {"MONNIFY_SECRET_KEY", cfg.MonnifySecretKey},
			{"MONNIFY_CONTRACT_CODE", cfg.MonnifyContractCode},
		} {
			if req.v == "" {
				missing = append(missing, req.name)
			}
		}
		if !strings.HasPrefix(cfg.DojahBaseURL, "https://") {
			problems = append(problems, "DOJAH_BASE_URL must use https://")
		}
		if !cfg.PayoutsSimulated && cfg.MonnifyWalletAccount == "" {
			missing = append(missing, "MONNIFY_WALLET_ACCOUNT (or PAYOUTS_SIMULATED=true)")
		}
		if !strings.HasPrefix(cfg.MonnifyBaseURL, "https://") {
			problems = append(problems, "MONNIFY_BASE_URL must use https://")
		}
		if n := len(cfg.IDHashKey); n > 0 && n < 32 {
			problems = append(problems, "ID_HASH_KEY must be at least 32 characters")
		}
	} else if cfg.AppEnv == "development" {
		if cfg.AppBaseURL == "" {
			cfg.AppBaseURL = "http://localhost:5173" // the Vite dev server
		}
		if len(cfg.IDHashKey) == 0 {
			cfg.IDHashKey = []byte("development-only-id-hash-key-not-a-secret")
		}
	}
	if len(missing) > 0 {
		problems = append(problems, "missing required environment variables: "+strings.Join(missing, ", "))
	}
	if len(problems) > 0 {
		return Config{}, errors.New("config: " + strings.Join(problems, "; "))
	}
	return cfg, nil
}

func withDefault(v, def string) string {
	if v = strings.TrimSpace(v); v != "" {
		return v
	}
	return def
}

// DojahSandbox reports whether KYC calls go to Dojah's sandbox, which
// returns canned "pass" answers for any BVN or face.
func (c Config) DojahSandbox() bool { return strings.Contains(c.DojahBaseURL, "sandbox.") }

// RealPayouts reports whether transfers go to Monnify for real. Otherwise
// they are simulated (always so without Monnify keys).
func (c Config) RealPayouts() bool {
	return c.Monnify() && !c.PayoutsSimulated && c.MonnifyWalletAccount != ""
}

// Monnify reports whether real Monnify keys are configured.
func (c Config) Monnify() bool {
	return c.MonnifyAPIKey != "" && c.MonnifySecretKey != "" && c.MonnifyContractCode != ""
}

// Push reports whether web push is configured (both VAPID keys).
func (c Config) Push() bool { return c.VAPIDPublicKey != "" && c.VAPIDPrivateKey != "" }
