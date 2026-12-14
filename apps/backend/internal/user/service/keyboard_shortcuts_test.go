package service

import (
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/user/models"
)

func TestApplyKeyboardShortcutsPreservesUnboundAndSpaceKeys(t *testing.T) {
	// The shortcut recorder saves an empty key to unbind a shortcut and
	// uses the browser's literal space for the Space key.
	input := map[string]interface{}{
		"SEARCH":        map[string]interface{}{"key": ""},
		"TASK_SWITCHER": map[string]interface{}{"key": " ", "modifiers": map[string]interface{}{"ctrl": true}},
	}
	var settings models.UserSettings
	if err := applyKeyboardShortcuts(&settings, &input); err != nil {
		t.Fatal(err)
	}
	for name, binding := range input {
		if settings.KeyboardShortcuts[name].(map[string]interface{})["key"] != binding.(map[string]interface{})["key"] {
			t.Errorf("binding %s changed on save", name)
		}
	}
}
