package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"reflect"
)

type PRChangelogView struct {
	Path        string               `json:"path"`
	Head        string               `json:"head"`
	Fragment    *PRChangelogFragment `json:"fragment"`
	Writable    bool                 `json:"writable"`
	Invalid     bool                 `json:"invalid,omitempty"`
	ReadOnlyGit bool                 `json:"read_only_git,omitempty"`

	exists    bool
	immutable bool
}

type prChangelogSave struct {
	ExpectedHead string          `json:"expected_head"`
	Fragment     json.RawMessage `json:"fragment"`
}

func (s *Service) prChangelogClient(ctx context.Context, workspaceID, userID string, ref prChangelogRef, write bool) (*resolvedServiceClient, error) {
	if write {
		client, err := s.resolvePersonalWriteClient(ctx, workspaceID, userID, ref.owner, ref.repo)
		if err != nil {
			return nil, err
		}
		if !isPersonalChangelogClient(client, userID) {
			return nil, errPRChangelogReadOnly
		}
		return client, nil
	}
	client, err := s.resolvePersonalReadClient(ctx, workspaceID, userID, ref.owner, ref.repo)
	if errors.Is(err, ErrGitHubPersonalRequired) || errors.Is(err, ErrGitHubConnectionInvalid) {
		return s.resolveAutomationClient(ctx, workspaceID, ref.owner, ref.repo)
	}
	return client, err
}

func isPersonalChangelogClient(client *resolvedServiceClient, userID string) bool {
	return userID != "" && client.Principal.Kind == AuthPrincipalHuman && client.Principal.UserID == userID
}

func (s *Service) prChangelogForWorkspace(ctx context.Context, workspaceID, userID string, ref prChangelogRef, save *prChangelogSave) (*PRChangelogView, error) {
	client, err := s.prChangelogClient(ctx, workspaceID, userID, ref, save != nil)
	if err != nil {
		return nil, err
	}
	ctx = withGitHubOperationFence(ctx, s, workspaceID, client)
	exec, err := prChangelogExecutorFor(client.Client, ref)
	if err != nil {
		return nil, errPRChangelogProvider
	}
	pr, err := readPRChangelogMetadata(ctx, exec, ref)
	if err != nil {
		return nil, err
	}
	view, err := loadPRChangelog(ctx, client.Client, exec, pr, ref)
	if err != nil {
		return nil, err
	}
	view.Writable = pr.writable() && !view.immutable && isPersonalChangelogClient(client, userID)
	view.ReadOnlyGit = pr.State == prChangelogOpen && !view.Writable
	if save == nil {
		return view, s.requireCurrentHost(ctx, workspaceID, client)
	}
	return savePRChangelog(ctx, client.Client, exec, ref, pr, view, *save)
}

func loadPRChangelog(ctx context.Context, client Client, exec GraphQLExecutor, pr prChangelogPR, ref prChangelogRef) (*PRChangelogView, error) {
	source, repository := pr.HeadRefOID, pr.HeadRepository.NameWithOwner
	files, err := changelogChangedFiles(ctx, client, pr, ref)
	if err != nil {
		return nil, err
	}
	if pr.State == prChangelogMerged {
		source, repository = pr.MergeCommit.OID, ref.owner+"/"+ref.repo
	}
	view := &PRChangelogView{Path: ref.path(), Head: source}
	if pr.State != prChangelogMerged {
		// The changed-file listing must describe the same head as the fragment.
		current, err := readPRChangelogMetadata(ctx, exec, ref)
		if err != nil {
			return nil, err
		}
		if current != pr {
			return nil, errPRChangelogConflict
		}
	}
	if pr.State == prChangelogMerged && !containsAddedPRFragment(files, view.Path) {
		return view, nil
	}
	if repository == "" {
		repository = ref.owner + "/" + ref.repo
	}
	err = fillPRChangelogView(ctx, exec, view, files, repository)
	return view, err
}

func containsAddedPRFragment(files []PRFile, path string) bool {
	for _, file := range files {
		if file.Filename == path && file.Status == prChangelogAddedFile {
			return true
		}
	}
	return false
}

