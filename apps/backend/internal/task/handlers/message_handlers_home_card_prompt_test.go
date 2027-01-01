package handlers

import (
	"context"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/service"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type homeCardPromptOrchestrator struct {
	savedPromptDeliveryOrchestrator
	homeCardResult canvasGuidanceResult
	homeCardCalls  int
}

func (o *homeCardPromptOrchestrator) TaskSessionHomeCardGuidanceEnabled(
	context.Context, string, string,
) (bool, error) {
	o.homeCardCalls++
	return o.homeCardResult.enabled, o.homeCardResult.err
}

func TestWSAddMessage_HomeCardGuidanceResolverControlsSavedPrompt(t *testing.T) {
	for _, tt := range []struct {
		name     string
		result   canvasGuidanceResult
		wantCard bool
	}{
		{name: "offered", result: canvasGuidanceResult{enabled: true}, wantCard: true},
		{name: "not offered", result: canvasGuidanceResult{}, wantCard: false},
		{name: "lookup failure omits guidance", result: canvasGuidanceResult{err: assert.AnError}, wantCard: false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				now := time.Now().UTC()
				repo := &messageAddSwitchRepo{
					tasks: map[string]*models.Task{"task-quick": {
						ID: "task-quick", WorkspaceID: "workspace-1", State: v1.TaskStateInProgress,
						IsEphemeral: true, UpdatedAt: now,
					}},
					sessions: map[string]*models.TaskSession{"session-1": {
						ID: "session-1", TaskID: "task-quick", State: models.TaskSessionStateCreated,
						AgentProfileID: "profile-1", UpdatedAt: now,
					}},
					primaryID: "session-1",
				}
				log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json"})
				require.NoError(t, err)
				svc := service.NewService(service.Repos{
					Workspaces: repo, Tasks: repo, TaskRepos: repo,
					Workflows: repo, Messages: repo, Turns: repo,
					Sessions: repo, GitSnapshots: repo, RepoEntities: repo,
					Executors: repo, Environments: repo, TaskEnvironments: repo,
					Reviews: repo,
				}, nil, log, service.RepositoryDiscoveryConfig{})
				orch := &homeCardPromptOrchestrator{
					savedPromptDeliveryOrchestrator: savedPromptDeliveryOrchestrator{
						started:               make(chan savedPromptStarted, 1),
						skipPromptPreparation: true,
					},
					homeCardResult: tt.result,
				}
				h := NewMessageHandlers(svc, orch, log)

				req, err := ws.NewRequest("home-card-"+tt.name, ws.ActionMessageAdd, map[string]interface{}{
					"task_id": "task-quick", "session_id": "session-1",
					"content": "Make a small card on my Home that shows whether my agent is running.",
				})
				require.NoError(t, err)
				resp, err := h.wsAddMessage(context.Background(), req)
				require.NoError(t, err)
				require.Equal(t, ws.MessageTypeResponse, resp.Type)
				require.Len(t, repo.messages, 1)

				synctest.Wait()
				started := <-orch.started
				stored := repo.messages[0].Content
				assert.Equal(t, stored, started.prompt)
				assert.Equal(t, tt.wantCard, strings.Contains(stored, "list_home_cards_kandev"))
				if tt.wantCard {
					assert.Contains(t, stored, "Make a Home card with one create_home_card_kandev call")
					assert.Contains(t, stored, "read_home_card_data_kandev")
					assert.Contains(t, stored, "Use workspace_id workspace-1 ")
				}
				assert.NotContains(t, stored, "create_canvas_kandev")
				assert.Equal(t, 1, orch.homeCardCalls)
			})
		})
	}
}
