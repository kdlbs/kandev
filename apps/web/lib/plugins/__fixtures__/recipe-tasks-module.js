/* eslint-disable no-unused-vars */
window.registerKandevPlugin("kandev-plugin-demo", {
  initialize(registry, host) {
    const React = host.React;
    const { Card, CardHeader, CardTitle, CardContent, Badge, Action, TaskList, TaskRow, Columns, Column } = host.ui;
    const tasksResource = host.dataV1.openTasks();
    const openTask = (id) => host.dataV1.openTask(id);
    const openChat = () => host.dataV1.openChat();
    const TasksFrame = (props) => React.createElement(host.ui.TasksFrame, { ...props, resource: tasksResource, onOpenTask: openTask, onStart: openChat });
    function Board() {
        return (React.createElement(TasksFrame, null, ({ steps, openTask }) => (React.createElement(Columns, null, steps.map((step) => (React.createElement(Column, { key: step.name, title: step.name, count: step.tasks.length }, step.tasks.map((task) => React.createElement(TaskRow, { key: task.id, task: task, onOpen: openTask })))))))));
    }
    registry.registerRoute("/plugins/kandev-plugin-demo", function PluginView() {
      return React.createElement(Board, { openChat });
    });
  },
}, import.meta.url);
