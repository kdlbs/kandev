# ADR-2026-12-27-user-confirmed-ssh-workspace-removal: User-confirmed removal of SSH workspaces

**Status:** accepted
**Date:** 2026-12-27
**Area:** backend, frontend, operations
**Amends:** [Opt-in SSH task-directory reclamation](2026-08-24-opt-in-ssh-task-directory-reclamation.md), specifically its limit to observed task outcomes.

## Context

Automatic reclamation acts only on task outcomes that Kandev observes, and only
when a profile opts in. Directories from earlier tasks therefore stay on the host.
The earlier decision rejected a sweeper because a remote listing cannot
distinguish an orphan from a directory of another Kandev installation.

Operators need a way to clear those directories without judging Git state by hand.

## Decision

A remote listing can inform an operator but never authorizes removal by itself.
Kandev removes a listed directory only after an operator confirms that one
directory. The confirmation replaces the profile opt-in for that removal. It is
valid only for the connection revision that was scanned. The same path on another
host needs a new scan and confirmation.

Every Git safety check still applies, and there is no override. Finishing an
interrupted deletion is part of the same checked operation. It requires a durable
record, written before deletion started, that ties the renamed directory to its
host, original path, and passed checks. A directory name is never proof. Without
the record, every check applies again.

Removal and launch use one lock per workspace directory, not per task, because
tasks can share an environment. Automatic reclamation uses the same lock.

An unarchived task or a running controller blocks removal. A directory that this
installation cannot attribute also needs an explicit acknowledgement of possible
foreign ownership.

Kandev does not remove unattributed directories automatically.

## Consequences

Operators can clear old directories, including on hosts with automatic
reclamation disabled. Directories with unpublished work still need manual action
on the host.

An operator can acknowledge and remove an idle, fully published directory that
belongs to another installation. That installation must clone it again and loses
its ignored files.

The database gains a small table of open removals. A partly deleted directory
whose record is lost stays on disk and needs manual removal on the host.

## Alternatives Considered

- **Recognize an interrupted removal by its suffix:** any user or installation can
  create that name, so it cannot show that checks passed.
- **Extend the task fence:** it covers one task ID, and not every launch takes it.
- **Refuse unknown directories:** safest, but leaves the oldest directories, which
  are the main reason for this capability.
- **Write an ownership marker at launch:** identifies new directories only. It can
  be added later but does not help with existing ones.
- **Allow a forced removal:** turns a mistaken click into lost work. Operators who
  accept that risk can remove the directory on the host.
- **Sweep by age:** age does not show whether work is published or who owns it.
