// Package skills hosts the office-side skill model + repo. After ADR
// 0005 Wave E the deployment logic lives in
// internal/agent/runtime/lifecycle/skill; this file exposes adapters
// that bridge office's repo and service to the runtime-tier
// SkillReader / InstructionLister interfaces.
package skills

import (
	"context"
	"encoding/json"

	"go.uber.org/zap"

	runtimeskill "github.com/kandev/kandev/internal/agent/runtime/lifecycle/skill"
	"github.com/kandev/kandev/internal/office/models"
)

// officeSkillReader wraps anything that knows how to look up an
// office Skill by id-or-slug.
type officeSkillReader interface {
	GetSkillFromConfig(ctx context.Context, idOrSlug string) (*models.Skill, error)
}

// officeInstructionLister wraps anything that lists instruction files
// for an agent_profile_id.
type officeInstructionLister interface {
	ListInstructions(ctx context.Context, agentProfileID string) ([]*models.InstructionFile, error)
}

// promptReferenceExpander appends saved-prompt definitions for the
// @name references in skill content.
type promptReferenceExpander interface {
	AppendSkillReferenceExpansions(ctx context.Context, content string, log *zap.Logger) string
}

// SkillReaderAdapter bridges an office Service / repo to the
// runtime-tier SkillReader interface used by skill.Deployer.
type SkillReaderAdapter struct {
	inner       officeSkillReader
	expander    promptReferenceExpander
	expanderLog *zap.Logger
}

// NewSkillReaderAdapter wraps an office skill reader for the runtime.
func NewSkillReaderAdapter(inner officeSkillReader) *SkillReaderAdapter {
	return &SkillReaderAdapter{inner: inner}
}

// WithPromptReferenceExpander makes delivered skill content carry the
// current definitions of the saved prompts it references. Stored skill
// content is never modified. log receives non-fatal lookup failures and may
// be nil.
func (a *SkillReaderAdapter) WithPromptReferenceExpander(expander promptReferenceExpander, log *zap.Logger) *SkillReaderAdapter {
	a.expander = expander
	a.expanderLog = log
	return a
}

// GetSkillFromConfig satisfies runtimeskill.SkillReader. Returns nil
// (no error) when the office reader is unset, which keeps the
// deployer safe to construct in environments without office wiring.
func (a *SkillReaderAdapter) GetSkillFromConfig(ctx context.Context, idOrSlug string) (*runtimeskill.Skill, error) {
	if a == nil || a.inner == nil {
		return nil, nil
	}
	sk, err := a.inner.GetSkillFromConfig(ctx, idOrSlug)
	if err != nil {
		return nil, err
	}
	if sk == nil {
		return nil, nil
	}
	content := sk.Content
	if a.expander != nil {
		content = a.expander.AppendSkillReferenceExpansions(ctx, content, a.expanderLog)
	}
	return &runtimeskill.Skill{
		Slug:          sk.Slug,
		Content:       content,
		Files:         runtimeSkillFiles(sk.FileInventory),
		SourceType:    string(sk.SourceType),
		IsSystem:      sk.IsSystem,
		ApprovalState: string(sk.ApprovalState),
	}, nil
}

type skillInventoryFile struct {
	Path    string `json:"path"`
	Content string `json:"content,omitempty"`
}

func runtimeSkillFiles(raw string) []runtimeskill.SkillFile {
	var files []skillInventoryFile
	if err := json.Unmarshal([]byte(raw), &files); err != nil {
		return nil
	}
	out := make([]runtimeskill.SkillFile, 0, len(files))
	for _, file := range files {
		if file.Path == "" || file.Content == "" {
			continue
		}
		out = append(out, runtimeskill.SkillFile{
			Path:    file.Path,
			Content: file.Content,
		})
	}
	return out
}

// InstructionListerAdapter bridges an office repo to the runtime-tier
// InstructionLister interface used by skill.Deployer.
type InstructionListerAdapter struct {
	inner officeInstructionLister
}

// NewInstructionListerAdapter wraps an office instruction lister for
// the runtime.
func NewInstructionListerAdapter(inner officeInstructionLister) *InstructionListerAdapter {
	return &InstructionListerAdapter{inner: inner}
}

// ListInstructions satisfies runtimeskill.InstructionLister. Returns
// nil when the office lister is unset.
func (a *InstructionListerAdapter) ListInstructions(ctx context.Context, agentProfileID string) ([]*runtimeskill.InstructionFile, error) {
	if a == nil || a.inner == nil {
		return nil, nil
	}
	files, err := a.inner.ListInstructions(ctx, agentProfileID)
	if err != nil {
		return nil, err
	}
	out := make([]*runtimeskill.InstructionFile, 0, len(files))
	for _, f := range files {
		if f == nil {
			continue
		}
		out = append(out, &runtimeskill.InstructionFile{
			Filename: f.Filename,
			Content:  f.Content,
			IsEntry:  f.IsEntry,
		})
	}
	return out, nil
}
