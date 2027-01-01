package messagequeue

import (
	"context"
	"reflect"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"
)

// memoryRepository is an in-memory Repository implementation used in tests and
// any deployment that explicitly opts into ephemeral queueing.
type memoryRepository struct {
	mu                 sync.Mutex
	entries            map[string][]*QueuedMessage // sessionID -> ordered list (head = index 0)
	nextPosition       map[string]int64            // sessionID -> monotonic counter
	pendingMoves       map[string]*PendingMove
	generation         map[string]int64
	sessionGeneration  map[string]int64
	sendNowGeneration  map[string]int64
	sendNowClaims      map[string]map[string]struct{}
	autoRun            map[string]bool
	autoRunStopID      map[string]string
	autoRunIncarnation map[string]string
	autoMergeOverrides map[QueueSessionIdentity]AutoMergeOverride
	identities         map[string]QueueSessionIdentity
	admissionReceipts  map[queueAdmissionKey]queueAdmissionReceipt
	managedInputs      map[managedInputIDKey]ManagedInputReceipt
	managedOccurrences map[managedInputOccurrenceKey]managedInputIDKey
	statusGeneration   map[string]int64
	authority          func(context.Context, string, string) (QueueSessionIdentity, error)
	sessionState       func(context.Context, string, string) (string, error)
}

// NewMemoryRepository returns an in-memory Repository. Suitable for tests.
func NewMemoryRepository() Repository {
	return &memoryRepository{
		entries:            make(map[string][]*QueuedMessage),
		nextPosition:       make(map[string]int64),
		pendingMoves:       make(map[string]*PendingMove),
		generation:         make(map[string]int64),
		sessionGeneration:  make(map[string]int64),
		sendNowGeneration:  make(map[string]int64),
		sendNowClaims:      make(map[string]map[string]struct{}),
		autoRun:            make(map[string]bool),
		autoRunStopID:      make(map[string]string),
		autoRunIncarnation: make(map[string]string),
		autoMergeOverrides: make(map[QueueSessionIdentity]AutoMergeOverride),
		statusGeneration:   make(map[string]int64),
		identities:         make(map[string]QueueSessionIdentity),
		admissionReceipts:  make(map[queueAdmissionKey]queueAdmissionReceipt),
		managedInputs:      make(map[managedInputIDKey]ManagedInputReceipt),
		managedOccurrences: make(map[managedInputOccurrenceKey]managedInputIDKey),
	}
}

// NewMemoryRepositoryWithAuthority returns an in-memory queue whose immutable
// identities come from the supplied task-session authority.
func NewMemoryRepositoryWithAuthority(
	authority func(context.Context, string, string) (QueueSessionIdentity, error),
) Repository {
	repo := NewMemoryRepository().(*memoryRepository)
	repo.authority = authority
	return repo
}

// NewMemoryRepositoryWithSessionStateAuthority adds the mutable session-state
// reader used by state-gated identified admissions.
func NewMemoryRepositoryWithSessionStateAuthority(
	authority func(context.Context, string, string) (QueueSessionIdentity, error),
	sessionState func(context.Context, string, string) (string, error),
) Repository {
	repo := NewMemoryRepository().(*memoryRepository)
	repo.authority = authority
	repo.sessionState = sessionState
	return repo
}

func (r *memoryRepository) clearSessionStateLocked(sessionID string) {
	delete(r.entries, sessionID)
	delete(r.nextPosition, sessionID)
	delete(r.pendingMoves, sessionID)
	delete(r.sendNowGeneration, sessionID)
	delete(r.sendNowClaims, sessionID)
	delete(r.autoRun, sessionID)
	delete(r.autoRunStopID, sessionID)
	delete(r.autoRunIncarnation, sessionID)
	delete(r.statusGeneration, sessionID)
	delete(r.identities, sessionID)
	for key := range r.admissionReceipts {
		if key.SessionID == sessionID {
			delete(r.admissionReceipts, key)
		}
	}
	for key := range r.managedInputs {
		if key.Scope.SessionID == sessionID {
			delete(r.managedInputs, key)
		}
	}
	for key := range r.managedOccurrences {
		if key.Scope.SessionID == sessionID {
			delete(r.managedOccurrences, key)
		}
	}
	for identity := range r.autoMergeOverrides {
		if identity.SessionID == sessionID {
			delete(r.autoMergeOverrides, identity)
		}
	}
}

func (r *memoryRepository) bindIdentityLocked(identity QueueSessionIdentity) error {
	if identity.TaskID == "" || identity.SessionID == "" || identity.SessionIncarnationID == "" {
		return ErrSessionIdentityMismatch
	}
	if current, ok := r.identities[identity.SessionID]; ok {
		if current != identity {
			return ErrSessionIdentityMismatch
		}
		return nil
	}
	if identity.SessionIncarnationID != "memory:"+identity.SessionID {
		return ErrSessionIdentityMismatch
	}
	for _, entry := range r.entries[identity.SessionID] {
		if entry.TaskID != identity.TaskID {
			return ErrSessionIdentityMismatch
		}
	}
	r.identities[identity.SessionID] = identity
	return nil
}

func (r *memoryRepository) ResolveSessionIdentity(ctx context.Context, taskID, sessionID string) (QueueSessionIdentity, error) {
	if taskID == "" || sessionID == "" {
		return QueueSessionIdentity{}, ErrSessionIdentityMismatch
	}
	if r.authority != nil {
		identity, err := r.authority(ctx, taskID, sessionID)
		if err != nil {
			return QueueSessionIdentity{}, err
		}
		if identity.TaskID != taskID || identity.SessionID != sessionID || identity.SessionIncarnationID == "" {
			return QueueSessionIdentity{}, ErrSessionIdentityMismatch
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		if existing, ok := r.identities[sessionID]; ok && existing != identity {
			r.clearSessionStateLocked(sessionID)
		}
		r.identities[sessionID] = identity
		return identity, nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if identity, ok := r.identities[sessionID]; ok {
		if identity.TaskID != taskID {
			return QueueSessionIdentity{}, ErrSessionIdentityMismatch
		}
		return identity, nil
	}
	identity := QueueSessionIdentity{
		TaskID: taskID, SessionID: sessionID, SessionIncarnationID: "memory:" + sessionID,
	}
	r.identities[sessionID] = identity
	return identity, nil
}

func (r *memoryRepository) Snapshot(
	_ context.Context,
	identity QueueSessionIdentity,
) (RepositorySnapshot, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.bindIdentityLocked(identity); err != nil {
		return RepositorySnapshot{}, err
	}
	entries := make([]QueuedMessage, len(r.entries[identity.SessionID]))
	for index, entry := range r.entries[identity.SessionID] {
		entries[index] = *entry
	}
	autoRun := r.autoRunForIdentityLocked(identity)
	var override *AutoMergeOverride
	if stored, ok := r.autoMergeOverrides[identity]; ok {
		copy := stored
		override = &copy
	}
	var pendingMove *PendingMove
	if stored := r.pendingMoves[identity.SessionID]; stored != nil {
		copy := *stored
		pendingMove = &copy
	}
	r.statusGeneration[identity.SessionID]++
	return RepositorySnapshot{
		Entries:           entries,
		PendingMove:       pendingMove,
		AutoRun:           autoRun,
		AutoMergeOverride: override,
		StatusGeneration:  r.statusGeneration[identity.SessionID],
	}, nil
}

// LifecycleGeneration returns the current archive/delete generation for a task.
func (r *memoryRepository) LifecycleGeneration(_ context.Context, taskID string) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.generation[taskID], nil
}

// SessionGeneration returns the current destructive-mutation generation for a
// session.
func (r *memoryRepository) SessionGeneration(_ context.Context, sessionID string) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.sessionGeneration[sessionID], nil
}

// PurgeTask removes all task rows and advances its generation.
func (r *memoryRepository) PurgeTask(_ context.Context, taskID string) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	removed := 0
	affectedSessions := make(map[string]struct{})
	for sessionID, list := range r.entries {
		kept := list[:0]
		for _, msg := range list {
			if msg.TaskID == taskID {
				removed++
				affectedSessions[sessionID] = struct{}{}
				continue
			}
			kept = append(kept, msg)
		}
		if len(kept) == 0 {
			delete(r.entries, sessionID)
			continue
		}
		r.entries[sessionID] = kept
	}
	for sessionID, move := range r.pendingMoves {
		if move != nil && move.TaskID == taskID {
			delete(r.pendingMoves, sessionID)
			affectedSessions[sessionID] = struct{}{}
		}
	}
	for key := range r.admissionReceipts {
		if key.TaskID == taskID {
			delete(r.admissionReceipts, key)
		}
	}
	for sessionID := range affectedSessions {
		r.sessionGeneration[sessionID]++
	}
	r.generation[taskID]++
	return removed, nil
}

// CountPendingByTaskIDs counts pending entries per task, excluding durable
// lifecycle rows reserved in flight (filtered via IsReservedInFlight).
func (r *memoryRepository) CountPendingByTaskIDs(_ context.Context, taskIDs []string) (map[string]int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	counts := make(map[string]int, len(taskIDs))
	for _, taskID := range taskIDs {
		counts[taskID] = 0
	}
	if len(taskIDs) == 0 {
		return counts, nil
	}
	for _, list := range r.entries {
		for _, msg := range list {
			if msg.IsReservedInFlight() {
				continue
			}
			if _, wanted := counts[msg.TaskID]; wanted {
				counts[msg.TaskID]++
			}
		}
	}
	return counts, nil
}

func (r *memoryRepository) CountQueueDepth(_ context.Context) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	count := 0
	for _, entries := range r.entries {
		for _, entry := range entries {
			if !entry.IsReservedInFlight() {
				count++
			}
		}
	}
	return count, nil
}

// Insert appends a new entry at the tail of the session's FIFO queue.
func (r *memoryRepository) Insert(_ context.Context, msg *QueuedMessage, maxPerSession int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.insertLocked(msg, maxPerSession)
}

func (r *memoryRepository) InsertForSession(_ context.Context, identity QueueSessionIdentity, msg *QueuedMessage, maxPerSession int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if msg == nil || msg.SessionID != identity.SessionID || msg.TaskID != identity.TaskID {
		return ErrSessionIdentityMismatch
	}
	if err := r.bindIdentityLocked(identity); err != nil {
		return err
	}
	return r.insertLocked(msg, maxPerSession)
}

func (r *memoryRepository) InsertForSessionWithClaim(_ context.Context, identity QueueSessionIdentity, msg *QueuedMessage, _ QueueAttachmentClaim, maxPerSession int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if msg == nil || msg.SessionID != identity.SessionID || msg.TaskID != identity.TaskID {
		return ErrSessionIdentityMismatch
	}
	if err := r.bindIdentityLocked(identity); err != nil {
		return err
	}
	return r.insertLocked(msg, maxPerSession)
}

func (r *memoryRepository) InsertForSessionWithPolicy(
	_ context.Context,
	identity QueueSessionIdentity,
	msg *QueuedMessage,
	_ *QueueAttachmentClaim,
	maxPerSession int,
	policy AdmissionPolicy,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if msg == nil || msg.SessionID != identity.SessionID || msg.TaskID != identity.TaskID {
		return ErrSessionIdentityMismatch
	}
	if err := r.bindIdentityLocked(identity); err != nil {
		return err
	}
	if err := r.validateAutoMergePolicyLocked(identity, policy); err != nil {
		return err
	}
	return r.insertLocked(msg, maxPerSession)
}

