package remotemachines

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/remotemachines/wire"
	"go.uber.org/zap"
)

// Decision actions on one machine.
const (
	ActionApprove = "approve"
	ActionDeny    = "deny"
	ActionRevoke  = "revoke"
)

const singleUserActor = "single-user"

// maxCodeDraws bounds the search for a free generated code.
const maxCodeDraws = 5

// WorkspaceLookup returns the owning org of a workspace, or ErrNotFound.
type WorkspaceLookup func(ctx context.Context, workspaceID string) (orgID string, err error)

// StatePayload is the RemoteMachineState event body.
type StatePayload struct {
	MachineID string `json:"machine_id"`
	State     string `json:"state"`
}

// Service owns link and machine lifecycle decisions.
type Service struct {
	store      *Store
	workspaces WorkspaceLookup
	helpers    *HelperCatalog
	log        *logger.Logger
	now        func() time.Time
	publish    func(ctx context.Context, subject string, data any)
	limiter    *claimLimiter
	hub        *Hub
}

// NewService builds the service. Publishing is a no-op until SetEventBus.
func NewService(store *Store, workspaces WorkspaceLookup, log *logger.Logger) *Service {
	if log == nil {
		log = logger.Default()
	}
	s := &Service{
		store: store, workspaces: workspaces, log: log.WithFields(zap.String("component", "remote-machines")),
		now: func() time.Time { return time.Now().UTC() },
	}
	s.limiter = newClaimLimiter(time.Minute, maxRejectsPerAddress, maxRejectsPerCode, func() time.Time { return s.now() })
	s.hub = newHub(s)
	s.publish = s.dispatchLocal
	return s
}

// dispatchLocal delivers state changes to this process's hub when no event
// bus is configured.
func (s *Service) dispatchLocal(ctx context.Context, subject string, data any) {
	if subject == events.RemoteMachineState {
		s.hub.handleStateEvent(ctx, data)
	}
}

// SetEventBus routes change and state events through the backend event bus,
// so the process holding a machine's connection enforces decisions made on
// any process.
func (s *Service) SetEventBus(eventBus bus.EventBus) error {
	_, err := eventBus.Subscribe(events.RemoteMachineState, func(ctx context.Context, event *bus.Event) error {
		s.hub.handleStateEvent(ctx, event.Data)
		return nil
	})
	if err != nil {
		return err
	}
	s.publish = func(ctx context.Context, subject string, data any) {
		if err := eventBus.Publish(ctx, subject, bus.NewEvent(subject, "remote-machines", data)); err != nil {
			s.log.Warn("remote machine event publish failed", zap.String("subject", subject), zap.Error(err))
		}
	}
	return nil
}

// SetHelperCatalog supplies the helper downloads offered with each link.
func (s *Service) SetHelperCatalog(helpers *HelperCatalog) { s.helpers = helpers }

type actor struct{ id, org string }

func (s *Service) authorize(ctx context.Context) (actor, error) {
	identity, ok := authn.IdentityFromContext(ctx)
	if !ok {
		return actor{}, ErrForbidden
	}
	subject := authz.Subject{UserID: identity.UserID, OrgID: identity.OrgID, OrgRole: authz.NormalizeOrgRole(string(identity.Role)), Unscoped: identity.Synthetic}
	if !authz.SubjectOrgScopes(subject).Has(authz.ScopeOrgConfigManage) {
		return actor{}, ErrForbidden
	}
	if identity.Synthetic {
		return actor{id: singleUserActor, org: identity.OrgID}, nil
	}
	return actor{id: identity.UserID, org: identity.OrgID}, nil
}

func (s *Service) changed(ctx context.Context) {
	s.publish(ctx, events.RemoteMachinesChanged, map[string]any{})
}

func (s *Service) stateChanged(ctx context.Context, machineID, state string) {
	s.publish(ctx, events.RemoteMachineState, StatePayload{MachineID: machineID, State: state})
}

