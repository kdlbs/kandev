export default function MyNotes() {
  const [notes, setNotes, saved] = useSaved("notes.text", "");
  return (
    <Stack>
      <Textarea label="Notes" value={notes} onValueChange={setNotes} placeholder="Write a note" />
      {saved.saving && <p>Saving…</p>}
      {saved.error && <p>{saved.error}</p>}
    </Stack>
  );
}
