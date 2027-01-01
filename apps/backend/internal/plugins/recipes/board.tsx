export default function MyBoard() {
  const [title, setTitle] = useState("");
  const [movingId, setMovingId] = useState("");
  const [failedMoveId, setFailedMoveId] = useState("");
  const workflows = useWorkflows();
  const add = useCreateTask();
  const move = useMoveTask();

  const addTask = () => {
    const value = title.trim();
    if (value === "") return;
    void add.run({ title: value }).then((ok) => {
      if (ok) setTitle("");
    });
  };
  const moveTask = (id: string, step: string) => {
    setFailedMoveId("");
    setMovingId(id);
    void move.run({ taskId: id, step }).then((ok) => {
      setMovingId("");
      if (!ok) setFailedMoveId(id);
    });
  };

  return (
    <Stack>
      <Form onSubmit={addTask}>
        <Input
          label="New task"
          value={title}
          onValueChange={setTitle}
          placeholder="What needs doing?"
        />
        <Button type="submit" disabled={add.pending || title.trim() === ""}>
          {add.pending ? "Adding…" : "Add task"}
        </Button>
      </Form>
      {add.error && (
        <p role="alert" className="text-xs text-destructive">
          {add.error}
        </p>
      )}
      {workflows.error && (
        <p role="alert" className="text-xs text-destructive">
          {workflows.error}
        </p>
      )}
      <TasksFrame hasAddForm>
        {({ steps }) => (
          <Columns>
            {steps.map((step) => (
              <Column key={step.name} title={step.name} count={step.tasks.length}>
                {step.tasks.map((task) => {
                  const workflow = workflows.workflows.find(
                    (item) => item.name === task.workflowName,
                  );
                  const current = workflow?.steps.indexOf(task.stepName) ?? -1;
                  const nextStep = current >= 0 ? workflow?.steps[current + 1] : undefined;
                  return (
                    <TaskRow
                      key={task.id}
                      task={task}
                      error={failedMoveId === task.id ? move.error : undefined}
                    >
                      {nextStep !== undefined && (
                        <Button
                          type="button"
                          disabled={movingId === task.id}
                          onClick={() => moveTask(task.id, nextStep)}
                        >
                          {movingId === task.id ? "Moving…" : "Next step"}
                        </Button>
                      )}
                    </TaskRow>
                  );
                })}
              </Column>
            ))}
          </Columns>
        )}
      </TasksFrame>
    </Stack>
  );
}
