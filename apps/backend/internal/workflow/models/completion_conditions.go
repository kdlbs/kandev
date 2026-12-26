package models

import (
	"bytes"
	"encoding/json"
	"fmt"

	"gopkg.in/yaml.v3"
)

const (
	CompletionConditionsVersion       = 1
	completionConditionsHumanApproval = "human_approval"
	completionConditionsRequiredCI    = "required_ci"
	completionConditionsResolved      = "resolved_threads"
	yamlNullTag                       = "!!null"
)

type CompletionRequestState string

const (
	CompletionRequestStateOpen  CompletionRequestState = "open"
	CompletionRequestStateDraft CompletionRequestState = "draft"
	CompletionRequestStateReady CompletionRequestState = "ready"
)

// CompletionConditions describes the provider facts required before an
// automatic workflow exit can complete.
type CompletionConditions struct {
	Version         int                    `json:"version" yaml:"version"`
	State           CompletionRequestState `json:"state" yaml:"state"`
	RequiredCI      bool                   `json:"required_ci" yaml:"required_ci"`
	ResolvedThreads bool                   `json:"resolved_threads" yaml:"resolved_threads"`
	HumanApproval   bool                   `json:"human_approval" yaml:"human_approval"`
}

func (c *CompletionConditions) UnmarshalJSON(data []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	for key, raw := range fields {
		switch key {
		case "version", "state", completionConditionsRequiredCI, completionConditionsResolved, completionConditionsHumanApproval:
		default:
			return fmt.Errorf("unknown completion conditions field %q", key)
		}
		if (key == completionConditionsRequiredCI || key == completionConditionsResolved || key == completionConditionsHumanApproval) && bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			return fmt.Errorf("completion conditions field %q must be a boolean", key)
		}
	}
	type plain CompletionConditions
	var decoded plain
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	*c = CompletionConditions(decoded)
	return nil
}

func (c *CompletionConditions) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind != yaml.MappingNode {
		return fmt.Errorf("completion conditions must be an object")
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		key, value := node.Content[i].Value, node.Content[i+1]
		switch key {
		case "version", "state", completionConditionsRequiredCI, completionConditionsResolved, completionConditionsHumanApproval:
		default:
			return fmt.Errorf("unknown completion conditions field %q", key)
		}
		if (key == completionConditionsRequiredCI || key == completionConditionsResolved || key == completionConditionsHumanApproval) && value.ShortTag() == yamlNullTag {
			return fmt.Errorf("completion conditions field %q must be a boolean", key)
		}
	}
	type plain CompletionConditions
	var decoded plain
	if err := node.Decode(&decoded); err != nil {
		return err
	}
	*c = CompletionConditions(decoded)
	return nil
}

func CloneCompletionConditions(conditions *CompletionConditions) *CompletionConditions {
	if conditions == nil {
		return nil
	}
	copy := *conditions
	return &copy
}

func (c CompletionConditions) Validate() error {
	if c.Version != CompletionConditionsVersion {
		return fmt.Errorf("completion conditions version must be %d", CompletionConditionsVersion)
	}
	switch c.State {
	case CompletionRequestStateOpen, CompletionRequestStateDraft, CompletionRequestStateReady:
		return nil
	default:
		return fmt.Errorf("completion conditions state must be open, draft, or ready")
	}
}
