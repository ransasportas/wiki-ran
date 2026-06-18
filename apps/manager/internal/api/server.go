package api

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"go.temporal.io/sdk/client"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

type Deps struct {
	DB     *gorm.DB
	TC     client.Client
	Logger *zap.Logger
}

func NewRouter(deps Deps) http.Handler {
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(requestLogger(deps.Logger))

	svc := newScanService(deps.DB, deps.TC, deps.Logger)
	h := &Handler{svc: svc, logger: deps.Logger}

	r.GET("/healthz", h.handle(h.Healthz))
	r.GET("/readyz", h.handle(h.Readyz))

	v1 := r.Group("/api/v1")
	{
		v1.POST("/scans", h.handle(h.CreateScan))
		v1.GET("/scans", h.handle(h.ListScans))
		v1.GET("/scans/:id", h.handle(h.GetScan))
	}

	return r
}

// handle wraps an error-returning handler. On error it logs the internal cause
// (if any) and writes the appropriate JSON response. On success it is a no-op.
func (h *Handler) handle(fn func(*gin.Context) error) gin.HandlerFunc {
	return func(c *gin.Context) {
		err := fn(c)
		if err == nil {
			return
		}

		var apiErr *APIError
		if !errors.As(err, &apiErr) {
			apiErr = ErrInternal("internal server error", err)
		}

		if apiErr.cause != nil {
			h.logger.Error(apiErr.Message,
				zap.Error(apiErr.cause),
				zap.String("method", c.Request.Method),
				zap.String("path", c.Request.URL.Path),
			)
		}

		c.JSON(apiErr.Status, gin.H{"error": apiErr.Message})
	}
}

func requestLogger(logger *zap.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()
		logger.Info("request",
			zap.String("method", c.Request.Method),
			zap.String("path", c.Request.URL.Path),
			zap.Int("status", c.Writer.Status()),
		)
	}
}
