package process

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/kandev/kandev/internal/agentctl/journal"
	"go.uber.org/zap"
)

// startDeliveryJournal opens the configured journal before any agent process
// starts. A damaged one is replaced only when the launch carries a recovery ID.
func (m *Manager) startDeliveryJournal(ctx context.Context) {
	m.openDeliveryJournal(ctx, m.deliveryJournalOpenConfig())
	if recoveryID := m.cfg.DeliveryJournalSetAsideID; recoveryID != "" && m.needsReplacementJournal(recoveryID) {
		m.replaceCorruptDeliveryJournal(ctx, recoveryID)
	}
	if m.deliveryJournalErr != nil {
		logDeliveryJournalOpenFailure(m.logger, m.cfg.InstanceID, m.cfg.SessionID, m.cfg.DurableJournalPath, m.deliveryJournalErr)
	}
}

func (m *Manager) needsReplacementJournal(recoveryID string) bool {
	return journal.IsCorrupt(m.deliveryJournalErr) ||
		(m.deliveryJournalErr != nil && journal.ReplacementPending(m.cfg.DurableJournalPath, recoveryID))
}

func (m *Manager) deliveryJournalOpenConfig() journal.Config {
	cfg := m.cfg
	openConfig := journal.Config{Path: cfg.DurableJournalPath}
	if capacityReader := e2eDiskCapacityReader(cfg.AgentEnv); capacityReader != nil {
		openConfig.DiskCapacityReader = capacityReader
	}
	switch {
	case cfg.DurableJournalInitialize != nil && !*cfg.DurableJournalInitialize:
		openConfig.LegacySessionID = cfg.SessionID
		openConfig.ExistingOnly = true
	case cfg.DurableJournalInitialize == nil:
		if _, err := os.Lstat(cfg.DurableJournalPath); err == nil {
			openConfig.LegacySessionID = cfg.SessionID
		}
	}
	return openConfig
}

func (m *Manager) openDeliveryJournal(ctx context.Context, openConfig journal.Config) {
	cfg := m.cfg
	if cfg.DurableJournalInitialize != nil && *cfg.DurableJournalInitialize {
		if err := journal.PrepareFreshOwner(cfg.DurableJournalPath); err != nil {
			m.deliveryJournalErr = fmt.Errorf("prepare delivery journal: %w", err)
			return
		}
	}
	_, statErr := os.Lstat(openConfig.Path)
	m.journalReclaim.reopened = statErr == nil
	m.deliveryJournal, m.deliveryJournalErr = journal.Open(openConfig)
	if m.deliveryJournalErr != nil {
		return
	}
	m.deliveryLimit = m.deliveryJournal.MaxEventBytes()
	sessionID, incarnationID, generation := m.DeliverySubmissionIdentity()
	m.deliveryJournalErr = m.deliveryJournal.ClassifyAbandonedDispatches(ctx, sessionID, incarnationID, m.DeliveryStreamID(), generation)
	if m.deliveryJournalErr == nil {
		m.deliveryJournalErr = m.restoreProviderReplacementAdmission(ctx)
	}
}

func (m *Manager) replaceCorruptDeliveryJournal(ctx context.Context, recoveryID string) {
	if m.deliveryJournal != nil {
		if err := m.deliveryJournal.Close(); err != nil {
			m.deliveryJournalErr = fmt.Errorf("close damaged delivery journal: %w", err)
			return
		}
		m.deliveryJournal = nil
	}
	if err := journal.SetAsideCorrupt(m.cfg.DurableJournalPath, recoveryID); err != nil {
		// Keep the damage classification and report why replacement failed.
		m.deliveryJournalErr = errors.Join(m.deliveryJournalErr, fmt.Errorf("set aside damaged delivery journal: %w", err))
		m.logger.Warn("damaged delivery journal was not set aside",
			zap.String("session_id", m.cfg.SessionID), zap.String("recovery_id", recoveryID), zap.Error(err))
		return
	}
	m.logger.Warn("set aside damaged delivery journal",
		zap.String("session_id", m.cfg.SessionID), zap.String("recovery_id", recoveryID))
	// The retained-owner open modes forbid creation, which the set-aside authorizes.
	m.deliveryJournal, m.deliveryJournalErr = nil, nil
	replacement := m.deliveryJournalOpenConfig()
	replacement.ExistingOnly, replacement.LegacySessionID = false, ""
	m.journalReclaim.reopened = false
	m.deliveryJournal, m.deliveryJournalErr = journal.Open(replacement)
	if m.deliveryJournalErr == nil {
		m.deliveryLimit = m.deliveryJournal.MaxEventBytes()
	}
}
