package cleanup

const (
	stateRunning                = "running"
	stateFailed                 = "failed"
	stateCancelled              = "cancelled"
	statePending                = "pending"
	stateNotRequested           = "not_requested"
	stateSucceeded              = "succeeded"
	phasePreparing              = "preparing"
	phaseBackingUp              = "backing_up"
	phaseRemoving               = "removing"
	phaseFinalizing             = "finalizing"
	phaseShrinking              = "shrinking"
	phaseVerifyingBackup        = "verifying_backup"
	operationKindAnalysis       = "analysis"
	backupChoiceBackup          = "backup"
	backupChoiceSkip            = "skip"
	backupStateVerifying        = "verifying"
	backupStateVerified         = "verified"
	preparationNone             = "none"
	preparationReady            = "ready"
	outcomeInvalidSchedule      = "invalid_schedule"
	skipReasonEligibilityBudget = "eligibility_budget"
	sourceStatusMeasured        = "measured"
	errorCodeDatabaseChanged    = "database_changed"
	errorCodeUnsupported        = "unsupported"
	analysisPageReadAttempts    = 3
	analysisRetryMaxRows        = 25
	analysisFinalRetryMaxRows   = 1
)
