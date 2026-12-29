package models

import (
	"reflect"
	"testing"
)

func TestProjectSessionModelLabel(t *testing.T) {
	tests := []struct {
		name      string
		metadata  map[string]interface{}
		id, label string
	}{
		{name: "empty"},
		{name: "snapshot", metadata: map[string]interface{}{SessionMetaKeyACPModelState: map[string]interface{}{"current_model_id": "old", "models": []interface{}{map[string]interface{}{"model_id": "old", "name": "Old", "description": "excluded"}}, "config_options": "excluded"}}, id: "old", label: "Old"},
		{name: "runtime override", metadata: map[string]interface{}{SessionMetaKeyACPModelState: map[string]interface{}{"current_model_id": "old", "models": []interface{}{map[string]interface{}{"model_id": "override", "name": "Override"}}}, "runtime_config": map[string]interface{}{"model": "runtime"}, "runtime_config_overrides": map[string]interface{}{"model": "override"}}, id: "override", label: "Override"},
		{name: "provider-owned model", metadata: map[string]interface{}{SessionMetaKeyACPModelState: map[string]interface{}{"current_model_id": "observed", "settings_policy": "provider_restored", "models": []interface{}{map[string]interface{}{"model_id": "observed", "name": "Observed"}}}, "runtime_config_overrides": map[string]interface{}{"model": "stale-local"}}, id: "observed", label: "Observed"},
		{name: "fallback identity", metadata: map[string]interface{}{"runtime_config": map[string]interface{}{"model": "unknown"}}, id: "unknown", label: "unknown"},
		{name: "config option names a model missing from the catalog", metadata: map[string]interface{}{SessionMetaKeyACPModelState: map[string]interface{}{"current_model_id": "m", "models": []interface{}{map[string]interface{}{"model_id": "n", "name": "Model N"}}, "config_options": []interface{}{map[string]interface{}{"id": "model", "options": []interface{}{map[string]interface{}{"value": "m", "name": "Model M"}}}}}}, id: "m", label: "Model M"},
		{name: "catalog name wins over the config option name", metadata: map[string]interface{}{SessionMetaKeyACPModelState: map[string]interface{}{"current_model_id": "m", "models": []interface{}{map[string]interface{}{"model_id": "m", "name": "Model M"}}, "config_options": []interface{}{map[string]interface{}{"category": "model", "options": []interface{}{map[string]interface{}{"value": "m", "name": "Other M"}}}}}}, id: "m", label: "Model M"},
		{name: "config option that does not list the model keeps the ID", metadata: map[string]interface{}{SessionMetaKeyACPModelState: map[string]interface{}{"current_model_id": "m", "config_options": []interface{}{map[string]interface{}{"id": "model", "options": []interface{}{map[string]interface{}{"value": "n", "name": "Model N"}}}}}}, id: "m", label: "m"},
		{name: "scalar config and catalog entries are skipped", metadata: map[string]interface{}{SessionMetaKeyACPModelState: map[string]interface{}{"current_model_id": "m", "models": []interface{}{"legacy", map[string]interface{}{"model_id": "m", "name": "Model M"}}, "config_options": []interface{}{"legacy", map[string]interface{}{"id": "model", "options": []interface{}{"legacy", map[string]interface{}{"value": "m", "name": "Other M"}}}}}}, id: "m", label: "Model M"},
		{name: "non-array config options are ignored", metadata: map[string]interface{}{SessionMetaKeyACPModelState: map[string]interface{}{"current_model_id": "m", "config_options": []interface{}{map[string]interface{}{"id": "model", "options": "legacy"}}}}, id: "m", label: "m"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ProjectSessionModelLabel(tt.metadata)
			var want map[string]interface{}
			if tt.id != "" {
				want = map[string]interface{}{"current_model_id": tt.id, "models": []interface{}{map[string]interface{}{"model_id": tt.id, "name": tt.label}}}
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("projection = %#v, want %#v", got, want)
			}
		})
	}
}
