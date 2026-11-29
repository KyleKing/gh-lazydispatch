package app

import (
	"strconv"

	"charm.land/bubbles/v2/key"
)

// KeyMap defines all keyboard shortcuts for the application.
type KeyMap struct {
	Actions   key.Binding
	Branch    key.Binding
	Command   key.Binding
	Chain     key.Binding
	Clear     key.Binding
	ClearAll  key.Binding
	Copy      key.Binding
	Down      key.Binding
	Edit      key.Binding
	Enter     key.Binding
	Escape    key.Binding
	Filter    key.Binding
	Help      key.Binding
	LiveView  key.Binding
	Mark      key.Binding
	Quit      key.Binding
	Reload    key.Binding
	Reset     key.Binding
	Scope     key.Binding
	PaneLeft  key.Binding
	PaneRight key.Binding
	ShiftTab  key.Binding
	Tab       key.Binding
	TabNext   key.Binding
	TabPrev   key.Binding
	Up        key.Binding
	ViewLogs  key.Binding
	Watch     key.Binding

	Input0 key.Binding
	Input1 key.Binding
	Input2 key.Binding
	Input3 key.Binding
	Input4 key.Binding
	Input5 key.Binding
	Input6 key.Binding
	Input7 key.Binding
	Input8 key.Binding
	Input9 key.Binding

	Workflow0 key.Binding
	Workflow1 key.Binding
	Workflow2 key.Binding
	Workflow3 key.Binding
	Workflow4 key.Binding
	Workflow5 key.Binding
	Workflow6 key.Binding
	Workflow7 key.Binding
	Workflow8 key.Binding
	Workflow9 key.Binding
}

// makeNumberedBinding creates a key binding for a numbered shortcut.
func makeNumberedBinding(num int, prefix string) key.Binding {
	numStr := strconv.Itoa(num)
	label := numStr

	if prefix == nameWorkflow && num == 0 {
		return key.NewBinding(key.WithKeys(numStr), key.WithHelp(label, "workflow all"))
	}

	return key.NewBinding(key.WithKeys(numStr), key.WithHelp(label, prefix+" "+numStr))
}

// DefaultKeyMap returns the default keyboard shortcuts.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Actions:   key.NewBinding(key.WithKeys("a"), key.WithHelp("a", "actions for what has focus")),
		Branch:    key.NewBinding(key.WithKeys("b"), key.WithHelp("b", "select the branch to dispatch against")),
		Command:   key.NewBinding(key.WithKeys(":"), key.WithHelp(":", "open the command bar, tab completes")),
		Chain:     key.NewBinding(key.WithKeys("C"), key.WithHelp("C", "run a chain")),
		Clear:     key.NewBinding(key.WithKeys("d"), key.WithHelp("d", "stop watching the selected or marked runs (Live)")),
		ClearAll:  key.NewBinding(key.WithKeys("D"), key.WithHelp("D", "stop watching every finished run (Live)")),
		Copy:      key.NewBinding(key.WithKeys("y"), key.WithHelp("y", "copy the command to the clipboard")),
		Down:      key.NewBinding(key.WithKeys("down", "j"), key.WithHelp("↓/j", "down")),
		Edit:      key.NewBinding(key.WithKeys("e"), key.WithHelp("e", "edit the selected input")),
		Enter:     key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "run the workflow, or open the row")),
		Escape:    key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "back out one level")),
		Filter:    key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "filter the inputs (config pane)")),
		Help:      key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "show this help")),
		LiveView:  key.NewBinding(key.WithKeys("L"), key.WithHelp("L", "open the live run overview")),
		Mark:      key.NewBinding(key.WithKeys("m"), key.WithHelp("m", "mark the row a verb acts on (workflows, Live)")),
		Quit:      key.NewBinding(key.WithKeys("q", "ctrl+c"), key.WithHelp("q/ctrl+c", "quit, or close the open dialog")),
		Reload:    key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "reload the focused run list")),
		Reset:     key.NewBinding(key.WithKeys("ctrl+r"), key.WithHelp("ctrl+r", "reset every input to its default (config pane)")),
		Scope:     key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "cycle the Runs scope")),
		PaneLeft:  key.NewBinding(key.WithKeys("h", "left"), key.WithHelp("h/←", "focus the left column")),
		PaneRight: key.NewBinding(key.WithKeys("l", "right"), key.WithHelp("l/→", "focus the right panel")),
		ShiftTab:  key.NewBinding(key.WithKeys("shift+tab"), key.WithHelp("shift+tab", "previous pane")),
		Tab:       key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "next pane")),
		TabNext:   key.NewBinding(key.WithKeys("]"), key.WithHelp("]", "next tab in the right panel")),
		TabPrev:   key.NewBinding(key.WithKeys("["), key.WithHelp("[", "previous tab in the right panel")),
		Up:        key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑/k", "up")),
		ViewLogs:  key.NewBinding(key.WithKeys("v"), key.WithHelp("v", "view logs for the selected entry")),
		Watch:     key.NewBinding(key.WithKeys("w"), key.WithHelp("w", "toggle watch after dispatch")),

		Input0: makeNumberedBinding(0, "input"),
		Input1: makeNumberedBinding(1, "input"),
		Input2: makeNumberedBinding(2, "input"),
		Input3: makeNumberedBinding(3, "input"),
		Input4: makeNumberedBinding(4, "input"),
		Input5: makeNumberedBinding(5, "input"),
		Input6: makeNumberedBinding(6, "input"),
		Input7: makeNumberedBinding(7, "input"),
		Input8: makeNumberedBinding(8, "input"),
		Input9: makeNumberedBinding(9, "input"),

		Workflow0: makeNumberedBinding(0, nameWorkflow),
		Workflow1: makeNumberedBinding(1, nameWorkflow),
		Workflow2: makeNumberedBinding(2, nameWorkflow),
		Workflow3: makeNumberedBinding(3, nameWorkflow),
		Workflow4: makeNumberedBinding(4, nameWorkflow),
		Workflow5: makeNumberedBinding(5, nameWorkflow),
		Workflow6: makeNumberedBinding(6, nameWorkflow),
		Workflow7: makeNumberedBinding(7, nameWorkflow),
		Workflow8: makeNumberedBinding(8, nameWorkflow),
		Workflow9: makeNumberedBinding(9, nameWorkflow),
	}
}

// InputKeys returns the input key bindings in row order, so the returned index
// is the input's own index and `0` reaches the tenth row.
func (k KeyMap) InputKeys() []key.Binding {
	return []key.Binding{
		k.Input1, k.Input2, k.Input3, k.Input4, k.Input5,
		k.Input6, k.Input7, k.Input8, k.Input9, k.Input0,
	}
}

// WorkflowKeys returns all workflow key bindings as a slice indexed 0-9.
func (k KeyMap) WorkflowKeys() []key.Binding {
	return []key.Binding{
		k.Workflow0, k.Workflow1, k.Workflow2, k.Workflow3, k.Workflow4,
		k.Workflow5, k.Workflow6, k.Workflow7, k.Workflow8, k.Workflow9,
	}
}
