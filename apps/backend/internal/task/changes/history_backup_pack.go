package changes

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/common/subproc"
	"github.com/kandev/kandev/internal/task/models"
)

// Version 3 stores one pack per source repository. Version 2 stored one
// self-contained pack per turn and stays verifiable and restorable.
const (
	historyBackupVersion        = 3
	historyBackupVersionPerTurn = 2
	// historyBackupGitTimeout bounds each Git step over one whole repository.
	historyBackupGitTimeout = 15 * time.Minute
)

// HistoryBackupPack is the content shared by every turn of one source repository.
type HistoryBackupPack struct {
	File          string `json:"file"`
	SHA256        string `json:"sha256"`
	Bytes         int64  `json:"bytes"`
	HashAlgorithm string `json:"hash_algorithm"`
	ObjectCount   int64  `json:"object_count"`
}

// HistoryBackupUnavailable records a turn whose Git content was already gone
// when the backup was taken.
type HistoryBackupUnavailable struct {
	ChangeSetID   string `json:"change_set_id"`
	CheckoutID    string `json:"checkout_id"`
	RepositoryID  string `json:"repository_id"`
	ReceiptDigest string `json:"receipt_digest"`
}

type backupTurn struct {
	row                    *models.TurnRepositoryChangeSet
	startCommit, endCommit string
	startTree, endTree     string
}

type backupGroup struct {
	gitDir, hashAlgorithm string
	// lockID names the backend-owned archive to hold while reading it.
	lockID string
	turns  []*backupTurn
}

func (s *HistoryService) groupBackupRows(rows []*models.TurnRepositoryChangeSet) ([]*backupGroup, error) {
	byKey := make(map[string]*backupGroup)
	for _, row := range rows {
		turn := &backupTurn{row: row, startCommit: row.StartCommitOID, endCommit: row.EndCommitOID}
		gitDir, algorithm, lockID := row.SourceGitDir, row.HashAlgorithm, ""
		if row.ContentSource != models.TurnChangeSourceGitCommon {
			receipt, err := decodeArchiveReceipt(row.PreservationReceipt)
			if err != nil {
				return nil, err
			}
			lockID = receipt.SourceID
			gitDir, algorithm = s.store.repositoryPath(receipt.SourceID), receipt.HashAlgorithm
			turn.startCommit, turn.endCommit = receipt.StartCommitOID, receipt.EndCommitOID
		}
		if algorithm == "" {
			algorithm = historyHashSHA1
		}
		if !validArchiveOID(turn.startCommit, algorithm) || !validArchiveOID(turn.endCommit, algorithm) {
			return nil, fmt.Errorf("%w: retained turn has an invalid commit identity", ErrHistoryContentUnavailable)
		}
		key := gitDir + "\x00" + algorithm
		group := byKey[key]
		if group == nil {
			group = &backupGroup{gitDir: gitDir, hashAlgorithm: algorithm, lockID: lockID}
			byKey[key] = group
		}
		group.turns = append(group.turns, turn)
	}
	groups := make([]*backupGroup, 0, len(byKey))
	for _, group := range byKey {
		groups = append(groups, group)
	}
	sort.Slice(groups, func(i, j int) bool { return groups[i].gitDir < groups[j].gitDir })
	return groups, nil
}

func (s *HistoryService) liveBackupGroups(ctx context.Context) ([]*backupGroup, error) {
	var rows []*models.TurnRepositoryChangeSet
	after := ""
	for page := 0; page < 100; page++ {
		pageRows, next, err := s.repository.ListTurnRepositoryPreservationReadyPage(ctx, after, 500)
		if err != nil {
			return nil, err
		}
		rows = append(rows, pageRows...)
		if next == "" || next == after {
			return s.groupBackupRows(rows)
		}
		after = next
	}
	return nil, errors.New("retention backup checkpoint inventory exceeds its page bound")
}

// CheckRetentionSources fails when a retained repository cannot be read. It is
// cheap enough to run before the database is copied. Missing commits do not
// fail it: publication records those turns as unavailable.
func (s *HistoryService) CheckRetentionSources(ctx context.Context) error {
	if s == nil || s.repository == nil || !s.store.Enabled() {
		return nil
	}
	groups, err := s.liveBackupGroups(ctx)
	if err != nil {
		return err
	}
	for _, group := range groups {
		if _, _, err := s.store.resolveEndpoints(ctx, group); err != nil {
			return err
		}
	}
	return nil
}

