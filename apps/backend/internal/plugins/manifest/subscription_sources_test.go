package manifest

import (
	"fmt"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

const subscriptionSourceManifestHeader = `id: kandev-plugin-subscriptions
api_version: 2
version: 1.0.0
display_name: Subscription fixture
description: Plugin subscription sources
author: kandev
categories: [automation]
`

func TestSubscriptionSourcesParseAndValidate(t *testing.T) {
	raw := subscriptionSourceManifest(true, true, sourceDeclaration("deploy", "Deployment", []string{"succeeded", "failed"}, []string{"decommissioned"}, validRefSchema()))
	parsed, err := Parse([]byte(raw))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if err := parsed.Validate(); err != nil {
		t.Fatalf("Validate valid source: %v", err)
	}
	encoded, err := yaml.Marshal(parsed)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if !strings.Contains(string(encoded), "subscription_sources:") || !strings.Contains(string(encoded), "key: deploy") {
		t.Fatalf("parsed manifest lost subscription_sources:\n%s", encoded)
	}
}

func TestSubscriptionSourcesRejectInvalidDeclarations(t *testing.T) {
	maxSources := make([]string, 17)
	for index := range maxSources {
		key := fmt.Sprintf("source-%02d", index)
		maxSources[index] = sourceDeclaration(key, "Source", []string{"updated"}, nil, validRefSchema())
	}
	maxEvents := make([]string, 17)
	for index := range maxEvents {
		maxEvents[index] = fmt.Sprintf("event-%02d", index)
	}
	maxTerminalEvents := make([]string, 9)
	for index := range maxTerminalEvents {
		maxTerminalEvents[index] = fmt.Sprintf("ended-%02d", index)
	}
	longLabel := strings.Repeat("x", 201)

	tests := []struct {
		name        string
		source      string
		writeCap    bool
		binary      bool
		wantInError string
	}{
		{name: "too many sources", source: strings.Join(maxSources, ""), writeCap: true, binary: true, wantInError: "subscription_sources"},
		{name: "duplicate key", source: sourceDeclaration("deploy", "Deployment", []string{"updated"}, nil, validRefSchema()) + sourceDeclaration("deploy", "Deployment", []string{"updated"}, nil, validRefSchema()), writeCap: true, binary: true, wantInError: "deploy"},
		{name: "invalid key", source: sourceDeclaration("Deploy Bad", "Deployment", []string{"updated"}, nil, validRefSchema()), writeCap: true, binary: true, wantInError: "Deploy Bad"},
		{name: "empty events", source: sourceDeclaration("deploy", "Deployment", nil, nil, validRefSchema()), writeCap: true, binary: true, wantInError: "deploy"},
		{name: "too many events", source: sourceDeclaration("deploy", "Deployment", maxEvents, nil, validRefSchema()), writeCap: true, binary: true, wantInError: "deploy"},
		{name: "too many terminal events", source: sourceDeclaration("deploy", "Deployment", []string{"updated"}, maxTerminalEvents, validRefSchema()), writeCap: true, binary: true, wantInError: "deploy"},
		{name: "event is also terminal", source: sourceDeclaration("deploy", "Deployment", []string{"ended"}, []string{"ended"}, validRefSchema()), writeCap: true, binary: true, wantInError: "deploy"},
		{name: "long label", source: sourceDeclaration("deploy", longLabel, []string{"updated"}, nil, validRefSchema()), writeCap: true, binary: true, wantInError: "deploy"},
		{name: "unsupported ref field", source: sourceDeclaration("deploy", "Deployment", []string{"updated"}, nil, `{"type":"object","properties":{"env":{"type":"integer"}}}`), writeCap: true, binary: true, wantInError: "deploy"},
		{name: "missing write capability", source: sourceDeclaration("deploy", "Deployment", []string{"updated"}, nil, validRefSchema()), binary: true, wantInError: "agent_subscription_sources"},
		{name: "non-binary runtime", source: sourceDeclaration("deploy", "Deployment", []string{"updated"}, nil, validRefSchema()), writeCap: true, wantInError: "runtime.type binary"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			parsed, err := Parse([]byte(subscriptionSourceManifest(test.writeCap, test.binary, test.source)))
			if err == nil {
				err = parsed.Validate()
			}
			if err == nil || !strings.Contains(err.Error(), test.wantInError) {
				t.Fatalf("Validate() error = %v, want it to contain %q", err, test.wantInError)
			}
		})
	}
}

func subscriptionSourceManifest(writeCap, binary bool, sources string) string {
	var builder strings.Builder
	builder.WriteString(subscriptionSourceManifestHeader)
	if binary {
		builder.WriteString("runtime:\n  type: binary\n  executables:\n    linux-amd64: server/plugin\n")
	} else {
		builder.WriteString("base_url: http://localhost:9000\nendpoints:\n  health: /health\n  events: /events\n  webhooks: /webhooks\n")
	}
	if writeCap {
		builder.WriteString("capabilities:\n  api_write: [agent_subscription_sources]\n")
	}
	builder.WriteString("subscription_sources:\n")
	builder.WriteString(sources)
	return builder.String()
}

func sourceDeclaration(key, label string, events, terminalEvents []string, refSchema string) string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "  - key: %q\n    label: %q\n    description: Deployment updates.\n", key, label)
	writeSourceEvents(&builder, "events", events)
	writeSourceEvents(&builder, "terminal_events", terminalEvents)
	fmt.Fprintf(&builder, "    ref_schema: %s\n", refSchema)
	return builder.String()
}

func writeSourceEvents(builder *strings.Builder, name string, events []string) {
	if len(events) == 0 {
		fmt.Fprintf(builder, "    %s: []\n", name)
		return
	}
	fmt.Fprintf(builder, "    %s:\n", name)
	for _, event := range events {
		fmt.Fprintf(builder, "      - {name: %q, label: Event}\n", event)
	}
}

func validRefSchema() string {
	return `{"type":"object","properties":{"env":{"type":"string","enum":["staging","prod"]},"service":{"type":"string"}},"required":["env","service"],"additionalProperties":false}`
}
