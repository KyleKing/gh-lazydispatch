package app

import (
	"slices"

	"github.com/kyleking/aragonite/tui/keys"
)

// keyActions opens the actions menu, and is the one place that key is named.
const keyActions = ","

// Actions this application adds to aragonite's shared vocabulary.
const (
	actionActions    = "actions"
	actionChain      = "chain"
	actionClear      = "clear"
	actionClearAll   = "clear-all"
	actionEdit       = "edit"
	actionLiveView   = "live-view"
	actionNumber     = "number"
	actionNumberZero = "number-zero"
	actionOpen       = "open"
	actionPaneLeft   = "pane-left"
	actionPanePrev   = "switch-pane-prev"
	actionPaneRight  = "pane-right"
	actionReset      = "reset"
	actionRunScope   = "scope"
	actionTabNext    = "tab-next"
	actionTabPrev    = "tab-prev"
	actionViewLogs   = "view-logs"
	actionWatch      = "watch"
)

// Legend groups the application files its own bindings under.
const (
	groupChains    = "Runs and chains"
	groupConfig    = "Config pane"
	groupNavigate  = "Navigation"
	groupWorkflows = "Workflows"
)

// sharedKept is the part of the family's shared table this application has a
// concept for. The rest (undo, redo, motions over a diff, the repeat motions)
// is left out rather than drawn dead, and the agreement test keeps their keys free.
//
//nolint:gochecknoglobals // a fixed table, read only.
var sharedKept = []string{
	keys.ActionBack, keys.ActionCancel, keys.ActionHelp, keys.ActionPalette, keys.ActionQuit,
	keys.ActionReload, keys.ActionSearch, keys.ActionSwitchPane, keys.ActionYank,
}

func sharedBindings() []keys.Binding {
	return slices.DeleteFunc(keys.Global(), func(b keys.Binding) bool {
		return !slices.Contains(sharedKept, b.Action)
	})
}

// movedKeys are the keys whose job moved, each answering with where it went for one
// release. `b`, `[`, and `]` are prefixes now, so pressing one already shows what follows.
//
//nolint:gochecknoglobals // a fixed table, read only.
var movedKeys = keys.Moves{
	"a":      actionActions,
	"ctrl+r": actionReset,
	"m":      string(keys.TickCheck),
	"r":      keys.ActionReload,
	"v":      actionViewLogs,
	"y":      keys.ActionYank,
}

func toolBindings() []keys.Binding {
	b := func(group, action, what, short string, seqs ...string) keys.Binding {
		return keys.Binding{Action: action, Keys: seqs, What: what, Short: short, Group: group}
	}

	out := []keys.Binding{
		b(groupNavigate, keys.ActionLineDown, "down", "", "down", "j"),
		b(groupNavigate, keys.ActionLineUp, "up", "", "up", "k"),
		b(groupNavigate, actionPaneLeft, "focus the left column", "", "h", "left"),
		b(groupNavigate, actionPaneRight, "focus the right panel", "", "l", "right"),
		b(groupNavigate, actionPanePrev, "previous pane", "", "shift+tab"),
		b(groupNavigate, actionTabNext, "next tab in the right panel", "tab", "] t"),
		b(groupNavigate, actionTabPrev, "previous tab in the right panel", "tab", "[ t"),
		b(groupNavigate, actionOpen, "run the workflow, or open the row", "run", "enter"),
		b(groupNavigate, actionActions, "actions for what has focus", "actions", keyActions),
		b(groupWorkflows, actionNumber, "select a workflow, or edit an input, by number", "", keys.Digits()...),
		b(groupWorkflows, actionNumberZero, "show every workflow, or edit the tenth input", "", "0"),
		keys.Tick(keys.TickCheck),
		b(groupConfig, actionEdit, "edit the selected input", "edit", "e"),
		b(groupConfig, keys.ActionBranches, "select the branch to dispatch against", "branch", "b b"),
		b(groupConfig, actionWatch, "toggle watch after dispatch", "watch", "w"),
		b(groupConfig, actionReset, "reset every input to its default (config pane)", "reset", "R"),
		b(groupChains, actionRunScope, "cycle the Runs scope", "scope", "s"),
		b(groupChains, actionViewLogs, "view logs for the selected entry", "logs", "g l"),
		b(groupChains, actionChain, "run a chain", "chain", "C"),
		b(groupChains, actionLiveView, "open the live run overview", "live", "L"),
		b(groupChains, actionClear, "stop watching the marked runs (Live)", "clear", "d"),
		b(groupChains, actionClearAll, "stop watching every finished run (Live)", "clear all", "D"),
	}

	return slices.Concat(out, movedKeys.Bindings())
}

func newKeymap() *keys.Keymap {
	km, err := keys.Merge(sharedBindings(), toolBindings(), nil)
	if err != nil {
		panic(err)
	}

	return km
}
