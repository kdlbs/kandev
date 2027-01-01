---
id: "04-empty-workbench-examples"
title: "Examples for an empty Home"
status: in_progress
depends_on: ["03-home"]
---

# Task 04 · Empty workbench examples and standup starter

## Desktop and phone

Show three quiet example prompts below the Home composer while a selectable agent is available, the workspace has no card or recent chat, and the prompt is blank. A choice fills and focuses the existing composer. Desktop keeps the examples in one row. Phone wraps them and uses the shared 44px touch targets. The Home page remains the scroll owner and keeps its existing safe-area behavior.

Use the existing inline Quick Chat composer and its saved draft state. The nearest phone exemplar is the current Home composer, which stays inline and avoids opening a temporary surface for a one-tap prompt choice.

## Starter card

Add a compiled `standup` starter with saved "What I did" and "What is next" fields and a live "In review" task list. Match step names containing "review" without requiring a configured start step, and show an empty state when no tasks match.

## Verification

Cover chip selection, empty-state visibility, configured mock-agent start, and card persistence on Home after reload at desktop and phone sizes. Compile the standup starter and check its zero-task/default-workflow empty state.
