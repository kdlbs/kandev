package backendapp

import "fmt"

// ssoCandidateFeatureTables are the additive workflow-completion tables created
// by the full candidate startup. Historical controls and auth-only fault probes
// do not create them, so comparisons allow them only when present.
var ssoCandidateFeatureTables = map[string]bool{
	"task_workflow_completion_operations": true,
	"task_workflow_completions":           true,
	"workflow_review_candidates":          true,
	"workflow_review_findings":            true,
	"workflow_review_input_generations":   true,
	"workflow_wait_sources":               true,
	"workflow_waits":                      true,
}

var ssoCandidateFeatureColumns = map[string]map[string]ssoColumnExpectation{
	"workflow_steps": {
		"completion_conditions": {Type: "text", Nullable: true},
	},
	"task_message_send_operations": {
		"requested_workflow_message": {Type: "text", Nullable: false, Default: "''", HasDefault: true},
	},
}

func ssoCandidateFeatureAdditions(
	expected, current *ssoSnapshot,
) (map[string]bool, map[string]map[string]ssoColumnExpectation, error) {
	tables := map[string]bool{}
	if expected != nil && current != nil {
		for name := range ssoCandidateFeatureTables {
			if _, existed := expected.Tables[name]; existed {
				continue
			}
			data, present := current.Tables[name]
			if !present {
				continue
			}
			if len(data.Rows) != 0 {
				return nil, nil, fmt.Errorf("new candidate feature table %s must be empty", name)
			}
			tables[name] = true
		}
	}
	columns := map[string]map[string]ssoColumnExpectation{}
	if expected != nil && current != nil {
		for name, additions := range ssoCandidateFeatureColumns {
			expectedTable, expectedPresent := expected.Tables[name]
			actualTable, actualPresent := current.Tables[name]
			if !expectedPresent || !actualPresent {
				continue
			}
			expectedColumns := ssoColumnSchemaByName(expectedTable.ColumnSchema)
			actualColumns := ssoColumnSchemaByName(actualTable.ColumnSchema)
			for column, expectation := range additions {
				if _, existed := expectedColumns[column]; existed {
					continue
				}
				if _, present := actualColumns[column]; !present {
					continue
				}
				if columns[name] == nil {
					columns[name] = map[string]ssoColumnExpectation{}
				}
				columns[name][column] = expectation
			}
		}
	}
	return tables, columns, nil
}

func mergeSSOColumnAdditions(base map[string]ssoColumnExpectation, extra map[string]ssoColumnExpectation) map[string]ssoColumnExpectation {
	if len(base) == 0 && len(extra) == 0 {
		return nil
	}
	merged := make(map[string]ssoColumnExpectation, len(base)+len(extra))
	for name, expectation := range base {
		merged[name] = expectation
	}
	for name, expectation := range extra {
		if _, exists := merged[name]; !exists {
			merged[name] = expectation
		}
	}
	return merged
}