// RetentionContentBytes bounds the bytes a backup writes for the content it
// copies out of the source repositories.
func (s *HistoryService) RetentionContentBytes(ctx context.Context) (int64, error) {
	if s == nil || s.repository == nil || !s.store.Enabled() {
		return 0, nil
	}
	groups, err := s.liveBackupGroups(ctx)
	if err != nil {
		return 0, err
	}
	var total int64
	for _, group := range groups {
		// Backend-owned archives are already part of the on-disk requirement.
		if group.lockID != "" {
			continue
		}
		turns, _, err := s.store.resolveEndpoints(ctx, group)
		if err != nil {
			return 0, err
		}
		if len(turns) == 0 {
			continue
		}
		size, err := s.store.retainedObjectBytes(ctx, group.gitDir, turns)
		if err != nil {
			return 0, err
		}
		total += size
	}
	return total, nil
}

// packEntryHeaderBytes covers an entry's type and size header and its zlib
// framing. Deflate expands incompressible data by about 0.1 percent.
const packEntryHeaderBytes = 64

// packEntryBytes bounds the pack bytes one object can occupy. A pack stores the
// whole object, so the bound uses its logical size, not the size of a delta.
func packEntryBytes(size int64) int64 {
	return size + size>>10 + packEntryHeaderBytes
}

// retainedObjectBytes bounds the pack that would hold the turns' trees and
// commits. git's on-disk size counts a delta-compressed object at its delta
// size, but the backup pack holds the whole object, so the on-disk size
// undercounts when a delta base lies outside the retained set.
func (s *GitHistoryStore) retainedObjectBytes(ctx context.Context, gitDir string, turns []*backupTurn) (int64, error) {
	var listed bytes.Buffer
	if err := s.streamGit(ctx, gitDir, treeInput(turns), &listed,
		"rev-list", "--objects", "--no-object-names", "--missing=print", "--stdin"); err != nil {
		return 0, err
	}
	var input strings.Builder
	for _, oid := range strings.Fields(listed.String()) {
		if !strings.HasPrefix(oid, "?") {
			input.WriteString(oid + "\n")
		}
	}
	for _, turn := range turns {
		input.WriteString(turn.startCommit + "\n" + turn.endCommit + "\n")
	}
	var sizes bytes.Buffer
	if err := s.streamGit(ctx, gitDir, strings.NewReader(input.String()), &sizes,
		"cat-file", "--batch-check=%(objectsize)"); err != nil {
		return 0, err
	}
	var total int64
	for _, field := range strings.Fields(sizes.String()) {
		size, err := strconv.ParseInt(field, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("%w: measure repository content: %v", ErrHistoryReadRetryable, err)
		}
		total += packEntryBytes(size)
	}
	return total, nil
}

// resolveEndpoints fills every turn's trees in one batch and separates the
// turns whose commits no longer exist. Any other failure is returned.
func (s *GitHistoryStore) resolveEndpoints(ctx context.Context, group *backupGroup) (found, missing []*backupTurn, err error) {
	commits := make([]string, 0, 2*len(group.turns))
	for _, turn := range group.turns {
		commits = append(commits, turn.startCommit, turn.endCommit)
	}
	trees, err := s.commitTrees(ctx, group.gitDir, commits)
	if err != nil {
		return nil, nil, err
	}
	for _, turn := range group.turns {
		turn.startTree, turn.endTree = trees[turn.startCommit], trees[turn.endCommit]
		if turn.startTree == "" || turn.endTree == "" {
			missing = append(missing, turn)
			continue
		}
		found = append(found, turn)
	}
	return found, missing, nil
}

// commitTrees maps each commit to its tree. A missing commit has no entry.
func (s *GitHistoryStore) commitTrees(ctx context.Context, gitDir string, commits []string) (map[string]string, error) {
	var input strings.Builder
	for _, commit := range commits {
		input.WriteString(commit + "^{tree}\n")
	}
	var out bytes.Buffer
	if err := s.streamGit(ctx, gitDir, strings.NewReader(input.String()), &out, "cat-file", "--batch-check"); err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	if len(lines) != len(commits) {
		return nil, fmt.Errorf("%w: incomplete endpoint check", ErrHistoryReadRetryable)
	}
	trees := make(map[string]string, len(commits))
	for index, line := range lines {
		if fields := strings.Fields(line); len(fields) == 3 && fields[1] == "tree" {
			trees[commits[index]] = fields[0]
		} else if !strings.HasSuffix(line, " missing") {
			return nil, fmt.Errorf("%w: unexpected endpoint answer", ErrHistoryReadRetryable)
		}
	}
	return trees, nil
}

