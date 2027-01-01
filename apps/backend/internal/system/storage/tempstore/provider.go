// Package tempstore measures the server-selected system temporary folders.
package tempstore

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/kandev/kandev/internal/system/storage/filescan"
)

const (
	defaultScanDeadline = 60 * time.Second
	windowsGOOS         = "windows"

	reasonRootNotPresent         = "root_not_present"
	reasonMeasurementUnavailable = "measurement_unavailable"
	reasonDeadline               = "deadline"
)

type Status string

const (
	StatusMeasured      Status = "measured"
	StatusPartial       Status = "partial"
	StatusUnavailable   Status = "unavailable"
	StatusNotApplicable Status = "not_applicable"
)

type RootCandidate struct {
	RequestedPath string
	Optional      bool
}

type CapacityRoot struct {
	RequestedPath string
	Path          string
	Aliases       []string
}

type MountReader interface {
	Identity(string) (string, error)
}

type Issue = filescan.Issue

// MountSnapshotter can provide one mount table for a traversal boundary. A
// snapshot avoids reparsing the host mount table for every file while the
// guard still refreshes it when entering a directory and before a partition.
type MountSnapshotter interface {
	Snapshot() (MountReader, error)
}

type Scanner interface {
	MeasureWithOptions(
		context.Context,
		[]filescan.Root,
		filescan.MeasureOptions,
		func(filescan.Progress),
	) []filescan.Result
}

type Config struct {
	EffectiveRoot     string
	UnixRoot          string
	GOOS              string
	RootResolver      func(context.Context) ([]RootCandidate, error)
	Mounts            MountReader
	Scanner           Scanner
	Deadline          time.Duration
	OnProgress        func(filescan.Progress)
	ClassifyOwnership func(context.Context, []string) map[string]EntryOwnership
}

type RootMeasurement struct {
	RequestedPath string          `json:"requested_path"`
	Path          string          `json:"path"`
	Aliases       []string        `json:"aliases,omitempty"`
	Status        Status          `json:"status"`
	SizeBytes     *int64          `json:"size_bytes,omitempty"`
	Breakdown     *EntryBreakdown `json:"breakdown,omitempty"`
	SkippedCount  int             `json:"skipped_count,omitempty"`
	ExcludedCount int             `json:"excluded_count,omitempty"`
	Issues        []Issue         `json:"issues,omitempty"`
	Reason        string          `json:"reason,omitempty"`
	Warnings      []string        `json:"warnings,omitempty"`
}

type EntryOwnership string

const (
	EntryOwnershipRegisteredKandev EntryOwnership = "registered_kandev"
	EntryOwnershipUntracked        EntryOwnership = "untracked"
	EntryOwnershipUnknown          EntryOwnership = "unknown"
)

type EntryMeasurement struct {
	Name         string         `json:"name"`
	Kind         string         `json:"kind"`
	SizeBytes    *int64         `json:"size_bytes,omitempty"`
	Completeness Status         `json:"completeness"`
	Ownership    EntryOwnership `json:"ownership"`
}

type EntryBreakdown struct {
	Status             Status             `json:"status"`
	Entries            []EntryMeasurement `json:"entries"`
	OtherObservedBytes int64              `json:"other_observed_bytes"`
	OtherObservedCount int                `json:"other_observed_count"`
}

type Analysis struct {
	Status          Status            `json:"status"`
	Roots           []RootMeasurement `json:"roots"`
	SizeBytes       *int64            `json:"size_bytes,omitempty"`
	IncludedInTotal bool              `json:"included_in_total"`
	Reason          string            `json:"reason,omitempty"`
	ExcludedCount   int               `json:"excluded_count,omitempty"`
	Issues          []Issue           `json:"issues,omitempty"`
	Warnings        []string          `json:"warnings,omitempty"`
}

type Provider struct {
	effectiveRoot     string
	unixRoot          string
	goos              string
	rootResolver      func(context.Context) ([]RootCandidate, error)
	mounts            MountReader
	scanner           Scanner
	deadline          time.Duration
	onProgress        func(filescan.Progress)
	classifyOwnership func(context.Context, []string) map[string]EntryOwnership
}

