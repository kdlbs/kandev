# Roadmap

High-level direction for the project, last reviewed December 2026. Priorities can change as we learn more.
Now lists active areas, Later lists candidates, and Done highlights selected milestones.
For a fuller list of current capabilities, see the [feature guide](features.md).

For internal migration status, architecture boundaries, and cleanup priorities, see the
[architecture maintenance roadmap](architecture-maintenance/README.md).

## Now

- Agent reliability and compatibility - improve integration stability, recovery, and protocol support
- Mobile UI - polish task orchestration and review on phones
- Plugin ecosystem - expand plugin APIs and the marketplace
- Kubernetes executor - improve runtime support and reliability
- Authentication - develop the experimental access controls for shared deployments
- Internationalization (i18n) - improve UI localization and supported locales
- Office mode - develop agent teams, routines, scheduling, and cost tracking; the feature remains behind a flag

## Later

- Kubernetes operator - auto-scaling agent workloads in a cluster
- Analytics dashboard - agent performance, cost tracking, and success rates
- GitLab pipelines - trigger pipelines from Kandev

## Done

- Remote SSH runtime - run agents on remote servers, including Windows hosts
- Kubernetes executor - run agent workloads in a Kubernetes cluster
- Plugin system - install extensions and use plugin APIs, including file viewers and chat bridges
- Mobile foundation - install Kandev as a PWA and receive web push notifications
- Workflow automation - automate task workflows and follow up on GitHub pull request activity
- Review tools - use canvases, web preview annotations, and rich output diff previews
- Multi-repo and multi-branch tasks - work across repositories or branches in a single task
- Coordinator mode - coordinate subtasks and inspect task relationships
- Integrations - connect GitHub, GitLab, Linear, Jira, and Sentry to bring external work into Kandev
