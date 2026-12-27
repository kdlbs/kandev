package process

import (
	"context"
	"encoding/json"
	"path/filepath"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/agentctl/server/adapter"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	systemmetrics "github.com/kandev/kandev/internal/system/metrics"
)

func lowDiskCauseManager(t *testing.T, available uint64, maxStreamBytes int64) (*Manager, *journal.Journal, *atomic.Uint64, chan struct{}) {
	t.Helper()
	manager, oldJournal := pressureTestManager(t)
	if err := oldJournal.Close(); err != nil {
		t.Fatal(err)
	}

	var diskAvailable atomic.Uint64
	diskAvailable.Store(available)
	path := filepath.Join(t.TempDir(), "low-disk.bbolt")
	deliveryJournal, err := journal.Open(journal.Config{
		Path: path, MaxEventBytes: 4096, MaxStreamBytes: maxStreamBytes,
		MaxJournalBytes: 16 << 10, ReserveBytes: 512,
		DiskReserveBytes: 1 << 20, DiskWriteHeadroomBytes: 1 << 20,
		DiskCapacityCacheTTL: time.Nanosecond,
		DiskCapacityReader: func(context.Context, string) (systemmetrics.DiskCapacity, error) {
			return systemmetrics.DiskCapacity{TotalBytes: 1 << 30, AvailableBytes: diskAvailable.Load()}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	manager.deliveryJournal = deliveryJournal
	manager.deliveryLimit = deliveryJournal.MaxEventBytes()
	cancelled := make(chan struct{}, 1)
	manager.mu.Lock()
	manager.adapter = &pressureCancelAdapter{stubAdapter: &stubAdapter{}, cancelled: cancelled}
	manager.mu.Unlock()
	return manager, deliveryJournal, &diskAvailable, cancelled
}

func setActiveDelivery(manager *Manager, submissionID string) {
	manager.deliveryActiveMu.Lock()
	manager.deliveryActiveID = submissionID
	manager.deliveryActiveMu.Unlock()
}

func admitLowDiskSubmission(t *testing.T, manager *Manager, submissionID string) {
	t.Helper()
	submission := journal.Submission{
		ID: submissionID, SessionID: manager.cfg.SessionID,
		IncarnationID:     manager.DeliveryIncarnationID(),
		HarnessGeneration: manager.DeliveryHarnessGeneration(), Hash: "hash-" + submissionID,
		Payload: []byte("prompt"),
	}
	if _, err := manager.AdmitDeliverySubmission(context.Background(), submission); err != nil {
		t.Fatalf("admit submission: %v", err)
	}
}

func refreshLowDiskPressure(t *testing.T, manager *Manager, deliveryJournal *journal.Journal, submissionID string, cancelled <-chan struct{}) {
	t.Helper()
	if err := manager.refreshDeliveryPressure(context.Background(), deliveryJournal, submissionID); err != nil {
		t.Fatal(err)
	}
	select {
	case <-cancelled:
	case <-time.After(3 * time.Second):
		t.Fatal("storage pressure did not cancel the active submission")
	}
}

func lowDiskCommittedTerminal(t *testing.T, deliveryJournal *journal.Journal, streamID string) adapter.AgentEvent {
	t.Helper()
	events, _, err := deliveryJournal.Replay(context.Background(), streamID, 0, 10)
	if err != nil || len(events) != 1 || !events[0].Terminal {
		t.Fatalf("terminal events = %+v, %v; want one committed terminal", events, err)
	}
	var terminal adapter.AgentEvent
	if err := json.Unmarshal(events[0].Payload, &terminal); err != nil {
		t.Fatal(err)
	}
	return terminal
}

func TestLowDiskStopCauseGuard(t *testing.T) {
	manager, deliveryJournal, _, cancelled := lowDiskCauseManager(t, 1, 1<<20)
	setActiveDelivery(manager, "submission-1")
	refreshLowDiskPressure(t, manager, deliveryJournal, "submission-1", cancelled)
	if !manager.DeliveryHealth().Capacity.DiskGuarded {
		t.Fatal("physical disk guard was not distinguished from logical capacity")
	}

	terminal := manager.applyTerminalStamp(adapter.AgentEvent{
		Type: adapter.EventTypeComplete, DeliverySubmissionID: "submission-1",
	})
	if terminal.Storage == nil || terminal.Storage.Reason != "disk_space_low" {
		t.Fatalf("terminal storage = %+v, want disk_space_low for the cancelled submission", terminal.Storage)
	}
	if terminal.Storage.DiskAvailableBytes == nil || *terminal.Storage.DiskAvailableBytes != 1 {
		t.Fatalf("terminal disk availability = %v, want the captured 1 byte", terminal.Storage.DiskAvailableBytes)
	}
}

func TestLowDiskStopCauseTerminalPaths(t *testing.T) {
	for _, path := range []string{"normal", "drain"} {
		t.Run(path, func(t *testing.T) {
			manager, deliveryJournal, available, cancelled := lowDiskCauseManager(t, 1<<30, 1<<20)
			admitLowDiskSubmission(t, manager, "submission-1")
			setActiveDelivery(manager, "submission-1")
			available.Store(1)
			refreshLowDiskPressure(t, manager, deliveryJournal, "submission-1", cancelled)
			available.Store(1 << 30)

			terminal := adapter.AgentEvent{Type: adapter.EventTypeComplete, DeliverySubmissionID: "submission-1"}
			if path == "normal" {
				if _, err := manager.persistDeliveryEvent(terminal); err != nil {
					t.Fatalf("persist terminal: %v", err)
				}
			} else if !manager.commitDrainedTerminal(terminal) {
				t.Fatal("drained terminal was not committed")
			}

			events, _, err := deliveryJournal.Replay(context.Background(), manager.DeliveryStreamID(), 0, 10)
			if err != nil || len(events) != 1 || !events[0].Terminal {
				t.Fatalf("terminal events = %+v, %v; want one committed terminal", events, err)
			}
			var stored adapter.AgentEvent
			if err := json.Unmarshal(events[0].Payload, &stored); err != nil {
				t.Fatal(err)
			}
			if stored.Storage == nil || stored.Storage.Reason != streams.DeliveryStorageReasonDiskSpaceLow {
				t.Fatalf("stored terminal storage = %+v, want disk_space_low", stored.Storage)
			}
			manager.deliveryActiveMu.RLock()
			_, retained := manager.deliveryPressureCauses["submission-1"]
			manager.deliveryActiveMu.RUnlock()
			if retained {
				t.Fatal("terminal commit retained its one-shot storage cause")
			}
		})
	}
}

func TestLowDiskStopCauseStorageErrors(t *testing.T) {
	cases := []struct {
		name   string
		reason journal.StorageReason
		cause  error
	}{
		{name: "filesystem full", reason: journal.StorageReasonFilesystemFull, cause: syscall.ENOSPC},
		{name: "disk quota", reason: journal.StorageReasonDiskQuotaExceeded, cause: syscall.EDQUOT},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			manager := newAllToolManager(t, 4096)
			admitLowDiskSubmission(t, manager, "submission-1")
			manager.recordDeliveryWriteFailure(
				journal.NewStorageError(test.reason, test.cause),
				adapter.AgentEvent{Type: adapter.EventTypeComplete, DeliverySubmissionID: "submission-1"},
				4096,
			)
			if !manager.commitDrainedTerminal(adapter.AgentEvent{
				Type: adapter.EventTypeComplete, DeliverySubmissionID: "submission-1",
			}) {
				t.Fatal("storage failure terminal was not committed")
			}
			terminal := lowDiskCommittedTerminal(t, manager.deliveryJournal, manager.DeliveryStreamID())
			if terminal.Storage == nil || terminal.Storage.Reason != string(test.reason) {
				t.Fatalf("terminal storage = %+v, want %s", terminal.Storage, test.reason)
			}
		})
	}
}

func TestLowDiskStopCauseRetainsActualAppendError(t *testing.T) {
	manager, deliveryJournal, _, _ := lowDiskCauseManager(t, 1<<30, 1<<20)
	setActiveDelivery(manager, "submission-write-failure")
	writeErr := journal.NewStorageError(journal.StorageReasonFilesystemFull, syscall.ENOSPC)

	if err := manager.waitForDeliveryCapacity(context.Background(), deliveryJournal,
		[]journal.Event{{SubmissionID: "submission-write-failure"}}, writeErr); err != nil {
		t.Fatalf("wait for delivery capacity: %v", err)
	}
	manager.deliveryActiveMu.RLock()
	cause := manager.deliveryPressureCauses["submission-write-failure"]
	manager.deliveryActiveMu.RUnlock()
	if cause == nil || cause.Reason != streams.DeliveryStorageReasonFilesystemFull {
		t.Fatalf("retained storage cause = %+v, want filesystem_full", cause)
	}
}

func TestLowDiskStopCauseExclusions(t *testing.T) {
	t.Run("logical limit", func(t *testing.T) {
		manager, deliveryJournal, _, cancelled := lowDiskCauseManager(t, 1<<30, 4096)
		fillPressureJournal(t, deliveryJournal)
		setActiveDelivery(manager, "submission-1")
		refreshLowDiskPressure(t, manager, deliveryJournal, "submission-1", cancelled)

		terminal := manager.applyTerminalStamp(adapter.AgentEvent{
			Type: adapter.EventTypeComplete, DeliverySubmissionID: "submission-1",
		})
		if terminal.Storage != nil {
			t.Fatalf("logical limit terminal storage = %+v, want no physical disk cause", terminal.Storage)
		}
	})

	t.Run("successor terminal", func(t *testing.T) {
		manager, deliveryJournal, _, cancelled := lowDiskCauseManager(t, 1, 1<<20)
		setActiveDelivery(manager, "submission-1")
		refreshLowDiskPressure(t, manager, deliveryJournal, "submission-1", cancelled)
		setActiveDelivery(manager, "submission-2")

		terminal := manager.applyTerminalStamp(adapter.AgentEvent{
			Type: adapter.EventTypeComplete, DeliverySubmissionID: "submission-2",
		})
		if terminal.Storage != nil {
			t.Fatalf("successor terminal storage = %+v, want no cause from submission-1", terminal.Storage)
		}
		predecessor := manager.applyTerminalStamp(adapter.AgentEvent{
			Type: adapter.EventTypeComplete, DeliverySubmissionID: "submission-1",
		})
		if predecessor.Storage == nil || predecessor.Storage.Reason != streams.DeliveryStorageReasonDiskSpaceLow {
			t.Fatalf("predecessor terminal storage = %+v, want its captured cause", predecessor.Storage)
		}
	})

	t.Run("user cancellation owns the submission", func(t *testing.T) {
		manager, deliveryJournal, available, _ := lowDiskCauseManager(t, 1<<30, 1<<20)
		admitLowDiskSubmission(t, manager, "submission-1")
		setActiveDelivery(manager, "submission-1")
		if err := manager.CancelDeliverySubmission(context.Background(), "submission-1"); err != nil {
			t.Fatalf("cancel submission: %v", err)
		}
		available.Store(1)
		if err := manager.refreshDeliveryPressure(context.Background(), deliveryJournal, "submission-1"); err != nil {
			t.Fatal(err)
		}
		manager.deliveryActiveMu.RLock()
		cancelledByPressure := manager.deliveryPressureCancelledID == "submission-1"
		manager.deliveryActiveMu.RUnlock()
		if cancelledByPressure {
			t.Fatal("physical pressure took ownership after the user cancelled")
		}

		events, _, err := deliveryJournal.Replay(context.Background(), manager.DeliveryStreamID(), 0, 10)
		if err != nil || len(events) != 1 {
			t.Fatalf("user cancellation terminal = %+v, %v; want one terminal", events, err)
		}
		var stored adapter.AgentEvent
		if err := json.Unmarshal(events[0].Payload, &stored); err != nil {
			t.Fatal(err)
		}
		if stored.Storage != nil {
			t.Fatalf("user cancellation storage = %+v, want none", stored.Storage)
		}
	})
}
