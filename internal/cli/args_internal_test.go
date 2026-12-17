package cli

import (
	"errors"
	"testing"
)

// TestParseRunID_AcceptsFlagsOnEitherSideOfTheRunID guards the argument order a
// caller naturally writes. Go's flag package stops parsing at the first
// positional, so a flag written after the run ID was silently dropped.
func TestParseRunID_AcceptsFlagsOnEitherSideOfTheRunID(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		args       []string
		wantStep   int
		wantErrors bool
	}{
		{"flags first", []string{"--errors-only", "--step", "2", "99"}, 2, true},
		{"flags last", []string{"99", "--errors-only", "--step", "2"}, 2, true},
		{"flags around", []string{"--errors-only", "99", "--step", "2"}, 2, true},
		{"equals form", []string{"99", "--step=2", "--errors-only"}, 2, true},
		{"no flags", []string{"99"}, -1, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			fs := newFlagSet("logs")

			var (
				step       int
				errorsOnly bool
			)

			fs.IntVar(&step, "step", -1, "")
			fs.BoolVar(&errorsOnly, "errors-only", false, "")

			ref, err := parseRunID(fs, tt.args)
			if err != nil {
				t.Fatalf("parseRunID(%v): %v", tt.args, err)
			}

			if ref.ID != 99 {
				t.Errorf("run ID is %d, want 99", ref.ID)
			}

			if step != tt.wantStep {
				t.Errorf("--step is %d, want %d", step, tt.wantStep)
			}

			if errorsOnly != tt.wantErrors {
				t.Errorf("--errors-only is %v, want %v", errorsOnly, tt.wantErrors)
			}
		})
	}
}

func TestParseRunID_RejectsBadArguments(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
	}{
		{"no run ID", []string{"--errors-only"}},
		{"not a number", []string{"latest"}},
		{"two run IDs", []string{"99", "100"}},
		{"unknown flag", []string{"99", "--nope"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			fs := newFlagSet("logs")
			fs.Bool("errors-only", false, "")

			if _, err := parseRunID(fs, tt.args); !errors.Is(err, ErrUsage) {
				t.Errorf("parseRunID(%v) = %v, want a usage error", tt.args, err)
			}
		})
	}
}

func TestParseRunID_ReadsTheRepositoryFromARunOrJobURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		arg  string
		want runRef
	}{
		{"99", runRef{ID: 99}},
		{"https://github.com/KyleKing/tool/actions/runs/99", runRef{Repo: "KyleKing/tool", ID: 99}},
		{"https://github.com/KyleKing/tool/actions/runs/99/job/7?pr=3", runRef{Repo: "KyleKing/tool", ID: 99}},
	}

	for _, tt := range tests {
		t.Run(tt.arg, func(t *testing.T) {
			t.Parallel()

			got, err := parseRunID(newFlagSet("diagnose"), []string{tt.arg})
			if err != nil || got != tt.want {
				t.Errorf("parseRunID(%q) = %+v, %v; want %+v", tt.arg, got, err, tt.want)
			}
		})
	}
}

func TestRunClient_RefusesAFlagThatDisagreesWithTheURL(t *testing.T) {
	t.Parallel()

	ref := runRef{Repo: "KyleKing/tool", ID: 99}

	if _, err := runClient(ref, "other/repo"); !errors.Is(err, ErrUsage) {
		t.Errorf("runClient with a conflicting -R = %v, want a usage error", err)
	}
}
