export default function Note() {
  return React.createElement(StatusFrame, null, () =>
    React.createElement("input", { "aria-label": "Card note", "data-testid": "card-page-note" }),
  );
}
