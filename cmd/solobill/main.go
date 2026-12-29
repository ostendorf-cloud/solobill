// SPDX-License-Identifier: Elastic-2.0

// Command solobill is the API server: `serve`, `migrate`, `verify-files`, `lock-files`,
// `healthcheck` and `version`.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ostendorf-cloud/solobill/internal/documentmail"
	"github.com/ostendorf-cloud/solobill/internal/submission"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel"

	shared "github.com/ostendorf-cloud/accounts-go"

	"github.com/ostendorf-cloud/solobill/internal/accountmail"
	"github.com/ostendorf-cloud/solobill/internal/auth"
	"github.com/ostendorf-cloud/solobill/internal/bank/enablebanking"
	"github.com/ostendorf-cloud/solobill/internal/config"
	"github.com/ostendorf-cloud/solobill/internal/connection"
	"github.com/ostendorf-cloud/solobill/internal/db"
	"github.com/ostendorf-cloud/solobill/internal/dbwait"
	"github.com/ostendorf-cloud/solobill/internal/einvoice"
	"github.com/ostendorf-cloud/solobill/internal/filestore"
	"github.com/ostendorf-cloud/solobill/internal/httpserver"
	"github.com/ostendorf-cloud/solobill/internal/metrics"
	"github.com/ostendorf-cloud/solobill/internal/pdf"
	"github.com/ostendorf-cloud/solobill/internal/push"
	"github.com/ostendorf-cloud/solobill/internal/telemetry"
	"github.com/ostendorf-cloud/solobill/internal/vault"
	"github.com/ostendorf-cloud/solobill/internal/worker"
)

// Set by the linker: -X main.version=... -X main.revision=...
var (
	version  = "dev"
	revision = "unknown"
)

const (
	program = "solobill"
	usage   = "usage: " + program + " <serve|migrate [--import-accounts]|verify-files|lock-files|healthcheck|version|--version>"
	// importCommand is what `migrate --import-accounts` runs.
	importCommand = "migrate --import-accounts"
)

// versionLine is what `version` and `--version` print.
func versionLine() string { return fmt.Sprintf("%s %s (%s)", program, version, revision) }

// say prints one line. A failed write to the terminal has nowhere to go.
func say(w io.Writer, line string) { _, _ = fmt.Fprintln(w, line) }

func main() {
	// The process that reads an incoming e-invoice is this program too.
	einvoice.ServeWorker()
	os.Exit(run(os.Args[1:], os.LookupEnv, os.Stdout, os.Stderr))
}

func run(args []string, getenv config.Getenv, stdout, stderr io.Writer) int {
	command := strings.Join(args, " ")
	if command == "--version" {
		command = "version"
	}
	switch command {
	case "serve", "migrate", importCommand, "verify-files", "lock-files", "healthcheck", "version":
	default:
		say(stderr, usage)
		return 2
	}
	if command == "version" {
		say(stdout, versionLine())
		return 0
	}

	// The first signal starts a clean shutdown. After it the default action is back, so a second
	// signal ends the process at once.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	go func() {
		<-ctx.Done()
		stop()
	}()

	logger := slog.New(slog.NewJSONHandler(stdout, nil))
	if err := execute(ctx, command, getenv, stdout); err != nil {
		logger.ErrorContext(ctx, "command failed", "command", command, "error", err)
		return 1
	}
	return 0
}

// flushTimeout is how long the last export over OTLP may take. It fits into the time a pod has
// left after the drain delay and the shutdown of the server.
const flushTimeout = 3 * time.Second

// healthcheckWait is how long `healthcheck` tries again, from SOLOBILL_HEALTHCHECK_WAIT, for example
// 15s. A missing or invalid value means no wait.
func healthcheckWait(getenv config.Getenv) time.Duration {
	value, _ := getenv(config.Prefix + "HEALTHCHECK_WAIT")
	wait, err := time.ParseDuration(value)
	if err != nil || wait < 0 {
		return 0
	}
	return wait
}

func execute(ctx context.Context, command string, getenv config.Getenv, stdout io.Writer) error {
	cfg, err := config.Load(getenv)
	if err != nil {
		return err
	}
	if command == "healthcheck" {
		return httpserver.HealthcheckWithin(ctx, cfg.ListenAddr, healthcheckWait(getenv))
	}

	logger := slog.New(telemetry.NewLogHandler(slog.NewJSONHandler(stdout, &slog.HandlerOptions{Level: cfg.LogLevel})))
	switch command {
	case "migrate", importCommand:
		return migrate(ctx, logger, getenv, command == importCommand)
	case "verify-files":
		return verifyFiles(ctx, logger, getenv)
	case "lock-files":
		return lockFiles(ctx, logger, getenv)
	}
	service, err := config.LoadService(getenv)
	files, filesErr := config.LoadFiles(getenv)
	if err := errors.Join(err, filesErr); err != nil {
		return err
	}
	logger.InfoContext(ctx, "starting", "version", version, "revision", revision)
	return serve(ctx, logger, getenv, cfg, service, files)
}

