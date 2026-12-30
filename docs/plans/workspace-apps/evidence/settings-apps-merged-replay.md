# Settings Apps merged replay

The Settings matrix ran against `b1939de75e13`. The pseudo-locale selector
and latest upstream test fixtures were verified against `d047a96081eb7c118103a5373912b4d72d67518d`.
Chromium passed
18 cases, mobile Chromium passed 15, and the authenticated Chrome
project passed 1. The phone run initially found a test selector
that matched both Apps headings. Scoping it to the workspace card passed the
isolated replay. Three Chromium cases also passed against the updated
upstream fixtures. Changed-file lint, web typecheck, 382 focused
web tests and the scoped backend app-preference tests passed.

The Settings journeys covered canonical links in search, permission-aware
rows, retry after a failed workspace catalogue, and an Off and On save from
a second tab while the Kanban settings page stayed open. The visual journey
covered three enabled workspaces with a truncated long name, desktop row
alignment and phone touch targets. It captured both themes on desktop and
phone, plus the Off and load failure states.

The adjacent resolver and workspace-switch replays covered startup choices,
scoped routing, preference saves, conflicts, viewer access, direct task and
session navigation, plugin creation, and Quick Chat recovery. The retained
earlier receipts record the previous review and database checks.

The task workspace contains the final capture index at
`s4-final-previews/index.txt`. The current browser reports and the detailed
resolver and workspace-switch captures are in the local managed-run output.

## Resolver and workspace-switch capture checksums

| Managed project and file | SHA-256 |
| --- | --- |
| `auth/viewer-desktop.png` | `a7d2e1e327582a7abd0d8b7d4c64340d8f23ff33687dca9d19d3235809b919d8` |
| `auth/viewer-phone.png` | `e60e3da4fd79593f0ac79ff1cec0a0e22d1e41beac9857fd549483b5861c5147` |
| `desktop/home-off-1440x900-light.png` | `15a1ce7d8c4e12856ac1e3852fc6cabf16a0017e2642cbcc7a77a10cf8eb6595` |
| `desktop/palette-1440x900-light.png` | `230d7e9c7b2e9be1e4dbf21af4701c4dc4a8a60a042be4b14d7263c3ccb1c02f` |
| `desktop/quick-chat-history.png` | `5f2aac08b5970356d6bd58074383403bada8776428c37bb74e4f2e6ce5d1a34c` |
| `desktop/restored-listing.png` | `0921527ce98a07470446135cddb48e44f2f178b0d6eacf996ecea7413400a0b3` |
| `desktop/settings-error-1440x900-light.png` | `689f603aae8719514801fdb9bb7d88428481e4aae4ef11743db42dcd1bf2f71a` |
| `desktop/settings-off-1440x900-light.png` | `d898865768741f0f6ba5118f56d46f4ec3ede8621e624b41f18b184ca0116e32` |
| `desktop/task-detail.png` | `3e45c16c6e513393b68dfc4a7b2b65747d0f33bf525ce3bd5ed3bd209be49f70` |
| `desktop/task-return.png` | `962b5d802786f1cb166d0b86f8b7f9f99f658c34bbeb35244e1eb61ae8d20caa` |
| `desktop/workspace-picker.png` | `523ec0f502ffdc240e3fb384312e578c1242b1f4a40d82bc4236337f1491167d` |
| `phone/home-off-390x844-light.png` | `f4480ada08f038e2566ddfa50dfb0d21caf5379e47bd8b87a639de21668f5997` |
| `phone/menu-off-390x844-light.png` | `ab82d1fe9d52d5a31ed832d4749e48333d5b04d502e2ea7eff8901a31ec6bc20` |
| `phone/quick-chat-history.png` | `88f144cafa03da4626b570f3c61ff4cd1e466d21a6924debd8ffb060674da063` |
| `phone/restored-listing.png` | `88a94bd4dd1a3cb725be4418de5a2b7c1dde723fe6b55a7d555bc31f922e2e84` |
| `phone/settings-error-390x844-light.png` | `5ac8d5a349acac9d695d09c3a5993285ddfbbd9358def275fa70cf67ba8dd57e` |
| `phone/settings-off-390x844-light.png` | `e3becc18038db70f76aca2ec6ec98e610e27a8b405aa33e2d77c0ec97f96cb6c` |
| `phone/task-detail.png` | `7f4d2a2a06dc6b01df02f91a43b77be8f6155a8244fff9ff349d08543b695df5` |
| `phone/task-return.png` | `dbe8189cf6179f64794d64338e1110d3344d1dfbc8747021b8f53c7136fd2911` |
| `phone/workspace-picker.png` | `ca34e591045545291c457af81864821cac451807c9ddcd2d04b92b78dc2b7c19` |
