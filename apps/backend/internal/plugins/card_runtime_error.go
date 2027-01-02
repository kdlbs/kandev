package plugins

import (
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	cardMaxRuntimeErrors           = 5
	cardRuntimeErrorMaxNameRunes   = 64
	cardRuntimeErrorMaxMsgRunes    = 240
	cardRuntimeErrorRateWindow     = time.Minute
	cardRuntimeErrorRateMaxReports = 10
	cardRuntimeErrorBodyLimit      = 4096
)

var (
	cardRuntimeFileURLPattern  = regexp.MustCompile(`file://\S+`)
	cardRuntimeStackAtPattern  = regexp.MustCompile(`\s+at\s+\S.*$`)
	cardRuntimeCollapsePattern = regexp.MustCompile(`\s+`)
)

// CardRuntimeError records one sanitized browser render error for a live card digest.
type CardRuntimeError struct {
	Digest  string    `json:"digest"`
	Name    string    `json:"name,omitempty"`
	Message string    `json:"message"`
	At      time.Time `json:"at"`
}

func cloneCardRuntimeErrors(errors []CardRuntimeError) []CardRuntimeError {
	if len(errors) == 0 {
		return nil
	}
	out := make([]CardRuntimeError, len(errors))
	copy(out, errors)
	return out
}

func sanitizeCardRuntimeErrorText(raw string, maxRunes int) string {
	// Keep only the first line so stack traces never enter the journal.
	text := raw
	if idx := strings.IndexAny(text, "\r\n"); idx >= 0 {
		text = text[:idx]
	}
	text = cardRuntimeFileURLPattern.ReplaceAllString(text, "[path]")
	text = cardRuntimeStackAtPattern.ReplaceAllString(text, "")
	var b strings.Builder
	b.Grow(len(text))
	for _, r := range text {
		switch {
		case r == '\t':
			b.WriteByte(' ')
		case r < 0x20 || r == 0x7f || unicode.Is(unicode.Cf, r):
			continue
		default:
			b.WriteRune(r)
		}
	}
	cleaned := strings.TrimSpace(cardRuntimeCollapsePattern.ReplaceAllString(b.String(), " "))
	if utf8.RuneCountInString(cleaned) <= maxRunes {
		return cleaned
	}
	runes := []rune(cleaned)
	return strings.TrimSpace(string(runes[:maxRunes]))
}

func (s *CardStore) allowRuntimeErrorReport(owner draftOwner, id, digest string, now time.Time) bool {
	if s.runtimeErrorTimes == nil {
		s.runtimeErrorTimes = make(map[string][]time.Time)
	}
	key := owner.UserID + "\x00" + owner.WorkspaceID + "\x00" + id + "\x00" + digest
	cutoff := now.Add(-cardRuntimeErrorRateWindow)
	prev := s.runtimeErrorTimes[key]
	kept := prev[:0]
	for _, ts := range prev {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	if len(kept) >= cardRuntimeErrorRateMaxReports {
		s.runtimeErrorTimes[key] = kept
		return false
	}
	s.runtimeErrorTimes[key] = append(kept, now)
	return true
}

// RecordRuntimeError saves a sanitized browser error against the viewer's
// currently live card digest. Reports for stale/non-live digests or over the
// per-digest rate limit are ignored and return (false, nil).
//
//nolint:cyclop // Validates author, live digest, rate limit, and sanitized persistence in one lock.
func (s *CardStore) RecordRuntimeError(viewer Author, id, digest, name, message string) (bool, error) {
	if err := validateDraftAuthor(viewer); err != nil {
		return false, err
	}
	id = strings.TrimSpace(id)
	digest = strings.TrimSpace(digest)
	if id == "" || digest == "" {
		return false, draftValidation("id and digest are required")
	}
	cleanMessage := sanitizeCardRuntimeErrorText(message, cardRuntimeErrorMaxMsgRunes)
	if cleanMessage == "" {
		return false, nil
	}
	cleanName := sanitizeCardRuntimeErrorText(name, cardRuntimeErrorMaxNameRunes)

	s.mu.Lock()
	defer s.mu.Unlock()
	record, err := s.load(viewer)
	if err != nil {
		return false, err
	}
	idx := record.findEntryByID(id)
	if idx < 0 {
		return false, nil
	}
	entry := record.entries[idx]
	if entry.Current == nil || entry.Current.Digest != digest {
		return false, nil
	}
	now := s.now().UTC()
	if !s.allowRuntimeErrorReport(record.Owner, id, digest, now) {
		return false, nil
	}

	record.selectEntry(idx)
	updated := make([]CardRuntimeError, 0, len(record.RuntimeErrors)+1)
	for _, existing := range record.RuntimeErrors {
		if existing.Digest != digest {
			continue
		}
		if existing.Name == cleanName && existing.Message == cleanMessage {
			continue
		}
		updated = append(updated, existing)
	}
	updated = append(updated, CardRuntimeError{
		Digest:  digest,
		Name:    cleanName,
		Message: cleanMessage,
		At:      now,
	})
	if len(updated) > cardMaxRuntimeErrors {
		updated = updated[len(updated)-cardMaxRuntimeErrors:]
	}
	record.RuntimeErrors = updated
	record.flushSelected()
	if err := s.save(record); err != nil {
		return false, err
	}
	return true, nil
}
