package ui_test

import (
	"testing"

	"github.com/kyleking/gh-lazydispatch/v2/internal/github"
	"github.com/kyleking/gh-lazydispatch/v2/internal/ui"
)

func TestRunStatusIcon(t *testing.T) {
	t.Parallel()

	tests := []struct {
		status     string
		conclusion string
		want       string
	}{
		{github.StatusQueued, "", "o"},
		{github.StatusInProgress, "", ui.GlyphPending},
		{github.StatusCompleted, github.ConclusionSuccess, ui.GlyphPass},
		{github.StatusCompleted, github.ConclusionFailure, ui.GlyphFail},
		{github.StatusCompleted, github.ConclusionCancelled, "-"},
		{github.StatusCompleted, "timed_out", "?"},
		{"unknown", "", "?"},
	}

	seen := make(map[string]string)

	for _, tt := range tests {
		got := ui.RunStatusIcon(tt.status, tt.conclusion)
		if got != tt.want {
			t.Errorf("RunStatusIcon(%q, %q) = %q, want %q", tt.status, tt.conclusion, got, tt.want)
		}

		if prior, dup := seen[got]; dup && got != "?" {
			t.Errorf("%s/%s draws the same icon as %s", tt.status, tt.conclusion, prior)
		}

		seen[got] = tt.status + "/" + tt.conclusion
	}
}
