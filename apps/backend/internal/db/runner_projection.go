package db

// RunnerProjection returns the correlated subquery that resolves the
// effective per-task runner from workflow_step_participants, falling
// back to the step's primary agent_profile_id and then the task's most
// recently assigned runner (ADR 0005 Wave F).
// Inlined into SELECT clauses where the legacy
// tasks.assignee_agent_profile_id column would have been read.
//
// The alias is the table alias of the tasks row (e.g. "t" or "tasks");
// the resulting SQL fragment evaluates to "" when neither a runner row
// nor a step primary exists.
//
// The third fallback orders by workflow_step_participants.created_at, a
// persisted, dialect-portable column, with id as a named tiebreak — the
// same ordering ResolveCurrentRunner uses for its identical tier, so both
// resolvers agree and both database engines return the same runner for the
// same data.
func RunnerProjection(alias string) string {
	if alias == "" {
		alias = "tasks"
	}
	return `COALESCE(
		NULLIF((SELECT wsp.agent_profile_id FROM workflow_step_participants wsp
		 WHERE wsp.step_id = ` + alias + `.workflow_step_id
		   AND wsp.task_id = ` + alias + `.id
		   AND wsp.role = 'runner'
		 ORDER BY wsp.position ASC, wsp.id ASC LIMIT 1), ''),
		NULLIF((SELECT ws.agent_profile_id FROM workflow_steps ws WHERE ws.id = ` + alias + `.workflow_step_id), ''),
		NULLIF((SELECT wsp.agent_profile_id FROM workflow_step_participants wsp
		 WHERE wsp.task_id = ` + alias + `.id
		   AND wsp.role = 'runner'
		 ORDER BY wsp.created_at DESC, wsp.id ASC LIMIT 1), ''),
		''
	)`
}
