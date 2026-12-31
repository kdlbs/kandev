export default function MyTasks({ openChat }: ViewProps) {
  return (
    <TasksFrame>
      {({ tasks, openTask }) => (
        <Card>
          <CardHeader>
            <CardTitle>Open tasks</CardTitle>
          </CardHeader>
          <CardContent>
            <TaskList>
              {tasks.map((task) => (
                <TaskRow key={task.id} task={task} onOpen={openTask} />
              ))}
            </TaskList>
          </CardContent>
        </Card>
      )}
    </TasksFrame>
  );
}