func New(config Config) *Provider {
	goos := config.GOOS
	if goos == "" {
		goos = runtime.GOOS
	}
	effectiveRoot := config.EffectiveRoot
	if effectiveRoot == "" {
		effectiveRoot = os.TempDir()
	}
	unixRoot := config.UnixRoot
	if unixRoot == "" {
		unixRoot = "/tmp"
	}
	mounts := config.Mounts
	if mounts == nil {
		mounts = newMountReader()
	}
	scanner := config.Scanner
	if scanner == nil {
		scanner = filescan.NewLimiter(4)
	}
	deadline := config.Deadline
	if deadline <= 0 {
		deadline = defaultScanDeadline
	}
	resolver := config.RootResolver
	if resolver == nil {
		resolver = func(context.Context) ([]RootCandidate, error) {
			candidates := []RootCandidate{{RequestedPath: effectiveRoot}}
			if goos != windowsGOOS && unixRoot != "" {
				candidates = append(candidates, RootCandidate{RequestedPath: unixRoot, Optional: true})
			}
			return candidates, nil
		}
	}
	return &Provider{
		effectiveRoot: effectiveRoot, unixRoot: unixRoot, goos: goos,
		rootResolver: resolver, mounts: mounts, scanner: scanner,
		deadline: deadline, onProgress: config.OnProgress,
		classifyOwnership: config.ClassifyOwnership,
	}
}

func NewProvider(config Config) *Provider { return New(config) }

func (p *Provider) AnalyzeWithProgress(
	ctx context.Context,
	onProgress func(filescan.Progress),
) (Analysis, error) {
	copy := *p
	copy.onProgress = onProgress
	return copy.Analyze(ctx)
}

func (p *Provider) Analyze(ctx context.Context) (Analysis, error) {
	if err := ctx.Err(); err != nil {
		return Analysis{}, err
	}
	candidates, err := p.resolveRoots(ctx)
	if err != nil {
		return Analysis{
			Status: StatusUnavailable, IncludedInTotal: false,
			Reason: "root_resolution_failed", Warnings: []string{err.Error()},
		}, err
	}
	plans := p.planRoots(candidates)
	analysis := Analysis{IncludedInTotal: false, Roots: make([]RootMeasurement, len(plans))}
	scanRoots := make([]filescan.Root, 0, len(plans))
	scanPlans := make([]int, 0, len(plans))
	for index := range plans {
		analysis.Roots[index] = plans[index].measurement
		if plans[index].scan == nil {
			continue
		}
		scanPlans = append(scanPlans, index)
		scanRoots = append(scanRoots, *plans[index].scan)
	}
	if len(scanRoots) > 0 {
		scanCtx, cancel := context.WithTimeout(ctx, p.deadline)
		results := p.scanner.MeasureWithOptions(
			scanCtx, scanRoots,
			filescan.MeasureOptions{
				IgnoreMissingEntries: true, TolerateEntryErrors: true,
				CountExcluded: true, MaxWarnings: 10,
				ChildSummaryLimit: 20,
			},
			p.onProgress,
		)
		scanDeadline := errors.Is(scanCtx.Err(), context.DeadlineExceeded)
		cancel()
		if err := ctx.Err(); err != nil {
			return analysis, err
		}
		if err := scanCtx.Err(); err != nil && !errors.Is(err, context.Canceled) && !scanDeadline {
			return analysis, err
		}
		for scanIndex, planIndex := range scanPlans {
			result := filescan.Result{}
			if scanIndex < len(results) {
				result = results[scanIndex]
			} else {
				result.Err = errors.New("temporary root measurement returned no result")
			}
			analysis.Roots[planIndex] = measurementFromResult(
				analysis.Roots[planIndex], result, scanDeadline,
			)
			analysis.Roots[planIndex].Breakdown = entryBreakdownFromResult(result)
		}
	}
	p.classifyBreakdownOwnership(ctx, analysis.Roots)
	return summarize(analysis), nil
}

