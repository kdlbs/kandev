package taskmemory

import (
	"context"
	"errors"
	"os"
	"reflect"
	"sync"
	"testing"

	"github.com/kandev/kandev/internal/common/logger"
	commonmemory "github.com/kandev/kandev/internal/common/taskmemory"
	"go.uber.org/zap"
)

type memoryRawStore struct {
	mu        sync.Mutex
	value     []byte
	found     bool
	saveErr   error
	getErr    error
	saveCalls int
}

func (s *memoryRawStore) Get(context.Context, string) ([]byte, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.getErr != nil {
		return nil, false, s.getErr
	}
	if !s.found {
		return nil, false, nil
	}
	return append([]byte(nil), s.value...), true, nil
}

func (s *memoryRawStore) Save(_ context.Context, _ string, value []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.saveCalls++
	if s.saveErr != nil {
		return s.saveErr
	}
	s.value = append([]byte(nil), value...)
	s.found = true
	return nil
}

type fakePool struct {
	availability  commonmemory.Reason
	usableBytes   uint64
	usableErr     error
	applyErr      error
	applied       []uint64
	processInPool map[int]bool
	selfInPool    bool
	killCount     uint64
	killErr       error
	attachCalls   []int
	attachErr     error
	preferences   []bool
}

func newFakePool() *fakePool {
	return &fakePool{processInPool: map[int]bool{}}
}

func (f *fakePool) Availability() commonmemory.Reason { return f.availability }

func (f *fakePool) UsableMemory() (uint64, error) { return f.usableBytes, f.usableErr }

func (f *fakePool) ApplyLimit(_ context.Context, limitBytes uint64) error {
	f.applied = append(f.applied, limitBytes)
	return f.applyErr
}

func (f *fakePool) AttachProcess(pid int) error {
	f.attachCalls = append(f.attachCalls, pid)
	return f.attachErr
}

func (f *fakePool) ProcessInPool(pid int) bool {
	if pid == os.Getpid() {
		return f.selfInPool
	}
	return f.processInPool[pid]
}

func (f *fakePool) SliceKillCount() (uint64, error) { return f.killCount, f.killErr }

func (f *fakePool) SetKillPreference(enabled bool) {
	f.preferences = append(f.preferences, enabled)
}

func testLogger(t *testing.T) *logger.Logger {
	t.Helper()
	log, err := logger.NewFromZap(zap.NewNop())
	if err != nil {
		t.Fatalf("new logger: %v", err)
	}
	return log
}

func newTestService(t *testing.T, raw *memoryRawStore, pool *fakePool, env Environment) *Service {
	t.Helper()
	return NewService(NewStore(raw), pool, env, testLogger(t))
}

func seedSettings(t *testing.T, raw *memoryRawStore, settings Settings) {
	t.Helper()
	if err := NewStore(raw).Save(context.Background(), settings); err != nil {
		t.Fatalf("seed settings: %v", err)
	}
}

func stringPointer(value string) *string { return &value }
func intPointer(value int) *int          { return &value }
func boolPointer(value bool) *bool       { return &value }