func validateCreate(req *CreateLinkRequest) (string, error) {
	if _, err := uuid.Parse(req.RequestID); err != nil {
		return "", ErrInvalid
	}
	req.Label = strings.TrimSpace(req.Label)
	if req.Label == "" || utf8.RuneCountInString(req.Label) > maxLabelLength || strings.TrimSpace(req.WorkspaceID) == "" {
		return "", ErrInvalid
	}
	lifetime := time.Duration(req.ExpiresInSeconds) * time.Second
	if lifetime < minLinkLifetime || lifetime > maxLinkLifetime {
		return "", ErrInvalid
	}
	if req.Code = normalizeCode(req.Code); req.Code != "" && !validCode(req.Code) {
		return "", ErrInvalidCode
	}
	return wire.NormalizeAddress(req.Address)
}

// CreateLink creates an expiring link. A retry with the same request ID
// returns the same link, with its secret while the link is active.
func (s *Service) CreateLink(ctx context.Context, req CreateLinkRequest) (CreatedLink, error) {
	who, err := s.authorize(ctx)
	if err != nil {
		return CreatedLink{}, err
	}
	address, err := validateCreate(&req)
	if err != nil {
		return CreatedLink{}, err
	}
	org, err := s.workspaces(ctx, req.WorkspaceID)
	if err != nil || org != who.org {
		return CreatedLink{}, ErrWorkspace
	}
	row, inserted, err := s.insertLink(ctx, who, req, address)
	if err != nil {
		return CreatedLink{}, err
	}
	now := s.now()
	out := CreatedLink{Link: s.projectLink(ctx, row, now, 0)}
	if row.active(now) {
		if out.Secret, err = s.store.openSecret(row.SecretSealed); err != nil {
			return CreatedLink{}, err
		}
	}
	if inserted {
		s.log.Info("remote machine link created", zap.String("link_id", row.ID), zap.String("workspace_id", row.WorkspaceID))
		s.changed(ctx)
	}
	return out, nil
}

func (s *Service) insertLink(ctx context.Context, who actor, req CreateLinkRequest, address string) (linkRow, bool, error) {
	secret, err := newSecret()
	if err != nil {
		return linkRow{}, false, err
	}
	sealed, err := s.store.sealSecret(secret)
	if err != nil {
		return linkRow{}, false, err
	}
	now := s.now()
	row := linkRow{
		ID: uuid.NewString(), OrgID: who.org, Code: req.Code, WorkspaceID: req.WorkspaceID, Label: req.Label,
		SecretSealed: sealed, PairingURL: address, ControlURL: address,
		ExpiresAt: now.Add(time.Duration(req.ExpiresInSeconds) * time.Second).UnixMilli(),
		CreatedBy: who.id, RequestID: req.RequestID, CreatedAt: now.UnixMilli(),
	}
	var inserted bool
	err = s.store.withTx(ctx, func(tx *sqlx.Tx) error {
		inserted, err = insertWithCode(ctx, tx, &row, now)
		if err != nil || inserted {
			return err
		}
		prior, found, err := linkByRequest(ctx, tx, who.id, req.RequestID)
		switch {
		case err != nil:
			return err
		case !found:
			return ErrCodeInUse
		case prior.WorkspaceID != req.WorkspaceID, prior.Label != req.Label, prior.OrgID != who.org, req.Code != "" && prior.Code != req.Code:
			return ErrInvalid
		}
		row = prior
		return nil
	})
	return row, inserted, err
}

// insertWithCode inserts the link under its chosen code, or draws codes until
// one is free. It reports false for a repeated request and for a code that a
// live link holds.
func insertWithCode(ctx context.Context, tx *sqlx.Tx, row *linkRow, now time.Time) (bool, error) {
	if row.Code != "" {
		return insertLinkIfAbsent(ctx, tx, *row, now)
	}
	for range maxCodeDraws {
		code, err := newLinkCode()
		if err != nil {
			return false, err
		}
		row.Code = code
		if inserted, err := insertLinkIfAbsent(ctx, tx, *row, now); err != nil || inserted {
			return inserted, err
		}
	}
	return false, nil
}

// projectLink adds the setup commands and helper downloads to an active link.
func (s *Service) projectLink(ctx context.Context, row linkRow, now time.Time, machines int) Link {
	link := row.project(now, machines)
	if link.State == LinkActive {
		link.Setup = linkSetup(row.PairingURL, row.Code, s.helpers.Downloads(ctx, row.PairingURL))
	}
	return link
}

