// Command server is the single deployable binary for the reimbursement app: it
// loads config from the environment, opens the Postgres pool, wires sessions,
// i18n, the renderer, and the chi router, then serves with graceful shutdown.
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/alexedwards/scs/pgxstore"
	"github.com/alexedwards/scs/v2"

	"disbursement/internal/i18n"
	"disbursement/internal/notify"
	"disbursement/internal/render"
	"disbursement/internal/store"
	"disbursement/internal/web"
)

type config struct {
	ListenAddr    string
	DatabaseURL   string
	SessionSecret string
	FrontendDir   string
	DevMode       bool

	// Outbound email (US4). SMTP is wired only when SMTPHost is set; otherwise
	// the server runs with the no-op notifier.
	SMTPHost   string
	SMTPPort   string
	SMTPFrom   string
	SMTPUser   string
	SMTPPass   string
	AppBaseURL string
}

func loadConfig() config {
	cfg := config{
		ListenAddr:    getenv("LISTEN_ADDR", ":8080"),
		DatabaseURL:   os.Getenv("DATABASE_URL"),
		SessionSecret: os.Getenv("SESSION_SECRET"),
		FrontendDir:   getenv("FRONTEND_DIR", "../frontend"),
		DevMode:       isTruthy(os.Getenv("DEV_MODE")),
		SMTPHost:      os.Getenv("SMTP_HOST"),
		SMTPPort:      getenv("SMTP_PORT", "1025"),
		SMTPFrom:      getenv("SMTP_FROM", "no-reply@reimbursement.local"),
		SMTPUser:      os.Getenv("SMTP_USER"),
		SMTPPass:      os.Getenv("SMTP_PASS"),
		AppBaseURL:    getenv("APP_BASE_URL", "http://localhost:8080"),
	}
	return cfg
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func isTruthy(v string) bool {
	switch v {
	case "1", "true", "TRUE", "True", "yes", "on":
		return true
	}
	return false
}

func main() {
	if err := run(); err != nil {
		log.Fatalf("fatal: %v", err)
	}
}

func run() error {
	cfg := loadConfig()
	if cfg.DatabaseURL == "" {
		return errors.New("DATABASE_URL is required")
	}
	if cfg.SessionSecret == "" && !cfg.DevMode {
		return errors.New("SESSION_SECRET is required outside DEV_MODE")
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	st, err := store.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer st.Close()

	bundle, err := i18n.Load(cfg.FrontendDir + "/locales")
	if err != nil {
		return err
	}

	sessions := scs.New()
	sessions.Store = pgxstore.New(st.Pool())
	sessions.Lifetime = 12 * time.Hour
	sessions.Cookie.Name = "session"
	sessions.Cookie.Path = "/"
	sessions.Cookie.HttpOnly = true
	sessions.Cookie.SameSite = http.SameSiteLaxMode
	sessions.Cookie.Secure = !cfg.DevMode

	renderer := render.New(cfg.FrontendDir, bundle, cfg.DevMode)
	srv := web.NewServer(st, sessions, renderer, bundle, cfg.FrontendDir, cfg.DevMode)

	// Wire outbound email when an SMTP relay is configured (US4); otherwise the
	// server keeps its no-op notifier and simply logs nothing.
	if cfg.SMTPHost != "" {
		sender := notify.NewSMTPSender(notify.SMTPConfig{
			Host: cfg.SMTPHost, Port: cfg.SMTPPort, From: cfg.SMTPFrom,
			User: cfg.SMTPUser, Pass: cfg.SMTPPass,
		})
		srv.SetNotifier(web.NewMailNotifier(sender, st, cfg.AppBaseURL))
		log.Printf("email notifications enabled via %s:%s", cfg.SMTPHost, cfg.SMTPPort)
	} else {
		log.Print("SMTP_HOST not set; email notifications disabled")
	}

	httpServer := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           srv.Router(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	serveErr := make(chan error, 1)
	go func() {
		log.Printf("disbursement server listening on %s (dev=%v)", cfg.ListenAddr, cfg.DevMode)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveErr <- err
		}
	}()

	select {
	case err := <-serveErr:
		return err
	case <-ctx.Done():
		log.Println("shutdown signal received, draining connections")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return httpServer.Shutdown(shutdownCtx)
}
