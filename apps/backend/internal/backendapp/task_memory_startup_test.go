package backendapp

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/common/logger"
	commonmemory "github.com/kandev/kandev/internal/common/taskmemory"
	systemtaskmemory "github.com/kandev/kandev/internal/system/taskmemory"
	"go.uber.org/zap"
)

type startupTaskMemoryRawStore struct {
	value []byte
	found bool
}

func (s *startupTaskMemoryRawStore) Get(context.Context, string) ([]byte, bool, error) {
	return append([]byte(nil), s.value...), s.found, nil
}

func (s *startupTaskMemoryRawStore) Save(_ context.Context, _ string, value []byte) error {
	s.value = append([]byte(nil), value...)
	s.found = true
	return nil
}

type startupTaskMemoryPool struct{}

func (startupTaskMemoryPool) Availability() commonmemory.Reason { return "" }

func (startupTaskMemoryPool) UsableMemory() (uint64, error) {
	return 16 * commonmemory.GiB, nil
}

func (startupTaskMemoryPool) ApplyLimit(context.Context, uint64) error { return nil }

func (startupTaskMemoryPool) AttachProcess(int) error { return nil }

func (startupTaskMemoryPool) ProcessInPool(int) bool { return false }

func (startupTaskMemoryPool) SliceKillCount() (uint64, error) { return 0, nil }

func (startupTaskMemoryPool) SetKillPreference(bool) {}

func TestLoadTaskMemoryStartupContinuesAfterCorruptRow(t *testing.T) {
	raw := &startupTaskMemoryRawStore{value: []byte(`{"mode":"bad"}`), found: true}
	log, err := logger.NewFromZap(zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	service := systemtaskmemory.NewService(
		systemtaskmemory.NewStore(raw), startupTaskMemoryPool{},
		systemtaskmemory.Environment{}, log,
	)
	loadTaskMemoryStartup(context.Background(), service, log)

	response, err := service.Get(context.Background())
	if err != nil {
		t.Fatalf("Get after corrupt row: %v", err)
	}
	if response.Settings != systemtaskmemory.DefaultSettings() || response.State != systemtaskmemory.StateOff {
		t.Fatalf("corrupt startup response = %+v, want default off", response)
	}
	mode := systemtaskmemory.ModeAutomatic
	response, err = service.Update(context.Background(), systemtaskmemory.SettingsPatch{Mode: &mode})
	if err != nil {
		t.Fatalf("replace corrupt row: %v", err)
	}
	if response.Settings.Mode != systemtaskmemory.ModeAutomatic {
		t.Fatalf("replacement settings = %+v", response.Settings)
	}
	stored, err := systemtaskmemory.NewStore(raw).Load(context.Background())
	if err != nil || stored == nil || stored.Mode != systemtaskmemory.ModeAutomatic {
		t.Fatalf("stored replacement = %+v, err=%v", stored, err)
	}
}
