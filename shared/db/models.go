package db

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type ScanRequest struct {
	ID        string         `gorm:"type:uuid;primaryKey" json:"id"`
	PageURL   string         `gorm:"type:text;not null;index" json:"page_url"`
	Status    string         `gorm:"type:varchar(20);not null;default:'pending'" json:"status"` // pending|running|done|failed
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}

type ScanResult struct {
	ID            string    `gorm:"type:uuid;primaryKey" json:"id"`
	ScanRequestID string    `gorm:"type:uuid;not null;uniqueIndex:idx_scan_result_unique" json:"scan_request_id"`
	LinkedURL     string    `gorm:"type:text;not null;uniqueIndex:idx_scan_result_unique" json:"linked_url"`
	CreatedAt     time.Time `json:"created_at"`
}

func (r *ScanRequest) BeforeCreate(tx *gorm.DB) error {
	if r.ID == "" {
		r.ID = uuid.New().String()
	}
	return nil
}

func (r *ScanResult) BeforeCreate(tx *gorm.DB) error {
	if r.ID == "" {
		r.ID = uuid.New().String()
	}
	return nil
}
