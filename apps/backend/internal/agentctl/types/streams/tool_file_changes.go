package streams

import (
	"strconv"
	"strings"
)

// DiffQuality describes how strongly a mutation diff is supported by evidence.
// Higher values supersede lower ones when the same change is updated.
type DiffQuality uint8

const (
	DiffQualityUnknown DiffQuality = iota
	DiffQualityGenerated
	DiffQualitySnippet
	DiffQualityConfirmed
)

// FileMutationGroup is one exact source path and its ordered mutations in a
// provider content snapshot.
type FileMutationGroup struct {
	Path      string
	Mutations []FileMutation
}

func cloneIntPointer(src *int) *int {
	if src == nil {
		return nil
	}
	value := *src
	return &value
}

func cloneFileMutations(src []FileMutation) []FileMutation {
	if src == nil {
		return nil
	}
	clone := make([]FileMutation, len(src))
	for index := range src {
		clone[index] = src[index]
		clone[index].Additions = cloneIntPointer(src[index].Additions)
		clone[index].Deletions = cloneIntPointer(src[index].Deletions)
		clone[index].LineCount = cloneIntPointer(src[index].LineCount)
	}
	return clone
}

// DiffQuality returns the transient evidence quality of the mutation diff.
func (m *FileMutation) DiffQuality() DiffQuality {
	if m == nil {
		return DiffQualityUnknown
	}
	return m.diffQuality
}

// SetDiff assigns a diff and its evidence quality.
func (m *FileMutation) SetDiff(diff string, quality DiffQuality) {
	if m == nil {
		return
	}
	m.Diff = diff
	m.diffQuality = quality
}

// SetCounts assigns verified totals. Negative values are ignored.
func (m *FileMutation) SetCounts(additions, deletions int) {
	if m == nil || additions < 0 || deletions < 0 {
		return
	}
	m.Additions = cloneIntPointer(&additions)
	m.Deletions = cloneIntPointer(&deletions)
}

// ClearTotals removes all derived totals from the mutation.
func (m *FileMutation) ClearTotals() {
	if m == nil {
		return
	}
	m.Additions = nil
	m.Deletions = nil
	m.LineCount = nil
}

// WithholdTotals removes derived totals and records that later sparse merges
// must not reintroduce an earlier count pair as the group total.
func (m *FileMutation) WithholdTotals() {
	if m == nil {
		return
	}
	m.ClearTotals()
	m.totalsWithheld = true
}

// TotalsWithheld reports whether this mutation carries a withhold decision.
func (m *FileMutation) TotalsWithheld() bool {
	return m != nil && m.totalsWithheld
}

// ClearModifyFileTotals removes derived totals while keeping attempted scope.
func ClearModifyFileTotals(payload *ModifyFilePayload) {
	if payload == nil {
		return
	}
	for index := range payload.Mutations {
		payload.Mutations[index].ClearTotals()
	}
}

func intPointer(value int) *int {
	return &value
}

// ProviderDiffQuality classifies a provider supplied diff text without ranking
// by byte length. Only complete hunks with file headers count as confirmed.
func ProviderDiffQuality(diff string) DiffQuality {
	if strings.TrimSpace(diff) == "" {
		return DiffQualityUnknown
	}
	inspection, ok := inspectUnifiedDiff(diff)
	if ok && inspection.fileHeaders && inspection.additions+inspection.deletions > 0 {
		return DiffQualityConfirmed
	}
	return DiffQualitySnippet
}

type hunkBounds struct {
	oldStart, oldCount int
	newStart, newCount int
}

type diffHunkInspection struct {
	bounds                        hunkBounds
	additions, deletions, context int
}

type diffInspection struct {
	hunks                         []diffHunkInspection
	additions, deletions, context int
	fileHeaders                   bool
}

var diffSectionPrefixes = [...]string{
	"--- ", "+++ ", "diff --git ", "index ", "new file mode ",
	"deleted file mode ", "old mode ", "new mode ", "rename from ",
	"rename to ", "copy from ", "copy to ", "similarity index ",
	"dissimilarity index ", "Binary files ", "GIT binary patch",
}

func isDiffSectionLine(line string) bool {
	for _, prefix := range diffSectionPrefixes {
		if strings.HasPrefix(line, prefix) {
			return true
		}
	}
	return false
}