func TestServiceSettingsPersistAndApply(t *testing.T) {
	ctx := context.Background()
	raw := &memoryRawStore{}
	pool := newFakePool()
	pool.usableBytes = 16 * commonmemory.GiB
	pool.killCount = 3
	pool.processInPool[4242] = true
	svc := newTestService(t, raw, pool, Environment{})
	if err := svc.LoadStartup(ctx); err != nil {
		t.Fatalf("LoadStartup: %v", err)
	}
	svc.RecordHelperStarted(ctx, 4242, false, false)

	response, err := svc.Get(ctx)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if !reflect.DeepEqual(response.Settings, DefaultSettings()) {
		t.Fatalf("initial settings = %+v", response.Settings)
	}
	if response.State != StateOff || response.EffectiveBytes != nil ||
		response.UsableBytes != 16*commonmemory.GiB ||
		response.AutomaticBytes != 12*commonmemory.GiB ||
		response.Reason != "" || response.EnableCommand != "" ||
		response.KillCount == nil || *response.KillCount != 3 {
		t.Fatalf("initial response = %+v", response)
	}
	if len(pool.applied) != 0 {
		t.Fatalf("off startup applied limits: %v", pool.applied)
	}

	response, err = svc.Update(ctx, SettingsPatch{Mode: stringPointer(ModeAutomatic)})
	if err != nil {
		t.Fatalf("enable automatic: %v", err)
	}
	if response.State != StateActive || response.EffectiveBytes == nil ||
		*response.EffectiveBytes != 12*commonmemory.GiB {
		t.Fatalf("automatic response = %+v", response)
	}
	if got := pool.applied; !reflect.DeepEqual(got, []uint64{12 * commonmemory.GiB}) {
		t.Fatalf("automatic applied = %v", got)
	}
	if len(pool.preferences) == 0 || !pool.preferences[len(pool.preferences)-1] {
		t.Fatalf("kill preferences = %v, want enabled", pool.preferences)
	}

	response, err = svc.Update(ctx, SettingsPatch{
		Mode: stringPointer(ModeCustom), CustomGiB: intPointer(4),
	})
	if err != nil {
		t.Fatalf("custom: %v", err)
	}
	if response.Settings != (Settings{Mode: ModeCustom, CustomGiB: 4, Remote: false}) ||
		response.State != StateActive || response.EffectiveBytes == nil ||
		*response.EffectiveBytes != 4*commonmemory.GiB {
		t.Fatalf("custom response = %+v", response)
	}
	if got := pool.applied; !reflect.DeepEqual(got, []uint64{12 * commonmemory.GiB, 4 * commonmemory.GiB}) {
		t.Fatalf("custom applied = %v", got)
	}

	response, err = svc.Update(ctx, SettingsPatch{Remote: boolPointer(true)})
	if err != nil {
		t.Fatalf("remote: %v", err)
	}
	if !response.Settings.Remote || response.Settings.Mode != ModeCustom || response.Settings.CustomGiB != 4 {
		t.Fatalf("remote response = %+v", response)
	}
	if len(pool.applied) != 2 {
		t.Fatalf("remote-only update applied local limits: %v", pool.applied)
	}
}

func TestServiceCorruptPersistedSettingsStartAsOffAndCanBeReplaced(t *testing.T) {
	ctx := context.Background()
	raw := &memoryRawStore{value: []byte(`{"mode":"bad","custom_gib":-1}`), found: true}
	pool := newFakePool()
	pool.usableBytes = 16 * commonmemory.GiB
	pool.processInPool[4242] = true
	service := newTestService(t, raw, pool, Environment{})
	if err := service.LoadStartup(ctx); !errors.Is(err, ErrInvalidPersisted) {
		t.Fatalf("LoadStartup error = %v, want ErrInvalidPersisted", err)
	}
	service.RecordHelperStarted(ctx, 4242, false, false)
	response, err := service.Get(ctx)
	if err != nil {
		t.Fatalf("Get after corrupt row: %v", err)
	}
	if response.Settings != DefaultSettings() || response.State != StateOff {
		t.Fatalf("corrupt row response = %+v, want default off", response)
	}
	response, err = service.Update(ctx, SettingsPatch{Mode: stringPointer(ModeAutomatic)})
	if err != nil {
		t.Fatalf("replace corrupt row: %v", err)
	}
	if response.Settings.Mode != ModeAutomatic || response.Settings.CustomGiB != 0 {
		t.Fatalf("replacement response = %+v", response)
	}
	stored, err := NewStore(raw).Load(ctx)
	if err != nil {
		t.Fatalf("Load after replacement: %v", err)
	}
	if stored == nil || stored.Mode != ModeAutomatic {
		t.Fatalf("stored replacement = %+v, want automatic", stored)
	}
}