func (r *memoryRepository) InsertForSessionWithWorkflowEntry(
	context.Context,
	QueueSessionIdentity,
	WorkflowEntryIdentity,
	*QueuedMessage,
	*QueueAttachmentClaim,
	int,
	*AdmissionPolicy,
) error {
	// The in-memory queue has no shared task repository or workflow-transition
	// transaction, so accepting a captured entry would falsely claim to fence
	// workflow moves. Callers must use the legacy path explicitly or provide a
	// transactional queue repository.
	return ErrQueueAdmissionUnavailable
}

// Restore reinserts a previously dequeued entry at its original FIFO position.
func (r *memoryRepository) Restore(_ context.Context, msg *QueuedMessage, maxPerSession int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.restoreLocked(msg, maxPerSession)
}

func (r *memoryRepository) RestoreForSession(
	_ context.Context,
	identity QueueSessionIdentity,
	msg *QueuedMessage,
	maxPerSession int,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if msg == nil || msg.SessionID != identity.SessionID || msg.TaskID != identity.TaskID {
		return ErrSessionIdentityMismatch
	}
	if err := r.bindIdentityLocked(identity); err != nil {
		return err
	}
	return r.restoreLocked(msg, maxPerSession)
}

func (r *memoryRepository) restoreLocked(msg *QueuedMessage, maxPerSession int) error {
	if msg == nil {
		return ErrEntryNotFound
	}
	if msg.reservationGenerationsCaptured &&
		r.sessionGeneration[msg.SessionID] != msg.reservationSessionGeneration {
		return ErrQueueDispatchClaimChanged
	}
	list := r.entries[msg.SessionID]
	if maxPerSession > 0 && len(list) >= maxPerSession {
		return ErrQueueFull
	}
	if msg.ID == "" {
		msg.ID = uuid.New().String()
	}
	if msg.QueuedAt.IsZero() {
		msg.QueuedAt = time.Now().UTC()
	}
	clone := cloneQueuedMessage(msg)
	index := sort.Search(len(list), func(i int) bool { return queueOrderLess(clone, list[i]) })
	list = append(list, nil)
	copy(list[index+1:], list[index:])
	list[index] = clone
	r.entries[msg.SessionID] = list
	if clone.Position > r.nextPosition[msg.SessionID] {
		r.nextPosition[msg.SessionID] = clone.Position
	}
	return nil
}

func (r *memoryRepository) GetAutoMergeOverride(
	_ context.Context,
	identity QueueSessionIdentity,
) (*AutoMergeOverride, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.validateIdentityLocked(identity); err != nil {
		return nil, err
	}
	override, ok := r.autoMergeOverrides[identity]
	if !ok {
		return nil, nil
	}
	return &override, nil
}

func (r *memoryRepository) validateIdentityLocked(identity QueueSessionIdentity) error {
	if identity.TaskID == "" || identity.SessionID == "" || identity.SessionIncarnationID == "" {
		return ErrSessionIdentityMismatch
	}
	current, ok := r.identities[identity.SessionID]
	if !ok || current != identity {
		return ErrSessionIdentityMismatch
	}
	return nil
}

func (r *memoryRepository) validateAutoMergePolicyLocked(identity QueueSessionIdentity, policy AdmissionPolicy) error {
	override, exists := r.autoMergeOverrides[identity]
	switch policy.AutoMerge.Source {
	case AutoMergeSourceGlobal:
		if exists {
			return ErrAutoMergePolicyChanged
		}
	case AutoMergeSourceSession:
		if !exists || override.Enabled != policy.AutoMerge.Enabled || override.Revision != policy.AutoMerge.Revision {
			return ErrAutoMergePolicyChanged
		}
	default:
		return ErrAutoMergePolicyChanged
	}
	return nil
}

// insertLocked performs the actual insert. Caller must already hold r.mu.
func (r *memoryRepository) insertLocked(msg *QueuedMessage, maxPerSession int) error {
	list := r.entries[msg.SessionID]
	if maxPerSession > 0 && len(list) >= maxPerSession {
		return ErrQueueFull
	}
	if msg.ID == "" {
		msg.ID = uuid.New().String()
	}
	if msg.QueuedAt.IsZero() {
		msg.QueuedAt = time.Now().UTC()
	}
	r.nextPosition[msg.SessionID]++
	msg.Position = r.nextPosition[msg.SessionID]
	clone := cloneQueuedMessage(msg)
	r.entries[msg.SessionID] = append(list, clone)
	r.resumeAutoRunAfterStopLocked(nil, msg.SessionID, msg.ResumeStopID)
	return nil
}

// RequeuePreservingFIFO inserts the entry at a position strictly lower than
// the current session head, so a superseded entry beats any new entry that
// arrives after the supersede was issued. Without this hook, the requeue
// landed at MAX+1 and a busy session starved the original message
// indefinitely — every turn-end drained the head, the superseded entry
// fell to the tail, and the next incoming message outranked it again.
//
// Decision under r.mu (caller must already hold it):
//   - existing entry with same (session_id, queued_by, coalesce_key)
//     → replace in place; preserve the existing entry's position and ID
//   - empty queue                → position = 1, fresh ID
//   - non-empty queue, no match  → position before the current head
//
// When MIN-1 is not positive, existing positions are shifted up before the
// insert. This keeps positions positive for TransferSession and future queue
// mutations while preserving the current order.
func (r *memoryRepository) RequeuePreservingFIFO(_ context.Context, msg *QueuedMessage) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.requeuePreservingFIFOLocked(msg, "")
}

func (r *memoryRepository) RequeuePreservingFIFOForSession(
	_ context.Context,
	identity QueueSessionIdentity,
	msg *QueuedMessage,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if msg == nil || msg.SessionID != identity.SessionID || msg.TaskID != identity.TaskID {
		return ErrSessionIdentityMismatch
	}
	if err := r.bindIdentityLocked(identity); err != nil {
		return err
	}
	return r.requeuePreservingFIFOLocked(msg, identity.SessionIncarnationID)
}

func (r *memoryRepository) requeuePreservingFIFOLocked(
	msg *QueuedMessage,
	expectedIncarnationID string,
) error {
	if msg == nil {
		return ErrEntryNotFound
	}
	if msg.reservationGenerationsCaptured &&
		r.sessionGeneration[msg.SessionID] != msg.reservationSessionGeneration {
		return ErrQueueDispatchClaimChanged
	}
	if msg.IsReservedDelivery() {
		return r.releaseLifecycleReservationForRetryLocked(msg, expectedIncarnationID)
	}
	list := r.entries[msg.SessionID]
	coalesceKey := metadataString(msg.Metadata, MetadataCoalesceKey)

	// Coalesce-replace only when the caller supplied a key. Reserved rows
	// belong to an active delivery and cannot be replacement targets.
	if coalesceKey != "" {
		for _, existing := range list {
			if existing.IsReservedInFlight() || existing.QueuedBy != msg.QueuedBy {
				continue
			}
			if metadataString(existing.Metadata, MetadataCoalesceKey) != coalesceKey {
				continue
			}
			existing.TaskID = msg.TaskID
			existing.Content = msg.Content
			existing.Model = msg.Model
			existing.PlanMode = msg.PlanMode
			existing.Attachments = append([]MessageAttachment(nil), msg.Attachments...)
			existing.Metadata = copyMessageMetadata(msg.Metadata, 0)
			if msg.QueuedAt.IsZero() {
				existing.QueuedAt = time.Now().UTC()
			} else {
				existing.QueuedAt = msg.QueuedAt
			}
			msg.ID = existing.ID
			msg.Position = existing.Position
			return nil
		}
	}
	if msg.ID == "" {
		msg.ID = uuid.New().String()
	}
	if msg.QueuedAt.IsZero() {
		msg.QueuedAt = time.Now().UTC()
	}
	msg.Position = r.nextRequeuePositionLocked(msg.SessionID, list)
	clone := cloneQueuedMessage(msg)
	newList := make([]*QueuedMessage, 0, len(list)+1)
	newList = append(newList, clone)
	newList = append(newList, list...)
	r.entries[msg.SessionID] = newList
	return nil
}

func (r *memoryRepository) releaseLifecycleReservationForRetryLocked(
	msg *QueuedMessage,
	expectedIncarnationID string,
) error {
	for index, existing := range r.entries[msg.SessionID] {
		if existing.ID != msg.ID || !existing.IsReservedInFlight() {
			continue
		}
		if existing.IsDeliveryAttempted() || !msg.reservationMatches(existing.Metadata) {
			return ErrEntryNotFound
		}
		if expectedIncarnationID != "" &&
			lifecycleReservationIncarnation(existing.Metadata) != expectedIncarnationID {
			return ErrEntryNotFound
		}
		coalesceKey := metadataString(existing.Metadata, MetadataCoalesceKey)
		if r.hasPendingCoalescedSuccessorLocked(
			msg.SessionID,
			index,
			existing.QueuedBy,
			coalesceKey,
		) {
			r.removeEntryLocked(msg.SessionID, index)
			return nil
		}
		releasedMetadata := copyMessageMetadata(existing.Metadata, len(msg.Metadata))
		for key, value := range msg.Metadata {
			releasedMetadata[key] = value
		}
		existing.Metadata = clearReservedMetadata(releasedMetadata)
		return nil
	}
	return ErrEntryNotFound
}

func (r *memoryRepository) hasPendingCoalescedSuccessorLocked(
	sessionID string,
	excludedIndex int,
	queuedBy, coalesceKey string,
) bool {
	if coalesceKey == "" {
		return false
	}
	for index, successor := range r.entries[sessionID] {
		if index == excludedIndex || successor.IsReservedInFlight() || successor.QueuedBy != queuedBy {
			continue
		}
		if metadataString(successor.Metadata, MetadataCoalesceKey) == coalesceKey {
			return true
		}
	}
	return false
}

func (r *memoryRepository) nextRequeuePositionLocked(sessionID string, list []*QueuedMessage) int64 {
	if len(list) == 0 {
		if r.nextPosition[sessionID] < 1 {
			r.nextPosition[sessionID] = 1
		}
		return 1
	}
	minPos := list[0].Position
	for _, entry := range list[1:] {
		if entry.Position < minPos {
			minPos = entry.Position
		}
	}
	position := minPos - 1
	if position <= 0 {
		shift := 1 - position
		for _, entry := range list {
			entry.Position += shift
		}
		position = 1
		r.nextPosition[sessionID] += shift
	}
	if position > r.nextPosition[sessionID] {
		r.nextPosition[sessionID] = position
	}
	return position
}

// AppendOrInsertTail must hold the lock for the entire check-then-insert path
// so two concurrent same-sender callers can't both observe "no matching tail"
// and race to insert separate entries (which would violate the
// append-or-insert semantics the SQLite repo achieves with a transaction).
func (r *memoryRepository) AppendOrInsertTail(ctx context.Context, sessionID, taskID, content, model, queuedBy string, planMode bool, attachments []MessageAttachment, metadata map[string]interface{}, maxPerSession int) (*QueuedMessage, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.appendOrInsertTailLocked(ctx, sessionID, taskID, content, model, queuedBy, planMode, attachments, metadata, maxPerSession)
}

func (r *memoryRepository) AppendOrInsertTailForSession(ctx context.Context, identity QueueSessionIdentity, content, model, queuedBy string, planMode bool, attachments []MessageAttachment, metadata map[string]interface{}, maxPerSession int) (*QueuedMessage, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.bindIdentityLocked(identity); err != nil {
		return nil, false, err
	}
	return r.appendOrInsertTailLocked(ctx, identity.SessionID, identity.TaskID, content, model, queuedBy, planMode, attachments, metadata, maxPerSession)
}