func splitDiffLines(diff string) []string {
	text := strings.TrimSuffix(strings.ReplaceAll(diff, "\r\n", "\n"), "\n")
	if text == "" {
		return nil
	}
	return strings.Split(text, "\n")
}

func inspectUnifiedDiff(diff string) (diffInspection, bool) {
	if strings.TrimSpace(diff) == "" {
		return diffInspection{}, false
	}
	lines := splitDiffLines(diff)
	result := diffInspection{fileHeaders: true}
	sawOldHeader, sawNewHeader := false, false
	foundHunk := false
	sectionKey := ""
	rangesBySection := make(map[string][]hunkBounds)
	for index := 0; index < len(lines); {
		line := lines[index]
		switch {
		case strings.HasPrefix(line, "diff --git "):
			sawOldHeader, sawNewHeader = false, false
			sectionKey = strings.TrimSpace(line)
			index++
		case strings.HasPrefix(line, "--- "):
			sawOldHeader = true
			if sectionKey == "" {
				sectionKey = strings.TrimSpace(line)
			}
			index++
		case strings.HasPrefix(line, "+++ "):
			sawNewHeader = true
			index++
		case strings.HasPrefix(line, "@@"):
			bounds, ok := parseHunkBounds(line)
			if !ok || hunkOverlapsAny(bounds, rangesBySection[sectionKey]) {
				return diffInspection{}, false
			}
			hunk, next, ok := inspectDiffHunk(lines, index+1, bounds)
			if !ok {
				return diffInspection{}, false
			}
			if !sawOldHeader || !sawNewHeader {
				result.fileHeaders = false
			}
			rangesBySection[sectionKey] = append(rangesBySection[sectionKey], bounds)
			result.hunks = append(result.hunks, hunk)
			result.additions += hunk.additions
			result.deletions += hunk.deletions
			result.context += hunk.context
			foundHunk = true
			index = next
		default:
			index++
		}
	}
	return result, foundHunk
}

func hunkOverlapsAny(bounds hunkBounds, ranges []hunkBounds) bool {
	for _, prior := range ranges {
		if bounds == prior ||
			spansOverlap(bounds.oldStart, bounds.oldCount, prior.oldStart, prior.oldCount) ||
			spansOverlap(bounds.newStart, bounds.newCount, prior.newStart, prior.newCount) {
			return true
		}
	}
	return false
}

func spansOverlap(startA, countA, startB, countB int) bool {
	if countA <= 0 || countB <= 0 {
		return false
	}
	if startA <= startB {
		return startB-startA < countA
	}
	return startA-startB < countB
}

func inspectDiffHunk(
	lines []string, start int, bounds hunkBounds,
) (diffHunkInspection, int, bool) {
	hunk := diffHunkInspection{bounds: bounds}
	oldSeen, newSeen := 0, 0
	index := start
	for index < len(lines) {
		line := lines[index]
		if strings.HasPrefix(line, "@@") {
			break
		}
		complete := oldSeen == bounds.oldCount && newSeen == bounds.newCount
		if line == "" {
			if !complete {
				return hunk, index, false
			}
			index++
			continue
		}
		if complete && isDiffSectionLine(line) {
			break
		}
		if strings.HasPrefix(line, "\\") {
			index++
			continue
		}
		oldDelta, newDelta, contextDelta, additionsDelta, deletionsDelta, ok := hunkLineDelta(line)
		if !ok || oldSeen+oldDelta > bounds.oldCount || newSeen+newDelta > bounds.newCount {
			return hunk, index, false
		}
		oldSeen += oldDelta
		newSeen += newDelta
		hunk.context += contextDelta
		hunk.additions += additionsDelta
		hunk.deletions += deletionsDelta
		index++
	}
	if oldSeen != bounds.oldCount || newSeen != bounds.newCount {
		return hunk, index, false
	}
	return hunk, index, true
}

func hunkLineDelta(line string) (oldDelta, newDelta, context, additions, deletions int, ok bool) {
	switch line[0] {
	case ' ':
		return 1, 1, 1, 0, 0, true
	case '-':
		return 1, 0, 0, 0, 1, true
	case '+':
		return 0, 1, 0, 1, 0, true
	default:
		return 0, 0, 0, 0, 0, false
	}
}

