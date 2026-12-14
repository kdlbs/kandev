package dto

import (
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

const (
	// TaskProjectionSummary marks a bounded multi-task list projection.
	TaskProjectionSummary = "summary"
	// MaxListDescriptionRunes is the maximum description prefix carried by a
	// summary row.
	MaxListDescriptionRunes = 512
)

// ProjectTaskListSummary returns a bounded projection of dto for board,
// sidebar, task-list, and boot payloads. Canonical single-task reads never call
// this function.
func ProjectTaskListSummary(dto TaskDTO) TaskDTO {
	dto.Projection = TaskProjectionSummary
	if truncated, didTruncate := truncateDescriptionRunes(dto.Description, MaxListDescriptionRunes); didTruncate {
		dto.Description = truncated
		dto.DescriptionTruncated = true
	} else {
		dto.DescriptionTruncated = false
	}
	dto.Metadata = models.ListTaskMetadata(dto.Metadata)
	if len(dto.Repositories) > 0 {
		repositories := make([]TaskRepositoryDTO, len(dto.Repositories))
		copy(repositories, dto.Repositories)
		for index := range repositories {
			repositories[index].Metadata = nil
			repositories[index].CheckoutOptions = nil
		}
		dto.Repositories = repositories
	}
	return dto
}

// ProjectTaskListSummaries projects each row. It always returns a non-nil slice
// so JSON encodes an empty list as [].
func ProjectTaskListSummaries(dtos []TaskDTO) []TaskDTO {
	projected := make([]TaskDTO, 0, len(dtos))
	for _, dto := range dtos {
		projected = append(projected, ProjectTaskListSummary(dto))
	}
	return projected
}

func truncateDescriptionRunes(description string, maxRunes int) (string, bool) {
	if maxRunes <= 0 {
		return "", description != ""
	}
	runes := []rune(description)
	if len(runes) <= maxRunes {
		return description, false
	}
	return string(runes[:maxRunes]), true
}
