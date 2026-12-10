---
status: draft
system: release
requirements:
  - REQ-RELEASE-PR-CHANGELOG-001
  - REQ-RELEASE-PR-CHANGELOG-002
  - REQ-RELEASE-PR-CHANGELOG-003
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
Git-cliff supplies grouping and credits. The workflow preserves historical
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

What's New opens with the Kandev releases newer than the user's last seen
version. When several releases are new, it shows them newest first with one
heading per version. The version picker can show a single release or return
to the group. With no saved baseline or no unseen releases, the dialog starts
with the current release. View commits toggles the commit list within each
release. Recent changes for installed plugins sit below one shared heading.
The dialog body scrolls between its heading and the link to the changelog.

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
