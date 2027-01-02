// SPDX-License-Identifier: Apache-2.0

// Command server is the burnlink server: `serve`, `healthcheck` and `version`.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"github.com/ostendorf-cloud/burnlink/internal/api/gen"
	"github.com/ostendorf-cloud/burnlink/internal/config"
	"github.com/ostendorf-cloud/burnlink/internal/httpserver"
	"github.com/ostendorf-cloud/burnlink/internal/metrics"
	"github.com/ostendorf-cloud/burnlink/internal/notify"
	"github.com/ostendorf-cloud/burnlink/internal/notify/mail"
	"github.com/ostendorf-cloud/burnlink/internal/notify/webhook"
	"github.com/ostendorf-cloud/burnlink/internal/ratelimit"
	"github.com/ostendorf-cloud/burnlink/internal/secrets"
	"github.com/ostendorf-cloud/burnlink/internal/store"
	"github.com/ostendorf-cloud/burnlink/internal/store/valkey"
)

// Set by the linker: -X main.version=... -X main.revision=...
var (
	version  = "dev"
	revision = "unknown"
)

// notifyShutdown is how long running deliveries get after the servers stopped. With
// httpserver.ShutdownTimeout it fits the 30 s Kubernetes gives a pod.
const notifyShutdown = 4 * time.Second

const usage = "usage: server <serve|healthcheck|version|--version>"

// versionLine is what `version` and `--version` print.
func versionLine() string { return fmt.Sprintf("burnlink %s (%s)", version, revision) }

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, usage)
		return 2
	}
	command := args[0]
	if command == "--version" {
		command = "version"
	}
	switch command {
	case "serve", "healthcheck", "version":
	default:
		fmt.Fprintln(os.Stderr, usage)
		return 2
	}

	if command == "version" {
		fmt.Println(versionLine())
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

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := execute(ctx, command); err != nil {
		logger.ErrorContext(ctx, "command failed", "command", command, "error", err)
		return 1
	}
	return 0
}

func execute(ctx context.Context, command string) error {
	if command == "healthcheck" {
		addr, err := config.LoadMetricsAddr(os.LookupEnv)
		if err != nil {
			return fmt.Errorf("load config: %w", err)
		}
		return httpserver.Healthcheck(ctx, addr)
	}

	cfg, err := config.Load(os.LookupEnv)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	slog.SetDefault(logger)
	logger.InfoContext(ctx, "starting", "version", version, "revision", revision)
	return serve(ctx, logger, cfg)
}

func serve(ctx context.Context, logger *slog.Logger, cfg config.Config) error {
	// The client connects on the first command, so a store that is down at start leaves the
	// process unready and not dead.
	backend, err := valkey.New(valkey.Options{
		Addr:     cfg.Store.Addr,
		Username: cfg.Store.Username.Reveal(),
		Password: cfg.Store.Password.Reveal(),
		TLS:      cfg.Store.TLS,
	})
	if err != nil {
		return fmt.Errorf("build the store client: %w", err)
	}
	defer func() {
		if err := backend.Close(); err != nil {
			logger.ErrorContext(ctx, "close the store client", "error", err)
		}
	}()
	vault := store.NewSecrets(backend)

	m := metrics.New()
	notifier, err := newNotifier(cfg.Notify, store.NewTargets(backend), logger, m)
	if err != nil {
		return fmt.Errorf("build the notifications: %w", err)
	}
	options := secrets.Config{
		Vault:           vault,
		Inbox:           store.NewRequests(backend, nil),
		MaxBytes:        cfg.Secrets.MaxBytes,
		LifetimeMin:     cfg.Secrets.LifetimeMin,
		LifetimeMax:     cfg.Secrets.LifetimeMax,
		LifetimeDefault: cfg.Secrets.LifetimeDefault,
		Limiter:         ratelimit.New(cfg.RateLimit.Burst, cfg.RateLimit.Per, ratelimit.MaxAddresses, nil),
		ClientIP:        ratelimit.NewResolver(cfg.TrustedProxies),
		RetryAfter:      cfg.RateLimit.Per / time.Duration(cfg.RateLimit.Burst),
		OwnHost:         cfg.APIURL != "",
		AllowedOrigins:  cfg.AllowedOrigins,
		Build:           gen.Version{Version: version, Commit: revision, GoVersion: runtime.Version()},
		Logger:          logger,
		Metrics:         m,
	}
	// Assigned only when set: a nil *notify.Notifier in the interface would not be nil.
	if notifier != nil {
		options.Notifier = notifier
		// Deferred after the store client, so it runs before the client is closed. The servers
		// have stopped by then.
		defer func() {
			closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), notifyShutdown)
			defer cancel()
			notifier.Close(closeCtx)
		}()
	}
	handler, err := secrets.New(options)
	if err != nil {
		return fmt.Errorf("build the secret endpoints: %w", err)
	}
	api, err := httpserver.New(httpserver.Options{
		Logger: logger, Metrics: m, Secrets: handler, AllowedOrigins: cfg.AllowedOrigins,
	})
	if err != nil {
		return fmt.Errorf("build the router: %w", err)
	}

	lifecycle := httpserver.NewLifecycle()
	apiService, err := httpserver.Listen(ctx, httpserver.NewServer(cfg.Addr, api))
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	operations, err := httpserver.Listen(ctx, httpserver.NewOperationsServer(cfg.MetricsAddr, m, vault, lifecycle))
	if err != nil {
		_ = apiService.Listener.Close()
		return fmt.Errorf("listen: %w", err)
	}

	err = httpserver.Run(ctx, logger, httpserver.ShutdownTimeout, lifecycle, apiService, operations)
	if err != nil && !errors.Is(err, context.Canceled) {
		return fmt.Errorf("run servers: %w", err)
	}
	return nil
}

// newNotifier builds the notifier of the channels that are on. It returns nil when both are off.
func newNotifier(cfg config.Notify, targets notify.Store, logger *slog.Logger, m *metrics.Metrics) (*notify.Notifier, error) {
	if !cfg.Webhook && !cfg.Mail {
		return nil, nil
	}
	options := notify.Config{Store: targets, AllowPrivate: cfg.AllowPrivate, Logger: logger, Metrics: m}
	if cfg.Webhook {
		options.Webhook = webhook.NewClient(cfg.AllowPrivate)
	}
	if cfg.Mail {
		client, err := mail.NewClient(mail.Config{
			Addr:     cfg.SMTP.Addr,
			From:     cfg.SMTP.From,
			Security: cfg.SMTP.Security,
			Username: cfg.SMTP.Username.Reveal(),
			Password: cfg.SMTP.Password.Reveal(),
		})
		if err != nil {
			return nil, fmt.Errorf("build the mail client: %w", err)
		}
		options.Mail = client
	}
	n, err := notify.New(options)
	if err != nil {
		return nil, fmt.Errorf("build the notifier: %w", err)
	}
	return n, nil
}