func parseHunkBounds(line string) (hunkBounds, bool) {
	if !strings.HasPrefix(line, "@@ ") {
		return hunkBounds{}, false
	}
	rest := line[3:]
	end := strings.Index(rest, " @@")
	if end < 0 {
		return hunkBounds{}, false
	}
	fields := strings.Fields(rest[:end])
	if len(fields) != 2 {
		return hunkBounds{}, false
	}
	oldStart, oldCount, ok := parseHunkRange(fields[0], '-')
	if !ok {
		return hunkBounds{}, false
	}
	newStart, newCount, ok := parseHunkRange(fields[1], '+')
	if !ok {
		return hunkBounds{}, false
	}
	return hunkBounds{
		oldStart: oldStart, oldCount: oldCount,
		newStart: newStart, newCount: newCount,
	}, true
}

func parseHunkRange(field string, sign byte) (start, count int, ok bool) {
	if len(field) < 2 || field[0] != sign {
		return 0, 0, false
	}
	parts := strings.SplitN(field[1:], ",", 2)
	start, err := strconv.Atoi(parts[0])
	if err != nil || start < 0 {
		return 0, 0, false
	}
	if len(parts) == 1 {
		count = 1
	} else {
		count, err = strconv.Atoi(parts[1])
		if err != nil || count < 0 {
			return 0, 0, false
		}
	}
	if start == 0 && count > 0 {
		return 0, 0, false
	}
	return start, count, true
}

// CompleteAddedFileContent returns a newly added file's complete content when
// its diff has one complete all-added hunk. Partial or truncated hunks return
// ok=false so callers never present a fragment as a full write.
func CompleteAddedFileContent(diff string) (content string, ok bool) {
	inspection, valid := inspectUnifiedDiff(diff)
	if !valid || len(inspection.hunks) != 1 {
		return "", false
	}
	hunk := inspection.hunks[0]
	if hunk.bounds.oldStart != 0 || hunk.bounds.oldCount != 0 ||
		hunk.bounds.newStart != 1 || hunk.deletions != 0 || hunk.context != 0 {
		return "", false
	}
	added, noNewline, ok := addedHunkLines(splitDiffLines(diff), hunk.additions)
	if !ok {
		return "", false
	}
	content = strings.Join(added, "\n")
	if !noNewline && len(added) > 0 {
		content += "\n"
	}
	return content, true
}

func addedHunkLines(lines []string, expected int) (added []string, noNewline, ok bool) {
	added = make([]string, 0, expected)
	inHunk := false
	for _, line := range lines {
		if strings.HasPrefix(line, "@@") {
			if inHunk {
				return nil, false, false
			}
			inHunk = true
			continue
		}
		if !inHunk || line == "" {
			continue
		}
		if strings.HasPrefix(line, "\\") {
			noNewline = true
			continue
		}
		if len(added) == expected {
			if isDiffSectionLine(line) {
				return added, noNewline, true
			}
			return nil, false, false
		}
		if !strings.HasPrefix(line, "+") {
			return nil, false, false
		}
		added = append(added, line[1:])
	}
	return added, noNewline, inHunk
}

// CountContentLines counts content lines, treating a final newline as a
// terminator rather than an extra line.
func CountContentLines(content string) int {
	if content == "" {
		return 0
	}
	normalized := strings.ReplaceAll(content, "\r\n", "\n")
	lines := strings.Count(normalized, "\n")
	if !strings.HasSuffix(normalized, "\n") {
		lines++
	}
	return lines
}

// CountDiffLines counts changed lines in complete unified diff hunks,
// excluding headers and context. It reports ok=false for missing, malformed
// or truncated hunks.
func CountDiffLines(diff string) (additions, deletions int, ok bool) {
	inspection, valid := inspectUnifiedDiff(diff)
	if !valid || inspection.additions+inspection.deletions == 0 {
		return 0, 0, false
	}
	return inspection.additions, inspection.deletions, true
}

