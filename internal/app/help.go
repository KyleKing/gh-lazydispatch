package app

import (
	"github.com/kyleking/aragonite/tui/keys"

	"github.com/kyleking/gh-lazydispatch/v2/internal/ui/modal"
)

// HelpText is the shortcut reference as plain text, built from the same keymap
// and registry the help modal reads.
func HelpText() string {
	m := Model{keys: newKeymap(), registry: DefaultRegistry()}

	return modal.PlainHelp(m.helpSections())
}

// helpSections is the keymap's legend for the panes, then every registered command, so the help
// cannot describe a key the application does not bind.
func (m Model) helpSections() []modal.HelpSection {
	var sections []modal.HelpSection

	for _, h := range m.keys.Legend(keys.List) {
		if h.Head {
			sections = append(sections, modal.HelpSection{Title: h.What})

			continue
		}

		last := &sections[len(sections)-1]
		last.Rows = append(last.Rows, modal.HelpRow{Keys: h.Key, Desc: h.What})
	}

	commands := make([]modal.HelpRow, 0, len(m.registry.Commands()))
	for _, command := range m.registry.Commands() {
		commands = append(commands, modal.HelpRow{Keys: commandLeader + command.Name, Desc: command.Description})
	}

	return append(sections, modal.HelpSection{Title: "Commands", Rows: commands})
}
