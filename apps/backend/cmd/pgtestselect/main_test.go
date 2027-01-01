package main

import (
	"slices"
	"testing"
)

func TestSelectTestsThatCanReachPostgres(t *testing.T) {
	got, err := selectTests([]string{"./testdata/sample", "./testdata/sample/helper"})
	if err != nil {
		t.Fatal(err)
	}
	const pkg = "github.com/kandev/kandev/cmd/pgtestselect/testdata/sample "
	want := []string{}
	for _, name := range []string{
		"FuzzHelper", "TestDirect", "TestExternalPackage", "TestLocalHelper",
		"TestMethod", "TestOtherPackage", "TestPostgresByName", "TestTable",
	} {
		want = append(want, pkg+name)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("selected %q, want %q", got, want)
	}
}

func TestSelectTestsKeepsAPackageWhoseSetupReachesPostgres(t *testing.T) {
	got, err := selectTests([]string{"./testdata/setup"})
	if err != nil {
		t.Fatal(err)
	}
	const pkg = "github.com/kandev/kandev/cmd/pgtestselect/testdata/setup "
	want := []string{pkg + "TestNeverNamesIt", pkg + "TestUsesSharedSetup"}
	if !slices.Equal(got, want) {
		t.Fatalf("selected %q, want %q without TestMain", got, want)
	}
}

func TestSelectTestsRejectsUnloadablePackages(t *testing.T) {
	if _, err := selectTests([]string{"./testdata/missing"}); err == nil {
		t.Fatal("expected an error for a missing package")
	}
}
