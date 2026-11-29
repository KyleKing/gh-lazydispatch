package modal

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/kyleking/gh-lazydispatch/v2/internal/ui"
)

// HelpModal displays keyboard shortcuts and help.
type HelpModal struct {
	keys     helpKeyMap
	sections []HelpSection
	done     bool
	offset   int
	height   int
}

type helpKeyMap struct {
	Close key.Binding
	Down  key.Binding
	Up    key.Binding
}

func defaultHelpKeyMap() helpKeyMap {
	return helpKeyMap{
		Close: key.NewBinding(key.WithKeys("esc", "?", "q")),
		Down:  key.NewBinding(key.WithKeys("down", "j")),
		Up:    key.NewBinding(key.WithKeys("up", "k")),
	}
}

// NewHelpModal creates a help modal listing sections.
func NewHelpModal(sections []HelpSection) *HelpModal {
	return &HelpModal{
		keys:     defaultHelpKeyMap(),
		sections: sections,
	}
}

// SetSize records how many content lines the modal has room for.
func (m *HelpModal) SetSize(_, height int) {
	m.height = height
	m.clampOffset()
}

// Update handles input for the help modal.
func (m *HelpModal) Update(msg tea.Msg) (Context, tea.Cmd) {
	keyMsg, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}

	switch {
	case key.Matches(keyMsg, m.keys.Close):
		m.done = true
	case key.Matches(keyMsg, m.keys.Down):
		m.offset++
		m.clampOffset()
	case key.Matches(keyMsg, m.keys.Up):
		m.offset--
		m.clampOffset()
	}

	return m, nil
}

// helpFooterHeight is the blank line plus the footer hint that sit under the
// scrolling body.
const helpFooterHeight = 2

func (m *HelpModal) clampOffset() {
	maxOffset := len(m.helpLines()) - m.bodyHeight()
	if m.offset > maxOffset {
		m.offset = maxOffset
	}

	if m.offset < 0 {
		m.offset = 0
	}
}

// bodyHeight is how many shortcut lines fit, or all of them when the modal has
// not been sized yet.
func (m *HelpModal) bodyHeight() int {
	if m.height <= helpFooterHeight {
		return len(m.helpLines())
	}

	return m.height - helpFooterHeight
}

// View renders the help modal.
func (m *HelpModal) View() string {
	lines := m.helpLines()
	body := m.bodyHeight()

	footer := "[?] close"

	if body < len(lines) {
		end := m.offset + body
		if end > len(lines) {
			end = len(lines)
		}

		lines = lines[m.offset:end]
		footer = "[j/k] scroll  [?] close"
	}

	return strings.Join(lines, "\n") + "\n\n" + ui.HelpStyle.Render(footer)
}

// HelpSection is one titled group of shortcuts in the help modal.
type HelpSection struct {
	Title string
	Rows  []HelpRow
}

// HelpRow is one shortcut and what it does.
type HelpRow struct {
	Keys string
	Desc string
}

// keyColumn is the width the keys column is padded to.
const keyColumn = 18

func (r HelpRow) line() string {
	return fmt.Sprintf("%-*s %s", keyColumn, r.Keys, r.Desc)
}

func (m *HelpModal) helpLines() []string {
	lines := []string{ui.TitleStyle.Render("Keyboard Shortcuts")}

	for _, section := range m.sections {
		lines = append(lines, "", ui.SubtitleStyle.Render(section.Title))
		for _, row := range section.Rows {
			lines = append(lines, "  "+row.line())
		}
	}

	return lines
}

// PlainHelp renders sections as unstyled text for a caller with no terminal UI.
func PlainHelp(sections []HelpSection) string {
	var b strings.Builder

	for i, section := range sections {
		if i > 0 {
			b.WriteString("\n")
		}

		b.WriteString(section.Title + ":\n")

		for _, row := range section.Rows {
			b.WriteString("  " + row.line() + "\n")
		}
	}

	return b.String()
}

// IsDone returns true if the modal is finished.
func (m *HelpModal) IsDone() bool {
	return m.done
}

// Result returns nil for help modal.
func (*HelpModal) Result() any {
	return nil
}
