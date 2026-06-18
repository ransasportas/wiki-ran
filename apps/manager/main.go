package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"temporal-wiki/apps/manager/internal/api"
	"temporal-wiki/shared/config"
	"temporal-wiki/shared/db"
	temporalpkg "temporal-wiki/shared/temporal"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"go.uber.org/zap"
)

func main() {
	logger, _ := zap.NewProduction()
	defer func() { _ = logger.Sync() }()

	cfg := config.Load()

	database := db.Connect(cfg)

	tc, err := client.Dial(client.Options{
		HostPort:  cfg.TemporalHost,
		Namespace: cfg.TemporalNamespace,
	})
	if err != nil {
		logger.Fatal("failed to connect to temporal", zap.Error(err))
	}
	defer tc.Close()

	// Manager hosts the workflow definition so it can orchestrate Scraper and Saver.
	w := worker.New(tc, temporalpkg.TaskQueueWorkflow, worker.Options{
		MaxConcurrentWorkflowTaskExecutionSize: cfg.MaxConcurrentWorkflows,
	})
	w.RegisterWorkflow(temporalpkg.WikiScanWorkflow)

	if err := w.Start(); err != nil {
		logger.Fatal("failed to start workflow worker", zap.Error(err))
	}
	defer w.Stop()

	router := api.NewRouter(api.Deps{
		DB:     database,
		TC:     tc,
		Logger: logger,
	})

	srv := &http.Server{
		Addr:    cfg.ListenAddr,
		Handler: router,
	}

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		logger.Info("manager listening", zap.String("addr", cfg.ListenAddr))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Fatal("server error", zap.Error(err))
		}
	}()

	<-quit
	logger.Info("shutting down manager")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("shutdown error", zap.Error(err))
	}
}
