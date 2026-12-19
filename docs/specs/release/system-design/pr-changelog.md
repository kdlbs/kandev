---
status: current
system: release
requirements:
  - REQ-RELEASE-PR-CHANGELOG-001
  - REQ-RELEASE-PR-CHANGELOG-002
  - REQ-RELEASE-PR-CHANGELOG-003
  - REQ-RELEASE-PR-CHANGELOG-004
  - REQ-RELEASE-PR-CHANGELOG-005
---

# User-facing changelog design

```mermaid
flowchart LR
    PR["Feature PR<br/>Optional committed entry"]
    Host["Kandev Stable<br/>Signed changelog section"]
    Plugin["Dedicated plugin release<br/>Versioned changelog asset"]
    Registry["Plugin marketplace<br/>Verified plugin ID and version"]
    App["In-app changelog<br/>Host and installed plugins"]
    PR --> Host --> App
    PR --> Plugin --> Registry --> App
```

## Authoring

The optional `.changelog/pr-<number>.json` file identifies the PR in its base
repository. Format v2 contains a short plain-text `summary` and optional
`media` with `url` and `alt` and optional `category` of `warning` or `breaking`. Repository opt-in uses
`.github/pr-changelog`. The service resolves the selected PR head, uses
the existing personal credential, and commits against the expected head.
The trusted PR check validates ownership and format. The existing allowlisted
PR documentation workflow runs the validator with read-only permissions. A
separate job reports the result on the validated PR head.

## Publication

Stable finds entries in the first-parent squash range after the prior
Stable tag. It pairs each entry with its original PR and links the release.
An exact revert can remove a fragment after publication without altering its
historical release. If a change is restored before publication, its original
entry returns to the release.
Git-cliff supplies grouping and direct commit credits. Stable reads PR
authors in batches from GitHub and checks each merge SHA against the shipped
commit. The highlights, PR index, and commit list use that author. Missing
or mismatched PRs receive no credit. The workflow preserves historical
sections and publishes the committed section from the signed tag. The new section embeds a separate git-cliff commit list as encoded metadata. The web build exposes it independently. Legacy bodies serve as commit lists.

Dedicated plugin repositories use the same Git collector. The optional
`kandev-changelog.json` asset contains recent release groups bound to the
plugin ID, source repository, and tagged version. The plugin action uses published GitHub releases to
set prior range boundaries. The registry checks those
identities against the verified package and release. A missing or malformed
asset leaves the valid package available.

## In-app surfaces

The Changelog orders host releases and releases for installed plugins by date.
A filter selects all products, Kandev, or one installed plugin. The timeline
uses the same release heading for Kandev and plugins, with date and version
details as supporting text. Dividers mark release boundaries.
The release heading links to GitHub. Entries keep their PR links and credit
maintainers and external contributors with linked GitHub usernames. The web
build fills missing credits from the same release's PR index when available.

What's New opens with the Kandev releases newer than the user's last seen
version. When several releases are new, it shows them newest first with one
heading per version. The version picker can show a single release or return
to the group. With no saved baseline or no unseen releases, the dialog starts
with the current release. View commits toggles the commit list within each
release. Recent changes for installed plugins sit below one shared heading.
The dialog body scrolls between its heading and the link to the changelog.

For AC-RELEASE-PR-CHANGELOG-002.2, .4 and .5, mount ReleaseVersionPicker once
in the fixed ReleaseNotesDialog header when releaseOptions has multiple items.
Keep selectedVersion and the existing default and catch-up rules. Use the
localized newReleases count for the empty selection only in catch-up mode.
Otherwise display the resolved version. Keep the dialog description accessible
without a second visible count. Remove the picker slot from ReleaseEntryBody
and ReleaseHeading so each article always identifies its version.

Use the shared dropdown radio menu with a checked option, a separator only
after the optional group, and a scrollable version history. Give the button
an accessible name containing changelogHostRelease and its visible value.
Use a decorative down chevron with 12 px inline padding and a nonshrinking
icon. Reserve room for dialog close. Use a 28 px desktop trigger aligned to
the right of the title and a full-width second row on phones. Allow long
translations to wrap to a second row before colliding. Use the shared phone
sheet and at least 44 px touch targets. Escape dismisses the menu first and
focus returns to the trigger. Reset only the notes scroll position on a
changed selection so readers see the target heading. Dismissal preserves
scroll and selection. Keep plugin notes and the footer outside the switch
between grouped and individual host entries.

