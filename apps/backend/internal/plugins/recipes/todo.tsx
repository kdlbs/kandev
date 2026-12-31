export default function MyTodo() {
  const [title, setTitle] = useSaved("todo.title", "");
  const [includePrompt, setIncludePrompt] = useState(false);
  const create = useCreateTask();
  return (
    <Stack>
      <Form onSubmit={() => { void create.run({ title, prompt: includePrompt ? "Start with a short plan." : undefined }); }}>
        <Input label="To-do" value={title} onValueChange={setTitle} placeholder="What needs doing?" />
        <Checkbox label="Add a starter prompt" checked={includePrompt} onCheckedChange={setIncludePrompt} />
        <Button type="submit" disabled={create.pending || title.trim() === ""}>
          {create.pending ? "Adding…" : "Add task"}
        </Button>
      </Form>
      {create.error && <p>{create.error}</p>}
      {create.done && <p>Task added.</p>}
      <TasksFrame>
        {({ tasks, openTask }) => (
          tasks.length === 0 ? (
            <EmptyState title="No tasks yet" description="Add a task above." />
          ) : (
            <TaskList>
              {tasks.map((task) => (
                <TaskRow key={task.id} task={task} onOpen={openTask} />
              ))}
            </TaskList>
          )
        )}
      </TasksFrame>
    </Stack>
  );
}
