package sqlite

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
)

// closedStatusWrite matches an UPDATE of tasks whose SET list assigns state or
// archived_at. The SET list ends at the first WHERE.
var closedStatusWrite = regexp.MustCompile(`(?is)UPDATE\s+tasks(?:\s+AS\s+\w+)?\s+SET\s+(.*?)(?:\bWHERE\b|$)`)
var closedStatusColumn = regexp.MustCompile(`(?i)(^|[\s,(])(state|archived_at)\s*=`)

// registeredClosureMutators maps each function holding such a statement to the
// function that brackets it with trackTaskClosureTx.
var registeredClosureMutators = map[string]string{
	"ArchiveAgentProjectWorkerIfCurrent":         "ArchiveAgentProjectWorkerIfCurrent",
	"ArchiveTask":                                "ArchiveTask",
	"ArchiveTaskExact":                           "ArchiveTaskExact",
	"ArchiveTaskIfAutoArchiveEligible":           "ArchiveTaskIfAutoArchiveEligible",
	"promoteQueuedTaskIfWorkflowStepHasCapacity": "promoteQueuedTaskIfWorkflowStepHasCapacity",
	"RestoreTaskMessageRollbackIfSessionState":   "RestoreTaskMessageRollbackIfSessionState",
	"UpdateTaskIfWorkflowStepHasCapacity":        "UpdateTaskIfWorkflowStepHasCapacity",
	"UpdateTaskStateIfCurrentEntry":              "UpdateTaskStateIfCurrentEntry",
	"UpdateTaskStateIfCurrentIn":                 "UpdateTaskStateIfCurrentIn",
	"archiveTaskRowInTx":                         "archiveTaskRowInTx",
	"buildTaskUpdateQuery":                       "updateTaskTx",
	"commitTaskStateBatchMemberTx":               "commitTaskStateBatchMemberTx",
	"tryUpdateTaskStateIfNotArchived":            "tryUpdateTaskStateIfNotArchived",
	"tryUpdateTaskStateIfSessionState":           "tryUpdateTaskStateIfSessionState",
	"unarchiveTaskUpdate":                        "unarchiveTaskRowInTx",
	"updateHumanTaskState":                       "updateHumanTaskState",
	"updateTaskState":                            "updateTaskState",
	"updateTaskStateIfWorkflowStep":              "updateTaskStateIfWorkflowStep",
	"writeTaskStateCommit":                       "writeTaskStateCommit",
}

func TestTaskClosureWritersArePinned(t *testing.T) {
	root, err := findBackendSourceRoot(".")
	if err != nil {
		t.Fatalf("locate backend source root: %v", err)
	}
	var writers []string
	tracked := map[string]bool{}
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		for _, declaration := range file.Decls {
			function, ok := declaration.(*ast.FuncDecl)
			if !ok || function.Body == nil {
				continue
			}
			ast.Inspect(function.Body, func(node ast.Node) bool {
				switch value := node.(type) {
				case *ast.BasicLit:
					if value.Kind == token.STRING && writesClosedStatus(value.Value) {
						writers = append(writers, function.Name.Name)
					}
				case *ast.SelectorExpr:
					if value.Sel.Name == "trackTaskClosureTx" {
						tracked[function.Name.Name] = true
					}
				}
				return true
			})
		}
		return nil
	})
	if err != nil {
		t.Fatalf("scan backend source: %v", err)
	}
	sort.Strings(writers)
	writers = slices.Compact(writers)
	for _, writer := range writers {
		owner, registered := registeredClosureMutators[writer]
		if !registered {
			t.Errorf("%s writes tasks.state or tasks.archived_at: wire trackTaskClosureTx and register it", writer)
			continue
		}
		if !tracked[owner] {
			t.Errorf("%s does not call trackTaskClosureTx", owner)
		}
	}
	for writer := range registeredClosureMutators {
		if !slices.Contains(writers, writer) {
			t.Errorf("registered mutator %s no longer writes closed status", writer)
		}
	}
}

func writesClosedStatus(literal string) bool {
	match := closedStatusWrite.FindStringSubmatch(strings.Trim(literal, "`\""))
	return match != nil && closedStatusColumn.MatchString(match[1])
}
