package app

import (
	"charm.land/bubbles/v2/key"

	"github.com/kyleking/gh-lazydispatch/v2/internal/ui/modal"
)

// HelpText is the shortcut reference as plain text, built from the same keymap
// and registry the help modal reads.
func HelpText() string {
	m := Model{keys: DefaultKeyMap(), registry: DefaultRegistry()}

	return modal.PlainHelp(m.helpSections())
}

// helpSections groups every binding in the live keymap and every registered
// command, so the help modal cannot describe a key the application does not bind.
func (m Model) helpSections() []modal.HelpSection {
	k := m.keys

	sections := []modal.HelpSection{
		{Title: "Two ways in", Rows: bindingRows(k.Actions, k.Command)},
		{Title: "Navigation", Rows: bindingRows(
			k.Tab, k.ShiftTab, k.Up, k.Down, k.PaneLeft, k.PaneRight, k.TabPrev, k.TabNext, k.Enter, k.Escape,
		)},
		{Title: "Workflows", Rows: append(
			[]modal.HelpRow{
				{Keys: "1-9", Desc: "select workflow by number"},
				{Keys: k.Workflow0.Help().Key, Desc: "show every workflow's runs"},
			},
			bindingRows(k.Mark)...,
		)},
		{Title: "Config pane", Rows: append(
			[]modal.HelpRow{{Keys: "1-9, 0", Desc: "edit input by number"}},
			bindingRows(k.Edit, k.Branch, k.Watch, k.Filter, k.Copy, k.Reset)...,
		)},
		{Title: "Runs and chains", Rows: bindingRows(
			k.Scope, k.Reload, k.ViewLogs, k.Chain, k.LiveView, k.Clear, k.ClearAll,
		)},
	}

	commands := make([]modal.HelpRow, 0, len(m.registry.Commands()))
	for _, command := range m.registry.Commands() {
		commands = append(commands, modal.HelpRow{Keys: commandLeader + command.Name, Desc: command.Description})
	}

	return append(sections,
		modal.HelpSection{Title: "Commands", Rows: commands},
		modal.HelpSection{Title: "Application", Rows: bindingRows(k.Help, k.Quit)},
	)
}

func bindingRows(bindings ...key.Binding) []modal.HelpRow {
	rows := make([]modal.HelpRow, 0, len(bindings))

	for _, b := range bindings {
		help := b.Help()
		rows = append(rows, modal.HelpRow{Keys: help.Key, Desc: help.Desc})
	}

	return rows
}
