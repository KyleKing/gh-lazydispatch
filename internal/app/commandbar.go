package app

import (
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/kyleking/aragonite/tui/commandbar"
	"github.com/kyleking/aragonite/tui/keyhint"
	"github.com/kyleking/aragonite/tui/overlay"

	"github.com/kyleking/gh-lazydispatch/v2/internal/ui"
)

// commandLeader opens the command bar. It is a separate grammar from the
// action leader: the bar is a name you type, the menu is a list you read.
const commandLeader = ":"

// StatusMsg carries a one-line result to the footer. A command that answers
// with text rather than a new view says so here.
type StatusMsg struct {
	Text string
	// Err draws the text in the error color.
	Err bool
}

func statusCmd(text string) tea.Cmd {
	return func() tea.Msg { return StatusMsg{Text: text} }
}

func errorCmd(text string) tea.Cmd {
	return func() tea.Msg { return StatusMsg{Text: text, Err: true} }
}

// newCommandInput builds the bar's text input with the modal backgrounds
// stripped, so it sits on the footer rather than painting a block over it.
func newCommandInput() textinput.Model {
	ti := textinput.New()
	ti.Prompt = commandLeader
	ti.Placeholder = "command"

	s := ti.Styles()
	s.Focused.Prompt = s.Focused.Prompt.UnsetBackground()
	s.Focused.Text = s.Focused.Text.UnsetBackground()
	s.Focused.Placeholder = s.Focused.Placeholder.UnsetBackground()
	s.Blurred.Prompt = s.Blurred.Prompt.UnsetBackground()
	s.Blurred.Text = s.Blurred.Text.UnsetBackground()
	ti.SetStyles(s)

	return ti
}

// openCommandBar focuses the bar with an empty line.
func (m *Model) openCommandBar() tea.Cmd {
	m.commandMode = true
	m.status = ""
	m.commandInput.SetValue("")

	return m.commandInput.Focus()
}

func (m *Model) closeCommandBar() {
	m.commandMode = false
	m.commandInput.Blur()
}

// handleCommandKey drives the bar while it has focus. Every key belongs to it
// until it closes, which is what keeps a command name from triggering the
// actions its letters are bound to.
func (m Model) handleCommandKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case keyEsc:
		m.closeCommandBar()

		return m, nil

	case keyEnter:
		line := m.commandInput.Value()
		m.closeCommandBar()

		return m.runCommandLine(line)

	case "ctrl+c":
		return m, tea.Quit

	case "tab":
		m.completeCommandLine()

		return m, nil
	}

	var cmd tea.Cmd
	m.commandInput, cmd = m.commandInput.Update(msg)

	return m, cmd
}

// runCommandLine resolves and runs one typed line.
func (m Model) runCommandLine(line string) (tea.Model, tea.Cmd) {
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return m, nil
	}

	command, found := m.registry.Lookup(fields[0])
	if !found {
		return m, errorCmd("no command matches " + commandLeader + fields[0])
	}

	m.usage.Event(ctxCommand, "command", command.Name)

	return command.Run(m, fields[1:])
}

// completeCommandLine fills in as far as every candidate agrees. Filling only
// the shared prefix is what keeps tab from choosing between two commands on the
// user's behalf. The candidates themselves are drawn from the line as typed.
func (m *Model) completeCommandLine() {
	candidates := m.commandCandidates()
	if len(candidates) == 0 {
		return
	}

	shared := commandbar.CommonPrefix(candidates)
	line := m.commandInput.Value()

	if replaced := commandbar.ReplaceLastWord(line, shared); shared != "" && replaced != line {
		m.commandInput.SetValue(replaced)
		m.commandInput.SetCursor(len(replaced))
	}
}

// commandCandidates are what the line being typed could still become.
func (m Model) commandCandidates() []Candidate {
	candidates, completable := m.registry.Completions(m, m.commandInput.Value())
	if !completable {
		return nil
	}

	return candidates
}

// viewCommandBar renders the typed line, truncated to width.
func (m Model) viewCommandBar(width int) string {
	if !m.commandMode {
		return ""
	}

	return ansi.Truncate(" "+m.commandInput.View(), width, "…")
}

// maxCompletionRows caps the candidate list so a long one scrolls out of view
// rather than covering the screen it is completing for.
const maxCompletionRows = 10

// withCompletions lists the candidates in a box above the bar, from the first
// keystroke, with what each one does.
func (m Model) withCompletions(frame string) string {
	candidates := m.commandCandidates()
	if len(candidates) == 0 {
		return frame
	}

	hints := make([]keyhint.Hint, 0, len(candidates))
	for _, c := range candidates {
		hints = append(hints, keyhint.Hint{Key: c.Name, What: c.Description})
	}

	lines := strings.Split(frame, "\n")
	rows := keyhint.Column(footerStyles(), hints, m.width-completionMargin)
	box := overlay.Box(
		overlay.Styles{Frame: ui.HelpStyle, Elision: ui.HelpStyle},
		"complete", rows, min(len(rows), maxCompletionRows, max(len(lines)-completionChrome, 1)), 0,
	)

	return strings.Join(overlay.Blit(lines, box, 0, max(len(lines)-1-len(box), 0)), "\n")
}

// completionMargin is the width the candidate box spends on its border.
const completionMargin = 4

// completionChrome is the rows the candidate box keeps clear: the footer, and
// the box's own border.
const completionChrome = 3
