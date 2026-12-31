export default function MyTasks({ openChat }) {
    return (React.createElement(TasksFrame, null, ({ tasks, openTask }) => (React.createElement(TaskList, null, tasks.map((task) => (React.createElement(TaskRow, { key: task.id, task: task, onOpen: openTask })))))));
}
