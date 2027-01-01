package environment

import (
	"reflect"
	"sort"
	"testing"
)

func TestConflictsReportsEveryConflictingKey(t *testing.T) {
	api := RepositoryOrigin("api")
	web := RepositoryOrigin("web")
	definitions := []Definition{
		{Key: "SHARED", SecretID: "s1", Origin: api},
		{Key: "SHARED", SecretID: "s1", Origin: web},
		{Key: "NPM_TOKEN", SecretID: "s1", Origin: api},
		{Key: "NPM_TOKEN", SecretID: "s2", Origin: web},
		{Key: "DB_URL", Literal: "postgres://", Origin: OriginExecutorProfile},
		{Key: "DB_URL", SecretID: "s3", Origin: api},
		{Key: "MODE", Literal: "a", Origin: OriginExecutorProfile},
		{Key: "MODE", Literal: "b", Origin: OriginExecutorProfile},
		{Key: "ONLY", SecretID: "s4", Origin: api},
	}
	got := Conflicts(definitions)
	want := []*ConflictError{
		{Key: "DB_URL", Origins: []string{OriginExecutorProfile, api}},
		{Key: "MODE", Origins: []string{OriginExecutorProfile}},
		{Key: "NPM_TOKEN", Origins: []string{api, web}},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d conflicts %+v, want %d", len(got), got, len(want))
	}
	for i := range want {
		if got[i].Key != want[i].Key || !reflect.DeepEqual(sortedCopy(got[i].Origins), sortedCopy(want[i].Origins)) {
			t.Errorf("conflict %d = %+v, want %+v", i, got[i], want[i])
		}
	}
	if err := Validate(definitions); err == nil || err.Error() != got[0].Error() {
		t.Fatalf("Validate = %v, want first conflict %v", err, got[0])
	}
}

func TestConflictsEmptyWhenResolvable(t *testing.T) {
	if got := Conflicts([]Definition{{Key: "A", SecretID: "s", Origin: RepositoryOrigin("api")}}); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}

func sortedCopy(values []string) []string {
	out := append([]string(nil), values...)
	sort.Strings(out)
	return out
}
