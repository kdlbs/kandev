package models

import "testing"

// @covers AC-TASKS-CROSS-WORKSPACE-TRANSFER-001.7
// @covers AC-TASKS-CROSS-WORKSPACE-TRANSFER-001.9
func TestCompareTaskTransferProviderIdentity(t *testing.T) {
	registration := func(provider, host, scope, id string) TaskTransferRepositoryRegistration {
		return TaskTransferRepositoryRegistration{Provider: provider, ProviderHost: host, ProviderScope: scope,
			ProviderRepoID: id, ProviderOwner: "acme", ProviderName: "widgets"}
	}
	cases := []struct {
		name        string
		left, right TaskTransferRepositoryRegistration
		want        TaskTransferIdentityComparison
	}{
		{"scoped against no id is unproved",
			registration("github", "", "github.com", "42"), registration("github", "", "", ""), TaskTransferIdentityUnproved},
		{"scoped against bare same id is unproved",
			registration("github", "", "github.com", "42"), registration("github", "", "", "42"), TaskTransferIdentityUnproved},
		{"scoped equal ids match",
			registration("github", "", "github.com", "42"), registration("github", "", "github.com", "42"), TaskTransferIdentityMatch},
		{"scoped different ids mismatch",
			registration("github", "", "github.com", "42"), registration("github", "", "github.com", "43"), TaskTransferIdentityMismatch},
		{"bare ids on an equivalent normalized host match",
			registration("github", "https://GitHub.com/", "", "42"), registration("github", "", "", "42"), TaskTransferIdentityMatch},
		{"bare ids on different hosts mismatch",
			registration("github", "https://ghe.example.com", "", "42"), registration("github", "", "", "42"), TaskTransferIdentityMismatch},
		{"bare ids on the default GitLab origin match",
			registration("gitlab", "", "", "7"), registration("gitlab", "https://gitlab.com", "", "7"), TaskTransferIdentityMatch},
		{"unscoped one-sided id falls back to names",
			registration("github", "", "", "42"), registration("github", "", "", ""), TaskTransferIdentityMatch},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := CompareTaskTransferProviderIdentity(tc.left, tc.right); got != tc.want {
				t.Fatalf("compare = %d, want %d", got, tc.want)
			}
			if got := CompareTaskTransferProviderIdentity(tc.right, tc.left); got != tc.want {
				t.Fatalf("reversed compare = %d, want %d", got, tc.want)
			}
		})
	}
}
