export default function MySummary() {
  return React.createElement(TasksFrame, null, ({ tasks, steps }) =>
    React.createElement(
      Stack,
      null,
      React.createElement(
        Row,
        null,
        React.createElement("span", null, "Total tasks"),
        React.createElement(Badge, { variant: "secondary" }, tasks.length),
      ),
      steps.map((step, index) =>
        React.createElement(
          ListItem,
          { key: index },
          React.createElement(
            Row,
            null,
            React.createElement("span", null, step.name),
            React.createElement(Badge, null, step.tasks.length),
          ),
        ),
      ),
    ),
  );
}
