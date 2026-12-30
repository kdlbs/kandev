package models

const (
	// modelNameKey is the name field of a model catalog entry and of a config option choice.
	modelNameKey = "name"
	// modelCategory identifies the model config option by its id or category.
	modelCategory = "model"
)

// SessionModelLabelMetadata retains the current display identity without model
// alternative choices, descriptions, configuration options, or runtime settings.
func SessionModelLabelMetadata(modelID, modelName string) map[string]interface{} {
	if modelID == "" {
		return nil
	}
	if modelName == "" {
		modelName = modelID
	}
	return map[string]interface{}{
		"current_model_id": modelID,
		"models":           []interface{}{map[string]interface{}{"model_id": modelID, modelNameKey: modelName}},
	}
}

func ProjectSessionModelLabel(metadata map[string]interface{}) map[string]interface{} {
	snapshot, _ := metadata[SessionMetaKeyACPModelState].(map[string]interface{})
	modelID, _ := snapshot["current_model_id"].(string)
	if snapshot["settings_policy"] != "provider_restored" {
		for _, key := range []string{"runtime_config", "runtime_config_overrides"} {
			values, _ := metadata[key].(map[string]interface{})
			if value, _ := values["model"].(string); value != "" {
				modelID = value
			}
		}
	}

	// Catalog name, then the model config option that lists the ID, as the SQL projection does.
	modelName := catalogModelName(snapshot["models"], modelID)
	if modelName == "" {
		modelName = configOptionModelName(snapshot["config_options"], modelID)
	}
	return SessionModelLabelMetadata(modelID, modelName)
}

// catalogModelName returns the name of the first catalog entry for modelID, or "".
func catalogModelName(models interface{}, modelID string) string {
	choices, _ := models.([]interface{})
	for _, choice := range choices {
		model, _ := choice.(map[string]interface{})
		if model["model_id"] == modelID {
			name, _ := model[modelNameKey].(string)
			return name
		}
	}
	return ""
}

// configOptionModelName returns the name of the first option of a model config
// option whose value is modelID, or "". Non-object entries and non-array options are skipped.
func configOptionModelName(configOptions interface{}, modelID string) string {
	options, _ := configOptions.([]interface{})
	for _, rawOption := range options {
		option, _ := rawOption.(map[string]interface{})
		if option["id"] != modelCategory && option["category"] != modelCategory {
			continue
		}
		choices, _ := option["options"].([]interface{})
		for _, rawChoice := range choices {
			choice, _ := rawChoice.(map[string]interface{})
			if choice["value"] == modelID {
				name, _ := choice[modelNameKey].(string)
				return name
			}
		}
	}
	return ""
}
