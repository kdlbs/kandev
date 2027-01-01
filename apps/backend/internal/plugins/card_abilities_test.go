package plugins

import "testing"

func TestCardAbilities(t *testing.T) {
	cases := []struct {
		name string
		view string
		want string
	}{
		{name: "status", view: `export default function View() { return <StatusFrame />; }`},
		{name: "task frame", view: `function View() { return React.createElement(TasksFrame); }`, want: "tasks"},
		{name: "workflows", view: `function View() { const state = useWorkflows(); return state.error; }`, want: "tasks"},
		{name: "create", view: `function View() { const action = useCreateTask(); return action.run({ title: "One" }); }`, want: "tasks tasks.write"},
		{name: "move", view: `function View() { const action = useMoveTask(); return action.run({ taskId: "one", step: "Done" }); }`, want: "tasks tasks.write"},
		{name: "write implies read", view: `function View() { const create = useCreateTask(); const workflows = useWorkflows(); return create.run({ title: workflows.workflows[0].name }); }`, want: "tasks tasks.write"},
		{name: "send to chat", view: `function View() { const send = useSendToChat(); return send.run({ text: "Plan my day" }); }`, want: "chat.send"},
		{name: "tasks and send to chat", view: `function View() { const send = useSendToChat(); const w = useWorkflows(); return send.run({ text: w.workflows[0].name }); }`, want: "tasks chat.send"},
		{name: "tasks write and send to chat", view: `function View() { const create = useCreateTask(); const send = useSendToChat(); return create && send; }`, want: "tasks tasks.write chat.send"},
		{name: "string does not grant ability", view: `function View() { return React.createElement("p", null, "useCreateTask"); }`},
		{name: "string does not grant send ability", view: `function View() { return React.createElement("p", null, "useSendToChat"); }`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := cardAbilitiesFromJS([]byte(tc.view)); got != tc.want {
				t.Fatalf("cardAbilitiesFromJS() = %q, want %q", got, tc.want)
			}
		})
	}

	if !cardAbilitiesContain("tasks tasks.write", "tasks") {
		t.Fatal("write version must contain the tasks ability")
	}
	if cardAbilitiesContain("tasks", "tasks.write") {
		t.Fatal("read version must not contain the write ability")
	}
}
