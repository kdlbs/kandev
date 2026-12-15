package api

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agentctl/envfile"
	"github.com/kandev/kandev/internal/agentctl/server/process"
	"github.com/kandev/kandev/internal/agentctl/types"
)

func (s *Server) handleListEnvFiles(c *gin.Context) {
	listing := s.procMgr.ListEnvFiles(c.Request.Context())
	s.logger.Debug("listed env files",
		zap.Int("count", len(listing.Files)), zap.Bool("truncated", listing.Truncated))
	c.JSON(http.StatusOK, listing)
}

func (s *Server) handleEditEnvFile(c *gin.Context) {
	var req types.EnvFileEditRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, types.EnvFileEditResponse{Code: types.EnvFileCodeInvalid, Error: "invalid request"})
		return
	}
	ownedCtx, release, err := s.procMgr.BeginOwnedOperation(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, types.EnvFileEditResponse{Code: types.EnvFileCodeUnavailable, Error: err.Error()})
		return
	}
	defer release()
	file, err := s.procMgr.EditEnvFile(ownedCtx, req)
	if err != nil {
		status, code := envFileErrorStatus(err)
		s.logger.Debug("env file edit rejected",
			zap.String("path", req.Path), zap.Int("ops", len(req.Ops)), zap.String("code", code))
		c.JSON(status, types.EnvFileEditResponse{Code: code, Error: err.Error()})
		return
	}
	s.logger.Debug("env file edited", zap.String("path", req.Path), zap.Int("ops", len(req.Ops)))
	c.JSON(http.StatusOK, types.EnvFileEditResponse{File: &file})
}

func envFileErrorStatus(err error) (int, string) {
	switch {
	case errors.Is(err, process.ErrEnvFileConflict):
		return http.StatusConflict, types.EnvFileCodeConflict
	case errors.Is(err, process.ErrEnvFileNotEditable), errors.Is(err, envfile.ErrNotEditable):
		return http.StatusForbidden, types.EnvFileCodeNotEditable
	case errors.Is(err, envfile.ErrInvalidKey):
		return http.StatusBadRequest, types.EnvFileCodeInvalidKey
	case errors.Is(err, envfile.ErrKeyExists):
		return http.StatusConflict, types.EnvFileCodeKeyExists
	case errors.Is(err, envfile.ErrInvalidValue), errors.Is(err, envfile.ErrInvalidOp), errors.Is(err, envfile.ErrKeyNotFound):
		return http.StatusBadRequest, types.EnvFileCodeInvalid
	default:
		return http.StatusInternalServerError, types.EnvFileCodeUnavailable
	}
}
