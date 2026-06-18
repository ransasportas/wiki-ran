package main

import (
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"temporal-wiki/shared/config"
	"temporal-wiki/shared/db"
	temporalpkg "temporal-wiki/shared/temporal"
)

func main() {
	logger, _ := zap.NewProduction()
	defer func() { _ = logger.Sync() }()

	cfg := config.Load()
	database := connectDatabase(cfg)

	tc, err := connectTemporal(cfg)
	if err != nil {
		logger.Fatal("failed to connect to temporal", zap.Error(err))
	}
	defer tc.Close()

	logger.Info("saver worker started", zap.String("task_queue", temporalpkg.TaskQueueSave))
	if err := runWorker(tc, cfg, &temporalpkg.SaveActivities{DB: database}); err != nil {
		logger.Fatal("saver worker stopped", zap.Error(err))
	}
}

func connectDatabase(cfg *config.Config) *gorm.DB {
	return db.Connect(cfg)
}

func connectTemporal(cfg *config.Config) (client.Client, error) {
	return client.Dial(client.Options{
		HostPort:  cfg.TemporalHost,
		Namespace: cfg.TemporalNamespace,
	})
}

func runWorker(tc client.Client, cfg *config.Config, activities *temporalpkg.SaveActivities) error {
	w := worker.New(tc, temporalpkg.TaskQueueSave, worker.Options{
		MaxConcurrentActivityExecutionSize: cfg.MaxConcurrentActivities,
	})
	w.RegisterActivity(activities)
	return w.Run(worker.InterruptCh())
}
