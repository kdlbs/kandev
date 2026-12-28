package repoerrors

import (
	"context"
	"errors"
)

// ReservationUnavailable reports that a task could not be reserved because the
// store failed, not because the task has moved or the caller has given up.
// Creating or launching a task then continues: the reservation only makes a
// move wait, and the registration of an execution checks placement again.
func ReservationUnavailable(ctx context.Context, err error) bool {
	return err != nil && ctx.Err() == nil && !errors.Is(err, ErrTaskRepositoryPlacementChanged)
}
