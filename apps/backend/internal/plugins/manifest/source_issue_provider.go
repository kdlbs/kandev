package manifest

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// SourceIssueProviderJira and SourceIssueProviderLinear are reserved provider
// IDs. The native integrations own them; a plugin cannot claim either.
const (
	SourceIssueProviderJira   = "jira"
	SourceIssueProviderLinear = "linear"

	sourceIssueResource = "source_issues"

	maxSourceIssueProviders = 8
)

// sourceIssueProviderPattern bounds plugin-owned source-issue provider IDs.
var sourceIssueProviderPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

// IsReservedSourceIssueProvider reports whether an ID belongs to a native
// tracker integration.
func IsReservedSourceIssueProvider(provider string) bool {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case SourceIssueProviderJira, SourceIssueProviderLinear:
		return true
	default:
		return false
	}
}

// validateSourceIssueProviders checks the provider declarations and their
// required host contract. Ownership across installations is enforced by the
// runtime registry.
func (m *Manifest) validateSourceIssueProviders() []error {
	if len(m.SourceIssueProviders) == 0 {
		return nil
	}
	var errs []error
	if len(m.SourceIssueProviders) > maxSourceIssueProviders {
		errs = append(errs, fmt.Errorf("source_issue_providers must declare at most %d providers", maxSourceIssueProviders))
	}
	if !m.IsManaged() {
		errs = append(errs, errors.New("source_issue_providers require runtime.type binary"))
	}
	if !m.Capabilities.CanRead(sourceIssueResource) {
		errs = append(errs, fmt.Errorf("source_issue_providers require api_read: [%s]", sourceIssueResource))
	}
	if !m.Capabilities.CanWrite(sourceIssueResource) {
		errs = append(errs, fmt.Errorf("source_issue_providers require api_write: [%s]", sourceIssueResource))
	}
	seen := make(map[string]bool, len(m.SourceIssueProviders))
	for _, provider := range m.SourceIssueProviders {
		normalized := strings.ToLower(strings.TrimSpace(provider))
		switch {
		case normalized == "":
			errs = append(errs, fmt.Errorf("source issue provider must not be empty"))
			continue
		case strings.TrimSpace(provider) != provider:
			errs = append(errs, fmt.Errorf("source issue provider %q must not contain surrounding whitespace", provider))
			continue
		case provider != normalized || !sourceIssueProviderPattern.MatchString(provider):
			errs = append(errs, fmt.Errorf(
				"source issue provider %q must be a lowercase identifier matching %s",
				provider, sourceIssueProviderPattern.String(),
			))
			continue
		case IsReservedSourceIssueProvider(normalized):
			errs = append(errs, fmt.Errorf("source issue provider %q is reserved for the native integration", provider))
			continue
		case seen[normalized]:
			errs = append(errs, fmt.Errorf("duplicate source issue provider %q", provider))
			continue
		}
		seen[normalized] = true
	}
	return errs
}

// RequiresSourceIssueProviderMinimum reports whether a manifest declares a
// plugin-owned source-issue provider contract.
func RequiresSourceIssueProviderMinimum(manifest *Manifest) bool {
	return manifest != nil && len(manifest.SourceIssueProviders) > 0
}
