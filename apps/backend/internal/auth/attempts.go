package auth

import (
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"sync"
	"time"
)

const (
	ssoAttemptLimit = 4096
	ssoAttemptTTL   = 10 * time.Minute
)

var (
	ErrSSOAttemptExpired  = errors.New("sso: attempt no longer current")
	ErrSSOAttemptCapacity = errors.New("sso: attempt capacity exhausted")
	ErrSSOInitiateRate    = errors.New("sso: initiate rate limit exhausted")
)

type ssoIntent uint8

const ssoLogin ssoIntent = 1

type ssoPredecessor struct {
	revision  uint64
	sessionID string
}

type ssoAttemptInput struct {
	browser     [sha256.Size]byte
	provider    string
	clientIP    string
	fence       uint64
	intent      ssoIntent
	predecessor ssoPredecessor
}

type ssoAttempt struct {
	input        ssoAttemptInput
	state        string
	binding      string
	expires      time.Time
	reserved     bool
	older, newer *ssoAttempt
}

// ssoAttempts keeps one current attempt per browser. The queue is ordered by
// expiration; neither unrelated traffic nor a mismatched callback evicts a
// current attempt. The lock used for start and commit is never held during IdP
// or adapter I/O.
type ssoAttempts struct {
	mu             sync.Mutex
	byBrowser      map[[sha256.Size]byte]*ssoAttempt
	oldest, newest *ssoAttempt
	browserLocks   [256]sync.Mutex
	capacity       int
	initiates      ssoInitiateLimiter
	now            func() time.Time
}

func newSSOAttempts() *ssoAttempts {
	return &ssoAttempts{
		byBrowser: make(map[[sha256.Size]byte]*ssoAttempt),
		capacity:  ssoAttemptLimit,
		initiates: newSSOInitiateLimiter(),
		now:       time.Now,
	}
}

func (s *ssoAttempts) start(in ssoAttemptInput) (*ssoAttempt, error) {
	browserLock := &s.browserLocks[in.browser[0]]
	browserLock.Lock()
	defer browserLock.Unlock()

	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	if !s.initiates.allow(in.clientIP, now) {
		return nil, ErrSSOInitiateRate
	}
	for s.oldest != nil && !now.Before(s.oldest.expires) {
		s.removeLocked(s.oldest)
	}
	previous := s.byBrowser[in.browser]
	if previous == nil && len(s.byBrowser) >= s.capacity {
		return nil, ErrSSOAttemptCapacity
	}
	state, err := randomToken(tokenSecretBytes)
	if err != nil {
		return nil, err
	}
	binding, err := randomToken(tokenSecretBytes)
	if err != nil {
		return nil, err
	}
	if previous != nil {
		s.removeLocked(previous)
	}
	entry := &ssoAttempt{input: in, state: state, binding: binding, expires: now.Add(ssoAttemptTTL), older: s.newest}
	if s.newest == nil {
		s.oldest = entry
	} else {
		s.newest.newer = entry
	}
	s.newest = entry
	s.byBrowser[in.browser] = entry
	return entry, nil
}

func (s *ssoAttempts) reserve(browser [sha256.Size]byte, provider string, fence uint64, state string) (*ssoAttempt, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry := s.byBrowser[browser]
	if entry == nil || entry.reserved || !s.now().Before(entry.expires) ||
		entry.input.provider != provider || entry.input.fence != fence ||
		subtle.ConstantTimeCompare([]byte(entry.state), []byte(state)) != 1 {
		return nil, ErrSSOAttemptExpired
	}
	entry.reserved = true
	return entry, nil
}

// commit runs only the bounded transactional completion. The transaction must
// recheck the persisted fence and the captured predecessor before writing.
func (s *ssoAttempts) commit(entry *ssoAttempt, apply func(ssoAttemptInput) error) error {
	browserLock := &s.browserLocks[entry.input.browser[0]]
	browserLock.Lock()
	defer browserLock.Unlock()

	s.mu.Lock()
	current := s.byBrowser[entry.input.browser] == entry && entry.reserved && s.now().Before(entry.expires)
	s.mu.Unlock()
	if !current {
		return ErrSSOAttemptExpired
	}
	defer s.retire(entry)
	return apply(entry.input)
}

func (s *ssoAttempts) discard(entry *ssoAttempt) {
	browserLock := &s.browserLocks[entry.input.browser[0]]
	browserLock.Lock()
	defer browserLock.Unlock()
	s.retire(entry)
}

func (s *ssoAttempts) retire(entry *ssoAttempt) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.byBrowser[entry.input.browser] == entry {
		s.removeLocked(entry)
	}
}

func (s *ssoAttempts) removeLocked(entry *ssoAttempt) {
	if entry.older == nil {
		s.oldest = entry.newer
	} else {
		entry.older.newer = entry.newer
	}
	if entry.newer == nil {
		s.newest = entry.older
	} else {
		entry.newer.older = entry.older
	}
	entry.older, entry.newer = nil, nil
	delete(s.byBrowser, entry.input.browser)
}
