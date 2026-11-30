---
status: current
system: desktop
requirements:
  - REQ-DESKTOP-FILE-DROP-001
created: 2026-11-30
owners:
  - kandev
---

# File Drop System Design

## Purpose and boundaries

The Tauri shell decides whether operating-system drag events reach the owned
WebView. The web composers own drop handling, file filtering, and upload. This
design keeps the shell out of that path.

## Requirement mapping

| Requirement                 | Design section                                  |
| --------------------------- | ----------------------------------------------- |
| `REQ-DESKTOP-FILE-DROP-001` | [WebView drop delivery](#webview-drop-delivery) |

## Implementation and verification status

`apps/desktop/src-tauri/tauri.conf.json` sets `dragDropEnabled: false` on the
main window. `WebviewWindowBuilder::from_config` maps that key to
`disable_drag_drop_handler()`. The desktop smoke test asserts the setting.
Packaged native drop checks are recorded in the work order.

## WebView drop delivery

Tauri enables a native drag-drop handler by default. On macOS, Wry 0.57
implements `draggingEntered`, `draggingUpdated`, and `performDragOperation` on
the WebView. When the Tauri handler is installed, these methods return without
calling WKWebView. The page then receives no HTML5 `dragover` or `drop` event
for operating-system files. Windows WebView2 also requires the handler to be
off for HTML5 file drops. Kandev does not subscribe to Tauri `DragDropEvent`,
so the handler only hides drops from the interface.

Disable the handler in the main window configuration. Do not add a native
listener or a path bridge. The existing composer `onDrop` handlers read
`DataTransfer.files` and reuse the attachment upload flow. Internal HTML5
drags, such as file tree moves, also stay inside the WebView.
