package manifest

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

const (
	subscriptionSourceCapability = "agent_subscription_sources"
	maxSubscriptionSources       = 16
	maxSubscriptionEvents        = 16
	maxTerminalEvents            = 8
	maxSubscriptionLabelLength   = 200
	maxSubscriptionKeyLength     = 256
)

// SubscriptionSource declares one plugin-owned kind of watchable target.
type SubscriptionSource struct {
	Key            string                    `yaml:"key" json:"key"`
	Label          string                    `yaml:"label" json:"label"`
	LabelKey       string                    `yaml:"label_key,omitempty" json:"label_key,omitempty"`
	Description    string                    `yaml:"description" json:"description"`
	DescriptionKey string                    `yaml:"description_key,omitempty" json:"description_key,omitempty"`
	Events         []SubscriptionSourceEvent `yaml:"events" json:"events"`
	TerminalEvents []SubscriptionSourceEvent `yaml:"terminal_events,omitempty" json:"terminal_events,omitempty"`
	RefSchema      map[string]any            `yaml:"ref_schema" json:"ref_schema"`
}

// SubscriptionSourceEvent declares an event emitted for a source target.
type SubscriptionSourceEvent struct {
	Name     string `yaml:"name" json:"name"`
	Label    string `yaml:"label" json:"label"`
	LabelKey string `yaml:"label_key,omitempty" json:"label_key,omitempty"`
}

func (m *Manifest) validateSubscriptionSources() []error {
	if len(m.SubscriptionSources) == 0 {
		return nil
	}

	var errs []error
	if len(m.SubscriptionSources) > maxSubscriptionSources {
		errs = append(errs, fmt.Errorf("subscription_sources must declare at most %d sources", maxSubscriptionSources))
	}
	if !m.IsManaged() {
		errs = append(errs, fmt.Errorf("subscription_sources require runtime.type binary"))
	}
	if !m.Capabilities.CanWrite(subscriptionSourceCapability) {
		errs = append(errs, fmt.Errorf("subscription_sources require capabilities.api_write: %s", subscriptionSourceCapability))
	}

	seen := make(map[string]struct{}, len(m.SubscriptionSources))
	for _, source := range m.SubscriptionSources {
		errs = append(errs, validateSubscriptionSource(source, seen)...)
	}
	return errs
}

func validateSubscriptionSource(source SubscriptionSource, seen map[string]struct{}) []error {
	var errs []error
	if !actionKeyPattern.MatchString(source.Key) {
		errs = append(errs, fmt.Errorf("subscription source %q has an invalid key", source.Key))
	} else if _, exists := seen[source.Key]; exists {
		errs = append(errs, fmt.Errorf("subscription source %q has a duplicate key", source.Key))
	}
	seen[source.Key] = struct{}{}

	prefix := fmt.Sprintf("subscription source %q", source.Key)
	errs = append(errs, validateSubscriptionText(prefix, "label", source.Label)...)
	errs = append(errs, validateSubscriptionText(prefix, "description", source.Description)...)
	if !validSubscriptionLocalizationKey(source.LabelKey) || !validSubscriptionLocalizationKey(source.DescriptionKey) {
		errs = append(errs, fmt.Errorf("%s has an invalid localization key", prefix))
	}
	if len(source.Events) == 0 || len(source.Events) > maxSubscriptionEvents {
		errs = append(errs, fmt.Errorf("%s must declare 1-%d events", prefix, maxSubscriptionEvents))
	}
	if len(source.TerminalEvents) > maxTerminalEvents {
		errs = append(errs, fmt.Errorf("%s must declare at most %d terminal events", prefix, maxTerminalEvents))
	}
	seenEvents := make(map[string]struct{}, len(source.Events)+len(source.TerminalEvents))
	errs = append(errs, validateSubscriptionEvents(prefix, source.Events, seenEvents)...)
	errs = append(errs, validateSubscriptionEvents(prefix, source.TerminalEvents, seenEvents)...)
	if !validAutomationSchema(source.RefSchema) {
		errs = append(errs, fmt.Errorf("%s has an invalid ref_schema", prefix))
	}
	return errs
}

func validateSubscriptionEvents(prefix string, events []SubscriptionSourceEvent, seen map[string]struct{}) []error {
	var errs []error
	for _, event := range events {
		if !actionKeyPattern.MatchString(event.Name) {
			errs = append(errs, fmt.Errorf("%s has an invalid event name %q", prefix, event.Name))
		} else if _, exists := seen[event.Name]; exists {
			errs = append(errs, fmt.Errorf("%s has a duplicate event name %q", prefix, event.Name))
		}
		seen[event.Name] = struct{}{}
		eventPrefix := fmt.Sprintf("%s event %q", prefix, event.Name)
		errs = append(errs, validateSubscriptionText(eventPrefix, "label", event.Label)...)
		if !validSubscriptionLocalizationKey(event.LabelKey) {
			errs = append(errs, fmt.Errorf("%s has an invalid localization key", eventPrefix))
		}
	}
	return errs
}

func validateSubscriptionText(prefix, field, value string) []error {
	if strings.TrimSpace(value) == "" || !utf8.ValidString(value) || utf8.RuneCountInString(value) > maxSubscriptionLabelLength {
		return []error{fmt.Errorf("%s %s must be 1-%d characters", prefix, field, maxSubscriptionLabelLength)}
	}
	return nil
}

func validSubscriptionLocalizationKey(value string) bool {
	return value == "" || (strings.TrimSpace(value) == value && utf8.ValidString(value) && len(value) <= maxSubscriptionKeyLength)
}