// List returns the caller org's links and machines, newest first.
func (s *Service) List(ctx context.Context) (Overview, error) {
	who, err := s.authorize(ctx)
	if err != nil {
		return Overview{}, err
	}
	now := s.now()
	out := Overview{Links: []Link{}, Machines: []Machine{}}
	var links []struct {
		linkRow
		Machines int `db:"machines"`
	}
	q := `SELECT ` + linkColumns + `, (SELECT COUNT(*) FROM remote_machines m WHERE m.link_id = l.id AND m.dismissed_at = 0) AS machines
		FROM remote_machine_links l WHERE org_id=? ORDER BY created_at DESC, id`
	if err = s.store.db.SelectContext(ctx, &links, s.store.db.Rebind(q), who.org); err != nil {
		return out, err
	}
	for _, l := range links {
		out.Links = append(out.Links, s.projectLink(ctx, l.linkRow, now, l.Machines))
	}
	var machines []machineWithLink
	if err = s.store.db.SelectContext(ctx, &machines, s.store.db.Rebind(machineSelect+` WHERE l.org_id=? AND m.dismissed_at=0 ORDER BY m.created_at DESC, m.id`), who.org); err != nil {
		return out, err
	}
	for _, m := range machines {
		out.Machines = append(out.Machines, m.project(now))
	}
	return out, nil
}

// LinkSecret returns the secret of one active link. An inactive link is a
// state conflict.
func (s *Service) LinkSecret(ctx context.Context, linkID string) (string, error) {
	who, err := s.authorize(ctx)
	if err != nil {
		return "", err
	}
	row, err := linkByID(ctx, s.store.db, who.org, linkID)
	if err != nil {
		return "", err
	}
	if now := s.now(); !row.active(now) {
		return "", &StateConflict{State: row.project(now, 0).State}
	}
	secret, err := s.store.openSecret(row.SecretSealed)
	if err != nil {
		s.log.Error("remote machine link secret cannot be decrypted", zap.String("link_id", row.ID))
		return "", err
	}
	s.log.Info("remote machine link secret shown", zap.String("link_id", row.ID))
	return secret, nil
}

// CloseLink closes a link and expires its pending machines. Closing an
// already closed link succeeds without changes.
func (s *Service) CloseLink(ctx context.Context, linkID string) (Link, error) {
	who, err := s.authorize(ctx)
	if err != nil {
		return Link{}, err
	}
	now := s.now()
	var row linkRow
	var expired []string
	var count int
	err = s.store.withTx(ctx, func(tx *sqlx.Tx) error {
		if row, err = linkByID(ctx, tx, who.org, linkID); err != nil {
			return err
		}
		if row.ClosedAt == 0 {
			row.ClosedAt = now.UnixMilli()
			if _, err = tx.ExecContext(ctx, tx.Rebind(`UPDATE remote_machine_links SET closed_at=?, code_live=0, secret_sealed='', revision=revision+1 WHERE id=?`), row.ClosedAt, row.ID); err != nil {
				return err
			}
			if expired, err = expirePending(ctx, tx, row.ID); err != nil {
				return err
			}
		}
		count, err = countMachines(ctx, tx, row.ID)
		return err
	})
	if err != nil {
		return Link{}, err
	}
	s.log.Info("remote machine link closed", zap.String("link_id", row.ID), zap.Int("expired_machines", len(expired)))
	for _, id := range expired {
		s.stateChanged(ctx, id, StatusExpired)
	}
	s.changed(ctx)
	return row.project(now, count), nil
}