func treeInput(turns []*backupTurn) io.Reader {
	seen := make(map[string]struct{}, 2*len(turns))
	var input strings.Builder
	for _, turn := range turns {
		for _, tree := range []string{turn.startTree, turn.endTree} {
			if _, ok := seen[tree]; !ok {
				seen[tree] = struct{}{}
				input.WriteString(tree + "\n")
			}
		}
	}
	return strings.NewReader(input.String())
}

// treeClosure lists every object under the turns' trees and reports whether any
// of them is missing. Commits are never passed to rev-list: that would list the
// repository's whole history.
func (s *GitHistoryStore) treeClosure(ctx context.Context, gitDir string, turns []*backupTurn) ([]string, bool, error) {
	var out bytes.Buffer
	if err := s.streamGit(ctx, gitDir, treeInput(turns), &out,
		"rev-list", "--objects", "--no-object-names", "--missing=print", "--stdin"); err != nil {
		return nil, false, err
	}
	objects := strings.Fields(out.String())
	for _, oid := range objects {
		if strings.HasPrefix(oid, "?") {
			return nil, true, nil
		}
	}
	return objects, false, nil
}

// splitIncomplete bisects the turns to find the ones with incomplete trees.
func (s *GitHistoryStore) splitIncomplete(ctx context.Context, gitDir string, turns []*backupTurn) (complete, incomplete []*backupTurn, err error) {
	_, missing, err := s.treeClosure(ctx, gitDir, turns)
	switch {
	case err != nil:
		return nil, nil, err
	case !missing:
		return turns, nil, nil
	case len(turns) == 1:
		return nil, turns, nil
	}
	half := len(turns) / 2
	for _, part := range [][]*backupTurn{turns[:half], turns[half:]} {
		partComplete, partIncomplete, partErr := s.splitIncomplete(ctx, gitDir, part)
		if partErr != nil {
			return nil, nil, partErr
		}
		complete = append(complete, partComplete...)
		incomplete = append(incomplete, partIncomplete...)
	}
	return complete, incomplete, nil
}

// completeClosure lists the tree objects of every turn whose content is still
// present, and reports the turns that cannot be packed.
func (s *GitHistoryStore) completeClosure(
	ctx context.Context, gitDir string, turns []*backupTurn,
) (complete []*backupTurn, objects []string, incomplete []*backupTurn, err error) {
	if len(turns) == 0 {
		return nil, nil, nil, nil
	}
	objects, missing, err := s.treeClosure(ctx, gitDir, turns)
	if err != nil || !missing {
		return turns, objects, nil, err
	}
	complete, incomplete, err = s.splitIncomplete(ctx, gitDir, turns)
	if err != nil || len(complete) == 0 {
		return complete, nil, incomplete, err
	}
	objects, _, err = s.treeClosure(ctx, gitDir, complete)
	return complete, objects, incomplete, err
}

// appendTurnCommits adds each turn's commits after checking that they still
// match the trees recorded for it.
func appendTurnCommits(objects []string, turns []*backupTurn) ([]string, error) {
	seen := make(map[string]struct{}, 2*len(turns))
	for _, turn := range turns {
		if recorded := turn.row; recorded.ContentSource == models.TurnChangeSourceGitCommon &&
			(differs(recorded.StartTreeOID, turn.startTree) || differs(recorded.EndTreeOID, turn.endTree)) {
			return nil, fmt.Errorf("%w: retained turn does not match its commits", ErrHistoryContentUnavailable)
		}
		for _, commit := range []string{turn.startCommit, turn.endCommit} {
			if _, ok := seen[commit]; !ok {
				seen[commit] = struct{}{}
				objects = append(objects, commit)
			}
		}
	}
	return objects, nil
}

