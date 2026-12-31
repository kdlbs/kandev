export default function MyAgent({ openChat }) {
  return React.createElement(StatusFrame, null, (status) =>
    React.createElement(
      React.Fragment,
      null,
      React.createElement(
        Row,
        null,
        React.createElement("span", null, status.agentLabel),
        React.createElement(Badge, { variant: "secondary" }, status.stateLabel),
      ),
      React.createElement(
        Row,
        null,
        React.createElement(Button, { variant: "outline", onClick: openChat }, "Open chat"),
      ),
    ),
  );
}
