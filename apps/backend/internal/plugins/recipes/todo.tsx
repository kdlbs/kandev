export default function MyTodo() {
  type TodoItem = { id: string; text: string; done: boolean };
  type TodoState = { items: TodoItem[]; nextId: number };
  const [todo, setTodo, saved] = useSaved<TodoState>("todo.items", { items: [], nextId: 1 });
  const [text, setText] = useState("");
  const done = todo.items.filter((item) => item.done).length;

  const add = () => {
    if (saved.loading) return;
    const value = text.trim();
    if (value === "") return;
    setTodo({
      items: [...todo.items, { id: String(todo.nextId), text: value, done: false }],
      nextId: todo.nextId + 1,
    });
    setText("");
  };
  const toggle = (id: string, checked: boolean) => {
    if (saved.loading) return;
    setTodo({
      ...todo,
      items: todo.items.map((item) => (item.id === id ? { ...item, done: checked } : item)),
    });
  };
  const remove = (id: string) => {
    if (saved.loading) return;
    // Keep the sequence so a removed item's id is not reused.
    setTodo({ ...todo, items: todo.items.filter((item) => item.id !== id) });
  };

  return (
    <Stack>
      <Form onSubmit={add}>
        <Input label="To-do" value={text} onValueChange={setText} placeholder="What needs doing?" />
        <Button type="submit" disabled={saved.loading || text.trim() === ""}>
          Add
        </Button>
      </Form>
      {saved.loading ? (
        <EmptyState title="Loading saved to-dos…" description="Your saved list is loading." />
      ) : todo.items.length === 0 ? (
        <EmptyState title="No to-dos yet" description="Add one above." />
      ) : (
        <>
          <Progress
            label={`${done} of ${todo.items.length} done`}
            value={done}
            max={todo.items.length}
          />
          {todo.items.map((item) => (
            <Row key={item.id}>
              <Checkbox
                label={item.text}
                disabled={saved.loading}
                checked={item.done}
                onCheckedChange={(checked) => toggle(item.id, checked)}
              />
              <Button
                type="button"
                size="xs"
                variant="ghost"
                disabled={saved.loading}
                onClick={() => remove(item.id)}
              >
                Remove
              </Button>
            </Row>
          ))}
        </>
      )}
      {saved.error && (
        <p role="alert" className="text-xs text-destructive">
          {saved.error}
        </p>
      )}
    </Stack>
  );
}
