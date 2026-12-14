package backups

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"maps"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/kdlbs/kandev/apps/backend/internal/system/jobs"
	"github.com/kdlbs/kandev/apps/backend/internal/system/restart"
)

const (
	RecoveryHeader = "X-Kandev-Restore-Recovery"
	recoveryTTL    = time.Hour
	maxRecoveries  = 64
)

var errRecoveryCapacity = errors.New("too many restore recovery requests")

type restoreRecovery struct {
	digest    [sha256.Size]byte
	expires   time.Time
	restartMu sync.Mutex
	accepted  *restart.RestartResponse
}

func (s *Service) restoreWithRecovery(ctx context.Context, name, confirm string) (string, string, error) {
	if confirm != RestoreConfirmToken {
		return "", "", errRestoreConfirm
	}

	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", "", err
	}
	proof := base64.RawURLEncoding.EncodeToString(raw[:])

	s.recoveryMu.Lock()
	defer s.recoveryMu.Unlock()
	now := time.Now()
	maps.DeleteFunc(s.recoveries, func(_ string, recovery *restoreRecovery) bool {
		return !now.Before(recovery.expires)
	})
	if len(s.recoveries) >= maxRecoveries {
		return "", "", errRecoveryCapacity
	}

	id, err := s.Restore(ctx, name, confirm)
	if err != nil {
		return "", "", err
	}
	s.recoveries[id] = &restoreRecovery{digest: sha256.Sum256([]byte(proof)), expires: now.Add(recoveryTTL)}
	return id, proof, nil
}

func (s *Service) authorizeRecovery(c *gin.Context) (*restoreRecovery, *jobs.Job) {
	proof := c.GetHeader(RecoveryHeader)
	if len(proof) != base64.RawURLEncoding.EncodedLen(32) {
		return nil, nil
	}
	id := c.Param("id")
	s.recoveryMu.Lock()
	recovery := s.recoveries[id]
	s.recoveryMu.Unlock()
	digest := sha256.Sum256([]byte(proof))
	if recovery == nil || !time.Now().Before(recovery.expires) ||
		subtle.ConstantTimeCompare(digest[:], recovery.digest[:]) != 1 {
		return nil, nil
	}
	return recovery, s.jobs.Get(id)
}

// RegisterRecoveryRoutes must run before the database-backed middleware.
// Only the restore proof authorizes these operations while SQLite is closed.
func RegisterRecoveryRoutes(router *gin.Engine, s *Service, manager restart.Manager, bootID string) {
	group := router.Group("/api/v1/system/restore-recovery")
	group.Use(func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Next()
	})
	group.GET("/:id", func(c *gin.Context) {
		_, job := s.authorizeRecovery(c)
		if job == nil {
			c.Status(http.StatusNotFound)
			return
		}
		supported := canRestartRestoredJob(job) && manager.Capability(c.Request.Context()).Supported
		c.JSON(http.StatusOK, gin.H{"job": job, "boot_id": bootID, "restart_supported": supported})
	})
	group.POST("/:id/restart", func(c *gin.Context) {
		recovery, job := s.authorizeRecovery(c)
		if job == nil {
			c.Status(http.StatusNotFound)
			return
		}
		requestRestoreRestart(c, recovery, job, manager)
	})
}

func canRestartRestoredJob(job *jobs.Job) bool {
	required, _ := job.Result["restart_required"].(bool)
	return job.Kind == "restore" && job.State == jobs.StateSucceeded && required
}

func requestRestoreRestart(c *gin.Context, recovery *restoreRecovery, job *jobs.Job, manager restart.Manager) {
	if !canRestartRestoredJob(job) {
		c.Status(http.StatusConflict)
		return
	}
	recovery.restartMu.Lock()
	defer recovery.restartMu.Unlock()
	if !time.Now().Before(recovery.expires) {
		c.Status(http.StatusNotFound)
		return
	}
	if recovery.accepted != nil {
		c.JSON(http.StatusAccepted, recovery.accepted)
		return
	}
	response, err := manager.RequestRestart(c.Request.Context())
	switch {
	case errors.Is(err, restart.ErrUnsupported):
		c.JSON(http.StatusNotImplemented, response)
	case err != nil || !response.Accepted:
		c.Status(http.StatusServiceUnavailable)
	default:
		recovery.accepted = &response
		c.JSON(http.StatusAccepted, response)
	}
}
