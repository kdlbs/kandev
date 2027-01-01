package orchestrator

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/github"
	"github.com/kandev/kandev/internal/task/models"
)

const (
	agentSubscriptionCheckFinishedDelay = github.CheckSettlementConfirmationWindow
	agentSubscriptionCheckStalledDelay  = github.CheckSettlementStallWindow
)

type agentSubscriptionCheckSnapshot struct {
	HeadSHA        string
	SetDigest      string
	Running        int
	Unfinished     int
	Finished       int
	Passed         int
	Failed         int
	Skipped        int
	UnchangedSince time.Time
	ObservedAt     time.Time
	FailedNames    []string
	UnfinishedRuns []agentSubscriptionUnfinishedCheck
}

type agentSubscriptionUnfinishedCheck struct {
	Name        string
	Description string
}

type agentSubscriptionFeedbackSnapshot struct {
	HeadSHA                 string
	ReviewHistoryPopulated  bool
	ReviewCount             int
	CommentCount            int
	UnresolvedReviewThreads int
	ReviewState             string
}

func agentSubscriptionCheckEvent(snapshot *agentSubscriptionCheckSnapshot) string {
	if snapshot == nil || snapshot.SetDigest == "" || snapshot.ObservedAt.IsZero() ||
		snapshot.UnchangedSince.IsZero() {
		return ""
	}
	quiet := snapshot.ObservedAt.Sub(snapshot.UnchangedSince)
	if quiet < 0 {
		return ""
	}
	if snapshot.Running == 0 && snapshot.Unfinished == 0 && snapshot.Finished > 0 &&
		quiet >= agentSubscriptionCheckFinishedDelay {
		return agentSubscriptionEventChecksFinished
	}
	if snapshot.Running == 0 && quiet >= agentSubscriptionCheckStalledDelay {
		return agentSubscriptionEventChecksStalled
	}
	return ""
}

func shortAgentSubscriptionHead(headSHA string) string {
	headSHA = strings.TrimSpace(headSHA)
	runes := []rune(headSHA)
	if len(runes) > 12 {
		return string(runes[:12])
	}
	return headSHA
}

type agentSubscriptionFeedbackFingerprint struct {
	HeadSHA                 string `json:"head_sha,omitempty"`
	ReviewCount             int    `json:"review_count"`
	CommentCount            int    `json:"comment_count"`
	UnresolvedReviewThreads int    `json:"unresolved_review_threads"`
	ReviewState             string `json:"review_state"`
}

func agentSubscriptionFeedbackKey(snapshot agentSubscriptionFeedbackSnapshot) string {
	encoded, _ := json.Marshal(agentSubscriptionFeedbackFingerprint{
		HeadSHA: snapshot.HeadSHA, ReviewCount: snapshot.ReviewCount, CommentCount: snapshot.CommentCount,
		UnresolvedReviewThreads: snapshot.UnresolvedReviewThreads, ReviewState: snapshot.ReviewState,
	})
	return base64.RawURLEncoding.EncodeToString(encoded)
}

func parseAgentSubscriptionFeedbackKey(key string) (agentSubscriptionFeedbackFingerprint, bool) {
	var fingerprint agentSubscriptionFeedbackFingerprint
	data, err := base64.RawURLEncoding.DecodeString(key)
	if err != nil {
		return fingerprint, false
	}
	if err := json.Unmarshal(data, &fingerprint); err != nil ||
		fingerprint.ReviewCount < 0 || fingerprint.CommentCount < 0 || fingerprint.UnresolvedReviewThreads < 0 {
		return agentSubscriptionFeedbackFingerprint{}, false
	}
	return fingerprint, true
}

func agentSubscriptionFeedbackWakeSummary(
	previous agentSubscriptionFeedbackFingerprint,
	current agentSubscriptionFeedbackSnapshot,
) (*models.AgentSubscriptionFeedbackWake, bool) {
	addedReviews := max(0, current.ReviewCount-previous.ReviewCount)
	addedComments := max(0, current.CommentCount-previous.CommentCount)
	addedThreads := max(0, current.UnresolvedReviewThreads-previous.UnresolvedReviewThreads)
	stateChanged := previous.ReviewState != current.ReviewState
	if addedReviews == 0 && addedComments == 0 && addedThreads == 0 && !stateChanged {
		return nil, false
	}
	summary := &models.AgentSubscriptionFeedbackWake{
		NewApprovals: addedReviews, NewComments: addedComments,
		ReviewState: current.ReviewState, ReviewStateChanged: stateChanged,
	}
	if addedThreads > 0 {
		summary.UnresolvedThreads = current.UnresolvedReviewThreads
	}
	return summary, true
}

