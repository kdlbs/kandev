package store

import (
	"reflect"
	"testing"
	"time"
)

type rawSettingsScanner struct{ raw string }

func (s rawSettingsScanner) Scan(dest ...any) error {
	*(dest[0].(*string)) = s.raw
	*(dest[1].(*time.Time)) = time.Time{}
	*(dest[2].(*int64)) = 1
	return nil
}

func TestScanUserSettingsWorkflowFilterIDsReadRule(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want []string
	}{
		{"legacy only becomes a one-element set", `{"workflow_filter_id":"x"}`, []string{"x"}},
		{"nothing stored is empty", `{"workflow_filter_id":""}`, []string{}},
		{"stored set wins over the legacy value", `{"workflow_filter_id":"x","workflow_filter_ids":["a","b"]}`, []string{"a", "b"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			settings, err := scanUserSettings(rawSettingsScanner{raw: tc.raw}, DefaultUserID)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(settings.WorkflowFilterIDs, tc.want) {
				t.Fatalf("ids = %#v, want %#v", settings.WorkflowFilterIDs, tc.want)
			}
		})
	}
}
