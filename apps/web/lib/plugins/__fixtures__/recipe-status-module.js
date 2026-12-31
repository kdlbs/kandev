/* eslint-disable no-unused-vars */
window.registerKandevPlugin("kandev-plugin-demo", {
  initialize(registry, host) {
    const React = host.React;
    const { Card, CardHeader, CardTitle, CardContent, Badge, Action, Button } = host.ui;
    const Row = (props) => React.createElement("div", { className: "flex min-w-0 items-center justify-between gap-3" }, props.children);
    const openChat = () => host.dataV1.openChat();
    const statusResource = host.dataV1.selectedAgent();
    const StatusFrame = (props) => React.createElement(host.ui.StatusFrame, { ...props, resource: statusResource, onStart: openChat });
    function MyAgent({ openChat }) {
        return (React.createElement(StatusFrame, null, (status) => (React.createElement(React.Fragment, null,
            React.createElement(Row, null,
                React.createElement("span", null, status.agentLabel),
                React.createElement(Badge, { variant: "secondary" }, status.stateLabel)),
            React.createElement(Row, null,
                React.createElement(Button, { variant: "outline", onClick: openChat }, "Open chat"))))));
    }
    registry.registerRoute("/plugins/kandev-plugin-demo", function PluginView() {
      return React.createElement(MyAgent, { openChat });
    });
  },
}, import.meta.url);
