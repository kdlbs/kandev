package cleanup

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
)

var errCleanupGenerationInvalid = errors.New("cleanup generation invalid")

func cleanupGenerationPath(opts Options) string {
	if opts.DatabasePath != "" {
		return opts.DatabasePath + ".cleanup-generation"
	}
	if opts.HomeDir != "" {
		return filepath.Join(opts.HomeDir, "cleanup-generation")
	}
	return ""
}

func readCleanupGeneration(path string) (uint64, bool, error) {
	if path == "" {
		return 0, false, nil
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return 0, false, nil
	}
	if err != nil {
		return 0, true, err
	}
	text := strings.TrimSpace(string(raw))
	if text == "" {
		return 0, true, errCleanupGenerationInvalid
	}
	for _, character := range text {
		if character < '0' || character > '9' {
			return 0, true, errCleanupGenerationInvalid
		}
	}
	value, err := strconv.ParseUint(text, 10, 64)
	if err != nil {
		return 0, true, errCleanupGenerationInvalid
	}
	return value, true, nil
}

func writeCleanupGeneration(path string, generation uint64) error {
	if path == "" {
		return nil
	}
	temp := path + ".tmp"
	file, err := os.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := file.WriteString(strconv.FormatUint(generation, 10) + "\n"); err != nil {
		_ = file.Close()
		_ = os.Remove(temp)
		return err
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		_ = os.Remove(temp)
		return err
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(temp)
		return err
	}
	if err := os.Rename(temp, path); err != nil {
		_ = os.Remove(temp)
		return err
	}
	return nil
}

type cleanupGenerationState struct {
	max      uint64
	hasState bool
	failure  bool
}

func (s *Service) storedGenerationState() (cleanupGenerationState, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	q := s.pool.Reader()
	r, err := readRecord(ctx, q)
	if err != nil {
		return cleanupGenerationState{}, err
	}
	state := cleanupGenerationState{failure: r.GenerationFailure}
	note := func(generation uint64) {
		if generation > state.max {
			state.max = generation
		}
	}
	if r.Operation != nil {
		state.hasState = true
		note(r.Operation.Generation)
	}
	if r.ActiveRun != nil {
		state.hasState = true
		note(r.ActiveRun.Generation)
	}
	if r.LastRun != nil {
		state.hasState = true
		note(r.LastRun.Generation)
	}
	if len(r.RunHistory) > 0 || r.Schedule != nil || r.Adoption != nil {
		state.hasState = true
	}
	var previewRows int
	if err := sqlx.GetContext(ctx, q, &previewRows, q.Rebind(`SELECT COUNT(*) FROM settings WHERE key LIKE ?`), previewManifestKeyPrefix+"%"); err != nil {
		return cleanupGenerationState{}, err
	}
	if previewRows > 0 {
		state.hasState = true
	}
	return state, nil
}

func (s *Service) setGenerationFailure(failure bool) error {
	if !s.supported() {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	r, err := readRecord(ctx, s.pool.Reader())
	if err != nil {
		return err
	}
	if r.GenerationFailure == failure {
		return nil
	}
	_, err = s.change(ctx, func(r *record, _ *sqlx.Tx) error {
		r.GenerationFailure = failure
		return nil
	})
	return err
}

func (s *Service) setGenerationError(err error) {
	s.generationMu.Lock()
	s.generationErr = err
	s.generationMu.Unlock()
}

func (s *Service) initGeneration() {
	path := s.generationPath
	if path == "" || !s.supported() {
		return
	}
	value, present, readErr := readCleanupGeneration(path)
	stored, stateErr := s.storedGenerationState()
	if stateErr != nil {
		s.setGenerationError(fmt.Errorf("read cleanup generation state: %w", stateErr))
		return
	}
	if generationSidecarCurrent(readErr, present, value, stored) {
		s.setPersistentGeneration(value)
		return
	}
	if generationNeedsInitialSidecar(readErr, present, stored) {
		if err := writeCleanupGeneration(path, 0); err != nil {
			s.setGenerationError(fmt.Errorf("persist cleanup generation: %w", err))
			return
		}
		s.setPersistentGeneration(0)
		return
	}
	next, ok := nextBootGeneration(readErr, present, value, stored)
	if !ok {
		s.setGenerationError(errors.New("cleanup generation overflow"))
		return
	}
	if err := writeCleanupGeneration(path, next); err != nil {
		s.setGenerationError(fmt.Errorf("persist cleanup generation: %w", err))
		return
	}
	if stored.failure {
		if err := s.setGenerationFailure(false); err != nil {
			s.setGenerationError(fmt.Errorf("clear cleanup generation failure: %w", err))
			return
		}
	}
	s.setPersistentGeneration(next)
}

func generationSidecarCurrent(readErr error, present bool, value uint64, stored cleanupGenerationState) bool {
	return readErr == nil && present && !stored.failure && value >= stored.max
}

func generationNeedsInitialSidecar(readErr error, present bool, stored cleanupGenerationState) bool {
	return readErr == nil && !present && !stored.hasState && !stored.failure
}

func nextBootGeneration(readErr error, present bool, value uint64, stored cleanupGenerationState) (uint64, bool) {
	base := stored.max
	if readErr == nil && present && value > base {
		base = value
	}
	if base == ^uint64(0) {
		return 0, false
	}
	return base + 1, true
}

func (s *Service) setPersistentGeneration(value uint64) {
	s.generationMu.Lock()
	s.persistentGeneration = value
	s.generationMu.Unlock()
}

func (s *Service) generationGuard() error {
	s.generationMu.Lock()
	defer s.generationMu.Unlock()
	if s.generationErr != nil {
		return fmt.Errorf("generation_unavailable: %w", s.generationErr)
	}
	return nil
}

func (s *Service) bumpPersistentGeneration() error {
	s.generationMu.Lock()
	if s.generationErr != nil {
		err := s.generationErr
		s.generationMu.Unlock()
		return fmt.Errorf("generation_unavailable: %w", err)
	}
	if s.persistentGeneration == ^uint64(0) {
		s.generationMu.Unlock()
		return errors.New("cleanup generation overflow")
	}
	next := s.persistentGeneration + 1
	path := s.generationPath
	s.generationMu.Unlock()
	if path == "" {
		s.generationMu.Lock()
		s.persistentGeneration = next
		s.generationMu.Unlock()
		return nil
	}
	if err := writeCleanupGeneration(path, next); err != nil {
		wrapped := fmt.Errorf("persist cleanup generation: %w", err)
		s.generationMu.Lock()
		s.persistentGeneration = next
		s.generationErr = wrapped
		s.generationMu.Unlock()
		// Remove the old value so the next boot cannot trust it if the
		// failure marker cannot be written either.
		_ = os.Remove(path)
		if markerErr := s.setGenerationFailure(true); markerErr != nil {
			wrapped = errors.Join(wrapped, fmt.Errorf("record cleanup generation failure: %w", markerErr))
		}
		return wrapped
	}
	s.generationMu.Lock()
	s.persistentGeneration = next
	s.generationMu.Unlock()
	return nil
}
