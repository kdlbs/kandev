package models

import (
	"strings"
	"testing"
)

func validExportDoc() *PromptExport {
	return &PromptExport{
		Version: PromptExportVersion,
		Type:    PromptExportType,
		Prompts: []PromptPortable{
			{Name: "review-checklist", Content: "Check tests, docs, and error handling."},
		},
	}
}

func TestPromptExportValidateAcceptsValidDocument(t *testing.T) {
	if err := validExportDoc().Validate(); err != nil {
		t.Fatalf("expected valid document, got %v", err)
	}
}

func TestPromptExportValidateAcceptsEmptyPrompts(t *testing.T) {
	doc := validExportDoc()
	doc.Prompts = nil
	if err := doc.Validate(); err != nil {
		t.Fatalf("empty prompts list must be valid, got %v", err)
	}
}

func TestPromptExportValidateRejectsBadVersion(t *testing.T) {
	doc := validExportDoc()
	doc.Version = 2
	err := doc.Validate()
	if err == nil || !strings.Contains(err.Error(), "version") {
		t.Fatalf("expected version error, got %v", err)
	}
}

func TestPromptExportValidateRejectsBadType(t *testing.T) {
	doc := validExportDoc()
	doc.Type = "kandev_workflow"
	err := doc.Validate()
	if err == nil || !strings.Contains(err.Error(), "kandev_prompts") {
		t.Fatalf("expected type error naming kandev_prompts, got %v", err)
	}
}

func TestPromptExportValidateRejectsInvalidEntries(t *testing.T) {
	cases := []struct {
		name    string
		entry   PromptPortable
		mustSay string
	}{
		{"empty name", PromptPortable{Name: "  ", Content: "x"}, "name"},
		{"empty content", PromptPortable{Name: "ok", Content: "\n\t "}, "content"},
		{"name too long", PromptPortable{Name: strings.Repeat("n", MaxPromptNameBytes+1), Content: "x"}, "name"},
		{"content too long", PromptPortable{Name: "ok", Content: strings.Repeat("c", MaxPromptContentBytes+1)}, "content"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := validExportDoc()
			doc.Prompts = append(doc.Prompts, tc.entry)
			err := doc.Validate()
			if err == nil || !strings.Contains(err.Error(), tc.mustSay) {
				t.Fatalf("expected error mentioning %q, got %v", tc.mustSay, err)
			}
		})
	}
}

func TestPromptExportValidateRejectsDuplicateTrimmedNames(t *testing.T) {
	doc := validExportDoc()
	doc.Prompts = append(doc.Prompts, PromptPortable{Name: " review-checklist ", Content: "different"})
	err := doc.Validate()
	if err == nil || !strings.Contains(err.Error(), "review-checklist") {
		t.Fatalf("expected duplicate-name error, got %v", err)
	}
}

func TestPromptExportValidateErrorNamesEntryIndex(t *testing.T) {
	doc := validExportDoc()
	doc.Prompts = append(doc.Prompts, PromptPortable{Name: "second", Content: ""})
	err := doc.Validate()
	if err == nil || !strings.Contains(err.Error(), "prompt 1") {
		t.Fatalf("expected error naming entry index, got %v", err)
	}
}
