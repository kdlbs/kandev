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
opaque ownership identity from the secret and canonical origin using a
persistent host key. It returns an authenticated envelope containing that
identity and a lease ID only in the host-only HttpOnly binding cookie.
The request grants no application session and cannot adopt a binding from
a session token. If observed binding or reserved cookie names indicate a
different ownership namespace, fail closed rather than issuing a new
binding. Treat the bootstrap secret as sensitive binding material.

A delayed bootstrap response for this storage context may carry an older
lease ID but cannot select a different ownership identity. Use a fixed
relative `Max-Age` for binding envelopes, identical across renewals, with
enough supported browser lifetime for the configured session TTL plus
issuance margin. An older envelope delivered later cannot shorten browser
residency by supplying an earlier absolute expiry. Do not change this
duration within an existing binding. Reject canonical issuance if the
configured TTL cannot fit the supported lease policy.

Persist the issued lease ID and conservative deadline derived from server
issue time plus that fixed duration. A same-origin credentialed readback
must present the exact issued envelope to confirm its lease. Reading back
the previous envelope does not confirm the pending renewal. Only confirmed
deadlines advance the durable lease high-water mark. Later delivery of an
older envelope for the same identity neither advances nor rolls back that
mark. This proof concerns the actual renewal, not the browser's future
decision to evict or clear cookies. Issuer commits use only confirmed
lease state. Renewal never resets revision, ownership or slot accounting.
Use the lease ID only to confirm that exact issuance. For a valid
same-identity envelope, check its integrity, the non-revoked durable
owner and current confirmed lease; do not require its individual lease
record to exist or its original confirmation deadline to remain open.
An expired or pruned lease record cannot confirm renewal or advance the
mark, but cannot by itself invalidate the stable ownership proof.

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

This bound is per continuous browser binding, not a provable hard limit
across storage loss. With no IndexedDB identity or matching binding,
inspect all canonical Cookie headers for prior binding and revision
namespaces, even retired ones; if any remain, require isolated-browser
recovery. Never adopt those credentials or grant a fresh budget on top of
visible residue. With neither storage nor cookie evidence, a reset is
indistinguishable from a fresh browser; an unseen, older response can
still overwrite the fixed-name binding envelope. If any reserved cookie
namespace conflicts with the presented binding, or the binding conflicts
with the SPA's saved bootstrap identity at readback, do not select any
browser session or dispatch an SSO attempt. Do not fall back to either
namespace or an unbound cookie. Show localized isolated-browser recovery
without overwriting the binding or mutating session state. The browser
must complete this check before displaying authenticated state on boot.
No continuity guarantee applies after storage loss; if all independent
evidence is absent, a server cannot recognize an old-only snapshot as
coming from a reset browser.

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
