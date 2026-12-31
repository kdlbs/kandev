export default function MyTasks({ openChat }: ViewProps) {
  return (
    <TasksFrame>
      {({ tasks, openTask }) => (
        <TaskList>
          {tasks.map((task) => (
            <TaskRow key={task.id} task={task} onOpen={openTask} />
          ))}
        </TaskList>
      )}
    </TasksFrame>
  );
}
