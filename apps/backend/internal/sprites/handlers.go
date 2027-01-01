package sprites

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	sprites "github.com/superfly/sprites-go"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/secrets"
	ws "github.com/kandev/kandev/pkg/websocket"
)

const (
	spritesPrefix      = "kandev-"
	requestTimeout     = 30 * time.Second
	testStepTimeout    = 60 * time.Second
	destroyParallelism = 4
	// destroyRequestLimit holds tens of thousands of names.
	destroyRequestLimit = 1 << 20
)

var errInvalidSpriteName = errors.New("invalid sprite name: expected a kandev- name with lowercase letters, digits and hyphens")
var errNoSpriteNames = errors.New("at least one sprite name is required")

// Handler provides HTTP and WebSocket handlers for Sprites management.
type Handler struct {
	secretStore     secrets.SecretStore
	useReader       SpriteUseReader
	launchUseReader SpriteLaunchUseReader
	tokenProbe      SpriteTokenProbe
	logger          *logger.Logger
	clientFactory   func(string) *sprites.Client
}

// SpriteUseReader returns which of the requested sandbox names are in use.
type SpriteUseReader interface {
	SpriteNamesInUse(context.Context, []string) (map[string]bool, error)
}

// SpriteLaunchUseReader reports names held by Sprites launches in this process.
type SpriteLaunchUseReader interface {
	SpriteNamesInUse([]string) (map[string]bool, error)
}

// SpriteTokenProbe runs the provider-specific command probe for a token.
type SpriteTokenProbe interface {
	ProbeSpritesToken(context.Context, string, func(id, state, reason string)) (string, error)
}

// NewHandler creates a new sprites handler.
func NewHandler(secretStore secrets.SecretStore, log *logger.Logger) *Handler {
	return NewHandlerWithDependencies(secretStore, nil, nil, nil, log)
}

// NewHandlerWithDependencies creates a Sprites handler with usage and token-probe access.
func NewHandlerWithDependencies(secretStore secrets.SecretStore, useReader SpriteUseReader, launchUseReader SpriteLaunchUseReader, tokenProbe SpriteTokenProbe, log *logger.Logger) *Handler {
	return &Handler{
		secretStore:     secretStore,
		useReader:       useReader,
		launchUseReader: launchUseReader,
		tokenProbe:      tokenProbe,
		logger:          log.WithFields(zap.String("component", "sprites-handler")),
	}
}

// RegisterRoutes registers both HTTP and WS handlers.
func RegisterRoutes(router *gin.Engine, dispatcher *ws.Dispatcher, secretStore secrets.SecretStore, useReader SpriteUseReader, launchUseReader SpriteLaunchUseReader, tokenProbe SpriteTokenProbe, log *logger.Logger) {
	h := NewHandlerWithDependencies(secretStore, useReader, launchUseReader, tokenProbe, log)
	h.registerHTTP(router)
	h.registerWS(dispatcher)
}

func (h *Handler) registerHTTP(router *gin.Engine) {
	api := router.Group("/api/v1/sprites")
	api.GET("/status", h.httpStatus)
	api.GET("/instances", h.httpListInstances)
	api.DELETE("/instances/:name", h.httpDestroyInstance)
	api.POST("/instances/destroy", h.httpDestroyInstances)
	api.POST("/test", h.httpTest)
	api.GET("/network-policies", h.httpGetNetworkPolicy)
	api.PUT("/network-policies", h.httpUpdateNetworkPolicy)
}

func (h *Handler) registerWS(dispatcher *ws.Dispatcher) {
	dispatcher.RegisterFunc(ws.ActionSpritesStatus, h.wsStatus)
	dispatcher.RegisterFunc(ws.ActionSpritesInstancesList, h.wsListInstances)
	dispatcher.RegisterFunc(ws.ActionSpritesInstancesDestroy, h.wsDestroyInstance)
	dispatcher.RegisterFunc(ws.ActionSpritesTest, h.wsTest)
	dispatcher.RegisterFunc(ws.ActionSpritesNetworkPolicyGet, h.wsGetNetworkPolicy)
	dispatcher.RegisterFunc(ws.ActionSpritesNetworkPolicyUpdate, h.wsUpdateNetworkPolicy)
}

// --- Response types ---

// SpritesStatus is the status response.
type SpritesStatus struct {
	Connected       bool   `json:"connected"`
	TokenConfigured bool   `json:"token_configured"`
	InstanceCount   int    `json:"instance_count"`
	Error           string `json:"error,omitempty"`
}

