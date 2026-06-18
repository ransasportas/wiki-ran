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

	tc, err := client.Dial(client.Options{
		HostPort:  cfg.TemporalHost,
		Namespace: cfg.TemporalNamespace,
	})
	if err != nil {
		logger.Fatal("failed to connect to temporal", zap.Error(err))
	}
	defer tc.Close()

	parser := wikipedia.NewParser(cfg.WikipediaTimeout)

	w := worker.New(tc, temporalpkg.TaskQueueScrape, worker.Options{
		MaxConcurrentActivityExecutionSize: cfg.MaxConcurrentActivities,
	})
	w.RegisterActivity(&temporalpkg.ScrapeActivities{Parser: parser})

	logger.Info("scraper worker started", zap.String("task_queue", temporalpkg.TaskQueueScrape))
	if err := w.Run(worker.InterruptCh()); err != nil {
		logger.Fatal("scraper worker stopped", zap.Error(err))
	}
}
