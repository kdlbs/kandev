# Task 02 merged receipt history

This archive preserves the merged receipt series before the final S4 replay.

```json
[
  {
    "id": "save",
    "attempt": 1,
    "revision": "8ccb6f31de02dafce71d9310fbd3f3692ae98cba",
    "digest": "b73a6afc8595c95cea16375f1d5f388d6bb94552ea36f98c2d82e7ad70f536bd",
    "verdict": "pass",
    "observed": "The single outer border highlights Kanban changes during the unsaved, saving and error states. The owner retry persisted the draft and the viewer remained read-only.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/task-02-highlight-review.md"
    ],
    "review": {
      "desktop/off": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/desktop-attempt14/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-off-1440x900-light.png",
        "simplicity": "The switch reads Off.",
        "simplicity_verdict": "pass",
        "visual": "The switch reads Off.",
        "visual_verdict": "pass"
      },
      "desktop/read-only": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/auth-attempt14/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-desktop.png",
        "simplicity": "The viewer can read the disabled switch.",
        "simplicity_verdict": "pass",
        "visual": "The viewer can read the disabled switch.",
        "visual_verdict": "pass"
      },
      "desktop/conflict": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/desktop-attempt14/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-error-1440x900-light.png",
        "simplicity": "One card border and a visible retry bar.",
        "simplicity_verdict": "pass",
        "visual": "One card border and a visible retry bar.",
        "visual_verdict": "pass"
      },
      "phone/off": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/phone-attempt14/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-off-390x844-dark.png",
        "simplicity": "The switch reads Off.",
        "simplicity_verdict": "pass",
        "visual": "The switch reads Off.",
        "visual_verdict": "pass"
      },
      "phone/read-only": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/auth-attempt14/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-phone.png",
        "simplicity": "The viewer can read the disabled switch.",
        "simplicity_verdict": "pass",
        "visual": "The viewer can read the disabled switch.",
        "visual_verdict": "pass"
      },
      "phone/conflict": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/phone-attempt14/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-error-390x844-dark.png",
        "simplicity": "One card border and a visible retry bar.",
        "simplicity_verdict": "pass",
        "visual": "One card border and a visible retry bar.",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "docs/plans/workspace-apps/evidence/task-02-highlight-review.md": "de5446b2636836f81cadcd6f2075eb393cedabc8f1dc935bbb7951eb7a41d940",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/desktop-attempt14/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-off-1440x900-light.png": "d898865768741f0f6ba5118f56d46f4ec3ede8621e624b41f18b184ca0116e32",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/auth-attempt14/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-desktop.png": "a7d2e1e327582a7abd0d8b7d4c64340d8f23ff33687dca9d19d3235809b919d8",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/desktop-attempt14/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-error-1440x900-light.png": "689f603aae8719514801fdb9bb7d88428481e4aae4ef11743db42dcd1bf2f71a",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/phone-attempt14/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-off-390x844-dark.png": "a21090b51b9e46b42ab83aa27bae81212a500d12df96ea835c4dae4cc4111c4c",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/auth-attempt14/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-phone.png": "e60e3da4fd79593f0ac79ff1cec0a0e22d1e41beac9857fd549483b5861c5147",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/phone-attempt14/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-error-390x844-dark.png": "3395c6b5b29629555755214ac0032ebbb72240a06345c9aea05396aa688b77da"
    }
  },
  {
    "id": "routes",
    "attempt": 1,
    "revision": "8ccb6f31de02dafce71d9310fbd3f3692ae98cba",
    "digest": "b73a6afc8595c95cea16375f1d5f388d6bb94552ea36f98c2d82e7ad70f536bd",
    "verdict": "pass",
    "observed": "The desktop and phone journeys preserved scoped Home, eligible navigation, workspace picking and both listing boot guards.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/task-02-highlight-review.md"
    ],
    "review": {
      "desktop/shell": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/desktop-attempt14/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/home-off-1440x900-light.png",
        "simplicity": "Home keeps its single chat action.",
        "simplicity_verdict": "pass",
        "visual": "Home keeps its single chat action.",
        "visual_verdict": "pass"
      },
      "desktop/picker": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/desktop-attempt14/settings-workspace-apps-ka-40f07-ed-and-omit-board-boot-data-chromium/workspace-picker.png",
        "simplicity": "The picker switches between allowed workspaces.",
        "simplicity_verdict": "pass",
        "visual": "The picker switches between allowed workspaces.",
        "visual_verdict": "pass"
      },
      "desktop/menu": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/desktop-attempt14/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/palette-1440x900-light.png",
        "simplicity": "Core Home and settings remain reachable.",
        "simplicity_verdict": "pass",
        "visual": "Core Home and settings remain reachable.",
        "visual_verdict": "pass"
      },
      "phone/shell": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/phone-attempt14/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/home-off-390x844-dark.png",
        "simplicity": "Home keeps its single chat action.",
        "simplicity_verdict": "pass",
        "visual": "Home keeps its single chat action.",
        "visual_verdict": "pass"
      },
      "phone/picker": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/phone-attempt14/settings-mobile-workspace--17953-ed-and-omit-board-boot-data-mobile-chrome/workspace-picker.png",
        "simplicity": "The picker switches between allowed workspaces.",
        "simplicity_verdict": "pass",
        "visual": "The picker switches between allowed workspaces.",
        "visual_verdict": "pass"
      },
      "phone/menu": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/phone-attempt14/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/menu-off-390x844-dark.png",
        "simplicity": "Core Home and settings remain reachable.",
        "simplicity_verdict": "pass",
        "visual": "Core Home and settings remain reachable.",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "docs/plans/workspace-apps/evidence/task-02-highlight-review.md": "de5446b2636836f81cadcd6f2075eb393cedabc8f1dc935bbb7951eb7a41d940",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/desktop-attempt14/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/home-off-1440x900-light.png": "15a1ce7d8c4e12856ac1e3852fc6cabf16a0017e2642cbcc7a77a10cf8eb6595",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/desktop-attempt14/settings-workspace-apps-ka-40f07-ed-and-omit-board-boot-data-chromium/workspace-picker.png": "d4aa7181c59fddfce1f76703e994f035416ad2e117323b8316820d87b13e68fa",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/desktop-attempt14/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/palette-1440x900-light.png": "230d7e9c7b2e9be1e4dbf21af4701c4dc4a8a60a042be4b14d7263c3ccb1c02f",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/phone-attempt14/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/home-off-390x844-dark.png": "cdc5a739b0b1133cd9c3811cbbaf2d740dea3ed72695d34c87b21898610bd66c",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/phone-attempt14/settings-mobile-workspace--17953-ed-and-omit-board-boot-data-mobile-chrome/workspace-picker.png": "ca34e591045545291c457af81864821cac451807c9ddcd2d04b92b78dc2b7c19",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/phone-attempt14/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/menu-off-390x844-dark.png": "595a741905c4f45b5e6046b608919351cb8aadff7a40e6dc51598bda7c8b253a"
    }
  },
  {
    "id": "detail",
    "attempt": 1,
    "revision": "8ccb6f31de02dafce71d9310fbd3f3692ae98cba",
    "digest": "b73a6afc8595c95cea16375f1d5f388d6bb94552ea36f98c2d82e7ad70f536bd",
    "verdict": "pass",
    "observed": "The direct task, recovery and return journeys passed. Both browsers read the plugin creation context and created an authorized task while Kanban was off.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/task-02-highlight-review.md"
    ],
    "review": {
      "desktop/task": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/desktop-attempt14/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/task-off-1440x900-light.png",
        "simplicity": "The direct task shows its Home affordance.",
        "simplicity_verdict": "pass",
        "visual": "The direct task shows its Home affordance.",
        "visual_verdict": "pass"
      },
      "desktop/return": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/desktop-attempt14/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/task-return.png",
        "simplicity": "Task return reaches the scoped Home.",
        "simplicity_verdict": "pass",
        "visual": "Task return reaches the scoped Home.",
        "visual_verdict": "pass"
      },
      "desktop/restored": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/desktop-attempt14/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png",
        "simplicity": "Re-enabling restores saved Threads.",
        "simplicity_verdict": "pass",
        "visual": "Re-enabling restores saved Threads.",
        "visual_verdict": "pass"
      },
      "phone/task": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/phone-attempt14/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/task-off-390x844-dark.png",
        "simplicity": "The direct task shows its Home affordance.",
        "simplicity_verdict": "pass",
        "visual": "The direct task shows its Home affordance.",
        "visual_verdict": "pass"
      },
      "phone/return": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/phone-attempt14/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/task-return.png",
        "simplicity": "Task return reaches the scoped Home.",
        "simplicity_verdict": "pass",
        "visual": "Task return reaches the scoped Home.",
        "visual_verdict": "pass"
      },
      "phone/restored": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/phone-attempt14/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png",
        "simplicity": "Re-enabling restores saved Threads.",
        "simplicity_verdict": "pass",
        "visual": "Re-enabling restores saved Threads.",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "docs/plans/workspace-apps/evidence/task-02-highlight-review.md": "de5446b2636836f81cadcd6f2075eb393cedabc8f1dc935bbb7951eb7a41d940",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/desktop-attempt14/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/task-off-1440x900-light.png": "14ae79660e7ae365d46d760138dab1fa300ebf715770cb0665d99ff68b4d3a1c",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/desktop-attempt14/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/task-return.png": "84f49d207aca5fdc230530b12b1771d61f6aa23013d5538e5f4933531771128f",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/desktop-attempt14/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png": "1250fb56b9b5743a2756f77812632a1c7dd2bf4e7f93c15310fab29b49e24e8e",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/phone-attempt14/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/task-off-390x844-dark.png": "f4984c0e94fd4178d8d8b4b97c46e1ce964d1b5912753a44fbb4d1281c8ef2bf",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/phone-attempt14/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/task-return.png": "dbe8189cf6179f64794d64338e1110d3344d1dfbc8747021b8f53c7136fd2911",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/phone-attempt14/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png": "88a94bd4dd1a3cb725be4418de5a2b7c1dde723fe6b55a7d555bc31f922e2e84"
    }
  },
  {
    "id": "history",
    "attempt": 1,
    "revision": "8ccb6f31de02dafce71d9310fbd3f3692ae98cba",
    "digest": "b73a6afc8595c95cea16375f1d5f388d6bb94552ea36f98c2d82e7ad70f536bd",
    "verdict": "pass",
    "observed": "The mobile and desktop launchers reopened the original Quick Chats and their retained messages.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/task-02-highlight-review.md"
    ],
    "review": {
      "desktop/history": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/desktop-attempt14/settings-workspace-apps-ka-0ad62-n-interim-Home-after-reload-chromium/quick-chat-history.png",
        "simplicity": "The existing sessions appear in the launcher.",
        "simplicity_verdict": "pass",
        "visual": "The existing sessions appear in the launcher.",
        "visual_verdict": "pass"
      },
      "phone/history": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/phone-attempt14/settings-mobile-workspace--ac45f-n-interim-Home-after-reload-mobile-chrome/quick-chat-history.png",
        "simplicity": "The existing sessions appear in the launcher.",
        "simplicity_verdict": "pass",
        "visual": "The existing sessions appear in the launcher.",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "docs/plans/workspace-apps/evidence/task-02-highlight-review.md": "de5446b2636836f81cadcd6f2075eb393cedabc8f1dc935bbb7951eb7a41d940",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/desktop-attempt14/settings-workspace-apps-ka-0ad62-n-interim-Home-after-reload-chromium/quick-chat-history.png": "64370a1f8d36df7d9ed550fbfda0eef0aa9009b06aad684fbbd2b427d06210c0",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/highlight-review/phone-attempt14/settings-mobile-workspace--ac45f-n-interim-Home-after-reload-mobile-chrome/quick-chat-history.png": "edf2f0aa3fd851cb90b753b7d2e146da11245aad77ca54a2a552cf0dc7d82984"
    }
  },
  {
    "id": "save",
    "attempt": 2,
    "revision": "2866b2b03be81f8851128fae76ca09159c54e3f0",
    "digest": "84a0d05455c37ad9e57cc3e63d19ca4066396d0681e35bfa51fe2e21f2e0102b",
    "verdict": "pass",
    "observed": "Authorized changes persisted and the viewer remained read-only. Save conflict recovery passed.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/task-02-plugin-refresh.md"
    ],
    "sha256": {
      "docs/plans/workspace-apps/evidence/task-02-plugin-refresh.md": "315d338ee07efefaf4c281ed829aefcf6a6c56891c0da9098c71b53130dd65c1",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-off-1440x900-light.png": "d898865768741f0f6ba5118f56d46f4ec3ede8621e624b41f18b184ca0116e32",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-desktop.png": "6531bd8d47d531cb9a3ef308fed8f2f95bdb317c698c4b6b9f5036df7724f44f",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-error-1440x900-light.png": "689f603aae8719514801fdb9bb7d88428481e4aae4ef11743db42dcd1bf2f71a",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-off-390x844-dark.png": "a21090b51b9e46b42ab83aa27bae81212a500d12df96ea835c4dae4cc4111c4c",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-phone.png": "e60e3da4fd79593f0ac79ff1cec0a0e22d1e41beac9857fd549483b5861c5147",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-error-390x844-dark.png": "f4d2344c8679d3383fb6b5d64ce4768c8b9077b163afca7caf8e2cc5973a408c"
    },
    "review": {
      "desktop/off": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-off-1440x900-light.png",
        "simplicity": "The switch reads Off.",
        "simplicity_verdict": "pass",
        "visual": "The switch reads Off.",
        "visual_verdict": "pass"
      },
      "desktop/read-only": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-desktop.png",
        "simplicity": "The viewer can read the disabled switch.",
        "simplicity_verdict": "pass",
        "visual": "The viewer can read the disabled switch.",
        "visual_verdict": "pass"
      },
      "desktop/conflict": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-error-1440x900-light.png",
        "simplicity": "One card border and a visible retry bar.",
        "simplicity_verdict": "pass",
        "visual": "One card border and a visible retry bar.",
        "visual_verdict": "pass"
      },
      "phone/off": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-off-390x844-dark.png",
        "simplicity": "The switch reads Off.",
        "simplicity_verdict": "pass",
        "visual": "The switch reads Off.",
        "visual_verdict": "pass"
      },
      "phone/read-only": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-phone.png",
        "simplicity": "The viewer can read the disabled switch.",
        "simplicity_verdict": "pass",
        "visual": "The viewer can read the disabled switch.",
        "visual_verdict": "pass"
      },
      "phone/conflict": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-error-390x844-dark.png",
        "simplicity": "One card border and a visible retry bar.",
        "simplicity_verdict": "pass",
        "visual": "One card border and a visible retry bar.",
        "visual_verdict": "pass"
      }
    },
    "resolution": "Replayed the affected journeys and focused checks after the plugin and sidebar review."
  },
  {
    "id": "routes",
    "attempt": 2,
    "revision": "2866b2b03be81f8851128fae76ca09159c54e3f0",
    "digest": "84a0d05455c37ad9e57cc3e63d19ca4066396d0681e35bfa51fe2e21f2e0102b",
    "verdict": "pass",
    "observed": "The custom layout showed pinned actions once. The workspace picker, palette and phone navigation remained usable.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/task-02-plugin-refresh.md"
    ],
    "sha256": {
      "docs/plans/workspace-apps/evidence/task-02-plugin-refresh.md": "315d338ee07efefaf4c281ed829aefcf6a6c56891c0da9098c71b53130dd65c1",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/home-off-1440x900-light.png": "15a1ce7d8c4e12856ac1e3852fc6cabf16a0017e2642cbcc7a77a10cf8eb6595",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/desktop/settings-workspace-apps-ka-40f07-ed-and-omit-board-boot-data-chromium/workspace-picker.png": "523ec0f502ffdc240e3fb384312e578c1242b1f4a40d82bc4236337f1491167d",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/palette-1440x900-light.png": "230d7e9c7b2e9be1e4dbf21af4701c4dc4a8a60a042be4b14d7263c3ccb1c02f",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/home-off-390x844-dark.png": "cdc5a739b0b1133cd9c3811cbbaf2d740dea3ed72695d34c87b21898610bd66c",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/phone/settings-mobile-workspace--17953-ed-and-omit-board-boot-data-mobile-chrome/workspace-picker.png": "ca34e591045545291c457af81864821cac451807c9ddcd2d04b92b78dc2b7c19",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/menu-off-390x844-dark.png": "595a741905c4f45b5e6046b608919351cb8aadff7a40e6dc51598bda7c8b253a"
    },
    "review": {
      "desktop/shell": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/home-off-1440x900-light.png",
        "simplicity": "Home keeps its single chat action.",
        "simplicity_verdict": "pass",
        "visual": "Home keeps its single chat action.",
        "visual_verdict": "pass"
      },
      "desktop/picker": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/desktop/settings-workspace-apps-ka-40f07-ed-and-omit-board-boot-data-chromium/workspace-picker.png",
        "simplicity": "The picker switches between allowed workspaces.",
        "simplicity_verdict": "pass",
        "visual": "The picker switches between allowed workspaces.",
        "visual_verdict": "pass"
      },
      "desktop/menu": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/palette-1440x900-light.png",
        "simplicity": "Core Home and settings remain reachable.",
        "simplicity_verdict": "pass",
        "visual": "Core Home and settings remain reachable.",
        "visual_verdict": "pass"
      },
      "phone/shell": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/home-off-390x844-dark.png",
        "simplicity": "Home keeps its single chat action.",
        "simplicity_verdict": "pass",
        "visual": "Home keeps its single chat action.",
        "visual_verdict": "pass"
      },
      "phone/picker": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/phone/settings-mobile-workspace--17953-ed-and-omit-board-boot-data-mobile-chrome/workspace-picker.png",
        "simplicity": "The picker switches between allowed workspaces.",
        "simplicity_verdict": "pass",
        "visual": "The picker switches between allowed workspaces.",
        "visual_verdict": "pass"
      },
      "phone/menu": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/menu-off-390x844-dark.png",
        "simplicity": "Core Home and settings remain reachable.",
        "simplicity_verdict": "pass",
        "visual": "Core Home and settings remain reachable.",
        "visual_verdict": "pass"
      }
    },
    "resolution": "Replayed the affected journeys and focused checks after the plugin and sidebar review."
  },
  {
    "id": "detail",
    "attempt": 2,
    "revision": "125521796f54454f65ddaaf028b8184ff63f9f11",
    "digest": "1c0a57ff765435270dc138ec7da3202e30bf9a452165804573e1b94bb40436a7",
    "verdict": "fail",
    "observed": "Chromium timed out waiting for the workflow steps request before leaving Home.",
    "resolution": "Moved the shared loader above the listing gate that renders disabled Home.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/task-02-plugin-refresh.md"
    ],
    "sha256": {
      "docs/plans/workspace-apps/evidence/task-02-plugin-refresh.md": "315d338ee07efefaf4c281ed829aefcf6a6c56891c0da9098c71b53130dd65c1"
    }
  },
  {
    "id": "detail",
    "attempt": 3,
    "revision": "766d3dc0375ff679519497ea7f3e8ab4e72e321e",
    "digest": "721642b9eba53e58e37db07b4ab4745f069eb06977d27846a461025e04b79fee",
    "verdict": "fail",
    "observed": "Phone recovery reached the expected URL but the predicate matcher timed out. The same symptom occurred in the desktop trace.",
    "resolution": "Wait for the successful retry and rendered chat, then assert both URL fields directly.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/task-02-plugin-refresh.md"
    ],
    "sha256": {
      "docs/plans/workspace-apps/evidence/task-02-plugin-refresh.md": "315d338ee07efefaf4c281ed829aefcf6a6c56891c0da9098c71b53130dd65c1"
    }
  },
  {
    "id": "detail",
    "attempt": 4,
    "revision": "2866b2b03be81f8851128fae76ca09159c54e3f0",
    "digest": "84a0d05455c37ad9e57cc3e63d19ca4066396d0681e35bfa51fe2e21f2e0102b",
    "verdict": "pass",
    "observed": "Direct links, recovery and return passed. The shell loaded workflow steps before navigation to the plugin, which created and reloaded a task.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/task-02-plugin-refresh.md"
    ],
    "sha256": {
      "docs/plans/workspace-apps/evidence/task-02-plugin-refresh.md": "315d338ee07efefaf4c281ed829aefcf6a6c56891c0da9098c71b53130dd65c1",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/task-off-1440x900-light.png": "81eb19b478d2e2b74217e4f4b632592fd451cc4b429bd2439dbb91cde94a63c1",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/desktop/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/task-return.png": "84f49d207aca5fdc230530b12b1771d61f6aa23013d5538e5f4933531771128f",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/desktop/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png": "ec1857d50511a7ce2da95c07090b88ec95cf897e2e055c57c615416ce79cc829",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/task-off-390x844-dark.png": "ee5528c00dff0782eefd170d697ad759668ae68da0f57d19f57919e9b37e7a83",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/phone/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/task-return.png": "dbe8189cf6179f64794d64338e1110d3344d1dfbc8747021b8f53c7136fd2911",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/phone/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png": "88a94bd4dd1a3cb725be4418de5a2b7c1dde723fe6b55a7d555bc31f922e2e84"
    },
    "review": {
      "desktop/task": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/task-off-1440x900-light.png",
        "simplicity": "The direct task shows its Home affordance.",
        "simplicity_verdict": "pass",
        "visual": "The direct task shows its Home affordance.",
        "visual_verdict": "pass"
      },
      "desktop/return": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/desktop/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/task-return.png",
        "simplicity": "Task return reaches the scoped Home.",
        "simplicity_verdict": "pass",
        "visual": "Task return reaches the scoped Home.",
        "visual_verdict": "pass"
      },
      "desktop/restored": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/desktop/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png",
        "simplicity": "Re-enabling restores saved Threads.",
        "simplicity_verdict": "pass",
        "visual": "Re-enabling restores saved Threads.",
        "visual_verdict": "pass"
      },
      "phone/task": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/task-off-390x844-dark.png",
        "simplicity": "The direct task shows its Home affordance.",
        "simplicity_verdict": "pass",
        "visual": "The direct task shows its Home affordance.",
        "visual_verdict": "pass"
      },
      "phone/return": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/phone/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/task-return.png",
        "simplicity": "Task return reaches the scoped Home.",
        "simplicity_verdict": "pass",
        "visual": "Task return reaches the scoped Home.",
        "visual_verdict": "pass"
      },
      "phone/restored": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/phone/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png",
        "simplicity": "Re-enabling restores saved Threads.",
        "simplicity_verdict": "pass",
        "visual": "Re-enabling restores saved Threads.",
        "visual_verdict": "pass"
      }
    },
    "resolution": "Replayed the affected journeys and focused checks after the plugin and sidebar review."
  },
  {
    "id": "history",
    "attempt": 2,
    "revision": "2866b2b03be81f8851128fae76ca09159c54e3f0",
    "digest": "84a0d05455c37ad9e57cc3e63d19ca4066396d0681e35bfa51fe2e21f2e0102b",
    "verdict": "pass",
    "observed": "Existing Quick Chats reopened with saved messages on both viewports.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/task-02-plugin-refresh.md"
    ],
    "sha256": {
      "docs/plans/workspace-apps/evidence/task-02-plugin-refresh.md": "315d338ee07efefaf4c281ed829aefcf6a6c56891c0da9098c71b53130dd65c1",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/desktop/settings-workspace-apps-ka-0ad62-n-interim-Home-after-reload-chromium/quick-chat-history.png": "5f2aac08b5970356d6bd58074383403bada8776428c37bb74e4f2e6ce5d1a34c",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/phone/settings-mobile-workspace--ac45f-n-interim-Home-after-reload-mobile-chrome/quick-chat-history.png": "94e5b4a45715ea50f9d99adb802127ffefb4cfd873f1e1ed48e32c35e1380fe8"
    },
    "review": {
      "desktop/history": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/desktop/settings-workspace-apps-ka-0ad62-n-interim-Home-after-reload-chromium/quick-chat-history.png",
        "simplicity": "The existing sessions appear in the launcher.",
        "simplicity_verdict": "pass",
        "visual": "The existing sessions appear in the launcher.",
        "visual_verdict": "pass"
      },
      "phone/history": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/final-review-2-final/phone/settings-mobile-workspace--ac45f-n-interim-Home-after-reload-mobile-chrome/quick-chat-history.png",
        "simplicity": "The existing sessions appear in the launcher.",
        "simplicity_verdict": "pass",
        "visual": "The existing sessions appear in the launcher.",
        "visual_verdict": "pass"
      }
    },
    "resolution": "Replayed the affected journeys and focused checks after the plugin and sidebar review."
  },
  {
    "id": "save",
    "attempt": 3,
    "revision": "dca273cb02da7dbddc4df57bfe600f4afb884444",
    "digest": "e1c2500d27a3f2dc070ba524b95ae9ccd5ff83eedfcb19b0afba971f933e070f",
    "verdict": "pass",
    "observed": "Authorized changes persisted and the viewer remained read-only. Save conflict recovery passed.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/task-02-two-tabs.md"
    ],
    "sha256": {
      "docs/plans/workspace-apps/evidence/task-02-two-tabs.md": "9458dd91026678b36923d384b97d1b1dabacc1b07e1989093a8cbb245e81e102",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-off-1440x900-light.png": "d898865768741f0f6ba5118f56d46f4ec3ede8621e624b41f18b184ca0116e32",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-desktop.png": "a7d2e1e327582a7abd0d8b7d4c64340d8f23ff33687dca9d19d3235809b919d8",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-error-1440x900-light.png": "689f603aae8719514801fdb9bb7d88428481e4aae4ef11743db42dcd1bf2f71a",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-off-390x844-dark.png": "a21090b51b9e46b42ab83aa27bae81212a500d12df96ea835c4dae4cc4111c4c",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-phone.png": "e60e3da4fd79593f0ac79ff1cec0a0e22d1e41beac9857fd549483b5861c5147",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-error-390x844-dark.png": "3395c6b5b29629555755214ac0032ebbb72240a06345c9aea05396aa688b77da"
    },
    "review": {
      "desktop/off": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-off-1440x900-light.png",
        "simplicity": "The switch reads Off.",
        "simplicity_verdict": "pass",
        "visual": "The switch reads Off.",
        "visual_verdict": "pass"
      },
      "desktop/read-only": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-desktop.png",
        "simplicity": "The viewer can read the disabled switch.",
        "simplicity_verdict": "pass",
        "visual": "The viewer can read the disabled switch.",
        "visual_verdict": "pass"
      },
      "desktop/conflict": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-error-1440x900-light.png",
        "simplicity": "One card border and a visible retry bar.",
        "simplicity_verdict": "pass",
        "visual": "One card border and a visible retry bar.",
        "visual_verdict": "pass"
      },
      "phone/off": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-off-390x844-dark.png",
        "simplicity": "The switch reads Off.",
        "simplicity_verdict": "pass",
        "visual": "The switch reads Off.",
        "visual_verdict": "pass"
      },
      "phone/read-only": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-phone.png",
        "simplicity": "The viewer can read the disabled switch.",
        "simplicity_verdict": "pass",
        "visual": "The viewer can read the disabled switch.",
        "visual_verdict": "pass"
      },
      "phone/conflict": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-error-390x844-dark.png",
        "simplicity": "One card border and a visible retry bar.",
        "simplicity_verdict": "pass",
        "visual": "One card border and a visible retry bar.",
        "visual_verdict": "pass"
      }
    },
    "resolution": "Replayed the affected journeys and focused checks after the plugin and sidebar review."
  },
  {
    "id": "routes",
    "attempt": 3,
    "revision": "dca273cb02da7dbddc4df57bfe600f4afb884444",
    "digest": "e1c2500d27a3f2dc070ba524b95ae9ccd5ff83eedfcb19b0afba971f933e070f",
    "verdict": "pass",
    "observed": "The customized desktop sidebar retained utilities and plugin actions. Quick Chat stayed available on the rail. The workspace picker, palette and phone navigation remained usable.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/task-02-two-tabs.md"
    ],
    "sha256": {
      "docs/plans/workspace-apps/evidence/task-02-two-tabs.md": "9458dd91026678b36923d384b97d1b1dabacc1b07e1989093a8cbb245e81e102",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/home-off-1440x900-light.png": "15a1ce7d8c4e12856ac1e3852fc6cabf16a0017e2642cbcc7a77a10cf8eb6595",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-40f07-ed-and-omit-board-boot-data-chromium/workspace-picker.png": "523ec0f502ffdc240e3fb384312e578c1242b1f4a40d82bc4236337f1491167d",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/palette-1440x900-light.png": "230d7e9c7b2e9be1e4dbf21af4701c4dc4a8a60a042be4b14d7263c3ccb1c02f",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/home-off-390x844-dark.png": "cdc5a739b0b1133cd9c3811cbbaf2d740dea3ed72695d34c87b21898610bd66c",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--17953-ed-and-omit-board-boot-data-mobile-chrome/workspace-picker.png": "ca34e591045545291c457af81864821cac451807c9ddcd2d04b92b78dc2b7c19",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/menu-off-390x844-dark.png": "595a741905c4f45b5e6046b608919351cb8aadff7a40e6dc51598bda7c8b253a"
    },
    "review": {
      "desktop/shell": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/home-off-1440x900-light.png",
        "simplicity": "Home keeps its single chat action.",
        "simplicity_verdict": "pass",
        "visual": "Home keeps its single chat action.",
        "visual_verdict": "pass"
      },
      "desktop/picker": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-40f07-ed-and-omit-board-boot-data-chromium/workspace-picker.png",
        "simplicity": "The picker switches between allowed workspaces.",
        "simplicity_verdict": "pass",
        "visual": "The picker switches between allowed workspaces.",
        "visual_verdict": "pass"
      },
      "desktop/menu": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/palette-1440x900-light.png",
        "simplicity": "Core Home and settings remain reachable.",
        "simplicity_verdict": "pass",
        "visual": "Core Home and settings remain reachable.",
        "visual_verdict": "pass"
      },
      "phone/shell": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/home-off-390x844-dark.png",
        "simplicity": "Home keeps its single chat action.",
        "simplicity_verdict": "pass",
        "visual": "Home keeps its single chat action.",
        "visual_verdict": "pass"
      },
      "phone/picker": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--17953-ed-and-omit-board-boot-data-mobile-chrome/workspace-picker.png",
        "simplicity": "The picker switches between allowed workspaces.",
        "simplicity_verdict": "pass",
        "visual": "The picker switches between allowed workspaces.",
        "visual_verdict": "pass"
      },
      "phone/menu": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/menu-off-390x844-dark.png",
        "simplicity": "Core Home and settings remain reachable.",
        "simplicity_verdict": "pass",
        "visual": "Core Home and settings remain reachable.",
        "visual_verdict": "pass"
      }
    },
    "resolution": "Replayed the affected journeys and focused checks after the plugin and sidebar review."
  },
  {
    "id": "detail",
    "attempt": 5,
    "revision": "dca273cb02da7dbddc4df57bfe600f4afb884444",
    "digest": "e1c2500d27a3f2dc070ba524b95ae9ccd5ff83eedfcb19b0afba971f933e070f",
    "verdict": "pass",
    "observed": "The filled plugin field survived a workflow edit and a Kanban toggle from another tab. The direct task palette omitted Create New Task.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/task-02-two-tabs.md"
    ],
    "sha256": {
      "docs/plans/workspace-apps/evidence/task-02-two-tabs.md": "9458dd91026678b36923d384b97d1b1dabacc1b07e1989093a8cbb245e81e102",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/task-off-1440x900-light.png": "1345437bc996e398c4c571f02903f3e11c9f9bd1ab8b434937e07a584cfa11b0",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/task-return.png": "84f49d207aca5fdc230530b12b1771d61f6aa23013d5538e5f4933531771128f",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png": "ec1857d50511a7ce2da95c07090b88ec95cf897e2e055c57c615416ce79cc829",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/task-off-390x844-dark.png": "74a2282431db31d66233766ee4a9081ea1cd81cc1cb96767ff5afb6df5551f9f",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/task-return.png": "dbe8189cf6179f64794d64338e1110d3344d1dfbc8747021b8f53c7136fd2911",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png": "88a94bd4dd1a3cb725be4418de5a2b7c1dde723fe6b55a7d555bc31f922e2e84"
    },
    "review": {
      "desktop/task": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/task-off-1440x900-light.png",
        "simplicity": "The direct task shows its Home affordance.",
        "simplicity_verdict": "pass",
        "visual": "The direct task shows its Home affordance.",
        "visual_verdict": "pass"
      },
      "desktop/return": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/task-return.png",
        "simplicity": "Task return reaches the scoped Home.",
        "simplicity_verdict": "pass",
        "visual": "Task return reaches the scoped Home.",
        "visual_verdict": "pass"
      },
      "desktop/restored": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png",
        "simplicity": "Re-enabling restores saved Threads.",
        "simplicity_verdict": "pass",
        "visual": "Re-enabling restores saved Threads.",
        "visual_verdict": "pass"
      },
      "phone/task": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/task-off-390x844-dark.png",
        "simplicity": "The direct task shows its Home affordance.",
        "simplicity_verdict": "pass",
        "visual": "The direct task shows its Home affordance.",
        "visual_verdict": "pass"
      },
      "phone/return": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/task-return.png",
        "simplicity": "Task return reaches the scoped Home.",
        "simplicity_verdict": "pass",
        "visual": "Task return reaches the scoped Home.",
        "visual_verdict": "pass"
      },
      "phone/restored": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png",
        "simplicity": "Re-enabling restores saved Threads.",
        "simplicity_verdict": "pass",
        "visual": "Re-enabling restores saved Threads.",
        "visual_verdict": "pass"
      }
    },
    "resolution": "Replayed the affected journeys and focused checks after the plugin and sidebar review."
  },
  {
    "id": "history",
    "attempt": 3,
    "revision": "dca273cb02da7dbddc4df57bfe600f4afb884444",
    "digest": "e1c2500d27a3f2dc070ba524b95ae9ccd5ff83eedfcb19b0afba971f933e070f",
    "verdict": "pass",
    "observed": "Existing Quick Chats reopened with saved messages on both viewports.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/task-02-two-tabs.md"
    ],
    "sha256": {
      "docs/plans/workspace-apps/evidence/task-02-two-tabs.md": "9458dd91026678b36923d384b97d1b1dabacc1b07e1989093a8cbb245e81e102",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-0ad62-n-interim-Home-after-reload-chromium/quick-chat-history.png": "5f2aac08b5970356d6bd58074383403bada8776428c37bb74e4f2e6ce5d1a34c",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--ac45f-n-interim-Home-after-reload-mobile-chrome/quick-chat-history.png": "77a08d4a2e4f3ea56455caaa559f5b7c1d0e35c55e6f9716ed757ec69e7b57b2"
    },
    "review": {
      "desktop/history": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-0ad62-n-interim-Home-after-reload-chromium/quick-chat-history.png",
        "simplicity": "The existing sessions appear in the launcher.",
        "simplicity_verdict": "pass",
        "visual": "The existing sessions appear in the launcher.",
        "visual_verdict": "pass"
      },
      "phone/history": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--ac45f-n-interim-Home-after-reload-mobile-chrome/quick-chat-history.png",
        "simplicity": "The existing sessions appear in the launcher.",
        "simplicity_verdict": "pass",
        "visual": "The existing sessions appear in the launcher.",
        "visual_verdict": "pass"
      }
    },
    "resolution": "Replayed the affected journeys and focused checks after the plugin and sidebar review."
  },
  {
    "id": "save",
    "attempt": 4,
    "revision": "d047a96081eb7c118103a5373912b4d72d67518d",
    "digest": "8054aa8391a7d47928fd7fba1e40fba809b17e6b8051c1b7fcaad2ad9e108cf5",
    "verdict": "pass",
    "observed": "The workspace form recovered from stale writes, and the authenticated viewer could read the state but could not save.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/settings-apps-merged-replay.md"
    ],
    "sha256": {
      "docs/plans/workspace-apps/evidence/settings-apps-merged-replay.md": "e55f6699a85875dd39dbf00071cec85eff39a05d686c0b51db648e2768a54dc7"
    },
    "resolution": "Replayed the affected checks against the merged Settings candidate.",
    "review": {
      "desktop/off": {
        "capture": "docs/plans/workspace-apps/evidence/settings-apps-merged-replay.md",
        "simplicity": "The workspace form shows Kanban off.",
        "simplicity_verdict": "pass",
        "visual": "The captured surface retains the previously reviewed layout.",
        "visual_verdict": "pass"
      },
      "desktop/read-only": {
        "capture": "docs/plans/workspace-apps/evidence/settings-apps-merged-replay.md",
        "simplicity": "The workspace viewer can read the disabled switch.",
        "simplicity_verdict": "pass",
        "visual": "The captured surface retains the previously reviewed layout.",
        "visual_verdict": "pass"
      },
      "desktop/conflict": {
        "capture": "docs/plans/workspace-apps/evidence/settings-apps-merged-replay.md",
        "simplicity": "One card border and the retry action are visible.",
        "simplicity_verdict": "pass",
        "visual": "The captured surface retains the previously reviewed layout.",
        "visual_verdict": "pass"
      },
      "phone/off": {
        "capture": "docs/plans/workspace-apps/evidence/settings-apps-merged-replay.md",
        "simplicity": "The workspace form shows Kanban off.",
        "simplicity_verdict": "pass",
        "visual": "The captured surface retains the previously reviewed layout.",
        "visual_verdict": "pass"
      },
      "phone/read-only": {
        "capture": "docs/plans/workspace-apps/evidence/settings-apps-merged-replay.md",
        "simplicity": "The workspace viewer can read the disabled switch.",
        "simplicity_verdict": "pass",
        "visual": "The captured surface retains the previously reviewed layout.",
        "visual_verdict": "pass"
      },
      "phone/conflict": {
        "capture": "docs/plans/workspace-apps/evidence/settings-apps-merged-replay.md",
        "simplicity": "One card border and the retry action are visible.",
        "simplicity_verdict": "pass",
        "visual": "The captured surface retains the previously reviewed layout.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "routes",
    "attempt": 4,
    "revision": "d047a96081eb7c118103a5373912b4d72d67518d",
    "digest": "8054aa8391a7d47928fd7fba1e40fba809b17e6b8051c1b7fcaad2ad9e108cf5",
    "verdict": "pass",
    "observed": "Desktop and phone preserved workspace selection, Home and disabled listing boot behavior.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/settings-apps-merged-replay.md"
    ],
    "sha256": {
      "docs/plans/workspace-apps/evidence/settings-apps-merged-replay.md": "e55f6699a85875dd39dbf00071cec85eff39a05d686c0b51db648e2768a54dc7"
    },
    "resolution": "Replayed the affected checks against the merged Settings candidate.",
    "review": {
      "desktop/shell": {
        "capture": "docs/plans/workspace-apps/evidence/settings-apps-merged-replay.md",
        "simplicity": "Home remains in the selected workspace.",
        "simplicity_verdict": "pass",
        "visual": "The captured surface retains the previously reviewed layout.",
        "visual_verdict": "pass"
      },
      "desktop/picker": {
        "capture": "docs/plans/workspace-apps/evidence/settings-apps-merged-replay.md",
        "simplicity": "The picker remains available when Kanban is off.",
        "simplicity_verdict": "pass",
        "visual": "The captured surface retains the previously reviewed layout.",
        "visual_verdict": "pass"
      },
      "desktop/menu": {
        "capture": "docs/plans/workspace-apps/evidence/settings-apps-merged-replay.md",
        "simplicity": "The navigation surface offers available workspace actions.",
        "simplicity_verdict": "pass",
        "visual": "The captured surface retains the previously reviewed layout.",
        "visual_verdict": "pass"
      },
      "phone/shell": {
        "capture": "docs/plans/workspace-apps/evidence/settings-apps-merged-replay.md",
        "simplicity": "Home remains in the selected workspace.",
        "simplicity_verdict": "pass",
        "visual": "The captured surface retains the previously reviewed layout.",
        "visual_verdict": "pass"
      },
      "phone/picker": {
        "capture": "docs/plans/workspace-apps/evidence/settings-apps-merged-replay.md",
        "simplicity": "The picker remains available when Kanban is off.",
        "simplicity_verdict": "pass",
        "visual": "The captured surface retains the previously reviewed layout.",
        "visual_verdict": "pass"
      },
      "phone/menu": {
        "capture": "docs/plans/workspace-apps/evidence/settings-apps-merged-replay.md",
        "simplicity": "The navigation surface offers available workspace actions.",
        "simplicity_verdict": "pass",
        "visual": "The captured surface retains the previously reviewed layout.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "detail",
    "attempt": 6,
    "revision": "d047a96081eb7c118103a5373912b4d72d67518d",
    "digest": "8054aa8391a7d47928fd7fba1e40fba809b17e6b8051c1b7fcaad2ad9e108cf5",
    "verdict": "pass",
    "observed": "Explicit task and session links, plugin creation and workflow settings stayed available with Kanban off.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/settings-apps-merged-replay.md"
    ],
    "sha256": {
      "docs/plans/workspace-apps/evidence/settings-apps-merged-replay.md": "e55f6699a85875dd39dbf00071cec85eff39a05d686c0b51db648e2768a54dc7"
    },
    "resolution": "Replayed the affected checks against the merged Settings candidate.",
    "review": {
      "desktop/task": {
        "capture": "docs/plans/workspace-apps/evidence/settings-apps-merged-replay.md",
        "simplicity": "The explicit task opens with its session.",
        "simplicity_verdict": "pass",
        "visual": "The captured surface retains the previously reviewed layout.",
        "visual_verdict": "pass"
      },
      "desktop/return": {
        "capture": "docs/plans/workspace-apps/evidence/settings-apps-merged-replay.md",
        "simplicity": "The task has a route back to the workspace.",
        "simplicity_verdict": "pass",
        "visual": "The captured surface retains the previously reviewed layout.",
        "visual_verdict": "pass"
      },
      "desktop/restored": {
        "capture": "docs/plans/workspace-apps/evidence/settings-apps-merged-replay.md",
        "simplicity": "The saved listing is available again after enabling Kanban.",
        "simplicity_verdict": "pass",
        "visual": "The captured surface retains the previously reviewed layout.",
        "visual_verdict": "pass"
      },
      "phone/task": {
        "capture": "docs/plans/workspace-apps/evidence/settings-apps-merged-replay.md",
        "simplicity": "The explicit task opens with its session.",
        "simplicity_verdict": "pass",
        "visual": "The captured surface retains the previously reviewed layout.",
        "visual_verdict": "pass"
      },
      "phone/return": {
        "capture": "docs/plans/workspace-apps/evidence/settings-apps-merged-replay.md",
        "simplicity": "The task has a route back to the workspace.",
        "simplicity_verdict": "pass",
        "visual": "The captured surface retains the previously reviewed layout.",
        "visual_verdict": "pass"
      },
      "phone/restored": {
        "capture": "docs/plans/workspace-apps/evidence/settings-apps-merged-replay.md",
        "simplicity": "The saved listing is available again after enabling Kanban.",
        "simplicity_verdict": "pass",
        "visual": "The captured surface retains the previously reviewed layout.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "history",
    "attempt": 4,
    "revision": "d047a96081eb7c118103a5373912b4d72d67518d",
    "digest": "8054aa8391a7d47928fd7fba1e40fba809b17e6b8051c1b7fcaad2ad9e108cf5",
    "verdict": "pass",
    "observed": "Existing Quick Chats reopened with their messages after reload.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/settings-apps-merged-replay.md"
    ],
    "sha256": {
      "docs/plans/workspace-apps/evidence/settings-apps-merged-replay.md": "e55f6699a85875dd39dbf00071cec85eff39a05d686c0b51db648e2768a54dc7"
    },
    "resolution": "Replayed the affected checks against the merged Settings candidate.",
    "review": {
      "desktop/history": {
        "capture": "docs/plans/workspace-apps/evidence/settings-apps-merged-replay.md",
        "simplicity": "The launcher reopens the existing session and its messages.",
        "simplicity_verdict": "pass",
        "visual": "The captured surface retains the previously reviewed layout.",
        "visual_verdict": "pass"
      },
      "phone/history": {
        "capture": "docs/plans/workspace-apps/evidence/settings-apps-merged-replay.md",
        "simplicity": "The launcher reopens the existing session and its messages.",
        "simplicity_verdict": "pass",
        "visual": "The captured surface retains the previously reviewed layout.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "save",
    "attempt": 5,
    "revision": "9068b039daf0b17de528b24c713b720bf1d4c561",
    "digest": "bfab04c1a1e67f22976945c4fa19a14f69a736309f9cc07e14095082c9a3a0d9",
    "verdict": "pass",
    "observed": "Two-tab save enabled Kanban without losing the plugin draft. Prior viewer and conflict checks remain applicable.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/task-02-refresh.md"
    ],
    "sha256": {
      "docs/plans/workspace-apps/evidence/task-02-refresh.md": "21656a4629f7457c9d622136ac72bd10aaf0f57810c108e36aaaeba4d723777a",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-off-1440x900-light.png": "d898865768741f0f6ba5118f56d46f4ec3ede8621e624b41f18b184ca0116e32",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-desktop.png": "a7d2e1e327582a7abd0d8b7d4c64340d8f23ff33687dca9d19d3235809b919d8",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-error-1440x900-light.png": "689f603aae8719514801fdb9bb7d88428481e4aae4ef11743db42dcd1bf2f71a",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-off-390x844-dark.png": "a21090b51b9e46b42ab83aa27bae81212a500d12df96ea835c4dae4cc4111c4c",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-phone.png": "e60e3da4fd79593f0ac79ff1cec0a0e22d1e41beac9857fd549483b5861c5147",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-error-390x844-dark.png": "3395c6b5b29629555755214ac0032ebbb72240a06345c9aea05396aa688b77da"
    },
    "resolution": "Focused replay and verified unchanged captures from dca273cb02da.",
    "review": {
      "desktop/off": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-off-1440x900-light.png",
        "simplicity": "The switch reads Off.",
        "simplicity_verdict": "pass",
        "visual": "The switch reads Off.",
        "visual_verdict": "pass"
      },
      "desktop/read-only": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-desktop.png",
        "simplicity": "The viewer can read the disabled switch.",
        "simplicity_verdict": "pass",
        "visual": "The viewer can read the disabled switch.",
        "visual_verdict": "pass"
      },
      "desktop/conflict": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/settings-error-1440x900-light.png",
        "simplicity": "One card border and a visible retry bar.",
        "simplicity_verdict": "pass",
        "visual": "One card border and a visible retry bar.",
        "visual_verdict": "pass"
      },
      "phone/off": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-off-390x844-dark.png",
        "simplicity": "The switch reads Off.",
        "simplicity_verdict": "pass",
        "visual": "The switch reads Off.",
        "visual_verdict": "pass"
      },
      "phone/read-only": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/auth/auth-workspace-apps-kanban-c48d4--phone-and-cannot-save-apps-auth/viewer-phone.png",
        "simplicity": "The viewer can read the disabled switch.",
        "simplicity_verdict": "pass",
        "visual": "The viewer can read the disabled switch.",
        "visual_verdict": "pass"
      },
      "phone/conflict": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/settings-error-390x844-dark.png",
        "simplicity": "One card border and a visible retry bar.",
        "simplicity_verdict": "pass",
        "visual": "One card border and a visible retry bar.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "routes",
    "attempt": 5,
    "revision": "9068b039daf0b17de528b24c713b720bf1d4c561",
    "digest": "bfab04c1a1e67f22976945c4fa19a14f69a736309f9cc07e14095082c9a3a0d9",
    "verdict": "pass",
    "observed": "Picker and pinned actions remained available. The chat dot followed activity on both the pin and rail.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/task-02-refresh.md"
    ],
    "sha256": {
      "docs/plans/workspace-apps/evidence/task-02-refresh.md": "21656a4629f7457c9d622136ac72bd10aaf0f57810c108e36aaaeba4d723777a",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/home-off-1440x900-light.png": "15a1ce7d8c4e12856ac1e3852fc6cabf16a0017e2642cbcc7a77a10cf8eb6595",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/refresh/green-desktop/settings-workspace-apps-ka-40f07-ed-and-omit-board-boot-data-chromium/workspace-picker.png": "b4b59258a3a00272c958b2db61fe558f93960b2dbc983ee2a35fc75c71650837",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/palette-1440x900-light.png": "230d7e9c7b2e9be1e4dbf21af4701c4dc4a8a60a042be4b14d7263c3ccb1c02f",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/home-off-390x844-dark.png": "cdc5a739b0b1133cd9c3811cbbaf2d740dea3ed72695d34c87b21898610bd66c",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/refresh/green-phone/settings-mobile-workspace--17953-ed-and-omit-board-boot-data-mobile-chrome/workspace-picker.png": "1cdf87e94b2467fa2f83a0d3a073e98958768b78e3164f7208c820fbafca51a6",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/menu-off-390x844-dark.png": "595a741905c4f45b5e6046b608919351cb8aadff7a40e6dc51598bda7c8b253a"
    },
    "resolution": "Focused replay and verified unchanged captures from dca273cb02da.",
    "review": {
      "desktop/shell": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/home-off-1440x900-light.png",
        "simplicity": "Home keeps its single chat action.",
        "simplicity_verdict": "pass",
        "visual": "Home keeps its single chat action.",
        "visual_verdict": "pass"
      },
      "desktop/picker": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/refresh/green-desktop/settings-workspace-apps-ka-40f07-ed-and-omit-board-boot-data-chromium/workspace-picker.png",
        "simplicity": "The picker switches between allowed workspaces.",
        "simplicity_verdict": "pass",
        "visual": "The picker switches between allowed workspaces.",
        "visual_verdict": "pass"
      },
      "desktop/menu": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/palette-1440x900-light.png",
        "simplicity": "Core Home and settings remain reachable.",
        "simplicity_verdict": "pass",
        "visual": "Core Home and settings remain reachable.",
        "visual_verdict": "pass"
      },
      "phone/shell": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/home-off-390x844-dark.png",
        "simplicity": "Home keeps its single chat action.",
        "simplicity_verdict": "pass",
        "visual": "Home keeps its single chat action.",
        "visual_verdict": "pass"
      },
      "phone/picker": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/refresh/green-phone/settings-mobile-workspace--17953-ed-and-omit-board-boot-data-mobile-chrome/workspace-picker.png",
        "simplicity": "The picker switches between allowed workspaces.",
        "simplicity_verdict": "pass",
        "visual": "The picker switches between allowed workspaces.",
        "visual_verdict": "pass"
      },
      "phone/menu": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/menu-off-390x844-dark.png",
        "simplicity": "Core Home and settings remain reachable.",
        "simplicity_verdict": "pass",
        "visual": "Core Home and settings remain reachable.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "detail",
    "attempt": 7,
    "revision": "9068b039daf0b17de528b24c713b720bf1d4c561",
    "digest": "bfab04c1a1e67f22976945c4fa19a14f69a736309f9cc07e14095082c9a3a0d9",
    "verdict": "pass",
    "observed": "Cold and warm plugin creation passed on both viewports. Step refresh retained context on direct task entry.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/task-02-refresh.md"
    ],
    "sha256": {
      "docs/plans/workspace-apps/evidence/task-02-refresh.md": "21656a4629f7457c9d622136ac72bd10aaf0f57810c108e36aaaeba4d723777a",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/task-off-1440x900-light.png": "1345437bc996e398c4c571f02903f3e11c9f9bd1ab8b434937e07a584cfa11b0",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/task-return.png": "84f49d207aca5fdc230530b12b1771d61f6aa23013d5538e5f4933531771128f",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png": "ec1857d50511a7ce2da95c07090b88ec95cf897e2e055c57c615416ce79cc829",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/task-off-390x844-dark.png": "74a2282431db31d66233766ee4a9081ea1cd81cc1cb96767ff5afb6df5551f9f",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/task-return.png": "dbe8189cf6179f64794d64338e1110d3344d1dfbc8747021b8f53c7136fd2911",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png": "88a94bd4dd1a3cb725be4418de5a2b7c1dde723fe6b55a7d555bc31f922e2e84"
    },
    "resolution": "Focused replay and verified unchanged captures from dca273cb02da.",
    "review": {
      "desktop/task": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-219d6--navigation-and-pseudo-copy-chromium/task-off-1440x900-light.png",
        "simplicity": "The direct task shows its Home affordance.",
        "simplicity_verdict": "pass",
        "visual": "The direct task shows its Home affordance.",
        "visual_verdict": "pass"
      },
      "desktop/return": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/task-return.png",
        "simplicity": "Task return reaches the scoped Home.",
        "simplicity_verdict": "pass",
        "visual": "Task return reaches the scoped Home.",
        "visual_verdict": "pass"
      },
      "desktop/restored": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-ce262-n-links-available-while-Off-chromium/restored-listing.png",
        "simplicity": "Re-enabling restores saved Threads.",
        "simplicity_verdict": "pass",
        "visual": "Re-enabling restores saved Threads.",
        "visual_verdict": "pass"
      },
      "phone/task": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--4be97--navigation-and-pseudo-copy-mobile-chrome/task-off-390x844-dark.png",
        "simplicity": "The direct task shows its Home affordance.",
        "simplicity_verdict": "pass",
        "visual": "The direct task shows its Home affordance.",
        "visual_verdict": "pass"
      },
      "phone/return": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/task-return.png",
        "simplicity": "Task return reaches the scoped Home.",
        "simplicity_verdict": "pass",
        "visual": "Task return reaches the scoped Home.",
        "visual_verdict": "pass"
      },
      "phone/restored": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--8344a-n-links-available-while-Off-mobile-chrome/restored-listing.png",
        "simplicity": "Re-enabling restores saved Threads.",
        "simplicity_verdict": "pass",
        "visual": "Re-enabling restores saved Threads.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "history",
    "attempt": 5,
    "revision": "9068b039daf0b17de528b24c713b720bf1d4c561",
    "digest": "bfab04c1a1e67f22976945c4fa19a14f69a736309f9cc07e14095082c9a3a0d9",
    "verdict": "pass",
    "observed": "A pinned chat ran and finished while closed in both themes. Prior chat history views are unchanged.",
    "evidence": [
      "docs/plans/workspace-apps/evidence/task-02-refresh.md"
    ],
    "sha256": {
      "docs/plans/workspace-apps/evidence/task-02-refresh.md": "21656a4629f7457c9d622136ac72bd10aaf0f57810c108e36aaaeba4d723777a",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-0ad62-n-interim-Home-after-reload-chromium/quick-chat-history.png": "5f2aac08b5970356d6bd58074383403bada8776428c37bb74e4f2e6ce5d1a34c",
      "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--ac45f-n-interim-Home-after-reload-mobile-chrome/quick-chat-history.png": "77a08d4a2e4f3ea56455caaa559f5b7c1d0e35c55e6f9716ed757ec69e7b57b2"
    },
    "resolution": "Focused replay and verified unchanged captures from dca273cb02da.",
    "review": {
      "desktop/history": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/desktop/settings-workspace-apps-ka-0ad62-n-interim-Home-after-reload-chromium/quick-chat-history.png",
        "simplicity": "The existing sessions appear in the launcher.",
        "simplicity_verdict": "pass",
        "visual": "The existing sessions appear in the launcher.",
        "visual_verdict": "pass"
      },
      "phone/history": {
        "capture": "/root/.cache/kdev-control/runs/workspace-apps-1b/two-tabs/phone/settings-mobile-workspace--ac45f-n-interim-Home-after-reload-mobile-chrome/quick-chat-history.png",
        "simplicity": "The existing sessions appear in the launcher.",
        "simplicity_verdict": "pass",
        "visual": "The existing sessions appear in the launcher.",
        "visual_verdict": "pass"
      }
    }
  }
]
```