func (p *Provider) resolveRoots(ctx context.Context) ([]RootCandidate, error) {
	if p == nil || p.rootResolver == nil {
		return nil, errors.New("temporary root resolver is unavailable")
	}
	return p.rootResolver(ctx)
}

// CapacityRoots resolves the same server-selected roots as analysis without
// walking their contents. It retains aliases discovered by the root planner.
func (p *Provider) CapacityRoots(ctx context.Context) ([]CapacityRoot, error) {
	candidates, err := p.resolveRoots(ctx)
	if err != nil {
		return nil, err
	}
	plans := p.planRoots(candidates)
	roots := make([]CapacityRoot, 0, len(plans))
	for _, plan := range plans {
		measurement := plan.measurement
		path := measurement.Path
		if path == "" {
			path = measurement.RequestedPath
		}
		if path == "" {
			continue
		}
		roots = append(roots, CapacityRoot{
			RequestedPath: measurement.RequestedPath,
			Path:          path,
			Aliases:       append([]string(nil), measurement.Aliases...),
		})
	}
	return roots, nil
}

type rootPlan struct {
	measurement RootMeasurement
	scan        *filescan.Root
	canonical   string
	identity    string
}

func (p *Provider) planRoots(candidates []RootCandidate) []rootPlan {
	plans := make([]rootPlan, 0, len(candidates))
	for _, candidate := range candidates {
		requested, err := absoluteClean(candidate.RequestedPath)
		if err != nil {
			plans = append(plans, unavailablePlan(candidate.RequestedPath, candidate.Optional, err))
			continue
		}
		_, err = os.Lstat(requested)
		if errors.Is(err, os.ErrNotExist) {
			if candidate.Optional {
				plans = append(plans, rootPlan{measurement: RootMeasurement{
					RequestedPath: requested, Path: requested, Status: StatusNotApplicable,
					Reason: reasonRootNotPresent,
				}})
			} else {
				plans = append(plans, unavailablePlan(requested, false, errors.New("root does not exist")))
			}
			continue
		}
		if err != nil {
			plans = append(plans, unavailablePlan(requested, candidate.Optional, err))
			continue
		}
		canonical, err := filepath.EvalSymlinks(requested)
		if err != nil {
			plans = append(plans, unavailablePlan(requested, candidate.Optional, err))
			continue
		}
		canonical, err = absoluteClean(canonical)
		if err != nil {
			plans = append(plans, unavailablePlan(requested, candidate.Optional, err))
			continue
		}
		targetInfo, err := os.Stat(canonical)
		if err != nil {
			plans = append(plans, unavailablePlan(requested, candidate.Optional, err))
			continue
		}
		if !targetInfo.IsDir() {
			plans = append(plans, unavailablePlan(requested, candidate.Optional, errors.New("root is not a directory")))
			continue
		}
		if isFilesystemRoot(canonical) {
			plans = append(plans, unavailablePlanWithReason(requested, canonical, "unsafe_root"))
			continue
		}
		identity, err := p.mounts.Identity(canonical)
		if err != nil {
			plans = append(plans, unavailablePlan(requested, candidate.Optional, err))
			continue
		}
		guard := &mountGuard{
			path: canonical, identity: identity, mounts: p.mounts, windows: p.goos == windowsGOOS,
		}
		measurement := RootMeasurement{
			RequestedPath: requested, Path: canonical, Status: StatusMeasured,
		}
		scan := &filescan.Root{
			Path: canonical, SymlinkPolicy: filescan.SkipSymlinks,
			ShouldSkip: guard.shouldSkip, Validate: guard.validate,
		}
		plans = addRootPlan(plans, rootPlan{
			measurement: measurement, scan: scan, canonical: canonical, identity: identity,
		}, p.goos == windowsGOOS)
	}
	return plans
}

func absoluteClean(path string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", errors.New("temporary root path is empty")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.Clean(abs), nil
}

