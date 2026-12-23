package lifecycle

import (
	"context"
	"sync"

	"github.com/kandev/kandev/internal/repoclone"
)

type repositoryPreparationKey struct{}

type repositoryPreparation struct {
	mu       sync.Mutex
	recorder *prepareProgressRecorder
	step     PrepareStep
	index    int
	closed   bool
}

// BeginRepositoryPreparation shares a recorder across repository resolution and
// lifecycle launch. Cached and scratch launches need no synthetic transfer step.
func (m *Manager) BeginRepositoryPreparation(ctx context.Context, taskID, sessionID string) (context.Context, func(error)) {
	p := &repositoryPreparation{recorder: m.newPreparationAttemptRecorder(taskID, sessionID)}
	ctx = context.WithValue(ctx, repositoryPreparationKey{}, p)
	return repoclone.WithProgress(ctx, p.report), func(err error) {
		r := p.take()
		if r == nil {
			return
		}
		steps := r.Steps()
		if err != nil {
			last := &steps[len(steps)-1]
			if last.Status == PrepareStepSkipped {
				completeStepError(last, "Repository transfer failed")
			}
		}
		m.eventPublisher.PublishPrepareCompleted(sessionID, &PrepareCompletedEventPayload{
			SessionID: sessionID, TaskID: taskID, PreparationID: r.preparationID,
			PreparationStartedAt: preparationStartedAtString(r.preparationStartedAt), Success: err == nil, Steps: steps,
		})
	}
}

func (p *repositoryPreparation) take() *prepareProgressRecorder {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return nil
	}
	p.closed = true
	if p.recorder.Len() == 0 {
		return nil
	}
	return p.recorder
}

func (p *repositoryPreparation) report(event repoclone.Progress) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return
	}
	if !event.Done && event.Transfer == nil {
		name := "Clone repository"
		if event.Kind == "repository_fetch" {
			name = "Fetch repository"
		}
		p.step = beginStep(name)
		p.step.Kind = event.Kind
		p.index = p.recorder.AppendStep(p.step)
		return
	}
	p.step.Transfer = event.Transfer
	if event.Done {
		switch {
		case event.AuthFailed:
			p.step.FailureCode = "authentication"
			completeStepError(&p.step, "Git authentication failed")
		case event.Failed && event.Kind == "repository_fetch":
			// A refresh may retry or fall back to the existing checkout.
			completeStepSkipped(&p.step)
		case event.Failed:
			completeStepError(&p.step, "Repository clone failed")
		default:
			completeStepSuccess(&p.step)
		}
	}
	p.recorder.UpdateStep(p.index, p.step)
}

func (m *Manager) launchPreparationRecorder(ctx context.Context, req *LaunchRequest) *prepareProgressRecorder {
	if p, ok := ctx.Value(repositoryPreparationKey{}).(*repositoryPreparation); ok {
		if r := p.take(); r != nil {
			return r
		}
	}
	return m.newPreparationAttemptRecorder(req.TaskID, req.SessionID)
}
