package api

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/google/uuid"
	"go.temporal.io/sdk/client"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"temporal-wiki/shared/db"
	temporalpkg "temporal-wiki/shared/temporal"
)

var (
	ErrScanNotFound = errors.New("scan not found")
	ErrInvalidURL   = errors.New("page_url must be a Wikipedia article (*.wikipedia.org)")
)

type ScanDetails struct {
	Scan       db.ScanRequest
	LinkedURLs []string
}

type ScanService struct {
	db     *gorm.DB
	tc     client.Client
	logger *zap.Logger
}

func newScanService(database *gorm.DB, tc client.Client, logger *zap.Logger) *ScanService {
	return &ScanService{db: database, tc: tc, logger: logger}
}

func (s *ScanService) Create(pageURL string) (*db.ScanRequest, error) {
	if !isWikipediaURL(pageURL) {
		return nil, ErrInvalidURL
	}

	scanID := uuid.New().String()
	scan := &db.ScanRequest{
		ID:      scanID,
		PageURL: pageURL,
		Status:  "pending",
	}
	if err := s.db.Create(scan).Error; err != nil {
		return nil, fmt.Errorf("persisting scan: %w", err)
	}

	_, err := s.tc.ExecuteWorkflow(context.Background(),
		client.StartWorkflowOptions{
			ID:        scanID,
			TaskQueue: temporalpkg.TaskQueueWorkflow,
		},
		temporalpkg.WikiScanWorkflow,
		temporalpkg.WikiScanInput{ScanID: scanID, PageURL: pageURL},
	)
	if err != nil {
		if uerr := s.db.Model(scan).Update("status", "failed").Error; uerr != nil {
			s.logger.Error("failed to mark scan as failed after workflow start error",
				zap.String("scan_id", scanID), zap.Error(uerr))
		}
		return nil, fmt.Errorf("starting workflow: %w", err)
	}

	if err := s.db.Model(scan).Update("status", "running").Error; err != nil {
		s.logger.Error("failed to mark scan as running",
			zap.String("scan_id", scanID), zap.Error(err))
	}

	scan.Status = "running"
	return scan, nil
}

func (s *ScanService) Get(id string) (*ScanDetails, error) {
	var scan db.ScanRequest
	if err := s.db.First(&scan, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrScanNotFound
		}
		return nil, fmt.Errorf("fetching scan: %w", err)
	}

	details := &ScanDetails{Scan: scan}
	if scan.Status == "done" {
		var results []db.ScanResult
		if err := s.db.Where("scan_request_id = ?", id).Find(&results).Error; err != nil {
			return nil, fmt.Errorf("fetching linked URLs: %w", err)
		}
		details.LinkedURLs = make([]string, 0, len(results))
		for _, r := range results {
			details.LinkedURLs = append(details.LinkedURLs, r.LinkedURL)
		}
	}

	return details, nil
}

func (s *ScanService) List(page int) ([]db.ScanRequest, error) {
	limit := 20
	offset := (page - 1) * limit

	var scans []db.ScanRequest
	if err := s.db.Order("created_at DESC").Limit(limit).Offset(offset).Find(&scans).Error; err != nil {
		return nil, fmt.Errorf("listing scans: %w", err)
	}
	return scans, nil
}

func (s *ScanService) Ping() error {
	sqlDB, err := s.db.DB()
	if err != nil {
		return fmt.Errorf("acquiring sql.DB: %w", err)
	}
	return sqlDB.Ping()
}

func isWikipediaURL(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	return strings.HasSuffix(u.Hostname(), ".wikipedia.org")
}
