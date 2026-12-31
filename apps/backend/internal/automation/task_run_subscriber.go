package automation

import (
	"context"
	"encoding/json"
	"reflect"
	"sort"
	"strings"
	"sync"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	taskmodels "github.com/kandev/kandev/internal/task/models"
)

const maxTaskRunSubscriberStates = 4096

// TaskRunSubscriber republishes automation changes when a task_created run's
// open state changes without a write to automation_runs.
type TaskRunSubscriber struct {
	svc      *Service
	eventBus bus.EventBus
	logger   *logger.Logger

	mu       sync.Mutex
	lastOpen map[string]bool
	order    []string

	subs    []bus.Subscription
	started bool
}

func NewTaskRunSubscriber(svc *Service, eventBus bus.EventBus, log *logger.Logger) *TaskRunSubscriber {
	return &TaskRunSubscriber{
		svc:      svc,
		eventBus: eventBus,
		logger:   log,
		lastOpen: make(map[string]bool),
	}
}

// Start subscribes to the task lifecycle events that can open or close a
// task_created run. It is idempotent.
func (s *TaskRunSubscriber) Start(_ context.Context) {
	if s.started {
		return
	}
	s.started = true
	if s.eventBus == nil {
		return
	}
	for subject, handler := range map[string]bus.EventHandler{
		events.TaskSessionStateChanged: s.handleTaskSessionStateChanged,
		events.TaskUpdated:             s.handleTaskUpdated,
		events.TaskDeleted:             s.handleTaskDeleted,
		// A removed session can change its task's open run, so re-read that state.
		events.SessionRemoved: s.handleTaskUpdated,
	} {
		sub, err := s.eventBus.Subscribe(subject, handler)
		if err != nil {
			if s.logger != nil {
				s.logger.Error("failed to subscribe to task lifecycle event",
					zap.String("subject", subject), zap.Error(err))
			}
			continue
		}
		s.subs = append(s.subs, sub)
	}
}

// Stop releases the task lifecycle subscriptions. It is idempotent.
func (s *TaskRunSubscriber) Stop() {
	if !s.started {
		return
	}
	for _, sub := range s.subs {
		if sub != nil && sub.IsValid() {
			_ = sub.Unsubscribe()
		}
	}
	s.subs = nil
	s.started = false
}

func (s *TaskRunSubscriber) handleTaskSessionStateChanged(ctx context.Context, event *bus.Event) error {
	if event == nil || !eventSessionStateCancelled(event.Data) {
		return nil
	}
	return s.checkTask(ctx, eventTaskID(event.Data))
}

func (s *TaskRunSubscriber) handleTaskUpdated(ctx context.Context, event *bus.Event) error {
	if event == nil {
		return nil
	}
	return s.checkTask(ctx, eventTaskID(event.Data))
}

func (s *TaskRunSubscriber) handleTaskDeleted(ctx context.Context, event *bus.Event) error {
	if event == nil {
		return nil
	}
	return s.checkTask(ctx, eventTaskID(event.Data))
}

func (s *TaskRunSubscriber) checkTask(ctx context.Context, taskID string) error {
	if taskID == "" || s.svc == nil || s.svc.store == nil {
		return nil
	}
	s.mu.Lock()
	states, err := s.svc.store.ListTaskCreatedRunOpenStates(ctx, taskID)
	if err != nil {
		s.mu.Unlock()
		if s.logger != nil {
			s.logger.Warn("failed to read task_created run state",
				zap.String("task_id", taskID), zap.Error(err))
		}
		return nil
	}
	changes := make(map[string]string)
	for _, state := range states {
		open := state.IsOpen != 0
		previous, known := s.lastOpen[state.RunID]
		// An unknown run counts as changed: after a restart or an eviction the
		// first task event refreshes clients once.
		if known && previous == open {
			continue
		}
		if state.AutomationID != "" {
			changes[state.AutomationID] = state.WorkspaceID
		}
		s.rememberRunStateLocked(state.RunID, open)
	}
	s.mu.Unlock()

	automationIDs := make([]string, 0, len(changes))
	for automationID := range changes {
		automationIDs = append(automationIDs, automationID)
	}
	sort.Strings(automationIDs)
	for _, automationID := range automationIDs {
		workspaceID := changes[automationID]
		if workspaceID == "" {
			workspaceID = s.svc.automationWorkspaceForChange(ctx, automationID)
		}
		s.svc.publishAutomationChanged(ctx, workspaceID, automationID)
	}
	return nil
}

func (s *TaskRunSubscriber) rememberRunStateLocked(runID string, open bool) {
	if s.lastOpen == nil {
		s.lastOpen = make(map[string]bool)
	}
	if _, exists := s.lastOpen[runID]; !exists {
		if len(s.lastOpen) >= maxTaskRunSubscriberStates && len(s.order) > 0 {
			oldest := s.order[0]
			s.order = s.order[1:]
			delete(s.lastOpen, oldest)
		}
		s.order = append(s.order, runID)
	}
	s.lastOpen[runID] = open
}

func eventTaskID(data any) string {
	switch payload := data.(type) {
	case map[string]any:
		return stringField(payload["task_id"])
	case map[string]string:
		return payload["task_id"]
	}
	if data == nil {
		return ""
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return ""
	}
	var payload struct {
		TaskID string `json:"task_id"`
	}
	if err := json.Unmarshal(encoded, &payload); err != nil {
		return ""
	}
	return payload.TaskID
}

func eventSessionStateCancelled(data any) bool {
	var oldState, newState string
	switch payload := data.(type) {
	case map[string]any:
		oldState = stringField(payload["old_state"])
		newState = stringField(payload["new_state"])
	case map[string]string:
		oldState = payload["old_state"]
		newState = payload["new_state"]
	default:
		if data == nil {
			return false
		}
		encoded, err := json.Marshal(data)
		if err != nil {
			return false
		}
		var decoded struct {
			OldState string `json:"old_state"`
			NewState string `json:"new_state"`
		}
		if err := json.Unmarshal(encoded, &decoded); err != nil {
			return false
		}
		oldState, newState = decoded.OldState, decoded.NewState
	}
	cancelled := string(taskmodels.TaskSessionStateCancelled)
	return strings.EqualFold(strings.TrimSpace(oldState), cancelled) ||
		strings.EqualFold(strings.TrimSpace(newState), cancelled)
}

func stringField(value any) string {
	if value == nil {
		return ""
	}
	rv := reflect.ValueOf(value)
	if rv.Kind() == reflect.String {
		return rv.String()
	}
	return ""
}
