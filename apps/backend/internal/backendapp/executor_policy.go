package backendapp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/executors/policy"
	"github.com/kdlbs/kandev/apps/backend/internal/plugins"
)

const executorPolicyPath = "/api/v1/instance/executor-policy"

type providerChoice struct {
	Name     string `json:"name"`
	Identity string `json:"identity"`
}

func canAdministerExecutorPolicy(id authn.Identity, multiTenant bool) bool {
	// The HTTP auth middleware supplies a synthetic admin only in single-user mode.
	if id.Synthetic {
		return id.IsAdmin()
	}
	if id.SessionID == "" || id.TokenID != "" {
		return false
	}
	if multiTenant {
		return id.Instance
	}
	return id.IsAdmin()
}

func registerExecutorPolicyRoutes(
	router *gin.Engine, p *policy.Policy, multiTenant bool, catalog *plugins.Service, log *logger.Logger,
	drain func(context.Context) error,
) {
	if p == nil {
		return
	}
	router.GET("/api/v1/executor-availability", func(c *gin.Context) {
		id, _ := authn.FromGin(c)
		c.JSON(http.StatusOK, gin.H{
			"effective":  p.View().Effective,
			"can_manage": canAdministerExecutorPolicy(id, multiTenant),
		})
	})
	admin := router.Group(executorPolicyPath, func(c *gin.Context) {
		id, _ := authn.FromGin(c)
		if !canAdministerExecutorPolicy(id, multiTenant) {
			c.AbortWithStatus(http.StatusNotFound)
		}
	})
	writeView := func(c *gin.Context, view policy.View) {
		providers := map[string]providerChoice{}
		if catalog != nil {
			entries, err := catalog.ListExecutorProviders(c.Request.Context())
			if err != nil {
				c.JSON(http.StatusServiceUnavailable, gin.H{errKey: "Executor provider catalog is unavailable."})
				return
			}
			for _, entry := range entries {
				providers[entry.ExecutorID] = providerChoice{Name: entry.DisplayName, Identity: entry.Identity}
			}
		}
		c.JSON(http.StatusOK, struct {
			policy.View
			Providers map[string]providerChoice `json:"providers"`
		}{view, providers})
	}
	admin.GET("", func(c *gin.Context) { writeView(c, p.View()) })
	admin.PUT("", func(c *gin.Context) { saveExecutorPolicy(c, p, drain, log, writeView) })
}

func saveExecutorPolicy(c *gin.Context, p *policy.Policy, drain func(context.Context) error, log *logger.Logger, writeView func(*gin.Context, policy.View)) {
	var input struct {
		Revision *uint64   `json:"revision"`
		Disabled *[]string `json:"disabled"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil || input.Revision == nil || input.Disabled == nil || decoder.Decode(new(any)) != io.EOF {
		c.JSON(http.StatusBadRequest, gin.H{errKey: "Provide the revision and disabled executor types."})
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(c.Request.Context()), time.Minute)
	defer cancel()
	id, _ := authn.FromGin(c)
	err := p.Save(ctx, policy.Settings{Revision: *input.Revision, Disabled: *input.Disabled}, drain)
	view := p.View()
	switch {
	case errors.Is(err, policy.ErrConflict):
		c.JSON(http.StatusConflict, gin.H{errKey: "Executor policy changed. Reload the current policy."})
	case errors.Is(err, policy.ErrInvalidType):
		c.JSON(http.StatusBadRequest, gin.H{errKey: err.Error()})
	case errors.Is(err, policy.ErrCleanup) && view.Status == "cleanup_failed":
		log.Warn("Executor policy is enforced but cleanup failed", zap.Uint64("revision", view.Revision), zap.String("actor", id.UserID), zap.Error(err))
		writeView(c, view)
	case err != nil:
		log.Error("Executor policy save failed", zap.Error(err))
		c.JSON(http.StatusServiceUnavailable, gin.H{errKey: "Executor policy could not be saved."})
	default:
		log.Info("Executor policy saved", zap.Uint64("revision", view.Revision), zap.String("actor", id.UserID))
		writeView(c, view)
	}
}

func reconcileStartupExecutorPolicy(ctx context.Context, p *policy.Policy, drain func(context.Context) error) error {
	if p == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	return p.Reconcile(ctx, drain)
}
