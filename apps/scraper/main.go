package main

import (
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"go.uber.org/zap"
	"temporal-wiki/shared/config"
	temporalpkg "temporal-wiki/shared/temporal"
	"temporal-wiki/shared/wikipedia"
)

func main() {
	logger, _ := zap.NewProduction()
	defer func() { _ = logger.Sync() }()

	cfg := config.Load()
	parser := wikipedia.NewParser(cfg.WikipediaTimeout)

	tc, err := connectTemporal(cfg)
	if err != nil {
		logger.Fatal("failed to connect to temporal", zap.Error(err))
	}
	defer tc.Close()

	logger.Info("scraper worker started", zap.String("task_queue", temporalpkg.TaskQueueScrape))
	if err := runWorker(tc, cfg, &temporalpkg.ScrapeActivities{Parser: parser}); err != nil {
		logger.Fatal("scraper worker stopped", zap.Error(err))
	}
}

func connectTemporal(cfg *config.Config) (client.Client, error) {
	return client.Dial(client.Options{
		HostPort:  cfg.TemporalHost,
		Namespace: cfg.TemporalNamespace,
	})
}

func runWorker(tc client.Client, cfg *config.Config, activities *temporalpkg.ScrapeActivities) error {
	w := worker.New(tc, temporalpkg.TaskQueueScrape, worker.Options{
		MaxConcurrentActivityExecutionSize: cfg.MaxConcurrentActivities,
	})
	w.RegisterActivity(activities)
	return w.Run(worker.InterruptCh())
}
