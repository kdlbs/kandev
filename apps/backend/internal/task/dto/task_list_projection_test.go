package dto

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func TestProjectTaskListSummary(t *testing.T) {
	longDescription := strings.Repeat("é", MaxListDescriptionRunes) + "tail"
	task := TaskDTO{
		ID:          "task-1",
		Title:       "Bounded",
		Description: longDescription,
		Metadata: map[string]interface{}{
			"agent_profile_id": "profile-1",
			models.MetaKeyInitialSessionRuntimeConfig: map[string]interface{}{
				"model": "one",
			},
		},
		Repositories: []TaskRepositoryDTO{{
			ID:              "repo-1",
			Metadata:        map[string]interface{}{"large": strings.Repeat("x", 100)},
			CheckoutOptions: &models.RepositoryCheckoutOptions{},
		}},
	}

	projected := ProjectTaskListSummary(task)
	if projected.Projection != TaskProjectionSummary {
		t.Fatalf("Projection = %q, want summary", projected.Projection)
	}
	if !projected.DescriptionTruncated {
		t.Fatal("DescriptionTruncated = false, want true")
	}
	if got := utf8.RuneCountInString(projected.Description); got != MaxListDescriptionRunes {
		t.Fatalf("description runes = %d, want %d", got, MaxListDescriptionRunes)
	}
	if strings.HasSuffix(projected.Description, "tail") {
		t.Fatal("description kept text past the rune cap")
	}
	if projected.Metadata["agent_profile_id"] != "profile-1" {
		t.Fatalf("metadata agent_profile_id = %v", projected.Metadata["agent_profile_id"])
	}
	digest, _ := projected.Metadata["initial_session_runtime_config_digest"].(string)
	if len(digest) != 64 {
		t.Fatalf("digest = %q, want 64 hex chars", digest)
	}
	if _, leaked := projected.Metadata[models.MetaKeyInitialSessionRuntimeConfig]; leaked {
		t.Fatal("summary metadata leaked raw runtime config")
	}
	if projected.Repositories[0].Metadata != nil {
		t.Fatal("repository metadata was not stripped")
	}
	if projected.Repositories[0].CheckoutOptions != nil {
		t.Fatal("repository checkout options were not stripped")
	}
	if task.Metadata[models.MetaKeyInitialSessionRuntimeConfig] == nil {
		t.Fatal("ProjectTaskListSummary mutated the input metadata")
	}
}

func TestProjectTaskListSummaryShortDescriptionAndEmptyMetadata(t *testing.T) {
	projected := ProjectTaskListSummary(TaskDTO{
		ID:          "task-2",
		Description: "short",
		Metadata:    map[string]interface{}{"unknown_blob": map[string]interface{}{"x": 1}},
	})
	if projected.DescriptionTruncated {
		t.Fatal("DescriptionTruncated = true, want false")
	}
	if projected.Metadata != nil {
		t.Fatalf("Metadata = %v, want nil", projected.Metadata)
	}
	if projected.Projection != TaskProjectionSummary {
		t.Fatalf("Projection = %q, want summary even for short descriptions", projected.Projection)
	}
}
