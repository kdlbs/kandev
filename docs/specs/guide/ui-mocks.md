# UI Mocks

When a feature or fix package creates or changes rendered UI, show the proposal
as images. Do not draw layouts with ASCII or box characters, in files or in chat.
Older packages keep their ASCII previews until their design changes.

Backend-only work needs no mock. For a small copy or control change, show only
the affected row or region.

## Content

- For a change to existing UI, put **Before** and **After** side by side in one
  image, at the same scale and with the same sample content. A new surface needs
  only the proposal.
- Base Before on a current screenshot, or on source that you checked. State
  which one in the plan. Never present a guess as current behavior.
- Give each view a stable label, such as `UI-01: Recipient selector`, and name
  its entry point, viewport, and state inside the image.
- Include a phone view when its composition differs. Follow `/mobile-parity`;
  a narrower desktop drawing is not a phone design.
- Show changed empty, error, disabled, loading, or expanded states when they
  affect the requested interaction. Do not add unrelated states.
- Use current theme tokens, component sizes, and realistic sample content.
  Never use private user data, credentials, or real conversation content.

## Source and output

Keep one self-contained HTML source at `docs/plans/<initiative>/mocks.html`. It
is text, so the plan stays reviewable and any checkout can render it again. Draw
sample content with HTML and CSS. Do not embed base64 or load remote files.

Render each view to the ignored folder
`apps/web/.pr-assets/mocks/<initiative>/<view>.png`. The
[plan artifact rules](plans-and-work-orders.md#plan-artifacts) reject images in
`docs/plans/`. After workspace dependencies are installed, run:

```bash
pnpm --dir apps/web exec playwright screenshot --full-page --viewport-size=1484,770 \
  "file://$PWD/docs/plans/<initiative>/mocks.html?view=ui-01" \
  "$PWD/apps/web/.pr-assets/mocks/<initiative>/ui-01.png"
```

A browser test run moves this folder's contents to `.pr-assets-history/`. Render
the images again afterwards if they are still needed.

Look at every rendered image before the handoff. Correct clipped content,
unreadable text, and differences from the requirements.

If the environment cannot render an image, keep the HTML source, report the
exact blocker, and describe the layout in prose. Do not fall back to ASCII.

## In the plan and work orders

Add a **UI mocks** section to `plan.md` and to each work order that changes UI.
Link `mocks.html` and list each view label with its acceptance criteria. State in
prose which structural choices are requirements, including control order, primary
action, and fixed or scrolling regions. Other details are illustrative. The text
must be sufficient for a reader who cannot open the images.

If the design changes, update the source, the images, and the criteria together.
A mock must not contradict its requirement or system design.

## Handoff

Show the images in the conversation. When `show_rich_output_kandev` is available,
use one `FilePreview` for each image, at most four in one call. Set `repo` when the
workspace has several repositories. Otherwise use workspace-relative Markdown
images. File links alone do not provide the visual review. Images do not add an
approval checkpoint or authorize implementation.

Implementers look at the mocks before they change UI and compare the rendered
result with the structural requirements. Mocks do not prove that the
implementation works. Record an unresolved difference or update the package.
