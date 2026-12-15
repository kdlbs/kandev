package remotemachines

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/remotemachines/wire"
	"go.uber.org/zap"
)

const maxClaimBodyBytes = 16 * 1024

// RegisterPairingRoutes exposes the unauthenticated pairing surface. The claim
// secret authorizes claims; nothing here reads a session or exposes control.
func RegisterPairingRoutes(router gin.IRoutes, s *Service) {
	if s == nil {
		return
	}
	router.GET(wire.BootstrapPathPrefix+":code", s.handleBootstrap)
	router.GET(wire.HelperPathPrefix+":platform", s.handleHelper)
	router.POST(wire.ClaimPath, s.handleClaim)
}

func (s *Service) handleBootstrap(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	link, ok := s.activeLinkByCode(c.Request.Context(), strings.ToLower(c.Param("code")))
	script := renderUnavailableBootstrap()
	if ok {
		script = renderBootstrap(link.PairingURL, link.Code, s.helpers.Downloads(c.Request.Context(), link.PairingURL))
	}
	c.Data(http.StatusOK, "text/x-shellscript; charset=utf-8", []byte(script))
}

func (s *Service) activeLinkByCode(ctx context.Context, code string) (linkRow, bool) {
	var link linkRow
	if len(code) != linkCodeLength {
		return link, false
	}
	err := s.store.db.GetContext(ctx, &link, s.store.db.Rebind(`SELECT `+linkColumns+` FROM remote_machine_links WHERE code=?`), code)
	return link, err == nil && link.active(s.now())
}

func (s *Service) handleHelper(c *gin.Context) {
	platform := strings.Replace(c.Param("platform"), "-", "/", 1)
	goos, goarch, _ := strings.Cut(platform, "/")
	if s.helpers == nil || !wire.IsSupportedPlatform(goos, goarch) {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	path, err := s.helpers.source.ResolveHelper(c.Request.Context(), platform)
	if err != nil {
		s.log.Warn("remote machine helper unavailable", zap.String("platform", platform), zap.Error(err))
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	c.Header("Content-Disposition", `attachment; filename="agentctl"`)
	c.Header("Content-Type", "application/octet-stream")
	c.File(path)
}

func (s *Service) handleClaim(c *gin.Context) {
	var req wire.ClaimRequest
	if !decodeStrict(c, &req, maxClaimBodyBytes) {
		// A malformed body is refused and counted like any other bad claim.
		req = wire.ClaimRequest{}
	}
	resp, err := s.Claim(c.Request.Context(), c.ClientIP(), req)
	switch {
	case err == nil:
		c.JSON(http.StatusOK, resp)
	case errors.Is(err, ErrRateLimited):
		c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{errorKey: ErrRateLimited.Error()})
	case errors.Is(err, ErrClaimConflict):
		c.AbortWithStatusJSON(http.StatusConflict, gin.H{errorKey: ErrClaimConflict.Error()})
	case errors.Is(err, ErrClaimRejected), errors.Is(err, ErrInvalid):
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{errorKey: wire.RejectedCode})
	default:
		s.log.Error("remote machine claim failed", zap.Error(err))
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{errorKey: "remote_machines_operation_failed"})
	}
}