func (r *memoryRepository) appendOrInsertTailLocked(ctx context.Context, sessionID, taskID, content, model, queuedBy string, planMode bool, attachments []MessageAttachment, metadata map[string]interface{}, maxPerSession int) (*QueuedMessage, bool, error) {
	list := r.entries[sessionID]
	if len(list) > 0 {
		tail := list[len(list)-1]
		if tail.QueuedBy == queuedBy {
			tail.Content = tail.Content + "\n\n---\n\n" + content
			tail.Metadata = retainDirectUserInput(tail.Metadata, directUserInput(metadata))
			r.resumeAutoRunAfterStopLocked(nil, sessionID, ResumeStopIDFromContext(ctx))
			out := cloneQueuedMessage(tail)
			return out, true, nil
		}
	}

	msg := &QueuedMessage{
		SessionID:    sessionID,
		TaskID:       taskID,
		Content:      content,
		Model:        model,
		PlanMode:     planMode,
		Attachments:  attachments,
		Metadata:     metadata,
		QueuedBy:     queuedBy,
		ResumeStopID: ResumeStopIDFromContext(ctx),
	}
	if err := r.insertLocked(msg, maxPerSession); err != nil {
		return nil, false, err
	}
	return cloneQueuedMessage(msg), false, nil
}

// InsertOrReplaceByCoalesceKey replaces an entry with the same session/queued_by/coalesce key, or inserts when allowInsert is set.
func (r *memoryRepository) InsertOrReplaceByCoalesceKey(_ context.Context, msg *QueuedMessage, coalesceKey string, maxPerSession int, allowInsert bool) (*QueuedMessage, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.insertOrReplaceByCoalesceKeyLocked(msg, coalesceKey, maxPerSession, allowInsert)
}

func (r *memoryRepository) InsertOrReplaceByCoalesceKeyForSession(
	_ context.Context,
	identity QueueSessionIdentity,
	msg *QueuedMessage,
	coalesceKey string,
	maxPerSession int,
	allowInsert bool,
) (*QueuedMessage, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if msg == nil || msg.SessionID != identity.SessionID || msg.TaskID != identity.TaskID {
		return nil, false, ErrSessionIdentityMismatch
	}
	if err := r.bindIdentityLocked(identity); err != nil {
		return nil, false, err
	}
	return r.insertOrReplaceByCoalesceKeyLocked(msg, coalesceKey, maxPerSession, allowInsert)
}

func (r *memoryRepository) insertOrReplaceByCoalesceKeyLocked(
	msg *QueuedMessage,
	coalesceKey string,
	maxPerSession int,
	allowInsert bool,
) (*QueuedMessage, bool, error) {
	reservedMatch := false
	for _, existing := range r.entries[msg.SessionID] {
		if existing.QueuedBy != msg.QueuedBy {
			continue
		}
		if metadataString(existing.Metadata, MetadataCoalesceKey) != coalesceKey {
			continue
		}
		if existing.IsReservedInFlight() {
			reservedMatch = true
			continue
		}
		if msg.QueuedAt.IsZero() {
			msg.QueuedAt = time.Now().UTC()
		}
		existing.TaskID = msg.TaskID
		existing.Content = msg.Content
		existing.Model = msg.Model
		existing.PlanMode = msg.PlanMode
		existing.Attachments = append([]MessageAttachment(nil), msg.Attachments...)
		existing.Metadata = copyMessageMetadata(msg.Metadata, 0)
		existing.QueuedAt = msg.QueuedAt
		out := cloneQueuedMessage(existing)
		return out, true, nil
	}
	if !allowInsert {
		return nil, false, ErrEntryNotFound
	}
	if reservedMatch {
		maxPerSession = 0
	}
	if err := r.insertLocked(msg, maxPerSession); err != nil {
		return nil, false, err
	}
	return cloneQueuedMessage(msg), false, nil
}
func (r *memoryRepository) InsertOrReplaceLifecycleByCoalesceKey(
	_ context.Context,
	msg *QueuedMessage,
	coalesceKey string,
	maxPerSession int,
	allowInsert bool,
) (*QueuedMessage, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.insertOrReplaceLifecycleLocked(msg, coalesceKey, maxPerSession, allowInsert)
}

func (r *memoryRepository) InsertOrReplaceLifecycleByCoalesceKeyForSession(
	_ context.Context,
	identity QueueSessionIdentity,
	msg *QueuedMessage,
	coalesceKey string,
	maxPerSession int,
	allowInsert bool,
) (*QueuedMessage, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if msg == nil || msg.SessionID != identity.SessionID || msg.TaskID != identity.TaskID {
		return nil, false, ErrSessionIdentityMismatch
	}
	if err := r.bindIdentityLocked(identity); err != nil {
		return nil, false, err
	}
	return r.insertOrReplaceLifecycleLocked(msg, coalesceKey, maxPerSession, allowInsert)
}

func (r *memoryRepository) insertOrReplaceLifecycleLocked(
	msg *QueuedMessage,
	coalesceKey string,
	maxPerSession int,
	allowInsert bool,
) (*QueuedMessage, bool, error) {
	expected, ok := lifecycleGenerationFromMetadata(msg.Metadata)
	if !ok || expected != r.generation[msg.TaskID] {
		return nil, false, ErrLifecycleCancelled
	}
	reservedMatch := false
	for _, existing := range r.entries[msg.SessionID] {
		if existing.QueuedBy != msg.QueuedBy || metadataString(existing.Metadata, MetadataCoalesceKey) != coalesceKey {
			continue
		}
		if existing.IsReservedInFlight() {
			reservedMatch = true
			continue
		}
		if msg.QueuedAt.IsZero() {
			msg.QueuedAt = time.Now().UTC()
		}
		existing.TaskID = msg.TaskID
		existing.Content = msg.Content
		existing.Model = msg.Model
		existing.PlanMode = msg.PlanMode
		existing.Attachments = msg.Attachments
		existing.Metadata = msg.Metadata
		existing.QueuedAt = msg.QueuedAt
		out := *existing
		return &out, true, nil
	}
	if !allowInsert {
		return nil, false, ErrEntryNotFound
	}
	if reservedMatch {
		maxPerSession = 0
	}
	if err := r.insertLocked(msg, maxPerSession); err != nil {
		return nil, false, err
	}
	return cloneQueuedMessage(msg), false, nil
}

// ListBySession returns all entries for a session ordered by position ascending.
func (r *memoryRepository) ListBySession(_ context.Context, sessionID string) ([]QueuedMessage, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	list := r.entries[sessionID]
	out := make([]QueuedMessage, len(list))
	for i, m := range list {
		out[i] = *cloneQueuedMessage(m)
	}
	sort.Slice(out, func(i, j int) bool { return queueOrderLess(&out[i], &out[j]) })
	return out, nil
}

// ListDurableLifecycleEntries returns durable lifecycle rows in stable FIFO
// order across sessions. The startup sweep uses this view to find queue rows
// left by a crash between queue admission and attempt persistence.
func (r *memoryRepository) ListDurableLifecycleEntries(_ context.Context) ([]QueuedMessage, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []QueuedMessage
	for _, list := range r.entries {
		for _, msg := range list {
			if msg.IsDurableLifecycle() {
				out = append(out, *msg)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].SessionID == out[j].SessionID {
			return queueOrderLess(&out[i], &out[j])
		}
		return out[i].SessionID < out[j].SessionID
	})
	return out, nil
}

func (r *memoryRepository) FindByID(_ context.Context, entryID string) (*QueuedMessage, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, list := range r.entries {
		for _, message := range list {
			if message.ID == entryID {
				return cloneQueuedMessage(message), nil
			}
		}
	}
	return nil, ErrEntryNotFound
}

// ListDurableDeliveryEntries returns every retained managed-input, lifecycle,
// or plan-comment receipt in stable FIFO order.
func (r *memoryRepository) ListDurableDeliveryEntries(_ context.Context) ([]QueuedMessage, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []QueuedMessage
	for _, list := range r.entries {
		for _, msg := range list {
			if msg.IsDurableDelivery() {
				entry := cloneQueuedMessage(msg)
				entry.bindDeliveryReservation(entry.Metadata)
				out = append(out, *entry)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].SessionID == out[j].SessionID {
			return queueOrderLess(&out[i], &out[j])
		}
		return out[i].SessionID < out[j].SessionID
	})
	return out, nil
}

// CountBySession returns the number of entries for a session.
func (r *memoryRepository) CountBySession(_ context.Context, sessionID string) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.entries[sessionID]), nil
}

// dispatchableHeadIndex returns the first entry in queue order that is not on
// hold, or -1 when every entry is held.
func dispatchableHeadIndex(list []*QueuedMessage) int {
	index := -1
	for i, entry := range list {
		if entry.IsWorkflowEndpointHeld() {
			continue
		}
		if index < 0 || queueOrderLess(entry, list[index]) {
			index = i
		}
	}
	return index
}

func (r *memoryRepository) captureReservationLocked(msg *QueuedMessage) {
	msg.reservationSessionGeneration = r.sessionGeneration[msg.SessionID]
	if msg.TaskID != "" {
		msg.reservationLifecycleGeneration = r.generation[msg.TaskID]
	}
	msg.reservationGenerationsCaptured = true
}

// TakeHead atomically returns and deletes the lowest-position entry for the session.
func (r *memoryRepository) TakeHead(_ context.Context, sessionID string) (*QueuedMessage, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	list := r.entries[sessionID]
	headIndex := dispatchableHeadIndex(list)
	if headIndex < 0 {
		return nil, nil
	}
	head := list[headIndex]
	r.entries[sessionID] = append(list[:headIndex], list[headIndex+1:]...)
	if len(r.entries[sessionID]) == 0 {
		delete(r.entries, sessionID)
	}
	out := cloneQueuedMessage(head)
	r.captureReservationLocked(out)
	return out, nil
}

// ReserveHead returns the lowest-position entry, deleting ordinary rows and retaining durable deliveries.
func (r *memoryRepository) ReserveHead(_ context.Context, sessionID string) (*QueuedMessage, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.reserveHeadLocked(sessionID, nil, false), nil
}

func (r *memoryRepository) reserveHeadLocked(
	sessionID string,
	identity *QueueSessionIdentity,
	retainOrdinary bool,
) *QueuedMessage {
	list := r.entries[sessionID]
	headIndex := dispatchableHeadIndex(list)
	if headIndex < 0 {
		return nil
	}
	head := list[headIndex]
	if r.sendNowClaimContainsLocked(sessionID, head.ID) {
		return nil
	}
	if head.IsDeliveryAttempted() && !isManagedInputQueueEntry(head) {
		r.removeEntryLocked(sessionID, headIndex)
		return r.reserveHeadLocked(sessionID, identity, retainOrdinary)
	}
	if head.IsDurablePlanComment() && head.IsReservedInFlight() {
		reservationIncarnation := lifecycleReservationIncarnation(head.Metadata)
		expiresAt := deliveryReservationExpiresAt(head.Metadata)
		if (identity == nil || reservationIncarnation == "" ||
			reservationIncarnation == identity.SessionIncarnationID) &&
			deliveryReservationToken(head.Metadata) != "" && expiresAt.After(time.Now()) {
			return nil
		}
	}
	if head.IsDurableDelivery() || retainOrdinary {
		if reservationBelongsToDifferentIncarnation(head.Metadata, identity) {
			r.removeEntryLocked(sessionID, headIndex)
			return r.reserveHeadLocked(sessionID, identity, retainOrdinary)
		}
		out := reserveMemoryDelivery(head, identity)
		r.captureReservationLocked(out)
		return out
	}
	out := cloneQueuedMessage(head)
	r.captureReservationLocked(out)
	r.removeEntryLocked(sessionID, headIndex)
	return out
}

