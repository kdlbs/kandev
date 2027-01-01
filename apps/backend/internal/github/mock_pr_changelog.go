package github

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
)

// The mock provider uses the same PR, file, and repository fixtures as the
// rest of the mock runtime. It does not implement unrelated GraphQL queries.
type mockChangelogExecutor struct {
	client *MockClient
	ref    prChangelogRef
}

func (m *MockClient) changelogExecutor(ref prChangelogRef) GraphQLExecutor {
	return &mockChangelogExecutor{client: m, ref: ref}
}

func (m *mockChangelogExecutor) ExecuteGraphQL(_ context.Context, query string, vars map[string]any, out any) error {
	m.client.mu.Lock()
	defer m.client.mu.Unlock()
	key := prKey{Owner: m.ref.owner, Repo: m.ref.repo, Number: m.ref.number}
	pr := m.client.prs[key]
	repository := repoKey{Owner: key.Owner, Repo: key.Repo}
	if pr == nil {
		return errors.New("mock PR changelog: PR is missing")
	}
	data, err := m.response(query, vars, key, repository, pr)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(struct {
		Data any `json:"data"`
	}{Data: data})
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, out)
}

func (m *mockChangelogExecutor) response(query string, vars map[string]any, key prKey, repository repoKey, pr *PR) (any, error) {
	repo := make(map[string]any)
	switch query {
	case prChangelogMetadataQuery:
		if m.file(repository, "HEAD", ".github/pr-changelog") != nil {
			repo["optIn"] = map[string]string{"__typename": "Blob"}
		}
		data := prChangelogPR{
			State: strings.ToUpper(pr.State), HeadRefOID: pr.HeadSHA, BaseRefOID: pr.BaseSHA,
			HeadRefName: pr.HeadBranch, ChangedFiles: len(m.client.files[key]),
		}
		data.HeadRef.ID = m.ref.path()
		data.HeadRepository.NameWithOwner = key.Owner + "/" + key.Repo
		data.HeadRepository.ViewerPermission = prChangelogWritePermission
		data.HeadRepository.DefaultBranchRef.Name = defaultBranchMain
		repo["pullRequest"] = data
	case prChangelogTreeQuery, prChangelogBlobQuery:
		expression, _ := vars[changelogVarExpression].(string)
		ref, _, _ := strings.Cut(expression, ":")
		content := m.file(repository, ref, m.ref.path())
		if content != nil {
			repo["object"] = mockChangelogObject(query, m.ref.path(), content)
		}
	case prChangelogAdd, prChangelogRemove:
		return m.commit(query, vars, key, repository, pr)
	default:
		return nil, errors.New("mock PR changelog: unsupported operation")
	}
	return map[string]any{"repository": repo}, nil
}

func (m *mockChangelogExecutor) file(repo repoKey, ref, path string) []byte {
	var fallback []byte
	for _, entry := range m.client.repoFiles[repo] {
		if entry.Path != path {
			continue
		}
		if entry.Ref == ref {
			return entry.Content
		}
		if entry.Ref == "" {
			fallback = entry.Content
		}
	}
	return fallback
}

func mockChangelogObject(query, path string, content []byte) any {
	if query == prChangelogTreeQuery {
		type entry struct {
			Name string `json:"name"`
			Mode int    `json:"mode"`
		}
		return struct {
			Type    string  `json:"__typename"`
			Entries []entry `json:"entries"`
		}{Type: "Tree", Entries: []entry{{Name: strings.TrimPrefix(path, ".changelog/"), Mode: 0o100644}}}
	}
	return struct {
		ByteSize int    `json:"byteSize"`
		Text     string `json:"text"`
	}{ByteSize: len(content), Text: string(content)}
}

func (m *mockChangelogExecutor) commit(query string, vars map[string]any, key prKey, repo repoKey, pr *PR) (any, error) {
	path := m.ref.path()
	if vars[changelogVarHead] != pr.HeadSHA || vars[changelogVarPath] != path || vars[changelogVarRef] != path {
		return nil, errPRChangelogConflict
	}
	digest := sha256.Sum256([]byte(pr.HeadSHA + query))
	sha := hex.EncodeToString(digest[:20])
	var content []byte
	if query == prChangelogAdd {
		encoded, _ := vars[changelogVarContents].(string)
		var err error
		content, err = base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			return nil, err
		}
	}
	m.client.repoFiles[repo] = append(m.client.repoFiles[repo], repoFileEntry{Ref: sha, Path: path, Content: content})
	files := make([]PRFile, 0, len(m.client.files[key])+1)
	for _, f := range m.client.files[key] {
		if f.Filename != path {
			files = append(files, f)
		}
	}
	if query == prChangelogAdd {
		files = append(files, PRFile{Filename: path, Status: prChangelogAddedFile})
	}
	m.client.files[key] = files
	updated := *pr
	updated.HeadSHA = sha
	m.client.prs[key] = &updated
	m.client.prsByBranch[branchKey{Owner: key.Owner, Repo: key.Repo, Branch: pr.HeadBranch}] = &updated
	result := prChangelogMutationResult{}
	result.CreateCommitOnBranch.Commit.OID = sha
	return result, nil
}
