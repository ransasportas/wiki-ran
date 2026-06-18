package temporal

import (
	"context"
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"temporal-wiki/shared/db"
)

type SaveActivities struct {
	DB *gorm.DB
}

func (a *SaveActivities) MarkScanFailedActivity(ctx context.Context, scanID string) error {
	return a.DB.WithContext(ctx).Model(&db.ScanRequest{}).
		Where("id = ? AND status NOT IN ?", scanID, []string{"done", "failed"}).
		Update("status", "failed").Error
}

func (a *SaveActivities) SaveActivity(ctx context.Context, input SaveInput) error {
	return a.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Mark the scan as running (idempotent — noop if already done).
		if err := tx.Model(&db.ScanRequest{}).
			Where("id = ? AND status != ?", input.ScanID, "done").
			Update("status", "running").Error; err != nil {
			return fmt.Errorf("updating scan status to running: %w", err)
		}

		// Bulk insert results; skip duplicates so retries are safe.
		if len(input.LinkedURLs) > 0 {
			results := make([]db.ScanResult, 0, len(input.LinkedURLs))
			for _, u := range input.LinkedURLs {
				results = append(results, db.ScanResult{
					ScanRequestID: input.ScanID,
					LinkedURL:     u,
				})
			}
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).
				Create(&results).Error; err != nil {
				return fmt.Errorf("inserting scan results: %w", err)
			}
		}

		// Mark done.
		if err := tx.Model(&db.ScanRequest{}).
			Where("id = ?", input.ScanID).
			Update("status", "done").Error; err != nil {
			return fmt.Errorf("updating scan status to done: %w", err)
		}

		return nil
	})
}
