export default function MyNotes() {
  // Notes stays a literal value so the person's newest typing wins on a conflict.
  const [notes, setNotes, saved] = useSaved("notes.text", "");
  return (
    <Stack>
      <Textarea
        label="Notes"
        disabled={saved.loading}
        value={notes}
        onValueChange={setNotes}
        placeholder="Write a note"
      />
      {saved.loading && <p>Loading saved notes…</p>}
      {saved.error && (
        <p role="alert" className="text-xs text-destructive">
          {saved.error}
        </p>
      )}
    </Stack>
  );
}
