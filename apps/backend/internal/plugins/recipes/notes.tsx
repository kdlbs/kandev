export default function MyNotes() {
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
