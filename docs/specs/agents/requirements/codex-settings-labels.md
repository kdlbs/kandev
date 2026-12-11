---
status: active
system: agents
created: 2026-12-11
owners:
  - Kandev
---

# Codex version and model source labels

### REQ-AGENTS-CODEX-SETTINGS-001: Identify the component behind a version or model

#### Acceptance criteria

- **AC-AGENTS-CODEX-SETTINGS-001.1:** The managed Codex card identifies the ACP bridge, effective version and Kandev ownership. Its exact package is available in Diagnostics, including when host CLI evidence is missing. The managed native app-server update row identifies Kandev ownership.
- **AC-AGENTS-CODEX-SETTINGS-001.2:** CLI-sourced model options display “Host CLI” inside the picker. The profile form retains its existing layout.
- **AC-AGENTS-CODEX-SETTINGS-001.3:** A single failed bulk preparation shows one row warning with Retry check and, where authorized, Manage versions as its primary action. Multiple failures share a summary with a group retry. Desktop and phone users can identify and act on each affected runtime.
