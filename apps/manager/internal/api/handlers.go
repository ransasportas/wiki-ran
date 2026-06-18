package api

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type Handler struct {
	svc    *ScanService
	logger *zap.Logger
}

func (h *Handler) CreateScan(c *gin.Context) error {
	var req struct {
		PageURL string `json:"page_url" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		return ErrBadRequest(err.Error())
	}

	scan, err := h.svc.Create(req.PageURL)
	if err != nil {
		if errors.Is(err, ErrInvalidURL) {
			return ErrBadRequest(ErrInvalidURL.Error())
		}
		return ErrInternal("failed to create scan", err)
	}

	c.JSON(http.StatusAccepted, gin.H{
		"scan_id":  scan.ID,
		"page_url": scan.PageURL,
		"status":   scan.Status,
	})
	return nil
}

func (h *Handler) GetScan(c *gin.Context) error {
	details, err := h.svc.Get(c.Param("id"))
	if err != nil {
		if errors.Is(err, ErrScanNotFound) {
			return ErrNotFound(ErrScanNotFound.Error())
		}
		return ErrInternal("failed to get scan", err)
	}

	c.JSON(http.StatusOK, gin.H{
		"scan_id":     details.Scan.ID,
		"page_url":    details.Scan.PageURL,
		"status":      details.Scan.Status,
		"linked_urls": details.LinkedURLs,
		"created_at":  details.Scan.CreatedAt,
	})
	return nil
}

func (h *Handler) ListScans(c *gin.Context) error {
	page := 1
	if p := c.Query("page"); p != "" {
		if n, err := strconv.Atoi(p); err == nil && n > 0 {
			page = n
		}
	}

	scans, err := h.svc.List(page)
	if err != nil {
		return ErrInternal("failed to list scans", err)
	}

	c.JSON(http.StatusOK, gin.H{
		"page":  page,
		"scans": scans,
	})
	return nil
}

func (h *Handler) Healthz(c *gin.Context) error {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
	return nil
}

func (h *Handler) Readyz(c *gin.Context) error {
	if err := h.svc.Ping(); err != nil {
		return ErrUnavailable("db ping failed", err)
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
	return nil
}
