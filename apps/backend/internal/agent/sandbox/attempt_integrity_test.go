package sandbox

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/db"
	"github.com/stretchr/testify/require"
)

func TestSandboxAttemptRejectsCorruptSnapshot(t *testing.T) {
	for _, kind := range []string{"schema", "launch", "org", "digest", "generation", "execution"} {
		t.Run(kind, func(t *testing.T) {
			database := sqlitePolicyDB(t)
			service, attempt, _ := approvalStoreFixture(t, database)
			raw, err := json.Marshal(attempt.Snapshot)
			require.NoError(t, err)
			var fields map[string]any
			require.NoError(t, json.Unmarshal(raw, &fields))
			switch kind {
			case "schema":
				fields["schema_version"] = 99
			case "launch":
				fields["launch"] = nil
			case "org":
				fields["org_id"] = "foreign"
			case "digest":
				fields["launch"].(map[string]any)["policy_digest"] = strings.Repeat("c", 64)
			case "generation":
				fields["launch"].(map[string]any)["generation"] = 2
			case "execution":
				fields["execution_id"] = "foreign"
			}
			raw, err = json.Marshal(fields)
			require.NoError(t, err)
			_, err = db.ExecContext(t.Context(), database, `UPDATE sandbox_attempts SET snapshot_json=? WHERE attempt_id=?`, string(raw), attempt.ID)
			require.NoError(t, err)
			_, err = service.ReadAttempt(t.Context(), "org", attempt.ID)
			require.Error(t, err)
		})
	}
}
