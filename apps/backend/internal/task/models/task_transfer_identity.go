package models

import (
	"net/url"
	"strings"
)

// TaskTransferIdentityComparison is the outcome of comparing the provider
// identity of two repository registrations.
type TaskTransferIdentityComparison int

const (
	// TaskTransferIdentityUnproved means the registrations do not carry enough
	// identity to prove either equivalence or difference.
	TaskTransferIdentityUnproved TaskTransferIdentityComparison = iota
	// TaskTransferIdentityMatch means both name the same provider resource.
	TaskTransferIdentityMatch
	// TaskTransferIdentityMismatch means they name different provider resources.
	TaskTransferIdentityMismatch
)

// CompareTaskTransferProviderIdentity is the one provider-identity rule for
// transfer mapping and reservation checks. When both registrations carry an
// immutable repository ID, the IDs decide: an explicit scope bounds a scoped
// ID and the normalized provider host bounds a bare ID, and unequal IDs never
// fall back to a name match. Only when an ID is absent on either side does the
// verified provider host, owner, and name decide.
func CompareTaskTransferProviderIdentity(left, right TaskTransferRepositoryRegistration) TaskTransferIdentityComparison {
	leftProvider, rightProvider := transferProvider(left), transferProvider(right)
	if leftProvider == "" || rightProvider == "" {
		return TaskTransferIdentityUnproved
	}
	if leftProvider != rightProvider {
		return TaskTransferIdentityMismatch
	}
	leftID, rightID := transferImmutableIdentity(left), transferImmutableIdentity(right)
	if leftID != "" && rightID != "" {
		return transferIdentityOutcome(leftID == rightID)
	}
	leftHost, rightHost := transferProviderHost(left), transferProviderHost(right)
	if leftHost == "" || rightHost == "" || left.ProviderOwner == "" || left.ProviderName == "" ||
		right.ProviderOwner == "" || right.ProviderName == "" {
		return TaskTransferIdentityUnproved
	}
	return transferIdentityOutcome(leftHost == rightHost &&
		left.ProviderOwner == right.ProviderOwner && left.ProviderName == right.ProviderName)
}

func transferIdentityOutcome(same bool) TaskTransferIdentityComparison {
	if same {
		return TaskTransferIdentityMatch
	}
	return TaskTransferIdentityMismatch
}

func transferProvider(registration TaskTransferRepositoryRegistration) string {
	return strings.ToLower(strings.TrimSpace(registration.Provider))
}

// transferImmutableIdentity scopes a provider repository ID by its explicit
// scope or, for a bare ID, by the normalized provider host. A bare ID without
// a resolvable host has no usable scope and counts as absent.
func transferImmutableIdentity(registration TaskTransferRepositoryRegistration) string {
	id := strings.TrimSpace(registration.ProviderRepoID)
	if id == "" {
		return ""
	}
	if scope := strings.TrimSpace(registration.ProviderScope); scope != "" {
		return "scope\x00" + scope + "\x00" + id
	}
	host := transferProviderHost(registration)
	if host == "" {
		return ""
	}
	return "host\x00" + host + "\x00" + id
}

// transferProviderHost returns the lowercase scheme://host origin, defaulting
// an empty host to the public GitHub or GitLab origin.
func transferProviderHost(registration TaskTransferRepositoryRegistration) string {
	raw := strings.TrimSpace(registration.ProviderHost)
	if raw == "" {
		switch transferProvider(registration) {
		case RemoteContributionProviderGitHub:
			return "https://github.com"
		case RemoteContributionProviderGitLab:
			return "https://gitlab.com"
		}
		return ""
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" || parsed.User != nil {
		return ""
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return ""
	}
	return scheme + "://" + strings.ToLower(parsed.Host)
}