func unavailablePlan(requested string, optional bool, err error) rootPlan {
	if optional && errors.Is(err, os.ErrNotExist) {
		return rootPlan{measurement: RootMeasurement{
			RequestedPath: requested, Path: requested, Status: StatusNotApplicable,
			Reason: reasonRootNotPresent,
		}}
	}
	return rootPlan{measurement: RootMeasurement{
		RequestedPath: requested, Path: requested, Status: StatusUnavailable,
		Reason: reasonMeasurementUnavailable, Warnings: []string{err.Error()},
	}}
}

func unavailablePlanWithReason(requested, path, reason string) rootPlan {
	return rootPlan{measurement: RootMeasurement{
		RequestedPath: requested, Path: path, Status: StatusUnavailable, Reason: reason,
	}}
}

func addRootPlan(plans []rootPlan, candidate rootPlan, windows bool) []rootPlan {
	for index := range plans {
		existing := &plans[index]
		if existing.canonical == "" {
			continue
		}
		if samePath(existing.canonical, candidate.canonical, windows) {
			existing.measurement.Aliases = append(existing.measurement.Aliases, candidate.measurement.RequestedPath)
			return plans
		}
		if !sameMount(existing.identity, candidate.identity, windows) {
			continue
		}
		if pathWithin(existing.canonical, candidate.canonical) {
			existing.measurement.Aliases = append(existing.measurement.Aliases, candidate.measurement.RequestedPath)
			return plans
		}
	}

	nested := make([]int, 0)
	for index := range plans {
		existing := plans[index]
		if existing.canonical != "" &&
			sameMount(existing.identity, candidate.identity, windows) &&
			pathWithin(candidate.canonical, existing.canonical) {
			nested = append(nested, index)
		}
	}
	if len(nested) == 0 {
		return append(plans, candidate)
	}

	aliases := append([]string(nil), candidate.measurement.Aliases...)
	for _, index := range nested {
		existing := plans[index].measurement
		aliases = append(aliases, existing.RequestedPath)
		aliases = append(aliases, existing.Aliases...)
	}
	candidate.measurement.Aliases = aliases
	first := nested[0]
	result := make([]rootPlan, 0, len(plans)-len(nested)+1)
	for index, plan := range plans {
		if index == first {
			result = append(result, candidate)
		}
		if containsIndex(nested, index) {
			continue
		}
		result = append(result, plan)
	}
	return result
}

func containsIndex(indices []int, target int) bool {
	for _, index := range indices {
		if index == target {
			return true
		}
	}
	return false
}

type mountGuard struct {
	mu       sync.Mutex
	path     string
	identity string
	mounts   MountReader
	windows  bool
	snapshot MountReader
}

func (g *mountGuard) refreshSnapshotLocked() error {
	snapshotter, ok := g.mounts.(MountSnapshotter)
	if !ok {
		g.snapshot = nil
		return nil
	}
	snapshot, err := snapshotter.Snapshot()
	if err != nil {
		return fmt.Errorf("refresh temporary mount table: %w", err)
	}
	if snapshot == nil {
		return errors.New("temporary mount snapshot is empty")
	}
	g.snapshot = snapshot
	return nil
}

func (g *mountGuard) validate() error {
	g.mu.Lock()
	defer g.mu.Unlock()

	canonical, err := filepath.EvalSymlinks(g.path)
	if err != nil {
		return fmt.Errorf("temporary root changed: %w", err)
	}
	canonical, err = absoluteClean(canonical)
	if err != nil || !samePath(canonical, g.path, g.windows) {
		return fmt.Errorf("temporary root was replaced: %s", g.path)
	}
	if err := g.refreshSnapshotLocked(); err != nil {
		return err
	}
	mounts := g.snapshot
	if mounts == nil {
		mounts = g.mounts
	}
	identity, err := mounts.Identity(g.path)
	if err != nil {
		return fmt.Errorf("inspect temporary root mount: %w", err)
	}
	if !sameMount(identity, g.identity, g.windows) {
		return fmt.Errorf("temporary root mount changed: %s", g.path)
	}
	return nil
}

