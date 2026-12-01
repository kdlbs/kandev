package manifest

import (
	"strings"
	"testing"
)

const sourceIssueProviderManifest = `
id: "kandev-plugin-tracker"
api_version: 1
version: "1.0.0"
display_name: "Tracker"
description: "Tracker write-back"
author: "kandev"
categories: ["connector"]

runtime:
  type: binary
  executables:
    linux-amd64: server/plugin

capabilities:
  api_read: ["source_issues"]
  api_write: ["source_issues"]

min_kandev_version: "0.106.0"
`

func TestSourceIssueProviderManifest(t *testing.T) {
	valid := sourceIssueProviderManifest + "source_issue_providers: [acme, tracker]\n"
	parsed, err := Parse([]byte(valid))
	if err != nil {
		t.Fatalf("Parse() unexpected error: %v", err)
	}
	if err := parsed.Validate(); err != nil {
		t.Fatalf("Validate() unexpected error: %v", err)
	}
	if len(parsed.SourceIssueProviders) != 2 || parsed.SourceIssueProviders[0] != "acme" {
		t.Fatalf("providers = %v", parsed.SourceIssueProviders)
	}

	for name, tc := range map[string]struct {
		body string
		want string
	}{
		"reserved jira": {
			body: "source_issue_providers: [jira]\n",
			want: "reserved",
		},
		"reserved linear": {
			body: "source_issue_providers: [linear]\n",
			want: "reserved",
		},
		"duplicate": {
			body: "source_issue_providers: [acme, acme]\n",
			want: "duplicate",
		},
		"uppercase": {
			body: "source_issue_providers: [Acme]\n",
			want: "lowercase identifier",
		},
		"whitespace": {
			body: "source_issue_providers: [\" acme \"]\n",
			want: "surrounding whitespace",
		},
		"empty": {
			body: "source_issue_providers: [\"\"]\n",
			want: "must not be empty",
		},
		"missing write capability": {
			body: "source_issue_providers: [acme]\n",
			want: "api_write",
		},
		"missing read capability": {
			body: "source_issue_providers: [acme]\n",
			want: "api_read",
		},
		"missing minimum version": {
			body: "source_issue_providers: [acme]\n",
			want: "min_kandev_version",
		},
		"static runtime": {
			body: "source_issue_providers: [acme]\n",
			want: "runtime.type binary",
		},
	} {
		t.Run(name, func(t *testing.T) {
			yaml := sourceIssueProviderManifest + tc.body
			if name == "missing write capability" {
				yaml = strings.ReplaceAll(yaml, `api_write: ["source_issues"]`, `api_write: ["tasks"]`)
			}
			if name == "missing read capability" {
				yaml = strings.ReplaceAll(yaml, `api_read: ["source_issues"]`, `api_read: ["tasks"]`)
			}
			if name == "missing minimum version" {
				yaml = strings.ReplaceAll(yaml, `min_kandev_version: "0.106.0"`, "")
			}
			if name == "static runtime" {
				yaml = strings.ReplaceAll(yaml, "runtime:\n  type: binary\n  executables:\n    linux-amd64: server/plugin\n", "")
				yaml += "base_url: \"http://localhost:9100\"\nendpoints:\n  health: /health\n  events: /events\n  webhooks: /webhooks/{webhook_key}\n"
			}
			parsed, err := Parse([]byte(yaml))
			if err == nil {
				err = parsed.Validate()
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Validate() error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestSourceIssueProviderCloneIsIndependent(t *testing.T) {
	parsed, err := Parse([]byte(sourceIssueProviderManifest + "source_issue_providers: [acme]\n"))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	clone := parsed.Clone()
	clone.SourceIssueProviders[0] = "other"
	if parsed.SourceIssueProviders[0] != "acme" {
		t.Fatal("clone mutated the original provider declaration")
	}
}
