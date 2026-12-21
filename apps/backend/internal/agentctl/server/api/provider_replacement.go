package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/agentctl/server/adapter"
	"github.com/kandev/kandev/internal/agentctl/server/process"
	"github.com/kandev/kandev/internal/agentctl/types"
)

func (s *Server) handleProviderReplacement(c *gin.Context) {
	if !c.GetBool(authenticatedControlContextKey) {
		c.JSON(http.StatusForbidden, gin.H{errKey: "provider replacement requires authenticated control"})
		return
	}
	if c.Request.Method == http.MethodGet {
		s.handleProviderReplacementStatus(c)
		return
	}
	var req types.ProviderReplacementRequest
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 65536))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&req) != nil || decoder.Decode(new(any)) != io.EOF || req.OperationID == "" {
		c.JSON(http.StatusBadRequest, gin.H{errKey: "invalid provider replacement request"})
		return
	}
	// Abandon and retire must observe the previous action's durable outcome.
	s.providerReplacementMu.Lock()
	defer s.providerReplacementMu.Unlock()
	ctx, cancel := context.WithTimeout(context.WithoutCancel(c.Request.Context()), 60*time.Second)
	defer cancel()
	owned, release, err := s.procMgr.BeginOwnedOperation(ctx)
	if err == nil {
		defer release()
	}
	var receipt journal.ProviderReplacementReceipt
	if err == nil {
		receipt, err = s.providerReplacementAction(owned, req)
	}
	if err != nil {
		code, reason := providerReplacementFailure(err)
		s.logProviderReplacementFailure(req, reason)
		c.JSON(code, gin.H{errKey: "provider replacement cannot advance", providerReasonKey: reason})
		return
	}
	c.JSON(http.StatusOK, replacementReceiptStatus(receipt))
}

func providerReplacementFailure(err error) (int, string) {
	switch {
	case errors.Is(err, journal.ErrProviderReplacementConflict), errors.Is(err, process.ErrProviderReplacementPending):
		return http.StatusConflict, "provider_replacement_conflict"
	case errors.Is(err, context.DeadlineExceeded):
		return http.StatusGatewayTimeout, "provider_replacement_timeout"
	case errors.Is(err, journal.ErrJournalCorrupt), errors.Is(err, journal.ErrJournalClosed),
		errors.Is(err, journal.ErrJournalFull), errors.Is(err, journal.ErrJournalNewerVersion):
		return http.StatusInternalServerError, "provider_replacement_storage"
	default:
		return http.StatusConflict, "provider_replacement_unavailable"
	}
}

// Provider errors can contain private arguments, credentials, and server URLs.
func (s *Server) logProviderReplacementFailure(req types.ProviderReplacementRequest, reason string) {
	fields := append(s.diagnosticIdentityFields(), zap.String(providerReasonKey, reason))
	if isCanonicalUUID(req.OperationID) {
		fields = append(fields, zap.String("operation_id", req.OperationID))
	}
	switch req.Action {
	case types.ProviderReplacementActionPrepare, types.ProviderReplacementActionRelease,
		types.ProviderReplacementActionRetire, types.ProviderReplacementActionActivate,
		types.ProviderReplacementActionAccept, types.ProviderReplacementActionAbandon:
		fields = append(fields, zap.String("action", req.Action))
	}
	s.logger.Warn("provider replacement cannot advance", fields...)
}

