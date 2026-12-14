package policy

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

type memorySettings struct{ raw []byte }

func (s *memorySettings) GetConsistent(context.Context, string) ([]byte, bool, error) {
	return s.raw, s.raw != nil, nil
}

func (s *memorySettings) CompareAndSwap(_ context.Context, _ string, expected, value []byte) (bool, error) {
	if !bytes.Equal(s.raw, expected) {
		return false, nil
	}
	s.raw = value
	return true, nil
}

func TestSavePreservesDeploymentLockAndSurvivesRestart(t *testing.T) {
	ctx := t.Context()
	store := &memorySettings{}
	p, err := Load(ctx, store, "ssh")
	if err != nil {
		t.Fatal(err)
	}
	err = p.Save(ctx, Settings{Disabled: []string{"local"}}, func(context.Context) error {
		return errors.New("cannot confirm stop")
	})
	if err == nil || p.View().Status != "cleanup_failed" || !errors.Is(p.Check("worktree"), ErrHostDisabled) {
		t.Fatalf("save=%v view=%+v", err, p.View())
	}
	if err := p.Save(ctx, Settings{}, nil); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale update: %v", err)
	}
	p, err = Load(ctx, store, "ssh")
	if err != nil {
		t.Fatal(err)
	}
	if p.View().Effective["worktree"] != "local_dependency" || p.View().Effective["ssh"] != "deployment" {
		t.Fatalf("reloaded view=%+v", p.View())
	}
}

func TestSaveFencesNewStartsBeforeDrainingExistingAdmission(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		p, err := Load(ctx, &memorySettings{}, "")
		if err != nil {
			t.Fatal(err)
		}
		release, err := p.Admit("worktree")
		if err != nil {
			t.Fatal(err)
		}
		drained := make(chan struct{})
		done := make(chan error, 1)
		go func() {
			done <- p.Save(ctx, Settings{Disabled: []string{"local"}}, func(context.Context) error {
				close(drained)
				return nil
			})
		}()
		synctest.Wait()
		if err := p.Check("worktree"); !errors.Is(err, ErrHostDisabled) {
			t.Errorf("new Worktree launch: %v", err)
		}
		select {
		case <-drained:
			t.Error("started cleanup while a Worktree launch could still register")
		default:
		}
		worker, err := p.Admit("k8s")
		if err != nil {
			t.Errorf("worker blocked during drain: %v", err)
		} else {
			defer worker()
		}
		release()
		if err := <-done; err != nil || p.View().Status != "active" {
			t.Fatalf("save error=%v view=%+v", err, p.View())
		}
	})
}

func TestPluginProviderRestrictions(t *testing.T) {
	ctx := t.Context()
	first := models.ExecutorProviderExecutorID("plugin:kandev-one:remote")
	second := models.ExecutorProviderExecutorID("plugin:kandev-two:remote")
	store := &memorySettings{}
	p, err := Load(ctx, store, second)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Save(ctx, Settings{Disabled: []string{first}}, nil); err != nil {
		t.Fatal(err)
	}
	p, err = Load(ctx, store, "")
	if err != nil {
		t.Fatal(err)
	}
	if !errors.Is(p.Check(first), ErrTypeDisabled) || p.Check(second) != nil {
		t.Fatalf("wrong provider restrictions after restart: %v", p.View().Effective)
	}
	p, err = Load(ctx, store, "plugin_remote")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Admit(second); !errors.Is(err, ErrTypeDisabled) {
		t.Fatalf("group lock did not cover another provider: %v", err)
	}
	if _, err := ParseTypes("exec-plugin-invalid"); !errors.Is(err, ErrInvalidType) {
		t.Fatalf("malformed provider ID: %v", err)
	}
}

func TestDisableLocalCancelsRunningJobBeforeDrain(t *testing.T) {
	p, err := Load(t.Context(), &memorySettings{}, "")
	if err != nil {
		t.Fatal(err)
	}
	job, finish, err := p.AdmitLocalJob(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	go func() { <-job.Done(); finish() }()
	err = p.Save(ctx, Settings{Disabled: []string{"local"}}, func(context.Context) error {
		if job.Err() == nil {
			return errors.New("job still active")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := p.AdmitLocalJob(ctx); !errors.Is(err, ErrHostDisabled) {
		t.Fatalf("job admission: %v", err)
	}
}

type uncertainStore struct {
	memorySettings
	commit     bool
	unreadable bool
}

func (s *uncertainStore) GetConsistent(ctx context.Context, key string) ([]byte, bool, error) {
	if s.unreadable {
		return nil, false, errors.New("storage unavailable")
	}
	return s.memorySettings.GetConsistent(ctx, key)
}

func (s *uncertainStore) CompareAndSwap(ctx context.Context, key string, expected, value []byte) (bool, error) {
	if s.commit {
		_, _ = s.memorySettings.CompareAndSwap(ctx, key, expected, value)
	}
	s.unreadable = true
	return false, errors.New("lost reply")
}

func TestReconcileUncertainWrite(t *testing.T) {
	for _, committed := range []bool{false, true} {
		store := &uncertainStore{commit: committed}
		p, err := Load(t.Context(), store, "")
		if err != nil {
			t.Fatal(err)
		}
		err = p.Save(t.Context(), Settings{Disabled: []string{"ssh"}}, nil)
		if err == nil || p.Check("local") == nil {
			t.Fatal("uncertain write allowed admission")
		}
		store.unreadable = false
		if err := p.Reconcile(t.Context(), nil); err != nil {
			t.Fatal(err)
		}
		if p.Check("local") != nil || (p.Check("ssh") != nil) != committed {
			t.Fatalf("recovered policy: %+v", p.View())
		}
	}
}
