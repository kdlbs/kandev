package sqlite

import (
	"github.com/kandev/kandev/internal/task/models"
	"testing"
	"time"
)

func TestOpenCodePausedReplay(t *testing.T) {
	r := newRepoForSessionTests(t)
	seedSessionForTurns(t, r, "task", "session")
	ctx := t.Context()
	add := func(id string, at time.Time) {
		if err := r.CreateTurn(ctx, &models.Turn{ID: id, TaskID: "task", TaskSessionID: "session", StartedAt: at}); err != nil {
			t.Fatal(err)
		}
		if err := r.CompleteTurn(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want string) {
		t.Helper()
		got, err := r.LatestManualStop(ctx, "session")
		if err != nil || got != want {
			t.Fatalf("stop %q, want %q: %v", got, want, err)
		}
	}
	now := time.Now()
	add("first", now)
	check("")
	if err := r.CreateMessage(ctx, &models.Message{ID: "stop", TaskID: "task", TaskSessionID: "session", TurnID: "first", AuthorType: models.MessageAuthorAgent, Type: models.MessageTypeStatus, Content: "cancelled", Metadata: map[string]interface{}{"cancelled": true}}); err != nil {
		t.Fatal(err)
	}
	check("stop")
	add("next", now.Add(time.Minute))
	check("")
}
