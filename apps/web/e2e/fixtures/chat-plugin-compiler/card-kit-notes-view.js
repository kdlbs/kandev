export default function MyNotes() {
  const [notes, setNotes, saved] = useSaved("notes.text", "");
  return React.createElement(
    Stack,
    null,
    React.createElement(Textarea, {
      label: "Notes",
      value: notes,
      onValueChange: setNotes,
      placeholder: "Write a note",
    }),
    saved.error
      ? React.createElement(
          "p",
          { role: "alert", className: "text-xs text-destructive" },
          saved.error,
        )
      : null,
  );
}
