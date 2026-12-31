export default function Board() {
    return (React.createElement(TasksFrame, null, ({ steps, openTask }) => (React.createElement(Columns, null, steps.map((step) => (React.createElement(Column, { key: step.name, title: step.name, count: step.tasks.length }, step.tasks.map((task) => React.createElement(TaskRow, { key: task.id, task: task, onOpen: openTask })))))))));
}
