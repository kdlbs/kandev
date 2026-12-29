package dto

import (
	"testing"

	"github.com/kandev/kandev/internal/task/stepusage"
)

func TestUsageMeasureDistinguishesMissingFromZero(t *testing.T) {
	missing := ToUsageMeasureDTO(stepusage.Measure{Turns: 1})
	if missing.Usage.Cost != nil {
		t.Fatalf("cost without usage evidence = %+v, want unknown", missing.Usage.Cost)
	}

	zero := ToUsageMeasureDTO(stepusage.Measure{Turns: 1, Usage: stepusage.Usage{Events: 1}})
	if zero.Usage.Cost == nil || zero.Usage.Cost.Subcents != "0" {
		t.Fatalf("cost with measured zero = %+v, want zero", zero.Usage.Cost)
	}
}
