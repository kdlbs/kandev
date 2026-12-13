package lifecycle

import "context"

// TurnChangeSummaryPublisher publishes the stored summary after durable
// settlement without coupling delivery failure to the capture fence.
type TurnChangeSummaryPublisher interface {
	PublishTurnChangeSummary(context.Context, TurnChangeTerminal) error
}