// packGroup writes one repository's pack into stage and adds its entries to the
// manifest.
func (s *HistoryService) packGroup(ctx context.Context, stage string, group *backupGroup, manifest *HistoryBackupManifest) error {
	if group.lockID != "" {
		defer s.store.lockSource(group.lockID)()
	}
	turns, unavailable, err := s.store.resolveEndpoints(ctx, group)
	if err != nil {
		return err
	}
	turns, objects, incomplete, err := s.store.completeClosure(ctx, group.gitDir, turns)
	if err != nil {
		return err
	}
	unavailable = append(unavailable, incomplete...)
	for _, turn := range unavailable {
		manifest.Unavailable = append(manifest.Unavailable, HistoryBackupUnavailable{
			ChangeSetID: turn.row.TurnChangeSetID, CheckoutID: turn.row.CheckoutID,
			RepositoryID: turn.row.RepositoryID, ReceiptDigest: historyReceiptDigest(turn.row),
		})
	}
	if len(turns) == 0 {
		return nil
	}
	objects, err = appendTurnCommits(objects, turns)
	if err != nil {
		return err
	}
	pack, err := s.store.writeBackupPack(ctx, stage, group, objects)
	if err != nil {
		return err
	}
	// Copies of a repository can yield the same pack, which is listed once.
	if !slices.ContainsFunc(manifest.Packs, func(listed HistoryBackupPack) bool { return listed.SHA256 == pack.SHA256 }) {
		manifest.Packs = append(manifest.Packs, pack)
	}
	for _, turn := range turns {
		manifest.Sources = append(manifest.Sources, HistoryBackupSource{
			PackSHA256: pack.SHA256, ReceiptDigest: historyReceiptDigest(turn.row),
			ChangeSetID: turn.row.TurnChangeSetID, CheckoutID: turn.row.CheckoutID,
			RepositoryID: turn.row.RepositoryID, ContentSource: string(turn.row.ContentSource),
			HashAlgorithm:  group.hashAlgorithm,
			StartCommitOID: turn.startCommit, StartTreeOID: turn.startTree,
			EndCommitOID: turn.endCommit, EndTreeOID: turn.endTree,
		})
	}
	return nil
}

func differs(recorded, actual string) bool { return recorded != "" && recorded != actual }

// writeBackupPack streams the pack to disk. It is bounded by free space rather
// than the limits for archives received from executors.
func (s *GitHistoryStore) writeBackupPack(ctx context.Context, stage string, group *backupGroup, objects []string) (HistoryBackupPack, error) {
	file, err := os.CreateTemp(stage, "pack-*.tmp")
	if err != nil {
		return HistoryBackupPack{}, err
	}
	defer func() { _ = file.Close() }()
	hash := sha256.New()
	counter := &countingWriter{writer: io.MultiWriter(file, hash)}
	if err := s.streamGit(ctx, group.gitDir, strings.NewReader(strings.Join(objects, "\n")+"\n"), counter,
		"pack-objects", "--stdout", "-q"); err != nil {
		return HistoryBackupPack{}, err
	}
	if err := file.Close(); err != nil {
		return HistoryBackupPack{}, err
	}
	digest := hex.EncodeToString(hash.Sum(nil))
	name := digest + ".pack"
	if err := os.Rename(file.Name(), filepath.Join(stage, name)); err != nil {
		return HistoryBackupPack{}, err
	}
	return HistoryBackupPack{
		File: name, SHA256: digest, Bytes: counter.written,
		HashAlgorithm: group.hashAlgorithm, ObjectCount: int64(len(objects)),
	}, nil
}

type countingWriter struct {
	writer  io.Writer
	written int64
}

func (w *countingWriter) Write(data []byte) (int, error) {
	written, err := w.writer.Write(data)
	w.written += int64(written)
	return written, err
}

// streamGit runs one repository-wide Git step without holding its output in the
// caller's memory limits.
func (s *GitHistoryStore) streamGit(ctx context.Context, gitDir string, stdin io.Reader, stdout io.Writer, args ...string) error {
	stderr := &boundedGitBuffer{limit: 64 << 10}
	runErr, contextErr := subproc.RunGitAfterAcquire(ctx, subproc.GitBackground, historyBackupGitTimeout,
		func(execCtx context.Context) *exec.Cmd {
			cmd := subproc.NewGitCommand(execCtx, append([]string{"--git-dir", gitDir}, args...)...)
			cmd.Env = isolatedGitEnvironment()
			cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, stderr
			return cmd
		})
	if contextErr != nil {
		return fmt.Errorf("%w: %w", ErrHistoryReadRetryable, contextErr)
	}
	if runErr != nil {
		return fmt.Errorf("%w: git %s: %v: %s", ErrHistoryReadRetryable, args[0], runErr, strings.TrimSpace(stderr.String()))
	}
	return nil
}

