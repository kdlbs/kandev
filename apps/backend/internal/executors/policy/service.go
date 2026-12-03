package policy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"
)

const settingsKey = "executor_policy"

var ErrConflict = errors.New("executor policy revision changed")
var ErrCleanup = errors.New("executor policy cleanup could not be confirmed")

type settingsStore interface {
	GetConsistent(context.Context, string) ([]byte, bool, error)
	CompareAndSwap(context.Context, string, []byte, []byte) (bool, error)
}

func Load(ctx context.Context, store settingsStore, deployment string) (*Policy, error) {
	locked, err := ParseTypes(deployment)
	if err != nil {
		return nil, err
	}
	settings, _, err := readSettings(ctx, store)
	if err != nil {
		return nil, err
	}
	p := New(locked, settings)
	p.store = store
	return p, nil
}

func readSettings(ctx context.Context, store settingsStore) (Settings, []byte, error) {
	raw, _, err := store.GetConsistent(ctx, settingsKey)
	if err != nil {
		return Settings{}, nil, err
	}
	var settings Settings
	if raw != nil {
		if err := json.Unmarshal(raw, &settings); err != nil {
			return Settings{}, nil, fmt.Errorf("decode executor policy: %w", err)
		}
	}
	settings.Disabled, err = normalizeTypes(settings.Disabled)
	return settings, raw, err
}

func (p *Policy) Save(ctx context.Context, requested Settings, drain func(context.Context) error) error {
	disabled, err := normalizeTypes(requested.Disabled)
	if err != nil {
		return err
	}
	p.update.Lock()
	defer p.update.Unlock()
	current := p.View()
	if current.Status == statusUnavailable {
		if err := p.reconcile(ctx, drain); err != nil {
			return err
		}
		current = p.View()
	}
	if current.Revision != requested.Revision {
		return ErrConflict
	}
	if slices.Equal(current.Disabled, disabled) {
		return p.reconcile(ctx, drain)
	}
	next := Settings{Revision: current.Revision + 1, Disabled: disabled}
	if err := p.persist(ctx, current, next); err != nil {
		return err
	}
	return p.reconcile(ctx, drain)
}

func (p *Policy) persist(ctx context.Context, current View, next Settings) error {
	p.gate.Lock()
	defer p.gate.Unlock()
	stored, raw, err := readSettings(ctx, p.store)
	if err != nil {
		return err
	}
	if stored.Revision != current.Revision {
		return ErrConflict
	}
	value, err := json.Marshal(next)
	if err != nil {
		return err
	}
	saved, err := p.store.CompareAndSwap(ctx, settingsKey, raw, value)
	if err != nil {
		// A lost response can follow a committed write. Close all admissions
		// if storage cannot confirm which revision won.
		readCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		actual, _, readErr := p.store.GetConsistent(readCtx, settingsKey)
		if readErr != nil {
			p.view.Store(newView(current.Locked, current.Settings, statusUnavailable))
			return errors.Join(err, readErr)
		}
		if !bytes.Equal(actual, value) {
			if !bytes.Equal(actual, raw) {
				p.view.Store(newView(current.Locked, current.Settings, statusUnavailable))
			}
			return err
		}
		saved = true
	}
	if !saved {
		return ErrConflict
	}
	p.view.Store(newView(current.Locked, next, "applying"))
	return nil
}

func (p *Policy) Reconcile(ctx context.Context, drain func(context.Context) error) error {
	p.update.Lock()
	defer p.update.Unlock()
	return p.reconcile(ctx, drain)
}

func (p *Policy) reconcile(ctx context.Context, drain func(context.Context) error) error {
	view := p.View()
	if view.Status == statusUnavailable {
		stored, _, err := readSettings(ctx, p.store)
		if err != nil {
			return errors.Join(ErrCleanup, err)
		}
		view = *newView(view.Locked, stored, "applying")
	}
	p.view.Store(newView(view.Locked, view.Settings, "applying"))
	err := p.waitForAffectedAdmissions(ctx)
	if err == nil && drain != nil && len(view.Effective) > 0 {
		err = drain(ctx)
	}
	status := "active"
	if err != nil {
		status = "cleanup_failed"
	}
	p.view.Store(newView(view.Locked, view.Settings, status))
	if err != nil {
		return errors.Join(ErrCleanup, err)
	}
	return nil
}

func (p *Policy) waitForAffectedAdmissions(ctx context.Context) error {
	for {
		p.gate.Lock()
		if p.Check("local") != nil {
			for cancel := range p.localJobs {
				(*cancel)()
			}
		}
		busy := false
		for kind := range p.users {
			if p.Check(kind) != nil {
				busy = true
				break
			}
		}
		released := p.released
		p.gate.Unlock()
		if !busy {
			return nil
		}
		select {
		case <-released:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
