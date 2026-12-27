package models_test

import (
	"testing"

	"github.com/kandev/kandev/internal/task/models"
)

func TestProtectedTaskMetadataUpdatePreservesOfficeHumanApproval(t *testing.T) {
	existing := map[string]interface{}{
		models.MetaKeyOfficeRequireHumanApproval: true,
		"caller":                                 "kept",
	}
	updated := models.ProtectedTaskMetadataUpdate(existing, map[string]interface{}{
		models.MetaKeyOfficeRequireHumanApproval: false,
		"caller":                                 "changed",
	})
	if updated[models.MetaKeyOfficeRequireHumanApproval] != true {
		t.Fatalf("approval marker = %#v, want preserved true", updated[models.MetaKeyOfficeRequireHumanApproval])
	}
	if updated["caller"] != "changed" {
		t.Fatalf("caller metadata = %#v, want changed", updated["caller"])
	}
}

func TestProtectedTaskMetadataUpdateRejectsNewOfficeHumanApproval(t *testing.T) {
	updated := models.ProtectedTaskMetadataUpdate(nil, map[string]interface{}{
		models.MetaKeyOfficeRequireHumanApproval: true,
		"caller":                                 "kept",
	})
	if _, ok := updated[models.MetaKeyOfficeRequireHumanApproval]; ok {
		t.Fatal("caller-supplied approval marker must not be admitted")
	}
	if updated["caller"] != "kept" {
		t.Fatalf("caller metadata = %#v, want kept", updated["caller"])
	}
}
