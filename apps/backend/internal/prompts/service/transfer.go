package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"go.uber.org/zap"
	"gopkg.in/yaml.v3"

	"github.com/kandev/kandev/internal/prompts/models"
	promptstore "github.com/kandev/kandev/internal/prompts/store"
)

// MaxImportDocumentBytes is the product import limit in bytes. HTTP caps the
// encoded request body at this size; the MCP handler checks the decoded
// document against the same bound before parsing.
const MaxImportDocumentBytes = 8 << 20

// ImportResult holds the outcome of a prompt document import. Both slices keep
// document order and are never null.
type ImportResult struct {
	Created []string `json:"created"`
	Skipped []string `json:"skipped"`
}

// ParsePromptExport decodes one YAML or JSON document into the typed export.
// JSON is valid YAML, so one decode path serves both entry points.
func ParsePromptExport(text string) (*models.PromptExport, error) {
	decoder := yaml.NewDecoder(strings.NewReader(text))
	var document models.PromptExport
	if err := decoder.Decode(&document); err != nil {
		return nil, fmt.Errorf("invalid document: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err != nil {
			return nil, fmt.Errorf("invalid trailing document: %w", err)
		}
		return nil, errors.New("multiple YAML documents are not supported")
	}
	return &document, nil
}

// ExportPrompts builds the portable document. A nil names list exports every
// saved prompt in list order; a non-nil list exports those names, still in
// list order, and fails with ErrPromptNotFound for an unknown name.
func (s *Service) ExportPrompts(ctx context.Context, names []string) (*models.PromptExport, error) {
	prompts, err := s.repo.ListPrompts(ctx)
	if err != nil {
		return nil, err
	}
	if names == nil {
		return buildPromptExport(prompts), nil
	}
	wanted := make(map[string]bool, len(names))
	for _, name := range names {
		wanted[name] = true
	}
	selected := make([]*models.Prompt, 0, len(wanted))
	for _, prompt := range prompts {
		if prompt != nil && wanted[prompt.Name] {
			selected = append(selected, prompt)
		}
	}
	if len(selected) < len(wanted) {
		return nil, ErrPromptNotFound
	}
	return buildPromptExport(selected), nil
}

// ExportPrompt builds a one-prompt document by prompt ID.
func (s *Service) ExportPrompt(ctx context.Context, promptID string) (*models.PromptExport, error) {
	prompt, err := s.GetPromptByID(ctx, promptID)
	if err != nil {
		return nil, err
	}
	return buildPromptExport([]*models.Prompt{prompt}), nil
}

func buildPromptExport(prompts []*models.Prompt) *models.PromptExport {
	portable := make([]models.PromptPortable, 0, len(prompts))
	for _, prompt := range prompts {
		if prompt == nil {
			continue
		}
		portable = append(portable, models.PromptPortable{Name: prompt.Name, Content: prompt.Content})
	}
	return &models.PromptExport{
		Version: models.PromptExportVersion,
		Type:    models.PromptExportType,
		Prompts: portable,
	}
}

// ImportPrompts validates the whole document, creates each new name as a
// manual prompt, and skips existing names without changing them. It publishes
// one change event whenever at least one prompt stayed created, including when
// a later write fails: committed rows survive, so clients must refresh. A
// list-limit rejection removes prompts that still match their original manual
// revisions. If a concurrent change prevents cleanup, those rows survive and
// the service publishes a change event. Validation failures and the list-limit
// pre-check create nothing.
func (s *Service) ImportPrompts(ctx context.Context, document *models.PromptExport) (*ImportResult, error) {
	if document == nil {
		return nil, fmt.Errorf("%w: document is required", ErrInvalidPrompt)
	}
	if err := document.Validate(); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidPrompt, err)
	}
	existingNames, err := s.promptImportPlan(ctx, document)
	if err != nil {
		return nil, err
	}
	result := &ImportResult{Created: []string{}, Skipped: []string{}}
	createdPrompts := make([]*models.Prompt, 0, len(document.Prompts))
	for _, entry := range document.Prompts {
		name := strings.TrimSpace(entry.Name)
		if existingNames[name] {
			result.Skipped = append(result.Skipped, name)
			continue
		}
		prompt, err := s.persistPrompt(ctx, entry.Name, entry.Content)
		if err != nil {
			if errors.Is(err, ErrPromptListLimit) {
				remaining := s.undoCreatedPrompts(ctx, createdPrompts)
				if len(remaining) == 0 {
					return nil, err
				}
				result.Created = promptNames(remaining)
				s.publishChanged(ctx)
				return result, err
			}
			// A committed create survives the failure, so clients must refresh
			// even though the document did not import completely.
			if len(result.Created) > 0 {
				s.publishChanged(ctx)
			}
			return result, err
		}
		createdPrompts = append(createdPrompts, prompt)
		result.Created = append(result.Created, name)
	}
	if len(result.Created) > 0 {
		s.publishChanged(ctx)
	}
	if s.logger != nil {
		s.logger.Info("prompts import complete",
			zap.Int("created", len(result.Created)),
			zap.Int("skipped", len(result.Skipped)))
	}
	return result, nil
}

// promptImportPlan snapshots the saved names and rejects a document that
// cannot fit before any write happens.
func (s *Service) promptImportPlan(ctx context.Context, document *models.PromptExport) (map[string]bool, error) {
	existing, err := s.repo.ListPrompts(ctx)
	if err != nil {
		return nil, err
	}
	existingNames := make(map[string]bool, len(existing))
	for _, prompt := range existing {
		if prompt != nil {
			existingNames[strings.TrimSpace(prompt.Name)] = true
		}
	}
	creating := 0
	for _, entry := range document.Prompts {
		if !existingNames[strings.TrimSpace(entry.Name)] {
			creating++
		}
	}
	if len(existing)+creating > promptstore.MaxPromptListItems {
		return nil, ErrPromptListLimit
	}
	return existingNames, nil
}

// undoCreatedPrompts deletes unchanged manual rows and returns rows that
// survived a concurrent change or a failed delete.
func (s *Service) undoCreatedPrompts(ctx context.Context, prompts []*models.Prompt) []*models.Prompt {
	remaining := make([]*models.Prompt, 0, len(prompts))
	for _, prompt := range prompts {
		deleted, err := s.repo.DeletePromptIfUnchanged(ctx, prompt)
		if err != nil {
			remaining = append(remaining, prompt)
			if s.logger != nil {
				s.logger.Error("failed to undo imported prompt",
					zap.String("prompt_id", prompt.ID), zap.Error(err))
			}
			continue
		}
		if !deleted {
			remaining = append(remaining, prompt)
		}
	}
	return remaining
}

func promptNames(prompts []*models.Prompt) []string {
	names := make([]string, 0, len(prompts))
	for _, prompt := range prompts {
		names = append(names, prompt.Name)
	}
	return names
}
