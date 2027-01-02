package lifecycle

import (
	"context"
	"sync"

	"github.com/kandev/kandev/internal/repoclone"
)

type repositoryPreparationKey struct{}

type repositoryPreparation struct {
	mu        sync.Mutex
	recorder  *prepareProgressRecorder
	step      PrepareStep
	index     int
	handedOff bool
	closed    bool
}

// BeginRepositoryPreparation shares a recorder across repository resolution and
// lifecycle launch. Cached and scratch launches need no synthetic transfer step.
func (m *Manager) BeginRepositoryPreparation(ctx context.Context, taskID, sessionID string) (context.Context, func(error)) {
	p := &repositoryPreparation{recorder: m.newPreparationAttemptRecorder(taskID, sessionID)}
	ctx = context.WithValue(ctx, repositoryPreparationKey{}, p)
	return repoclone.WithProgress(ctx, p.report), func(err error) {
		p.finish(m, taskID, sessionID, err)
	}
}

// ReportRepositoryPreparationStep updates a named step in the preparation
// attempt shared by executor and lifecycle launch. Contexts without an active
// repository preparation recorder are ignored.
func (m *Manager) ReportRepositoryPreparationStep(ctx context.Context, step PrepareStep) {
	p, ok := ctx.Value(repositoryPreparationKey{}).(*repositoryPreparation)
	if !ok || p == nil || step.Name == "" {
		return
	}
	p.reportStep(step)
}

func (p *repositoryPreparation) handoff() *prepareProgressRecorder {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return nil
	}
	p.handedOff = true
	return p.recorder
}

func (p *repositoryPreparation) finish(m *Manager, taskID, sessionID string, err error) {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	p.closed = true
	handedOff := p.handedOff
	recorder := p.recorder
	p.mu.Unlock()

	if handedOff || recorder.Len() == 0 {
		return
	}
	steps := recorder.Steps()
	if len(steps) == 0 {
		return
	}
	if err != nil {
		last := &steps[len(steps)-1]
		if last.Status == PrepareStepSkipped &&
			(last.Kind == "repository_clone" || last.Kind == prepareStepKindRepositoryFetch) {
			completeStepError(last, "Repository transfer failed")
		}
	}
	m.eventPublisher.PublishPrepareCompleted(sessionID, &PrepareCompletedEventPayload{
		SessionID: sessionID, TaskID: taskID, PreparationID: recorder.preparationID,
		PreparationStartedAt: preparationStartedAtString(recorder.preparationStartedAt), Success: err == nil, Steps: steps,
	})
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
	if event.FailureCode != "" {
		p.step.FailureCode = event.FailureCode
	}
	if event.Done {
		switch {
		case event.AuthFailed:
			p.step.FailureCode = repoclone.FailureCodeAuthentication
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

func (p *repositoryPreparation) reportStep(step PrepareStep) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return
	}
	for index, existing := range p.recorder.Steps() {
		if existing.Name == step.Name {
			p.recorder.UpdateStep(index, step)
			return
		}
	}
	p.recorder.AppendStep(step)
}

func (m *Manager) launchPreparationRecorder(ctx context.Context, req *LaunchRequest) *prepareProgressRecorder {
	if p, ok := ctx.Value(repositoryPreparationKey{}).(*repositoryPreparation); ok {
		if r := p.handoff(); r != nil {
			return r
		}
	}
	return m.newPreparationAttemptRecorder(req.TaskID, req.SessionID)
}
