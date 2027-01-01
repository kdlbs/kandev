package plugins

import (
	"os"

	"github.com/kandev/kandev/internal/plugins/tscompiler"
)

// DraftCandidate is one checked module, ready to be pinned by a card.
type DraftCandidate struct {
	ID        string
	Revision  int64
	Title     string
	Digest    string
	Module    []byte
	DraftOnly bool
	AutoApply bool
	// Data comes from the server's recipe, never from the request.
	Data   string
	Source string
}

// Candidate returns the compiled module only when the author's current draft
// revision passed Check with today's compiler and recipe, the named digest is
// that module's, and the stored bytes still match it.
func (s *DraftStore) Candidate(author Author, id string, revision int64, digest string) (DraftCandidate, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	record, err := s.loadOwnedDraft(author, id)
	if err != nil {
		return DraftCandidate{}, err
	}
	stale := &DraftConflictError{Reason: "check the current draft before applying it", CurrentRevision: record.Revision}
	check := record.Check
	spec, known := recipeRegistry[record.Recipe]
	if record.Revision != revision || !known || check == nil || !check.OK ||
		check.Revision != revision || check.Digest != digest ||
		check.CompilerVersion != tscompiler.Version || check.RecipeVersion != spec.version {
		return DraftCandidate{}, stale
	}
	module, err := os.ReadFile(s.candidatePath(record.ID))
	if err != nil || sha256Hex(module) != digest {
		return DraftCandidate{}, stale
	}
	source, err := os.ReadFile(s.revisionPath(record.ID, revision))
	if err != nil {
		return DraftCandidate{}, stale
	}
	return DraftCandidate{
		ID: record.ID, Revision: revision, Title: record.Title, Digest: digest, Module: module,
		DraftOnly: check.DraftOnly, AutoApply: check.AutoApply, Data: check.Data, Source: string(source),
	}, nil
}
