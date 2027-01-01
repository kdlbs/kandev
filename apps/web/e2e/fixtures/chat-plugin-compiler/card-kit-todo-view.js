export default function MyTodo() {
  const [todo, setTodo, saved] = useSaved("todo.items", { items: [], nextId: 1 });
  const [text, setText] = React.useState("");
  const done = todo.items.filter((item) => item.done).length;

  const add = () => {
    if (saved.loading) return;
    const value = text.trim();
    if (value === "") return;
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
        React.createElement(
          Row,
          { key: item.id },
          React.createElement(Checkbox, {
            label: item.text,
            checked: item.done,
            onCheckedChange: (checked) => toggle(item.id, checked),
          }),
          React.createElement(
            Button,
            {
              type: "button",
              size: "xs",
              variant: "ghost",
              disabled: saved.loading,
              onClick: () => remove(item.id),
            },
            "Remove",
          ),
        ),
      ),
    );
  }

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
    saved.error
      ? React.createElement(
          "p",
          { role: "alert", className: "text-xs text-destructive" },
          saved.error,
        )
      : null,
  );
}