func reservationBelongsToDifferentIncarnation(
	metadata map[string]interface{},
	identity *QueueSessionIdentity,
) bool {
	reservationIncarnation := lifecycleReservationIncarnation(metadata)
	return identity != nil && reservationIncarnation != "" &&
		reservationIncarnation != identity.SessionIncarnationID
}

func reserveMemoryDelivery(
	head *QueuedMessage,
	identity *QueueSessionIdentity,
) *QueuedMessage {
	out := cloneQueuedMessage(head)
	out.Metadata = clearReservedMetadata(head.Metadata)
	out.reservedDelivery = true
	out.reservedLifecycleDelivery = head.IsDurableLifecycle()
	incarnationID := ""
	if identity != nil {
		out.reservationIdentity = *identity
		incarnationID = identity.SessionIncarnationID
	}
	out.lifecycleReservationID = uuid.NewString()
	reservationMetadata := markReservedMetadataForIncarnation(
		markReservedMetadata(out.Metadata, out.lifecycleReservationID), incarnationID,
	)
	if head.IsDurablePlanComment() {
		reservationMetadata, out.reservationToken, out.reservationExpiresAt = markReservedMetadataWithLease(
			reservationMetadata, incarnationID, time.Now(),
		)
	}
	head.Metadata = reservationMetadata
	return out
}

func (r *memoryRepository) removeEntryLocked(sessionID string, index int) {
	list := r.entries[sessionID]
	r.entries[sessionID] = append(list[:index], list[index+1:]...)
	if len(r.entries[sessionID]) == 0 {
		delete(r.entries, sessionID)
	}
}

// GetAutoRun returns true when no explicit policy exists.
func (r *memoryRepository) GetAutoRun(_ context.Context, sessionID string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.autoRunLocked(sessionID), nil
}

func (r *memoryRepository) autoRunLocked(sessionID string) bool {
	enabled, exists := r.autoRun[sessionID]
	return !exists || enabled
}
func (r *memoryRepository) autoRunForIdentityLocked(identity QueueSessionIdentity) bool {
	enabled, exists := r.autoRun[identity.SessionID]
	if !exists {
		return true
	}
	incarnationID := r.autoRunIncarnation[identity.SessionID]
	if incarnationID == "" {
		r.autoRunIncarnation[identity.SessionID] = identity.SessionIncarnationID
		return enabled
	}
	if incarnationID != identity.SessionIncarnationID {
		return true
	}
	return enabled
}

func identityPointer(identity QueueSessionIdentity) *QueueSessionIdentity {
	if identity.SessionIncarnationID == "" {
		return nil
	}
	return &identity
}

func (r *memoryRepository) setAutoRunLocked(
	identity *QueueSessionIdentity,
	sessionID string,
	enabled bool,
) {
	r.setAutoRunStateLocked(identity, sessionID, enabled, "")
}

func (r *memoryRepository) setAutoRunStateLocked(
	identity *QueueSessionIdentity,
	sessionID string,
	enabled bool,
	stopID string,
) {
	if enabled {
		stopID = ""
	}
	r.autoRun[sessionID] = enabled
	if stopID == "" {
		delete(r.autoRunStopID, sessionID)
	} else {
		r.autoRunStopID[sessionID] = stopID
	}
	if identity == nil {
		r.autoRunIncarnation[sessionID] = ""
		return
	}
	r.autoRunIncarnation[sessionID] = identity.SessionIncarnationID
}

func (r *memoryRepository) autoRunStateLocked(identity *QueueSessionIdentity, sessionID string) (bool, string) {
	if identity == nil {
		enabled := r.autoRunLocked(sessionID)
		if enabled {
			return true, ""
		}
		return false, r.autoRunStopID[sessionID]
	}
	enabled, exists := r.autoRun[sessionID]
	if !exists {
		return true, ""
	}
	incarnationID := r.autoRunIncarnation[sessionID]
	if incarnationID == "" {
		r.autoRunIncarnation[sessionID] = identity.SessionIncarnationID
		if enabled {
			return true, ""
		}
		return false, r.autoRunStopID[sessionID]
	}
	if incarnationID != identity.SessionIncarnationID {
		return true, ""
	}
	if enabled {
		return true, ""
	}
	return false, r.autoRunStopID[sessionID]
}

// GetAutoRunStopID returns the Stop pause ID while Auto-run is OFF due to Stop.
func (r *memoryRepository) GetAutoRunStopID(_ context.Context, sessionID string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.autoRunLocked(sessionID) {
		return "", nil
	}
	return r.autoRunStopID[sessionID], nil
}

// PauseAutoRunForStop persists Auto-run OFF with a fresh Stop ID when ON and eligible,
// or rotates the Stop ID when already Stop-paused.
func (r *memoryRepository) PauseAutoRunForStop(_ context.Context, sessionID string, requirePending bool) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.pauseAutoRunForStopLocked(nil, sessionID, requirePending), nil
}

func (r *memoryRepository) PauseAutoRunForStopForSession(
	_ context.Context,
	identity QueueSessionIdentity,
	requirePending bool,
) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.bindIdentityLocked(identity); err != nil {
		return false, err
	}
	return r.pauseAutoRunForStopLocked(&identity, identity.SessionID, requirePending), nil
}

func (r *memoryRepository) pauseAutoRunForStopLocked(
	identity *QueueSessionIdentity,
	sessionID string,
	requirePending bool,
) bool {
	enabled, currentStopID := r.autoRunStateLocked(identity, sessionID)
	if !enabled {
		if currentStopID != "" {
			r.setAutoRunStateLocked(identity, sessionID, false, uuid.New().String())
		}
		return false
	}
	if requirePending {
		hasPending := false
		for _, msg := range r.entries[sessionID] {
			if !msg.IsReservedInFlight() {
				hasPending = true
				break
			}
		}
		if !hasPending {
			return false
		}
	}
	r.setAutoRunStateLocked(identity, sessionID, false, uuid.New().String())
	return true
}

// ResumeAutoRunAfterStop turns Auto-run ON only when OFF with the exact expected Stop ID.
func (r *memoryRepository) ResumeAutoRunAfterStop(_ context.Context, sessionID, expectedStopID string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.resumeAutoRunAfterStopLocked(nil, sessionID, expectedStopID), nil
}

func (r *memoryRepository) ResumeAutoRunAfterStopForSession(
	_ context.Context,
	identity QueueSessionIdentity,
	expectedStopID string,
) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.bindIdentityLocked(identity); err != nil {
		return false, err
	}
	return r.resumeAutoRunAfterStopLocked(&identity, identity.SessionID, expectedStopID), nil
}

func (r *memoryRepository) resumeAutoRunAfterStopLocked(
	identity *QueueSessionIdentity,
	sessionID, expectedStopID string,
) bool {
	if expectedStopID == "" {
		return false
	}
	enabled, currentStopID := r.autoRunStateLocked(identity, sessionID)
	if enabled || currentStopID != expectedStopID {
		return false
	}
	r.setAutoRunStateLocked(identity, sessionID, true, "")
	return true
}

// SetAutoRun persists the per-session automatic-drain policy.
func (r *memoryRepository) SetAutoRun(_ context.Context, sessionID string, enabled bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.setAutoRunLocked(nil, sessionID, enabled)
	return nil
}

func (r *memoryRepository) SetAutoRunForSession(_ context.Context, identity QueueSessionIdentity, enabled bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.bindIdentityLocked(identity); err != nil {
		return err
	}
	r.setAutoRunLocked(&identity, identity.SessionID, enabled)
	return nil
}

// PauseAutoRunIfPending persists OFF only while visible work remains.
func (r *memoryRepository) PauseAutoRunIfPending(_ context.Context, sessionID string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.pauseAutoRunIfPendingLocked(nil, sessionID), nil
}

func (r *memoryRepository) PauseAutoRunIfPendingForSession(
	_ context.Context,
	identity QueueSessionIdentity,
) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.bindIdentityLocked(identity); err != nil {
		return false, err
	}
	return r.pauseAutoRunIfPendingLocked(&identity, identity.SessionID), nil
}

func (r *memoryRepository) pauseAutoRunIfPendingLocked(
	identity *QueueSessionIdentity,
	sessionID string,
) bool {
	for _, msg := range r.entries[sessionID] {
		if msg.IsReservedInFlight() {
			continue
		}
		r.setAutoRunLocked(identity, sessionID, false)
		return true
	}
	return false
}

// ReserveHeadIfAutoRun atomically checks policy and reserves the FIFO head.
func (r *memoryRepository) ReserveHeadIfAutoRun(_ context.Context, sessionID string) (*QueuedMessage, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.autoRunLocked(sessionID) {
		return nil, false, nil
	}
	return r.reserveHeadLocked(sessionID, nil, false), true, nil
}

func (r *memoryRepository) ReserveHeadIfAutoRunForSession(_ context.Context, identity QueueSessionIdentity) (*QueuedMessage, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.bindIdentityLocked(identity); err != nil {
		return nil, true, err
	}
	if !r.autoRunForIdentityLocked(identity) {
		return nil, false, nil
	}
	return r.reserveHeadLocked(identity.SessionID, &identity, false), true, nil
}

func (r *memoryRepository) ReserveHeadForDeliveryIfAutoRunForSession(
	_ context.Context,
	identity QueueSessionIdentity,
) (*QueuedMessage, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.bindIdentityLocked(identity); err != nil {
		return nil, true, err
	}
	if !r.autoRunForIdentityLocked(identity) {
		return nil, false, nil
	}
	return r.reserveHeadLocked(identity.SessionID, &identity, true), true, nil
}

// AcknowledgeReserved removes only the exact lifecycle delivery attempt.
func (r *memoryRepository) AcknowledgeReserved(_ context.Context, reserved *QueuedMessage) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	list := r.entries[reserved.SessionID]
	for i, msg := range list {
		if msg.ID != reserved.ID {
			continue
		}
		storedReservationID, _ := msg.Metadata[metadataLifecycleReservationID].(string)
		if reserved.lifecycleReservationID == "" || storedReservationID != reserved.lifecycleReservationID {
			return ErrLifecycleReservationChanged
		}
		r.entries[reserved.SessionID] = append(list[:i], list[i+1:]...)
		if len(r.entries[reserved.SessionID]) == 0 {
			delete(r.entries, reserved.SessionID)
		}
		return nil
	}
	return ErrEntryNotFound
}

func (r *memoryRepository) AcknowledgeByID(_ context.Context, sessionID, entryID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for index, msg := range r.entries[sessionID] {
		if msg.ID != entryID {
			continue
		}
		if !msg.IsReservedInFlight() {
			return ErrEntryNotFound
		}
		r.removeEntryLocked(sessionID, index)
		return nil
	}
	return ErrEntryNotFound
}

