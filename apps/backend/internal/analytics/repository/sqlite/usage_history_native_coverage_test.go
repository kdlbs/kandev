package sqlite

import (
	"fmt"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/common/usagehistory"
	"github.com/kdlbs/kandev/pluginsdk"
	"github.com/stretchr/testify/require"
)

func TestNativeUsageCoverageStatus(t *testing.T) {
	for _, postgres := range []bool{false, true} {
		t.Run(fmt.Sprintf("postgres=%t", postgres), func(t *testing.T) {
			for _, tc := range []struct {
				name       string
				turns      []nativeCoverageTurn
				want       bool
				tokens     int64
				cost       int64
				wantTarget bool
			}{
				{name: "complete report", want: true, tokens: 25, cost: 42, wantTarget: true, turns: []nativeCoverageTurn{{event: "reported", turn: "t1", tokens: 10, cost: 12}, {event: "reported", turn: "t2", tokens: 15, cost: 30}}},
				{name: "tokens only", turns: []nativeCoverageTurn{{event: "tokens", turn: "t1", tokens: 10, cost: 0}}},
				{name: "zero cost", turns: []nativeCoverageTurn{{event: "zero-cost", turn: "t1", tokens: 10, cost: 0}}},
				{name: "zero tokens", turns: []nativeCoverageTurn{{event: "zero-tokens", turn: "t1", tokens: 0, cost: 12}}},
				{name: "missing turn", turns: []nativeCoverageTurn{{event: "reported", turn: "t1", tokens: 10, cost: 12}, {missing: "t2"}}},
				{name: "partial token evidence", turns: []nativeCoverageTurn{{event: "partial", turn: "t1", tokens: 10, cost: 12}}},
				{name: "estimated cost", turns: []nativeCoverageTurn{{event: "estimated", turn: "t1", tokens: 10, cost: 12}}},
				{name: "estimated completeness", turns: []nativeCoverageTurn{{event: "estimated-completeness", turn: "t1", tokens: 10, cost: 12}}},
				{name: "list price estimate", turns: []nativeCoverageTurn{{event: "list-price", turn: "t1", tokens: 10, cost: 12}}},
				{name: "active turn keeps finished amount", want: true, tokens: 10, cost: 12, wantTarget: true, turns: []nativeCoverageTurn{{event: "reported", turn: "t1", tokens: 10, cost: 12}, {turn: "active", active: true}}},
				{name: "counter gap", turns: []nativeCoverageTurn{{event: "reported", turn: "t1", tokens: 10, cost: 12, gap: true}}},
			} {
				t.Run(tc.name, func(t *testing.T) {
					repo, _ := currentTargetDatabaseFixture(t, postgres)
					at := time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC)
					for index, turn := range tc.turns {
						id := turn.turn
						if id == "" {
							id = turn.missing
						}
						completed := at.Add(time.Duration(index+1) * time.Minute)
						var completedAt any = completed
						if turn.active {
							completedAt = nil
						}
						_, err := repo.db.Exec(repo.db.Rebind(`INSERT INTO task_session_turns
							(id,task_session_id,task_id,started_at,completed_at,created_at,updated_at) VALUES (?,?,?,?,?,?,?)`),
							id, "session-1", "task-1", at.Add(time.Duration(index)*time.Minute), completedAt, at, at)
						require.NoError(t, err)
						if turn.event == "" {
							continue
						}
						completeness := "complete"
						if turn.event == "partial" {
							completeness = "partial"
						}
						costSource, estimated := "provider_reported", 0
						if turn.event == "estimated" {
							estimated = 1
						}
						if turn.event == "estimated-completeness" {
							completeness = "estimated"
						}
						if turn.event == "list-price" {
							completeness = "exact"
							costSource = "models_dev_list"
						}
						eventID := fmt.Sprintf("%s-%d", turn.event, index)
						_, err = repo.db.Exec(repo.db.Rebind(`INSERT INTO task_usage_events
							(usage_event_id,task_id,session_id,turn_id,usage_completeness,tokens_in,tokens_out,tokens_total,cost_subcents,cost_source,estimated,contract_version,occurred_at,created_at)
							VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)`),
							eventID, "task-1", "session-1", id, completeness, turn.tokens, 0, turn.tokens, turn.cost, costSource, estimated, 1, at, at)
						require.NoError(t, err)
						if turn.gap {
							_, err = repo.db.Exec(repo.db.Rebind(`INSERT INTO task_usage_receipts
								(receipt_id,dedupe_key,usage_event_id,task_id,session_id,turn_id,mode,status,reason,occurred_at,created_at)
								VALUES (?,?,?,?,?,?,?,?,?,?,?)`),
								"receipt-"+eventID, "dedupe-"+eventID, eventID, "task-1", "session-1", id, "cumulative", "gap", "counter_decrease", at, at)
							require.NoError(t, err)
						}
					}
					ctx := usagehistory.WithWorkspaceAccess(t.Context(), []string{"ws-1"})
					page, err := repo.ListUsageCollectionTargets(ctx, "collector", pluginsdk.UsageCollectionTargetQueryV1{WorkspaceID: "ws-1"})
					require.NoError(t, err)
					var target *pluginsdk.UsageCollectionTargetV1
					for i := range page.Targets {
						if page.Targets[i].SessionID != nil && *page.Targets[i].SessionID == "session-1" {
							target = &page.Targets[i]
						}
					}
					require.NotNil(t, target)
					require.NotNil(t, target.AgentReportedUsage)
					require.Equal(t, tc.want, target.AgentReportedUsage.Reported)
					if tc.want {
						require.EqualValues(t, tc.tokens, *target.AgentReportedUsage.Tokens.TotalTokens)
						require.EqualValues(t, tc.cost, target.AgentReportedUsage.CostSubcents)
					}
					liveCtx := authn.WithIdentity(t.Context(), authn.Identity{UserID: "viewer", OrgID: "org-a"})
					live, err := repo.ReadLiveUsageSource(liveCtx, "ws-1", "task-1", "session-1")
					require.NoError(t, err)
					if tc.want {
						require.NotNil(t, live.AgentReportedUsage)
						require.True(t, live.AgentReportedUsage.Reported)
						require.EqualValues(t, tc.tokens, live.AgentReportedUsage.TotalTokens)
						require.EqualValues(t, tc.cost, live.AgentReportedUsage.CostSubcents)
					} else {
						require.Nil(t, live.AgentReportedUsage)
					}
				})
			}
		})
	}
}

type nativeCoverageTurn struct {
	turn    string
	missing string
	event   string
	active  bool
	tokens  int64
	cost    int64
	gap     bool
}
