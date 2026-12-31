package plugins

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

type failStepPlan struct {
	step       cardSaveStep
	occurrence int
}

func failAfterStep(store *CardStore, plan failStepPlan, steps *[]cardSaveStep) {
	counts := map[cardSaveStep]int{}
	store.hooks = &cardStoreHooks{after: func(step cardSaveStep) error {
		counts[step]++
		if steps != nil {
			*steps = append(*steps, step)
		}
		if step == plan.step && counts[step] == plan.occurrence {
			return errCardStorage
		}
		return nil
	}}
}

func TestCardJournalSaveOrder(t *testing.T) {
	f := copyCardJournalFixture(t, "895359d0cd1f", "live-with-undo")
	var steps []cardSaveStep
	f.store.hooks = &cardStoreHooks{after: func(step cardSaveStep) error {
		steps = append(steps, step)
		return nil
	}}
	_, err := f.store.State(f.author)
	require.NoError(t, err)
	require.Equal(t, []cardSaveStep{
		cardSaveModule, cardSaveModule, cardSaveJournalTemp, cardSaveJournalRename, cardSaveJournalDir, cardSavePrune,
	}, steps)

	candidate := f.drafts.add(f.author, "chat-3333333333333333", 1, "Fixture pending card", []byte("new module"))
	state, err := f.store.State(f.author)
	require.NoError(t, err)
	steps = nil
	applied, err := f.store.Apply(context.Background(), f.author, CardApplyRequest{
		RequestID: "order-apply", ID: candidate.ID, Draft: 1, Digest: candidate.Digest, BaseSelection: state.Revision,
	})
	require.NoError(t, err)
	require.NotNil(t, applied.Pending)
	require.Equal(t, []cardSaveStep{
		cardSaveModule, cardSaveJournalTemp, cardSaveJournalRename, cardSaveJournalDir, cardSavePrune,
	}, steps)
}

func TestCardJournalConversionCrashRecovery(t *testing.T) {
	const (
		build    = "895359d0cd1f"
		scenario = "pending-apply"
	)
	reference := copyCardJournalFixture(t, build, scenario)
	expected, err := reference.store.State(reference.author)
	require.NoError(t, err)
	plans := []failStepPlan{
		{cardSaveModule, 1}, {cardSaveModule, 2}, {cardSaveModule, 3},
		{cardSaveJournalTemp, 1}, {cardSaveJournalRename, 1}, {cardSaveJournalDir, 1}, {cardSavePrune, 1},
	}
	for _, plan := range plans {
		t.Run(string(plan.step)+"-"+itoa(plan.occurrence), func(t *testing.T) {
			f := copyCardJournalFixture(t, build, scenario)
			failAfterStep(f.store, plan, nil)
			_, err := f.store.State(f.author)
			require.ErrorIs(t, err, errCardStorage)
			_, statErr := os.Stat(f.store.journalPath(cardOwnerOf(f.author)))
			if plan.step == cardSaveModule || plan.step == cardSaveJournalTemp {
				require.ErrorIs(t, statErr, os.ErrNotExist)
			} else {
				require.NoError(t, statErr)
			}
			f.assertOldFilesUntouched(t)
			reload := NewCardStore(f.dir, newFakeCardDrafts(), soloResult(true, false), nil)
			reload.now = f.store.now
			reload.epoch = f.store.epoch
			got, err := reload.State(f.author)
			require.NoError(t, err)
			require.Equal(t, expected, got)
			f.assertOldFilesUntouched(t)
			f.assertConvertedModulesCopied(t)
			reference.assertOldFilesUntouched(t)
		})
	}
}

func TestCardJournalApplyCrashRecovery(t *testing.T) {
	const (
		build    = "895359d0cd1f"
		scenario = "live-with-undo"
	)
	plans := []failStepPlan{
		{cardSaveModule, 1}, {cardSaveJournalTemp, 1}, {cardSaveJournalRename, 1},
		{cardSaveJournalDir, 1}, {cardSavePrune, 1},
	}
	for _, plan := range plans {
		t.Run(string(plan.step)+"-"+itoa(plan.occurrence), func(t *testing.T) {
			f := copyCardJournalFixture(t, build, scenario)
			oldState, err := f.store.State(f.author)
			require.NoError(t, err)
			candidate := f.drafts.add(f.author, "chat-3333333333333333", 1, "Fixture pending card", []byte("new module"))
			failAfterStep(f.store, plan, nil)
			_, err = f.store.Apply(context.Background(), f.author, CardApplyRequest{
				RequestID: "crash-apply", ID: candidate.ID, Draft: 1, Digest: candidate.Digest,
				BaseSelection: oldState.Revision,
			})
			require.ErrorIs(t, err, errCardStorage)
			f.assertOldFilesUntouched(t)
			reload := NewCardStore(f.dir, newFakeCardDrafts(), soloResult(true, false), nil)
			reload.now = f.store.now
			reload.epoch = f.store.epoch
			got, err := reload.State(f.author)
			require.NoError(t, err)
			if plan.step == cardSaveModule || plan.step == cardSaveJournalTemp {
				require.Equal(t, oldState, got, "failure before the rename keeps the old state")
			} else {
				require.Equal(t, oldState.Card, got.Card)
				require.Equal(t, oldState.Revision, got.Revision)
				require.True(t, got.CanUndo)
				require.NotNil(t, got.Pending)
				require.Equal(t, candidate.ID, got.Pending.Target.DraftID)
				require.Equal(t, candidate.Title, got.Pending.Target.Title)
				require.Equal(t, candidate.Digest, got.Pending.Target.Digest)
				require.Equal(t, CardStatusPending, got.Last.Status)
				require.Equal(t, got.Pending.Operation, got.Last.Operation)
			}
			f.assertOldFilesUntouched(t)
		})
	}
}

func TestCardJournalPruneRemovesOnlyUnreferencedModFiles(t *testing.T) {
	f := copyCardJournalFixture(t, "895359d0cd1f", "live-with-undo")
	_, err := f.store.State(f.author)
	require.NoError(t, err)
	owner := cardOwnerOf(f.author)
	dir := f.store.cardDir(owner)
	unreferencedMod := filepath.Join(dir, "unreferenced.mod")
	unreferencedLegacy := filepath.Join(dir, "unreferenced.js")
	require.NoError(t, os.WriteFile(unreferencedMod, []byte("unused v2 module"), 0o600))
	require.NoError(t, os.WriteFile(unreferencedLegacy, []byte("unused legacy module"), 0o600))
	record, err := f.store.load(f.author)
	require.NoError(t, err)
	require.NoError(t, f.store.save(record))
	_, err = os.Stat(unreferencedMod)
	require.ErrorIs(t, err, os.ErrNotExist)
	require.FileExists(t, unreferencedLegacy)
	legacyData, err := os.ReadFile(unreferencedLegacy)
	require.NoError(t, err)
	require.Equal(t, []byte("unused legacy module"), legacyData)
	for _, digest := range referencedCardDigests(&f.legacy) {
		require.FileExists(t, f.store.modulePath(owner, digest))
	}
	f.assertOldFilesUntouched(t)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
