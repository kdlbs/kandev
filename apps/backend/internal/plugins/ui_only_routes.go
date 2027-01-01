package plugins

import (
	"context"
	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/events/bus"
)

// Admission stays closed until a supported release floor is configured.
func (c *Controller) registerUIOnlyRoutes(api *gin.RouterGroup) {
	if !c.svc.workbenchEnabled || c.svc.uiOnly.floor == "" {
		return
	}
	api.GET("/ui-only/v1/active", c.uiInventory(false))
	api.GET("/ui-only/v1/admin", c.svc.requireNativeAdmin(), c.uiInventory(true))
	api.GET("/:id/ui-only/active/:installation/:revision/:digest", c.uiEntry)
	for _, action := range []string{"trial", "rollback", "entry", "cancel", uiActionPromote, uiActionDiscard, uiActionDisable, uiActionRemove} {
		api.POST("/:id/ui-only/"+action, c.svc.requireNativeAdmin(), c.uiMutation(action))
	}
}

func (s *Service) notifyUIChange() { s.publishUIHint("plugin.ui_only_changed") }

func (s *Service) publishUIHint(action string) {
	if s.eventBus != nil {
		_ = s.eventBus.Publish(context.Background(), action, bus.NewEvent(action, "plugins", struct{}{}))
	}
}