Both products use inline category labels. Warning uses the yellow warning
color. Breaking change uses a restrained red accent and heavier text. Inline
labels identify severity groups in the app. The timeline shows installed and
available versions on the relevant plugin release or in a separate row when
that version has no entry. Past entries stay visible.

```text
Changelog
[All products v]
Kandev v1.2.0             [View release]
Example plugin v0.4.0    [View release]
Installed v0.3.0 · Available v0.4.0
```

The phone uses the same stacked timeline with a full-width filter.

## Kandev agent workflow and first release coverage

For 004, keep one authoring recipe in the PR skill. Task and commit guidance
evaluate the actual diff for a standout change. For user-facing highlights and all breaking changes, prepare one plain-English outcome. After creation or lookup,
verify the base repository, head branch and PR number. Add the v2 fragment on
the same branch, run the existing validator against the PR base and new head,
push and verify the current head before requesting review or enabling merge.
Respect existing write authorization. Re-read on retries and preserve author
content. Fixups review accuracy on the existing PR. Keep optional validation
for contributors and the release automation's own PR.

Stable composition in `scripts/release/pr-changelog.mjs` walks the existing
first-parent range once for membership. Reuse its final squash suffix rule.
For the v0.108.0 baseline only, read a reviewed data file from the pinned
source at `scripts/release/notes/v0.108.0.json` outside the fragment directory.
Use an array of records with full merge SHA, PR number and v2 entry. Reuse
strict JSON and fragment validation. Require unique matches in range, reject
duplicates, mismatches and attempts to override a real entry. Apply the same
revert suppression to catch-up highlights. Preserve the underlying merge in
the index. Pass the original SHA to enrichment for category and credit, even
for types git-cliff skips. Never import these records in the plugin collector.

The complete index includes late merges automatically. Maintain a curated
selection without requiring a note for every PR. Later baselines ignore the file. Keep the existing
source check and recovery flow. The [tag recovery decision](../../../decisions/0029-release-backfill-and-desktop-diagnostics.md)
continues to govern backfill_tag, which skips composition entirely.

## Public release contract

For 005, build the index before git-cliff filtering. Match only the terminal
PR number on a squash, verify uniqueness and retain the original title minus
the type, scope and terminal suffix. Keep direct commits in commit metadata.
Use Features, Bug Fixes, Performance, Refactoring, Documentation and Other
changes (including chores, CI and tests), newest first within each group.
Escape text, prevent embedded links and mentions, and construct canonical
repository links from validated numbers. Keep severity independent of type.

Keep the existing notes and encoded commits. Persist a separate versioned
encoded PR index comment in the same signed section. Both dry-run and tagged
publication call publishedSection to replace only this new comment with a
marked All merged PRs block of native details elements, one summary per
category with count and Markdown linked bullets separated by blank lines.
Render Highlights above the authored groups when present. Reject broken new
metadata and oversized final bodies before tagging, reserving room for
workflow additions. Old sections remain readable. Strip the new comment
before app and Discord note parsing. Never parse rendered PR bullets as
authored notes. Keep contributor notification selection based on the same
eligible links as before by excluding the marked appendix before URL scanning.

In kdlbs/landing, extend lib/github-releases.ts to parse the delimited block
separately and remove the three-item and four-group caps for composed releases.
Parse only supported link, severity and media forms, validate destinations,
and render text and native disclosures in app/changelog/page.tsx. Never inject
release HTML. Retain the legacy parser, timeline and GitHub fallback link.
Ship the tolerant reader before publishing the new format.

Discord uses the signed index for complete PR totals and grouped counts and
retains separate squash title samples from the same index, falling back to commit metadata on older releases. Prefer severe notes,
then vary categories. Avoid repeating a sampled PR where alternatives exist.
Keep credits, mention suppression, message budget and legacy behavior under
the [Discord design](discord-announcements.md). No webhook during preview.
