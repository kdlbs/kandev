package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	analyticssqlite "github.com/kandev/kandev/internal/analytics/repository/sqlite"
	"github.com/kandev/kandev/internal/costs/reconcile"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: usage-reconcile <audit|repair|undo> [flags]")
	}
	command := args[0]
	fs := flag.NewFlagSet("usage-reconcile "+command, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	db := fs.String("db", "", "explicit SQLite database path or PostgreSQL DSN")
	workspace := fs.String("workspace", "", "explicit authorized workspace scope")
	task := fs.String("task", "", "optional task scope")
	evidence := fs.String("evidence", "", "allow-listed evidence manifest path")
	cursor := fs.String("cursor", "", "opaque continuation cursor")
	limit := fs.Int("limit", 100, "maximum rows visited per page")
	maxBytes := fs.Int("max-bytes", 1<<20, "maximum bytes visited per page")
	dryRun := fs.Bool("dry-run", false, "read-only review without writes")
	apply := fs.String("apply", "", "reviewed digest to apply")
	backup := fs.String("backup", "", "verified pre-change backup path")
	receipt := fs.String("receipt", "", "correction receipt ID for undo")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	opts := reconcile.Options{
		DBPath: *db, WorkspaceID: *workspace, TaskID: *task, EvidencePath: *evidence,
		Cursor: *cursor, Limit: *limit, MaxBytes: *maxBytes, DryRun: *dryRun,
		ApplyDigest: *apply, BackupPath: *backup, ReceiptID: *receipt,
		Now: time.Now, RetainedCorrection: analyticssqlite.ApplyReviewedNativeCorrectionTx,
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var (
		report *reconcile.Report
		err    error
	)
	switch command {
	case "audit":
		opts.DryRun = true
		report, err = reconcile.RunAudit(ctx, opts, false)
	case "repair":
		report, err = reconcile.RunRepair(ctx, opts)
	case "undo":
		report, err = reconcile.RunUndo(ctx, opts)
	default:
		return fmt.Errorf("unknown command %q", command)
	}
	if report != nil {
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		_ = encoder.Encode(report)
	}
	return err
}
