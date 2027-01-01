package models

import (
	"bytes"
	"encoding/json"
	"fmt"

	"gopkg.in/yaml.v3"
)

type EarlyStopRecipient string

const (
	EarlyStopThenUser         EarlyStopRecipient = "user"
	EarlyStopThenInitialAgent EarlyStopRecipient = "initial_agent"
)

// EarlyStopPolicy controls bounded continuation after a signal-gated turn ends.
type EarlyStopPolicy struct {
	MaxContinues int                `json:"max_continues" yaml:"max_continues"`
	Then         EarlyStopRecipient `json:"then" yaml:"then"`
}

func (p *EarlyStopPolicy) UnmarshalJSON(data []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	for key, raw := range fields {
		switch key {
		case "max_continues", "then":
		default:
			return fmt.Errorf("early_stop contains unknown field %q", key)
		}
		if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			return fmt.Errorf("early_stop.%s must not be null", key)
		}
	}
	type plain EarlyStopPolicy
	var decoded plain
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	*p = EarlyStopPolicy(decoded)
	return nil
}

func (p *EarlyStopPolicy) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind != yaml.MappingNode {
		return fmt.Errorf("early_stop must be an object")
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		key, value := node.Content[i].Value, node.Content[i+1]
		switch key {
		case "max_continues", "then":
		default:
			return fmt.Errorf("early_stop contains unknown field %q", key)
		}
		if value.ShortTag() == yamlNullTag {
			return fmt.Errorf("early_stop.%s must not be null", key)
		}
	}
	type plain EarlyStopPolicy
	var decoded plain
	if err := node.Decode(&decoded); err != nil {
		return err
	}
	*p = EarlyStopPolicy(decoded)
	return nil
}

func (p EarlyStopPolicy) Validate() error {
	if p.MaxContinues < 1 || p.MaxContinues > 20 {
		return fmt.Errorf("early_stop.max_continues must be between 1 and 20")
	}
	switch p.Then {
	case EarlyStopThenUser, EarlyStopThenInitialAgent:
		return nil
	default:
		return fmt.Errorf("early_stop.then must be user or initial_agent")
	}
}

func CloneEarlyStopPolicy(policy *EarlyStopPolicy) *EarlyStopPolicy {
	if policy == nil {
		return nil
	}
	copy := *policy
	return &copy
}