// installPack copies a backup pack into a repository, checks it against its
// recorded digest and indexes it.
func (s *GitHistoryStore) installPack(ctx context.Context, repoPath, source string, pack HistoryBackupPack) error {
	packDir := filepath.Join(repoPath, "objects", "pack")
	target := filepath.Join(packDir, "pack-"+pack.SHA256+".pack")
	if packInstalled(target, pack) {
		return nil
	}
	if err := os.MkdirAll(packDir, 0o700); err != nil {
		return err
	}
	if err := copyVerified(source, target, pack); err != nil {
		_ = os.Remove(target)
		return err
	}
	if err := s.streamGit(ctx, repoPath, nil, io.Discard, "index-pack", target); err != nil {
		_ = os.Remove(target)
		return err
	}
	return nil
}

// packInstalled reports whether target holds the recorded pack and its index.
// git ignores an index whose pack is gone, so both files must be present.
func packInstalled(target string, pack HistoryBackupPack) bool {
	if _, err := os.Stat(strings.TrimSuffix(target, ".pack") + ".idx"); err != nil {
		return false
	}
	digest, err := sha256File(target)
	return err == nil && digest == pack.SHA256
}

func copyVerified(source, target string, pack HistoryBackupPack) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = out.Close() }()
	hash := sha256.New()
	written, err := io.Copy(io.MultiWriter(out, hash), in)
	if err != nil {
		return err
	}
	if written != pack.Bytes || hex.EncodeToString(hash.Sum(nil)) != pack.SHA256 {
		return fmt.Errorf("retention checkpoint pack changed")
	}
	return out.Close()
}

