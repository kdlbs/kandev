package plugins

import (
	"net/http"
	"os"
	"path/filepath"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/auth/authn"
)

const (
	uiJSONContentType = "application/json"
	uiActionPromote   = "promote"
	uiActionDisable   = "disable"
	uiActionRemove    = "remove"
	uiActionDiscard   = "discard"
)

func uiPrivate(c *gin.Context) bool {
	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	a, ok := authn.FromGin(c)
	if !ok || a.UserID == "" || (!a.Synthetic && a.SessionID == "") {
		c.AbortWithStatus(http.StatusUnauthorized)
		return false
	}
	return true
}

func (c *Controller) uiMutation(action string) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if !uiPrivate(ctx) {
			return
		}
		if ctx.ContentType() != uiJSONContentType {
			ctx.Status(415)
			return
		}
		var q uiRequestBody
		ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, 4096)
		if ctx.ShouldBindJSON(&q) != nil {
			ctx.Status(400)
			return
		}
		result, err := c.svc.mutateUI(ctx.Request.Context(), ctx.Param("id"), action, q)
		if action == uiActionPromote || action == uiActionDisable || action == uiActionRemove || action == uiActionDiscard {
			c.svc.notifyUIChange()
		}
		if err != nil {
			ctx.Status(http.StatusConflict)
			return
		}
		if data, ok := result.([]byte); ok {
			ctx.Data(200, "text/javascript", data)
			return
		}
		ctx.JSON(200, result)
	}
}

func (c *Controller) uiInventory(admin bool) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if !uiPrivate(ctx) {
			return
		}
		entries, err := os.ReadDir(filepath.Join(c.svc.pluginsDir, uiDir))
		if err != nil && !os.IsNotExist(err) {
			ctx.Status(503)
			return
		}
		items := []any{}
		for _, entry := range entries {
			if !entry.IsDir() || !uiID.MatchString(entry.Name()) {
				continue
			}
			if item := c.svc.uiItem(entry.Name(), admin); item != nil {
				items = append(items, item)
			}
		}
		ctx.JSON(200, gin.H{"Schema": 1, "Items": items, "Blocked": c.svc.uiOnly.blocked})
	}
}

func (s *Service) uiItem(id string, admin bool) any {
	lock := s.lifecycleLocks.lockFor(id)
	lock.Lock()
	defer lock.Unlock()
	root, err := os.OpenRoot(s.pluginsDir)
	if err != nil {
		return nil
	}
	defer func() { _ = root.Close() }()
	r, err := loadUI(root, id)
	if err != nil || s.uiCollision(id) {
		if admin {
			return gin.H{"ID": id, "Repair": true}
		}
		return nil
	}
	_, err = s.uiActive(root, r)
	if admin {
		return struct {
			*uiRecord
			Repair bool
		}{r, r.Enabled && err != nil}
	}
	if err != nil {
		return nil
	}
	return gin.H{"ID": id, "Installation": r.Installation, "Revision": r.Revision, "Digest": r.Current.Digest, "Version": r.Current.Version}
}

func (c *Controller) uiEntry(ctx *gin.Context) {
	if !uiPrivate(ctx) {
		return
	}
	id := ctx.Param("id")
	if !uiID.MatchString(id) {
		ctx.Status(404)
		return
	}
	lock := c.svc.lifecycleLocks.lockFor(id)
	lock.Lock()
	defer lock.Unlock()
	root, err := os.OpenRoot(c.svc.pluginsDir)
	if err != nil {
		ctx.Status(503)
		return
	}
	defer func() { _ = root.Close() }()
	r, err := loadUI(root, id)
	if err != nil || r.Current == nil || r.Installation != ctx.Param("installation") || strconv.FormatUint(r.Revision, 10) != ctx.Param("revision") || r.Current.Digest != ctx.Param("digest") {
		ctx.Status(404)
		return
	}
	data, err := c.svc.uiActive(root, r)
	if err != nil {
		ctx.Status(404)
		return
	}
	ctx.Data(200, "text/javascript", data)
}