func TestServiceCustomRangeOnlyCheckedWhenProvidedOrCustomMode(t *testing.T) {
	ctx := context.Background()
	raw := &memoryRawStore{}
	pool := newFakePool()
	pool.usableBytes = 16 * commonmemory.GiB
	pool.processInPool[4242] = true
	seedSettings(t, raw, Settings{Mode: ModeCustom, CustomGiB: 4})
	service := newTestService(t, raw, pool, Environment{})
	if err := service.LoadStartup(ctx); err != nil {
		t.Fatal(err)
	}
	service.RecordHelperStarted(ctx, 4242, false, false)
	pool.usableBytes = 2 * commonmemory.GiB

	if _, err := service.Update(ctx, SettingsPatch{Mode: stringPointer(ModeOff)}); err != nil {
		t.Fatalf("off after usable memory shrank: %v", err)
	}
	if _, err := service.Update(ctx, SettingsPatch{Remote: boolPointer(true)}); err != nil {
		t.Fatalf("remote after usable memory shrank: %v", err)
	}
	if _, err := service.Update(ctx, SettingsPatch{Mode: stringPointer(ModeAutomatic)}); err != nil {
		t.Fatalf("automatic after usable memory shrank: %v", err)
	}
	if _, err := service.Update(ctx, SettingsPatch{Mode: stringPointer(ModeCustom)}); !errors.Is(err, ErrValidation) {
		t.Fatalf("custom mode with oversized saved size error = %v, want ErrValidation", err)
	}
	if _, err := service.Update(ctx, SettingsPatch{
		Mode: stringPointer(ModeCustom), CustomGiB: intPointer(1),
	}); err != nil {
		t.Fatalf("custom mode with valid new size under smaller usable: %v", err)
	}
	response, err := service.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if response.Settings.Mode != ModeCustom || response.Settings.CustomGiB != 1 ||
		response.Settings.Remote != true || response.State != StateActive {
		t.Fatalf("final response = %+v", response)
	}
}

func TestServiceHelperStartedWhileUnavailableNeedsRestartWhenAvailable(t *testing.T) {
	ctx := context.Background()
	raw := &memoryRawStore{}
	pool := newFakePool()
	pool.usableBytes = 16 * commonmemory.GiB
	pool.availability = commonmemory.ReasonLingerDisabled
	seedSettings(t, raw, Settings{Mode: ModeAutomatic})
	service := newTestService(t, raw, pool, Environment{})
	if err := service.LoadStartup(ctx); err != nil {
		t.Fatal(err)
	}
	service.RecordHelperStarted(ctx, 4242, true, false)
	response, err := service.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if response.State != StateUnavailable || response.Reason != string(commonmemory.ReasonLingerDisabled) {
		t.Fatalf("unavailable start response = %+v", response)
	}
	pool.availability = ""
	response, err = service.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if response.State != StateRestart || response.EffectiveBytes != nil {
		t.Fatalf("available-after-fix response = %+v, want restart_required", response)
	}

	pool.availability = ""
	service.RecordHelperStarted(ctx, 4343, true, false)
	response, err = service.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if response.State != StateUnavailable || response.Reason != string(commonmemory.ReasonSetupFailed) {
		t.Fatalf("started-available-outside response = %+v, want setup_failed", response)
	}
}

func TestServiceRetriesFailedApplyAndReportsFailedOffLift(t *testing.T) {
	ctx := context.Background()
	raw := &memoryRawStore{}
	pool := newFakePool()
	pool.usableBytes = 16 * commonmemory.GiB
	pool.processInPool[4242] = true
	service := newTestService(t, raw, pool, Environment{})
	if err := service.LoadStartup(ctx); err != nil {
		t.Fatal(err)
	}
	service.RecordHelperStarted(ctx, 4242, false, false)

	pool.applyErr = errors.New("systemd refused")
	response, err := service.Update(ctx, SettingsPatch{Mode: stringPointer(ModeAutomatic)})
	if err != nil || response.State != StateUnavailable {
		t.Fatalf("first failed apply response=%+v err=%v", response, err)
	}
	pool.applyErr = nil
	response, err = service.Update(ctx, SettingsPatch{Mode: stringPointer(ModeAutomatic)})
	if err != nil {
		t.Fatalf("retry same automatic values: %v", err)
	}
	if response.State != StateActive || len(pool.applied) != 2 {
		t.Fatalf("retry response=%+v applied=%v", response, pool.applied)
	}

	pool.applyErr = errors.New("systemd refused lift")
	response, err = service.Update(ctx, SettingsPatch{Mode: stringPointer(ModeOff)})
	if err != nil {
		t.Fatalf("failed off lift returned error: %v", err)
	}
	if response.State != StateUnavailable || response.Reason != string(commonmemory.ReasonSetupFailed) ||
		response.Settings.Mode != ModeOff || response.EffectiveBytes != nil {
		t.Fatalf("failed off lift response = %+v", response)
	}
	pool.applyErr = nil
	response, err = service.Update(ctx, SettingsPatch{Mode: stringPointer(ModeOff)})
	if err != nil {
		t.Fatalf("retry off lift: %v", err)
	}
	if response.State != StateOff || response.EffectiveBytes != nil {
		t.Fatalf("retried off lift response = %+v", response)
	}
}

