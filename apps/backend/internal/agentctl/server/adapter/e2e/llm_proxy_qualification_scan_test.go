//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/journal"
	_ "github.com/mattn/go-sqlite3"
)

// qualificationScanRoot is one writable root that must be accounted for in
// every qualification stage.
type qualificationScanRoot struct {
	Kind string
	Path string
}

// qualificationScanMatch is a sanitized finding. It never contains the
// credential value that matched.
type qualificationScanMatch struct {
	Kind        string
	Root        string
	Path        string
	Finding     string
	SQLiteTable string
}

// qualificationScanReport summarizes one complete audit of the writable
// roots. Incomplete is true when a root or file could not be read.
type qualificationScanReport struct {
	Stage       string
	Roots       []string
	Files       int
	Bytes       int64
	Matches     []qualificationScanMatch
	Unreadable  []string
	Escaped     []string
	Symlinks    int
	SQLiteFiles int
}

func (r *qualificationScanReport) Complete() bool {
	return len(r.Unreadable) == 0 && len(r.Escaped) == 0
}

func (r *qualificationScanReport) Summary() string {
	return fmt.Sprintf("stage=%s roots=%d files=%d bytes=%d sqlite=%d symlinks=%d matches=%d unreadable=%d escaped=%d",
		r.Stage, len(r.Roots), r.Files, r.Bytes, r.SQLiteFiles, r.Symlinks, len(r.Matches), len(r.Unreadable), len(r.Escaped))
}

// qualificationScanner audits writable roots for raw and commonly encoded
// credential material. It never writes findings to the test log.
type qualificationScanner struct {
	roots     []qualificationScanRoot
	secrets   []string
	maxBytes  int64
	scanPaths bool
}

func newQualificationScanner(roots []qualificationScanRoot, secrets []string) *qualificationScanner {
	return &qualificationScanner{
		roots:     roots,
		secrets:   nonEmptyStrings(secrets),
		maxBytes:  64 << 20,
		scanPaths: true,
	}
}

