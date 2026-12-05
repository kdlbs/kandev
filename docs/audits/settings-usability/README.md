# Kandev settings usability audit

December 4, 2026 · Kandev `407f0ad88d92` · Chromium desktop and Pixel 5 emulation

Start with Voice Mode and the shared plugin settings page. A signed-in member can open Voice Mode and find its shortcut, but cannot change their voice preferences. Settings search also misses the plugin by name. Fix those paths before shortening the page.

Task Behavior is the best existing example for the visual work. It uses a bounded column, one heading per group, aligned rows, and short help. It keeps technical detail one interaction away. [Task Behavior capture](../../../apps/web/test-results/settings-usability-audit/task-behavior-desktop.png) · [Settings design](../../specs/ui/system-design/settings-composition.md#shared-presentation-and-rollout)

## Findings in priority order

### P1 · Members cannot change their personal Voice Mode preferences

With authentication enabled, both roles reached Voice Mode from **Plugins → Installed**. The admin saw Voice preferences. The member saw the shortcut and manifest, with no switch, language or voice selector. The host puts the plugin's entire settings contribution behind the same admin check as instance credentials. [Plugin detail](../../../apps/web/components/settings/plugins/plugin-detail.tsx) · [Member view](../../../apps/web/test-results/settings-usability-audit/voice-member-desktop.png)

Give Voice Mode a personal settings section that members can open. Keep API keys, instance defaults, access approvals, and plugin lifecycle controls in the admin section. Require plugin contributions to declare their scope before applying this pattern to additional plugins.

### P1 · Settings search misses the installed plugin and its shortcut

With Voice Mode active, `Voice Mode`, `dictation`, `microphone`, and `OpenAI` all returned **No matching settings** on desktop and phone. `theme` returned **Color Theme**. The dictation help tells users where to find the shortcut, but supplies no link. [Settings search](../../../apps/web/components/app-sidebar/sections/settings/settings-search.tsx) · [Phone search capture](../../../apps/web/test-results/settings-usability-audit/settings-search-dictation-phone.png)

Index the installed plugin name, its main preferences, and the shortcut through settings discovery. Respect the viewer's access for each result. Link **Edit dictation shortcut** to the real shortcut row.

### P2 · Voice Mode loses its layout when plugin CSS fails to load

Blocking only Voice Mode's stylesheet reproduced the screenshot's stacked selects, tight field spacing, and unstyled subsection headings. With the sheet loaded, the same desktop form rendered four columns. Uploading Voice Mode and disabling and re-enabling it applied the stylesheet in the audit instance. The running backend returned the correct CSS and advertised its URL in the boot payload. The cause of the original browser state remains unconfirmed. [Voice Mode release](https://github.com/kdlbs/kandev-plugin-voice/releases/tag/v0.3.0) · [Blocked stylesheet capture](../../../apps/web/test-results/settings-usability-audit/voice-stylesheet-blocked-desktop.png) · [Plugin stylesheet loader](../../../apps/web/lib/plugins/host.ts)

Give plugins settings rows and groups with the same spacing and touch sizing as native settings. The page needs readable spacing while plugin CSS loads and when its request fails. Verify the computed layout on first open, after installation, and after re-enabling the plugin.

### P2 · Wide forms separate settings from their controls

At a 1600px viewport, Voice preferences occupied 1248px and the enable switch started 1083px after its label ended. The gap grew to 1403px at 1920px. On the Pixel 5, Voice selects measured 44px high. The switch's tappable area measured about 32px high at its center, below Kandev's 44px target. [Desktop capture](../../../apps/web/test-results/settings-usability-audit/voice-desktop.png) · [Phone capture](../../../apps/web/test-results/settings-usability-audit/voice-phone.png) · [Control sizing](../../specs/ui/requirements/control-sizing.md)

Reuse the 64rem bound from Task Behavior for forms. Use 24px between groups, one 16px inset, and divided rows with 12px vertical padding. Stack labels and fields on phones when needed. Make switch rows easy to tap and keep separate help buttons out of their hit area. Keep resource tables wide when their columns need the space.

### P2 · Configuration Chat covers a settings control on phones

At a normal scroll position on Provider Usage, the floating Configuration Chat trigger covered a 37 × 44px portion of **Provider tab labels**. Hit testing found the launcher at the select's right edge. [Phone capture](../../../apps/web/test-results/settings-usability-audit/provider-usage-phone-overlap.png) · [Configuration Chat trigger](../../../apps/web/components/config-chat/config-chat-panel.tsx)

Move the launcher into the Settings header on phones. Check that the Settings actions and Save bar leave focused controls visible and tappable.

### P2 · Page shells and child components both introduce the same section

Appearance and Global Secrets each repeat the page title and description. Data & Logs repeats **Database**, **History compaction**, and **Backups** across headings, cards, and controls. Users and API tokens also repeat the page title above their lists. The Voice Mode page repeats its introduction inside **Voice preferences**, and its body back link duplicates the Plugins breadcrumb. [Appearance capture](../../../apps/web/test-results/settings-usability-audit/appearance-desktop.png) · [Data & Logs capture](../../../apps/web/test-results/settings-usability-audit/system-data-storage-desktop.png)

Give the page or group one heading and let the child render its rows. Keep a second heading only when it names a distinct task. Use the existing breadcrumb for upstream navigation when it exposes the same destination on desktop and phone.

### P2 · Plugin installation status competes with the next user action

Voice Mode kept its **Active** badge when its personal switch was off. GitHub Status offers a notification switch but follows it with a card that says the plugin declares no settings. Bitbucket's installation page shows the same card even though the workspace integration has a connection form. [Plugin detail](../../../apps/web/components/settings/plugins/plugin-detail.tsx)

Lead with the action the user came to take. Name installation status separately from personal state or connection readiness. Link integration plugins to **Connect in this workspace** when their setup lives there. Omit empty settings groups. Put version, repository, manifest, and routine diagnostics under **Details**. Keep failures and trust information close to actions that depend on them.

### P2 · Setup instructions and fallback options appear before the main action

Slack repeats token and scope instructions before and alongside its credential fields. Browser-session fallback fields share the main form. Provider Usage gives **Refresh usage** primary emphasis even in the **No providers detected** state. [Slack phone capture](../../../apps/web/test-results/settings-usability-audit/slack-phone.png) · [Provider Usage phone capture](../../../apps/web/test-results/settings-usability-audit/plugins-kandev-provider-usage-phone.png)

Show **Connect Slack** with the required fields, a setup guide link, and a connection test once credentials exist. Put browser-session fields under **Advanced**. For Provider Usage, make **Rescan providers** the primary empty-state action. Show **Refresh usage** once it has data to refresh.

### P2 · Prompt History reports unsaved changes on first open

On a fresh install of Prompt History 1.4.2, the page showed **Unsaved changes** and **Save changes** as soon as the settings loaded. Clicking Appearance opened the save-before-leaving dialog without any edits. The host counts required defaults that have yet to be stored as changes. [Capture](../../../apps/web/test-results/settings-usability-audit/prompt-history-desktop.png) · [Plugin form draft](../../../apps/web/components/settings/plugins/use-plugin-config-form.ts)

Show **Save defaults** as a setup action when the plugin requires those values. Reserve the navigation prompt for changes users make.

### P3 · Recovery messages should give users a product action

When catalog access failed in the offline audit instance, Plugins showed the raw DNS error above the installed list. In Notifications, the blocked browser state showed separate permission prompts in the desktop and push sections. [Offline Plugins capture](../../../apps/web/test-results/settings-usability-audit/plugins-phone.png) · [Notifications capture](../../../apps/web/test-results/settings-usability-audit/notifications-phone.png)

Use **Could not load the marketplace** with **Retry** and optional error details. Explain a browser permission block once beside the notification choices it affects. Keep any distinct push setup requirements beside their control.

## Voice Mode after the first pass

- **Voice Mode** opens with one short description and the personal enable switch. Show a short status if the browser blocks microphone access.
- **Dictation** shows **Language**, **Start and stop recording**, and **Send after dictation**. Help for the last switch says “Sends the transcribed message immediately.” The shortcut links to its editor.
- **Voice conversations** shows **Voice** and an actionable connection state. Display **OpenAI Realtime** once, where that choice matters.
- **Advanced** holds the dictation engine and model choices. Show the Whisper model when that engine can run. On touch, explain tap-to-start and tap-to-stop and preserve the desktop recording preference.
- **Installation settings** holds credentials, server endpoints, instance defaults, and administrative actions. Use one scope label for the whole section.

## Coverage and page-specific opportunities

The crawl rendered 60+ native settings routes, all 21 published runtime plugin detail pages, and seven plugin-contributed workspace integration pages. It followed settings links, visited route families from the source, changed tabs, and opened both creation and saved edit states for an automation. It also checked the installed, browse, and canvas views against the official catalog. [Route map](../../../apps/web/src/settings-routes.tsx) · [Official catalog](https://kdlbs.github.io/kandev/plugins/index.json)

### Native settings

| Area | Reviewed views | What to simplify |
| --- | --- | --- |
| Preferences | Appearance, Layouts and Sidebar, Terminal & Editors, Notifications, Keyboard Shortcuts, all Task Behavior tabs | Shorten the three Settings Menu labels to **Pages only**, **One group open**, and **Keep groups open**. Put device scope once per group. Keep Task Behavior as the row and help pattern. |
| Workspaces | List, overview, repositories, repository sets, workflows, canvases, secrets, MCP servers, automations, coordinators | Use clear names for the workspace and action in creation forms. The new automation starts with a bare **Name** field below the workspace tabs. Add a task-oriented heading and trim repeated explanations in the form. |
| Workspace integrations | GitHub, GitLab, Jira, Linear, Sentry and the seven plugin integrations below | Make **Connect** the first task. After connection, group watches, task presets, and automation by outcome. GitHub currently exposes workspace access, watch tables, repository scope, quick actions, analytics, and default queries in one surface. |
| Global Secrets, External MCP, and Prompts | Global and workspace secrets, endpoints and generated client snippets, personal prompts and prompt sync | Use the empty state to explain the next action. Give **Add secret**, **Connect a client**, or **New prompt** one clear location. Keep a concise scope label with each group. |
| Agents and Utility Agents | Installed and available agents, Mock setup and profile editor, utility agent defaults, configuration assistant, custom actions | Start with the agent and model. Group CLI flags and environment variables under **Advanced**. Label the utility agent choice by the task it handles. |
| Executors and SSH | List and profile detail, profile creation for Local, Worktree, Docker, Remote Docker, SSH, Sprites.dev, and Kubernetes, SSH connections and identities, executor policy | Shorten the profile creation entry point. In default profiles, use a single **Local** or **Worktree** title when the name matches the type. Show connection prerequisites inline. |
| System and account | Status, Data & Logs, Storage, Feature Toggles, Updates, About and licenses, users, organization units, organizations, Profile & password, API tokens | Keep ordinary backup and restore actions together. Give **Factory reset** its own section away from routine database maintenance. Keep connection errors and managed-state notices next to their controls. |
| Marketplace | Installed, Browse, sources, Canvases, Step History listing | Keep the name, purpose, readiness, and action easiest to scan. Use one overflow menu for secondary actions on small screens. Keep **Open settings** and any required setup action visible. |

### Official catalog plugins

This includes Kandev-maintained and community plugins in the official catalog. The first six plugins have connection forms under **Workspaces → Integrations**. Kandev Security contributes workspace preferences there as well.

| Plugin | Version | Page-specific change |
| --- | --- | --- |
| Azure DevOps | 0.2.0 | Name the Microsoft client ID as an installation default and put the workspace connection link first. |
| Bitbucket | 0.6.0 | Make the Cloud or Data Center connection form the primary destination. Keep repository transport under installation settings. |
| Forgejo | 0.5.0 | Clarify when the workspace inherits the instance URL and token. Put token scopes beside the connection test. |
| Nulab Backlog | 0.6.1 | When off, show **Enable Backlog** in the empty state. Let operators copy the calculated OAuth redirect URL. |
| Redmine | 0.3.2 | Link straight to the workspace connection form and show its connection status. |
| YouTrack | 0.2.0 | Lead with the workspace connection. Place its dashboard shortcut with the other personal keyboard shortcuts. |
| Kandev Security | 0.15.0 | Keep workspace task presets and report retention together. Move scanner overrides and purge history under **Advanced**. |
| DeepSeek API Balance | 0.1.3 | Use one **Show balance in** group for the two locations. Group the key, refresh interval, and balance threshold. |
| GitHub Status | 0.5.0 | Give its single notification switch a settings row. Reduce the outage polling explanation to one sentence. |
| Kandy | 0.16.0 | Explain where Kandy appears. Leave the installation actions and details available without an empty form. |
| Notes | 0.6.1 | Label the optional agent profile by its purpose, **Proofreading agent**. Keep personal notes separate from that instance setting. |
| Prompt History | 1.4.2 | Group number and time options with plain headings. Reveal format selectors when the corresponding display option is enabled. |
| Provider Usage | 0.18.0 | Put detected providers first. Move CLI, time-window, and analytics terms out of the page introduction. |
| Session Cost | 0.6.0 | Put warning and high-cost thresholds in ascending order. Put the `tokscale` command in **Advanced**. |
| Shape Up | 0.1.1 | Say where to manage cycles and bets. Use a short description of the feature and a details section. |
| Slack | 0.4.0 | Place connection status beside the required inputs. Put scan controls and notification scope help where they apply. |
| STL viewer | 0.1.2 | Lead with **External file previews**, the usable setting. Put package details after it. |
| Tags | 0.16.0 | Use “Assign a color to new tags automatically.” Keep host-version compatibility details in documentation. |
| Task Manager | 0.2.0 | Lead with the existing **Open task manager** shortcut. The technical description belongs with plugin details. |
| Telegram | 0.1.6 | List missing fields once. Replace the repeated raw `bot_token` and `kandev_url` error with a link to those inputs. |
| Voice Mode | 0.3.0 | Apply the Dictation and Voice conversations structure above. |

## Verification

- Browser checks used 1600px and 1920px desktop widths for Voice layout and a 393px Pixel 5 viewport for touch. The captured settings views had no document-level horizontal overflow.
- Voice Mode's personal switch persisted across reload. The dictation selector opened from the keyboard and returned focus after Escape. The Appearance theme used **Save changes** and persisted across reload.
- All 21 checked release packages installed and reported **Active**. Marketplace search found Voice Mode on a phone. An automation saved in the disposable workspace opened on the phone with its name intact. [Marketplace capture](../../../apps/web/test-results/settings-usability-audit/marketplace-browse-phone.png) · [Automation capture](../../../apps/web/test-results/settings-usability-audit/automation-edit-phone.png)
- The crawl used disposable data, English copy, and disconnected providers. Connected service flows, audio capture, translated copy, and native desktop-shell behavior remain unverified.
- Existing mobile specs cover plugin row actions, shortcut editing, and native settings composition. Add checks for plugin stylesheet failure, member access, plugin discovery, clean first-open forms, and phone hit areas. [Plugin settings row tests](../../../apps/web/e2e/tests/plugins/mobile-plugin-settings-row.spec.ts) · [Settings composition tests](../../../apps/web/e2e/tests/settings/mobile-settings-composition.spec.ts)
