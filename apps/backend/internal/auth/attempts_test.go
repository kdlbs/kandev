package auth

import (
	"crypto/sha256"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func testAttemptInput(browser, provider string) ssoAttemptInput {
	return ssoAttemptInput{
		browser: sha256.Sum256([]byte(browser)), provider: provider, fence: 7, intent: ssoLogin,
		predecessor: ssoPredecessor{revision: 4, sessionID: "captured-session"},
	}
}

func TestSSOAttemptMismatchNeverConsumesCurrent(t *testing.T) {
	s := newSSOAttempts()
	input := testAttemptInput("browser-a", "fixture/oidc")
	attempt, err := s.start(input)
	require.NoError(t, err)
	require.NotEqual(t, attempt.state, attempt.binding)

	for _, mismatch := range []struct {
		input ssoAttemptInput
		state string
	}{
		{input, "different-state"},
		{testAttemptInput("browser-b", input.provider), attempt.state},
		{testAttemptInput("browser-a", "other/oidc"), attempt.state},
		{ssoAttemptInput{browser: input.browser, provider: input.provider, fence: 8}, attempt.state},
	} {
		_, err := s.reserve(mismatch.input.browser, mismatch.input.provider, mismatch.input.fence, mismatch.state)
		require.ErrorIs(t, err, ErrSSOAttemptExpired)
	}
	reserved, err := s.reserve(input.browser, input.provider, input.fence, attempt.state)
	require.NoError(t, err)
	_, err = s.reserve(input.browser, input.provider, input.fence, attempt.state)
	require.ErrorIs(t, err, ErrSSOAttemptExpired)
	require.NoError(t, s.commit(reserved, func(inputAtStart ssoAttemptInput) error {
		require.Equal(t, input.predecessor, inputAtStart.predecessor)
		return nil
	}))
	_, err = s.reserve(input.browser, input.provider, input.fence, attempt.state)
	require.ErrorIs(t, err, ErrSSOAttemptExpired)
}

func TestSSOAttemptSupersedesAnInFlightCallbackAcrossProviders(t *testing.T) {
	s := newSSOAttempts()
	oldInput := testAttemptInput("browser-a", "first/oidc")
	old, err := s.start(oldInput)
	require.NoError(t, err)
	inFlight, err := s.reserve(oldInput.browser, oldInput.provider, oldInput.fence, old.state)
	require.NoError(t, err)
	currentInput := testAttemptInput("browser-a", "second/oidc")
	current, err := s.start(currentInput)
	require.NoError(t, err)
	require.ErrorIs(t, s.commit(inFlight, func(ssoAttemptInput) error {
		t.Fatal("superseded callback reached credential commit")
		return nil
	}), ErrSSOAttemptExpired)
	s.discard(inFlight)
	reserved, err := s.reserve(currentInput.browser, currentInput.provider, currentInput.fence, current.state)
	require.NoError(t, err)
	require.NoError(t, s.commit(reserved, func(in ssoAttemptInput) error {
		require.Equal(t, currentInput, in)
		return nil
	}))
}

func TestSSOAttemptCapacityRefusesWithoutEviction(t *testing.T) {
	s := newSSOAttempts()
	s.capacity = 1
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	first := testAttemptInput("first", "fixture/oidc")
	second := testAttemptInput("second", "fixture/oidc")
	attempt, err := s.start(first)
	require.NoError(t, err)
	_, err = s.start(second)
	require.ErrorIs(t, err, ErrSSOAttemptCapacity)
	reserved, err := s.reserve(first.browser, first.provider, first.fence, attempt.state)
	require.NoError(t, err)
	now = now.Add(10 * time.Minute)
	_, err = s.start(second)
	require.NoError(t, err)
	require.ErrorIs(t, s.commit(reserved, func(ssoAttemptInput) error {
		t.Fatal("expired callback reached credential commit")
		return nil
	}), ErrSSOAttemptExpired)

	_, err = newSSOAttempts().reserve(first.browser, first.provider, first.fence, attempt.state)
	require.ErrorIs(t, err, ErrSSOAttemptExpired)
}
