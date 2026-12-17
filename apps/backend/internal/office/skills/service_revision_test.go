package skills

import (
	"testing"
	"time"

	"github.com/kandev/kandev/internal/office/models"
)

func TestSkillRevisionEqualComparesInstantsNotTimeLocations(t *testing.T) {
	instant := time.Date(2026, 1, 2, 3, 4, 5, 123456789, time.UTC)
	location := time.FixedZone("test", 2*60*60)
	a := &models.Skill{ID: "skill-1", CreatedAt: instant, UpdatedAt: instant}
	b := &models.Skill{
		ID:        "skill-1",
		CreatedAt: instant.In(location),
		UpdatedAt: instant.Truncate(time.Microsecond).In(location),
	}
	if !skillRevisionEqual(a, b) {
		t.Fatal("same stored instant with a different location and sub-microsecond precision must compare equal")
	}
	b.UpdatedAt = instant.Truncate(time.Microsecond).Add(time.Microsecond)
	if skillRevisionEqual(a, b) {
		t.Fatal("different instants must compare unequal")
	}
}