// migrate brings the schema up to date. The import of the accounts of an earlier version runs only
// when the operator asks for it, so a later update cannot bring a deleted account back.
func migrate(ctx context.Context, logger *slog.Logger, getenv config.Getenv, importAccounts bool) error {
	database, err := config.LoadDatabase(getenv)
	if err != nil {
		return err
	}
	wait := db.WithWait(dbwait.Default(database.Wait, logger))
	if err := db.Migrate(ctx, database.URL.Reveal(), logger, wait); err != nil || !importAccounts {
		return err
	}
	_, err = db.ImportAccounts(ctx, database.URL.Reveal(), logger, wait)
	return err
}

// flush sends the last telemetry. A failure does not change how the process ends.
func flush(ctx context.Context, logger *slog.Logger, shutdown func(context.Context) error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), flushTimeout)
	defer cancel()
	if err := shutdown(ctx); err != nil {
		logger.WarnContext(ctx, "telemetry flush failed", "error", err)
	}
}

func serve(ctx context.Context, logger *slog.Logger, getenv config.Getenv, cfg config.Config, service config.Service, files config.Files) error {
	// Without a handler a failed export is plain text on stderr.
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) {
		logger.WarnContext(ctx, "telemetry failed", "error", err)
	}))
	tel, err := telemetry.Setup(ctx, getenv, program)
	if err != nil {
		return err
	}
	defer flush(ctx, logger, tel.Shutdown)
	counters, err := metrics.New(ctx, tel.MeterProvider)
	if err != nil {
		return err
	}

	// Another version of Typst would render another PDF than the one that was tested.
	renderer := pdf.New(pdf.Options{})
	if err := renderer.CheckVersion(ctx); err != nil {
		return err
	}

	wait := dbwait.Default(service.Database.Wait, logger)
	pool, err := db.Connect(ctx, service.Database.URL.Reveal(), db.WithWait(wait))
	if err != nil {
		return err
	}
	defer pool.Close()
	// A role that owns the tables or passes by row-level security would undo the separation of
	// the businesses.
	if err := db.CheckAppRole(ctx, pool); err != nil {
		return err
	}

	if err := db.CheckAccounts(ctx, pool); err != nil {
		return err
	}

	connections := &connection.Service{
		Pool: pool, Secrets: service.Secrets, Provider: enablebanking.New(service.EnableBankingURL, nil),
		PublicURL: service.AppURL, Counter: counters, Logger: logger,
	}
	keys := auth.Keys{Current: service.AccountKey, ByName: map[string][]byte{}}
	for version, key := range service.AccountKeys {
		keys.ByName[version] = []byte(key.Reveal())
	}
	var accountMail *shared.MailConfig
	if service.SMTP.Enabled() {
		sender := accountmail.New(service.AppURL, service.SMTP.Relay, logger)
		defer sender.Wait()
		accountMail = &shared.MailConfig{Mail: sender, Submit: sender.Submit}
	}
	accounts, err := auth.New(auth.Options{
		Mail:        accountMail,
		EndConsents: connections.EndConsents,
		Pool:        pool, Logger: logger, Issuer: service.OIDCIssuer, ClientID: service.OIDCClientID, ClientSecret: service.OIDCClientSecret,
		ProviderName: service.OIDCName, ProviderKind: service.OIDCKind, AuthMethod: service.OIDCAuthMethod, PlainProvider: service.OIDCPlainHTTP,
		AllowedEmails: service.AllowedEmails, AppURL: service.AppURL, SessionTTL: service.SessionTTL,
		Keys: keys,
	})
	if err != nil {
		return err
	}

	store, err := fileStore(files)
	if err != nil {
		return err
	}
	// The state is checked once now, so a store that is not ready shows in the log at the start.
	monitor := filestore.NewMonitor(store, logger, nil)
	monitor.State(ctx)

	// Every message is about the bank connection, so without it push is off.
	pushOptions := push.Options{Pool: pool, Logger: logger}
	if keys := service.VAPID; keys.Enabled() {
		if connections.Enabled() {
			pushOptions.PublicKey, pushOptions.PrivateKey, pushOptions.Subject = keys.PublicKey, keys.PrivateKey, keys.Subject
		} else {
			logger.WarnContext(ctx, "web push is off: it needs the bank connection", "setting", config.Prefix+"SECRETS_ENCRYPTION_KEY")
		}
	}
	notifications := push.New(pushOptions)

	// Without an encryption key the bank connection is off and nothing reads a bank.
	if connections.Enabled() {
		reader := &worker.Worker{Pool: pool, Connections: connections, Counter: counters, Logger: logger}
		reading, stop := context.WithCancel(ctx)
		var done sync.WaitGroup
		done.Go(func() { reader.Run(reading) })
		// This runs before the pool closes.
		defer done.Wait()
		defer stop()
		done.Go(func() { notifications.Run(reading) })
	}

	mail := &documentmail.Service{Pool: pool, Cipher: service.Secrets, Send: submission.Transport{}.Send}
	cleaning, cancelCleanup := context.WithCancel(ctx)
	var cleanup sync.WaitGroup
	cleanup.Go(func() {
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			if err := mail.Cleanup(cleaning); err != nil && cleaning.Err() == nil {
				logger.WarnContext(cleaning, "could not expire mail history")
			}
			select {
			case <-cleaning.Done():
				return
			case <-ticker.C:
			}
		}
	})
	cleanup.Go(func() { accounts.Run(cleaning) })
	defer cleanup.Wait()
	defer cancelCleanup()
	lifecycle := httpserver.NewLifecycle()
	handler := httpserver.New(httpserver.Options{
		Logger: logger, MeterProvider: tel.MeterProvider, Lifecycle: lifecycle,
		Pool: pool, Auth: accounts, Renderer: renderer, Files: monitor, Counter: counters,
		AppURL: service.AppURL, AllowedHosts: service.AllowedHosts, TrustedProxyHeader: service.TrustedProxyHeader,
		Connections: connections, Push: notifications, Mail: mail,
	})

	api, err := httpserver.Listen(ctx, httpserver.NewServer(cfg.ListenAddr, handler))
	if err != nil {
		return err
	}
	metricsServer, err := httpserver.Listen(ctx, httpserver.NewMetricsServer(cfg.MetricsAddr, tel.MetricsHandler))
	if err != nil {
		_ = api.Listener.Close()
		return err
	}
	return httpserver.Run(ctx, logger, cfg.ShutdownTimeout, cfg.ShutdownDrainDelay, lifecycle, api, metricsServer)
}