func TestServiceRejectsInvalidUpdatesWithoutSavingOrApplying(t *testing.T) {
	ctx := context.Background()
	raw := &memoryRawStore{}
	pool := newFakePool()
	pool.usableBytes = 16 * commonmemory.GiB
	pool.processInPool[4242] = true
	svc := newTestService(t, raw, pool, Environment{})
	if err := svc.LoadStartup(ctx); err != nil {
		t.Fatal(err)
	}
	svc.RecordHelperStarted(ctx, 4242, false, false)
	seedCalls := raw.saveCalls

	invalid := []SettingsPatch{
		{Mode: stringPointer("unknown")},
		{Mode: stringPointer(ModeCustom), CustomGiB: intPointer(0)},
		{Mode: stringPointer(ModeCustom), CustomGiB: intPointer(17)},
		{CustomGiB: intPointer(0)},
		{CustomGiB: intPointer(-1)},
	}
	for _, patch := range invalid {
		if _, err := svc.Update(ctx, patch); !errors.Is(err, ErrValidation) {
			t.Fatalf("Update(%+v) error = %v, want ErrValidation", patch, err)
		}
	}
	if raw.saveCalls != seedCalls {
		t.Fatalf("invalid updates saved %d times", raw.saveCalls-seedCalls)
	}
	if len(pool.applied) != 0 {
		t.Fatalf("invalid updates applied limits: %v", pool.applied)
	}
	response, err := svc.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if response.Settings != DefaultSettings() {
		t.Fatalf("settings after rejected updates = %+v", response.Settings)
	}
}

func TestServiceUnsupportedPlatformRejectsLocalModeButSavesRemote(t *testing.T) {
	ctx := context.Background()
	raw := &memoryRawStore{}
	pool := newFakePool()
	pool.usableBytes = 16 * commonmemory.GiB
	pool.availability = commonmemory.ReasonUnsupportedPlatform
	svc := newTestService(t, raw, pool, Environment{})
	if err := svc.LoadStartup(ctx); err != nil {
		t.Fatal(err)
	}

	response, err := svc.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if response.State != StateUnavailable || response.Reason != string(commonmemory.ReasonUnsupportedPlatform) {
		t.Fatalf("unsupported response = %+v", response)
	}
	if _, err := svc.Update(ctx, SettingsPatch{Mode: stringPointer(ModeAutomatic)}); !errors.Is(err, ErrValidation) {
		t.Fatalf("unsupported automatic error = %v, want ErrValidation", err)
	}
	if raw.saveCalls != 0 {
		t.Fatalf("rejected local mode saved settings")
	}
	response, err = svc.Update(ctx, SettingsPatch{Remote: boolPointer(true)})
	if err != nil {
		t.Fatalf("remote on unsupported platform: %v", err)
	}
	if response.Settings.Remote != true || response.Settings.Mode != ModeOff ||
		response.State != StateUnavailable || response.Reason != string(commonmemory.ReasonUnsupportedPlatform) {
		t.Fatalf("unsupported remote response = %+v", response)
	}
	if got := svc.StartupRemoteEnabled(); !got {
		t.Fatal("remote startup flag = false, want true")
	}
	if got := svc.StartupLocalConfig(); got.Enabled() {
		t.Fatalf("local startup config on unsupported platform = %+v", got)
	}
}

