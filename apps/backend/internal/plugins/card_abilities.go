package plugins

import "strings"

const (
	cardDataTasks      = "tasks"
	cardDataTasksWrite = "tasks.write"
	cardDataChatSend   = "chat.send"
)

func cardAbilitiesFromJS(source []byte) string {
	tokens, err := tokenizeJS(string(source))
	if err != nil {
		return ""
	}
	usesTasks, writesTasks, sendsChat := false, false, false
	for _, token := range tokens {
		if token.kind != jsIdentifier {
			continue
		}
		switch token.text {
		case "TasksFrame", "useWorkflows":
			usesTasks = true
		case "useCreateTask", "useMoveTask":
			usesTasks, writesTasks = true, true
		case "useSendToChat":
			sendsChat = true
		}
	}
	var out []string
	if usesTasks {
		out = append(out, cardDataTasks)
	}
	if writesTasks {
		out = append(out, cardDataTasksWrite)
	}
	if sendsChat {
		out = append(out, cardDataChatSend)
	}
	return strings.Join(out, " ")
}

func cardAbilitiesContain(abilities, ability string) bool {
	for _, candidate := range strings.Fields(abilities) {
		if candidate == ability {
			return true
		}
	}
	return false
}