// DiffContextLines counts unchanged context lines inside diff hunks.
func DiffContextLines(diff string) int {
	if diff == "" {
		return 0
	}
	normalized := strings.ReplaceAll(diff, "\r\n", "\n")
	inHunk := false
	context := 0
	for _, line := range strings.Split(normalized, "\n") {
		if strings.HasPrefix(line, "@@") {
			inHunk = true
			continue
		}
		if inHunk && strings.HasPrefix(line, " ") {
			context++
		}
	}
	return context
}

// diffChangedLines returns the removed and added lines inside hunks, ignoring
// context and headers. Two diffs with the same signature describe the same
// change even when one carries more surrounding context.
func diffChangedLines(diff string) string {
	if diff == "" {
		return ""
	}
	normalized := strings.ReplaceAll(diff, "\r\n", "\n")
	inHunk := false
	oldLine, newLine := 0, 0
	var changed strings.Builder
	for _, line := range strings.Split(normalized, "\n") {
		if strings.HasPrefix(line, "@@") {
			inHunk = true
			if bounds, ok := parseHunkBounds(line); ok {
				oldLine, newLine = bounds.oldStart, bounds.newStart
			} else {
				oldLine, newLine = 0, 0
			}
			continue
		}
		if !inHunk {
			continue
		}
		switch {
		case strings.HasPrefix(line, "\\"):
			continue
		case strings.HasPrefix(line, "-"):
			changed.WriteByte('-')
			changed.WriteString(strconv.Itoa(oldLine))
			changed.WriteByte(':')
			changed.WriteString(strings.TrimPrefix(line, "-"))
			changed.WriteByte('\n')
			oldLine++
		case strings.HasPrefix(line, "+"):
			changed.WriteByte('+')
			changed.WriteString(strconv.Itoa(newLine))
			changed.WriteByte(':')
			changed.WriteString(strings.TrimPrefix(line, "+"))
			changed.WriteByte('\n')
			newLine++
		case strings.HasPrefix(line, " "):
			oldLine++
			newLine++
		}
	}
	return changed.String()
}

func mutationTargetPath(mutation FileMutation, parent string) string {
	if mutation.FilePath != "" {
		return mutation.FilePath
	}
	return parent
}

func operationRank(operation MutationType) int {
	switch operation {
	case MutationCreate, MutationReplace, MutationDelete, MutationRename:
		return 2
	case MutationPatch:
		return 1
	default:
		return 0
	}
}

func mergeMutationOperation(dst *FileMutation, src FileMutation) {
	if src.Type == "" {
		return
	}
	if dst.Type == "" || dst.Type == src.Type {
		dst.Type = src.Type
		return
	}
	if operationRank(src.Type) >= operationRank(dst.Type) {
		dst.Type = src.Type
	}
}

func mergeMutationDiff(dst *FileMutation, src FileMutation) {
	if src.Diff == "" {
		if src.totalsWithheld {
			withholdMutationTotals(dst)
			return
		}
		if src.Additions != nil || src.Deletions != nil {
			dst.Additions = cloneIntPointer(src.Additions)
			dst.Deletions = cloneIntPointer(src.Deletions)
			dst.totalsWithheld = false
		}
		return
	}
	if dst.Diff != "" && keepExistingDiff(dst, src) {
		if src.totalsWithheld {
			withholdMutationTotals(dst)
		}
		return
	}
	dst.Diff = src.Diff
	dst.diffQuality = src.diffQuality
	dst.totalsWithheld = src.totalsWithheld
	if src.totalsWithheld {
		dst.Additions = nil
		dst.Deletions = nil
	} else {
		dst.Additions = cloneIntPointer(src.Additions)
		dst.Deletions = cloneIntPointer(src.Deletions)
	}
	if src.diffQuality >= DiffQualityConfirmed && !createMutationKeepsContent(dst.Type, src.Content) {
		dst.Content = ""
	}
}

func keepExistingDiff(dst *FileMutation, src FileMutation) bool {
	if src.diffQuality < dst.diffQuality {
		return true
	}
	return src.diffQuality == dst.diffQuality &&
		DiffContextLines(src.Diff) < DiffContextLines(dst.Diff) &&
		diffChangedLines(src.Diff) == diffChangedLines(dst.Diff)
}

func withholdMutationTotals(mutation *FileMutation) {
	mutation.Additions = nil
	mutation.Deletions = nil
	mutation.totalsWithheld = true
}

