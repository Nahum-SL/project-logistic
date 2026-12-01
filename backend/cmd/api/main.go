package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"project-logistic/backend/internal/documents"
	"project-logistic/backend/internal/platform/config"
	"project-logistic/backend/internal/platform/database"
	"project-logistic/backend/internal/platform/httpserver"
	"project-logistic/backend/internal/platform/objectstore"
	"project-logistic/backend/internal/purchases"
	"project-logistic/backend/internal/suppliers"
	"project-logistic/backend/internal/vehicles"
)

const shutdownTimeout = 10 * time.Second

func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(runHealthcheck())
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	if err := run(logger); err != nil {
		logger.Error("application stopped with an error", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}

	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	db, err := database.New(ctx, cfg)
	if err != nil {
		return fmt.Errorf("initialize database: %w", err)
	}
	defer db.Close()

	// Suppliers
	supplierRepository := suppliers.NewRepository(db)
	supplierService := suppliers.NewService(supplierRepository)
	supplierHandler := suppliers.NewHTTPHandler(supplierService, logger)

	// Purchases
	purchaseRepository := purchases.NewRepository(db)
	purchaseService := purchases.NewService(purchaseRepository)
	purchaseHandler := purchases.NewHTTPHandler(purchaseService, logger)

	// Vehicle
	vehicleRepository := vehicles.NewRepository(db)
	vehicleService := vehicles.NewService(vehicleRepository)
	vehicleHandler := vehicles.NewHTTPHandler(vehicleService, logger)

	// Documents
	documentOptions := []documents.Option{}

	if cfg.Storage.Enabled() {
		store, err := objectstore.New(ctx, cfg.Storage)
		if err != nil {
			return fmt.Errorf("initialize object storage: %w", err)
		}

		documentOptions = append(documentOptions, documents.WithObjectStore(store))
	} else {
		logger.Warn("object storage is not configured; document file endpoints are disabled")
	}

	documentRepository := documents.NewRepository(db)
	documentService := documents.NewService(documentRepository, documentOptions...)
	documentHandler := documents.NewHTTPHandler(documentService, logger)

	handler := httpserver.NewHandler(
		db,
		logger,
		supplierHandler,
		purchaseHandler,
		vehicleHandler,
		documentHandler,
	)

	server := httpserver.New(
		fmt.Sprintf(":%d", cfg.HTTPPort),
		handler,
	)

	serverErrors := make(chan error, 1)

	go func() {
		logger.Info(
			"HTTP server starting",
			"address", server.Addr,
			"environment", cfg.AppEnv,
		)

		serverErrors <- server.ListenAndServe()
	}()

	select {
	case err := <-serverErrors:
		if !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("HTTP server: %w", err)
		}

		return nil

	case <-ctx.Done():
		logger.Info("shutdown signal received")
	}

	shutdownCtx, cancel := context.WithTimeout(
		context.Background(),
		shutdownTimeout,
	)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		_ = server.Close()
		return fmt.Errorf("graceful shutdown: %w", err)
	}

	logger.Info("HTTP server stopped gracefully")

	return nil
}
