package acp

import (
	"sort"
	"strings"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

const codexOperationNew = "new"

func enrichCodexPayload(payload *streams.NormalizedPayload, frame EnrichFrame) {
	switch payload.Kind() {
	case streams.ToolKindReadFile:
		enrichCodexRead(payload.ReadFile(), frame)
	case streams.ToolKindCodeSearch:
		enrichCodexSearch(payload.CodeSearch(), frame)
	case streams.ToolKindModifyFile:
		enrichCodexModify(payload.ModifyFile(), frame)
	}
}

func enrichCodexRead(rf *streams.ReadFilePayload, frame EnrichFrame) {
	if rf == nil {
		return
	}
	fillIfEmpty(&rf.FilePath, firstStructuredPath(frame.RawInput, frame.Supplemental))
	fillIfEmpty(&rf.FilePath, codexParsedCmdPath(frame.RawInput))
	fillIfEmpty(&rf.FilePath, codexReadTitleHint(frame.Title))
}

func enrichCodexSearch(cs *streams.CodeSearchPayload, frame EnrichFrame) {
	if cs == nil {
		return
	}
	query, path, glob := codexParsedCmdSearchDetails(frame.RawInput)
	cs.SetStructuredQuery(query)
	cs.SetStructuredPath(path)
	cs.SetStructuredGlob(glob)
	if frame.Title != "" {
		titleQuery, titlePath := codexSearchTitleHints(frame.Title)
		cs.SetQueryHint(titleQuery)
		cs.SetPathHint(titlePath)
	}
}

func codexParsedCmdPath(rawInput map[string]any) string {
	for _, cmd := range codexParsedCommands(rawInput) {
		if path, _ := cmd["path"].(string); path != "" {
			return path
		}
	}
	return ""
}

func codexParsedCmdSearch(rawInput map[string]any) (query, path string) {
	query, path, _ = codexParsedCmdSearchDetails(rawInput)
	return query, path
}

func codexParsedCmdSearchDetails(rawInput map[string]any) (query, path, glob string) {
	for _, cmd := range codexParsedCommands(rawInput) {
		cmdType, _ := cmd["type"].(string)
		if cmdType != toolKindSearch && cmdType != toolKindGrep {
			continue
		}
		q, _ := cmd["query"].(string)
		p, _ := cmd["path"].(string)
		g := stringFromMap(cmd, "include", "glob", "glob_pattern")
		if q != "" || p != "" || g != "" {
			return q, p, g
		}
	}
	return "", "", ""
}

func codexParsedCommands(rawInput map[string]any) []map[string]any {
	if rawInput == nil {
		return nil
	}
	items, ok := rawInput["parsed_cmd"].([]any)
	if !ok {
		return nil
	}
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		cmd, ok := item.(map[string]any)
		if ok {
			out = append(out, cmd)
		}
	}
	return out
}

// codexReadTitleHint parses codex-acp shell read titles — codex-specific, not ACP.
func codexReadTitleHint(title string) string {
	if !strings.HasPrefix(title, "Read ") {
		return ""
	}
	target := strings.TrimSpace(strings.TrimPrefix(title, "Read "))
	if target != "" && !isGenericPathLabel(target) {
		return target
	}
	return ""
}

func isGenericPathLabel(target string) bool {
	switch strings.ToLower(strings.TrimSpace(target)) {
	case genericLabelFile, readTypeDirectory, genericLabelFolder:
		return true
	default:
		return false
	}
}