func createMutationKeepsContent(operation MutationType, content string) bool {
	return operation == MutationCreate && content != ""
}

func mergeMutationContent(dst *FileMutation, src FileMutation) {
	if src.LineCount != nil {
		mergeMutationKnownLineCount(dst, src)
		return
	}
	if src.Content == "" || dst.Content != "" {
		return
	}
	if dst.Diff != "" && dst.diffQuality >= DiffQualityConfirmed {
		return
	}
	dst.Content = src.Content
	dst.LineCount = intPointer(CountContentLines(src.Content))
	clearUnconfirmedDiff(dst)
}

func mergeMutationKnownLineCount(dst *FileMutation, src FileMutation) {
	if src.totalsWithheld {
		dst.LineCount = nil
		dst.totalsWithheld = true
		return
	}
	dst.LineCount = cloneIntPointer(src.LineCount)
	dst.totalsWithheld = false
	if createMutationKeepsContent(dst.Type, src.Content) {
		dst.Content = src.Content
		return
	}
	if dst.Diff != "" && dst.diffQuality >= DiffQualityConfirmed {
		dst.Content = ""
		return
	}
	dst.Content = src.Content
	clearUnconfirmedDiff(dst)
}

func clearUnconfirmedDiff(dst *FileMutation) {
	if dst.diffQuality >= DiffQualityConfirmed {
		return
	}
	dst.Diff = ""
	dst.diffQuality = DiffQualityUnknown
	dst.Additions = nil
	dst.Deletions = nil
}

func mergeFileMutation(dst *FileMutation, src FileMutation) {
	if dst == nil {
		return
	}
	if src.FilePath != "" {
		dst.FilePath = src.FilePath
	}
	mergeMutationOperation(dst, src)
	mergeMutationDiff(dst, src)
	mergeMutationContent(dst, src)
	if src.NewPath != "" {
		dst.NewPath = src.NewPath
	}
	if src.StartLine != 0 {
		dst.StartLine = src.StartLine
	}
	if src.EndLine != 0 {
		dst.EndLine = src.EndLine
	}
	if src.OldContent != "" {
		dst.OldContent = src.OldContent
	}
	if src.NewContent != "" {
		dst.NewContent = src.NewContent
	}
	if src.totalsWithheld {
		dst.Additions = nil
		dst.Deletions = nil
		dst.LineCount = nil
		dst.totalsWithheld = true
	}
}

// CanonicalizeModifyFileTargets keeps FilePath as the first target, keeps
// single-file mutations unscoped for legacy readers, and fills explicit
// file_path values on every mutation once a call touches several targets.
func CanonicalizeModifyFileTargets(payload *ModifyFilePayload) {
	if payload == nil {
		return
	}
	oldParent := payload.FilePath
	order := make([]string, 0)
	seen := make(map[string]bool)
	add := func(path string) {
		if path == "" || seen[path] {
			return
		}
		seen[path] = true
		order = append(order, path)
	}
	for _, mutation := range payload.Mutations {
		add(mutationTargetPath(mutation, oldParent))
	}
	if len(order) == 0 {
		return
	}
	kept := make([]FileMutation, 0, len(payload.Mutations))
	for _, mutation := range payload.Mutations {
		target := mutationTargetPath(mutation, oldParent)
		if target == "" {
			// An unrelated pathless body must never inherit the first target.
			if mutation.Diff == "" && mutation.Content == "" && mutation.OldContent == "" && mutation.NewContent == "" {
				continue
			}
			if oldParent == "" {
				continue
			}
		}
		if len(order) > 1 && target != "" {
			mutation.FilePath = target
		} else {
			mutation.FilePath = ""
		}
		kept = append(kept, mutation)
	}
	payload.Mutations = kept
	payload.FilePath = order[0]
}

