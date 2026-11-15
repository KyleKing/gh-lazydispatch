package ui

import "github.com/kyleking/gh-lazydispatch/v2/internal/github"

// Glyphs every list uses for a finished run's outcome, so a pass and a failure
// read the same in the Runs, Live, and Flaky lists, the timeline, and the modals.
const (
	GlyphFail    = "✗"
	GlyphPass    = "✓"
	GlyphPending = "*"
)

// RunStatusIcon is the one-cell glyph for a run, job, or step.
func RunStatusIcon(status, conclusion string) string {
	switch status {
	case github.StatusQueued:
		return "o"
	case github.StatusInProgress:
		return GlyphPending
	case github.StatusCompleted:
		switch conclusion {
		case github.ConclusionSuccess:
			return GlyphPass
		case github.ConclusionFailure:
			return GlyphFail
		case github.ConclusionCancelled:
			return "-"
		default:
			return "?"
		}
	default:
		return "?"
	}
}
