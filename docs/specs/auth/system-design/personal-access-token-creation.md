---
status: current
system: auth
requirements:
  - REQ-AUTH-AUTH-001
---

# Personal access token creation

## Boundary and mapping

Auth owns personal access tokens and the one-time secret contract in
[auth requirements](../requirements/auth.md). This design covers the account
creation interaction, not provider credentials, token generation, authorization,
API schema, or persistence. `AC-AUTH-AUTH-001.4`, `.9`, and `.10` map to the
creation lifecycle below.

## Creation lifecycle

`ApiTokens` owns whether the `MintTokenDialog` is open and refreshes the list
after a successful `mintToken` call from `auth-api`. The mounted dialog owns
the name, expiration choice, custom days, error, raw token, and copied indicator. A successful response shows
its raw token in the existing one-time result with Copy and Done. A completed
close clears those local values before the next opening; subsequent opening
starts at the blank form. All close routes, including explicit Done and Cancel
and the shared dialog's close, Escape, and outside dismissal, use the same
close/reset transition. Opening alone does not submit a token request. This is
scoped to settled interactions; it does not define new in-flight race handling.

The endpoint, list refresh, error presentation and
shared dialog primitives remain unchanged. The raw token is not carried into a
new creation attempt. No credential is written to the plan, test logs, or public
docs. Component tests use dummy values; isolated browser fixtures mint disposable
tokens from their own backend, not operator credentials.

## Account expiration controls

AC-AUTH-AUTH-001.18 and AC-AUTH-AUTH-001.19 cover the shared form.
Keep expiration in MintTokenDialog alongside token type. Reset synchronously
on type change and close. Personal starts unbounded. See the
[external grant contract](../../integrations/system-design/external-agent-access.md)
for agent defaults. Keep name and grants intact on lifetime edits.

Use a labelled Select after name in MintTokenFormBody. Offer presets,
Custom days and No expiration. Only Custom days shows a numeric input.
Keep the raw string until validated as decimal digits in 1..365.
Associate localized feedback with the field and combine validity with existing
grant and busy checks. Repeat validation before sending. Show a local estimate
using elapsed 24-hour days, or a persistent-access notice. Use account
translations across all locales. Keep the desktop dialog and phone drawer
scroll body, reachable footer, focus return and one-time Copy and Done.

For mintToken send days times 24 as ttl_hours or omit for unlimited.
Preserve existing personal API semantics outside the picker. Use the
response record's expires_at in MintTokenResultBody and TokenRow for both
types, formatting null as No expiration. Keep the raw value dialog-local.
Test type changes, invalid input, server rejection, close and reload with
disposable tokens. Exclude secrets from traces, screenshots and logs.
