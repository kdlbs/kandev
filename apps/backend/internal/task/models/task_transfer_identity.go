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
// transfer mapping and reservation checks.
//
// An explicit provider scope bounds its identity: when either side is scoped,
// only two scoped registrations that both carry an ID compare conclusively,
// and anything less is unproved. Unscoped registrations compare bare IDs
// within their normalized provider host, and unequal IDs never fall back to a
// name match. Only when an unscoped side lacks an ID does the verified
// provider host, owner, and name decide.
func CompareTaskTransferProviderIdentity(left, right TaskTransferRepositoryRegistration) TaskTransferIdentityComparison {
	leftProvider, rightProvider := transferProvider(left), transferProvider(right)
	if leftProvider == "" || rightProvider == "" {
		return TaskTransferIdentityUnproved
	}
	if leftProvider != rightProvider {
		return TaskTransferIdentityMismatch
	}
	if transferScope(left) != "" || transferScope(right) != "" {
		return compareScopedTransferIdentity(left, right)
	}
	leftID, rightID := transferBareIdentity(left), transferBareIdentity(right)
	if leftID != "" && rightID != "" {
		return transferIdentityOutcome(leftID == rightID)
	}
	return compareTransferNameIdentity(left, right)
}

// compareTransferNameIdentity is the legacy fallback for unscoped
// registrations: the verified provider host, owner, and name.
func compareTransferNameIdentity(left, right TaskTransferRepositoryRegistration) TaskTransferIdentityComparison {
	leftHost, rightHost := transferProviderHost(left), transferProviderHost(right)
	if leftHost == "" || rightHost == "" || left.ProviderOwner == "" || left.ProviderName == "" ||
		right.ProviderOwner == "" || right.ProviderName == "" {
		return TaskTransferIdentityUnproved
	}
	return transferIdentityOutcome(leftHost == rightHost &&
		left.ProviderOwner == right.ProviderOwner && left.ProviderName == right.ProviderName)
}

func compareScopedTransferIdentity(left, right TaskTransferRepositoryRegistration) TaskTransferIdentityComparison {
	leftScope, rightScope := transferScope(left), transferScope(right)
	leftID, rightID := transferRepoID(left), transferRepoID(right)
	if leftScope == "" || rightScope == "" || leftID == "" || rightID == "" {
		return TaskTransferIdentityUnproved
	}
	return transferIdentityOutcome(leftScope == rightScope && leftID == rightID)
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

func transferScope(registration TaskTransferRepositoryRegistration) string {
	return strings.TrimSpace(registration.ProviderScope)
}

func transferRepoID(registration TaskTransferRepositoryRegistration) string {
	return strings.TrimSpace(registration.ProviderRepoID)
}

// transferBareIdentity scopes an unscoped provider repository ID by the
// normalized provider host. A bare ID without a resolvable host has no usable
// scope and counts as absent.
func transferBareIdentity(registration TaskTransferRepositoryRegistration) string {
	id, host := transferRepoID(registration), transferProviderHost(registration)
	if id == "" || host == "" {
		return ""
	}
	return host + "\x00" + id
}

func transferProviderHost(registration TaskTransferRepositoryRegistration) string {
	return TaskTransferProviderHost(registration.Provider, registration.ProviderHost)
}

// TaskTransferProviderHost returns the lowercase scheme://host origin,
// defaulting an empty host to the public GitHub or GitLab origin.
func TaskTransferProviderHost(provider, host string) string {
	raw := strings.TrimSpace(host)
	if raw == "" {
		switch strings.ToLower(strings.TrimSpace(provider)) {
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
