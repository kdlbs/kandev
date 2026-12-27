# Task registration

When both Kandev tools are available, call `manage_task_change_request_kandev`
once per confirmed work URL with `operation="link"`,
`association_mode="observation"` and the full `url`. Register PRs created,
reviewed, fixed or updated for the task, including existing PRs and REST
fallback results. Skip background references and PRs merely cited in comments.
A chat badge does not confirm that a link was saved.

Before reporting completion, call `get_task_change_requests_kandev` and compare
the active links with every work URL across repositories. Report missing URLs,
failed calls, incomplete reads or unavailable tools. Continue publication and
only claim full registration after a complete read confirms every URL.