// SpritesInstance represents a running sprite.
type SpritesInstance struct {
	Name          string `json:"name"`
	HealthStatus  string `json:"health_status"`
	CreatedAt     string `json:"created_at"`
	UptimeSeconds int64  `json:"uptime_seconds"`
	InUse         bool   `json:"in_use"`
}

// SpritesTestResult is the test connection result.
type SpritesTestResult struct {
	Success         bool              `json:"success"`
	Steps           []SpritesTestStep `json:"steps"`
	TotalDurationMs int64             `json:"total_duration_ms"`
	SpriteName      string            `json:"sprite_name"`
	Error           string            `json:"error,omitempty"`
}

// SpritesTestStep is a single step in the test.
type SpritesTestStep struct {
	ID         string `json:"id"`
	State      string `json:"state"`
	Name       string `json:"name"`
	DurationMs int64  `json:"duration_ms"`
	Success    bool   `json:"success"`
	Error      string `json:"error,omitempty"`
}

// --- HTTP handlers ---

func (h *Handler) httpStatus(c *gin.Context) {
	secretID := c.Query("secret_id")
	status := h.getStatus(c.Request.Context(), secretID)
	c.JSON(http.StatusOK, status)
}

func (h *Handler) httpListInstances(c *gin.Context) {
	secretID := c.Query("secret_id")
	instances, err := h.listInstances(c.Request.Context(), secretID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, instances)
}

