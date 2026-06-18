package main

import (
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"go.uber.org/zap"
	"temporal-wiki/shared/config"
	"temporal-wiki/shared/db"
	temporalpkg "temporal-wiki/shared/temporal"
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

	w := worker.New(tc, temporalpkg.TaskQueueSave, worker.Options{
		MaxConcurrentActivityExecutionSize: cfg.MaxConcurrentActivities,
	})
	w.RegisterActivity(&temporalpkg.SaveActivities{DB: database})

	logger.Info("saver worker started", zap.String("task_queue", temporalpkg.TaskQueueSave))
	if err := w.Run(worker.InterruptCh()); err != nil {
		logger.Fatal("saver worker stopped", zap.Error(err))
	}
}
