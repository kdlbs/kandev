package plugins

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/auth/authn"
)

// Browser routes for the viewer's own chat card. Every request resolves the
// signed-in person and workspace again; nothing is addressed by owner, so one
// account cannot name another's card. Bytes are private and never cached.

const cardChangedEvent = "plugin.chat_card_changed"

type cardRequest struct {
	WorkspaceID string `json:"workspaceId"`
	ID          string `json:"id"`
	Operation   string `json:"operation"`
	Action      string `json:"action"`
	Handle      string `json:"handle"`
	Reason      string `json:"reason"`
	RequestID   string `json:"requestId"`
	Revision    uint64 `json:"revision"`
	Page        *bool  `json:"page"`
	HomeHidden  *bool  `json:"homeHidden"`
	Direction   string `json:"direction"`
}

type cardSavedRequest struct {
	WorkspaceID  string          `json:"workspaceId"`
	ID           string          `json:"id"`
	Key          string          `json:"key"`
	Value        json.RawMessage `json:"value"`
	BaseRevision *uint64         `json:"baseRevision"`
	Selection    *uint64         `json:"selection"`
	Changed      *uint64         `json:"changed"`
	Digest       string          `json:"digest"`
	RequestID    string          `json:"requestId"`
}

type cardSendHTTPRequest struct {
	WorkspaceID string `json:"workspaceId"`
	ID          string `json:"id"`
	Digest      string `json:"digest"`
	Text        string `json:"text"`
}

type cardRuntimeErrorHTTPRequest struct {
	WorkspaceID string `json:"workspaceId"`
	ID          string `json:"id"`
	Digest      string `json:"digest"`
	Name        string `json:"name"`
	Message     string `json:"message"`
}

// SetChatCards wires the card routes. localAllowed reports whether the
// sign-in-off identity may see cards, which needs a loopback-only server.
func (s *Service) SetChatCards(cards *CardStore, localAllowed bool) {
	s.cards, s.cardsLocalAllowed = cards, localAllowed
}

// SetCardSendDeps wires the chat checker and sender for card button messages.
func (s *Service) SetCardSendDeps(deps CardSendDeps) {
	if s.cards != nil {
		s.cards.SetSendDeps(deps)
	}
}

// NotifyChatCardChange tells browsers to read their card again. It carries no data.
func (s *Service) NotifyChatCardChange() { s.publishUIHint(cardChangedEvent) }

func registerChatCardRoutes(api *gin.RouterGroup, ctrl *Controller) {
	group := api.Group("/chat-card/v1")
	group.GET("/state", ctrl.cardState)
	group.GET("/module/:digest", ctrl.cardModule)
	group.POST("/allow", ctrl.cardAllow)
	group.POST("/decline", ctrl.cardDecline)
	group.POST("/claim", ctrl.cardClaim)
	group.POST("/entry", ctrl.cardEntry)
	group.POST("/confirm", ctrl.cardConfirm)
	group.POST("/fail", ctrl.cardFail)
	group.POST("/undo", ctrl.cardUndo)
	group.POST("/remove", ctrl.cardRemove)
	group.POST("/page", ctrl.cardPage)
	group.POST("/home-hidden", ctrl.cardHomeHidden)
	group.POST("/reorder", ctrl.cardReorder)
	group.POST("/data", ctrl.cardData)
	group.POST("/refresh", ctrl.cardRefresh)
	group.POST("/send", ctrl.cardSend)
	group.POST("/runtime-error", ctrl.cardRuntimeError)
}

// cardViewer writes the refusal itself and returns false.
func (c *Controller) cardViewer(ctx *gin.Context, workspaceID string) (Author, string, bool) {
	if !uiPrivate(ctx) {
		return Author{}, "", false
	}
	identity, _ := authn.FromGin(ctx)
	if _, external := authn.ExternalAgentFromGin(ctx); external {
		dataFail(ctx, http.StatusForbidden, dataCodeDenied)
		return Author{}, "", false
	}
	if c.svc.cards == nil || c.svc.dataViews == nil {
		dataFail(ctx, http.StatusServiceUnavailable, dataCodeUnavailable)
		return Author{}, "", false
	}
	if workspaceID == "" || identity.Synthetic && !c.svc.cardsLocalAllowed {
		dataFail(ctx, http.StatusForbidden, dataCodeDenied)
		return Author{}, "", false
	}
	if err := c.svc.dataViews.AuthorizeWorkspaceAccess(ctx.Request.Context(), workspaceID); err != nil {
		dataFail(ctx, http.StatusForbidden, dataCodeDenied)
		return Author{}, "", false
	}
	viewer := Author{UserID: identity.UserID, Synthetic: identity.Synthetic, WorkspaceID: workspaceID}
	return viewer, identity.SessionID, true
}

