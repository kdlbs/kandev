export default function MyStandup() {
  const [whatDid, setWhatDid, didState] = useSaved("standup.whatDid", "");
  const [whatIsNext, setWhatIsNext, nextState] = useSaved("standup.whatIsNext", "");

  return React.createElement(
    Stack,
    null,
    React.createElement(Textarea, {
      label: "What I did",
      value: whatDid,
      onValueChange: setWhatDid,
      disabled: didState.loading,
      placeholder: "Summarize your progress",
    }),
    React.createElement(Textarea, {
      label: "What is next",
      value: whatIsNext,
      onValueChange: setWhatIsNext,
      disabled: nextState.loading,
      placeholder: "Describe your next step",
    }),
    didState.error || nextState.error
      ? React.createElement(
          "p",
          { role: "alert", className: "text-xs text-destructive" },
          didState.error || nextState.error,
        )
      : null,
    React.createElement(TasksFrame, { renderWhenEmpty: true }, ({ steps, openTask }) => {
      const reviewTasks = steps
        .filter((step) => step.name.toLowerCase().includes("review"))
        .flatMap((step) => step.tasks);
      return React.createElement(
        Stack,
        null,
        React.createElement(
          Row,
          null,
          React.createElement("span", null, "In review"),
          React.createElement(Badge, { variant: "secondary" }, reviewTasks.length),
        ),
        reviewTasks.length === 0
          ? React.createElement(EmptyState, {
              title: "No tasks in review",
              description: "Tasks in review steps appear here.",
            })
          : React.createElement(
              TaskList,
              null,
              reviewTasks.map((task) =>
                React.createElement(TaskRow, { key: task.id, task, onOpen: openTask }),
              ),
            ),
      );
    }),
  );
}