// verifyRepositoryPack proves one shared pack can restore all of its turns
// without the original repository.
func (s *GitHistoryStore) verifyRepositoryPack(ctx context.Context, dir string, pack HistoryBackupPack, turns []HistoryBackupSource) error {
	if filepath.Base(pack.File) != pack.File || pack.File != pack.SHA256+".pack" {
		return fmt.Errorf("retention checkpoint pack path is invalid")
	}
	// Beside the archive store, not inside it, so it never counts against the
	// archive capacity and does not depend on the size of the system temp dir.
	if err := os.MkdirAll(s.root, 0o700); err != nil {
		return err
	}
	root, err := os.MkdirTemp(filepath.Dir(s.root), ".history-verify-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(root) }()
	repoPath := filepath.Join(root, "verify.git")
	if err := s.ensureRepository(ctx, repoPath, pack.HashAlgorithm); err != nil {
		return err
	}
	if err := s.installPack(ctx, repoPath, filepath.Join(dir, pack.File), pack); err != nil {
		return err
	}
	commits := make([]string, 0, 2*len(turns))
	recorded := make([]*backupTurn, 0, len(turns))
	for _, turn := range turns {
		commits = append(commits, turn.StartCommitOID, turn.EndCommitOID)
		recorded = append(recorded, &backupTurn{startTree: turn.StartTreeOID, endTree: turn.EndTreeOID})
	}
	trees, err := s.commitTrees(ctx, repoPath, commits)
	if err != nil {
		return err
	}
	for _, turn := range turns {
		if trees[turn.StartCommitOID] != turn.StartTreeOID || trees[turn.EndCommitOID] != turn.EndTreeOID {
			return fmt.Errorf("%w: stored archive endpoints do not match their trees", ErrHistoryContentUnavailable)
		}
	}
	return s.streamGit(ctx, repoPath, treeInput(recorded), io.Discard, "rev-list", "--objects", "--quiet", "--stdin")
}

// PublishRetentionBackup writes a complete, self-contained checkpoint sidecar
// bound to one database image. It returns how many retained turns had already
// lost their content and are therefore not covered.
func (s *HistoryService) PublishRetentionBackup(ctx context.Context, snapshotPath, databaseSHA256 string) (int, error) {
	if s == nil || s.repository == nil || !s.store.Enabled() {
		return 0, nil
	}
	dir := historyBackupDir(snapshotPath)
	stage, err := os.MkdirTemp(filepath.Dir(snapshotPath), ".history-*")
	if err != nil {
		return 0, err
	}
	defer func() { _ = os.RemoveAll(stage) }()
	rows, err := loadSnapshotHistoryRows(ctx, snapshotPath)
	if err != nil {
		return 0, err
	}
	groups, err := s.groupBackupRows(rows)
	if err != nil {
		return 0, err
	}
	manifest := HistoryBackupManifest{
		Version: historyBackupVersion, CreatedAt: s.now().UTC(),
		DatabaseSHA256: databaseSHA256, Complete: true,
	}
	for _, group := range groups {
		if err := s.packGroup(ctx, stage, group, &manifest); err != nil {
			return 0, err
		}
	}
	sortHistoryManifest(&manifest)
	manifest.InventoryDigest = historyInventoryDigest(manifest)
	encoded, err := json.Marshal(manifest)
	if err != nil {
		return 0, err
	}
	if err := os.WriteFile(filepath.Join(stage, "manifest.json"), encoded, 0o600); err != nil {
		return 0, err
	}
	if err := os.RemoveAll(dir); err != nil {
		return 0, err
	}
	return len(manifest.Unavailable), os.Rename(stage, dir)
}

func sortHistoryManifest(manifest *HistoryBackupManifest) {
	sort.Slice(manifest.Sources, func(i, j int) bool {
		return historySourceKey(manifest.Sources[i]) < historySourceKey(manifest.Sources[j])
	})
	sort.Slice(manifest.Packs, func(i, j int) bool { return manifest.Packs[i].SHA256 < manifest.Packs[j].SHA256 })
	sort.Slice(manifest.Unavailable, func(i, j int) bool {
		return manifest.Unavailable[i].ChangeSetID+manifest.Unavailable[i].CheckoutID+manifest.Unavailable[i].RepositoryID <
			manifest.Unavailable[j].ChangeSetID+manifest.Unavailable[j].CheckoutID+manifest.Unavailable[j].RepositoryID
	})
}

func turnsByPack(manifest HistoryBackupManifest) map[string][]HistoryBackupSource {
	out := make(map[string][]HistoryBackupSource, len(manifest.Packs))
	for _, turn := range manifest.Sources {
		out[turn.PackSHA256] = append(out[turn.PackSHA256], turn)
	}
	return out
}

func (s *HistoryService) verifyRepositoryPacks(ctx context.Context, dir string, manifest HistoryBackupManifest) error {
	byPack := turnsByPack(manifest)
	if len(byPack) != len(manifest.Packs) {
		return fmt.Errorf("retention backup checkpoint packs do not match its turns")
	}
	listed := make(map[string]bool, len(manifest.Packs))
	for _, pack := range manifest.Packs {
		turns := byPack[pack.SHA256]
		if len(turns) == 0 || listed[pack.SHA256] {
			return fmt.Errorf("retention backup checkpoint packs do not match its turns")
		}
		listed[pack.SHA256] = true
		if err := s.store.verifyRepositoryPack(ctx, dir, pack, turns); err != nil {
			return err
		}
	}
	return nil
}

// restoreRepositoryPacks installs each pack once per retained source and then
// records the refs of its turns.
func (s *HistoryService) restoreRepositoryPacks(ctx context.Context, dir string, manifest HistoryBackupManifest) error {
	byPack := turnsByPack(manifest)
	for _, pack := range manifest.Packs {
		bySource := make(map[string][]HistoryBackupSource)
		for _, turn := range byPack[pack.SHA256] {
			sourceID := s.store.sourceKey(turn.RepositoryID, turn.CheckoutID)
			bySource[sourceID] = append(bySource[sourceID], turn)
		}
		for sourceID, turns := range bySource {
			if err := s.store.restoreSource(ctx, sourceID, dir, pack, turns); err != nil {
				return err
			}
		}
	}
	if !s.store.HasCapacity(ctx, 0) {
		logger.Default().Warn("restored turn history exceeds the archive limit; new turns will not be archived",
			zap.Int64("limit_bytes", maxHistoryArchiveInstallationBytes))
	}
	return nil
}

func (s *GitHistoryStore) restoreSource(
	ctx context.Context, sourceID, dir string, pack HistoryBackupPack, turns []HistoryBackupSource,
) error {
	defer s.lockSource(sourceID)()
	repoPath := s.repositoryPath(sourceID)
	if err := s.ensureRepository(ctx, repoPath, pack.HashAlgorithm); err != nil {
		return err
	}
	if err := s.installPack(ctx, repoPath, filepath.Join(dir, pack.File), pack); err != nil {
		return err
	}
	for _, turn := range turns {
		if !validArchiveIdentity(turn.ChangeSetID) || !validArchiveIdentity(turn.CheckoutID) {
			return fmt.Errorf("%w: invalid archive identity", ErrHistoryContentUnavailable)
		}
		if err := s.ensureArchiveRefs(ctx, repoPath, ArchiveReceipt{
			StartRef:       historyRef(turn.ChangeSetID, turn.CheckoutID, "start"),
			EndRef:         historyRef(turn.ChangeSetID, turn.CheckoutID, "end"),
			StartCommitOID: turn.StartCommitOID, EndCommitOID: turn.EndCommitOID,
		}); err != nil {
			return err
		}
	}
	return nil
}
