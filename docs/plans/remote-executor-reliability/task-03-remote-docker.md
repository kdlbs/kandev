---
id: "03-remote-docker"
specification_version: 1
title: "Retain remote Docker journals across replacement"
status: done
wave: 2
depends_on: ["01-replay"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-REMOTE-CONTINUITY-003
acceptance_criteria:
  - AC-PLATFORM-REMOTE-CONTINUITY-003.1
system_design:
  - ../../specs/platform/system-design/remote-executor-continuity.md
---
# Task 03: Retain remote Docker journals across replacement

## Summary

Mount and track a daemon-local journal volume for new owners. Preserve legacy containers and terminal cleanup boundaries.

## In scope

Fake remote daemon with a new volume and a legacy container. Extend executor_docker_journal_reconnect_test.go with TestRemoteContinuityDocker and the scenarios below. Capture the failure before changing behavior.

Use a fake daemon for both unit scenarios. Verify volume identity before remount in executor_remote_docker_recovery.go. Task 08 owns live disposable daemon evidence.

## Out of scope

Automatic workspace migration or local Docker redesign.

## Acceptance

- Only the new owner reopens its volume after replacement. Stop preserves storage. Authorized retirement cleans owned storage once.
- Refuse adoption and empty-volume creation. Leave unrelated volumes and legacy data intact.

## Scenarios

```json
{"version": 1, "inputs": ["apps/backend/internal/agent/runtime/lifecycle/docker_launch.go", "apps/backend/internal/agent/runtime/lifecycle/container.go", "apps/backend/internal/agent/runtime/lifecycle/state_layout.go", "apps/backend/internal/agent/runtime/lifecycle/executor_docker.go", "apps/backend/internal/agent/runtime/lifecycle/executor_docker_journal_reconnect_test.go", "apps/backend/internal/agent/runtime/lifecycle/executor_remote_docker_test.go", "apps/backend/internal/agent/runtime/lifecycle/executor_remote_docker_recovery.go", "apps/backend/internal/agent/runtime/lifecycle/remote_docker_journal.go", "apps/backend/internal/agent/runtime/lifecycle/remote_continuity_docker_test.go", "apps/backend/internal/agent/runtime/lifecycle/executor_remote_docker.go", "apps/backend/internal/agentctl/journal/journal.go", "apps/web/e2e/tests/remote-docker/remote-docker-recovery.spec.ts"], "scenarios": [{"id": "remote-docker-recovery", "ac": ["AC-PLATFORM-REMOTE-CONTINUITY-003.1"], "owner": "03-remote-docker", "setup": "Fake remote daemon with a new volume and a legacy container", "action": "Replace the new container, reconnect the old container, then stop and archive the isolated fixture", "expected": "Only the new owner reopens its volume after replacement. Stop preserves storage. Authorized retirement cleans owned storage once", "check": "executor_docker_journal_reconnect_test.go / TestRemoteContinuityDocker", "surfaces": []}, {"id": "remote-docker-failure", "ac": ["AC-PLATFORM-REMOTE-CONTINUITY-003.1"], "owner": "03-remote-docker", "setup": "Fake remote daemon with a new volume and a legacy container", "action": "Remove the expected volume or substitute a foreign label before recovery", "expected": "Refuse adoption and empty-volume creation. Leave unrelated volumes and legacy data intact", "check": "executor_docker_journal_reconnect_test.go / TestRemoteContinuityDocker", "surfaces": []}]}
```

## Verification

Run from the repository root. Use all scenario IDs as subcases. Confirm the named test actually ran and report any provider simulation separately from live evidence.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/runtime/lifecycle -count=1 -v -run 'TestRemoteContinuityDocker|DockerJournal')
git diff --check
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/docker_launch.go`
- `apps/backend/internal/agent/runtime/lifecycle/container.go`
- `apps/backend/internal/agent/runtime/lifecycle/state_layout.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_docker.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_docker_journal_reconnect_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_remote_docker_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_remote_docker_recovery.go`

## Dependencies

01-replay.

## Risks

A mount can hide existing state. Capture mount identity, owner labels, replay cursor and cleanup inventory.

## Parallelism

`sequential`

## Inputs

[Requirements](../../specs/platform/requirements/remote-executor-continuity.md) · [Design](../../specs/platform/system-design/remote-executor-continuity.md) · [Provider matrix](plan.md#technical-approach). Include new source and test paths in scenario inputs before recording results.

## Results

- Rechecked the focused lifecycle, journal, instance, process and plugin fixture suites after the UI scope correction. The plugin SDK race tests and vet passed. Live host shutdown evidence is specific to Sprites.

- Rechecked the focused recovery tests after merging the updated journal and plugin schema from main. The plugin SDK race tests and vet passed with regenerated bindings. Provider fixtures do not establish unattended reliability.

- The remote Docker deletion trial showed that cleanup checked a task label on a volume created with an environment label. The fixture now builds cleanup metadata through the launch path. The lifecycle suite verified environment ownership and preservation of foreign volumes.

- Reproduced three Docker sibling launch failures on a local daemon. The new request test failed before the correction and passed afterward, alongside the fake remote daemon checks. A new session can initialize its own journal while reconnects still require retained state.

- The Docker distinct-session regression initially reported a corrupt journal because two filenames shared a marker. The isolated Docker reconnect and remote volume cases passed with the marker keyed by journal path.


- Implemented daemon-local retained journal volume selection, label/volume identity checks, mount verification, recovery and terminal cleanup in `remote_docker_journal.go`, `docker_launch.go`, `container.go`, `executor_docker.go`, `executor_remote_docker.go`, and `executor_remote_docker_recovery.go`.
- Scenario verification: `TestRemoteContinuityDocker` passed both subcases (`remote-docker-recovery`, `remote-docker-failure`). The fake daemon covered volume reuse after container replacement, refusal of a missing expected volume or foreign label, preservation during stop, and single authorized cleanup.
- Regression verification: focused lifecycle Docker recovery/reconnect tests passed. Replacement now requires confirmed absence from a successful inspect; transient daemon 500, inspect timeout/cancellation, missing container reference, existing container and pinned-state ambiguous inspect all refuse replacement and retain the guard/journal. Genuine 404 absence remains the only allowed replacement.
- Evidence boundary: the daemon is simulated. A live disposable Docker endpoint and controller shutdown are blocked in Task 08 and are not claimed as passed.

```json
[{"id":"remote-docker-recovery","attempt":1,"revision":"pluginsdk/v0.9.0-25-gbe4b7e352d4f-dirty","digest":"817748ff2f016756cf3a185306c80d149be36896c0c23389a98616b5242c2ab5","observed":"Fake daemon passed remote-docker-recovery: only new owner reopened verified volume after replacement, stop preserved storage, authorized cleanup ran once.","evidence":["apps/backend/internal/agent/runtime/lifecycle/executor_docker_journal_reconnect_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_docker_journal.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/executor_docker_journal_reconnect_test.go":"5cb90f98908e161584575422e99f13123ae4ddc8ba7514fdc7de43884831921f","apps/backend/internal/agent/runtime/lifecycle/remote_docker_journal.go":"0b089be9bebed393c44af002a7509a2f264fc77f8eb421879334d9ffafb6cdf2"},"verdict":"pass"},{"id":"remote-docker-failure","attempt":1,"revision":"pluginsdk/v0.9.0-25-gbe4b7e352d4f-dirty","digest":"817748ff2f016756cf3a185306c80d149be36896c0c23389a98616b5242c2ab5","observed":"Fake daemon passed remote-docker-failure: missing expected volume or foreign label refused adoption and empty-volume creation; unrelated/legacy data preserved.","evidence":["apps/backend/internal/agent/runtime/lifecycle/executor_docker_journal_reconnect_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_remote_docker_recovery.go","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_docker_test.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/executor_docker_journal_reconnect_test.go":"5cb90f98908e161584575422e99f13123ae4ddc8ba7514fdc7de43884831921f","apps/backend/internal/agent/runtime/lifecycle/executor_remote_docker_recovery.go":"e00d5ac5736ccdb6aeb498e99e3cd8c89fc3cdfbd3a3de28f7ac46c5d5d71bcb","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_docker_test.go":"3ef8cbb5c281bbcde100cb1aa123441ad0459882d3701588905ba4f25b255248"},"verdict":"pass"},{"id":"remote-docker-recovery","attempt":2,"revision":"4f85385aceea-dirty","digest":"ddaf1cf19be1b87d650fa32ff66f3e2df4f99043bc3ac10ed7d320b09bab90a9","observed":"Fake daemon passed remote-docker-recovery: only new owner reopened verified volume after replacement, stop preserved storage, authorized cleanup ran once.","evidence":["apps/backend/internal/agent/runtime/lifecycle/executor_docker_journal_reconnect_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_docker_journal.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/executor_docker_journal_reconnect_test.go":"5cb90f98908e161584575422e99f13123ae4ddc8ba7514fdc7de43884831921f","apps/backend/internal/agent/runtime/lifecycle/remote_docker_journal.go":"0b089be9bebed393c44af002a7509a2f264fc77f8eb421879334d9ffafb6cdf2"},"verdict":"pass","resolution":"Repeated the affected checks after the journal ownership and adapter corrections."},{"id":"remote-docker-failure","attempt":2,"revision":"4f85385aceea-dirty","digest":"ddaf1cf19be1b87d650fa32ff66f3e2df4f99043bc3ac10ed7d320b09bab90a9","observed":"Fake daemon passed remote-docker-failure: missing expected volume or foreign label refused adoption and empty-volume creation; unrelated/legacy data preserved.","evidence":["apps/backend/internal/agent/runtime/lifecycle/executor_docker_journal_reconnect_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_remote_docker_recovery.go","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_docker_test.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/executor_docker_journal_reconnect_test.go":"5cb90f98908e161584575422e99f13123ae4ddc8ba7514fdc7de43884831921f","apps/backend/internal/agent/runtime/lifecycle/executor_remote_docker_recovery.go":"e00d5ac5736ccdb6aeb498e99e3cd8c89fc3cdfbd3a3de28f7ac46c5d5d71bcb","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_docker_test.go":"3ef8cbb5c281bbcde100cb1aa123441ad0459882d3701588905ba4f25b255248"},"verdict":"pass","resolution":"Repeated the affected checks after the journal ownership and adapter corrections."},{"id":"remote-docker-recovery","attempt":3,"revision":"4a926a262d8b-dirty","digest":"9915e18c252909bf17b6eb5d838c616b9c258a1919b2a0e77b5f60c5d680f00e","observed":"Fake daemon passed remote-docker-recovery: only new owner reopened verified volume after replacement, stop preserved storage, authorized cleanup ran once.","evidence":["apps/backend/internal/agent/runtime/lifecycle/executor_docker_journal_reconnect_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_docker_journal.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/executor_docker_journal_reconnect_test.go":"5cb90f98908e161584575422e99f13123ae4ddc8ba7514fdc7de43884831921f","apps/backend/internal/agent/runtime/lifecycle/remote_docker_journal.go":"0b089be9bebed393c44af002a7509a2f264fc77f8eb421879334d9ffafb6cdf2"},"verdict":"pass","resolution":"Repeated the affected checks after the journal ownership and adapter corrections."},{"id":"remote-docker-failure","attempt":3,"revision":"4a926a262d8b-dirty","digest":"9915e18c252909bf17b6eb5d838c616b9c258a1919b2a0e77b5f60c5d680f00e","observed":"Fake daemon passed remote-docker-failure: missing expected volume or foreign label refused adoption and empty-volume creation; unrelated/legacy data preserved.","evidence":["apps/backend/internal/agent/runtime/lifecycle/executor_docker_journal_reconnect_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_remote_docker_recovery.go","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_docker_test.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/executor_docker_journal_reconnect_test.go":"5cb90f98908e161584575422e99f13123ae4ddc8ba7514fdc7de43884831921f","apps/backend/internal/agent/runtime/lifecycle/executor_remote_docker_recovery.go":"e00d5ac5736ccdb6aeb498e99e3cd8c89fc3cdfbd3a3de28f7ac46c5d5d71bcb","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_docker_test.go":"eabe49789e74d086b08348f5146b537daf50f07ba9a9ceae6aba8c7c55b6b9d6"},"verdict":"pass","resolution":"Repeated the affected checks after the journal ownership and adapter corrections."},{"id":"remote-docker-recovery","attempt":4,"revision":"e4e28697d0c7-dirty","digest":"53614554add6837d6a309e440e81a5635f2ff9551ab38387a864e4457a52130d","observed":"Fake daemon passed remote-docker-recovery: only new owner reopened verified volume after replacement, stop preserved storage, authorized cleanup ran once.","evidence":["apps/backend/internal/agent/runtime/lifecycle/executor_docker_journal_reconnect_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_docker_journal.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/executor_docker_journal_reconnect_test.go":"5cb90f98908e161584575422e99f13123ae4ddc8ba7514fdc7de43884831921f","apps/backend/internal/agent/runtime/lifecycle/remote_docker_journal.go":"f42e17afaa4558d2a47ed05e1edab860d4cef16ecfa1a2818566b592f2939d08"},"verdict":"pass","resolution":"Repeated the affected checks after the journal ownership and adapter corrections."},{"id":"remote-docker-failure","attempt":4,"revision":"e4e28697d0c7-dirty","digest":"53614554add6837d6a309e440e81a5635f2ff9551ab38387a864e4457a52130d","observed":"Fake daemon passed remote-docker-failure: missing expected volume or foreign label refused adoption and empty-volume creation; unrelated/legacy data preserved.","evidence":["apps/backend/internal/agent/runtime/lifecycle/executor_docker_journal_reconnect_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_remote_docker_recovery.go","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_docker_test.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/executor_docker_journal_reconnect_test.go":"5cb90f98908e161584575422e99f13123ae4ddc8ba7514fdc7de43884831921f","apps/backend/internal/agent/runtime/lifecycle/executor_remote_docker_recovery.go":"e00d5ac5736ccdb6aeb498e99e3cd8c89fc3cdfbd3a3de28f7ac46c5d5d71bcb","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_docker_test.go":"8857f010b8e9fdb330b701f8e2e47bf24bfc347810056ca7c0167247b6bd7b30"},"verdict":"pass","resolution":"Repeated the affected checks after the journal ownership and adapter corrections."},{"id":"remote-docker-recovery","attempt":5,"revision":"bdcff2793096-dirty","digest":"b77e915d71304e2b9cee7b921f6239b1f84ad79e3857c2484532cd1ebdcef7e2","observed":"Fake daemon passed remote-docker-recovery: only new owner reopened verified volume after replacement, stop preserved storage, authorized cleanup ran once.","evidence":["apps/backend/internal/agent/runtime/lifecycle/executor_docker_journal_reconnect_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_docker_journal.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/executor_docker_journal_reconnect_test.go":"5cb90f98908e161584575422e99f13123ae4ddc8ba7514fdc7de43884831921f","apps/backend/internal/agent/runtime/lifecycle/remote_docker_journal.go":"f42e17afaa4558d2a47ed05e1edab860d4cef16ecfa1a2818566b592f2939d08"},"verdict":"pass","resolution":"Repeated the focused recovery checks with the merged journal and regenerated plugin bindings."},{"id":"remote-docker-failure","attempt":5,"revision":"bdcff2793096-dirty","digest":"b77e915d71304e2b9cee7b921f6239b1f84ad79e3857c2484532cd1ebdcef7e2","observed":"Fake daemon passed remote-docker-failure: missing expected volume or foreign label refused adoption and empty-volume creation; unrelated/legacy data preserved.","evidence":["apps/backend/internal/agent/runtime/lifecycle/executor_docker_journal_reconnect_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_remote_docker_recovery.go","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_docker_test.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/executor_docker_journal_reconnect_test.go":"5cb90f98908e161584575422e99f13123ae4ddc8ba7514fdc7de43884831921f","apps/backend/internal/agent/runtime/lifecycle/executor_remote_docker_recovery.go":"e00d5ac5736ccdb6aeb498e99e3cd8c89fc3cdfbd3a3de28f7ac46c5d5d71bcb","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_docker_test.go":"8857f010b8e9fdb330b701f8e2e47bf24bfc347810056ca7c0167247b6bd7b30"},"verdict":"pass","resolution":"Repeated the focused recovery checks with the merged journal and regenerated plugin bindings."},{"id":"remote-docker-recovery","attempt":6,"revision":"1ae6de9da03b-dirty","digest":"959efdf49666d8f4a90c6b219706ecf0b64ef17fbbdc8901a53e69143a1a2491","observed":"Fake daemon passed remote-docker-recovery: only new owner reopened verified volume after replacement, stop preserved storage, authorized cleanup ran once.","evidence":["apps/backend/internal/agent/runtime/lifecycle/executor_docker_journal_reconnect_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_docker_journal.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/executor_docker_journal_reconnect_test.go":"5cb90f98908e161584575422e99f13123ae4ddc8ba7514fdc7de43884831921f","apps/backend/internal/agent/runtime/lifecycle/remote_docker_journal.go":"f42e17afaa4558d2a47ed05e1edab860d4cef16ecfa1a2818566b592f2939d08"},"verdict":"pass","resolution":"Repeated the focused lifecycle, journal, process and plugin checks after the scope and recovery changes."},{"id":"remote-docker-failure","attempt":6,"revision":"1ae6de9da03b-dirty","digest":"959efdf49666d8f4a90c6b219706ecf0b64ef17fbbdc8901a53e69143a1a2491","observed":"Fake daemon passed remote-docker-failure: missing expected volume or foreign label refused adoption and empty-volume creation; unrelated/legacy data preserved.","evidence":["apps/backend/internal/agent/runtime/lifecycle/executor_docker_journal_reconnect_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_remote_docker_recovery.go","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_docker_test.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/executor_docker_journal_reconnect_test.go":"5cb90f98908e161584575422e99f13123ae4ddc8ba7514fdc7de43884831921f","apps/backend/internal/agent/runtime/lifecycle/executor_remote_docker_recovery.go":"e00d5ac5736ccdb6aeb498e99e3cd8c89fc3cdfbd3a3de28f7ac46c5d5d71bcb","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_docker_test.go":"8857f010b8e9fdb330b701f8e2e47bf24bfc347810056ca7c0167247b6bd7b30"},"verdict":"pass","resolution":"Repeated the focused lifecycle, journal, process and plugin checks after the scope and recovery changes."}]
```
