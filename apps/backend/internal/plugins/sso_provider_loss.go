package plugins

import (
	"context"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/plugins/store"
)

// SetSSOProviderLossGuard wires durable auth admission before serving.
func (s *Service) SetSSOProviderLossGuard(fn func(context.Context, string, bool) error) {
	s.ssoProviderLoss = fn
}

func (s *Service) guardSSOPluginLoss(ctx context.Context, rec *store.Record) error {
	if s.ssoProviderLoss == nil || rec == nil || !rec.Capabilities.Auth {
		return nil
	}
	confirmed, _ := ctx.Value(ssoLossConfirmation{}).(bool)
	return s.ssoProviderLoss(ctx, rec.ID, confirmed)
}

type ssoLossConfirmation struct{}

func ssoMutationContext(c *gin.Context) context.Context {
	ctx := c.Request.Context()
	if c.Query("confirm_sso_provider_loss") == "true" {
		return context.WithValue(ctx, ssoLossConfirmation{}, true)
	}
	return ctx
}

const ssoLossCodeKey = "code"

func respondSSOProviderLoss(c *gin.Context, err error) bool {
	var code string
	switch {
	case errors.Is(err, auth.ErrSSOProviderLossMode):
		code = "sso_provider_loss_restore_all"
	case errors.Is(err, auth.ErrSSOProviderLossConfirmation):
		code = "sso_provider_loss_confirmation"
	default:
		return false
	}
	c.JSON(http.StatusConflict, gin.H{actionErrorField: err.Error(), ssoLossCodeKey: code})
	return true
}
