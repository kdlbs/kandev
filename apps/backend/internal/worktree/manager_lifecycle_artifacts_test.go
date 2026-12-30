package worktree

import "testing"

// Checkouts must not land in the task artifact folder, because archive and
// delete remove that folder with everything in it.
func TestValidateTaskRelativeWorktreeRequestRefusesArtifactFolder(t *testing.T) {
	tests := []struct {
		name    string
		rel     string
		wantErr bool
	}{
		{name: "folder itself", rel: ".kandev-artifacts", wantErr: true},
		{name: "checkout inside folder", rel: ".kandev-artifacts/repo", wantErr: true},
		{name: "repository checkout", rel: "widgets"},
		{name: "nested layout", rel: ".claude/worktrees/fix-b"},
		{name: "folder name inside checkout", rel: "widgets/.kandev-artifacts"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := validateTaskRelativeWorktreeRequest(CreateRequest{
				TaskDirName: "task-1", WorkspaceRelativePath: tt.rel,
			})
			if (err != nil) != tt.wantErr {
				t.Fatalf("validate(%q) error = %v, want error %v", tt.rel, err, tt.wantErr)
			}
		})
	}
}