func nonEmptyStrings(values []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if len(value) < 8 {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out
}

func (s *qualificationScanner) encodedForms(secret string) []string {
	forms := []string{
		secret,
		base64.StdEncoding.EncodeToString([]byte(secret)),
		base64.RawStdEncoding.EncodeToString([]byte(secret)),
		base64.URLEncoding.EncodeToString([]byte(secret)),
		base64.RawURLEncoding.EncodeToString([]byte(secret)),
		hex.EncodeToString([]byte(secret)),
		url.QueryEscape(secret),
		url.PathEscape(secret),
	}
	out := make([]string, 0, len(forms))
	seen := map[string]struct{}{}
	for _, form := range forms {
		if len(form) < 8 {
			continue
		}
		if _, ok := seen[form]; ok {
			continue
		}
		seen[form] = struct{}{}
		out = append(out, form)
	}
	return out
}

func (s *qualificationScanner) scan(stage string) (*qualificationScanReport, error) {
	report := &qualificationScanReport{Stage: stage}
	if len(s.roots) == 0 {
		report.Unreadable = append(report.Unreadable, "no writable roots were declared")
		return report, errors.New("qualification scan has no roots")
	}
	for _, root := range s.roots {
		report.Roots = append(report.Roots, root.Kind+":"+root.Path)
		info, err := os.Lstat(root.Path)
		if err != nil {
			report.Unreadable = append(report.Unreadable, root.Kind+":"+root.Path)
			continue
		}
		if !info.IsDir() {
			report.Unreadable = append(report.Unreadable, root.Kind+":"+root.Path+" is not a directory")
			continue
		}
		rootAbs, err := filepath.Abs(root.Path)
		if err != nil {
			report.Unreadable = append(report.Unreadable, root.Kind+":"+root.Path)
			continue
		}
		walkErr := filepath.WalkDir(rootAbs, func(path string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				if errors.Is(walkErr, fs.ErrNotExist) {
					// A native process may retire a temporary staging path
					// while the audit walks it. The path is gone, not
					// unauditable.
					return nil
				}
				report.Unreadable = append(report.Unreadable, sanitizedScanPath(rootAbs, path))
				if entry != nil && entry.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if entry.IsDir() {
				s.scanName(report, root, rootAbs, path, entry.Name())
				return nil
			}
			info, err := entry.Info()
			if err != nil {
				report.Unreadable = append(report.Unreadable, sanitizedScanPath(rootAbs, path))
				return nil
			}
			s.scanName(report, root, rootAbs, path, entry.Name())
			if info.Mode()&os.ModeSymlink != 0 {
				report.Symlinks++
				resolved, err := filepath.EvalSymlinks(path)
				if err != nil {
					report.Unreadable = append(report.Unreadable, sanitizedScanPath(rootAbs, path)+" (broken symlink)")
					return nil
				}
				resolvedInfo, err := os.Stat(resolved)
				if err != nil || !resolvedInfo.Mode().IsRegular() {
					report.Unreadable = append(report.Unreadable, sanitizedScanPath(rootAbs, path)+" (unreadable symlink target)")
					return nil
				}
				data, err := os.ReadFile(resolved)
				if err != nil {
					report.Unreadable = append(report.Unreadable, sanitizedScanPath(rootAbs, path)+" (symlink target unreadable)")
					return nil
				}
				s.scanBytes(report, root, rootAbs, path, data)
				if isSQLiteBytes(data) {
					report.SQLiteFiles++
					s.scanSQLite(report, root, rootAbs, resolved)
				}
				return nil
			}
			if !info.Mode().IsRegular() {
				return nil
			}
			report.Files++
			data, readErr := os.ReadFile(path)
			if readErr != nil {
				report.Unreadable = append(report.Unreadable, sanitizedScanPath(rootAbs, path))
				return nil
			}
			report.Bytes += int64(len(data))
			s.scanBytes(report, root, rootAbs, path, data)
			if isSQLiteBytes(data) {
				report.SQLiteFiles++
				s.scanSQLite(report, root, rootAbs, path)
			}
			return nil
		})
		if walkErr != nil {
			report.Unreadable = append(report.Unreadable, root.Kind+":"+root.Path)
		}
	}
	sort.Slice(report.Matches, func(i, j int) bool {
		if report.Matches[i].Path == report.Matches[j].Path {
			return report.Matches[i].Finding < report.Matches[j].Finding
		}
		return report.Matches[i].Path < report.Matches[j].Path
	})
	if !report.Complete() {
		return report, fmt.Errorf("qualification audit is incomplete: %s", report.Summary())
	}
	return report, nil
}

func sanitizedScanPath(root, path string) string {
	relative, err := filepath.Rel(root, path)
	if err != nil || strings.HasPrefix(relative, "..") {
		return "<outside-root>"
	}
	return filepath.Base(root) + "/" + filepath.ToSlash(relative)
}

func (s *qualificationScanner) scanName(report *qualificationScanReport, root qualificationScanRoot, rootAbs, path, name string) {
	if !s.scanPaths {
		return
	}
	for _, secret := range s.secrets {
		for _, form := range s.encodedForms(secret) {
			if strings.Contains(name, form) {
				report.Matches = append(report.Matches, qualificationScanMatch{
					Kind: root.Kind, Root: root.Path, Path: sanitizedScanPath(rootAbs, path),
					Finding: "path-name",
				})
				return
			}
		}
	}
}

func (s *qualificationScanner) scanBytes(report *qualificationScanReport, root qualificationScanRoot, rootAbs, path string, data []byte) {
	for _, secret := range s.secrets {
		for _, form := range s.encodedForms(secret) {
			if bytes.Contains(data, []byte(form)) {
				report.Matches = append(report.Matches, qualificationScanMatch{
					Kind: root.Kind, Root: root.Path, Path: sanitizedScanPath(rootAbs, path),
					Finding: "file-content",
				})
				break
			}
		}
	}
}

func isSQLiteBytes(data []byte) bool {
	return len(data) >= 16 && bytes.HasPrefix(data, []byte("SQLite format 3\x00"))
}

// scanSQLite copies the database and its live sidecar files into isolated
// storage before reading table values. The copy avoids holding locks on the
// process that owns the store and lets the scan include a live WAL.
func (s *qualificationScanner) scanSQLite(report *qualificationScanReport, root qualificationScanRoot, rootAbs, path string) {
	dir, err := os.MkdirTemp("", "kandev-qualification-sqlite-")
	if err != nil {
		report.Unreadable = append(report.Unreadable, sanitizedScanPath(rootAbs, path)+" (sqlite snapshot directory)")
		return
	}
	defer func() { _ = os.RemoveAll(dir) }()
	target := filepath.Join(dir, "snapshot.db")
	for source, destination := range map[string]string{
		path: target, path + "-wal": target + "-wal", path + "-shm": target + "-shm", path + "-journal": target + "-journal",
	} {
		data, readErr := os.ReadFile(source)
		if readErr != nil {
			if os.IsNotExist(readErr) {
				continue
			}
			report.Unreadable = append(report.Unreadable, sanitizedScanPath(rootAbs, source)+" (sqlite sidecar unreadable)")
			return
		}
		if writeErr := os.WriteFile(destination, data, 0o600); writeErr != nil {
			report.Unreadable = append(report.Unreadable, sanitizedScanPath(rootAbs, source)+" (sqlite snapshot unwritable)")
			return
		}
	}
	dsn := "file:" + filepath.ToSlash(target) + "?mode=ro&_busy_timeout=1000"
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		report.Unreadable = append(report.Unreadable, sanitizedScanPath(rootAbs, path)+" (sqlite open)")
		return
	}
	defer func() { _ = db.Close() }()
	rows, err := db.Query(`SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%'`)
	if err != nil {
		report.Unreadable = append(report.Unreadable, sanitizedScanPath(rootAbs, path)+" (sqlite read)")
		return
	}
	var tables []string
	for rows.Next() {
		var name string
		if scanErr := rows.Scan(&name); scanErr != nil {
			report.Unreadable = append(report.Unreadable, sanitizedScanPath(rootAbs, path)+" (sqlite table list read)")
			_ = rows.Close()
			return
		}
		tables = append(tables, name)
	}
	if err := rows.Err(); err != nil {
		report.Unreadable = append(report.Unreadable, sanitizedScanPath(rootAbs, path)+" (sqlite table list iteration)")
		_ = rows.Close()
		return
	}
	_ = rows.Close()
	for _, table := range tables {
		s.scanSQLiteTable(report, root, rootAbs, path, db, table)
	}
}