func expirePending(ctx context.Context, tx *sqlx.Tx, linkID string) ([]string, error) {
	var ids []string
	if err := tx.SelectContext(ctx, &ids, tx.Rebind(`SELECT id FROM remote_machines WHERE link_id=? AND status=?`), linkID, StatusPending); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, nil
	}
	_, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE remote_machines SET status=? WHERE link_id=? AND status=?`), StatusExpired, linkID, StatusPending)
	return ids, err
}

// Decide approves, denies, or revokes one machine. Every decision first locks
// the machine's link row, so a racing link closure has one committed outcome.
func (s *Service) Decide(ctx context.Context, machineID, action string) (Machine, error) {
	who, err := s.authorize(ctx)
	if err != nil {
		return Machine{}, err
	}
	var conflict *StateConflict
	err = s.store.withTx(ctx, func(tx *sqlx.Tx) error {
		row, err := machineByID(ctx, tx, machineID)
		if err != nil || row.OrgID != who.org {
			return ErrNotFound
		}
		conflict, err = s.applyDecision(ctx, tx, row, action, who.id)
		return err
	})
	if err != nil {
		return Machine{}, err
	}
	result, err := machineByID(ctx, s.store.db, machineID)
	if err != nil {
		return Machine{}, err
	}
	now := s.now()
	state := result.state(now)
	s.stateChanged(ctx, machineID, state)
	s.changed(ctx)
	if conflict != nil {
		return Machine{}, conflict
	}
	s.log.Info("remote machine decision", zap.String("machine_id", machineID), zap.String("action", action), zap.String("fingerprint", result.Fingerprint))
	return result.project(now), nil
}

// applyDecision returns a conflict (with a committed lazy expiry) instead of an
// error when the state forbids the action, so the expiry is not rolled back.
func (s *Service) applyDecision(ctx context.Context, tx *sqlx.Tx, row machineWithLink, action, actorID string) (*StateConflict, error) {
	switch action {
	case ActionApprove, ActionDeny:
		now, active, err := lockActiveLink(ctx, tx, row.LinkID, s.now)
		if err != nil {
			return nil, err
		}
		if !active {
			return s.expireIfPending(ctx, tx, row)
		}
		to := StatusApproved
		if action == ActionDeny {
			to = StatusDenied
		}
		return s.expectTransition(ctx, tx, row, StatusPending, to, "decided_at", actorID, now)
	case ActionRevoke:
		if err := lockLink(ctx, tx, row.LinkID); err != nil {
			return nil, err
		}
		return s.expectTransition(ctx, tx, row, StatusApproved, StatusRevoked, "revoked_at", actorID, s.now())
	}
	return nil, ErrInvalid
}

func (s *Service) expireIfPending(ctx context.Context, tx *sqlx.Tx, row machineWithLink) (*StateConflict, error) {
	if _, err := transition(ctx, tx, row.ID, StatusPending, StatusExpired, "decided_at", 0, ""); err != nil {
		return nil, err
	}
	current, err := machineByID(ctx, tx, row.ID)
	if err != nil {
		return nil, err
	}
	return &StateConflict{State: current.state(s.now())}, nil
}

func (s *Service) expectTransition(ctx context.Context, tx *sqlx.Tx, row machineWithLink, from, to, column, actorID string, now time.Time) (*StateConflict, error) {
	ok, err := transition(ctx, tx, row.ID, from, to, column, now.UnixMilli(), actorID)
	if err != nil || ok {
		return nil, err
	}
	current, err := machineByID(ctx, tx, row.ID)
	if err != nil {
		return nil, err
	}
	return &StateConflict{State: current.state(now)}, nil
}

// Dismiss hides a machine in a terminal state from the list.
func (s *Service) Dismiss(ctx context.Context, machineID string) error {
	who, err := s.authorize(ctx)
	if err != nil {
		return err
	}
	now := s.now()
	err = s.store.withTx(ctx, func(tx *sqlx.Tx) error {
		row, err := machineByID(ctx, tx, machineID)
		if err != nil || row.OrgID != who.org || row.DismissedAt != 0 {
			return ErrNotFound
		}
		switch state := row.state(now); state {
		case StatusDenied, StatusExpired, StatusRevoked, StatusEnded:
		default:
			return &StateConflict{State: state}
		}
		// The row stays as a tombstone: its unique key and claim ID can never
		// enroll again, and it no longer appears in the list.
		_, err = tx.ExecContext(ctx, tx.Rebind(`UPDATE remote_machines SET dismissed_at=? WHERE id=?`), now.UnixMilli(), machineID)
		return err
	})
	if err == nil {
		s.changed(ctx)
	}
	return err
}

// IsStateConflict extracts a StateConflict.
func IsStateConflict(err error) (*StateConflict, bool) {
	var conflict *StateConflict
	ok := errors.As(err, &conflict)
	return conflict, ok
}