// cardMutation also requires a JSON body and, to change what runs, an
// administrator: cards execute with the viewer's access.
func (c *Controller) cardMutation(ctx *gin.Context) (cardRequest, Author, string, bool) {
	var request cardRequest
	if ctx.ContentType() != uiJSONContentType {
		ctx.AbortWithStatus(http.StatusUnsupportedMediaType)
		return request, Author{}, "", false
	}
	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, 4096)
	if ctx.ShouldBindJSON(&request) != nil {
		ctx.AbortWithStatus(http.StatusBadRequest)
		return request, Author{}, "", false
	}
	viewer, session, ok := c.cardMutationViewer(ctx, request.WorkspaceID)
	return request, viewer, session, ok
}

func (c *Controller) cardMutationViewer(ctx *gin.Context, workspaceID string) (Author, string, bool) {
	viewer, session, ok := c.cardViewer(ctx, workspaceID)
	if !ok {
		return Author{}, "", false
	}
	if identity, _ := authn.FromGin(ctx); !identity.Synthetic && !identity.IsAdmin() {
		dataFail(ctx, http.StatusForbidden, dataCodeDenied)
		return Author{}, "", false
	}
	return viewer, session, true
}

func cardFail(ctx *gin.Context, err error) {
	var conflict *DraftConflictError
	var dataConflict *CardDataConflictError
	switch {
	case errors.As(err, &dataConflict):
		ctx.AbortWithStatusJSON(http.StatusConflict, gin.H{
			"code": "conflict", "message": dataConflict.Message, "values": dataConflict.Values,
			"selection": dataConflict.Selection, "changed": dataConflict.Changed, "digest": dataConflict.Digest,
		})
	case errors.As(err, &conflict):
		dataFail(ctx, http.StatusConflict, "conflict")
	case errors.Is(err, ErrCardRefreshChatGone):
		ctx.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
			"code": "invalidRequest", "message": "The chat is no longer available. Set this schedule again from the chat.",
		})
	case errors.Is(err, ErrCardSendNotAllowed):
		ctx.AbortWithStatusJSON(http.StatusForbidden, gin.H{
			"code": "sendNotAllowed", "message": "Approve this card before sending a message.",
		})
	case errors.Is(err, ErrCardSendChatGone):
		ctx.AbortWithStatusJSON(http.StatusGone, gin.H{
			"code": "chatGone", "message": "The chat that made this card is no longer available.",
		})
	case errors.Is(err, ErrCardSendChatBusy):
		ctx.AbortWithStatusJSON(http.StatusConflict, gin.H{
			"code": "chatBusy", "message": "The chat that made this card is busy. Wait for it to finish and try again.",
		})
	case errors.Is(err, ErrCardSendRateLimited):
		ctx.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
			"code": "rateLimited", "message": "Please wait a few seconds before sending another message.",
		})
	case errors.Is(err, ErrCardSendTooLong):
		ctx.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
			"code": "invalidMessage", "message": "Enter a message between 1 and 2000 characters.",
		})
	case errors.Is(err, ErrCardSendUnavailable):
		dataFail(ctx, http.StatusServiceUnavailable, dataCodeUnavailable)
	case errors.Is(err, ErrDraftNotFound):
		dataFail(ctx, http.StatusNotFound, "notFound")
	case errors.Is(err, ErrDraftValidation):
		dataFail(ctx, http.StatusBadRequest, "invalidRequest")
	case errors.Is(err, ErrAuthoringDenied):
		dataFail(ctx, http.StatusForbidden, dataCodeDenied)
	default:
		dataFail(ctx, http.StatusServiceUnavailable, dataCodeUnavailable)
	}
}

func cardReply(ctx *gin.Context, value any, err error) {
	if err != nil {
		cardFail(ctx, err)
		return
	}
	dataValue(ctx, value)
}

func cardBytes(ctx *gin.Context, module []byte, err error) {
	if err != nil {
		cardFail(ctx, err)
		return
	}
	ctx.Data(http.StatusOK, "text/javascript", module)
}

