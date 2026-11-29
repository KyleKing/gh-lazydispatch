package app

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/kyleking/aragonite/tui/keys"

	"github.com/kyleking/gh-lazydispatch/v2/internal/ui/modal"
)

// A key the family gives one meaning stays that meaning here, in the panes and in every modal.
func TestKeymap_AgreesWithShared(t *testing.T) {
	t.Parallel()

	shared := keys.Without(
		slices.Concat(keys.Global(), keys.Verbs(), keys.Ticks()), keys.ActionAgain, keys.ActionReverse,
	)

	own := slices.DeleteFunc(toolBindings(), func(b keys.Binding) bool { return b.Group == keys.GroupMoved })

	if got := keys.Disagreements(shared, own); len(got) != 0 {
		t.Errorf("panes: %q", got)
	}

	keys.RequireReserved(t, newKeymap())

	for ctx, bindings := range modal.Keymap() {
		converted := make([]keys.Binding, 0, len(bindings))
		for _, b := range bindings {
			converted = append(converted, keys.Binding{Action: b.What, Keys: b.Keys})
		}

		if got := keys.Unreserved(converted); len(got) != 0 {
			t.Errorf("%s modal: %q", ctx, got)
		}
	}
}

// Every binding appears in the help, which is drawn from the keymap, and a key that moved is not
// listed as one to press.
func TestHelp_ListsEveryBoundKeyAndNoMovedOne(t *testing.T) {
	t.Parallel()

	m := newRenderModel()
	listed := map[string]bool{}

	for _, section := range m.helpSections() {
		for _, row := range section.Rows {
			listed[row.Keys+" "+row.Desc] = true
		}
	}

	for _, b := range m.keys.Bound(keys.List) {
		if !listed[b.Labels()+" "+b.What] {
			t.Errorf("%s (%s) is bound but not in the help", b.Action, b.Labels())
		}
	}

	if strings.Contains(HelpText(), "moved") {
		t.Error("the help lists a moved key")
	}
}

// Each key that moved answers with where its job went and does nothing else.
func TestKeymap_MovedKeysSayWhereTheyWent(t *testing.T) {
	t.Parallel()

	tests := []struct{ key, want string }{
		{"m", "m moved to space (check)"},
		{"a", "a moved to , (actions)"},
		{"y", "y moved to Y (yank)"},
		{"r", "r moved to ctrl+l (reload)"},
		{"ctrl+r", "ctrl+r moved to R (reset)"},
		{"v", "v moved to gl (logs)"},
	}

	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			t.Parallel()

			m := resize(t, newRenderModel(), 120, 40)
			m.focused = PaneConfig

			m = applyMsg(t, m, keyPress(tt.key))

			if m.status != tt.want || m.modalStack.HasActive() {
				t.Errorf("%s answered %q (modal %t), want %q", tt.key, m.status, m.modalStack.HasActive(), tt.want)
			}
		})
	}
}

func keyPress(name string) tea.KeyPressMsg {
	if key, ok := strings.CutPrefix(name, "ctrl+"); ok {
		return tea.KeyPressMsg{Code: rune(key[0]), Mod: tea.ModCtrl}
	}

	return tea.KeyPressMsg{Code: rune(name[0]), Text: name}
}
