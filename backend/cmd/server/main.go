package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/destinations/adapters/bankdir"
	destinationshttp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/destinations/adapters/http"
	destinationspg "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/destinations/adapters/postgres"
	destinationsapp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/destinations/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/adapters/argon2"
	identityhttp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/adapters/http"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/adapters/postgres"
	identityapp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/identity/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/adapters/dojah"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/adapters/fake"
	kychttp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/adapters/http"
	kycpg "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/adapters/postgres"
	kycapp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/kyc/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/notifications/adapters/brevo"
	notifyhttp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/notifications/adapters/http"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/notifications/adapters/logmail"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/notifications/adapters/logsms"
	notifypg "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/notifications/adapters/postgres"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/notifications/adapters/webpush"
	notifyapp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/notifications/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/adapters/fakebank"
	paymentshttp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/adapters/http"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/adapters/monnify"
	paymentspg "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/adapters/postgres"
	paymentsapp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/payments/app"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/config"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/database"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/httpserver"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/jobs"
	"github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/platform/webui"
	reportinghttp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/reporting/adapters/http"
	reportingpg "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/reporting/adapters/postgres"
	reportingapp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/reporting/app"
	splittinghttp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/splitting/adapters/http"
	splittingpg "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/splitting/adapters/postgres"
	splittingapp "github.com/OlayiwolaSherrifSalawu/PaySplit/backend/internal/splitting/app"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("fatal", "err", err)
		os.Exit(1)
	}
}

