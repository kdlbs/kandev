package models

import (
	"fmt"
	"strings"
)

const (
	// PromptExportVersion is the only supported kandev_prompts document version.
	PromptExportVersion = 1
	// PromptExportType identifies the portable saved-prompt document.
	PromptExportType = "kandev_prompts"

	// Field limits, in bytes after whitespace trimming. They live here so
	// document validation and the service create path share one source.
	MaxPromptNameBytes    = 512
	MaxPromptContentBytes = 1 << 20
)

// PromptExport is the portable saved-prompt document produced by export and
// consumed by import.
type PromptExport struct {
	Version int              `json:"version" yaml:"version"`
	Type    string           `json:"type" yaml:"type"`
	Prompts []PromptPortable `json:"prompts" yaml:"prompts"`
}

// PromptPortable is one saved prompt in an export document: the only fields
// that travel between Kandev instances.
type PromptPortable struct {
	Name    string `json:"name" yaml:"name"`
	Content string `json:"content" yaml:"content"`
}

// Validate checks the whole document: version, type, every entry, and trimmed
// name uniqueness. An empty prompts list is valid. Error messages name the
// offending entry index or name so callers can relay them to operators.
func (e *PromptExport) Validate() error {
	if e.Version != PromptExportVersion {
		return fmt.Errorf("unsupported export version: %d (expected %d)", e.Version, PromptExportVersion)
	}
	if e.Type != PromptExportType {
		return fmt.Errorf("unsupported export type: %q (expected %q)", e.Type, PromptExportType)
	}
	seen := make(map[string]bool, len(e.Prompts))
	for i, prompt := range e.Prompts {
		name := strings.TrimSpace(prompt.Name)
		content := strings.TrimSpace(prompt.Content)
		switch {
		case name == "":
			return fmt.Errorf("prompt %d: name is required", i)
		case content == "":
			return fmt.Errorf("prompt %d %q: content is required", i, name)
		case len(name) > MaxPromptNameBytes:
			return fmt.Errorf("prompt %d %q: name exceeds %d bytes", i, name, MaxPromptNameBytes)
		case len(content) > MaxPromptContentBytes:
			return fmt.Errorf("prompt %d %q: content exceeds %d bytes", i, name, MaxPromptContentBytes)
		}
		if seen[name] {
			return fmt.Errorf("prompt %d: duplicate name %q", i, name)
		}
		seen[name] = true
	}
	return nil
}