func (s *qualificationScanner) scanSQLiteTable(
	report *qualificationScanReport,
	root qualificationScanRoot,
	rootAbs, path string,
	db *sql.DB,
	table string,
) {
	columns, err := db.Query(`PRAGMA table_info("` + strings.ReplaceAll(table, `"`, `""`) + `")`)
	if err != nil {
		report.Unreadable = append(report.Unreadable, sanitizedScanPath(rootAbs, path)+" (sqlite table schema unreadable)")
		return
	}
	var names []string
	for columns.Next() {
		var cid int
		var name, columnType string
		var notNull, primaryKey int
		var defaultValue any
		if scanErr := columns.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); scanErr != nil {
			report.Unreadable = append(report.Unreadable, sanitizedScanPath(rootAbs, path)+" (sqlite column read)")
			_ = columns.Close()
			return
		}
		names = append(names, name)
	}
	if err := columns.Err(); err != nil {
		report.Unreadable = append(report.Unreadable, sanitizedScanPath(rootAbs, path)+" (sqlite column iteration)")
		_ = columns.Close()
		return
	}
	_ = columns.Close()
	if len(names) == 0 {
		return
	}
	quoted := make([]string, len(names))
	for index, name := range names {
		quoted[index] = `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
	}
	query := `SELECT ` + strings.Join(quoted, ", ") + ` FROM "` + strings.ReplaceAll(table, `"`, `""`) + `"`
	values, err := db.Query(query)
	if err != nil {
		report.Unreadable = append(report.Unreadable, sanitizedScanPath(rootAbs, path)+" (sqlite table unreadable)")
		return
	}
	defer func() { _ = values.Close() }()
	scanTargets := make([]any, len(names))
	pointers := make([]any, len(names))
	for index := range scanTargets {
		pointers[index] = &scanTargets[index]
	}
	for values.Next() {
		if scanErr := values.Scan(pointers...); scanErr != nil {
			report.Unreadable = append(report.Unreadable, sanitizedScanPath(rootAbs, path)+" (sqlite row read)")
			return
		}
		for _, value := range scanTargets {
			var data []byte
			switch typed := value.(type) {
			case string:
				data = []byte(typed)
			case []byte:
				data = typed
			default:
				continue
			}
			for _, secret := range s.secrets {
				for _, form := range s.encodedForms(secret) {
					if bytes.Contains(data, []byte(form)) {
						report.Matches = append(report.Matches, qualificationScanMatch{
							Kind: root.Kind, Root: root.Path, Path: sanitizedScanPath(rootAbs, path),
							Finding: "sqlite-value", SQLiteTable: table,
						})
						return
					}
				}
			}
		}
	}
	if err := values.Err(); err != nil {
		report.Unreadable = append(report.Unreadable, sanitizedScanPath(rootAbs, path)+" (sqlite row iteration)")
	}
}

