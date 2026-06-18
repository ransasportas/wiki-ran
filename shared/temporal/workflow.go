package temporal

import (
	"time"

	sdktemporal "go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

func WikiScanWorkflow(ctx workflow.Context, input WikiScanInput) (retErr error) {
	// On any failure, mark the scan as failed in Postgres so callers are not
	// left polling a scan stuck in "running" forever.
	defer func() {
		if retErr == nil {
			return
		}
		failCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
			TaskQueue:           TaskQueueSave,
			StartToCloseTimeout: 10 * time.Second,
			RetryPolicy: &sdktemporal.RetryPolicy{
				MaximumAttempts: 3,
			},
		})
		var saveActs *SaveActivities
		_ = workflow.ExecuteActivity(failCtx, saveActs.MarkScanFailedActivity, input.ScanID).Get(ctx, nil)
	}()

	// Route ScrapeActivity to the Scraper service.
	scrapeCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		TaskQueue:           TaskQueueScrape,
		StartToCloseTimeout: 60 * time.Second,
		HeartbeatTimeout:    30 * time.Second,
		RetryPolicy: &sdktemporal.RetryPolicy{
			InitialInterval:        time.Second,
			BackoffCoefficient:     2.0,
			MaximumInterval:        30 * time.Second,
			MaximumAttempts:        5,
			NonRetryableErrorTypes: []string{"ErrNotWikipedia"},
		},
	})

	var scraped ScrapeResult
	var scrapeActs *ScrapeActivities
	if err := workflow.ExecuteActivity(scrapeCtx, scrapeActs.ScrapeActivity, input).Get(ctx, &scraped); err != nil {
		return err
	}

	// Route SaveActivity to the Saver service.
	saveCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		TaskQueue:           TaskQueueSave,
		StartToCloseTimeout: 60 * time.Second,
		RetryPolicy: &sdktemporal.RetryPolicy{
			MaximumAttempts: 5,
		},
	})

	var saveActs *SaveActivities
	return workflow.ExecuteActivity(saveCtx, saveActs.SaveActivity, SaveInput{
		ScanID:     scraped.ScanID,
		PageURL:    input.PageURL,
		LinkedURLs: scraped.LinkedURLs,
	}).Get(ctx, nil)
}