func (h *Handler) httpDestroyInstance(c *gin.Context) {
	secretID := c.Query("secret_id")
	name := c.Param("name")
	if err := h.destroyInstance(c.Request.Context(), secretID, name); err != nil {
		if errors.Is(err, errInvalidSpriteName) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": destroyResult(name, err).Reason})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

func (h *Handler) httpDestroyInstances(c *gin.Context) {
	var payload struct {
		SecretID string   `json:"secret_id"`
		Names    []string `json:"names"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, destroyRequestLimit)
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	results, err := h.destroyInstances(c.Request.Context(), payload.SecretID, payload.Names)
	if err != nil {
		if errors.Is(err, errInvalidSpriteName) || errors.Is(err, errNoSpriteNames) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, SpriteDestroyResponse{Results: results})
}

func (h *Handler) httpTest(c *gin.Context) {
	secretID := c.Query("secret_id")
	result := h.testConnection(c.Request.Context(), secretID)
	c.JSON(http.StatusOK, result)
}

func (h *Handler) httpGetNetworkPolicy(c *gin.Context) {
	secretID := c.Query("secret_id")
	spriteName := c.Query("sprite_name")
	if spriteName == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "sprite_name is required"})
		return
	}
	policy, err := h.getNetworkPolicy(c.Request.Context(), secretID, spriteName)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, policy)
}

func (h *Handler) httpUpdateNetworkPolicy(c *gin.Context) {
	secretID := c.Query("secret_id")
	spriteName := c.Query("sprite_name")
	if spriteName == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "sprite_name is required"})
		return
	}

	var policy sprites.NetworkPolicy
	if err := c.ShouldBindJSON(&policy); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body: " + err.Error()})
		return
	}

	if err := h.updateNetworkPolicy(c.Request.Context(), secretID, spriteName, &policy); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

// --- WS handlers ---

func (h *Handler) wsStatus(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	var payload struct {
		SecretID string `json:"secret_id"`
	}
	if err := msg.ParsePayload(&payload); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "invalid payload", nil)
	}
	return ws.NewResponse(msg.ID, msg.Action, h.getStatus(ctx, payload.SecretID))
}

func (h *Handler) wsListInstances(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	var payload struct {
		SecretID string `json:"secret_id"`
	}
	if err := msg.ParsePayload(&payload); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "invalid payload", nil)
	}
	instances, err := h.listInstances(ctx, payload.SecretID)
	if err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, err.Error(), nil)
	}
	return ws.NewResponse(msg.ID, msg.Action, instances)
}

func (h *Handler) wsDestroyInstance(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	var payload struct {
		SecretID string `json:"secret_id"`
		Name     string `json:"name"`
	}
	if err := msg.ParsePayload(&payload); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "invalid payload", nil)
	}
	if err := h.destroyInstance(ctx, payload.SecretID, payload.Name); err != nil {
		if errors.Is(err, errInvalidSpriteName) {
			return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, err.Error(), nil)
		}
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, destroyResult(payload.Name, err).Reason, nil)
	}
	return ws.NewResponse(msg.ID, msg.Action, map[string]bool{"success": true})
}

func (h *Handler) wsTest(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	var payload struct {
		SecretID string `json:"secret_id"`
	}
	if err := msg.ParsePayload(&payload); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "invalid payload", nil)
	}
	return ws.NewResponse(msg.ID, msg.Action, h.testConnection(ctx, payload.SecretID))
}

func (h *Handler) wsGetNetworkPolicy(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	var payload struct {
		SecretID   string `json:"secret_id"`
		SpriteName string `json:"sprite_name"`
	}
	if err := msg.ParsePayload(&payload); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "invalid payload", nil)
	}
	if payload.SpriteName == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "sprite_name is required", nil)
	}
	policy, err := h.getNetworkPolicy(ctx, payload.SecretID, payload.SpriteName)
	if err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, err.Error(), nil)
	}
	return ws.NewResponse(msg.ID, msg.Action, policy)
}

func (h *Handler) wsUpdateNetworkPolicy(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	var payload struct {
		SecretID   string                `json:"secret_id"`
		SpriteName string                `json:"sprite_name"`
		Policy     sprites.NetworkPolicy `json:"policy"`
	}
	if err := msg.ParsePayload(&payload); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "invalid payload", nil)
	}
	if payload.SpriteName == "" {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "sprite_name is required", nil)
	}
	if err := h.updateNetworkPolicy(ctx, payload.SecretID, payload.SpriteName, &payload.Policy); err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, err.Error(), nil)
	}
	return ws.NewResponse(msg.ID, msg.Action, map[string]bool{"success": true})
}

// --- Business logic ---

func (h *Handler) getToken(ctx context.Context, secretID string) (string, error) {
	if h.secretStore == nil {
		return "", fmt.Errorf("secret store not available")
	}
	if secretID == "" {
		return "", fmt.Errorf("secret_id is required")
	}
	return h.secretStore.Reveal(ctx, secretID)
}

func (h *Handler) getStatus(ctx context.Context, secretID string) *SpritesStatus {
	token, err := h.getToken(ctx, secretID)
	if err != nil {
		return &SpritesStatus{TokenConfigured: false}
	}
	if token == "" {
		return &SpritesStatus{TokenConfigured: false}
	}

	instances, err := h.listInstances(ctx, secretID)
	if err != nil {
		return &SpritesStatus{
			TokenConfigured: true,
			Connected:       false,
			Error:           err.Error(),
		}
	}

	return &SpritesStatus{
		TokenConfigured: true,
		Connected:       true,
		InstanceCount:   len(instances),
	}
}

func (h *Handler) listInstances(ctx context.Context, secretID string) ([]*SpritesInstance, error) {
	token, err := h.getToken(ctx, secretID)
	if err != nil {
		return nil, fmt.Errorf("API token not configured: %w", err)
	}
	return h.listInstancesWithToken(ctx, token)
}

func (h *Handler) listInstancesWithToken(ctx context.Context, token string) ([]*SpritesInstance, error) {
	client := h.newClient(token)
	defer func() { _ = client.Close() }()

	reqCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	list, err := client.ListAllSprites(reqCtx, spritesPrefix)
	if err != nil {
		return nil, fmt.Errorf("failed to list sprites: %w", err)
	}

	result := make([]*SpritesInstance, 0, len(list))
	names := make([]string, 0, len(list))
	for _, s := range list {
		names = append(names, s.Name())
	}
	if h.launchUseReader == nil {
		return nil, fmt.Errorf("sprites executor usage unavailable")
	}
	launchInUse, err := h.launchUseReader.SpriteNamesInUse(names)
	if err != nil {
		return nil, fmt.Errorf("failed to check active sprite launches")
	}
	if h.useReader == nil {
		return nil, fmt.Errorf("sprites usage repository not available")
	}
	inUse, err := h.useReader.SpriteNamesInUse(reqCtx, names)
	if err != nil {
		return nil, fmt.Errorf("failed to check sprite usage")
	}
	for _, s := range list {
		name := s.Name()
		createdAt := s.CreatedAt.Format(time.RFC3339)
		result = append(result, &SpritesInstance{
			Name:          name,
			HealthStatus:  NormalizeSpriteStatus(s.Status),
			CreatedAt:     createdAt,
			UptimeSeconds: computeUptime(createdAt),
			InUse:         inUse[name] || launchInUse[name],
		})
	}
	return result, nil
}

func (h *Handler) destroyInstance(ctx context.Context, secretID, name string) error {
	if err := validateSpriteName(name); err != nil {
		return err
	}
	client, err := h.createClient(ctx, secretID)
	if err != nil {
		return err
	}
	defer func() { _ = client.Close() }()
	if err := destroySprite(ctx, client, name); err != nil {
		return fmt.Errorf("failed to destroy sprite %q: %w", name, err)
	}
	h.logger.Info("destroyed sprite", zap.String("name", name))
	return nil
}

func validateSpriteName(name string) error {
	if !strings.HasPrefix(name, spritesPrefix) || len(name) == len(spritesPrefix) {
		return errInvalidSpriteName
	}
	for _, char := range name[len(spritesPrefix):] {
		if (char < 'a' || char > 'z') && (char < '0' || char > '9') && char != '-' {
			return errInvalidSpriteName
		}
	}
	return nil
}

// SpriteDestroyResult reports the outcome for one confirmed Sprite name.
type SpriteDestroyResult struct {
	Name      string `json:"name"`
	Destroyed bool   `json:"destroyed"`
	Reason    string `json:"reason,omitempty"`
}

// SpriteDestroyResponse contains one result for every submitted name.
type SpriteDestroyResponse struct {
	Results []SpriteDestroyResult `json:"results"`
}

func (h *Handler) destroyInstances(ctx context.Context, secretID string, names []string) ([]SpriteDestroyResult, error) {
	if err := validateSpriteNames(names); err != nil {
		return nil, err
	}
	client, err := h.createClient(ctx, secretID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = client.Close() }()

	results := make([]SpriteDestroyResult, len(names))
	semaphore := make(chan struct{}, destroyParallelism)
	var workers sync.WaitGroup
	for index, name := range names {
		semaphore <- struct{}{}
		workers.Add(1)
		go func(index int, name string) {
			defer workers.Done()
			defer func() { <-semaphore }()
			// Each name gets its own budget, which starts when a worker is free.
			reqCtx, cancel := context.WithTimeout(ctx, requestTimeout)
			defer cancel()
			results[index] = destroyResult(name, client.DestroySprite(reqCtx, name))
		}(index, name)
	}
	workers.Wait()
	return results, nil
}

func validateSpriteNames(names []string) error {
	if len(names) == 0 {
		return errNoSpriteNames
	}
	for _, name := range names {
		if err := validateSpriteName(name); err != nil {
			return err
		}
	}
	return nil
}

func destroySprite(ctx context.Context, client *sprites.Client, name string) error {
	if err := client.DestroySprite(ctx, name); err != nil && !spriteWasAlreadyDestroyed(err) {
		return err
	}
	return nil
}

func destroyResult(name string, err error) SpriteDestroyResult {
	result := SpriteDestroyResult{Name: name, Destroyed: err == nil || spriteWasAlreadyDestroyed(err)}
	if result.Destroyed {
		return result
	}
	var apiErr *sprites.APIError
	switch {
	case errors.As(err, &apiErr) && apiErr.StatusCode != 0:
		result.Reason = fmt.Sprintf("provider returned HTTP %d", apiErr.StatusCode)
	case errors.Is(err, context.Canceled):
		result.Reason = "request canceled"
	case errors.Is(err, context.DeadlineExceeded):
		result.Reason = "request timed out"
	default:
		result.Reason = "provider request failed"
	}
	return result
}

func spriteWasAlreadyDestroyed(err error) bool {
	var apiErr *sprites.APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound
}

func (h *Handler) testConnection(ctx context.Context, secretID string) *SpritesTestResult {
	start := time.Now()
	result := &SpritesTestResult{Steps: []SpritesTestStep{
		{ID: "token", Name: "Get API token", State: "skipped"},
		{ID: "list", Name: "List sandboxes", State: "skipped"},
		{ID: "create", Name: "Create a temporary sandbox", State: "skipped"},
		{ID: "command", Name: "Run a command", State: "skipped"},
		{ID: "delete", Name: "Delete the temporary sandbox", State: "skipped"},
	}}
	steps := make(map[string]*SpritesTestStep, len(result.Steps))
	for index := range result.Steps {
		steps[result.Steps[index].ID] = &result.Steps[index]
	}
	set := func(id, state, reason string, duration time.Duration) {
		step := steps[id]
		step.State = state
		step.Success = state == "success"
		step.DurationMs = duration.Milliseconds()
		step.Error = reason
	}

	tokenStepStart := time.Now()
	set("token", "running", "", 0)
	token, err := h.getToken(ctx, secretID)
	if err != nil {
		reason := "API token is unavailable"
		set("token", "failure", reason, time.Since(tokenStepStart))
		result.Error = reason
		result.TotalDurationMs = time.Since(start).Milliseconds()
		return result
	}
	set("token", "success", "", time.Since(tokenStepStart))

	listStepStart := time.Now()
	set("list", "running", "", 0)
	_, err = h.listInstancesWithToken(ctx, token)
	if err != nil {
		reason := safeSpritesHandlerReason(err)
		set("list", "failure", reason, time.Since(listStepStart))
		result.Error = reason
		result.TotalDurationMs = time.Since(start).Milliseconds()
		return result
	}
	set("list", "success", "", time.Since(listStepStart))

	if h.tokenProbe == nil {
		set("create", "failure", "Sprites runtime is unavailable", 0)
		result.Error = "Sprites runtime is unavailable"
		result.TotalDurationMs = time.Since(start).Milliseconds()
		return result
	}
	stepStarts := make(map[string]time.Time, 3)
	remainingName, probeErr := h.tokenProbe.ProbeSpritesToken(ctx, token, func(id, state, reason string) {
		if state == "running" {
			stepStarts[id] = time.Now()
			set(id, state, "", 0)
			return
		}
		stepDuration := time.Duration(0)
		if stepStart, ok := stepStarts[id]; ok {
			stepDuration = time.Since(stepStart)
		}
		set(id, state, reason, stepDuration)
	})
	result.SpriteName = remainingName
	result.Success = probeErr == nil
	if probeErr != nil {
		result.Error = safeSpritesHandlerReason(probeErr)
	}
	for _, step := range result.Steps {
		if step.State == "failure" && step.Error != "" {
			result.Error = step.Error
			break
		}
	}
	result.TotalDurationMs = time.Since(start).Milliseconds()
	return result
}

func safeSpritesHandlerReason(err error) string {
	var apiErr *sprites.APIError
	if errors.As(err, &apiErr) && apiErr.StatusCode > 0 {
		return fmt.Sprintf("provider returned HTTP %d", apiErr.StatusCode)
	}
	if errors.Is(err, context.Canceled) {
		return "request canceled"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "request timed out"
	}
	return "provider request failed"
}

func (h *Handler) createClient(ctx context.Context, secretID string) (*sprites.Client, error) {
	token, err := h.getToken(ctx, secretID)
	if err != nil {
		return nil, fmt.Errorf("API token not configured: %w", err)
	}
	return h.newClient(token), nil
}

func (h *Handler) newClient(token string) *sprites.Client {
	if h.clientFactory != nil {
		return h.clientFactory(token)
	}
	return sprites.New(token, sprites.WithDisableControl())
}

func (h *Handler) getNetworkPolicy(ctx context.Context, secretID, spriteName string) (*sprites.NetworkPolicy, error) {
	client, err := h.createClient(ctx, secretID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = client.Close() }()

	reqCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	policy, err := client.GetNetworkPolicy(reqCtx, spriteName)
	if err != nil {
		return nil, fmt.Errorf("failed to get network policy for %q: %w", spriteName, err)
	}
	return policy, nil
}

func (h *Handler) updateNetworkPolicy(ctx context.Context, secretID, spriteName string, policy *sprites.NetworkPolicy) error {
	client, err := h.createClient(ctx, secretID)
	if err != nil {
		return err
	}
	defer func() { _ = client.Close() }()

	reqCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	if err := client.UpdateNetworkPolicy(reqCtx, spriteName, policy); err != nil {
		return fmt.Errorf("failed to update network policy for %q: %w", spriteName, err)
	}
	h.logger.Info("updated network policy",
		zap.String("sprite_name", spriteName),
		zap.Int("rule_count", len(policy.Rules)))
	return nil
}

func computeUptime(createdAt string) int64 {
	t, err := time.Parse(time.RFC3339, createdAt)
	if err != nil {
		return 0
	}
	return int64(time.Since(t).Seconds())
}

// NormalizeSpriteStatus lowercases and trims the raw Sprites API status.
// The frontend handles display mapping for each state (running, cold, stopped, etc.).
func NormalizeSpriteStatus(status string) string {
	s := strings.ToLower(strings.TrimSpace(status))
	if s == "" {
		return "unknown"
	}
	return s
}
