package sessionstate

import "github.com/kdlbs/kandev/apps/backend/internal/task/models"

func IsWorking(state models.TaskSessionState) bool {
	return state == models.TaskSessionStateRunning || state == models.TaskSessionStateStarting
}