func (r *memoryRepository) AcknowledgeByIDForSession(
	_ context.Context,
	identity QueueSessionIdentity,
	reserved *QueuedMessage,
) error {
	if reserved == nil {
		return ErrEntryNotFound
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.bindIdentityLocked(identity); err != nil {
		return err
	}
	for index, msg := range r.entries[identity.SessionID] {
		if msg.ID != reserved.ID {
			continue
		}
		if !msg.IsReservedInFlight() ||
			lifecycleReservationIncarnation(msg.Metadata) != identity.SessionIncarnationID ||
			!reserved.reservationMatches(msg.Metadata) {
			return ErrEntryNotFound
		}
		r.removeEntryLocked(identity.SessionID, index)
		return nil
	}
	return ErrEntryNotFound
}

func (r *memoryRepository) MarkDeliveryAttemptedForSession(
	_ context.Context,
	identity QueueSessionIdentity,
	messages []QueuedMessage,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.bindIdentityLocked(identity); err != nil {
		return err
	}
	stored := make(map[string]*QueuedMessage, len(messages))
	seen := make(map[string]struct{}, len(messages))
	for index := range messages {
		candidate := &messages[index]
		if candidate.ID == "" || candidate.SessionID != identity.SessionID ||
			candidate.TaskID != identity.TaskID ||
			(!candidate.IsDurablePlanComment() && !isManagedInputQueueEntry(candidate)) {
			return ErrEntryNotFound
		}
		if _, duplicate := seen[candidate.ID]; duplicate {
			return ErrQueueChanged
		}
		seen[candidate.ID] = struct{}{}
		var found *QueuedMessage
		for _, msg := range r.entries[identity.SessionID] {
			if msg.ID == candidate.ID {
				found = msg
				break
			}
		}
		if found == nil || !found.IsReservedInFlight() ||
			lifecycleReservationIncarnation(found.Metadata) != identity.SessionIncarnationID ||
			!candidate.reservationMatches(found.Metadata) {
			return ErrEntryNotFound
		}
		stored[candidate.ID] = found
	}
	for _, msg := range stored {
		msg.Metadata[MetadataDeliveryAttempted] = true
		msg.Metadata[metadataUserMessageRecorded] = true
	}
	return nil
}

func (r *memoryRepository) ReleaseDeliveryReservationForSession(
	_ context.Context,
	identity QueueSessionIdentity,
	reserved *QueuedMessage,
) error {
	if reserved == nil {
		return ErrEntryNotFound
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.bindIdentityLocked(identity); err != nil {
		return err
	}
	for index, msg := range r.entries[identity.SessionID] {
		if msg.ID != reserved.ID {
			continue
		}
		if !msg.IsReservedInFlight() || msg.IsDeliveryAttempted() ||
			lifecycleReservationIncarnation(msg.Metadata) != identity.SessionIncarnationID ||
			!reserved.reservationMatches(msg.Metadata) {
			return ErrEntryNotFound
		}
		coalesceKey := metadataString(msg.Metadata, MetadataCoalesceKey)
		if r.hasPendingCoalescedSuccessorLocked(
			identity.SessionID,
			index,
			msg.QueuedBy,
			coalesceKey,
		) {
			r.removeEntryLocked(identity.SessionID, index)
			return nil
		}
		msg.Metadata = clearReservedMetadata(msg.Metadata)
		return nil
	}
	return ErrEntryNotFound
}
func (r *memoryRepository) DiscardLifecycleReservation(
	_ context.Context,
	identity QueueSessionIdentity,
	reserved *QueuedMessage,
) error {
	if reserved == nil {
		return ErrEntryNotFound
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for index, msg := range r.entries[identity.SessionID] {
		if msg.ID != reserved.ID {
			continue
		}
		if !msg.IsReservedInFlight() ||
			lifecycleReservationIncarnation(msg.Metadata) != identity.SessionIncarnationID ||
			!reserved.reservationMatches(msg.Metadata) {
			return ErrEntryNotFound
		}
		r.removeEntryLocked(identity.SessionID, index)
		return nil
	}
	return ErrEntryNotFound
}

// TakeByID atomically returns and deletes the entry identified by entryID,
// regardless of its FIFO position. Unlike DeleteByID, it has no
// QueuedByAgent guard — see the Repository interface doc comment.
func (r *memoryRepository) TakeByID(_ context.Context, sessionID, entryID string) (*QueuedMessage, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.takeByIDLocked(sessionID, entryID), nil
}
func (r *memoryRepository) TakeByIDForSession(
	_ context.Context,
	identity QueueSessionIdentity,
	entryID string,
) (*QueuedMessage, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.bindIdentityLocked(identity); err != nil {
		return nil, err
	}
	return r.takeByIDLocked(identity.SessionID, entryID), nil
}

func (r *memoryRepository) takeByIDLocked(sessionID, entryID string) *QueuedMessage {
	list, ok := r.entries[sessionID]
	if !ok {
		return nil
	}
	for i, message := range list {
		if message.ID != entryID {
			continue
		}
		r.entries[sessionID] = append(list[:i], list[i+1:]...)
		if len(r.entries[sessionID]) == 0 {
			delete(r.entries, sessionID)
		}
		out := cloneQueuedMessage(message)
		r.captureReservationLocked(out)
		return out
	}
	return nil
}

// ClaimSendNow atomically claims the exact ordered source snapshot for a send-now dispatch.
func (r *memoryRepository) ClaimSendNow(_ context.Context, sessionID string, expected []QueuedMessage) (*SendNowClaim, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.claimSendNowLocked(r.identities[sessionID], sessionID, expected, false)
}

func (r *memoryRepository) ClaimSendNowForSession(_ context.Context, identity QueueSessionIdentity, expected []QueuedMessage) (*SendNowClaim, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.bindIdentityLocked(identity); err != nil {
		return nil, err
	}
	return r.claimSendNowLocked(identity, identity.SessionID, expected, false)
}

func (r *memoryRepository) ClaimSendNowForSessionPreservingAutoRun(
	_ context.Context,
	identity QueueSessionIdentity,
	expected []QueuedMessage,
) (*SendNowClaim, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.bindIdentityLocked(identity); err != nil {
		return nil, err
	}
	return r.claimSendNowLocked(identity, identity.SessionID, expected, true)
}

func (r *memoryRepository) claimSendNowLocked(
	identity QueueSessionIdentity,
	sessionID string,
	expected []QueuedMessage,
	preserveAutoRun bool,
) (*SendNowClaim, error) {
	if len(expected) == 0 {
		return nil, ErrSendNowEmpty
	}

	requested, err := requestedSendNowIDs(expected)
	if err != nil {
		return nil, err
	}

	list := r.entries[sessionID]
	selected := make([]*QueuedMessage, 0, len(expected))
	for _, entry := range list {
		if _, ok := requested[entry.ID]; !ok {
			continue
		}
		if entry.IsReservedInFlight() {
			return nil, ErrSendNowReservationConflict
		}
		selected = append(selected, entry)
	}
	if len(selected) != len(expected) {
		return nil, ErrSendNowClaimChanged
	}
	if err := validateSendNowSnapshot(selected, expected); err != nil {
		return nil, ErrSendNowClaimChanged
	}
	sessionGeneration := r.sessionGeneration[sessionID]

	sources := cloneSendNowSources(selected)
	bindSendNowDeliveryReservations(sources, identity)
	envelope, err := BuildSendNowEnvelope(sources)
	if err != nil {
		return nil, err
	}
	generations := make(map[string]int64)
	for _, source := range sources {
		if source.TaskID != "" {
			generations[source.TaskID] = r.generation[source.TaskID]
		}
	}

	sourceByID := make(map[string]*QueuedMessage, len(sources))
	for index := range sources {
		sourceByID[sources[index].ID] = &sources[index]
	}
	remaining := make([]*QueuedMessage, 0, len(list))
	for _, entry := range list {
		if _, ok := requested[entry.ID]; !ok {
			remaining = append(remaining, entry)
			continue
		}
		if entry.IsDurableDelivery() {
			metadata := markReservedMetadataForIncarnation(
				markReservedMetadata(entry.Metadata, uuid.NewString()), identity.SessionIncarnationID,
			)
			var token string
			var expiresAt time.Time
			if entry.IsDurablePlanComment() {
				metadata, token, expiresAt = markReservedMetadataWithLease(
					metadata, identity.SessionIncarnationID, time.Now(),
				)
			}
			entry.Metadata = metadata
			if source := sourceByID[entry.ID]; source != nil {
				source.reservationToken = token
				source.reservationExpiresAt = expiresAt
			}
			remaining = append(remaining, entry)
		}
	}
	if len(remaining) == 0 {
		delete(r.entries, sessionID)
	} else {
		r.entries[sessionID] = remaining
	}
	claimIDs := r.sendNowClaims[sessionID]
	if claimIDs == nil {
		claimIDs = make(map[string]struct{}, len(sources))
	}
	for _, source := range sources {
		// Every source belongs to its claim while it is open. A later claim
		// adds its own sources without dropping an earlier claim's durable
		// ownership; settlement removes only the settling claim's sources.
		claimIDs[source.ID] = struct{}{}
	}
	r.sendNowClaims[sessionID] = claimIDs
	if !preserveAutoRun {
		r.setAutoRunLocked(identityPointer(identity), sessionID, true)
	}
	r.sendNowGeneration[sessionID]++
	return &SendNowClaim{
		ClaimID:             uuid.NewString(),
		Identity:            identity,
		OperationGeneration: r.sendNowGeneration[sessionID],
		Sources:             sources,
		Dispatch:            *envelope,
		SourceGenerations:   generations,
		SessionGeneration:   sessionGeneration,
	}, nil
}

func (r *memoryRepository) validateSendNowClaimAuthority(
	ctx context.Context,
	claim *SendNowClaim,
) error {
	if claim.Identity.SessionIncarnationID == "" || r.authority == nil {
		return nil
	}
	current, err := r.authority(ctx, claim.Identity.TaskID, claim.Identity.SessionID)
	if err != nil || current != claim.Identity {
		return ErrSessionIdentityMismatch
	}
	return nil
}

func (r *memoryRepository) validateSendNowClaimLocked(claim *SendNowClaim) (string, error) {
	sessionID := claim.Sources[0].SessionID
	if claim.Identity.SessionIncarnationID != "" && r.identities[sessionID] != claim.Identity {
		return "", ErrSessionIdentityMismatch
	}
	if claim.OperationGeneration > 0 && r.sendNowGeneration[sessionID] != claim.OperationGeneration {
		return "", ErrSendNowClaimChanged
	}
	return sessionID, nil
}

// RestoreSendNowClaim puts every claimed source back at its original position.
func (r *memoryRepository) RestoreSendNowClaim(ctx context.Context, claim *SendNowClaim) error {
	if claim == nil || len(claim.Sources) == 0 {
		return ErrSendNowEmpty
	}
	if err := r.validateSendNowClaimAuthority(ctx, claim); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	sessionID, err := r.validateSendNowClaimLocked(claim)
	if err != nil {
		return err
	}
	generations := make(map[string]int64)
	for _, source := range claim.Sources {
		if source.TaskID != "" {
			generations[source.TaskID] = r.generation[source.TaskID]
		}
	}
	sessionChanged := claim.SessionGeneration != r.sessionGeneration[sessionID]
	if sessionChanged && !sendNowClaimSourcesAllInvalidated(claim, generations) {
		return ErrSendNowClaimChanged
	}
	list := r.entries[sessionID]
	existing := make(map[string]*QueuedMessage, len(list))
	for _, entry := range list {
		existing[entry.ID] = entry
	}
	if err := validateMemorySendNowRestore(claim, sessionID, existing, r.generation); err != nil {
		return err
	}

	for _, source := range claim.Sources {
		if sendNowSourceGenerationChanged(claim, source, r.generation[source.TaskID]) {
			continue
		}
		if existing[source.ID] != nil {
			if source.IsDurableDelivery() {
				existing[source.ID].Metadata = restoreSendNowMetadata(existing[source.ID].Metadata, source.Metadata)
			}
			continue
		}
		clone := cloneQueuedMessage(&source)
		clone.Metadata = clearReservedMetadata(clone.Metadata)
		list = append(list, clone)
		if clone.Position > r.nextPosition[sessionID] {
			r.nextPosition[sessionID] = clone.Position
		}
	}
	sort.Slice(list, func(i, j int) bool { return queueOrderLess(list[i], list[j]) })
	r.entries[sessionID] = list
	r.removeSendNowClaimOwnershipLocked(sessionID, claim.Sources)
	return nil
}

// validateMemorySendNowRestore verifies the stored entries still match the claim before restoring.
func validateMemorySendNowRestore(
	claim *SendNowClaim,
	sessionID string,
	existing map[string]*QueuedMessage,
	generations map[string]int64,
) error {
	for _, source := range claim.Sources {
		if source.SessionID != sessionID {
			return ErrSendNowClaimChanged
		}
		if sendNowSourceGenerationChanged(claim, source, generations[source.TaskID]) {
			continue
		}
		entry := existing[source.ID]
		if source.IsDurableDelivery() {
			if entry == nil || entry.IsDeliveryAttempted() || !source.reservationMatches(entry.Metadata) ||
				(!entry.IsReservedInFlight() && !sameQueuedMessageContent(entry, &source)) {
				return ErrSendNowClaimChanged
			}
			continue
		}
		if entry != nil && entry.IsReservedInFlight() {
			return ErrSendNowClaimChanged
		}
	}
	return nil
}

// AcknowledgeSendNowClaim removes every durable source after the replacement prompt is accepted.
func (r *memoryRepository) AcknowledgeSendNowClaim(ctx context.Context, claim *SendNowClaim) error {
	if claim == nil || len(claim.Sources) == 0 {
		return ErrSendNowEmpty
	}
	if err := r.validateSendNowClaimAuthority(ctx, claim); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	sessionID, err := r.validateSendNowClaimLocked(claim)
	if err != nil {
		return err
	}
	generations := make(map[string]int64)
	for _, source := range claim.Sources {
		if source.TaskID != "" {
			generations[source.TaskID] = r.generation[source.TaskID]
		}
	}
	if claim.SessionGeneration != r.sessionGeneration[sessionID] &&
		!sendNowClaimSourcesAllInvalidated(claim, generations) {
		return ErrSendNowClaimChanged
	}
	requested := make(map[string]*QueuedMessage)
	for _, source := range claim.Sources {
		if source.SessionID != sessionID {
			return ErrSendNowClaimChanged
		}
		if source.TaskID != "" {
			generations[source.TaskID] = r.generation[source.TaskID]
		}
		if !source.IsDurableDelivery() || sendNowSourceGenerationChanged(claim, source, generations[source.TaskID]) {
			continue
		}
		sourceCopy := source
		requested[source.ID] = &sourceCopy
	}
	for _, entry := range r.entries[sessionID] {
		if source, ok := requested[entry.ID]; ok {
			if !entry.IsReservedInFlight() || !source.reservationMatches(entry.Metadata) {
				return ErrSendNowClaimChanged
			}
		}
	}
	if len(requested) == 0 {
		return nil
	}
	list := r.entries[sessionID]
	remaining := list[:0]
	for _, entry := range list {
		if _, ok := requested[entry.ID]; !ok {
			remaining = append(remaining, entry)
		}
	}
	if len(remaining) == 0 {
		delete(r.entries, sessionID)
	} else {
		r.entries[sessionID] = remaining
	}
	r.removeSendNowClaimOwnershipLocked(sessionID, claim.Sources)
	return nil
}

// CanReleaseSendNowClaim reports whether this exact claim still owns its
// source set and no successor owns a surviving source.
func (r *memoryRepository) CanReleaseSendNowClaim(ctx context.Context, claim *SendNowClaim) (bool, error) {
	if claim == nil || len(claim.Sources) == 0 {
		return false, ErrSendNowEmpty
	}
	if err := r.validateSendNowClaimAuthority(ctx, claim); err != nil {
		return false, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	sessionID := claim.Sources[0].SessionID
	owned := r.sendNowClaims[sessionID]
	if len(owned) == 0 || !sendNowClaimOwnsAllSources(owned, claim) {
		return false, nil
	}
	return r.sendNowClaimSourcesReleaseableLocked(sessionID, claim), nil
}

func (r *memoryRepository) sendNowClaimSourcesReleaseableLocked(sessionID string, claim *SendNowClaim) bool {
	sourcesByID := make(map[string]QueuedMessage, len(claim.Sources))
	for _, source := range claim.Sources {
		sourcesByID[source.ID] = source
	}
	for _, entry := range r.entries[sessionID] {
		source, ok := sourcesByID[entry.ID]
		if !ok {
			continue
		}
		if !entry.IsReservedInFlight() && !sameQueuedMessageContent(entry, &source) {
			return false
		}
	}
	return true
}

// ReleaseSendNowClaim removes an unrestorable claim and the source rows it
// still owns.
func (r *memoryRepository) ReleaseSendNowClaim(ctx context.Context, claim *SendNowClaim) (bool, error) {
	if claim == nil || len(claim.Sources) == 0 {
		return false, ErrSendNowEmpty
	}
	if err := r.validateSendNowClaimAuthority(ctx, claim); err != nil {
		return false, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.releaseSendNowClaimLocked(claim), nil
}

func (r *memoryRepository) releaseSendNowClaimLocked(claim *SendNowClaim) bool {
	sessionID := claim.Sources[0].SessionID
	owned := r.sendNowClaims[sessionID]
	if len(owned) == 0 {
		return !r.sendNowClaimRowsPresentLocked(sessionID, claim)
	}
	if !sendNowClaimOwnsAllSources(owned, claim) {
		return false
	}
	settled := r.removeReleasedSendNowSourcesLocked(sessionID, claim)
	r.removeSendNowClaimOwnershipLocked(sessionID, claim.Sources)
	return settled
}

func (r *memoryRepository) removeSendNowClaimOwnershipLocked(sessionID string, sources []QueuedMessage) {
	owned := r.sendNowClaims[sessionID]
	for _, source := range sources {
		delete(owned, source.ID)
	}
	if len(owned) == 0 {
		delete(r.sendNowClaims, sessionID)
	}
}

func (r *memoryRepository) sendNowClaimRowsPresentLocked(sessionID string, claim *SendNowClaim) bool {
	for _, source := range claim.Sources {
		for _, entry := range r.entries[sessionID] {
			if entry.ID == source.ID {
				return true
			}
		}
	}
	return false
}

func sendNowClaimOwnsAllSources(owned map[string]struct{}, claim *SendNowClaim) bool {
	for _, source := range claim.Sources {
		if _, ok := owned[source.ID]; !ok {
			return false
		}
	}
	return true
}

func (r *memoryRepository) removeReleasedSendNowSourcesLocked(sessionID string, claim *SendNowClaim) bool {
	sourcesByID := make(map[string]QueuedMessage, len(claim.Sources))
	for _, source := range claim.Sources {
		sourcesByID[source.ID] = source
	}
	settled := true
	list := r.entries[sessionID]
	remaining := list[:0]
	for _, entry := range list {
		source, ok := sourcesByID[entry.ID]
		if !ok || (!entry.IsReservedInFlight() && !sameQueuedMessageContent(entry, &source)) {
			if ok {
				settled = false
			}
			remaining = append(remaining, entry)
			continue
		}
		// This source row belongs to the claim being released. Drop it so
		// FIFO cannot deliver it after the message is marked not delivered.
	}
	if len(remaining) == 0 {
		delete(r.entries, sessionID)
	} else {
		r.entries[sessionID] = remaining
	}
	return settled
}

// cloneSendNowSources deep-copies the claimed sources so later mutation cannot alter the claim.
func cloneSendNowSources(entries []*QueuedMessage) []QueuedMessage {
	sources := make([]QueuedMessage, 0, len(entries))
	for _, entry := range entries {
		clone := cloneQueuedMessage(entry)
		clone.Metadata = clearReservedMetadata(clone.Metadata)
		if entry.IsDurableDelivery() {
			clone.reservedDelivery = true
			clone.reservedLifecycleDelivery = entry.IsDurableLifecycle()
		}
		sources = append(sources, *clone)
	}
	return sources
}

// cloneQueuedMessage deep-copies a queued message including metadata and attachments.
func cloneQueuedMessage(entry *QueuedMessage) *QueuedMessage {
	if entry == nil {
		return nil
	}
	clone := *entry
	clone.Attachments = append([]MessageAttachment(nil), entry.Attachments...)
	clone.Metadata = copyMessageMetadata(entry.Metadata, 0)
	return &clone
}

func cloneQueuedMessages(entries []*QueuedMessage) []QueuedMessage {
	clones := make([]QueuedMessage, 0, len(entries))
	for _, entry := range entries {
		clones = append(clones, *cloneQueuedMessage(entry))
	}
	return clones
}

// sameQueuedMessageContent reports whether two entries carry identical content, attachments, and metadata.
func sameQueuedMessageContent(left, right *QueuedMessage) bool {
	if left == nil || right == nil {
		return false
	}
	leftCopy := cloneQueuedMessage(left)
	rightCopy := cloneQueuedMessage(right)
	// PostgreSQL stores TIMESTAMP values at microsecond precision. Normalize
	// both snapshots before comparing so a caller's nanosecond timestamp does
	// not look like a queue mutation after a round trip through the database.
	leftCopy.QueuedAt = leftCopy.QueuedAt.Truncate(time.Microsecond)
	rightCopy.QueuedAt = rightCopy.QueuedAt.Truncate(time.Microsecond)
	leftCopy.Metadata = clearReservedMetadata(leftCopy.Metadata)
	rightCopy.Metadata = clearReservedMetadata(rightCopy.Metadata)
	leftCopy.reservedDelivery = false
	rightCopy.reservedDelivery = false
	leftCopy.reservedLifecycleDelivery = false
	rightCopy.reservedLifecycleDelivery = false
	leftCopy.dispatchAttemptID = ""
	rightCopy.dispatchAttemptID = ""
	leftCopy.lifecycleReservationID = ""
	rightCopy.lifecycleReservationID = ""
	leftCopy.reservationSessionGeneration = 0
	rightCopy.reservationSessionGeneration = 0
	leftCopy.reservationLifecycleGeneration = 0
	rightCopy.reservationLifecycleGeneration = 0
	leftCopy.reservationGenerationsCaptured = false
	rightCopy.reservationGenerationsCaptured = false
	return reflect.DeepEqual(leftCopy, rightCopy)
}

// UpdateContent replaces the content of an entry owned by queuedBy.
func (r *memoryRepository) UpdateContent(ctx context.Context, sessionID, entryID, content string, attachments []MessageAttachment, queuedBy string) error {
	return r.UpdateContentAndMetadata(ctx, sessionID, entryID, content, attachments, nil, queuedBy)
}

// UpdateContentAndMetadata replaces content and applies metadata updates to an entry owned by queuedBy.
func (r *memoryRepository) UpdateContentAndMetadata(_ context.Context, sessionID, entryID, content string, attachments []MessageAttachment, metadataUpdates map[string]interface{}, queuedBy string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.updateContentAndMetadataLocked(sessionID, entryID, content, attachments, metadataUpdates, queuedBy)
}

func (r *memoryRepository) UpdateContentAndMetadataForSession(_ context.Context, identity QueueSessionIdentity, entryID, content string, attachments []MessageAttachment, metadataUpdates map[string]interface{}, queuedBy string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.bindIdentityLocked(identity); err != nil {
		return err
	}
	return r.updateContentAndMetadataLocked(identity.SessionID, entryID, content, attachments, metadataUpdates, queuedBy)
}

func (r *memoryRepository) UpdateContentAndMetadataForSessionWithClaim(_ context.Context, identity QueueSessionIdentity, entryID, content string, attachments []MessageAttachment, metadataUpdates map[string]interface{}, queuedBy string, _ QueueAttachmentClaim) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.bindIdentityLocked(identity); err != nil {
		return err
	}
	return r.updateContentAndMetadataLocked(identity.SessionID, entryID, content, attachments, metadataUpdates, queuedBy)
}

func (r *memoryRepository) updateContentAndMetadataLocked(sessionID, entryID, content string, attachments []MessageAttachment, metadataUpdates map[string]interface{}, queuedBy string) error {
	if queuedBy == "" || IsReservedQueuedBy(queuedBy) {
		return ErrEntryNotFound
	}
	list, ok := r.entries[sessionID]
	if !ok {
		return ErrEntryNotFound
	}
	for _, m := range list {
		if m.ID != entryID {
			continue
		}
		if m.QueuedBy != queuedBy || m.IsReservedInFlight() {
			return ErrEntryNotFound
		}
		m.Content = content
		m.Attachments = append([]MessageAttachment(nil), attachments...)
		m.Metadata = applyMetadataUpdates(m.Metadata, metadataUpdates)
		return nil
	}
	return ErrEntryNotFound
}

// MergeIntoAbove folds the source entry into the entry directly above it within
// the same session, mirroring the sqlite repository's semantics. The target is
// the entry with the greatest position strictly below the source's — the slice
// may not be position-sorted after ReplaceSession. See
// Repository.MergeIntoAbove for the merge rules and error mapping.
func (r *memoryRepository) MergeIntoAbove(_ context.Context, sessionID, sourceID, queuedBy string) (*QueuedMessage, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.mergeIntoAboveLocked(sessionID, sourceID, queuedBy)
}

func (r *memoryRepository) MergeIntoAboveForSession(_ context.Context, identity QueueSessionIdentity, sourceID, queuedBy string) (*QueuedMessage, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.bindIdentityLocked(identity); err != nil {
		return nil, err
	}
	return r.mergeIntoAboveLocked(identity.SessionID, sourceID, queuedBy)
}

func (r *memoryRepository) mergeIntoAboveLocked(sessionID, sourceID, queuedBy string) (*QueuedMessage, error) {
	list, ok := r.entries[sessionID]
	if !ok {
		return nil, ErrEntryNotFound
	}
	sourceIndex := -1
	for i, m := range list {
		if m.ID == sourceID {
			sourceIndex = i
			break
		}
	}
	if sourceIndex < 0 {
		return nil, ErrEntryNotFound
	}
	source := list[sourceIndex]

	var target *QueuedMessage
	for _, m := range list {
		if !queueOrderLess(m, source) {
			continue
		}
		if target == nil || queueOrderLess(target, m) {
			target = m
		}
	}
	if target == nil {
		return nil, ErrNoMergeTarget
	}
	if !mergeAllowed(source, target, queuedBy) {
		return nil, ErrNoMergeTarget
	}

	// Compute every merged value before mutating the target: mergeEntryMetadata
	// can reject an over-cap reference union, and the target must stay untouched
	// on that path so the failed merge is atomic (mirrors the sqlite
	// repository's build-then-apply ordering).
	content := joinMergeContent(target.Content, source.Content)
	attachments := append(append([]MessageAttachment{}, target.Attachments...), source.Attachments...)
	metadata, err := mergeEntryMetadata(target.Metadata, source.Metadata)
	if err != nil {
		return nil, err
	}
	target.Content = content
	target.Attachments = attachments
	target.Metadata = metadata
	target.QueuedAt = latestQueuedAt(target.QueuedAt, source.QueuedAt)
	r.entries[sessionID] = append(list[:sourceIndex], list[sourceIndex+1:]...)
	if len(r.entries[sessionID]) == 0 {
		delete(r.nextPosition, sessionID)
	}
	return cloneQueuedMessage(target), nil
}

// AutoMergeIntoAbove folds one exact source into its immediate compatible
// predecessor. Incompatibility and missing candidates are successful skips.
func (r *memoryRepository) AutoMergeIntoAbove(_ context.Context, sessionID, sourceID string) (*QueuedMessage, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.autoMergeIntoAboveLocked(sessionID, sourceID, nil)
}

func (r *memoryRepository) AutoMergeIntoAboveForSession(_ context.Context, identity QueueSessionIdentity, sourceID string) (*QueuedMessage, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.bindIdentityLocked(identity); err != nil {
		return nil, false, err
	}
	return r.autoMergeIntoAboveLocked(identity.SessionID, sourceID, nil)
}

func (r *memoryRepository) AutoMergeIntoAboveForSessionWithPolicy(
	_ context.Context,
	identity QueueSessionIdentity,
	sourceID string,
	policy AdmissionPolicy,
) (*QueuedMessage, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.bindIdentityLocked(identity); err != nil {
		return nil, false, err
	}
	if err := r.validateAutoMergePolicyLocked(identity, policy); err != nil {
		return nil, false, err
	}
	return r.autoMergeIntoAboveLocked(identity.SessionID, sourceID, &policy)
}

func (r *memoryRepository) autoMergeIntoAboveLocked(sessionID, sourceID string, policy *AdmissionPolicy) (*QueuedMessage, bool, error) {
	list := r.entries[sessionID]
	sourceIndex := -1
	for index, message := range list {
		if message.ID == sourceID {
			sourceIndex = index
			break
		}
	}
	if sourceIndex < 0 {
		return nil, false, nil
	}
	source := list[sourceIndex]
	target, values, err := autoFoldTarget(list[:sourceIndex], source, policy, nil)
	if err != nil {
		return nil, false, err
	}
	if values == nil {
		return cloneQueuedMessage(source), false, nil
	}
	target.Content = values.content
	target.Attachments = values.attachments
	target.Metadata = values.metadata
	target.QueuedAt = values.queuedAt
	r.entries[sessionID] = append(list[:sourceIndex], list[sourceIndex+1:]...)
	return cloneQueuedMessage(target), true, nil
}

// AutoMergeCandidateIntoAbove folds a not-yet-admitted candidate into the
// session's tail entry when compatible, without inserting it. Incompatibility
// and missing tails are successful skips.
func (r *memoryRepository) AutoMergeCandidateIntoAbove(_ context.Context, candidate *QueuedMessage) (*QueuedMessage, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.autoMergeCandidateIntoAboveLocked(candidate, nil)
}

func (r *memoryRepository) AutoMergeCandidateIntoAboveForSession(_ context.Context, identity QueueSessionIdentity, candidate *QueuedMessage) (*QueuedMessage, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if candidate == nil || candidate.SessionID != identity.SessionID || candidate.TaskID != identity.TaskID {
		return nil, false, ErrSessionIdentityMismatch
	}
	if err := r.bindIdentityLocked(identity); err != nil {
		return nil, false, err
	}
	return r.autoMergeCandidateIntoAboveLocked(candidate, nil)
}

func (r *memoryRepository) AutoMergeCandidateIntoAboveForSessionWithClaim(_ context.Context, identity QueueSessionIdentity, candidate *QueuedMessage, _ QueueAttachmentClaim) (*QueuedMessage, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if candidate == nil || candidate.SessionID != identity.SessionID || candidate.TaskID != identity.TaskID {
		return nil, false, ErrSessionIdentityMismatch
	}
	if err := r.bindIdentityLocked(identity); err != nil {
		return nil, false, err
	}
	return r.autoMergeCandidateIntoAboveLocked(candidate, nil)
}

func (r *memoryRepository) AutoMergeCandidateIntoAboveForSessionWithPolicy(
	_ context.Context,
	identity QueueSessionIdentity,
	candidate *QueuedMessage,
	_ *QueueAttachmentClaim,
	policy AdmissionPolicy,
) (*QueuedMessage, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if candidate == nil || candidate.SessionID != identity.SessionID || candidate.TaskID != identity.TaskID {
		return nil, false, ErrSessionIdentityMismatch
	}
	if err := r.bindIdentityLocked(identity); err != nil {
		return nil, false, err
	}
	if err := r.validateAutoMergePolicyLocked(identity, policy); err != nil {
		return nil, false, err
	}
	return r.autoMergeCandidateIntoAboveLocked(candidate, &policy)
}

func (r *memoryRepository) AutoMergeCandidateIntoAboveForSessionWithWorkflowEntry(
	context.Context,
	QueueSessionIdentity,
	WorkflowEntryIdentity,
	*QueuedMessage,
	*QueueAttachmentClaim,
	*AdmissionPolicy,
) (*QueuedMessage, bool, error) {
	// Candidate folding is an admission mutation too. It needs the same
	// shared task/queue transaction as insertion before it can honor an entry
	// fence.
	return nil, false, ErrQueueAdmissionUnavailable
}

func (r *memoryRepository) autoMergeCandidateIntoAboveLocked(candidate *QueuedMessage, policy *AdmissionPolicy) (*QueuedMessage, bool, error) {
	target, values, err := autoFoldTarget(r.entries[candidate.SessionID], candidate, policy, nil)
	if err != nil {
		return nil, false, err
	}
	if values == nil {
		return nil, false, nil
	}
	target.Content = values.content
	target.Attachments = values.attachments
	target.Metadata = values.metadata
	target.QueuedAt = values.queuedAt
	r.resumeAutoRunAfterStopLocked(nil, candidate.SessionID, candidate.ResumeStopID)
	return cloneQueuedMessage(target), true, nil
}

// ReorderEntries rewrites the session's visible pending order to match
// orderedIDs, mirroring the sqlite repository's semantics: reserved in-flight
// rows keep their place in the sequence, visible rows appear in the submitted
// order, and positions are compacted to 1..N. The stored slice is reassigned
// to the new sequence so TakeHead/ReserveHead (which consume list[0]) drain in
// the reordered order, not the pre-reorder slice order. Any drift returns
// ErrQueueChanged and leaves every entry untouched.
func (r *memoryRepository) ReorderEntries(_ context.Context, sessionID string, orderedIDs []string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.reorderEntriesLocked(sessionID, orderedIDs)
}

func (r *memoryRepository) ReorderEntriesForSession(_ context.Context, identity QueueSessionIdentity, orderedIDs []string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.bindIdentityLocked(identity); err != nil {
		return err
	}
	return r.reorderEntriesLocked(identity.SessionID, orderedIDs)
}

func (r *memoryRepository) reorderEntriesLocked(sessionID string, orderedIDs []string) error {
	stored := r.entries[sessionID]

	// The stored slice is not guaranteed position-sorted after ReplaceSession;
	// sort a copy so reserved rows interleave at their persisted places.
	sorted := make([]*QueuedMessage, len(stored))
	copy(sorted, stored)
	sort.SliceStable(sorted, func(i, j int) bool { return queueOrderLess(sorted[i], sorted[j]) })

	visible, _ := splitVisibleAndReserved(sorted)
	ordered, err := validateReorderSet(visible, orderedIDs)
	if err != nil {
		return err
	}

	sequence := make([]*QueuedMessage, 0, len(sorted))
	visibleCursor := 0
	for _, msg := range sorted {
		if msg.IsReservedInFlight() {
			sequence = append(sequence, msg)
		} else {
			sequence = append(sequence, ordered[visibleCursor])
			visibleCursor++
		}
	}
	for i, msg := range sequence {
		msg.Position = int64(i + 1)
	}
	if len(sequence) > 0 {
		// The entries slice is consumed by index (TakeHead/ReserveHead take
		// list[0]); it must be stored in the new position order or drains
		// would still return the pre-reorder head.
		r.entries[sessionID] = sequence
		if n := len(sequence); int64(n) > r.nextPosition[sessionID] {
			r.nextPosition[sessionID] = int64(n)
		}
	}
	return nil
}

// DeleteByID removes a single pending entry scoped to its session.
func (r *memoryRepository) DeleteByID(_ context.Context, sessionID, entryID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.deleteByIDLocked(sessionID, entryID)
}

func (r *memoryRepository) DeleteByIDForSession(_ context.Context, identity QueueSessionIdentity, entryID string) (*QueueRemovalResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.bindIdentityLocked(identity); err != nil {
		return nil, err
	}
	return r.deleteByIDForSessionLocked(identity.SessionID, entryID)
}

func (r *memoryRepository) deleteByIDForSessionLocked(sessionID, entryID string) (*QueueRemovalResult, error) {
	list, ok := r.entries[sessionID]
	if !ok {
		return nil, ErrEntryNotFound
	}
	for i, message := range list {
		if message.ID != entryID {
			continue
		}
		if message.IsReservedInFlight() {
			return nil, ErrEntryNotFound
		}
		removed := cloneQueuedMessage(message)
		r.entries[sessionID] = append(list[:i], list[i+1:]...)
		retained := cloneQueuedMessages(r.entries[sessionID])
		if len(r.entries[sessionID]) == 0 {
			delete(r.entries, sessionID)
			delete(r.nextPosition, sessionID)
		}
		return &QueueRemovalResult{
			Removed:  []QueuedMessage{*removed},
			Retained: retained,
		}, nil
	}
	return nil, ErrEntryNotFound
}

func (r *memoryRepository) deleteByIDLocked(sessionID, entryID string) error {
	list, ok := r.entries[sessionID]
	if !ok {
		return ErrEntryNotFound
	}
	for i, m := range list {
		if m.ID != entryID {
			continue
		}
		if m.IsReservedInFlight() {
			return ErrEntryNotFound
		}
		r.entries[sessionID] = append(list[:i], list[i+1:]...)
		if len(r.entries[sessionID]) == 0 {
			delete(r.entries, sessionID)
		}
		return nil
	}
	return ErrEntryNotFound
}

// DeleteAllBySession removes every pending entry for a session, keeping reserved in-flight rows.
func (r *memoryRepository) DeleteAllBySession(_ context.Context, sessionID string) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.deleteAllBySessionLocked(sessionID)
}

func (r *memoryRepository) DeleteAllBySessionForIdentity(_ context.Context, identity QueueSessionIdentity) (*QueueRemovalResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.bindIdentityLocked(identity); err != nil {
		return nil, err
	}
	return r.deleteAllBySessionForIdentityLocked(identity.SessionID), nil
}

func (r *memoryRepository) deleteAllBySessionForIdentityLocked(sessionID string) *QueueRemovalResult {
	list := r.entries[sessionID]
	kept := list[:0]
	result := &QueueRemovalResult{}
	for _, message := range list {
		cloned := cloneQueuedMessage(message)
		if message.IsReservedInFlight() {
			kept = append(kept, message)
			result.Retained = append(result.Retained, *cloned)
			continue
		}
		result.Removed = append(result.Removed, *cloned)
	}
	if len(kept) == 0 {
		delete(r.entries, sessionID)
		delete(r.nextPosition, sessionID)
	} else {
		r.entries[sessionID] = kept
	}
	return result
}

func (r *memoryRepository) deleteAllBySessionLocked(sessionID string) (int, error) {
	list := r.entries[sessionID]
	kept := list[:0]
	removed := 0
	for _, msg := range list {
		if msg.IsReservedInFlight() {
			kept = append(kept, msg)
			continue
		}
		removed++
	}
	if len(kept) == 0 {
		delete(r.entries, sessionID)
	} else {
		r.entries[sessionID] = kept
	}
	r.sessionGeneration[sessionID]++
	return removed, nil
}

// PurgeSession removes all queue rows for a deleted session, including
// reserved lifecycle deliveries, and clears its pending move and policy.
func (r *memoryRepository) PurgeSession(_ context.Context, sessionID string) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	removed := len(r.entries[sessionID])
	delete(r.entries, sessionID)
	for key := range r.admissionReceipts {
		if key.SessionID == sessionID {
			delete(r.admissionReceipts, key)
		}
	}
	delete(r.pendingMoves, sessionID)
	delete(r.autoRun, sessionID)
	delete(r.autoRunStopID, sessionID)
	delete(r.autoRunIncarnation, sessionID)
	r.sessionGeneration[sessionID]++
	return removed, nil
}

func (r *memoryRepository) PurgeDeletedSession(
	_ context.Context,
	identity QueueSessionIdentity,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if current, exists := r.identities[identity.SessionID]; exists && current != identity {
		return nil
	}
	r.clearSessionStateLocked(identity.SessionID)
	return nil
}

// TransferSession moves all entries (and any pending move) from one session to another.
func (r *memoryRepository) TransferSession(_ context.Context, oldSessionID, newSessionID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.transferSessionLocked(nil, nil, oldSessionID, newSessionID)
}

func (r *memoryRepository) TransferSessionIdentities(_ context.Context, source, destination QueueSessionIdentity) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if source.TaskID != destination.TaskID {
		return ErrSessionIdentityMismatch
	}
	if err := r.bindIdentityLocked(source); err != nil {
		return err
	}
	if err := r.bindIdentityLocked(destination); err != nil {
		return err
	}
	return r.transferSessionLocked(&source, &destination, source.SessionID, destination.SessionID)
}

func (r *memoryRepository) transferSessionLocked(
	source, destination *QueueSessionIdentity,
	oldSessionID, newSessionID string,
) error {
	if oldSessionID == newSessionID {
		return nil
	}
	r.sessionGeneration[oldSessionID]++
	r.sessionGeneration[newSessionID]++
	for _, entry := range r.entries[oldSessionID] {
		if entry.IsReservedInFlight() && !r.sendNowClaimContainsLocked(oldSessionID, entry.ID) {
			return ErrQueueChanged
		}
	}
	sourceAutoRun, sourceStopID := r.autoRunStateLocked(source, oldSessionID)
	destinationAutoRun, destStopID := r.autoRunStateLocked(destination, newSessionID)
	if list, ok := r.entries[oldSessionID]; ok {
		// Mirror the SQLite repo: shift transferred positions past the
		// destination's max so source entries always sort *after* anything
		// already queued there. Without this, a transfer into a non-empty
		// destination would mix orderings and break FIFO drain.
		var destMax int64
		for _, m := range r.entries[newSessionID] {
			if m.Position > destMax {
				destMax = m.Position
			}
		}
		for _, m := range list {
			m.SessionID = newSessionID
			m.Position += destMax
		}
		r.entries[newSessionID] = append(r.entries[newSessionID], list...)
		// Keep the destination high-water mark even when its physical queue
		// was drained before this transfer.
		for _, m := range r.entries[newSessionID] {
			if m.Position > r.nextPosition[newSessionID] {
				r.nextPosition[newSessionID] = m.Position
			}
		}
		delete(r.entries, oldSessionID)
	}
	if claimIDs := r.sendNowClaims[oldSessionID]; len(claimIDs) > 0 {
		r.sendNowClaims[newSessionID] = claimIDs
		delete(r.sendNowClaims, oldSessionID)
	}
	delete(r.nextPosition, oldSessionID)
	if move, ok := r.pendingMoves[oldSessionID]; ok {
		if destination, exists := r.identities[newSessionID]; exists {
			move.SessionIncarnationID = destination.SessionIncarnationID
			move.TaskID = destination.TaskID
		}
		r.pendingMoves[newSessionID] = move
		delete(r.pendingMoves, oldSessionID)
	}
	r.setAutoRunStateLocked(destination, newSessionID, sourceAutoRun && destinationAutoRun,
		transferredStopID(sourceAutoRun, sourceStopID, destinationAutoRun, destStopID))
	delete(r.autoRun, oldSessionID)
	delete(r.autoRunStopID, oldSessionID)
	delete(r.autoRunIncarnation, oldSessionID)
	delete(r.identities, oldSessionID)
	return nil
}

func (r *memoryRepository) sendNowClaimContainsLocked(sessionID, entryID string) bool {
	_, ok := r.sendNowClaims[sessionID][entryID]
	return ok
}

// ReplaceSession replaces a session's queue with the supplied snapshot.
func (r *memoryRepository) ReplaceSession(_ context.Context, sessionID string, entries []QueuedMessage, pendingMove *PendingMove) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sessionGeneration[sessionID]++
	return r.replaceSessionLocked(sessionID, entries, pendingMove)
}