func (s *Service) evaluateAgentSubscriptionChangeRequest(
	ctx context.Context,
	subscriptionID string,
	checks *agentSubscriptionCheckSnapshot,
	feedback agentSubscriptionFeedbackSnapshot,
	sourceUpdatedAt time.Time,
	observedAt time.Time,
) error {
	store, err := s.agentSubscriptionRepository()
	if err != nil {
		return err
	}
	subscription, err := store.GetAgentSubscription(ctx, subscriptionID)
	if err != nil || subscription == nil || subscription.Status != models.AgentSubscriptionStatusActive {
		return err
	}
	var observations []models.AgentSubscriptionEvaluationEvent
	if containsAgentSubscriptionEvent(subscription.Events, agentSubscriptionEventChecksFinished) {
		checkEvent := models.AgentSubscriptionEvaluationEvent{
			Event: agentSubscriptionEventChecksFinished, SourceUpdatedAt: sourceUpdatedAt,
		}
		if checks != nil {
			checkEvent.Key = checks.SetDigest
		}
		if event := agentSubscriptionCheckEvent(checks); event == agentSubscriptionEventChecksFinished {
			quiet := checks.ObservedAt.Sub(checks.UnchangedSince)
			checkEvent.HeadSHA = shortAgentSubscriptionHead(checks.HeadSHA)
			checkEvent.CheckWake = agentSubscriptionCheckWakeSummary(checks, event, quiet)
			checkEvent.Fire = true
		}
		observations = append(observations, checkEvent)
		if event := agentSubscriptionCheckEvent(checks); event == agentSubscriptionEventChecksStalled {
			quiet := checks.ObservedAt.Sub(checks.UnchangedSince)
			observations = append(observations, models.AgentSubscriptionEvaluationEvent{
				Event: agentSubscriptionEventChecksStalled, Key: checks.SetDigest,
				HeadSHA:   shortAgentSubscriptionHead(checks.HeadSHA),
				CheckWake: agentSubscriptionCheckWakeSummary(checks, event, quiet), Fire: true,
				SourceUpdatedAt: sourceUpdatedAt,
			})
		}
	}
	if !containsAgentSubscriptionEvent(subscription.Events, agentSubscriptionEventNewFeedback) {
		return s.applyAgentSubscriptionEvaluation(ctx, store, subscription, observedAt, observations)
	}
	key := agentSubscriptionFeedbackKey(feedback)
	occurrence := subscription.Occurrences[agentSubscriptionEventNewFeedback]
	previous, valid := parseAgentSubscriptionFeedbackKey(occurrence.LastKey)
	fire, updateBaseline := false, true
	var feedbackWake *models.AgentSubscriptionFeedbackWake
	if valid {
		headChanged := previous.HeadSHA != "" && feedback.HeadSHA != "" && previous.HeadSHA != feedback.HeadSHA
		if headChanged && !feedback.ReviewHistoryPopulated {
			updateBaseline = false
		} else {
			feedbackWake, fire = agentSubscriptionFeedbackWakeSummary(previous, feedback)
		}
	}
	observations = append(observations, models.AgentSubscriptionEvaluationEvent{
		Event: agentSubscriptionEventNewFeedback, Key: key, FeedbackWake: feedbackWake, Fire: fire,
		HeadSHA:        shortAgentSubscriptionHead(feedback.HeadSHA),
		UpdateBaseline: updateBaseline, CompareLastKey: true, ExpectedLastKey: occurrence.LastKey,
		SourceUpdatedAt: sourceUpdatedAt,
	})
	return s.applyAgentSubscriptionEvaluation(ctx, store, subscription, observedAt, observations)
}

func (s *Service) applyAgentSubscriptionEvaluation(
	ctx context.Context,
	store agentSubscriptionStore,
	subscription *models.AgentSubscription,
	observedAt time.Time,
	events []models.AgentSubscriptionEvaluationEvent,
) error {
	updated, created, changed, err := store.ApplyAgentSubscriptionEvaluation(ctx, subscription.ID, observedAt, events)
	if err != nil {
		return err
	}
	if changed {
		s.publishAgentSubscriptionChanged(ctx, updated)
	}
	for _, event := range created {
		if err := s.deliverAgentSubscriptionOccurrence(ctx, updated, event); err != nil {
			return err
		}
	}
	return nil
}
