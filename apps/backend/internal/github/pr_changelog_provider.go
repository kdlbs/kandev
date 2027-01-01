package github

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

const prChangelogMetadataQuery = `query PRChangelogMetadata($owner: String!, $repo: String!, $number: Int!) {
  repository(owner: $owner, name: $repo) {
    optIn: object(expression: "HEAD:.github/pr-changelog") { __typename }
    pullRequest(number: $number) {
      state headRefOid baseRefOid changedFiles headRefName
      headRef { id }
      headRepository { nameWithOwner viewerPermission defaultBranchRef { name } }
      mergeCommit { oid parents(first: 1) { totalCount } }
    }
  }
}`

const (
	prChangelogOpen            = "OPEN"
	prChangelogMerged          = "MERGED"
	prChangelogAddedFile       = "added"
	prChangelogWritePermission = "WRITE"
	changelogVarHead           = "head"
	changelogVarNumber         = "number"
	changelogVarOwner          = "owner"
	changelogVarRepo           = "repo"
	changelogVarPath           = "path"
	changelogVarRef            = "ref"
	changelogVarContents       = "contents"
	changelogVarExpression     = "expression"
)

type prChangelogPR struct {
	State        string `json:"state"`
	HeadRefOID   string `json:"headRefOid"`
	BaseRefOID   string `json:"baseRefOid"`
	HeadRefName  string `json:"headRefName"`
	ChangedFiles int    `json:"changedFiles"`
	HeadRef      struct {
		ID string `json:"id"`
	} `json:"headRef"`
	HeadRepository struct {
		NameWithOwner    string `json:"nameWithOwner"`
		ViewerPermission string `json:"viewerPermission"`
		DefaultBranchRef struct {
			Name string `json:"name"`
		} `json:"defaultBranchRef"`
	} `json:"headRepository"`
	MergeCommit struct {
		OID     string `json:"oid"`
		Parents struct {
			TotalCount int `json:"totalCount"`
		} `json:"parents"`
	} `json:"mergeCommit"`
}

func (pr prChangelogPR) writable() bool {
	switch pr.HeadRepository.ViewerPermission {
	case "ADMIN", "MAINTAIN", prChangelogWritePermission:
		return pr.State == prChangelogOpen && pr.HeadRef.ID != "" && pr.HeadRefName != "" &&
			pr.HeadRepository.DefaultBranchRef.Name != "" &&
			pr.HeadRepository.DefaultBranchRef.Name != pr.HeadRefName
	default:
		return false
	}
}

func executeChangelogGraphQL[T any](ctx context.Context, exec GraphQLExecutor, query string, vars map[string]any) (T, error) {
	var response struct {
		Data   T
		Errors []json.RawMessage
	}
	err := exec.ExecuteGraphQL(ctx, query, vars, &response)
	if err != nil || len(response.Errors) > 0 {
		return response.Data, errPRChangelogProvider
	}
	return response.Data, nil
}

func readPRChangelogMetadata(ctx context.Context, exec GraphQLExecutor, ref prChangelogRef) (prChangelogPR, error) {
	vars := map[string]any{changelogVarOwner: ref.owner, changelogVarRepo: ref.repo, changelogVarNumber: ref.number}
	type result struct {
		Repository struct {
			OptIn struct {
				Type string `json:"__typename"`
			}
			PullRequest *prChangelogPR
		}
	}
	response, err := executeChangelogGraphQL[result](ctx, exec, prChangelogMetadataQuery, vars)
	if err != nil {
		return prChangelogPR{}, err
	}
	if response.Repository.OptIn.Type != "Blob" {
		return prChangelogPR{}, errPRChangelogDisabled
	}
	pr := response.Repository.PullRequest
	if pr == nil || !exactChangelogSHA(pr.HeadRefOID) {
		return prChangelogPR{}, errPRChangelogProvider
	}
	return *pr, nil
}

const prChangelogTreeQuery = `query PRChangelogTree($owner: String!, $repo: String!, $expression: String!) {
  repository(owner: $owner, name: $repo) {
    object(expression: $expression) { __typename ... on Tree { entries { name mode } } }
  }
}`

const prChangelogBlobQuery = `query PRChangelogBlob($owner: String!, $repo: String!, $expression: String!) {
  repository(owner: $owner, name: $repo) {
    object(expression: $expression) { ... on Blob { byteSize isBinary isTruncated text } }
  }
}`

