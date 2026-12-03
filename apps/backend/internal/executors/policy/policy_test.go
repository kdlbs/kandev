package policy

import (
	"errors"
	"testing"
)

func TestEffectivePolicy(t *testing.T) {
	locked, err := ParseTypes(" ssh, local ,ssh")
	if err != nil || len(locked) != 2 {
		t.Fatalf("invalid parsed lock %v: %v", locked, err)
	}
	p := New(locked, Settings{Disabled: []string{"k8s"}})
	for _, kind := range []string{"local", "local_pc", "", "worktree", "mock_remote"} {
		if !errors.Is(p.Check(kind), ErrHostDisabled) {
			t.Errorf("%q must require host execution", kind)
		}
	}
	for _, kind := range []string{"k8s", "ssh"} {
		if !errors.Is(p.Check(kind), ErrTypeDisabled) {
			t.Errorf("%q must be disabled", kind)
		}
	}
	if err := p.Check("local_docker"); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseTypes("local,typo"); !errors.Is(err, ErrInvalidType) {
		t.Fatalf("invalid type: %v", err)
	}
}

func TestWorktreeDoesNotDisableLocal(t *testing.T) {
	p := New(nil, Settings{Disabled: []string{"worktree"}})
	if p.Check("local") != nil || !errors.Is(p.Check("worktree"), ErrTypeDisabled) {
		t.Fatal("worktree should only restrict its own type")
	}
}

func TestReleaseAdmissionOnce(t *testing.T) {
	p := New(nil, Settings{})
	release, err := p.Admit("standalone")
	if err != nil {
		t.Fatal(err)
	}
	second, err := p.Admit("local")
	if err != nil {
		t.Fatal(err)
	}
	defer second()
	release()
	release()
	if len(p.users) != 1 || p.users["local"] != 1 {
		t.Fatalf("releasing one admission must preserve the other: %v", p.users)
	}
}
