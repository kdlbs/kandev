package plugins

import (
	"context"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/agentctl/types"
)

const invalidPreviewCode = "invalid_preview"

type prepareFilePreviewRequest struct {
	mode      string
	SessionID string `json:"session_id"`
	Repo      string `json:"repo"`
	Path      string `json:"path"`
	ViewerID  string `json:"viewer_id"`
}

func (r prepareFilePreviewRequest) validPaths() bool {
	return len(r.Path) > 0 && len(r.Path) <= 4096 && len(r.Repo) <= 4096
}

func validFilePreviewSource(source *FilePreviewSource, scope filePreviewScope, policy filePreviewPolicy, mode string) bool {
	reader := source.Read != nil
	if mode == types.PreviewRangeMode {
		reader = source.ReadRange != nil
	}
	return source.WorkspaceID == scope.WorkspaceID && reader && source.Validate != nil && source.SizeBytes >= 0 && source.SizeBytes <= types.PreviewLimit(mode) && (!source.External || policy.Mode != filePreviewDeny)
}

func (s *Service) filePreviewGrantStore() *filePreviewGrants {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.filePreviewGrants == nil {
		s.filePreviewGrants = newFilePreviewGrants()
	}
	return s.filePreviewGrants
}

func (c *Controller) prepareFilePreview(ctx *gin.Context) {
	pluginID := ctx.Param("id")
	scope, ok := c.filePreviewPolicyIdentity(ctx)
	if !ok {
		return
	}
	req, ok := c.bindPrepareFilePreview(ctx, pluginID)
	if !ok {
		return
	}
	policies := c.svc.filePreviewPolicyStore()
	if policies == nil || c.svc.filePreviewBackend == nil {
		ctx.JSON(http.StatusServiceUnavailable, gin.H{"code": "preview_unavailable"})
		return
	}
	policy, err := policies.get(scope)
	if err != nil {
		ctx.JSON(http.StatusServiceUnavailable, gin.H{"code": "preview_policy_unavailable"})
		return
	}
	release, err := c.svc.filePreviewGrantStore().reserve(scope.UserID)
	if err != nil {
		ctx.JSON(http.StatusTooManyRequests, gin.H{"code": "preview_busy"})
		return
	}
	defer release()
	source, err := c.svc.filePreviewBackend(ctx.Request.Context(), req.SessionID, req.Repo, req.Path, req.mode)
	if errors.Is(err, ErrFilePreviewTooLarge) {
		ctx.JSON(http.StatusRequestEntityTooLarge, gin.H{"code": "preview_too_large"})
		return
	}
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"code": "preview_unavailable"})
		return
	}
	if source == nil || source.Close == nil {
		ctx.JSON(http.StatusServiceUnavailable, gin.H{"code": "preview_unavailable"})
		return
	}
	if !validFilePreviewSource(source, scope, policy, req.mode) {
		source.Close()
		ctx.JSON(http.StatusForbidden, gin.H{"code": "preview_denied"})
		return
	}
	wrapped := c.validatedFilePreviewSource(pluginID, req, scope, policy, source, policies)
	id, err := c.svc.filePreviewGrantStore().add(scope, policy.Revision, source.External && policy.Mode == filePreviewAsk, wrapped)
	if err != nil {
		source.Close()
		ctx.JSON(http.StatusTooManyRequests, gin.H{"code": "preview_busy"})
		return
	}
	ctx.Header("Cache-Control", "no-store")
	ctx.JSON(http.StatusOK, gin.H{"read_mode": req.mode, "id": id, "path": source.Path, "original_path": req.Path, "size_bytes": source.SizeBytes, "external": source.External, "execution_label": source.ExecutionLabel, "approval_required": source.External && policy.Mode == filePreviewAsk})
}

func (c *Controller) bindPrepareFilePreview(ctx *gin.Context, pluginID string) (prepareFilePreviewRequest, bool) {
	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, 16384)
	var req prepareFilePreviewRequest
	if ctx.ShouldBindJSON(&req) != nil || !isBoundedApprovalIdentifier(req.SessionID) || !req.validPaths() {
		ctx.JSON(http.StatusBadRequest, gin.H{"code": invalidPreviewCode})
		return req, false
	}
	mode, ok := c.filePreviewMode(pluginID, req.ViewerID, req.Path)
	if !ok {
		ctx.JSON(http.StatusBadRequest, gin.H{"code": invalidPreviewCode})
		return req, false
	}
	req.mode = mode
	return req, true
}

func (c *Controller) filePreviewMode(plugin, viewer, path string) (string, bool) {
	record, err := c.svc.Get(plugin)
	if err != nil || record.Status != StatusActive {
		return "", false
	}
	extension := strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), ".")
	for _, declared := range record.UI.FileViewers {
		if declared.ID != viewer {
			continue
		}
		for _, supported := range declared.Extensions {
			if supported == extension {
				return declared.ReadMode, true
			}
		}
	}
	return "", false
}

type filePreviewWriter struct {
	writer    io.Writer
	remaining int64
	validate  func() error
}

func (w *filePreviewWriter) Write(p []byte) (int, error) {
	if err := w.validate(); err != nil {
		return 0, err
	}
	if int64(len(p)) > w.remaining {
		return 0, io.ErrUnexpectedEOF
	}
	n, err := w.writer.Write(p)
	w.remaining -= int64(n)
	return n, err
}

