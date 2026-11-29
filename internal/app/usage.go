package app

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/kyleking/aragonite/keyusage"
	"github.com/kyleking/aragonite/tui/keys"

	"github.com/kyleking/gh-lazydispatch/v2/internal/ui/modal"
	"github.com/kyleking/gh-lazydispatch/v2/internal/ui/panes"
)

// UsageApp names the usage log's directory, beside the frecency store's.
const UsageApp = "lazydispatch"

// StaleAfter is how long a key may go unpressed before `export keys` lists it as neglected.
const StaleAfter = 28 * 24 * time.Hour

const (
	ctxChains    = "chains"
	ctxCommand   = "command-bar"
	ctxConfig    = "config"
	ctxFlaky     = "flaky"
	ctxHistory   = "history"
	ctxLive      = "live"
	ctxRuns      = "runs"
	ctxWorkflows = "workflows"
)

// WithUsage records the keys pressed outside text fields into rec.
func WithUsage(rec *keyusage.Recorder) Option {
	return func(o *options) { o.usage = rec }
}

// paneContext names where a key will land: the focused pane, or the right
// panel's active tab.
func (m Model) paneContext() string {
	switch m.focused {
	case PaneWorkflows:
		return ctxWorkflows
	case PaneChains:
		return ctxChains
	case PaneConfig:
		return ctxConfig
	case PaneRight:
		return tabContext(m.rightPanel.ActiveTab())
	}

	return ctxWorkflows
}

func tabContext(tab panes.RightTab) string {
	switch tab {
	case panes.TabLive:
		return ctxLive
	case panes.TabHistory:
		return ctxHistory
	case panes.TabFlaky:
		return ctxFlaky
	case panes.TabRuns:
	}

	return ctxRuns
}

// recordKey logs a key the focused pane or the top modal is about to receive.
func (m Model) recordKey(msg tea.KeyPressMsg) {
	if top := m.modalStack.Current(); top != nil {
		if modal.Records(top, msg.String()) {
			m.usage.Key(modal.KeyContext(top), msg.String())
		}

		return
	}

	m.usage.Key(m.paneContext(), msg.String())
}

// Keymap is every context recordKey names, built from the keymap the panes dispatch
// on and the key tables the modals dispatch on.
func Keymap() keyusage.Keymap {
	km := modal.Keymap()
	bound := usageBindings(newKeymap().Bound(keys.List))

	for _, ctx := range []string{ctxChains, ctxConfig, ctxFlaky, ctxHistory, ctxLive, ctxRuns, ctxWorkflows} {
		km[ctx] = bound
	}

	return km
}

// usageBindings reads a chord as its first key with the keys that follow it as kids, which is how
// the usage log counts a sequence.
func usageBindings(bound []keys.Binding) []keyusage.Binding {
	var out []keyusage.Binding

	prefixes := map[string]int{}

	for _, b := range bound {
		var single []string

		for _, seq := range b.Keys {
			parts := strings.Fields(seq)
			if len(parts) == 1 {
				single = append(single, seq)

				continue
			}

			i, ok := prefixes[parts[0]]
			if !ok {
				i = len(out)
				prefixes[parts[0]] = i
				out = append(out, keyusage.Binding{Keys: []string{parts[0]}, What: "go to"})
			}

			out[i].Kids = append(out[i].Kids, keyusage.Binding{Keys: []string{parts[1]}, What: b.What})
		}

		if len(single) > 0 {
			out = append(out, keyusage.Binding{Keys: single, What: b.What})
		}
	}

	return out
}
