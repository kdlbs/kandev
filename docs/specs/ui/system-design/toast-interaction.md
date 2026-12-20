---
status: current
system: ui
requirements:
  - REQ-UI-TOAST-INTERACTION-001
---

# Toast interaction system design

## Purpose and boundaries

This design covers the custom `ToastProvider` used by application feedback
and `useUpdateAvailableToast`. The UI system owns its rendered controls and
placement. The toast theme design describes the separate Sonner renderer.
[Toast theme](toast-theme.md)

## Toast controls and lifetime

`apps/web/components/toast-provider.tsx` owns toast IDs, state, timers,
actions, and diagnostic reports. `ToastStack` renders the shared ghost
`Button` with `size="icon"` beside the content. Use i18next for its accessible
name. Its shared size applies touch dimensions on phones and for coarse
pointers. Only the buttons and action links receive pointer events in an
interactive viewport stack.

The Dismiss button calls `dismissToast(id)`. The provider continues to run
the timers and action handlers. Each toast stays mounted in its page stack
for its full visible lifetime.

`ToastProvider` queues announcements in creation and update order. It clears
the current live-region text before restoring each notice so repeated messages
produce a separate text change. A newer notice cancels and restarts a pending
restore; unmount cancels its timer. The provider keeps one polite `aria-live`
region in the active accessibility scope. It renders outside a modal; the
active modal outlet renders the same region inside the modal focus scope. The
region exists while the queue is empty and updates independently of toast
placement. Visual toast containers do not have live-region semantics.

## Modal placement and focus

Keep the existing modal registration in the shared Dialog, AlertDialog, Sheet
and Drawer. The last registered modal owns the polite announcement region.
When it closes, the next active modal owns that region. When the last modal
closes, the provider owns it again. The outlet renders only screen-reader
text. It has no visual row, scroll region, or controls. Nonmodal primitives
leave announcement ownership with the current scope.
[Radix Dialog](https://www.radix-ui.com/primitives/docs/components/dialog)

Render every toast in the shared viewport stacks. Remove the captured
viewport IDs, the outlet content field, and the visual modal stack. No toast
producer chooses between the page and a modal. Anchor default placement 16
CSS pixels from the left edge and 16 CSS pixels above the status bar. The
existing explicit top placement stays at the top right. Use the existing
width constraint and the corresponding edge for the entrance.

While a modal is active, put the page stacks below its backdrop and set the
stack root to inert. Leave the same root in place when the last modal closes.
The modal may cover any part of the toast, including the whole toast on a
phone. A toast that remains after the last close accepts input again. Timers
continue to run while the modal is open.

### Form feedback and mobile layout

The modal controls its own focus and scroll regions. Question image review
uses the shared announcer in the dialog and keeps its existing image stage,
answer form, and action bar. The phone Tasks drawer keeps its New action and
list scroll. Neither modal allocates space to toasts.

Use the form's existing inline error pattern when an open dialog contains an
input the user must correct. Start Task displays localized validation feedback
beside its attachment chips when it rejects an attachment. Use the same
placement on desktop and phone and keep the prompt and ready files intact.
Clear an attachment validation message when the user removes a file or
chooses files again.
Show a recoverable create or save failure through the form's error state if
the dialog stays open. Use the same error reporter for repository preflight
and native creation retry. An explicit rejection can explain the retry
failure while the original receipt remains uncertain. Reuse existing error
copy and report each failure once. Check the dialog owner before setting
inline feedback. A failure from a closed or replaced owner uses the page
stack so a later dialog cannot inherit the message. Keep application-wide
status and outcomes in the page stack.
[Question image review design](../../tasks/system-design/question-image-review.md)

## Requirement mapping

| Criteria | Evidence |
| --- | --- |
| `001.1`, `001.2` | Dismiss and action provider tests. After closing image review, verify keyboard activation and phone target size. |
| `001.3` | Inject two update notices during desktop and phone image review. Verify both remain on the page and the review controls and form stay usable. |
| `001.4`, `001.5` | Provider tests for nested modal registration, live-region ownership, stable toast identity, and expiration with a fake clock. |
| `001.6`, `001.7` | Hold and settle an archive during Start Task or the phone Tasks drawer. Verify the page corner, layer, and inert stack before and after settlement. |
| `001.8` | Reject an oversized attachment while Start Task stays open. Verify the existing localized reason appears beside the prompt on desktop and phone. |
