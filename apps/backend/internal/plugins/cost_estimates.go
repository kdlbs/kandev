package plugins

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/plugins/manifest"
	"github.com/kandev/kandev/internal/plugins/state"
)

var estimateLabel = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.:/-]{0,127}$`)

func (c *Controller) costEstimates(ctx *gin.Context) {
	who, ok := authn.FromGin(ctx)
	if !ok || who.UserID == "" {
		ctx.Status(http.StatusUnauthorized)
		return
	}
	rec, ok := c.activeRecord(ctx)
	if !ok {
		return
	}
	rec, release, err := c.svc.beginPluginDispatchContext(ctx.Request.Context(), rec.ID, dispatchGeneration(rec))
	if err != nil {
		ctx.Status(http.StatusServiceUnavailable)
		return
	}
	defer release()
	st := c.svc.UserState()
	if st == nil {
		ctx.Status(http.StatusServiceUnavailable)
		return
	}
	user := who.UserID
	producer := rec.ID
	if ctx.Request.Method == http.MethodGet && ctx.Query("scope") == "session" {
		if !rec.CanRead(resourceSessionUsage) || ctx.Query("taskId") == "" || ctx.Query("sessionId") == "" {
			ctx.Status(http.StatusForbidden)
			return
		}
		producer = ""
	} else if !rec.Capabilities.UserState {
		ctx.Status(http.StatusForbidden)
		return
	}
	switch ctx.Request.Method {
	case http.MethodGet:
		c.readEstimates(ctx, st, producer, user)
	case http.MethodDelete:
		finishEstimate(ctx, st.ClearEstimates(ctx.Request.Context(), producer, user))
	case http.MethodPost:
		c.writeEstimate(ctx, st, producer, user)
	}
}

func finishEstimate(ctx *gin.Context, err error) {
	switch {
	case errors.Is(err, state.ErrEstimateMissing):
		ctx.Status(http.StatusNotFound)
		return
	case errors.Is(err, state.ErrConflict):
		ctx.Status(http.StatusConflict)
		return
	case err != nil:
		ctx.Status(http.StatusInternalServerError)
		return
	}
	ctx.Status(http.StatusNoContent)
}

func (c *Controller) checkEstimateTask(ctx *gin.Context, task, session string) bool {
	if task == "" && session == "" {
		return true
	}
	_, ok := c.verifyActionContext(ctx, manifest.ActionScopeTask, actionHTTPEnvelope{TaskID: task, SessionID: session})
	return ok
}

func (c *Controller) readEstimates(ctx *gin.Context, st *state.UserStore, producer, user string) {
	task, session, since := ctx.Query("taskId"), ctx.Query("sessionId"), ctx.Query("since")
	if since != "" {
		if _, err := time.Parse(time.DateOnly, since); err != nil {
			ctx.Status(http.StatusBadRequest)
			return
		}
	}
	if !c.checkEstimateTask(ctx, task, session) {
		return
	}
	totals, err := st.EstimateTotals(ctx.Request.Context(), user, producer, task, session, since)
	if err != nil {
		ctx.Status(http.StatusInternalServerError)
		return
	}
	ctx.JSON(http.StatusOK, totals)
}

type costInput struct {
	state.Estimate
	Attach bool `json:"attach"`
}

func (in costInput) valid() bool {
	if !estimateLabel.MatchString(in.ID) {
		return false
	}
	if in.Attach {
		return in.Task != "" && in.Session == "" && in.Model == "" && in.Duration == 0 && in.NanoUSD == nil
	}
	if !estimateLabel.MatchString(in.Model) || in.Duration < 0 || in.Duration > 86400000 {
		return false
	}
	return in.NanoUSD == nil || (*in.NanoUSD >= 0 && *in.NanoUSD <= 1000000000000)
}

func (c *Controller) writeEstimate(ctx *gin.Context, st *state.UserStore, producer, user string) {
	var input costInput
	dec := json.NewDecoder(http.MaxBytesReader(ctx.Writer, ctx.Request.Body, 2048))
	dec.DisallowUnknownFields()
	if dec.Decode(&input) != nil || dec.Decode(new(any)) != io.EOF || !input.valid() {
		ctx.Status(http.StatusBadRequest)
		return
	}
	if !c.checkEstimateTask(ctx, input.Task, input.Session) {
		return
	}
	if input.Attach {
		finishEstimate(ctx, st.AttachEstimate(ctx.Request.Context(), producer, user, input.ID, input.Task))
		return
	}
	finishEstimate(ctx, st.RecordEstimate(ctx.Request.Context(), producer, user, input.Estimate))
}
