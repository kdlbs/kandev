package executor

import (
	"context"
	"reflect"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

type interruptedGenerationRepository struct {
	*mockRepository
	generation *models.HarnessSessionGeneration
}

func (r *interruptedGenerationRepository) GetCurrentHarnessSessionGeneration(context.Context, string, string) (*models.HarnessSessionGeneration, error) {
	return r.generation, nil
}

func TestRestartSynthesizedNativeResumeAdvancesGenerationWithoutIdentity(t *testing.T) {
	options := ResumeOptions{
		RequiredNativeConversationID: "native", NoInitialPrompt: true,
		RestartSynthesizedRestore: true, InterruptedHarnessGeneration: 3,
	}
	req, _ := newResumeLaunchRequest(&v1.Task{ID: "task", Description: "must not resend"},
		&models.TaskSession{ID: "session", QueueIncarnationID: "incarnation"}, true, options)
	require.Empty(t, req.InterruptedSubmissionID)
	require.Empty(t, req.InterruptedStreamID)
	require.True(t, req.RestartSynthesizedRestore)
	repo := &interruptedGenerationRepository{
		mockRepository: newMockRepository(),
		generation:     &models.HarnessSessionGeneration{Generation: 3, NativeSessionID: "native"},
	}
	exec := newTestExecutor(t, &mockAgentManager{}, repo)
	require.NoError(t, exec.applyDeliveryIdentity(context.Background(), req,
		&models.TaskSession{ID: "session", QueueIncarnationID: "incarnation"}))
	require.EqualValues(t, 4, req.DeliveryHarnessGeneration)
	require.Equal(t, "incarnation:g4", req.DeliveryStreamID)

	for name, mutate := range map[string]func(*LaunchAgentRequest, *models.HarnessSessionGeneration){
		"interrupted submission injected": func(r *LaunchAgentRequest, _ *models.HarnessSessionGeneration) {
			r.InterruptedSubmissionID = "old-submission"
		},
		"interrupted stream injected": func(r *LaunchAgentRequest, _ *models.HarnessSessionGeneration) {
			r.InterruptedStreamID = "old-stream"
		},
		"missing predecessor generation": func(r *LaunchAgentRequest, _ *models.HarnessSessionGeneration) {
			r.InterruptedHarnessGeneration = 0
		},
		"wrong predecessor generation": func(r *LaunchAgentRequest, g *models.HarnessSessionGeneration) {
			g.Generation = 2
		},
		"wrong native conversation": func(_ *LaunchAgentRequest, g *models.HarnessSessionGeneration) {
			g.NativeSessionID = "foreign-native"
		},
		"context continuation mixed in": func(r *LaunchAgentRequest, _ *models.HarnessSessionGeneration) {
			r.ForceContextContinuation = true
		},
		"fresh start mixed in": func(r *LaunchAgentRequest, _ *models.HarnessSessionGeneration) {
			r.ReplaceNativeConversation = true
		},
	} {
		t.Run(name, func(t *testing.T) {
			req, _ := newResumeLaunchRequest(&v1.Task{ID: "task"}, &models.TaskSession{ID: "session", QueueIncarnationID: "incarnation"}, true, options)
			generation := &models.HarnessSessionGeneration{Generation: 3, NativeSessionID: "native"}
			mutate(req, generation)
			exec := newTestExecutor(t, &mockAgentManager{}, &interruptedGenerationRepository{
				mockRepository: newMockRepository(), generation: generation,
			})
			require.Error(t, exec.applyDeliveryIdentity(context.Background(), req,
				&models.TaskSession{ID: "session", QueueIncarnationID: "incarnation"}))
		})
	}
}

func TestInterruptedNativeResumeLaunchContract(t *testing.T) {
	options := ResumeOptions{RequiredNativeConversationID: "native", NoInitialPrompt: true}
	field := reflect.ValueOf(&options).Elem().FieldByName("InterruptedSubmissionID")
	require.True(t, field.IsValid(), "native continuation must name only the interrupted submission")
	field.SetString("old-prompt")
	reflect.ValueOf(&options).Elem().FieldByName("InterruptedHarnessGeneration").SetUint(3)
	reflect.ValueOf(&options).Elem().FieldByName("InterruptedStreamID").SetString("old-stream")
	req, _ := newResumeLaunchRequest(&v1.Task{ID: "task", Description: "must not resend"}, &models.TaskSession{ID: "session", QueueIncarnationID: "incarnation"}, true, options)
	require.Empty(t, req.TaskDescription)
	require.Equal(t, "native", req.RequiredNativeConversationID)
	require.Equal(t, "old-prompt", reflect.ValueOf(req).Elem().FieldByName("InterruptedSubmissionID").String())
	repo := &interruptedGenerationRepository{mockRepository: newMockRepository(), generation: &models.HarnessSessionGeneration{Generation: 3, NativeSessionID: "native"}}
	exec := newTestExecutor(t, &mockAgentManager{}, repo)
	require.NoError(t, exec.applyDeliveryIdentity(context.Background(), req, &models.TaskSession{ID: "session", QueueIncarnationID: "incarnation"}))
	require.EqualValues(t, 4, req.DeliveryHarnessGeneration)
	require.False(t, req.ForceContextContinuation)
	repo.generation.NativeSessionID = "different-native"
	require.Error(t, exec.applyDeliveryIdentity(context.Background(), req, &models.TaskSession{ID: "session", QueueIncarnationID: "incarnation"}))
}
