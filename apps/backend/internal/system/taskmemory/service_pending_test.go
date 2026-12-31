package taskmemory

import (
	"context"
	"errors"
	"reflect"
	"testing"

	commonmemory "github.com/kandev/kandev/internal/common/taskmemory"
)

func TestServicePendingChangeAppliesWhenPoolRecovers(t *testing.T) {
	ctx := context.Background()
	raw := &memoryRawStore{}
	pool := newFakePool()
	pool.usableBytes = 16 * commonmemory.GiB
	pool.availability = commonmemory.ReasonLingerDisabled
	seedSettings(t, raw, Settings{Mode: ModeOff})
	svc := newTestService(t, raw, pool, Environment{})
	if err := svc.LoadStartup(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Update(ctx, SettingsPatch{Mode: stringPointer(ModeCustom), CustomGiB: intPointer(3)}); err != nil {
		t.Fatal(err)
	}
	if len(pool.applied) != 0 {
		t.Fatalf("unavailable pool applied limits: %v", pool.applied)
	}

	pool.availability = ""
	if _, err := svc.Get(ctx); err != nil {
		t.Fatal(err)
	}
	if want := []uint64{3 * commonmemory.GiB}; !reflect.DeepEqual(pool.applied, want) {
		t.Fatalf("applied = %v, want %v", pool.applied, want)
	}
	if _, err := svc.Get(ctx); err != nil {
		t.Fatal(err)
	}
	if len(pool.applied) != 1 {
		t.Fatalf("applied change again after success: %v", pool.applied)
	}
}

func TestServiceUsableProbeErrorKeepsLimitUnapplied(t *testing.T) {
	ctx := context.Background()
	raw := &memoryRawStore{}
	pool := newFakePool()
	pool.usableErr = errors.New("meminfo unreadable")
	pool.processInPool[4242] = true
	seedSettings(t, raw, Settings{Mode: ModeAutomatic})
	svc := newTestService(t, raw, pool, Environment{})
	if err := svc.LoadStartup(ctx); err != nil {
		t.Fatal(err)
	}

	svc.RecordHelperStarted(ctx, 4242, true, true)
	if len(pool.applied) != 0 {
		t.Fatalf("probe failure applied limits: %v", pool.applied)
	}
	response, err := svc.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if response.State != StateUnavailable || response.Reason != string(commonmemory.ReasonSetupFailed) {
		t.Fatalf("probe failure response = %+v, want setup_failed", response)
	}

	pool.usableErr = nil
	pool.usableBytes = 16 * commonmemory.GiB
	if _, err := svc.Get(ctx); err != nil {
		t.Fatal(err)
	}
	if len(pool.applied) != 1 || pool.applied[0] == 0 || pool.applied[0] == commonmemory.Unlimited {
		t.Fatalf("applied after probe recovers = %v, want one finite limit", pool.applied)
	}
}

func TestServicePausedStartupJoinsUnlimited(t *testing.T) {
	ctx := context.Background()
	raw := &memoryRawStore{}
	pool := newFakePool()
	pool.usableBytes = 16 * commonmemory.GiB
	pool.processInPool[4242] = true
	seedSettings(t, raw, Settings{Mode: ModeCustom, CustomGiB: 3})
	svc := newTestService(t, raw, pool, Environment{})
	if err := svc.LoadStartup(ctx); err != nil {
		t.Fatal(err)
	}
	svc.RecordHelperStarted(ctx, 4242, true, false)
	if _, err := svc.Update(ctx, SettingsPatch{Paused: boolPointer(true)}); err != nil {
		t.Fatal(err)
	}
	if local := svc.StartupLocalConfig(); local.Mode != commonmemory.ModeCustom || local.LimitBytes != commonmemory.Unlimited {
		t.Fatalf("paused startup config = %+v, want unlimited custom", local)
	}
}