func (c *Controller) cardState(ctx *gin.Context) {
	viewer, _, ok := c.cardViewer(ctx, ctx.Query("workspace_id"))
	if !ok {
		return
	}
	if timezone := ctx.Query("timezone"); timezone != "" {
		if err := c.svc.cards.SetDefaultTimezone(viewer, timezone); err != nil {
			c.log.Warn("save chat card viewer timezone failed", zap.Error(err))
		}
	}
	state, err := c.svc.cards.State(viewer)
	cardReply(ctx, state, err)
}

func (c *Controller) cardModule(ctx *gin.Context) {
	viewer, _, ok := c.cardViewer(ctx, ctx.Query("workspace_id"))
	if !ok {
		return
	}
	module, err := c.svc.cards.Module(viewer, ctx.Param("digest"))
	cardBytes(ctx, module, err)
}

func (c *Controller) cardAllow(ctx *gin.Context) {
	request, viewer, _, ok := c.cardMutation(ctx)
	if !ok {
		return
	}
	state, err := c.svc.cards.Allow(ctx.Request.Context(), viewer, request.Operation)
	cardReply(ctx, state, err)
}

func (c *Controller) cardDecline(ctx *gin.Context) {
	request, viewer, _, ok := c.cardMutation(ctx)
	if !ok {
		return
	}
	state, err := c.svc.cards.Decline(viewer, request.Operation)
	cardReply(ctx, state, err)
}

func (c *Controller) cardClaim(ctx *gin.Context) {
	request, viewer, session, ok := c.cardMutation(ctx)
	if !ok {
		return
	}
	claim, err := c.svc.cards.Claim(ctx.Request.Context(), viewer, session, request.Operation)
	cardReply(ctx, claim, err)
}

func (c *Controller) cardEntry(ctx *gin.Context) {
	request, viewer, session, ok := c.cardMutation(ctx)
	if !ok {
		return
	}
	module, err := c.svc.cards.Entry(viewer, session, request.Operation, request.Handle)
	cardBytes(ctx, module, err)
}

func (c *Controller) cardConfirm(ctx *gin.Context) {
	request, viewer, session, ok := c.cardMutation(ctx)
	if !ok {
		return
	}
	state, err := c.svc.cards.Confirm(ctx.Request.Context(), viewer, session, request.Operation, request.Handle)
	cardReply(ctx, state, err)
}

func (c *Controller) cardFail(ctx *gin.Context) {
	request, viewer, session, ok := c.cardMutation(ctx)
	if !ok {
		return
	}
	state, err := c.svc.cards.Fail(viewer, session, request.Operation, request.Handle, request.Reason)
	cardReply(ctx, state, err)
}

func (c *Controller) cardUndo(ctx *gin.Context) {
	request, viewer, _, ok := c.cardMutation(ctx)
	if !ok {
		return
	}
	state, err := c.svc.cards.Rollback(viewer, CardRollbackRequest{
		RequestID: request.RequestID, ID: request.ID, BaseSelection: request.Revision,
		RemoveFirst: true,
	})
	cardReply(ctx, state, err)
}

func (c *Controller) cardRemove(ctx *gin.Context) {
	request, viewer, _, ok := c.cardMutation(ctx)
	if !ok {
		return
	}
	state, err := c.svc.cards.Remove(viewer, CardRemoveRequest{
		RequestID: request.RequestID, ID: request.ID, BaseSelection: request.Revision,
	})
	cardReply(ctx, state, err)
}

func (c *Controller) cardPage(ctx *gin.Context) {
	request, viewer, _, ok := c.cardMutation(ctx)
	if !ok {
		return
	}
	if request.Page == nil {
		ctx.AbortWithStatus(http.StatusBadRequest)
		return
	}
	state, err := c.svc.cards.Page(viewer, CardPageRequest{
		RequestID: request.RequestID, ID: request.ID, BaseSelection: request.Revision, Page: *request.Page,
	})
	cardReply(ctx, state, err)
}

func (c *Controller) cardReorder(ctx *gin.Context) {
	request, viewer, _, ok := c.cardMutation(ctx)
	if !ok {
		return
	}
	state, err := c.svc.cards.Reorder(viewer, CardReorderRequest{
		RequestID: request.RequestID, ID: request.ID, Direction: request.Direction,
	})
	cardReply(ctx, state, err)
}