func loadChangelogBlob(ctx context.Context, exec GraphQLExecutor, repository, sha, path string) ([]byte, bool, error) {
	owner, repo, ok := strings.Cut(repository, "/")
	if !ok || owner == "" || repo == "" || !exactChangelogSHA(sha) {
		return nil, false, errPRChangelogProvider
	}
	vars := map[string]any{changelogVarOwner: owner, changelogVarRepo: repo, changelogVarExpression: sha + ":.changelog"}
	type treeResult struct {
		Repository *struct {
			Object *struct {
				Type    string `json:"__typename"`
				Entries []struct {
					Name string
					Mode int
				}
			}
		}
	}
	tree, err := executeChangelogGraphQL[treeResult](ctx, exec, prChangelogTreeQuery, vars)
	if err != nil || tree.Repository == nil {
		return nil, false, errPRChangelogProvider
	}
	if tree.Repository.Object == nil {
		return nil, false, nil
	}
	if tree.Repository.Object.Type != "Tree" {
		return nil, true, errInvalidPRChangelog
	}
	for _, entry := range tree.Repository.Object.Entries {
		if ".changelog/"+entry.Name != path {
			continue
		}
		if entry.Mode != 0o100644 && entry.Mode != 0o100755 {
			return nil, true, errInvalidPRChangelog
		}
		data, err := readPRChangelogBlob(ctx, exec, vars, sha+":"+path)
		return data, true, err
	}
	return nil, false, nil
}

func readPRChangelogBlob(ctx context.Context, exec GraphQLExecutor, vars map[string]any, expression string) ([]byte, error) {
	type blobResult struct {
		Repository struct {
			Object *struct {
				ByteSize              int
				IsBinary, IsTruncated bool
				Text                  *string
			}
		}
	}
	vars[changelogVarExpression] = expression
	response, err := executeChangelogGraphQL[blobResult](ctx, exec, prChangelogBlobQuery, vars)
	if err != nil {
		return nil, err
	}
	blob := response.Repository.Object
	if blob == nil || blob.IsBinary || blob.IsTruncated || blob.Text == nil ||
		blob.ByteSize > maxPRChangelogBytes || blob.ByteSize != len(*blob.Text) {
		return nil, errInvalidPRChangelog
	}
	return []byte(*blob.Text), nil
}

const prChangelogAdd = `mutation PRChangelogAdd($ref: ID!, $head: GitObjectID!, $path: String!, $contents: Base64String!) {
  createCommitOnBranch(input: { branch: {id: $ref}, expectedHeadOid: $head,
    message: {headline: "docs: update PR changelog"},
    fileChanges: {additions: [{path: $path, contents: $contents}]} }) { commit { oid } }
}`

const prChangelogRemove = `mutation PRChangelogRemove($ref: ID!, $head: GitObjectID!, $path: String!) {
  createCommitOnBranch(input: { branch: {id: $ref}, expectedHeadOid: $head,
    message: {headline: "docs: remove PR changelog"},
    fileChanges: {deletions: [{path: $path}]} }) { commit { oid } }
}`

type prChangelogMutationResult struct {
	CreateCommitOnBranch struct {
		Commit struct {
			OID string `json:"oid"`
		} `json:"commit"`
	} `json:"createCommitOnBranch"`
}

func commitPRChangelog(ctx context.Context, exec GraphQLExecutor, pr prChangelogPR, path string, fragment *PRChangelogFragment) error {
	query := prChangelogRemove
	vars := map[string]any{changelogVarRef: pr.HeadRef.ID, changelogVarHead: pr.HeadRefOID, changelogVarPath: path}
	if fragment != nil {
		var raw bytes.Buffer
		encoder := json.NewEncoder(&raw)
		encoder.SetEscapeHTML(false)
		if err := encoder.Encode(fragment); err != nil || raw.Len() > maxPRChangelogBytes {
			return errInvalidPRChangelog
		}
		query = prChangelogAdd
		vars[changelogVarContents] = base64.StdEncoding.EncodeToString(raw.Bytes())
	}
	response, err := executeChangelogGraphQL[prChangelogMutationResult](ctx, exec, query, vars)
	if err != nil || !exactChangelogSHA(response.CreateCommitOnBranch.Commit.OID) {
		return errPRChangelogUncertain
	}
	return nil
}

var (
	errPRChangelogProvider   = errors.New("GitHub could not load PR changelog data")
	errPRChangelogDisabled   = errors.New("PR changelog is disabled for this repository")
	errPRChangelogUncertain  = errors.New("GitHub did not confirm the PR changelog write")
	errPRChangelogConflict   = errors.New("the PR changed since the changelog was loaded")
	errPRChangelogIncomplete = errors.New("GitHub did not return all changed PR files")
	errPRChangelogReadOnly   = errors.New("the PR changelog is read-only")
)

type prChangelogRef struct {
	owner, repo string
	number      int
}

func (ref prChangelogRef) path() string {
	return fmt.Sprintf(".changelog/pr-%d.json", ref.number)
}

func exactChangelogSHA(sha string) bool {
	return len(sha) == 40 && validateGitHubCommitSHA(sha) == nil
}