// codexSearchTitleHints parses codex-acp shell titles — codex-specific, not ACP.
func codexSearchTitleHints(title string) (query, path string) {
	if rest, found := strings.CutPrefix(title, "Search for "); found {
		return codexQuotedSearchTitleHints(rest)
	}
	switch {
	case strings.HasPrefix(title, "Search "):
		rest := strings.TrimPrefix(title, "Search ")
		if strings.HasPrefix(rest, "'") || strings.HasPrefix(rest, "\"") {
			return codexQuotedSearchTitleHints(rest)
		}
		if strings.ContainsAny(rest, "'\"") {
			return "", ""
		}
		if idx := strings.LastIndex(rest, " in "); idx >= 0 {
			return strings.TrimSpace(rest[:idx]), strings.TrimSpace(rest[idx+4:])
		}
		return strings.TrimSpace(rest), ""
	case strings.HasPrefix(title, "List "):
		return "", strings.TrimSpace(strings.TrimPrefix(title, "List "))
	default:
		return "", ""
	}
}

func codexQuotedSearchTitleHints(rest string) (query, path string) {
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return "", ""
	}
	quote := rest[0]
	if quote != '\'' && quote != '"' {
		return "", ""
	}
	closing := strings.IndexByte(rest[1:], quote)
	if closing < 0 {
		return "", ""
	}
	closing++
	query = rest[1:closing]
	if query == "" {
		return "", ""
	}
	remainder := rest[closing+1:]
	if !strings.HasPrefix(remainder, " in ") {
		return "", ""
	}
	path = strings.TrimSpace(strings.TrimPrefix(remainder, " in "))
	if path == "" || strings.ContainsAny(path, "'\"") {
		return "", ""
	}
	return query, path
}

// codexCanonicalChange picks the lexicographically first path with a unified_diff.
func codexCanonicalChange(changes map[string]any) (path, diff string) {
	paths := make([]string, 0, len(changes))
	for p := range changes {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		change, ok := changes[p].(map[string]any)
		if !ok {
			continue
		}
		d := codexChangeDiff(change)
		if d != "" {
			return p, d
		}
	}
	if len(paths) > 0 {
		return paths[0], ""
	}
	return "", ""
}

func codexChangeDiff(change map[string]any) string {
	diff, _ := stringField(change, "unified_diff", "unifiedDiff", "diff", "patch")
	return diff
}

func codexDiffOperation(diff string) (streams.MutationType, string) {
	var operation streams.MutationType
	var renameTo string
	for _, line := range strings.Split(strings.ReplaceAll(diff, "\r\n", "\n"), "\n") {
		switch {
		case strings.HasPrefix(line, "rename from "):
			operation = streams.MutationRename
		case strings.HasPrefix(line, "rename to "):
			operation = streams.MutationRename
			renameTo = strings.TrimSpace(strings.TrimPrefix(line, "rename to "))
		case strings.HasPrefix(line, "new file mode "),
			strings.HasPrefix(line, "--- /dev/null"):
			if operation == "" {
				operation = streams.MutationCreate
			}
		case strings.HasPrefix(line, "deleted file mode "),
			strings.HasPrefix(line, "+++ /dev/null"):
			operation = streams.MutationDelete
		case strings.HasPrefix(line, "@@ -0,0 "):
			if operation == "" {
				operation = streams.MutationCreate
			}
		case strings.HasPrefix(line, "@@"):
			fields := strings.Fields(line)
			if len(fields) >= 3 && strings.HasPrefix(fields[2], "+0,0") {
				operation = streams.MutationDelete
			}
		}
	}
	return operation, renameTo
}

func codexExplicitOperation(change map[string]any) streams.MutationType {
	raw := strings.ToLower(strings.TrimSpace(stringFromMap(change, "operation", "type", "kind", "change_type")))
	switch raw {
	case "add", "create", "created", codexOperationNew:
		return streams.MutationCreate
	case "delete", "remove", "deleted", "removed":
		return streams.MutationDelete
	case "rename", "move", "moved", "renamed":
		return streams.MutationRename
	case "update", "edit", "modify", "modified", "change", "changed", "patch":
		return streams.MutationPatch
	default:
		return ""
	}
}

