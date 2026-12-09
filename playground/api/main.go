// Command playground-api is the public front door of the playground.
//
// The page (GitHub Pages) never talks to the gateway directly. It sends a
// prompt here; this service checks that a person sent it (Cloudflare
// Turnstile), that the visitor is within their limit, then sends it to
// the gateway with the playground's own key and returns the decision and
// its explanation.
//
// It keeps nothing: no prompts, no answers, no IP addresses (visitors are
// counted under a keyed hash that changes on every restart).
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("playground api stopped", "error", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	gw := &gateway{url: cfg.GatewayURL, admin: cfg.AdminToken, client: &http.Client{Timeout: 60 * time.Second}}
	// Registers the three demo AI systems (if missing) and creates keys
	// for them. Keys live only in memory: a restart makes new ones.
	keys, err := gw.provision(ctx, log)
	if err != nil {
		return err
	}

	h := &handler{
		cfg:      cfg,
		gw:       gw,
		keys:     keys,
		verifier: turnstile{secret: cfg.TurnstileSecret, url: cfg.TurnstileURL, client: &http.Client{Timeout: 10 * time.Second}},
		limits:   newLimiter(cfg.VisitorPer10Min, cfg.VisitorPerDay, cfg.GlobalPerDay),
		log:      log,
	}
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           h.routes(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      90 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		srv.Shutdown(shutdown)
	}()
	log.Info("playground api listening", "addr", cfg.Addr, "origins", cfg.AllowedOrigins, "model", cfg.Model)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