func (s *Server) handleProviderReplacementStatus(c *gin.Context) {
	storage, err := s.procMgr.DeliveryJournal()
	if err != nil {
		c.JSON(http.StatusConflict, gin.H{errKey: "provider replacement storage is unavailable"})
		return
	}
	receipt, err := storage.ReadProviderReplacement(c.Request.Context(), c.Query("operation_id"))
	if err != nil {
		c.JSON(http.StatusConflict, gin.H{errKey: "provider replacement status is unavailable"})
		return
	}
	if receipt.OperationID != "" {
		c.JSON(http.StatusOK, replacementReceiptStatus(receipt))
		return
	}
	source, err := s.procMgr.ProviderReplacementSource()
	if err != nil {
		c.JSON(http.StatusConflict, gin.H{errKey: "provider replacement source is unavailable"})
		return
	}
	status := types.ProviderReplacementStatus{Phase: "idle", Source: source}
	if id := c.Query("operation_id"); id != "" {
		status.Phase = types.ProviderReplacementPhaseMissing
		status.OperationID = id
	}
	if provider, ok := s.procMgr.GetAdapter().(adapter.ProviderMCPReplacer); ok && provider.ProviderMCPReplacementSupported() {
		status.Capability = types.ProviderMCPReplacementCapability
		status.Ready = s.verifyProviderReplacementSource(c.Request.Context(), source) == nil
	}
	c.JSON(http.StatusOK, status)
}

func (s *Server) providerReplacementAction(ctx context.Context, req types.ProviderReplacementRequest) (journal.ProviderReplacementReceipt, error) {
	storage, err := s.procMgr.DeliveryJournal()
	if err != nil {
		return journal.ProviderReplacementReceipt{}, err
	}
	if req.Action == types.ProviderReplacementActionPrepare {
		return s.prepareProviderReplacement(ctx, storage, req)
	}
	receipt, err := storage.ReadProviderReplacement(ctx, req.OperationID)
	if err != nil {
		return receipt, err
	}
	if receipt.OperationID == "" || replacementReceiptSource(receipt) != req.Source {
		return receipt, journal.ErrProviderReplacementConflict
	}
	if req.Action == types.ProviderReplacementActionAbandon {
		return s.abandonProviderCandidate(ctx, storage, receipt, req.ExpectedVersion)
	}
	if req.Action == types.ProviderReplacementActionActivate {
		return s.activateProviderReplacement(ctx, storage, receipt, req)
	}
	if req.Action == types.ProviderReplacementActionAccept {
		return s.acceptProviderReplacement(ctx, storage, receipt, req)
	}
	if req.Action == types.ProviderReplacementActionRetire {
		return s.retirePreparedProvider(ctx, storage, receipt, req.ExpectedVersion)
	}
	if req.Action == types.ProviderReplacementActionRelease {
		if receipt.Phase == journal.ProviderReplacementReleased {
			return receipt, s.finishReleasedProvider(receipt)
		}
		if receipt.Version != req.ExpectedVersion {
			return receipt, journal.ErrProviderReplacementConflict
		}
		return s.releasePreparedProvider(ctx, storage, receipt)
	}
	return receipt, errors.New("unsupported provider replacement action")
}

func replacementSourceHash(source types.ProviderReplacementSource) string {
	raw, _ := json.Marshal(source)
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}

func replacementReceiptSource(r journal.ProviderReplacementReceipt) types.ProviderReplacementSource {
	return types.ProviderReplacementSource{ExecutionID: r.ExecutionID, TaskID: r.SourceTaskID, SessionID: r.SessionID, HelperID: r.HelperID, ProcessGeneration: r.SourceProcessGeneration, ConfigurationRevision: r.SourceConfigRevision, StopGeneration: r.SourceStopGeneration, BindingID: r.SourceBindingID, ProfileDigest: r.SourceProfileDigest, HarnessGeneration: r.SourceHarnessGeneration, StreamID: r.SourceStreamID, IncarnationID: r.SourceIncarnationID, NativeSessionID: r.NativeSessionID}
}

func replacementReceiptStatus(r journal.ProviderReplacementReceipt) types.ProviderReplacementStatus {
	status := types.ProviderReplacementStatus{OperationID: r.OperationID, Phase: string(r.Phase), Version: r.Version, Source: replacementReceiptSource(r), FailureCode: r.FailureCode, SourceTerminated: r.SourceTerminated, NativeResumeConfirmed: r.NativeResumeConfirmed, Catalog: r.Catalog, CatalogUnverified: r.CatalogUnverified}
	if r.TargetScope.BindingID != "" {
		scope := r.TargetScope
		status.Scope = &scope
	}
	return status
}
