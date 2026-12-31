window.registerKandevPlugin("kandev-plugin-demo", {
  initialize(registry, host) {
    const React = host.React;
    const { Card, CardHeader, CardTitle, CardContent, Badge, Action } = host.ui;
    const openChat = () => host.dataV1.openChat();
    const statusResource = host.dataV1.selectedAgent();
    const StatusFrame = (props) => React.createElement(host.ui.StatusFrame, { ...props, resource: statusResource, onStart: openChat });
    function MyAgent({ openChat }) {
        return (React.createElement(StatusFrame, null, (status) => (React.createElement(Card, null,
            React.createElement(CardHeader, null,
                React.createElement(CardTitle, null, status.agentLabel)),
            React.createElement(CardContent, null,
                React.createElement(Badge, { variant: "secondary" }, status.stateLabel),
                React.createElement(Action, { label: "Open chat", onClick: openChat }))))));
    }
    registry.registerRoute("/plugins/kandev-plugin-demo", function PluginView() {
      return React.createElement(MyAgent, { openChat });
    });
  },
});