func (c *Controller) cardHomeHidden(ctx *gin.Context) {
	request, viewer, _, ok := c.cardMutation(ctx)
	if !ok {
		return
	}
	if request.HomeHidden == nil {
		ctx.AbortWithStatus(http.StatusBadRequest)
		return
	}
	state, err := c.svc.cards.SetHomeHidden(viewer, CardHomeHiddenRequest{
		RequestID: request.RequestID, ID: request.ID, BaseSelection: request.Revision, HomeHidden: *request.HomeHidden,
	})
	cardReply(ctx, state, err)
}

func (c *Controller) cardData(ctx *gin.Context) {
	var request cardSavedRequest
	if ctx.ContentType() != uiJSONContentType {
		ctx.AbortWithStatus(http.StatusUnsupportedMediaType)
		return
	}
	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, cardSavedDataBodyLimit)
	if ctx.ShouldBindJSON(&request) != nil {
		ctx.AbortWithStatus(http.StatusBadRequest)
		return
	}
	viewer, _, ok := c.cardMutationViewer(ctx, request.WorkspaceID)
	if !ok {
		return
	}
	if request.BaseRevision == nil || request.Selection == nil || request.Changed == nil || request.Digest == "" || request.RequestID == "" {
		ctx.AbortWithStatus(http.StatusBadRequest)
		return
	}
	state, err := c.svc.cards.SaveData(viewer, CardDataRequest{
		ID: request.ID, Key: request.Key, Value: request.Value,
		BaseRevision: *request.BaseRevision, Selection: *request.Selection, Changed: *request.Changed,
		Digest: request.Digest, RequestID: request.RequestID,
	})
	if err != nil {
		cardFail(ctx, err)
		return
	}
	var view CardView
	found := false
	for _, entry := range state.Cards {
		if entry.ID == request.ID {
			view, found = entry, true
			break
		}
	}
	if !found {
		dataFail(ctx, http.StatusNotFound, "notFound")
		return
	}
	value := view.Saved[request.Key]
	if len(value) == 0 {
		value = json.RawMessage("null")
	}
	dataValue(ctx, gin.H{
		"value": value, "revision": view.SavedRevisions[request.Key],
		"selection": view.Revision, "changed": view.Changed, "digest": cardVersionDigest(view.Card),
	})
}

func (c *Controller) cardRefresh(ctx *gin.Context) {
	request, viewer, _, ok := c.cardMutation(ctx)
	if !ok {
		return
	}
	state, err := c.svc.cards.ControlRefresh(viewer, request.ID, request.Action)
	cardReply(ctx, state, err)
}

func (c *Controller) cardSend(ctx *gin.Context) {
	var request cardSendHTTPRequest
	if ctx.ContentType() != uiJSONContentType {
		ctx.AbortWithStatus(http.StatusUnsupportedMediaType)
		return
	}
	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, cardSendBodyLimit)
	if ctx.ShouldBindJSON(&request) != nil {
		ctx.AbortWithStatus(http.StatusBadRequest)
		return
	}
	viewer, _, ok := c.cardMutationViewer(ctx, request.WorkspaceID)
	if !ok {
		return
	}
	result, err := c.svc.cards.SendToChat(ctx.Request.Context(), viewer, CardSendRequest{
		ID: request.ID, Digest: request.Digest, Text: request.Text,
	})
	cardReply(ctx, result, err)
}

func (c *Controller) cardRuntimeError(ctx *gin.Context) {
	var request cardRuntimeErrorHTTPRequest
	if ctx.ContentType() != uiJSONContentType {
		ctx.AbortWithStatus(http.StatusUnsupportedMediaType)
		return
	}
	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, cardRuntimeErrorBodyLimit)
	if ctx.ShouldBindJSON(&request) != nil {
		ctx.AbortWithStatus(http.StatusBadRequest)
		return
	}
	viewer, _, ok := c.cardMutationViewer(ctx, request.WorkspaceID)
	if !ok {
		return
	}
	recorded, err := c.svc.cards.RecordRuntimeError(viewer, request.ID, request.Digest, request.Name, request.Message)
	cardReply(ctx, gin.H{"recorded": recorded}, err)
}

func cardVersionDigest(version *CardVersion) string {
	if version == nil {
		return ""
	}
	return version.Digest
}