func (r *memoryRepository) ReplaceSessionForIdentity(_ context.Context, identity QueueSessionIdentity, entries []QueuedMessage, pendingMove *PendingMove) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := validateReplacementSnapshot(&identity, entries, pendingMove); err != nil {
		return err
	}
	if err := r.bindIdentityLocked(identity); err != nil {
		return err
	}
	return r.replaceSessionLocked(identity.SessionID, entries, pendingMove)
}

func (r *memoryRepository) replaceSessionLocked(sessionID string, entries []QueuedMessage, pendingMove *PendingMove) error {
	if len(entries) == 0 {
		delete(r.entries, sessionID)
	} else {
		replaced := make([]*QueuedMessage, 0, len(entries))
		var maxPos int64
		for _, entry := range entries {
			clone := cloneQueuedMessage(&entry)
			clone.SessionID = sessionID
			if clone.Position > maxPos {
				maxPos = clone.Position
			}
			replaced = append(replaced, clone)
		}
		sort.Slice(replaced, func(i, j int) bool {
			return queueOrderLess(replaced[i], replaced[j])
		})
		r.entries[sessionID] = replaced
		if maxPos > r.nextPosition[sessionID] {
			r.nextPosition[sessionID] = maxPos
		}
	}
	if pendingMove == nil {
		delete(r.pendingMoves, sessionID)
		return nil
	}
	clone := *pendingMove
	r.pendingMoves[sessionID] = &clone
	return nil
}

