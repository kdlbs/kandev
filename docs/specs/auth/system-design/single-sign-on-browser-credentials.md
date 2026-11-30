---
status: draft
system: auth
requirements:
  - REQ-AUTH-SINGLE-SIGN-ON-001
  - REQ-AUTH-SINGLE-SIGN-ON-004
---

# SSO browser credential delivery

Companion to the [sign-in design](single-sign-on.md). The rules apply to
all first-party session issuers on the configured canonical HTTPS origin,
not just SSO. The database ownership transaction prevents a stale commit;
these rules also prevent an earlier response from displacing a later cookie.

## Binding bootstrap and renewal

The canonical first-party SPA uses an atomic IndexedDB get-or-create to
persist a randomly generated 256-bit bootstrap secret across tabs before
sending any binding request. Do not generate a replacement on timeout,
read failure, or document teardown. Reuse the saved secret at the same
origin; never put it in a URL, logs, or plugin relay metadata. Only a
same-origin POST with exact `Origin`, a non-form content type and no CORS
allowance may establish or renew the binding. The host derives the same
opaque cookie value from the secret and canonical origin using a persistent
host key, and the value is delivered only as the host-only HttpOnly binding
cookie. The server does not expose that value to script. The bootstrap
request grants no application session and cannot adopt a binding from a
presented session token. If an existing valid binding disagrees with the
saved secret, fail closed rather than overwriting it. Treat the bootstrap
secret as sensitive binding material, not an application credential.

Every successful response for this browser storage context writes the same
cookie name, value and attributes. A delayed response cannot select a new
binding even if the initiating tab navigates away or closes; no page-owned
lock is needed for this invariant. Reissue the same binding for renewal
with a cookie lifetime that covers the configured session TTL plus an
issuance margin. The host advances the effective binding deadline
monotonically; repeated bootstrap does not reset revision, ownership or
slot accounting. A credentialed same-origin readback must confirm the
expected binding before offering credential issuance. If persistent state
cannot be read or the cookie cannot be confirmed, show retry feedback; do
not mint credentials. Browser storage reset with conflicting binding state
uses the isolated-browser recovery below rather than rotating the binding
in the same cookie jar.

All issuers check at their credential commit that the admitted binding
still matches ownership and its confirmed lease covers the full configured
session-cookie lifetime. If the remaining lease is too short, make no
session, account, setup or invite writes and require bootstrap renewal
before retry. An SSO retry starts a fresh IdP attempt. Server expiry and
revocation never reset a binding's revision while an older request or
slot may still exist. Do not shorten the session cookie lifetime to make
an issuance fit a nearly expired binding.

## Revision slots and residency accounting

Use the resolved session cookie name as a namespace, not a shared write
slot. Each committed issuance writes one distinct host-only, Secure,
HttpOnly, `SameSite=Lax` cookie with `Path=/`, a public binding namespace
and the issued revision in the name, and the opaque session token as the
value. Never reuse a name. No refresh may emit that slot again. A response
may write only its own slot; cleanup can expire only exact retired names,
never an entire prefix or a future or current slot.

Resolve the exact currently owned name and token across all Cookie headers
within the normal HTTP header-size limit. Reject duplicate matches; do not
select by order or highest presented revision, or fall back if the current
slot is missing, revoked or expired. An unbound session is eligible only
until adoption. Unknown or retired names do not consume a candidate scan
quota that could hide the exact name. Keep read-only SSO lookups free of
cleanup and PAT fallback.

Before credential commit, reserve one of eight durable possibly resident
or deliverable slots. Reject overflow without credential side effects.
Issue each cookie with an absolute `Expires` set from its configured TTL;
server-side validity is independent. Do not release a reservation based on
server time or on `Expires`: a browser can adjust it using the response
`Date` and receipt time. A retired slot becomes eligible for reclamation
only after the browser has presented that exact issued token and a later
causally fresh request confirms the name is absent. Never reissue a slot
once observed. Unobserved responses and uncertain delivery retain their
reservations.

For absence confirmation, after persisting the first observation issue an
expiring, one-use same-origin cleanup challenge tied to that binding and
exact retired names. The SPA makes a new credentialed request carrying the
challenge after receiving it; inspect its complete cookie headers. Only
absence in that request may reclaim those names. Keep capacity reserved
on partial or invalid headers, stale or missing challenge, mismatched
binding, or lost cleanup response. Neither server receive order nor a
cleanup Set-Cookie header is absence evidence. Reserved state survives
restart and binding renewal.

If the budget remains full because delivery cannot be established, show
localized recovery guidance. First perform the causal cleanup round trip;
if uncertain slots still prevent issuance, use a fresh isolated browser
profile or context with an independent cookie jar. Do not reset the limit,
rotate within the affected cookie jar, or silently re-enable a stale slot.
This recovery does not revoke a live session or change account state.