func (g *mountGuard) shouldSkip(path string, entry fs.DirEntry) (bool, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.snapshot == nil || (entry != nil && entry.IsDir()) {
		if err := g.refreshSnapshotLocked(); err != nil {
			return false, err
		}
	}
	mounts := g.snapshot
	if mounts == nil {
		mounts = g.mounts
	}
	rootIdentity, err := mounts.Identity(g.path)
	if err != nil {
		return false, fmt.Errorf("inspect temporary root mount %s: %w", g.path, err)
	}
	if !sameMount(rootIdentity, g.identity, g.windows) {
		return false, fmt.Errorf("temporary root mount changed: %s", g.path)
	}
	if entry != nil && entry.Type()&os.ModeSymlink != 0 {
		return false, nil
	}
	identity, err := mounts.Identity(path)
	if err != nil {
		return false, fmt.Errorf("inspect temporary path mount %s: %w", path, err)
	}
	return !sameMount(identity, g.identity, g.windows), nil
}

func measurementFromResult(
	measurement RootMeasurement,
	result filescan.Result,
	deadline bool,
) RootMeasurement {
	measurement.SkippedCount = result.SkippedCount
	measurement.ExcludedCount = result.ExcludedCount
	measurement.Issues = mergeIssues(nil, result.Issues)
	measurement.Warnings = appendDistinctBounded(nil, result.Warnings, 10)
	if result.Err != nil {
		if deadline && errors.Is(result.Err, context.DeadlineExceeded) {
			size := result.Bytes
			measurement.Status = StatusPartial
			measurement.SizeBytes = &size
			measurement.Reason = reasonDeadline
			measurement.Warnings = appendErrorWarnings(measurement.Warnings, result.Err, 10)
			return measurement
		}
		measurement.Status = StatusUnavailable
		measurement.SizeBytes = nil
		measurement.Reason = reasonMeasurementUnavailable
		measurement.Warnings = appendErrorWarnings(measurement.Warnings, result.Err, 10)
		return measurement
	}
	size := result.Bytes
	measurement.SizeBytes = &size
	if result.Partial {
		measurement.Status = StatusPartial
		measurement.Reason = "some_entries_unmeasured"
	}
	return measurement
}

func entryBreakdownFromResult(result filescan.Result) *EntryBreakdown {
	if result.ChildSummaryStatus == "" {
		return nil
	}
	entries := make([]EntryMeasurement, 0, len(result.Children))
	for _, child := range result.Children {
		entries = append(entries, EntryMeasurement{
			Name: child.Name, Kind: child.Kind, SizeBytes: child.SizeBytes,
			Completeness: Status(child.Completeness), Ownership: EntryOwnershipUnknown,
		})
	}
	return &EntryBreakdown{
		Status: Status(result.ChildSummaryStatus), Entries: entries,
		OtherObservedBytes: result.OtherObservedBytes,
		OtherObservedCount: result.OtherObservedCount,
	}
}

func (p *Provider) classifyBreakdownOwnership(ctx context.Context, roots []RootMeasurement) {
	if p == nil || p.classifyOwnership == nil {
		return
	}
	paths := make([]string, 0)
	for _, root := range roots {
		if root.Breakdown == nil || root.Path == "" {
			continue
		}
		for _, entry := range root.Breakdown.Entries {
			paths = append(paths, filepath.Join(root.Path, entry.Name))
		}
	}
	if len(paths) == 0 {
		return
	}
	ownershipByPath := p.classifyOwnership(ctx, paths)
	for rootIndex := range roots {
		root := &roots[rootIndex]
		if root.Breakdown == nil || root.Path == "" {
			continue
		}
		for entryIndex := range root.Breakdown.Entries {
			entry := &root.Breakdown.Entries[entryIndex]
			ownership := ownershipByPath[filepath.Join(root.Path, entry.Name)]
			switch ownership {
			case EntryOwnershipRegisteredKandev, EntryOwnershipUntracked:
				entry.Ownership = ownership
			default:
				entry.Ownership = EntryOwnershipUnknown
			}
		}
	}
}

