package proxy

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const (
	healthPath            = "/healthz"
	healthReasonDatabase  = "database"
	healthReasonLogOutput = "log_output"
)

func healthHandler(store *managedTenantStore, logger *zap.SugaredLogger) gin.HandlerFunc {
	return func(request *gin.Context) {
		request.Header("Cache-Control", "no-store")
		probeContext, cancel := context.WithTimeout(request.Request.Context(), time.Second)
		defer cancel()
		if err := store.database.checkHealth(probeContext); err != nil {
			rejectHealth(request, logger, healthReasonDatabase, err)
			return
		}
		// Sync fails when the log destination is blocked or refuses entries.
		if err := logger.Sync(); err != nil {
			rejectHealth(request, logger, healthReasonLogOutput, err)
			return
		}
		request.JSON(http.StatusOK, gin.H{"status": "ok"})
	}
}

func rejectHealth(request *gin.Context, logger *zap.SugaredLogger, reason string, err error) {
	logger.Errorw("health probe failed", "reason", reason, "error", err)
	request.JSON(http.StatusServiceUnavailable, gin.H{"status": "unavailable", "reason": reason})
}
