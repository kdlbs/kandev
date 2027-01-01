export default function MyTodo() {
  const [todo, setTodo, saved] = useSaved("todo.items", { items: [], nextId: 1 });
  const [text, setText] = React.useState("");
  const [addingTexts, setAddingTexts] = React.useState([]);
  if (!saved.saving && !saved.error && addingTexts.length > 0) setAddingTexts([]);
  const pendingAddTexts = saved.saving ? addingTexts : [];
  const done = todo.items.filter((item) => item.done).length;
  const renderTodoItem = (item, isPending, toggle, remove) =>
    React.createElement(
      Row,
      { key: item.id },
      React.createElement(Checkbox, {
        label: item.text,
        disabled: isPending,
        checked: item.done,
        onCheckedChange: (checked) => toggle(item.id, checked),
      }),
      React.createElement(
        Button,
        {
          type: "button",
          size: "xs",
          variant: "ghost",
          disabled: isPending,
          onClick: () => remove(item.id),
        },
        "Remove",
      ),
    );

  const add = () => {
    const value = text.trim();
    if (saved.loading || value === "") return;
    setAddingTexts((previous) => [...previous, value]);
    setTodo((previous) => ({
      ...previous,
      items: [...previous.items, { id: String(previous.nextId), text: value, done: false }],
      nextId: previous.nextId + 1,
    }));
    setText("");
  };
  const toggle = (id, checked) => {
    if (saved.loading) return;
    setTodo((previous) => ({
      ...previous,
      items: previous.items.map((item) => (item.id === id ? { ...item, done: checked } : item)),
    }));
  };
  const remove = (id) => {
    if (saved.loading) return;
    setTodo((previous) => ({
      ...previous,
      items: previous.items.filter((item) => item.id !== id),
    }));
  };

  let content;
  if (saved.loading) {
    content = React.createElement(EmptyState, {
      title: "Loading saved to-dos…",
      description: "Your saved list is loading.",
    });
  } else if (todo.items.length === 0) {
    content = React.createElement(EmptyState, {
      title: "No to-dos yet",
      description: "Add one above.",
    });
  } else {
    content = React.createElement(
      React.Fragment,
      null,
      React.createElement(Progress, {
        label: `${done} of ${todo.items.length} done`,
        value: done,
        max: todo.items.length,
      }),
      todo.items.map((item) =>
        renderTodoItem(item, saved.loading || pendingAddTexts.includes(item.text), toggle, remove),
      ),
    );
  }

  const errorProps = { role: "alert", className: "text-xs text-destructive" };
  const error = saved.error && React.createElement("p", errorProps, saved.error);
  return React.createElement(
    Stack,
    null,
    React.createElement(
      Form,
      { onSubmit: add },
      React.createElement(Input, {
        label: "To-do",
        value: text,
        onValueChange: setText,
        placeholder: "What needs doing?",
      }),
      React.createElement(Button, { type: "submit", disabled: text.trim() === "" }, "Add"),
    ),
    content,
    error,
  );
}
