---
status: current
system: executors
requirements:
  - REQ-EXECUTORS-SPRITE-RESOURCES-001
---

# Sprite resources design

## Profile settings

Store optional strings in `ExecutorProfile.Config`. Blank and absent resource
values both mean the provider default.

| Profile key | Provider field | Accepted values |
| --- | --- | --- |
| `sprites_version` | None | `1` or `2`; blank means `1` |
| `sprites_max_cpus` | `max_cpus` | Whole number, 1 to 16 |
| `sprites_max_ram_gb` | `max_ram_gb` | More than 0, up to 32 |
| `sprites_max_disk_gb` | `max_disk_gb` | More than 0, up to 1024 |
| `sprites_auto_idle` | `auto_idle` | `suspend`, `warm` or `false` |
| `sprites_idle_timeout_ms` | `idle_timeout_ms` | 10000 to 86400000 |

Resource values apply only when `sprites_version` is `2`. The provider sets the
version per organization and its create request cannot select one, so the
profile records the user's answer and Kandev does not detect it. Saving
Sprites 1 removes the version and resource keys.

These keys are authoritative profile keys, like the Docker storage limits, so
launch metadata from a task cannot replace or add them.

## Fresh launch

Parse the settings before creating the Sprite. With no settings, keep the
existing create request. Otherwise create through the Sprites 2 SDK with only
the chosen fields and without automatic retries, because a retry would conflict
with the reserved name.

The provider reports which generation it used only after creation. If
settings were chosen and the result is not Sprites 2, continue and mark the
create step with a warning, because the sandbox works and only its size and
idle behavior differ. Provider rejections
with HTTP 400 or 422 name the profile resources and omit the provider body.
Reconnects never read these settings.

## Profile editor

One Sprites version card follows Environment setup and precedes the running
Sprites list. The create form shows the same card after the API key. Radio
buttons choose the version, and Sprites 2 reveals the resources. It uses
selects for sizes and delay, and radio buttons for the idle action. Do not
display provider default numbers, since the provider owns and can change them.
A saved value outside the offered choices stays selectable. Always running
hides and clears the idle delay. Fields stack on phone and use touch targets.

## Verification limits

Automated tests use a fake provider. How a Sprites 1 organization answers a
create request with these fields is undocumented; a rejection fails the launch
and a Sprites 1 result continues with a warning.

## Requirement mapping

| Acceptance criteria | Design |
| --- | --- |
| AC-EXECUTORS-SPRITE-RESOURCES-001.1, .5 | Profile editor |
| AC-EXECUTORS-SPRITE-RESOURCES-001.2 to .4 | Profile settings, Fresh launch |

[Requirements](../requirements/sprite-resources.md)