func summarize(analysis Analysis) Analysis {
	var measured, partial, unavailable, notApplicable int
	var total int64
	for index := range analysis.Roots {
		root := &analysis.Roots[index]
		switch root.Status {
		case StatusMeasured:
			measured++
		case StatusPartial:
			partial++
		case StatusUnavailable:
			unavailable++
		case StatusNotApplicable:
			notApplicable++
		}
		if root.SizeBytes != nil {
			total += *root.SizeBytes
		}
		analysis.ExcludedCount += root.ExcludedCount
		analysis.Issues = mergeIssues(analysis.Issues, root.Issues)
		analysis.Warnings = appendDistinctBounded(analysis.Warnings, root.Warnings, 10)
	}
	switch {
	case measured+partial > 0:
		size := total
		analysis.SizeBytes = &size
		analysis.Reason = "informational_overlap"
		for _, root := range analysis.Roots {
			if root.Reason == reasonDeadline {
				analysis.Reason = reasonDeadline
				break
			}
		}
		if partial > 0 || unavailable > 0 {
			analysis.Status = StatusPartial
		} else {
			analysis.Status = StatusMeasured
		}
	case unavailable > 0:
		analysis.Status = StatusUnavailable
		analysis.Reason = reasonMeasurementUnavailable
	case notApplicable > 0:
		analysis.Status = StatusNotApplicable
		analysis.Reason = reasonRootNotPresent
	default:
		analysis.Status = StatusNotApplicable
		analysis.Reason = "no_selected_roots"
	}
	return analysis
}

func mergeIssues(current, additions []Issue) []Issue {
	for _, addition := range additions {
		index := issueIndex(current, addition.Code)
		if index < 0 {
			issue := addition
			issue.SamplePaths = append([]string(nil), addition.SamplePaths...)
			if len(issue.SamplePaths) > 10 {
				issue.SamplePaths = issue.SamplePaths[:10]
			}
			current = append(current, issue)
			continue
		}
		current[index].Count += addition.Count
		for _, path := range addition.SamplePaths {
			if len(current[index].SamplePaths) >= 10 || hasIssueSamplePath(current[index].SamplePaths, path) {
				continue
			}
			current[index].SamplePaths = append(current[index].SamplePaths, path)
		}
	}
	return current
}

func issueIndex(issues []Issue, code string) int {
	for index := range issues {
		if issues[index].Code == code {
			return index
		}
	}
	return -1
}

func hasIssueSamplePath(paths []string, candidate string) bool {
	for _, path := range paths {
		if path == candidate {
			return true
		}
	}
	return false
}

func appendErrorWarnings(values []string, err error, limit int) []string {
	if err == nil || len(values) >= limit {
		return values
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		for _, child := range joined.Unwrap() {
			values = appendErrorWarnings(values, child, limit)
		}
		return values
	}
	if wrapped, ok := err.(interface{ Unwrap() error }); ok {
		return appendErrorWarnings(values, wrapped.Unwrap(), limit)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return values
	}
	return appendDistinctBounded(values, []string{err.Error()}, limit)
}

func appendDistinctBounded(values, additions []string, limit int) []string {
	for _, addition := range additions {
		if len(values) >= limit {
			break
		}
		if addition == "" || containsWarning(values, addition) {
			continue
		}
		values = append(values, addition)
	}
	return values
}

func containsWarning(values []string, candidate string) bool {
	for _, value := range values {
		if value == candidate {
			return true
		}
	}
	return false
}

func sameMount(left, right string, windows bool) bool {
	if windows {
		return strings.EqualFold(left, right)
	}
	return left == right
}

func samePath(left, right string, windows bool) bool {
	if windows {
		return strings.EqualFold(filepath.Clean(left), filepath.Clean(right))
	}
	return filepath.Clean(left) == filepath.Clean(right)
}

func isFilesystemRoot(path string) bool {
	clean := filepath.Clean(path)
	volume := filepath.VolumeName(clean)
	return clean == volume+string(filepath.Separator)
}

func pathWithin(root, path string) bool {
	root = filepath.Clean(root)
	path = filepath.Clean(path)
	relative, err := filepath.Rel(root, path)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}