// run holds the real startup sequence. Returning an error (instead of calling
// os.Exit deep inside) lets deferred cleanup like pool.Close() actually run.
func run(logger *slog.Logger) error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}

	// ctx is cancelled when Render (or Ctrl-C) asks us to stop.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	startCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	pool, err := database.Connect(startCtx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	// Fail fast: never serve traffic against a schema the code doesn't expect.
	if err := database.Migrate(startCtx, pool); err != nil {
		return err
	}
	logger.Info("database ready")

	// Identity: users, sessions, email tokens.
	identity, err := identityapp.NewService(postgres.NewStore(pool), argon2.Default(), time.Now, cfg.AppBaseURL)
	if err != nil {
		return err
	}
	// Reporting reads the ledger; identity asks it whether an account is
	// empty enough to close (FR-25).
	reporting := reportingapp.NewService(reportingpg.NewStore(pool), time.Now)
	identity.Closure = reporting.ClosureBlocker
	identityHTTP := identityhttp.NewHandler(identity, identityhttp.CookieConfigFor(cfg.IsProduction()), logger, cfg.TrustedProxyHops)

	// KYC: Dojah when configured (config.Load guarantees it in production),
	// otherwise the fake provider that approves the demo identity.
	var idv kycapp.IdentityVerifier = fake.Provider{}
	var selfie kycapp.SelfieChecker = fake.Provider{}
	if cfg.DojahAppID != "" && cfg.DojahSecretKey != "" {
		d := dojah.New(cfg.DojahBaseURL, cfg.DojahAppID, cfg.DojahSecretKey)
		idv, selfie = d, d
	}
	logger.Info("kyc provider", "dojah", cfg.DojahAppID != "" && cfg.DojahSecretKey != "", "sandbox", cfg.DojahSandbox())
	if cfg.IsProduction() && cfg.DojahSandbox() {
		// Say it loudly: the sandbox returns "pass" for any BVN and any face.
		logger.Warn("KYC is using the Dojah SANDBOX: identity and selfie results are canned, not real verification")
	}
	kyc := kycapp.NewService(kycpg.NewStore(pool), idv, selfie, cfg.IDHashKey, time.Now)
	if cfg.DojahSandbox() {
		// The sandbox knows one test person, so let every reviewer use those
		// IDs. Against the real Dojah, one ID always means one account.
		kyc.TestIDs = dojah.SandboxTestIDs
	}
	kycHTTP := kychttp.NewHandler(kyc, cfg.TrustedProxyHops, logger)

	// Payments: Monnify when configured (config.Load guarantees it in
	// production), otherwise the fake bank with a development webhook secret.
	var provider paymentsapp.AccountProvider = &fakebank.Provider{}
	webhookSecret := []byte(fakebank.WebhookSecret)
	if cfg.Monnify() {
		provider = monnify.New(cfg.MonnifyBaseURL, cfg.MonnifyAPIKey, cfg.MonnifySecretKey, cfg.MonnifyContractCode)
		webhookSecret = []byte(cfg.MonnifySecretKey)
	}
	logger.Info("payments provider", "monnify", cfg.Monnify(), "base", cfg.MonnifyBaseURL)
	// The sealed ID in the provision job is sealed by KYC with the same key.
	payments := paymentsapp.NewService(paymentspg.NewStore(pool), provider, monnify.Webhook{Secret: webhookSecret}, cfg.IDHashKey, time.Now)
	// Payouts: real Monnify disbursements only when the wallet is set and
	// PAYOUTS_SIMULATED isn't; otherwise each outcome is a signed webhook
	// we send ourselves (the sandbox needs an OTP for every transfer).
	if m, ok := provider.(*monnify.Client); ok && cfg.RealPayouts() {
		m.WalletAccount = cfg.MonnifyWalletAccount
		payments.Payouts, payments.RealMoneyOut = m, true
	} else {
		payments.Payouts, payments.SimulatePayouts = &fakebank.Payouts{}, true
	}
	logger.Info("payouts", "simulated", payments.SimulatePayouts)
	paymentsHTTP := paymentshttp.NewHandler(payments, logger, paymentshttp.AdminDeps{
		// Verified, and not closed: a closed account takes no new pay-ins.
		Eligible: func(ctx context.Context, id uuid.UUID) (bool, error) {
			if closed, err := identity.IsClosed(ctx, id); err != nil || closed {
				return false, ignoreNotFound(err)
			}
			d, err := kyc.CheckEligibility(ctx, id, kycapp.ActionReceiveSalary)
			return d.Allowed, err
		},
	})

	// Destinations: wallets and beneficiaries. The bank list and name lookup
	// come from the same provider as the salary accounts.
	bankProvider := bankdir.Provider(&fakebank.Provider{})
	if m, ok := provider.(*monnify.Client); ok {
		bankProvider = m
	}
	destinationsHTTP := destinationshttp.NewHandler(
		destinationsapp.NewService(destinationspg.NewStore(pool), bankdir.New(bankProvider), time.Now), logger,
		kycHTTP.RequireEligible(kycapp.ActionWalletToSalary))

	// Splitting: rules, Run Now and the automatic split on salary arrival.
	// Reporting only reads: history, receipts, statements, the dashboard.
	// FR-29: an admin opening a customer's details goes in identity's audit log.
	auditAdminView := func(r *http.Request, adminID, userID uuid.UUID) error {
		ip, ua := identityhttp.RequestMeta(r, cfg.TrustedProxyHops)
		return identity.AuditAdminView(r.Context(), adminID, userID, identityapp.RequestMeta{IP: ip, UserAgent: ua})
	}
	reportingHTTP := reportinghttp.NewHandler(reporting, logger, auditAdminView)
	splitting := splittingapp.NewService(splittingpg.NewStore(pool), time.Now)
	splittingHTTP := splittinghttp.NewHandler(splitting, logger, splittinghttp.Guards{
		Activate: kycHTTP.RequireEligible(kycapp.ActionActivateRule),
		Run:      kycHTTP.RequireEligible(kycapp.ActionRunSplit),
	})

	// Email: Brevo when configured (config.Load guarantees it in production),
	// otherwise the development log mailer.
	var mailer notifyapp.Mailer = logmail.Mailer{Logger: logger}
	if cfg.BrevoAPIKey != "" {
		mailer = brevo.Mailer{APIKey: cfg.BrevoAPIKey, FromEmail: cfg.MailFrom, FromName: "PaySplit"}
	}
	logger.Info("mailer ready", "brevo", cfg.BrevoAPIKey != "")

	// Notifications (FR-24): each event's notify job writes the in-app
	// notice and queues the deliveries the customer allows: email always,
	// web push when the VAPID keys are set, and SMS when SMS_ENABLED (logged
	// only, masked: there is no SMS provider yet).
	notifications := notifyapp.NewService(notifypg.NewStore(pool), notifyapp.Channels{Push: cfg.Push(), SMS: cfg.SMSEnabled}, time.Now)
	notifications.Log = logger
	if cfg.SMSEnabled {
		notifications.SMS = logsms.Sender{Log: logger}
	}
	if cfg.Push() {
		notifications.Push = webpush.New(cfg.VAPIDPublicKey, cfg.VAPIDPrivateKey, cfg.AppBaseURL)
	}
	logger.Info("web push", "enabled", cfg.Push())
	logger.Info("sms", "enabled", cfg.SMSEnabled, "provider", "log only")
	notifications.Monthly = monthlySource{reporting}
	// The monthly summary books itself; this books the first run once.
	if err := notifypg.EnsureMonthlyJob(ctx, pool, time.Now()); err != nil {
		return err
	}
	notificationsHTTP := notifyhttp.NewHandler(notifications, logger)
	if cfg.Push() {
		notificationsHTTP.PushPublicKey = cfg.VAPIDPublicKey
	}

	// Background worker: notices, emails, salary accounts, automatic splits, and
	// sending and reconciling transfers.
	workerCtx, stopWorker := context.WithCancel(ctx)
	worker := &jobs.Worker{Pool: pool, Logger: logger, Handlers: map[string]jobs.Handler{
		notifyapp.KindNotify:             notifications.HandleNotify,
		notifyapp.KindMonthlySummaries:   notifications.HandleMonthlySummaries,
		notifyapp.KindPushSend:           notifications.HandlePush,
		notifyapp.KindSMSSend:            notifications.HandleSMS,
		notifyapp.KindEmailSend:          notifyapp.HandleEmailJob(mailer),
		paymentsapp.KindProvisionAccount: payments.HandleProvisionJob,
		splittingapp.KindAutoSplit:       splitting.HandleAutoSplit,
		paymentsapp.KindSendTransfer:     payments.HandleSendTransfer,
		paymentsapp.KindCheckTransfer:    payments.HandleCheckTransfer,
	}, OnDead: map[string]jobs.DeadHandler{
		// A send that ran out of retries is followed up by a status check
		// that can fail and refund it, so money never sits in flight forever.
		paymentsapp.KindSendTransfer: func(ctx context.Context, tx pgx.Tx, payload json.RawMessage) error {
			check, err := paymentsapp.SendGaveUpCheck(payload)
			if err != nil {
				return err
			}
			return jobs.Enqueue(ctx, tx, paymentsapp.KindCheckTransfer, check)
		},
	}}
	workerDone := make(chan struct{})
	go func() { worker.Run(workerCtx); close(workerDone) }()
	// On any exit, stop the worker and wait for its current job to finish
	// (or roll back) before the deferred pool.Close runs.
	defer func() { stopWorker(); <-workerDone }()

	srv := &http.Server{
		Addr: ":" + cfg.Port,
		Handler: httpserver.NewRouter(httpserver.Deps{
			DB:     pool,
			Static: webui.Dist(),
			Logger: logger,
			// Identity first: its Mount adds the Authenticate middleware
			// that the KYC and payments route groups rely on.
			Mount: func(api chi.Router) {
				identityHTTP.Mount(api)
				kycHTTP.Mount(api)
				paymentsHTTP.Mount(api)
				destinationsHTTP.Mount(api)
				splittingHTTP.Mount(api)
				reportingHTTP.Mount(api)
				notificationsHTTP.Mount(api)
			},
			Production: cfg.IsProduction(),
		}),
		// Without this, a client that sends headers very slowly can hold a
		// connection open forever (the "Slowloris" attack).
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second, // whole request, body included
		WriteTimeout:      30 * time.Second, // generating the response
		IdleTimeout:       60 * time.Second, // keep-alive connections
	}

	serveErr := make(chan error, 1)
	go func() {
		logger.Info("listening", "addr", srv.Addr, "env", cfg.AppEnv)
		serveErr <- srv.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		// Graceful shutdown: stop accepting new requests, let in-flight ones
		// finish (up to 10s). Matters once requests are moving money.
		logger.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return err
		}
	}
	return nil
}

// ignoreNotFound treats an unknown user as simply not eligible.
func ignoreNotFound(err error) error {
	if errors.Is(err, identityapp.ErrNotFound) {
		return nil
	}
	return err
}

// monthlySource hands reporting's monthly figures to notifications (FR-24),
// converting between the two contexts' types so neither imports the other.
type monthlySource struct{ r *reportingapp.Service }

func (m monthlySource) ActiveCustomers(ctx context.Context, from, to time.Time) ([]notifyapp.Recipient, error) {
	rows, err := m.r.ActiveCustomers(ctx, from, to)
	out := make([]notifyapp.Recipient, 0, len(rows))
	for _, r := range rows {
		out = append(out, notifyapp.Recipient{UserID: r.UserID, FirstName: r.FirstName, Email: r.Email})
	}
	return out, err
}

func (m monthlySource) MonthlyFigures(ctx context.Context, userID uuid.UUID, from, to time.Time) (notifyapp.MonthFigures, error) {
	f, err := m.r.MonthlyFigures(ctx, userID, from, to)
	return notifyapp.MonthFigures(f), err
}