func TestServiceLiveChangesPauseAndResume(t *testing.T) {
	ctx := context.Background()
	raw := &memoryRawStore{}
	pool := newFakePool()
	pool.usableBytes = 16 * commonmemory.GiB
	pool.processInPool[4242] = true
	svc := newTestService(t, raw, pool, Environment{})
	if err := svc.LoadStartup(ctx); err != nil {
		t.Fatal(err)
	}
	svc.RecordHelperStarted(ctx, 4242, false, false)

	if _, err := svc.Update(ctx, SettingsPatch{Mode: stringPointer(ModeAutomatic)}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Update(ctx, SettingsPatch{
		Mode: stringPointer(ModeCustom), CustomGiB: intPointer(5),
	}); err != nil {
		t.Fatal(err)
	}
	response, err := svc.Update(ctx, SettingsPatch{Mode: stringPointer(ModeOff)})
	if err != nil {
		t.Fatal(err)
	}
	if response.State != StateOff || response.EffectiveBytes != nil {
		t.Fatalf("off response = %+v", response)
	}
	wantApplied := []uint64{12 * commonmemory.GiB, 5 * commonmemory.GiB, commonmemory.Unlimited}
	if !reflect.DeepEqual(pool.applied, wantApplied) {
		t.Fatalf("applied after off = %v, want %v", pool.applied, wantApplied)
	}

	if _, err := svc.Update(ctx, SettingsPatch{Mode: stringPointer(ModeAutomatic)}); err != nil {
		t.Fatal(err)
	}
	savesBeforePause := raw.saveCalls
	response, err = svc.Update(ctx, SettingsPatch{Paused: boolPointer(true)})
	if err != nil {
		t.Fatalf("pause: %v", err)
	}
	if response.State != StatePaused || response.EffectiveBytes != nil ||
		response.Settings.Mode != ModeAutomatic {
		t.Fatalf("paused response = %+v", response)
	}
	if raw.saveCalls != savesBeforePause {
		t.Fatalf("pause changed saved row: %d saves", raw.saveCalls-savesBeforePause)
	}
	if got := pool.applied[len(pool.applied)-1]; got != commonmemory.Unlimited {
		t.Fatalf("pause applied %d, want Unlimited", got)
	}
	response, err = svc.Update(ctx, SettingsPatch{Paused: boolPointer(false)})
	if err != nil {
		t.Fatalf("resume: %v", err)
	}
	if response.State != StateActive || response.EffectiveBytes == nil ||
		*response.EffectiveBytes != 12*commonmemory.GiB {
		t.Fatalf("resumed response = %+v", response)
	}
	if raw.saveCalls != savesBeforePause {
		t.Fatalf("resume changed saved row: %d saves", raw.saveCalls-savesBeforePause)
	}

	if _, err := svc.Update(ctx, SettingsPatch{Mode: stringPointer(ModeOff)}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Update(ctx, SettingsPatch{Paused: boolPointer(true)}); !errors.Is(err, ErrValidation) {
		t.Fatalf("pause while off error = %v, want ErrValidation", err)
	}
}

func TestServiceHelperStatesAndAdoption(t *testing.T) {
	ctx := context.Background()

	t.Run("helper outside needs restart", func(t *testing.T) {
		raw := &memoryRawStore{}
		pool := newFakePool()
		pool.usableBytes = 16 * commonmemory.GiB
		seedSettings(t, raw, Settings{Mode: ModeAutomatic})
		svc := newTestService(t, raw, pool, Environment{})
		if err := svc.LoadStartup(ctx); err != nil {
			t.Fatal(err)
		}
		svc.RecordHelperStarted(ctx, 4242, false, false)
		response, err := svc.Get(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if response.State != StateRestart || response.EffectiveBytes != nil {
			t.Fatalf("outside helper response = %+v", response)
		}
		response, err = svc.Update(ctx, SettingsPatch{CustomGiB: intPointer(6), Mode: stringPointer(ModeCustom)})
		if err != nil {
			t.Fatal(err)
		}
		if response.State != StateRestart || response.EffectiveBytes != nil {
			t.Fatalf("outside helper resized response = %+v", response)
		}
		if got := pool.applied; !reflect.DeepEqual(got, []uint64{6 * commonmemory.GiB}) {
			t.Fatalf("resize applied = %v", got)
		}
	})

	t.Run("fresh helper outside with mode on is setup failed", func(t *testing.T) {
		raw := &memoryRawStore{}
		pool := newFakePool()
		pool.usableBytes = 16 * commonmemory.GiB
		seedSettings(t, raw, Settings{Mode: ModeAutomatic})
		svc := newTestService(t, raw, pool, Environment{})
		if err := svc.LoadStartup(ctx); err != nil {
			t.Fatal(err)
		}
		svc.RecordHelperStarted(ctx, 4242, true, false)
		response, err := svc.Get(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if response.State != StateUnavailable ||
			response.Reason != string(commonmemory.ReasonSetupFailed) {
			t.Fatalf("fresh outside response = %+v", response)
		}
	})

	t.Run("adopted helper inside regains limit", func(t *testing.T) {
		raw := &memoryRawStore{}
		pool := newFakePool()
		pool.usableBytes = 16 * commonmemory.GiB
		pool.processInPool[9001] = true
		seedSettings(t, raw, Settings{Mode: ModeCustom, CustomGiB: 4})
		svc := newTestService(t, raw, pool, Environment{})
		if err := svc.LoadStartup(ctx); err != nil {
			t.Fatal(err)
		}
		svc.RecordHelperStarted(ctx, 9001, false, true)
		response, err := svc.Get(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if response.State != StateActive || response.EffectiveBytes == nil ||
			*response.EffectiveBytes != 4*commonmemory.GiB {
			t.Fatalf("adopted response = %+v", response)
		}
		if got := pool.applied; !reflect.DeepEqual(got, []uint64{4 * commonmemory.GiB}) {
			t.Fatalf("adopted applied = %v", got)
		}
	})

	t.Run("paused replacement reapplies unlimited", func(t *testing.T) {
		raw := &memoryRawStore{}
		pool := newFakePool()
		pool.usableBytes = 16 * commonmemory.GiB
		pool.processInPool[4242] = true
		pool.processInPool[4343] = true
		svc := newTestService(t, raw, pool, Environment{})
		if err := svc.LoadStartup(ctx); err != nil {
			t.Fatal(err)
		}
		svc.RecordHelperStarted(ctx, 4242, false, false)
		if _, err := svc.Update(ctx, SettingsPatch{Mode: stringPointer(ModeAutomatic)}); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.Update(ctx, SettingsPatch{Paused: boolPointer(true)}); err != nil {
			t.Fatal(err)
		}
		pool.applied = nil
		svc.RecordHelperStarted(ctx, 4343, true, false)
		if got := pool.applied; !reflect.DeepEqual(got, []uint64{commonmemory.Unlimited}) {
			t.Fatalf("paused replacement applied = %v, want Unlimited", got)
		}
		response, err := svc.Get(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if response.State != StatePaused {
			t.Fatalf("paused replacement state = %q", response.State)
		}
		response, err = svc.Update(ctx, SettingsPatch{Paused: boolPointer(false)})
		if err != nil {
			t.Fatal(err)
		}
		if response.State != StateActive || response.EffectiveBytes == nil ||
			*response.EffectiveBytes != 12*commonmemory.GiB {
			t.Fatalf("resumed replacement response = %+v", response)
		}
	})

	t.Run("failed systemd call reports unavailable", func(t *testing.T) {
		raw := &memoryRawStore{}
		pool := newFakePool()
		pool.usableBytes = 16 * commonmemory.GiB
		pool.processInPool[4242] = true
		svc := newTestService(t, raw, pool, Environment{})
		if err := svc.LoadStartup(ctx); err != nil {
			t.Fatal(err)
		}
		svc.RecordHelperStarted(ctx, 4242, false, false)
		pool.applyErr = errors.New("systemd refused")
		response, err := svc.Update(ctx, SettingsPatch{Mode: stringPointer(ModeAutomatic)})
		if err != nil {
			t.Fatalf("failed apply returned error: %v", err)
		}
		if response.State != StateUnavailable ||
			response.Reason != string(commonmemory.ReasonSetupFailed) ||
			response.EffectiveBytes != nil ||
			response.Settings.Mode != ModeAutomatic {
			t.Fatalf("failed apply response = %+v", response)
		}
		got, err := svc.Get(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if got.State != StateUnavailable || got.Reason != string(commonmemory.ReasonSetupFailed) {
			t.Fatalf("get after failed apply = %+v", got)
		}
		pool.applyErr = nil
		response, err = svc.Update(ctx, SettingsPatch{Mode: stringPointer(ModeCustom), CustomGiB: intPointer(4)})
		if err != nil {
			t.Fatal(err)
		}
		if response.State != StateActive {
			t.Fatalf("recovered response = %+v", response)
		}
	})

	t.Run("inherited pool is left unchanged", func(t *testing.T) {
		raw := &memoryRawStore{}
		pool := newFakePool()
		pool.usableBytes = 16 * commonmemory.GiB
		pool.selfInPool = true
		pool.processInPool[4242] = true
		seedSettings(t, raw, Settings{Mode: ModeAutomatic})
		svc := newTestService(t, raw, pool, Environment{})
		if err := svc.LoadStartup(ctx); err != nil {
			t.Fatal(err)
		}
		svc.RecordHelperStarted(ctx, 4242, false, true)
		response, err := svc.Get(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if response.State != StateInherited || response.EffectiveBytes != nil {
			t.Fatalf("inherited response = %+v", response)
		}
		response, err = svc.Update(ctx, SettingsPatch{Mode: stringPointer(ModeCustom), CustomGiB: intPointer(5)})
		if err != nil {
			t.Fatal(err)
		}
		if response.State != StateInherited || response.Settings.CustomGiB != 5 {
			t.Fatalf("inherited update response = %+v", response)
		}
		if len(pool.applied) != 0 {
			t.Fatalf("inherited update changed pool: %v", pool.applied)
		}
	})

	t.Run("availability reason permits saving", func(t *testing.T) {
		raw := &memoryRawStore{}
		pool := newFakePool()
		pool.usableBytes = 16 * commonmemory.GiB
		pool.availability = commonmemory.ReasonLingerDisabled
		pool.processInPool[4242] = true
		svc := newTestService(t, raw, pool, Environment{})
		if err := svc.LoadStartup(ctx); err != nil {
			t.Fatal(err)
		}
		svc.RecordHelperStarted(ctx, 4242, false, false)
		response, err := svc.Update(ctx, SettingsPatch{Mode: stringPointer(ModeAutomatic)})
		if err != nil {
			t.Fatal(err)
		}
		if response.State != StateUnavailable ||
			response.Reason != string(commonmemory.ReasonLingerDisabled) ||
			response.EnableCommand != commonmemory.LingerEnableCommand() ||
			response.Settings.Mode != ModeAutomatic {
			t.Fatalf("linger response = %+v", response)
		}
		if len(pool.applied) != 0 {
			t.Fatalf("unavailable pool received ApplyLimit: %v", pool.applied)
		}
	})
}

func TestServiceBrowserTestProfileMakesNoPoolChanges(t *testing.T) {
	ctx := context.Background()
	raw := &memoryRawStore{}
	pool := newFakePool()
	pool.usableBytes = 16 * commonmemory.GiB
	pool.processInPool[4242] = true
	svc := newTestService(t, raw, pool, Environment{BrowserTest: true})
	if err := svc.LoadStartup(ctx); err != nil {
		t.Fatal(err)
	}
	response, err := svc.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if response.State != StateOff || response.Reason != "" ||
		response.EffectiveBytes != nil || response.KillCount != nil {
		t.Fatalf("browser test initial response = %+v", response)
	}
	response, err = svc.Update(ctx, SettingsPatch{
		Mode: stringPointer(ModeCustom), CustomGiB: intPointer(4), Remote: boolPointer(true),
	})
	if err != nil {
		t.Fatalf("browser test save: %v", err)
	}
	if response.Settings != (Settings{Mode: ModeCustom, CustomGiB: 4, Remote: true}) ||
		response.State != StateUnavailable || response.Reason != string(commonmemory.ReasonSetupFailed) {
		t.Fatalf("browser test saved response = %+v", response)
	}
	if len(pool.applied) != 0 {
		t.Fatalf("browser test applied limits: %v", pool.applied)
	}
	if got := svc.StartupLocalConfig(); got.Enabled() {
		t.Fatalf("browser test local startup config = %+v, want off", got)
	}
	if svc.StartupRemoteEnabled() {
		t.Fatal("browser test remote startup enabled")
	}
	if err := svc.AttachProcess(4242); err != nil {
		t.Fatal(err)
	}
	if len(pool.attachCalls) != 0 {
		t.Fatalf("browser test attached process: %v", pool.attachCalls)
	}
	for _, enabled := range pool.preferences {
		if enabled {
			t.Fatalf("browser test enabled kill preference: %v", pool.preferences)
		}
	}
}

func TestServiceStartupConfigsAndAttachEligibility(t *testing.T) {
	ctx := context.Background()
	raw := &memoryRawStore{}
	pool := newFakePool()
	pool.usableBytes = 16 * commonmemory.GiB
	pool.processInPool[4242] = true
	seedSettings(t, raw, Settings{Mode: ModeCustom, CustomGiB: 3, Remote: true})
	svc := newTestService(t, raw, pool, Environment{})
	if err := svc.LoadStartup(ctx); err != nil {
		t.Fatal(err)
	}
	local := svc.StartupLocalConfig()
	if local.Mode != commonmemory.ModeCustom || local.LimitBytes != 3*commonmemory.GiB {
		t.Fatalf("local startup config = %+v", local)
	}
	if !svc.StartupRemoteEnabled() {
		t.Fatal("remote startup disabled")
	}
	svc.RecordHelperStarted(ctx, 4242, false, false)
	if err := svc.AttachProcess(5151); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(pool.attachCalls, []int{5151}) {
		t.Fatalf("attach calls = %v", pool.attachCalls)
	}

	if _, err := svc.Update(ctx, SettingsPatch{Mode: stringPointer(ModeOff)}); err != nil {
		t.Fatal(err)
	}
	if err := svc.AttachProcess(5152); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(pool.attachCalls, []int{5151}) {
		t.Fatalf("off attached process: %v", pool.attachCalls)
	}
	if got := svc.StartupLocalConfig(); got.Enabled() {
		t.Fatalf("off startup config = %+v", got)
	}

	pool.selfInPool = true
	if _, err := svc.Update(ctx, SettingsPatch{Mode: stringPointer(ModeAutomatic)}); err != nil {
		t.Fatal(err)
	}
	if err := svc.AttachProcess(5153); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(pool.attachCalls, []int{5151}) {
		t.Fatalf("inherited backend attached process: %v", pool.attachCalls)
	}
	pool.selfInPool = false
	pool.availability = commonmemory.ReasonLingerDisabled
	if err := svc.AttachProcess(5154); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(pool.attachCalls, []int{5151}) {
		t.Fatalf("unavailable pool attached process: %v", pool.attachCalls)
	}
	pool.availability = ""
	pool.processInPool[4242] = false
	if _, err := svc.Update(ctx, SettingsPatch{Mode: stringPointer(ModeOff)}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Update(ctx, SettingsPatch{Mode: stringPointer(ModeAutomatic)}); err != nil {
		t.Fatal(err)
	}
	response, err := svc.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if response.State != StateRestart {
		t.Fatalf("helper outside state = %q, want restart_required", response.State)
	}
	if err := svc.AttachProcess(5155); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(pool.attachCalls, []int{5151}) {
		t.Fatalf("restart_required attached process: %v", pool.attachCalls)
	}
}