func hasUnownedChangelogChange(files []PRFile, ownPath string) bool {
	for _, file := range files {
		if (changelogPath(file.Filename) || changelogPath(file.OldPath)) &&
			(file.Filename != ownPath || file.Status != prChangelogAddedFile) {
			return true
		}
	}
	return false
}

func fillPRChangelogView(ctx context.Context, exec GraphQLExecutor, view *PRChangelogView, files []PRFile, repository string) error {
	view.immutable = hasUnownedChangelogChange(files, view.Path)
	view.Invalid = view.immutable
	raw, exists, err := loadChangelogBlob(ctx, exec, repository, view.Head, view.Path)
	view.exists = exists
	if err != nil && !errors.Is(err, errInvalidPRChangelog) {
		return err
	}
	if err != nil || (exists && !containsAddedPRFragment(files, view.Path)) {
		view.Invalid = true
		view.immutable = view.immutable || (exists && !containsAddedPRFragment(files, view.Path))
		return nil
	}
	if exists {
		view.Fragment, err = decodePRChangelog(raw)
		view.Invalid = view.Invalid || err != nil
	}
	return nil
}

func changelogChangedFiles(ctx context.Context, client Client, pr prChangelogPR, ref prChangelogRef) ([]PRFile, error) {
	if pr.State == prChangelogMerged {
		if pr.MergeCommit.Parents.TotalCount != 1 {
			return nil, nil
		}
		detail, err := client.GetPRCommitDetail(ctx, ref.owner, ref.repo, pr.MergeCommit.OID)
		if err != nil {
			return nil, errPRChangelogProvider
		}
		if len(detail.Files) >= 3000 {
			return nil, errPRChangelogIncomplete
		}
		return detail.Files, nil
	}
	files, err := client.ListPRFiles(ctx, ref.owner, ref.repo, ref.number)
	if err != nil {
		return nil, errPRChangelogProvider
	}
	if len(files) != pr.ChangedFiles {
		return nil, errPRChangelogIncomplete
	}
	return files, nil
}

func savePRChangelog(ctx context.Context, client Client, exec GraphQLExecutor, ref prChangelogRef, pr prChangelogPR, view *PRChangelogView, save prChangelogSave) (*PRChangelogView, error) {
	if !view.Writable {
		return view, errPRChangelogReadOnly
	}
	if save.ExpectedHead != view.Head {
		return view, errPRChangelogConflict
	}
	var fragment *PRChangelogFragment
	if !bytes.Equal(save.Fragment, []byte("null")) {
		var err error
		fragment, err = decodePRChangelog(save.Fragment)
		if err != nil {
			return view, err
		}
	}
	if !view.Invalid && reflect.DeepEqual(view.Fragment, fragment) || fragment == nil && !view.exists {
		return view, nil
	}
	if err := commitPRChangelog(ctx, exec, pr, view.Path, fragment); err != nil {
		return refreshPRChangelogConflict(ctx, client, exec, ref, pr, view, err)
	}
	current, err := readPRChangelogMetadata(ctx, exec, ref)
	if err != nil {
		return view, errPRChangelogUncertain
	}
	next, err := loadPRChangelog(ctx, client, exec, current, ref)
	if err != nil || next.Invalid || !reflect.DeepEqual(next.Fragment, fragment) {
		return view, errPRChangelogUncertain
	}
	next.Writable = current.writable() && !next.immutable
	return next, nil
}

func refreshPRChangelogConflict(ctx context.Context, client Client, exec GraphQLExecutor, ref prChangelogRef, prior prChangelogPR, view *PRChangelogView, writeErr error) (*PRChangelogView, error) {
	current, err := readPRChangelogMetadata(ctx, exec, ref)
	if err != nil || current == prior {
		return view, writeErr
	}
	next, err := loadPRChangelog(ctx, client, exec, current, ref)
	if err != nil {
		return &PRChangelogView{Head: current.HeadRefOID, Path: ref.path()}, errPRChangelogConflict
	}
	next.Writable = current.writable() && !next.immutable
	return next, errPRChangelogConflict
}

func prChangelogExecutorFor(client Client, ref prChangelogRef) (GraphQLExecutor, error) {
	if stub, ok := client.(interface {
		changelogExecutor(prChangelogRef) GraphQLExecutor
	}); ok {
		return stub.changelogExecutor(ref), nil
	}
	return graphQLExecutorFor(client)
}
