package plugins

import "strings"

const (
	cardDataTasks      = "tasks"
	cardDataTasksWrite = "tasks.write"
)

func cardAbilitiesFromJS(source []byte) string {
	tokens, err := tokenizeJS(string(source))
	if err != nil {
		return ""
	}
	usesTasks, writesTasks := false, false
	for _, token := range tokens {
		if token.kind != jsIdentifier {
			continue
		}
		switch token.text {
		case "TasksFrame", "useWorkflows":
			usesTasks = true
		case "useCreateTask", "useMoveTask":
			usesTasks, writesTasks = true, true
		}
	}
	if writesTasks {
		return cardDataTasks + " " + cardDataTasksWrite
	}
	if usesTasks {
		return cardDataTasks
	}
	return ""
}

func cardAbilitiesContain(abilities, ability string) bool {
	for _, candidate := range strings.Fields(abilities) {
		if candidate == ability {
			return true
		}
	}
	return false
}