// openFiles is what the commands on the stored files work on. They run as the role of the server and
// need the settings of the database, the file store and the log only. The caller closes the pool.
func openFiles(ctx context.Context, logger *slog.Logger, getenv config.Getenv) (filestore.Store, *pgxpool.Pool, error) {
	database, err := config.LoadDatabase(getenv)
	files, filesErr := config.LoadFiles(getenv)
	if err := errors.Join(err, filesErr); err != nil {
		return nil, nil, err
	}
	store, err := fileStore(files)
	if err != nil {
		return nil, nil, err
	}
	if store == nil {
		return nil, nil, errors.New("no file store is configured")
	}
	pool, err := db.Connect(ctx, database.URL.Reveal(), db.WithWait(dbwait.Default(database.Wait, logger)))
	if err != nil {
		return nil, nil, err
	}
	if err := db.CheckAppRole(ctx, pool); err != nil {
		pool.Close()
		return nil, nil, err
	}
	return store, pool, nil
}

// verifyFiles reads every stored file again.
func verifyFiles(ctx context.Context, logger *slog.Logger, getenv config.Getenv) error {
	store, pool, err := openFiles(ctx, logger, getenv)
	if err != nil {
		return err
	}
	defer pool.Close()
	report, err := vault.VerifyAll(ctx, pool, store, logger)
	if err != nil {
		return err
	}
	logger.InfoContext(ctx, "files verified", "files", report.Files, "bad", report.Bad, "restored", report.Restored)
	if report.Bad > 0 {
		return fmt.Errorf("%d of %d files are bad", report.Bad, report.Files)
	}
	return nil
}

// lockFiles locks every stored file again, after a restore from a copy.
func lockFiles(ctx context.Context, logger *slog.Logger, getenv config.Getenv) error {
	store, pool, err := openFiles(ctx, logger, getenv)
	if err != nil {
		return err
	}
	defer pool.Close()
	if store.Lock() == filestore.LockNone {
		return errors.New("the file store locks nothing")
	}
	if state := store.Check(ctx); state != filestore.Ready {
		return fmt.Errorf("the file store is not ready: %s", state)
	}
	report, err := vault.LockAll(ctx, pool, store, logger, time.Now())
	if err != nil {
		return err
	}
	logger.InfoContext(ctx, "files locked", "files", report.Files, "locked", report.Locked, "bad", report.Bad)
	if report.Bad > 0 {
		return fmt.Errorf("%d of %d files are bad", report.Bad, report.Files)
	}
	return nil
}

// fileStore builds the store of the settings, nil without one.
func fileStore(files config.Files) (filestore.Store, error) {
	switch {
	case files.Endpoint != "":
		store, err := filestore.NewS3(filestore.S3Options{
			Endpoint: files.Endpoint, Region: files.Region, Bucket: files.Bucket,
			AccessKey: files.AccessKey, SecretKey: files.SecretKey, Mode: filestore.Lock(files.LockMode),
		})
		if err != nil {
			return nil, err
		}
		return store, nil
	case files.Folder != "":
		return filestore.NewFolder(files.Folder), nil
	}
	return nil, nil
}
