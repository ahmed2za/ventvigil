// Command ventvigil runs the VentVigil backend.
//
//	ventvigil            serve the API and consume MQTT
//	ventvigil migrate    apply database migrations
//	ventvigil migrate down   roll every migration back
//	ventvigil pki [dir]      create or renew the certificates (default /pki)
//	ventvigil healthcheck    exit 0 if the local API answers /healthz (for Docker)
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ahmed2za/ventvigil/backend/internal/adapter/pki"
	"github.com/ahmed2za/ventvigil/backend/internal/adapter/postgres"
	"github.com/ahmed2za/ventvigil/backend/internal/app"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) > 0 && args[0] == "healthcheck" {
		return healthcheck(os.Getenv("VENTVIGIL_HTTP_ADDR"))
	}
	if len(args) > 0 && args[0] == "pki" {
		dir := "/pki"
		if len(args) > 1 {
			dir = args[1]
		}
		return pki.Init(dir, []string{"mosquitto", "localhost"})
	}
	cfg, err := app.LoadConfig(os.Getenv)
	if err != nil {
		return err
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	slog.SetDefault(log)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	switch {
	case len(args) == 0 || args[0] == "serve":
		c, err := app.Build(ctx, cfg, log)
		if err != nil {
			return err
		}
		return c.Run(ctx)
	case args[0] == "migrate":
		pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
		if err != nil {
			return err
		}
		defer pool.Close()
		if len(args) > 1 && args[1] == "down" {
			return postgres.MigrateDownAll(ctx, pool)
		}
		if err := postgres.MigrateUp(ctx, pool); err != nil {
			return err
		}
		log.Info("migrations applied")
		return nil
	}
	return fmt.Errorf("unknown command %q (want serve, migrate or pki)", args[0])
}

// healthcheck lets the distroless image, which has no curl, check itself.
func healthcheck(addr string) error {
	if addr == "" {
		addr = ":8080"
	}
	if strings.HasPrefix(addr, ":") {
		addr = "127.0.0.1" + addr
	}
	client := http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://" + addr + "/healthz")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("healthz: %s", resp.Status)
	}
	return nil
}
