# Workspace recent activity follow-up

1. Add the opt-in projection under the existing workspace activity read. Reuse persisted
   event sources, scope every source and link, and verify ordering, paging, and exclusion.
2. Add one desktop/mobile overview list with a workspace selector, links, and separate
   loading, empty, and failed states. Verify the fixture-driven interaction and the
   real picker-to-backend path on a non-operational instance.
3. Compare AIWS consumption against the current operating history before deleting any
   compatibility code. It is a separate consumer and is not shipped by this change.

The first-version workspace overview remains separate. Post the follow-up for
maintainer discussion before opening an upstream pull request for the API change.
