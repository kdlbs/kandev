package sqlite

import (
	"encoding/hex"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
)

const (
	retentionScanSessionID     = "retention-scan-session"
	retentionScanIncarnationID = "retention-scan-incarnation"
	retentionScanReceiptHash   = "retention-scan-receipt-hash"
	retentionScanPayload       = `{"type":"message_chunk","text":"retention scan fixture"}`
)

type retentionScanFixture struct {
	now               time.Time
	protectedStreams  int
	eligiblePerScan   int
	compactionPayload []byte
}

func seedRetentionScanFixture(t *testing.T, repo *Repository, protectedStreams, eligiblePerScan int) retentionScanFixture {
	t.Helper()
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	old := now.Add(-48 * time.Hour)
	repo.clockNow = func() time.Time { return now }
	payload := []byte(retentionScanPayload)
	tx, err := repo.db.BeginTxx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, group := range []struct {
		prefix    string
		count     int
		pruned    bool
		effect    string
		projected time.Time
	}{
		{prefix: "a-protected-compaction-", count: protectedStreams, effect: "pending", projected: old},
		{prefix: "z-eligible-compaction-", count: eligiblePerScan, effect: "completed", projected: old},
		{prefix: "b-protected-receipt-", count: protectedStreams, pruned: true, effect: "pending", projected: old},
		{prefix: "y-eligible-receipt-", count: eligiblePerScan, pruned: true, effect: "completed", projected: old},
	} {
		if err := seedRetentionScanGroup(t, tx, group.prefix, group.count, group.pruned, group.effect, group.projected, old, payload); err != nil {
			_ = tx.Rollback()
			t.Fatalf("seed retention scan group %s: %v", group.prefix, err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	return retentionScanFixture{now: now, protectedStreams: protectedStreams, eligiblePerScan: eligiblePerScan, compactionPayload: payload}
}

func seedRetentionScanGroup(
	t *testing.T,
	tx *sqlx.Tx,
	prefix string,
	count int,
	payloadPruned bool,
	effectState string,
	projectedAt, receivedAt time.Time,
	payload []byte,
) error {
	if count <= 0 {
		return nil
	}
	if _, err := tx.Exec(`WITH RECURSIVE n(value) AS (
		SELECT 0 UNION ALL SELECT value + 1 FROM n WHERE value + 1 < ?
	) INSERT INTO agent_delivery_cursors
		(stream_id, session_id, incarnation_id, harness_generation, received_sequence, projected_sequence, retired_sequence, remote_high_water, updated_at)
	SELECT ? || printf('%05d', value), ?, ?, 1, 1, 1, 0, 1, ? FROM n`,
		count, prefix, retentionScanSessionID, retentionScanIncarnationID, receivedAt); err != nil {
		return err
	}
	if _, err := tx.Exec(`WITH RECURSIVE n(value) AS (
		SELECT 0 UNION ALL SELECT value + 1 FROM n WHERE value + 1 < ?
	) INSERT INTO agent_delivery_inbox
		(stream_id, sequence, session_id, incarnation_id, harness_generation, submission_id, event_type, payload, terminal, received_at, projected_at, payload_pruned_at, payload_bytes, content_hash, hash_version)
	SELECT ? || printf('%05d', value), 1, ?, ?, 1, '', 'message_chunk',
		CASE WHEN ? THEN X'' ELSE ? END, 0, ?, ?, CASE WHEN ? THEN ? ELSE NULL END,
		CASE WHEN ? THEN ? ELSE 0 END, CASE WHEN ? THEN ? ELSE '' END,
		CASE WHEN ? THEN ? ELSE 0 END FROM n`,
		count, prefix, retentionScanSessionID, retentionScanIncarnationID, payloadPruned, payload,
		receivedAt, projectedAt, payloadPruned, receivedAt, payloadPruned, len(payload),
		payloadPruned, retentionScanReceiptHash, payloadPruned, agentDeliveryPayloadHashVersion); err != nil {
		return err
	}
	_, err := tx.Exec(`WITH RECURSIVE n(value) AS (
		SELECT 0 UNION ALL SELECT value + 1 FROM n WHERE value + 1 < ?
	) INSERT INTO agent_delivery_effects
		(effect_key, stream_id, sequence, effect_type, state, created_at, completed_at, session_id, incarnation_id, harness_generation)
	SELECT 'agent_delivery.event:' || ? || printf('%05d', value) || ':1', ? || printf('%05d', value), 1,
		'agent_delivery.event', ?, ?, CASE WHEN ? = 'completed' THEN ? ELSE NULL END,
		?, ?, 1 FROM n`, count, prefix, prefix, effectState, receivedAt, effectState, receivedAt,
		retentionScanSessionID, retentionScanIncarnationID)
	return err
}

func retentionSQLiteExplain(t *testing.T, repo *Repository, query string, args []any) string {
	t.Helper()
	rows, err := repo.db.QueryxContext(t.Context(), "EXPLAIN QUERY PLAN "+query, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var details []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(detail, "CREATE BLOOM FILTER") {
			details = append(details, detail)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return strings.Join(details, "\n")
}

func retentionSQLiteVisitedRows(t *testing.T, repo *Repository, query string, args []any) (string, int, bool) {
	t.Helper()
	cli, err := exec.LookPath("sqlite3")
	if err != nil {
		return "", 0, false
	}
	var databasePath string
	if err := repo.db.QueryRowxContext(t.Context(), "PRAGMA database_list").Scan(new(int), new(string), &databasePath); err != nil {
		return "", 0, false
	}
	if databasePath == "" {
		return "", 0, false
	}
	script, err := retentionSQLiteScanScript(query, args)
	if err != nil {
		t.Fatalf("build SQLite scan script: %v", err)
	}
	command := exec.CommandContext(t.Context(), cli, "-batch", "-readonly", databasePath)
	command.Stdin = strings.NewReader(script)
	output, err := command.CombinedOutput()
	if err != nil {
		if strings.Contains(string(output), "scanstatus not available") || strings.Contains(string(output), "scanstats not available") {
			return string(output), 0, false
		}
		t.Fatalf("run SQLite scanstats: %v: %s", err, output)
	}
	plans := strings.Split(string(output), "QUERY PLAN\n")
	if len(plans) == 0 {
		return string(output), 0, false
	}
	matches := regexp.MustCompile(`rows=(\d+)`).FindAllStringSubmatch(plans[len(plans)-1], -1)
	if len(matches) == 0 {
		return string(output), 0, false
	}
	visited := 0
	for _, match := range matches {
		count, err := strconv.Atoi(match[1])
		if err != nil {
			t.Fatalf("parse SQLite visited rows %q: %v", match[1], err)
		}
		visited += count
	}
	return string(output), visited, true
}

func retentionSQLiteScanScript(query string, args []any) (string, error) {
	var script strings.Builder
	script.WriteString(".scanstats on\n.parameter init\n")
	for index, argument := range args {
		literal, err := retentionSQLiteParameter(argument)
		if err != nil {
			return "", err
		}
		if _, err := fmt.Fprintf(&script, ".parameter set ?%d %s\n", index+1, literal); err != nil {
			return "", err
		}
	}
	query = strings.TrimSuffix(strings.TrimSpace(query), ";")
	if query == "" {
		return "", errors.New("retention query is empty")
	}
	script.WriteString(query)
	script.WriteString(";\n")
	return script.String(), nil
}

func retentionSQLiteParameter(value any) (string, error) {
	switch typed := value.(type) {
	case nil:
		return "NULL", nil
	case bool:
		if typed {
			return "1", nil
		}
		return "0", nil
	case int:
		return strconv.Itoa(typed), nil
	case int64:
		return strconv.FormatInt(typed, 10), nil
	case string:
		return "'" + strings.ReplaceAll(typed, "'", "''") + "'", nil
	case []byte:
		return "X'" + hex.EncodeToString(typed) + "'", nil
	case time.Time:
		return "'" + typed.Format("2006-01-02 15:04:05.999999999-07:00") + "'", nil
	default:
		return "", fmt.Errorf("unsupported SQLite test parameter type %T", value)
	}
}