type previewReadRequest struct {
	types.FilePreviewRange
	Approved bool `json:"approved"`
}

func (r previewReadRequest) valid(op string) bool {
	switch op {
	case types.PreviewRangeMode:
		return !r.Approved && r.Valid(types.MaxRangeFileBytes)
	case "approve":
		return r.Approved
	default:
		return op == "read"
	}
}

func (c *Controller) readFilePreview(ctx *gin.Context) { c.previewOperation(ctx, "read") }
func (c *Controller) readFilePreviewRange(ctx *gin.Context) {
	c.previewOperation(ctx, types.PreviewRangeMode)
}
func (c *Controller) approveFilePreview(ctx *gin.Context) { c.previewOperation(ctx, "approve") }
func (c *Controller) previewOperation(ctx *gin.Context, op string) {
	scope, ok := c.filePreviewPolicyIdentity(ctx)
	if !ok {
		return
	}
	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, 1024)
	var req previewReadRequest
	if ctx.ShouldBindJSON(&req) != nil || !req.valid(op) {
		ctx.JSON(http.StatusBadRequest, gin.H{"code": invalidPreviewCode})
		return
	}
	if req.Approved && !interactiveFilePreviewRequest(ctx) {
		return
	}
	policies := c.svc.filePreviewPolicyStore()
	if policies == nil {
		ctx.JSON(http.StatusServiceUnavailable, gin.H{"code": "preview_unavailable"})
		return
	}
	policy, err := policies.get(scope)
	if err != nil {
		ctx.JSON(http.StatusForbidden, gin.H{"code": "preview_denied"})
		return
	}
	store := c.svc.filePreviewGrantStore()
	token := ctx.Param("previewID")
	if op == "approve" {
		if err := store.approve(ctx.Request.Context(), token, scope, policy.Revision); err != nil {
			ctx.Status(http.StatusForbidden)
			return
		}
		ctx.Status(http.StatusNoContent)
		return
	}
	var section *types.FilePreviewRange
	if op == types.PreviewRangeMode {
		section = &req.FilePreviewRange
	}
	_ = http.NewResponseController(ctx.Writer).SetWriteDeadline(time.Now().Add(30 * time.Second))
	ctx.Header("Content-Type", "application/octet-stream")
	ctx.Header("Cache-Control", "no-store")
	ctx.Header("X-Content-Type-Options", "nosniff")
	ctx.Header("Content-Disposition", "attachment")
	err = store.transfer(ctx.Request.Context(), token, scope, policy.Revision, req.Approved, ctx.Writer, section)
	if err != nil {
		if !ctx.Writer.Written() {
			ctx.JSON(http.StatusForbidden, gin.H{"code": "preview_denied"})
		}
		return
	}
	// The browser requires this final byte and the exact admitted length before parsing.
	_, _ = ctx.Writer.Write([]byte{0})
}

func (c *Controller) cancelFilePreview(ctx *gin.Context) {
	scope, ok := c.filePreviewPolicyIdentity(ctx)
	if !ok {
		return
	}
	c.svc.filePreviewGrantStore().cancelOwned(ctx.Param("previewID"), scope)
	ctx.Status(http.StatusNoContent)
}

func (c *Controller) validatedFilePreviewSource(pluginID string, req prepareFilePreviewRequest, scope filePreviewScope, policy filePreviewPolicy, source *FilePreviewSource, policies *filePreviewPolicies) *filePreviewSource {
	wrapped := &filePreviewSource{Close: source.Close, Size: source.SizeBytes}
	wrapped.Validate = func(readCtx context.Context) error {
		if err := readCtx.Err(); err != nil {
			return err
		}
		if mode, ok := c.filePreviewMode(pluginID, req.ViewerID, req.Path); !ok || mode != req.mode {
			return errFilePreviewPolicy
		}
		record, err := c.svc.Get(pluginID)
		if err != nil || record.InstallationID != scope.InstallationID || filePreviewDigest(record) != scope.Digest {
			return errFilePreviewPolicy
		}
		current, err := policies.get(scope)
		if err != nil || current.Revision != policy.Revision {
			return errFilePreviewPolicy
		}
		return source.Validate(readCtx)
	}
	transfer := func(readCtx context.Context, w io.Writer, size int64, copyBytes func(io.Writer) error) error {
		validate := func() error { return wrapped.Validate(readCtx) }
		bounded := &filePreviewWriter{writer: w, remaining: size, validate: validate}
		if err := validate(); err != nil {
			return err
		}
		if err := copyBytes(bounded); err != nil {
			return err
		}
		if bounded.remaining != 0 {
			return io.ErrUnexpectedEOF
		}
		return validate()
	}
	if req.mode == types.PreviewRangeMode {
		wrapped.ReadRange = func(ctx context.Context, r types.FilePreviewRange, w io.Writer) error {
			return transfer(ctx, w, r.Length, func(dst io.Writer) error { return source.ReadRange(ctx, r, dst) })
		}
	} else {
		wrapped.Read = func(ctx context.Context, w io.Writer) error {
			return transfer(ctx, w, source.SizeBytes, func(dst io.Writer) error { return source.Read(ctx, dst) })
		}
	}
	return wrapped
}