func codexChangeMutation(sourcePath string, change map[string]any) (streams.FileMutation, string, bool) {
	if change == nil {
		return streams.FileMutation{}, "", false
	}
	diff := codexChangeDiff(change)
	detected, renameTo := codexDiffOperation(diff)
	operation := codexExplicitOperation(change)
	if operation == "" {
		operation = detected
	}
	source := sourcePath
	if oldPath := stringFromMap(change, "old_path", "oldPath", "from"); oldPath != "" {
		source = oldPath
	}
	newPath := stringFromMap(change, "new_path", "newPath", "to", "destination", "renamed_to")
	if newPath == "" {
		newPath = renameTo
	}
	if newPath == "" && operation == streams.MutationRename && source != sourcePath {
		newPath = sourcePath
	}
	if operation == "" {
		operation = streams.MutationPatch
	}
	if operation == streams.MutationRename && newPath == "" {
		return streams.FileMutation{}, source, true
	}
	mutation := streams.FileMutation{Type: operation, FilePath: source, NewPath: newPath}
	applyCodexDiff(&mutation, operation, diff)
	applyCodexCounts(&mutation, change, diff)
	return mutation, source, false
}

func applyCodexDiff(mutation *streams.FileMutation, operation streams.MutationType, diff string) {
	if diff == "" {
		return
	}
	mutation.SetDiff(diff, streams.ProviderDiffQuality(diff))
	if operation == streams.MutationCreate {
		setCodexAddedFileContent(mutation, diff)
	}
}

func setCodexAddedFileContent(mutation *streams.FileMutation, diff string) {
	content, ok := streams.CompleteAddedFileContent(diff)
	if !ok {
		return
	}
	mutation.Content = content
	count := streams.CountContentLines(content)
	mutation.LineCount = &count
}

func applyCodexCounts(mutation *streams.FileMutation, change map[string]any, diff string) {
	if additions, okAdd := nonNegativeIntField(change, "additions", "added_lines"); okAdd {
		if deletions, okDel := nonNegativeIntField(change, "deletions", "deleted_lines", "removed_lines"); okDel {
			mutation.SetCounts(additions, deletions)
		}
		return
	}
	if mutation.DiffQuality() != streams.DiffQualityConfirmed {
		return
	}
	if additions, deletions, ok := streams.CountDiffLines(diff); ok {
		mutation.SetCounts(additions, deletions)
	}
}

func codexChangeGroups(changes map[string]any) ([]streams.FileMutationGroup, bool) {
	paths := make([]string, 0, len(changes))
	for path := range changes {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	order := make([]string, 0, len(paths))
	grouped := make(map[string][]streams.FileMutation, len(paths))
	ambiguous := false
	for _, path := range paths {
		change, ok := changes[path].(map[string]any)
		if !ok {
			ambiguous = true
			continue
		}
		mutation, source, omitted := codexChangeMutation(path, change)
		if omitted {
			ambiguous = true
			continue
		}
		if _, seen := grouped[source]; !seen {
			order = append(order, source)
		}
		grouped[source] = append(grouped[source], mutation)
	}
	groups := make([]streams.FileMutationGroup, 0, len(order))
	for _, source := range order {
		mutations := grouped[source]
		if len(mutations) > 1 {
			for index := range mutations {
				mutations[index].ClearTotals()
			}
		}
		groups = append(groups, streams.FileMutationGroup{Path: source, Mutations: mutations})
	}
	return groups, ambiguous
}

func enrichCodexModify(mf *streams.ModifyFilePayload, frame EnrichFrame) {
	if mf == nil {
		return
	}
	fillIfEmpty(&mf.FilePath, firstStructuredPath(frame.RawInput, frame.Supplemental))
	if frame.RawInput == nil {
		return
	}
	changes, ok := frame.RawInput["changes"].(map[string]any)
	if !ok || len(changes) == 0 {
		return
	}
	groups, ambiguous := codexChangeGroups(changes)
	if ambiguous {
		mf.Omitted = true
	}
	if len(groups) > 0 {
		streams.ApplyModifyFileSnapshot(mf, groups)
	}
}