// requireCleanQualificationScan fails when the scan found a credential or
// could not account for every declared root.
func requireCleanQualificationScan(t *testing.T, report *qualificationScanReport) {
	t.Helper()
	if report == nil {
		t.Fatal("qualification scan did not run")
	}
	if len(report.Matches) > 0 {
		t.Fatalf("credential material was written to a qualification root (%s): %s", report.Summary(), report.Matches[0].Path)
	}
	if !report.Complete() {
		t.Fatalf("qualification audit was incomplete (%s)", report.Summary())
	}
}

// TestLLMProxyQualificationScanner covers the scanner leak controls without a
// vendor runtime. A seeded leak must fail; a clean root must pass.
func TestLLMProxyQualificationScanner(t *testing.T) {
	const secret = "sk-qualification-scanner-secret-4f8a1c"
	root := t.TempDir()
	clean := filepath.Join(root, "clean")
	nested := filepath.Join(root, "clean", ".config", "auth")
	if err := os.MkdirAll(nested, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nested, "session.json"), []byte(`{"status":"clean"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	scanner := newQualificationScanner([]qualificationScanRoot{{Kind: "home", Path: clean}}, []string{secret})
	report, err := scanner.scan("clean")
	if err != nil {
		t.Fatalf("scan clean root: %v", err)
	}
	requireCleanQualificationScan(t, report)

	leakFile := filepath.Join(root, "leak")
	if err := os.MkdirAll(leakFile, 0o700); err != nil {
		t.Fatal(err)
	}
	encoded := base64.StdEncoding.EncodeToString([]byte(secret))
	if err := os.WriteFile(filepath.Join(leakFile, "nested-profile.json"), []byte(`{"token":"`+encoded+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	leakScanner := newQualificationScanner([]qualificationScanRoot{{Kind: "home", Path: leakFile}}, []string{secret})
	leakReport, err := leakScanner.scan("seeded-leak")
	if err != nil {
		t.Fatalf("scan seeded leak: %v", err)
	}
	if len(leakReport.Matches) == 0 {
		t.Fatal("seeded encoded leak was not detected")
	}
	if leakReport.Complete() != true {
		t.Fatalf("seeded leak scan should otherwise be complete: %s", leakReport.Summary())
	}

	pathLeak := filepath.Join(root, "path-leak")
	if err := os.MkdirAll(filepath.Join(pathLeak, base64.RawURLEncoding.EncodeToString([]byte(secret))), 0o700); err != nil {
		t.Fatal(err)
	}
	pathReport, err := newQualificationScanner([]qualificationScanRoot{{Kind: "home", Path: pathLeak}}, []string{secret}).scan("path-leak")
	if err != nil {
		t.Fatalf("scan path leak: %v", err)
	}
	if len(pathReport.Matches) == 0 {
		t.Fatal("seeded encoded path leak was not detected")
	}

	symlinkRoot := filepath.Join(root, "symlink-leak")
	if err := os.MkdirAll(symlinkRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	cleanTarget := filepath.Join(symlinkRoot, "clean.json")
	if err := os.WriteFile(cleanTarget, []byte(`{"status":"clean"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(cleanTarget, filepath.Join(symlinkRoot, base64.RawURLEncoding.EncodeToString([]byte(secret))+".json")); err != nil {
		t.Fatal(err)
	}
	symlinkReport, err := newQualificationScanner([]qualificationScanRoot{{Kind: "home", Path: symlinkRoot}}, []string{secret}).scan("symlink-name-leak")
	if err != nil {
		t.Fatalf("scan symlink name leak: %v", err)
	}
	if len(symlinkReport.Matches) == 0 {
		t.Fatal("seeded encoded symlink-name leak was not detected")
	}

	missing := filepath.Join(root, "missing")
	missingReport, err := newQualificationScanner([]qualificationScanRoot{{Kind: "home", Path: missing}}, []string{secret}).scan("missing")
	if err == nil || missingReport.Complete() {
		t.Fatal("a missing writable root must make the audit incomplete")
	}
}

// TestLLMProxyQualificationScannerSQLite covers raw, WAL, and table-value
// detection so a native session store cannot hide a credential.
func TestLLMProxyQualificationScannerSQLite(t *testing.T) {
	const secret = "sk-qualification-sqlite-secret-92b7e1"
	root := t.TempDir()
	databasePath := filepath.Join(root, "state.db")
	db, err := sql.Open("sqlite3", "file:"+filepath.ToSlash(databasePath)+"?_journal_mode=WAL")
	if err != nil {
		t.Fatalf("open sqlite fixture: %v", err)
	}
	if _, err := db.Exec(`CREATE TABLE sessions (id TEXT PRIMARY KEY, payload TEXT)`); err != nil {
		t.Fatalf("create sqlite fixture table: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO sessions (id, payload) VALUES (?, ?)`, "one", `{"status":"clean"}`); err != nil {
		t.Fatalf("insert clean sqlite row: %v", err)
	}
	if _, err := db.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		t.Fatalf("checkpoint clean sqlite fixture: %v", err)
	}
	cleanReport, err := newQualificationScanner([]qualificationScanRoot{{Kind: "state", Path: root}}, []string{secret}).scan("sqlite-clean")
	if err != nil {
		t.Fatalf("scan clean sqlite fixture: %v", err)
	}
	requireCleanQualificationScan(t, cleanReport)
	if cleanReport.SQLiteFiles == 0 {
		t.Fatal("scanner did not recognize the SQLite fixture")
	}
	if _, err := db.Exec(`INSERT INTO sessions (id, payload) VALUES (?, ?)`, "two", `{"token":"`+secret+`"}`); err != nil {
		t.Fatalf("insert leaking sqlite row: %v", err)
	}
	// Do not checkpoint: the value must be found in the live WAL or the table.
	leakReport, err := newQualificationScanner([]qualificationScanRoot{{Kind: "state", Path: root}}, []string{secret}).scan("sqlite-leak")
	if err != nil {
		t.Fatalf("scan leaking sqlite fixture: %v", err)
	}
	if len(leakReport.Matches) == 0 {
		t.Fatal("SQLite/WAL credential leak was not detected")
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close sqlite fixture: %v", err)
	}
}

// assertQualificationScannerLeakControl proves the audit detects the actual
// generation nonce when a native metadata store would persist it.
func assertQualificationScannerLeakControl(t *testing.T, nonce string) {
	t.Helper()
	root := t.TempDir()
	authDir := filepath.Join(root, ".codex")
	if err := os.MkdirAll(authDir, 0o700); err != nil {
		t.Fatal(err)
	}
	encoded := base64.StdEncoding.EncodeToString([]byte(nonce))
	if err := os.WriteFile(filepath.Join(authDir, "auth.json"), []byte(`{"token":"`+encoded+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	report, err := newQualificationScanner([]qualificationScanRoot{{Kind: "control", Path: root}}, []string{nonce}).scan("nonce-control")
	if err != nil {
		t.Fatalf("scan nonce leak control: %v", err)
	}
	if len(report.Matches) == 0 {
		t.Fatal("seeded nonce leak control was not detected")
	}
}

// TestLLMProxyQualificationScannerRejectsUnauditableStore proves a broken or
// unreadable native store cannot pass as a complete audit.
func TestLLMProxyQualificationScannerRejectsUnauditableStore(t *testing.T) {
	const secret = "sk-qualification-unauditable-secret-7d1e"
	root := t.TempDir()
	if err := os.Symlink(filepath.Join(root, "missing-target"), filepath.Join(root, "native-auth")); err != nil {
		t.Skipf("symlinks are unavailable: %v", err)
	}
	report, err := newQualificationScanner([]qualificationScanRoot{{Kind: "state", Path: root}}, []string{secret}).scan("unauditable")
	if err == nil || report.Complete() {
		t.Fatalf("broken native store passed the audit: %s", report.Summary())
	}
	if report.Symlinks != 1 {
		t.Fatalf("symlink count = %d, want 1", report.Symlinks)
	}
}

// TestLLMProxyQualificationScannerDeliveryJournal covers the durable delivery
// store alongside native SQLite databases.
func TestLLMProxyQualificationScannerDeliveryJournal(t *testing.T) {
	const secret = "sk-qualification-journal-secret-2b9f"
	root := t.TempDir()
	path := filepath.Join(root, "delivery.bbolt")
	delivery, err := journal.Open(journal.Config{Path: path})
	if err != nil {
		t.Fatalf("open delivery journal fixture: %v", err)
	}
	_, err = delivery.Append(context.Background(), journal.Event{
		SessionID: "session", IncarnationID: "incarnation", HarnessGeneration: 1,
		StreamID: "stream", Sequence: 1, Type: "message_chunk",
		Payload: []byte(`{"text":"` + secret + `"}`), CreatedAt: time.Now(),
	})
	if err != nil {
		t.Fatalf("append delivery journal fixture: %v", err)
	}
	if err := delivery.Close(); err != nil {
		t.Fatalf("close delivery journal fixture: %v", err)
	}
	report, err := newQualificationScanner([]qualificationScanRoot{{Kind: "delivery", Path: root}}, []string{secret}).scan("delivery-journal")
	if err != nil {
		t.Fatalf("scan delivery journal fixture: %v", err)
	}
	if len(report.Matches) == 0 {
		t.Fatal("delivery journal credential leak was not detected")
	}
}

// TestLLMProxyQualificationScannerNestedMCPAuth covers native MCP auth stores
// below a relocated home, not only top-level provider files.
func TestLLMProxyQualificationScannerNestedMCPAuth(t *testing.T) {
	const secret = "sk-qualification-mcp-auth-5c3d"
	root := t.TempDir()
	nested := filepath.Join(root, ".claude", "mcp", "auth")
	if err := os.MkdirAll(nested, 0o700); err != nil {
		t.Fatal(err)
	}
	encoded := base64.RawURLEncoding.EncodeToString([]byte(secret))
	if err := os.WriteFile(filepath.Join(nested, "server.json"), []byte(`{"token":"`+encoded+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	report, err := newQualificationScanner([]qualificationScanRoot{{Kind: "home", Path: root}}, []string{secret}).scan("nested-mcp-auth")
	if err != nil {
		t.Fatalf("scan nested MCP auth store: %v", err)
	}
	if len(report.Matches) == 0 {
		t.Fatal("nested MCP auth credential was not detected")
	}
}

// TestLLMProxyQualificationScannerRejectsCorruptSQLite covers a damaged
// native database that cannot be fully read.
func TestLLMProxyQualificationScannerRejectsCorruptSQLite(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "state.db")
	data := append([]byte("SQLite format 3\x00"), bytes.Repeat([]byte{0x7f}, 256)...)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	report, err := newQualificationScanner([]qualificationScanRoot{{Kind: "state", Path: root}}, []string{"sk-unused-control"}).scan("corrupt-sqlite")
	if err == nil || report.Complete() {
		t.Fatalf("corrupt SQLite store passed the audit: %s", report.Summary())
	}
}

// TestLLMProxyQualificationWriteConfinement proves absolute temp paths used
// by a CLI remain inside the audited case root under the runner's mount
// namespace.
func TestLLMProxyQualificationWriteConfinement(t *testing.T) {
	if os.Getenv("KANDEV_QUALIFY_CONFINED_WRITE") != "1" {
		t.Skip("write confinement is only exercised by the isolated runner")
	}
	root := filepath.Join(os.Getenv(qualifyRootEnv), "tmp")
	name := "kandev-confinement-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	for _, directory := range []string{"/tmp", "/var/tmp", "/dev/shm"} {
		if _, err := os.Stat(directory); err != nil {
			continue
		}
		target := filepath.Join(directory, name)
		if err := os.WriteFile(target, []byte("confined"), 0o600); err != nil {
			t.Fatalf("write through %s: %v", directory, err)
		}
		if _, err := os.Stat(filepath.Join(root, name)); err != nil {
			t.Fatalf("%s write escaped the audited root: %v", directory, err)
		}
	}
}
