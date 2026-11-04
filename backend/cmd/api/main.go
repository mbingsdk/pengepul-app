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

	"lame.local/backend/internal/documents"
	"lame.local/backend/internal/identity"
	"lame.local/backend/internal/inventoryapi"
	"lame.local/backend/internal/ownerops"
	"lame.local/backend/internal/platform/config"
	"lame.local/backend/internal/platform/database"
	"lame.local/backend/internal/platform/httpapi"
	"lame.local/backend/internal/platformadmin"
	"lame.local/backend/internal/purchase"
	"lame.local/backend/internal/salesapi"
	"lame.local/backend/internal/supplierfinance"
	"lame.local/backend/internal/weighing"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("application stopped", "error", err.Error())
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	auth, err := identity.Configure(identity.Store{Pool: pool}, os.Getenv)
	if err != nil {
		return err
	}
	server := &http.Server{
		Addr: cfg.HTTPAddr, Handler: httpapi.New(pool, logger, auth.Register, weighing.Service{Pool: pool}.Register, purchase.Service{Pool: pool}.Register, supplierfinance.Service{Pool: pool}.Register, inventoryapi.Service{Pool: pool}.Register, salesapi.Service{Pool: pool}.Register, ownerops.Service{Store: ownerops.Store{Pool: pool}}.Register, documents.Service{Store: documents.Store{Pool: pool}}.Register, platformadmin.Service{Store: platformadmin.Store{Pool: pool}}.Register, platformadmin.ApprovalService{Store: platformadmin.Store{Pool: pool}}.Register, platformadmin.TrialService{Store: platformadmin.Store{Pool: pool}}.Register, platformadmin.PlanService{Store: platformadmin.Store{Pool: pool}}.Register, platformadmin.CommercialService{Store: platformadmin.Store{Pool: pool}}.Register, platformadmin.BillingService{Store: platformadmin.Store{Pool: pool}}.Register, platformadmin.EntitlementService{Store: platformadmin.Store{Pool: pool}}.Register),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second,
		MaxHeaderBytes: 16 << 10,
	}
	failed := make(chan error, 1)
	go func() { failed <- server.ListenAndServe() }()
	logger.Info("api started", "address", cfg.HTTPAddr)
	select {
	case err := <-failed:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return errors.New("HTTP server failed to start")
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			_ = server.Close()
			return errors.New("HTTP shutdown timed out")
		}
		return nil
	}
}