// ApplyModifyFileSnapshot replaces the reported paths' mutation groups in
// stable first-observation order. Matching positions merge present fields so a
// sparse repeated snapshot never erases previously confirmed evidence.
func ApplyModifyFileSnapshot(payload *ModifyFilePayload, groups []FileMutationGroup) {
	if payload == nil {
		return
	}
	oldParent := payload.FilePath
	order, existing := indexModifyFileSnapshot(payload.Mutations, oldParent)
	adoptPathlessPlaceholder(payload, existing, &order, oldParent, groups)
	for _, group := range groups {
		target := group.Path
		if target == "" {
			target = oldParent
		}
		if target == "" {
			continue
		}
		incoming := stampSnapshotGroup(group.Mutations, target)
		if len(incoming) > 1 {
			for index := range incoming {
				incoming[index].WithholdTotals()
			}
		}
		old, ok := existing[target]
		if !ok {
			order = append(order, target)
			existing[target] = incoming
			continue
		}
		existing[target] = mergeSnapshotGroup(old, incoming, target)
	}
	flattened := make([]FileMutation, 0, len(payload.Mutations))
	for _, key := range order {
		flattened = append(flattened, existing[key]...)
	}
	payload.Mutations = flattened
	CanonicalizeModifyFileTargets(payload)
}

func indexModifyFileSnapshot(
	mutations []FileMutation, oldParent string,
) ([]string, map[string][]FileMutation) {
	order := make([]string, 0)
	existing := make(map[string][]FileMutation)
	for _, mutation := range mutations {
		key := mutationTargetPath(mutation, oldParent)
		if _, ok := existing[key]; !ok {
			order = append(order, key)
		}
		existing[key] = append(existing[key], mutation)
	}
	return order, existing
}

func adoptPathlessPlaceholder(
	payload *ModifyFilePayload, existing map[string][]FileMutation, order *[]string,
	oldParent string, groups []FileMutationGroup,
) {
	if oldParent != "" {
		return
	}
	if _, hasPathless := existing[""]; !hasPathless {
		return
	}
	targets := make(map[string]struct{}, len(groups))
	for _, group := range groups {
		target := group.Path
		if target == "" {
			target = oldParent
		}
		if target != "" {
			targets[target] = struct{}{}
		}
	}
	if len(targets) == 1 && len(*order) == 1 && (*order)[0] == "" {
		for target := range targets {
			existing[target] = existing[""]
			delete(existing, "")
			(*order)[0] = target
		}
		return
	}
	if len(targets) == 0 {
		return
	}
	delete(existing, "")
	kept := (*order)[:0]
	for _, key := range *order {
		if key != "" {
			kept = append(kept, key)
		}
	}
	*order = kept
	payload.Omitted = true
}

func stampSnapshotGroup(mutations []FileMutation, target string) []FileMutation {
	stamped := make([]FileMutation, len(mutations))
	for index := range mutations {
		stamped[index] = mutations[index]
		stamped[index].FilePath = target
	}
	return stamped
}

func mergeSnapshotGroup(old, incoming []FileMutation, target string) []FileMutation {
	merged := make([]FileMutation, 0, len(incoming))
	for index := range incoming {
		mutation := incoming[index]
		if index < len(old) {
			mutation = old[index]
			mergeFileMutation(&mutation, incoming[index])
		}
		mutation.FilePath = target
		merged = append(merged, mutation)
	}
	return merged
}

// UpsertModifyFileMutation merges one provider mutation into the matching
// target path, adopting a single pathless placeholder when the path arrives.
func UpsertModifyFileMutation(payload *ModifyFilePayload, path string, incoming FileMutation) {
	if payload == nil {
		return
	}
	if incoming.FilePath != "" {
		path = incoming.FilePath
	}
	oldParent := payload.FilePath
	if path == "" {
		path = oldParent
	}
	if path != "" {
		incoming.FilePath = path
	}
	index := -1
	for candidate := range payload.Mutations {
		if mutationTargetPath(payload.Mutations[candidate], oldParent) == path {
			index = candidate
			break
		}
	}
	if index < 0 && path != "" && oldParent == "" && len(payload.Mutations) == 1 &&
		mutationTargetPath(payload.Mutations[0], oldParent) == "" {
		index = 0
	}
	if index >= 0 {
		mutation := payload.Mutations[index]
		mergeFileMutation(&mutation, incoming)
		mutation.FilePath = path
		payload.Mutations[index] = mutation
		CanonicalizeModifyFileTargets(payload)
		return
	}
	payload.Mutations = append(payload.Mutations, incoming)
	CanonicalizeModifyFileTargets(payload)
}
