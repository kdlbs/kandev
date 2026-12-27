package opencodeplugin

import "testing"

func TestSupportsRuntimeVersion(t *testing.T) {
	cases := []struct {
		version string
		want    bool
	}{
		{version: MinimumRuntimeVersion, want: true},
		{version: "2.2.1", want: true},
		{version: "2.4.2", want: true},
		{version: "2.10.0", want: true},
		{version: "3.0.0", want: false},
		{version: "2.2.0+build.7", want: true},
		{version: "2.1.9", want: false},
		{version: "1.19.6", want: false},
		{version: "2.2", want: false},
		{version: "v2.2.0", want: false},
		{version: "2.2.0-beta.1", want: false},
		{version: " 2.2.0", want: false},
		{version: "latest", want: false},
		{version: "", want: false},
	}
	for _, testCase := range cases {
		t.Run(testCase.version, func(t *testing.T) {
			if got := SupportsRuntimeVersion(testCase.version); got != testCase.want {
				t.Fatalf("SupportsRuntimeVersion(%q) = %t, want %t", testCase.version, got, testCase.want)
			}
		})
	}
}

func TestSupportsContextWindowVersion(t *testing.T) {
	cases := []struct {
		version string
		want    bool
	}{
		{version: "2.5.1", want: true},
		{version: "2.10.0", want: true},
		{version: "3.0.0", want: false},
		{version: "2.5.0", want: false},
		{version: "2.4.2", want: false},
		{version: "2.2.0", want: false},
		{version: "2.5.1-beta.1", want: false},
		{version: "", want: false},
	}
	for _, testCase := range cases {
		t.Run(testCase.version, func(t *testing.T) {
			if got := SupportsContextWindowVersion(testCase.version); got != testCase.want {
				t.Fatalf("SupportsContextWindowVersion(%q) = %t, want %t", testCase.version, got, testCase.want)
			}
		})
	}
}
