export default function MyStandup() {
  const [whatDid, setWhatDid, didState] = useSaved("standup.whatDid", "");
  const [whatIsNext, setWhatIsNext, nextState] = useSaved("standup.whatIsNext", "");

  return (
    <Stack>
      <Textarea
        label="What I did"
        value={whatDid}
        onValueChange={setWhatDid}
        disabled={didState.loading}
        placeholder="Summarize your progress"
      />
      <Textarea
        label="What is next"
        value={whatIsNext}
        onValueChange={setWhatIsNext}
        disabled={nextState.loading}
        placeholder="Describe your next step"
      />
      {(didState.error || nextState.error) && (
        <p role="alert" className="text-xs text-destructive">
          {didState.error || nextState.error}
        </p>
      )}
      <TasksFrame renderWhenEmpty>
        {({ steps, openTask }) => {
          const reviewTasks = steps
            .filter((step) => step.name.toLowerCase().includes("review"))
            .flatMap((step) => step.tasks);
          return (
            <Stack>
              <Row>
                <span>In review</span>
                <Badge variant="secondary">{reviewTasks.length}</Badge>
              </Row>
              {reviewTasks.length === 0 ? (
                <EmptyState
                  title="No tasks in review"
                  description="Tasks in review steps appear here."
                />
              ) : (
                <TaskList>
                  {reviewTasks.map((task) => (
                    <TaskRow key={task.id} task={task} onOpen={openTask} />
                  ))}
                </TaskList>
              )}
            </Stack>
          );
        }}
      </TasksFrame>
    </Stack>
  );
}
