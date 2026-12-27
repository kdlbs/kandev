package mcpconfig

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// SetSecretBindingValidator validates visible metadata without resolving secret values.
func (s *CatalogService) SetSecretBindingValidator(validator func(context.Context, string, string) error) {
	s.secretBindingValidator = validator
}

func (s *CatalogService) validateChangedSecretBindings(ctx context.Context, current, candidate *MCPServerDefinition) error {
	if s.secretBindingValidator == nil {
		return nil
	}
	previous := make(map[MCPSecretBinding]bool)
	if sameSecretBindingDestination(current, candidate) {
		for _, binding := range current.SecretBindings {
			previous[binding] = true
		}
	}
	for _, binding := range candidate.SecretBindings {
		if previous[binding] {
			continue
		}
		if err := s.secretBindingValidator(ctx, candidate.WorkspaceID, binding.SecretID); err != nil {
			return fmt.Errorf("%w: secret binding is unavailable", ErrMCPInvalidDefinition)
		}
	}
	return nil
}

func sameSecretBindingDestination(current, candidate *MCPServerDefinition) bool {
	if current == nil || candidate == nil || current.ExecutionMode != candidate.ExecutionMode || current.Transport != candidate.Transport {
		return false
	}
	if current.Transport != ServerTypeStdio {
		return current.Configuration.URL == candidate.Configuration.URL &&
			maps.Equal(current.Configuration.Headers, candidate.Configuration.Headers)
	}
	currentServer, err := serverForDefinition(current)
	if err != nil {
		return false
	}
	candidateServer, err := serverForDefinition(candidate)
	if err != nil {
		return false
	}
	return currentServer.Command == candidateServer.Command && slices.Equal(currentServer.Args, candidateServer.Args) && maps.Equal(currentServer.Env, candidateServer.Env)
}

func validateDefinitionBindings(definition *MCPServerDefinition) error {
	if err := validateSecretBindings(definition.SecretBindings); err != nil {
		return err
	}
	literals := definition.Configuration.Env
	if definition.ExecutionMode == ExecutionModeRemote {
		literals = definition.Configuration.Headers
	}
	destinations := make(map[string]bool, len(literals)+len(definition.SecretBindings))
	for name := range literals {
		key := bindingDestination(definition, name)
		if !validBindingDestination(definition, name) || destinations[key] {
			return fmt.Errorf("%w: invalid or duplicate input destination", ErrMCPInvalidDefinition)
		}
		destinations[key] = true
	}
	for _, binding := range definition.SecretBindings {
		key := bindingDestination(definition, binding.InputName)
		if !validBindingDestination(definition, binding.InputName) || destinations[key] {
			return fmt.Errorf("%w: invalid or duplicate input destination", ErrMCPInvalidDefinition)
		}
		destinations[key] = true
	}
	return nil
}

func bindingDestination(definition *MCPServerDefinition, name string) string {
	if definition.ExecutionMode == ExecutionModeRemote {
		return strings.ToLower(name)
	}
	return name
}

func validBindingDestination(definition *MCPServerDefinition, name string) bool {
	if name == "" {
		return false
	}
	if definition.ExecutionMode != ExecutionModeRemote {
		return !strings.ContainsAny(name, "=\x00") && strings.TrimSpace(name) == name
	}
	for _, char := range name {
		if char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9' || strings.ContainsRune("!#$%&'*+-.^_`|~", char) {
			continue
		}
		return false
	}
	return true
}
