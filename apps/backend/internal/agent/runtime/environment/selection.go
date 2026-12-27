package environment

import "sort"

const (
	DispositionSelected    = "selected"
	DispositionExcluded    = "excluded"
	DispositionOverridden  = "overridden"
	DispositionConflicting = "conflicting"
)

// SourceDisposition describes one key and source without carrying its value
// or secret reference.
type SourceDisposition struct {
	Key         string
	Origin      string
	Disposition string
}

// SourceSelection is the pure provider-policy and source-tier evaluation for
// one candidate environment.
type SourceSelection struct {
	Definitions []Definition
	Sources     []SourceDisposition
	Overrides   []OverrideRecord
	Conflicts   []*ConflictError
	selected    map[string]Definition
}

// SelectSources applies provider filtering and evaluates the remaining source
// identities with the same secret veto and tier precedence used by Resolve.
func SelectSources(definitions []Definition, policy *ProviderPolicy) SourceSelection {
	filtered, excluded := policy.Filter(definitions)
	ordinary, indexed := splitIndexedDefinitions(filtered)
	selected, overrides, conflicts := evaluateDefinitions(ordinary)
	dispositions := make(map[sourceDispositionKey]string)
	for _, definition := range filtered {
		setSourceDisposition(dispositions, definition, DispositionSelected)
	}
	for _, definition := range indexed {
		setSourceDisposition(dispositions, definition, DispositionSelected)
	}
	for _, definition := range excluded {
		setSourceDisposition(dispositions, definition, DispositionExcluded)
	}
	for _, override := range overrides {
		for _, origin := range override.LosingOrigins {
			setSourceDisposition(dispositions, Definition{Key: override.Key, Origin: origin.Origin}, DispositionOverridden)
		}
	}
	for _, conflict := range conflicts {
		for _, origin := range conflict.Origins {
			setSourceDisposition(dispositions, Definition{Key: conflict.Key, Origin: origin}, DispositionConflicting)
		}
	}
	sources := make([]SourceDisposition, 0, len(dispositions))
	for identity, disposition := range dispositions {
		sources = append(sources, SourceDisposition{Key: identity.key, Origin: identity.origin, Disposition: disposition})
	}
	sort.Slice(sources, func(i, j int) bool {
		if sources[i].Key != sources[j].Key {
			return sources[i].Key < sources[j].Key
		}
		return sources[i].Origin < sources[j].Origin
	})
	return SourceSelection{
		Definitions: filtered,
		Sources:     sources,
		Overrides:   overrides,
		Conflicts:   conflicts,
		selected:    selected,
	}
}

type sourceDispositionKey struct {
	key    string
	origin string
}

func setSourceDisposition(dispositions map[sourceDispositionKey]string, definition Definition, next string) {
	if definition.Key == "" {
		return
	}
	identity := sourceDispositionKey{key: definition.Key, origin: definition.Origin}
	current := dispositions[identity]
	if dispositionPriority(next) > dispositionPriority(current) {
		dispositions[identity] = next
	}
}

func dispositionPriority(disposition string) int {
	switch disposition {
	case DispositionSelected:
		return 2
	case DispositionOverridden:
		return 3
	case DispositionExcluded:
		return 1
	case DispositionConflicting:
		return 4
	default:
		return 0
	}
}
