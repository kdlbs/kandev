# ChatGPT sign-in for Codex

Review of PR #5576 and upstream source on 2026-12-27. This is a feasibility assessment. No live account or remote credentials were used.

## What works today

Kandev's [native Codex](../../apps/backend/internal/agent/agents/codex_app_server.go) and [Codex ACP](../../apps/backend/internal/agent/agents/codex_acp.go) launch the Codex CLI's device authorization flow. Users can sign in with a ChatGPT subscription from the terminal. The [host check](../../apps/backend/internal/agent/hostcli/host_setup_auth.go) already reads the account through the app server. The terminal still asks the user to check sign-in manually.

Both adapters advertise **Copy auth files** on macOS and Linux for the default file-backed Codex login. The [executor profile](../../apps/web/components/settings/profile-edit/remote-credentials-card.tsx) selects credential methods. [SSH](../../apps/backend/internal/agent/runtime/lifecycle/executor_ssh_credentials.go) and [container session seeding](../../apps/backend/internal/agent/runtime/lifecycle/agent_session_seeder.go) have file provisioning paths. The source machine is the Kandev server. A browser client's own login is separate. A file copy is a snapshot and cannot cover a keychain-only login or assume a custom Codex home. A successful transfer does not verify the remote account.

## What to borrow

- [T3 Code](https://github.com/pingdotgg/t3code/blob/HEAD/apps/server/src/provider/CodexCliAuth.ts) uses the Codex app server for a browser redirect when the callback is reachable and a device code elsewhere. It subscribes before starting, correlates completion by login ID, cancels abandoned attempts and verifies the account.
- [Paseo](https://github.com/getpaseo/paseo/blob/HEAD/packages/server/src/server/agent/providers/codex/instance-hooks.ts) builds a CLI login for the selected instance, including its Codex home. Its [provider guide](https://github.com/getpaseo/paseo/blob/HEAD/public-docs/providers/codex.md) separates subscription access from API key billing.
- OpenAI documents the [app-server account protocol](https://developers.openai.com/codex/app-server/) and [headless sign-in and cache limitations](https://developers.openai.com/codex/auth/).

## Suggested follow-up

1. Offer **Sign in with ChatGPT** in Codex setup. Start the selected Codex binary under the same runtime, OS user and configuration as the readiness check. Use the existing management permission. Bind each attempt to its initiating user, target and runtime revision. Keep CLI login available for unsupported versions.
2. Use account/login/start with chatgpt only when the browser shares the callback host. Otherwise use chatgptDeviceCode. Show one action to open the validated provider URL, a copyable one-time code when needed and Cancel. Keep codes and URLs ephemeral and out of logs, chat and persistent state. Explain when device login is disabled by workspace policy.
3. Listen for account/login/completed before starting, match the login ID, cancel on timeout or explicit cancellation, then confirm via account/read. Update Settings and dismiss the task prompt without submitting the draft. Test immediate completion, cancellation, account mismatch, expiry and runtime switches.
4. For a persistent remote executor, prefer signing in directly on that executor through device authorization. Require a live target and an authorized control path. For ephemeral environments, surface the existing optional copy method only for supported, trusted targets. Identify the source, destination and overwrite implications before applying it. Never silently propagate credentials to every new task. Check the destination independently and handle stale copies, refresh conflicts and cleanup. Removing the profile selection must not claim to revoke a previously copied login.

## Remote environments and provider accounts

T3 Code has two integrations. Its CLI path above runs on the chosen environment. Its separately managed ChatGPT path supports a [conditional local handoff](https://github.com/pingdotgg/t3code/blob/HEAD/apps/web/src/components/settings/providerSignInRouting.ts). A connected local primary can [finish a new authorization in memory](https://github.com/pingdotgg/t3code/blob/HEAD/apps/server/src/provider/CodexChatGptHandoff.ts) for the destination. The [settings client](https://github.com/pingdotgg/t3code/blob/HEAD/apps/web/src/components/settings/CodexSetupSection.tsx) passes the resulting sensitive profile to the selected environment for [validation and storage](https://github.com/pingdotgg/t3code/blob/HEAD/apps/server/src/provider/CodexChatGptAuth.ts). A [hosted callback](https://github.com/pingdotgg/t3code/blob/HEAD/apps/web/src/providerAuthDelivery.ts) can instead return a one-time authorization result to its owning environment. None of these establishes blanket CLI credential synchronization.

Paseo [connects daemons](https://github.com/getpaseo/paseo/blob/HEAD/public-docs/server/connected-hosts.md) to route work with scoped permissions. Its [container guide](https://github.com/getpaseo/paseo/blob/HEAD/public-docs/server/docker.md) uses target-local provider login or configured environment credentials. I found no general provider-login transfer in that path.

The [same-task design](../plans/codex-chatgpt-login/plan.md) covers the Codex-managed path. OpenAI distinguishes local and open-source app-server use from its [registered Sign in with ChatGPT integration](https://developers.openai.com/siwc). Hosted and commercial deployments require a separate eligibility and integration review.
