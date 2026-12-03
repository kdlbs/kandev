---
id: "01-resolve-task-gh"
title: "Resolve the task GitHub CLI"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-GITHUB-AUTHENTICATION-001
acceptance_criteria:
  - AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.23
system_design:
  - ../../specs/integrations/system-design/github-authentication-03.md
---

# Task 01: Resolve the task GitHub CLI

Resolve the executable from the same task environment passed to the command.
When the task supplies PATH and there is no executable in it, report a lookup
failure. Test shim precedence and the missing executable case in agentctl.