// SetPendingMove upserts the deferred workflow move for a session.
func (r *memoryRepository) SetPendingMove(_ context.Context, sessionID string, move *PendingMove) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if move == nil || move.TaskID == "" || sessionID == "" {
		return ErrSessionIdentityMismatch
	}
	if move.SessionIncarnationID == "" {
		if identity, ok := r.identities[sessionID]; ok {
			if identity.TaskID != move.TaskID {
				return ErrSessionIdentityMismatch
			}
			move.SessionIncarnationID = identity.SessionIncarnationID
		} else {
			move.SessionIncarnationID = "memory:" + sessionID
			r.identities[sessionID] = QueueSessionIdentity{
				TaskID: move.TaskID, SessionID: sessionID, SessionIncarnationID: move.SessionIncarnationID,
			}
		}
	}
	if _, ok := r.identities[sessionID]; !ok {
		r.identities[sessionID] = QueueSessionIdentity{
			TaskID: move.TaskID, SessionID: sessionID, SessionIncarnationID: move.SessionIncarnationID,
		}
	}
	if err := r.bindIdentityLocked(QueueSessionIdentity{
		TaskID: move.TaskID, SessionID: sessionID, SessionIncarnationID: move.SessionIncarnationID,
	}); err != nil {
		return err
	}
	if move.QueuedAt.IsZero() {
		move.QueuedAt = time.Now().UTC()
	}
	clone := *move
	r.pendingMoves[sessionID] = &clone
	return nil
}

// GetPendingMove returns the deferred workflow move for a session, or nil when absent.
func (r *memoryRepository) GetPendingMove(_ context.Context, sessionID string) (*PendingMove, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	move, ok := r.pendingMoves[sessionID]
	if !ok {
		return nil, nil
	}
	clone := *move
	return &clone, nil
}

// TakePendingMove returns and removes the deferred workflow move for a session.
func (r *memoryRepository) TakePendingMove(_ context.Context, sessionID string) (*PendingMove, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	move, ok := r.pendingMoves[sessionID]
	if !ok {
		return nil, nil
	}
	delete(r.pendingMoves, sessionID)
	return move, nil
}
