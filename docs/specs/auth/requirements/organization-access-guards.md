---
status: active
system: auth
created: 2026-12-14
owners:
  - kandev
---

# Organization access safeguards

## Overview

Authentication supplies the identity for every organization action. Its
self-action guards must preserve a working sign-in path for the operator.

## Requirements

### REQ-AUTH-ORG-GUARDS-001: Preserve authenticated organization management

**Intent:** Prevent an invalid login configuration or an operator action
from leaving an instance without a usable management session.

**User story:** As an operator, I want Settings to explain which changes
would block access before I save them so that I can keep managing teams.

#### Acceptance criteria

- **AC-AUTH-ORG-GUARDS-001.1:** When Organizations would be enabled without
  Authentication, Settings explains the prerequisite and prevents saving.
  Direct updates, including resets, reject this combination without writing it.
  Valid transitions remain available on desktop and mobile.
- **AC-AUTH-ORG-GUARDS-001.2:** On restart, the server checks the resolved
  configuration before serving requests or migrating organizations. It refuses
  invalid combinations with actionable recovery guidance regardless of source.
- **AC-AUTH-ORG-GUARDS-001.3:** Operators see why they cannot suspend or
  delete their own organization. Direct attempts leave its name, status,
  accounts and sessions intact. Other organizations retain the existing
  suspension, resume and confirmed deletion journeys.
- **AC-AUTH-ORG-GUARDS-001.4:** With Organizations enabled, admins see and
  manage only accounts and invitations in their own organization, even when
  they are also operators. Another organization's admin cannot satisfy the
  last active admin requirement. With Organizations off, current account and
  invite behavior remains.

## Out of scope

Host isolation, plugin policy,
new roles and recovery of previously suspended accounts are separate work.
