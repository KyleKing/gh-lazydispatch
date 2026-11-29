package app

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/kyleking/aragonite/tui/keyhint"
	"github.com/kyleking/aragonite/tui/keys"
	"github.com/kyleking/aragonite/tui/table"

	"github.com/kyleking/gh-lazydispatch/v2/internal/chain"
	"github.com/kyleking/gh-lazydispatch/v2/internal/ui"
	"github.com/kyleking/gh-lazydispatch/v2/internal/ui/modal"
	"github.com/kyleking/gh-lazydispatch/v2/internal/ui/panes"
	"github.com/kyleking/gh-lazydispatch/v2/internal/validation"
	"github.com/kyleking/gh-lazydispatch/v2/internal/workflow"
)

const (
	// ViewsFixedChromeHeight is the vertical space reserved for the status and footer bars.
	viewsFixedChromeHeight = 2

	// FooterBarMargin is the space reserved between the left/right footer segments and the pane edges.
	footerBarMargin = 2

	// PaneContentMargin and cliPreviewMargin/tableColumn widths reserve space for borders and padding.
	paneContentMargin = 8
	cliPreviewMargin  = 10
)

// View implements tea.Model.
func (m Model) View() tea.View {
	if m.width == 0 || m.height == 0 {
		return tea.NewView("Loading...")
	}

	if m.width < MinTerminalWidth || m.height < MinTerminalHeight {
		v := tea.NewView(m.viewTooSmall())
		v.AltScreen = true

		return v
	}

	statusBar := m.viewTopStatusBar()
	footerBar := m.viewFooterBar()

	box := m.layout()

	m.rightPanel.SetSize(box.rightWidth, box.rightHeight)
	m.rightPanel.SetFocused(m.focused == PaneRight)

	promoted := m.promotedDetail(box)

	main := lipgloss.JoinVertical(lipgloss.Left,
		statusBar,
		lipgloss.JoinHorizontal(lipgloss.Top, m.viewLeftColumn(box, promoted != ""), m.rightPanel.View()),
		footerBar,
	)

	content := main

	if m.commandMode {
		content = m.withCompletions(main)
	}

	switch {
	case m.modalStack.HasActive():
		content = m.modalStack.Render(main)
	case promoted != "":
		content = modal.Overlay(main, promoted, m.width, m.height)
	}

	v := tea.NewView(content)
	v.AltScreen = true

	return v
}

func (m Model) viewTooSmall() string {
	msg := fmt.Sprintf(
		"Terminal too small: %dx%d\nMinimum: %dx%d",
		m.width, m.height, MinTerminalWidth, MinTerminalHeight,
	)

	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, msg)
}

// viewLeftColumn stacks the panes that describe what to dispatch: the workflow
// list, the chains built from it, and the configuration the next run carries.
// A repository that configures no chains gets a line naming the feature in
// place of the pane, which is also why the pane is skipped in the focus cycle.
func (m Model) viewLeftColumn(box paneLayout, promoted bool) string {
	stacked := []string{m.viewTopLeftPane(box.leftWidth, box.workflowHeight, promoted)}

	switch {
	case box.chainsHeight > 0:
		m.chains.SetSize(box.leftWidth, box.chainsHeight)
		m.chains.SetFocused(m.focused == PaneChains)
		stacked = append(stacked, m.chains.View())
	case box.chainsHintRows > 0:
		stacked = append(stacked, viewChainsHint(box.leftWidth))
	}

	stacked = append(stacked, m.viewConfigPane(box.leftWidth, box.configHeight))

	return lipgloss.JoinVertical(lipgloss.Left, stacked...)
}

// viewChainsHint stands in for the chains pane where a repository configures
// none, so the feature is named somewhere a reader will see it.
func viewChainsHint(width int) string {
	return ui.HelpStyle.Render(ansi.Truncate(" Chains: none · :chain", width, "…"))
}

// promotedDetail is an input's details where the top-left pane is too short to
// hold them, and empty otherwise. Truncating this view costs the current value
// and the keys, which is the whole of what it is for, so on a terminal that
// cannot spare the rows it overlays the frame instead of losing them.
func (m Model) promotedDetail(box paneLayout) string {
	if m.viewMode != InputDetailMode {
		return ""
	}

	inPane, ok := m.inputDetailContent(box.leftWidth)

	lines := strings.Count(inPane, "\n") + 1
	if !ok || lines <= box.workflowHeight-ui.PaneBorderSize {
		return ""
	}

	// The overlay is not bound by the left column, so its prose wraps wider
	// than the pane's, capped so a line stays readable on a wide terminal.
	content, _ := m.inputDetailContent(min(promotedDetailWidth, modal.OverlayWidth(m.width)))

	return content
}

// promotedDetailWidth caps how wide an overlaid detail wraps its prose.
const promotedDetailWidth = 56

// viewTopLeftPane is the workflow list, or what a selection inside it opened
// in place: an input's details, or a history entry waiting to be applied.
// A detail promoted to an overlay leaves the list drawn underneath it.
func (m Model) viewTopLeftPane(width, height int, promoted bool) string {
	switch m.viewMode {
	case InputDetailMode:
		if !promoted && m.getSelectedInputName() != "" {
			return m.viewInputDetailsPane(width, height)
		}
	case HistoryPreviewMode:
		return m.viewHistoryConfigPane(width, height)
	case WorkflowListMode:
	}

	return m.viewWorkflowPane(width, height)
}

// viewTopStatusBar names the global context: the repository and the ref every dispatch targets,
// and a chain's progress while one runs. What each pane holds is reported by
// that pane, so nothing here repeats a count the tab bar already carries.
func (m Model) viewTopStatusBar() string {
	var parts []string

	if m.repo != "" {
		parts = append(parts, m.repo)
	}

	if m.branch != "" {
		parts = append(parts, m.branch)
	}

	if m.chainExecutor != nil {
		state := m.chainExecutor.State()
		if state.Status == chain.ChainRunning {
			parts = append(parts, fmt.Sprintf("Chain: %s (%d/%d)",
				state.ChainName,
				state.CurrentStep+1,
				len(state.StepStatuses)))
		}
	}

	right := "lazydispatch"
	left := ansi.Truncate(strings.Join(parts, "  "), max(m.width-len(right)-footerBarMargin-1, 0), "…")

	padding := m.width - ansi.StringWidth(left) - len(right) - footerBarMargin
	if padding < 1 {
		padding = 1
	}

	return ui.HelpStyle.Render(" " + left + strings.Repeat(" ", padding) + right + " ")
}

func (m Model) viewFooterBar() string {
	pinned := keyhint.Pinned(footerStyles(), m.footerPinned())
	room := m.width - 1 - ansi.StringWidth(pinned) - len(footerGap)

	switch {
	case m.commandMode:
		return m.alongsidePinned(m.viewCommandBar(max(room, 0)), pinned)
	case m.status != "":
		style := ui.HelpStyle
		if m.statusErr {
			style = ui.ErrorStyle
		}

		return m.alongsidePinned(style.Render(" "+ansi.Truncate(m.status, max(room, 0), "…")), pinned)
	case len(m.matcher.Pending()) > 0:
		prefix := strings.Join(m.matcher.Pending(), "")

		return ui.HelpStyle.Render(" " + prefix + "  " + keyhint.Fit(
			footerStyles(), m.keys.Next(keys.List, m.matcher.Pending()), m.width-len(prefix)-footerMargin))
	}

	hints := append(m.footerLeaders(), m.footerHints()...)
	hints = append(hints, m.footerPinned()...)

	return ui.HelpStyle.Render(" ") + keyhint.Fit(footerStyles(), hints, m.width-1)
}

// footerMargin is the cells a footer line spends on its own padding.
const footerMargin = 4

// alongsidePinned right-aligns the pinned hints against what the footer is
// saying, so a status or a typed command never hides help and quit.
func (m Model) alongsidePinned(left, pinned string) string {
	gap := m.width - ansi.StringWidth(left) - ansi.StringWidth(pinned) - 1
	if gap < 1 {
		return ansi.Truncate(left, m.width, "")
	}

	return left + strings.Repeat(" ", gap) + pinned + " "
}

func footerStyles() keyhint.Styles {
	return keyhint.Styles{Key: ui.HelpStyle, Text: ui.HelpStyle, Gap: "  "}
}

// footerGap separates the pinned hints from a typed line or a status.
const footerGap = "   "

// hint is action's footer hint as the keymap words it, so a key that moves changes the footer
// with it.
func (m Model) hint(action string) keyhint.Hint {
	h, _ := m.keys.Hint(action)

	return h
}

// footerPinned are the hints a tight footer sheds last: everything else is
// reachable through help or the leaders, and the way out must stay.
func (m Model) footerPinned() []keyhint.Hint {
	help, quit := m.hint(keys.ActionHelp), m.hint(keys.ActionQuit)
	help.Pin, quit.Pin = true, true

	return []keyhint.Hint{help, quit}
}

// footerLeaders open the two ways to every other verb, so they outlast the
// hints naming one pane's keys.
func (m Model) footerLeaders() []keyhint.Hint {
	leaders := []keyhint.Hint{m.hint(keys.ActionSwitchPane), m.hint(actionActions), m.hint(keys.ActionPalette)}
	for i := range leaders {
		leaders[i].Priority = leaderPriority
	}

	return leaders
}

// leaderPriority outranks the zero Priority of a pane's own hints.
const leaderPriority = 1

// Hints repeated across panes, so the same key reads the same wherever it is
// offered.
var hintSelect = keyhint.Hint{Key: "j/k", What: "select"}

// footerHints are the keys worth naming for whatever has focus. They are the
// droppable half of the footer, so each is short and the most useful comes
// first.
func (m Model) footerHints() []keyhint.Hint {
	run := m.hint(actionOpen)

	switch m.focused {
	case PaneWorkflows:
		return []keyhint.Hint{run, m.hint(string(keys.TickCheck)), hintSelect}
	case PaneChains:
		run.What = "run chain"

		return []keyhint.Hint{run, hintSelect}
	case PaneConfig:
		return []keyhint.Hint{run, {Key: "1-0", What: "edit"}, m.hint(keys.ActionSearch)}
	case PaneRight:
		return m.rightPanelHints()
	}

	return nil
}

func (m Model) rightPanelHints() []keyhint.Hint {
	enter := func(what string) keyhint.Hint {
		h := m.hint(actionOpen)
		h.What = what

		return h
	}

	if m.rightPanel.Detail() != nil {
		return []keyhint.Hint{enter("steps"), {Key: keyEsc, What: "back"}, m.hint(actionViewLogs)}
	}

	tabs := keyhint.Hint{Key: m.hint(actionTabPrev).Key + "/" + m.hint(actionTabNext).Key, What: "tab"}
	reload := m.hint(keys.ActionReload)
	timeline := enter("timeline")

	switch m.rightPanel.ActiveTab() {
	case panes.TabHistory:
		return []keyhint.Hint{tabs, hintSelect, enter("apply")}
	case panes.TabLive:
		return []keyhint.Hint{tabs, hintSelect, m.hint(string(keys.TickCheck)), timeline}
	case panes.TabFlaky:
		return []keyhint.Hint{tabs, hintSelect, reload, timeline}
	case panes.TabRuns:
		open := timeline
		if m.rightPanel.Runs().Scope() != panes.ScopeBranch {
			open = enter("runs")
		}

		return []keyhint.Hint{tabs, hintSelect, m.hint(actionRunScope), reload, open}
	}

	return nil
}

func (m Model) viewInputDetailsPane(width, height int) string {
	content, ok := m.inputDetailContent(width)
	if !ok {
		return m.viewWorkflowPane(width, height)
	}

	return ui.PaneBox(width, height, m.focused == PaneWorkflows, content)
}

// inputDetailContent is the selected input's details, and false where no input
// resolves and the pane falls back to the workflow list.
func (m Model) inputDetailContent(width int) (string, bool) {
	selectedName := m.getSelectedInputName()
	if selectedName == "" {
		return "", false
	}

	wf := m.SelectedWorkflow()
	if wf == nil {
		return "", false
	}

	input, ok := wf.GetInputs()[selectedName]
	if !ok {
		return "", false
	}

	var content strings.Builder

	content.WriteString(ui.TitleStyle.Render(m.leftPaneTitle()))
	content.WriteString("\n\n")

	_renderInputHeader(&content, selectedName, input.Required)
	_renderInputType(&content, input.InputType())
	_renderInputOptions(&content, input.InputType(), input.Options)
	_renderInputDescription(&content, input.Description, width)
	_renderInputValues(&content, m.inputs[selectedName], input.Default)

	content.WriteString("\n\n")
	content.WriteString(ui.HelpStyle.Render("[Esc] back  [e] edit"))

	return content.String(), true
}

func _renderInputHeader(content *strings.Builder, name string, required bool) {
	content.WriteString(ui.TitleStyle.Render(name))

	if required {
		content.WriteString(" ")
		content.WriteString(ui.SelectedStyle.Render("(required)"))
	}

	content.WriteString("\n\n")
}

func _renderInputType(content *strings.Builder, inputType string) {
	content.WriteString(ui.SubtitleStyle.Render("Type: "))
	content.WriteString(ui.NormalStyle.Render(inputType))
	content.WriteString("\n")
}

func _renderInputOptions(content *strings.Builder, inputType string, options []string) {
	if inputType != inputTypeChoice || len(options) == 0 {
		return
	}

	content.WriteString("\n")
	content.WriteString(ui.SubtitleStyle.Render("Options:"))
	content.WriteString("\n")

	for _, opt := range options {
		content.WriteString("  - ")
		content.WriteString(ui.NormalStyle.Render(opt))
		content.WriteString("\n")
	}
}

func _renderInputDescription(content *strings.Builder, description string, width int) {
	if description == "" {
		return
	}

	content.WriteString("\n")
	content.WriteString(ui.SubtitleStyle.Render("Description:"))
	content.WriteString("\n")

	wrapped := _wordWrap(description, width-paneContentMargin)
	content.WriteString(ui.NormalStyle.Render(wrapped))
	content.WriteString("\n")
}

func _renderInputValues(content *strings.Builder, current, defaultVal string) {
	content.WriteString("\n")
	content.WriteString(ui.SubtitleStyle.Render("Current: "))
	content.WriteString(ui.RenderEmptyValue(current))

	content.WriteString("\n")
	content.WriteString(ui.SubtitleStyle.Render("Default: "))
	content.WriteString(ui.RenderEmptyValue(defaultVal))
}

func (m Model) leftPaneTitle() string {
	switch m.viewMode {
	case InputDetailMode:
		return "Workflows > Input"
	case HistoryPreviewMode:
		return "Workflows > Preview"
	default:
		return paneWorkflows
	}
}

func (m Model) viewWorkflowPane(width, height int) string {
	maxLineWidth := width - paneContentMargin - 1
	first, last := ui.ScrollWindow(m.selectedWorkflow, len(m.workflows), height-workflowPaneChrome)

	title := ui.TitleStyle.Render(m.leftPaneTitle()) +
		ui.RenderScrollIndicator(last < len(m.workflows), first > 0)

	var content strings.Builder

	// The pseudo-entry above the workflows leaves history unfiltered and widens
	// the pass-rate view to every workflow; `0` returns to it.
	allLine := " all workflows"
	if m.selectedWorkflow == -1 {
		content.WriteString(ui.CursorStyle(m.focused == PaneWorkflows).Render("> " + allLine))
	} else {
		content.WriteString(ui.TableDefaultStyle.Render("  " + allLine))
	}

	for i := first; i < last; i++ {
		wf := m.workflows[i]

		name := wf.Name
		if name == "" {
			name = wf.Filename
		}

		line := ui.MarkGlyph(m.markedWorkflows.Has(wf.Filename)) + table.Truncate(name, maxLineWidth)

		content.WriteString("\n")

		if i == m.selectedWorkflow {
			content.WriteString(ui.CursorStyle(m.focused == PaneWorkflows).Render("> " + line))
		} else {
			content.WriteString(ui.NormalStyle.Render("  " + line))
		}
	}

	return ui.PaneBox(width, height, m.focused == PaneWorkflows, title+"\n"+content.String())
}

// workflowPaneChrome is the vertical space the workflow pane spends on its
// border, title, and the "all workflows" pseudo-entry.
const workflowPaneChrome = 4

func (m Model) viewHistoryConfigPane(width, height int) string {
	var content strings.Builder

	content.WriteString(ui.TitleStyle.Render(m.leftPaneTitle()))
	content.WriteString("\n\n")

	if m.previewingHistoryEntry == nil {
		content.WriteString(ui.SubtitleStyle.Render("No history entry selected"))
		return ui.PaneBox(width, height, m.focused == PaneWorkflows, content.String())
	}

	entry := m.previewingHistoryEntry

	content.WriteString(ui.SubtitleStyle.Render("Branch: "))
	content.WriteString(ui.NormalStyle.Render(entry.Branch))
	content.WriteString("\n\n")

	var currentWorkflow *workflow.File
	if m.selectedWorkflow >= 0 && m.selectedWorkflow < len(m.workflows) {
		currentWorkflow = &m.workflows[m.selectedWorkflow]
	}

	var validationErrors []validation.ConfigValidationError
	if currentWorkflow != nil {
		validationErrors = validation.ValidateHistoryConfig(entry, currentWorkflow)
	}

	errorMap := make(map[string]validation.ConfigValidationError)
	for _, err := range validationErrors {
		errorMap[err.HistoricalName] = err
	}

	if len(entry.Inputs) == 0 {
		content.WriteString(ui.SubtitleStyle.Render("No inputs"))
	} else {
		content.WriteString(ui.SubtitleStyle.Render("Inputs:"))
		content.WriteString("\n")

		for k, v := range entry.Inputs {
			content.WriteString("  ")

			if err, hasError := errorMap[k]; hasError {
				content.WriteString(ui.TableItalicStyle.Render("! "))
				content.WriteString(ui.TableDefaultStyle.Render(k))
				content.WriteString(": ")
				content.WriteString(ui.TableDefaultStyle.Render(ui.FormatEmptyValue(v)))
				content.WriteString(" ")
				content.WriteString(ui.SubtitleStyle.Render("("))

				switch err.Status {
				case validation.StatusValid:
					// unreachable: errorMap only contains entries with a non-valid status
				case validation.StatusMissing:
					content.WriteString(ui.SubtitleStyle.Render("missing"))
				case validation.StatusTypeChanged:
					content.WriteString(ui.SubtitleStyle.Render("type changed"))
				case validation.StatusOptionsChanged:
					content.WriteString(ui.SubtitleStyle.Render("invalid option"))
				}

				content.WriteString(ui.SubtitleStyle.Render(")"))
			} else {
				content.WriteString(ui.NormalStyle.Render(k))
				content.WriteString(": ")
				content.WriteString(ui.RenderEmptyValue(v))
			}

			content.WriteString("\n")
		}
	}

	content.WriteString("\n")

	if len(validationErrors) > 0 {
		content.WriteString(ui.HelpStyle.Render("[Enter] apply & run  [a] remap  [Esc] back"))
	} else {
		content.WriteString(ui.HelpStyle.Render("[Enter] apply & run  [Esc] back"))
	}

	return ui.PaneBox(width, height, m.focused == PaneWorkflows, content.String())
}

func (m Model) viewConfigPane(width, height int) string {
	var content strings.Builder

	content.WriteString(ui.TitleStyle.Render("Configuration"))
	content.WriteString("\n\n")

	if m.selectedWorkflow < 0 || m.selectedWorkflow >= len(m.workflows) {
		content.WriteString(ui.SubtitleStyle.Render("Select a workflow"))
		return ui.PaneBox(width, height, m.focused == PaneConfig, content.String())
	}

	content.WriteString(m.configHeaderLine(width - ui.PaneBorderSize))
	content.WriteString("\n")

	if m.filterText != "" {
		content.WriteString(ui.SubtitleStyle.Render("Filter: /" + m.filterText))
		content.WriteString("\n")
	}

	room := width - ui.PaneBorderSize
	layout := ui.FitColumns(ui.ConfigColumnsFor(room), room, ui.RowGutterWidth)

	content.WriteString("\n")
	content.WriteString(m.renderTableHeader(layout))
	content.WriteString("\n")
	content.WriteString(m.renderTableRows(layout, height))

	content.WriteString("\n\n")
	content.WriteString(ui.SubtitleStyle.Render("Command ([Y] copy):"))
	content.WriteString("\n")

	cliCmd := m.buildCLIString()
	maxCmdWidth := room

	// The command's tail carries the inputs, which is the half a reader checks.
	if maxCmdWidth > 0 {
		cliCmd = table.TruncateLeft(cliCmd, maxCmdWidth)
	}

	content.WriteString(ui.CLIPreviewStyle.Render(cliCmd))

	return ui.PaneBox(width, height, m.focused == PaneConfig, content.String())
}

// configHeaderLine spells the branch and the toggles on one line, dropping
// segments from the right rather than wrapping. A wrapped line costs the config
// pane a row it did not budget for, and the branch is the segment worth keeping
// because it is what the dispatch targets.
func (m Model) configHeaderLine(width int) string {
	branch := m.branch
	if branch == "" {
		branch = "(not set)"
	}

	watch := "off"
	if m.watchRun {
		watch = "on"
	}

	head := ui.TitleStyle.Render("Branch") + ": [b b] "
	headWidth := ansi.StringWidth("Branch: [b b] ")

	tails := []string{"  Watch: [w] " + watch, "  [R] reset"}
	room := width - headWidth - ansi.StringWidth(branch)

	kept := ""

	for _, tail := range tails {
		if ansi.StringWidth(kept+tail) > room {
			break
		}

		kept += tail
	}

	return head + table.TruncateLeft(branch, max(width-headWidth-ansi.StringWidth(kept), minBranchWidth)) + kept
}

// minBranchWidth is the narrowest a truncated branch name still says which
// branch it is.
const minBranchWidth = 8

func (Model) renderTableHeader(layout table.Layout) string {
	return ui.TableHeader(layout, ui.RowGutterWidth)
}

func (m Model) renderTableRows(layout table.Layout, height int) string {
	var rows strings.Builder

	wf := m.SelectedWorkflow()
	if wf == nil {
		return ""
	}

	wfInputs := wf.GetInputs()

	visibleRows := height - configPaneChrome
	if visibleRows < len(m.filteredInputs) {
		// The scroll indicator costs a row, and it only appears once there is
		// something off screen to point at.
		visibleRows--
	}

	if visibleRows < 1 {
		visibleRows = 1
	}

	scrollOffset, visibleEnd := ui.ScrollWindow(m.selectedInput, len(m.filteredInputs), visibleRows)

	for i := scrollOffset; i < visibleEnd; i++ {
		name := m.filteredInputs[i]
		input := wfInputs[name]
		val := m.inputs[name]

		numStr := _formatRowNumber(i)

		reqStr := " "
		if input.Required {
			reqStr = "x"
		}

		valueDisplay := ui.FormatEmptyValue(val)
		isSpecialValue := val == ""

		defaultDisplay := ui.FormatEmptyValue(input.Default)

		isSelected := i == m.selectedInput
		isDimmed := val == input.Default

		indicator := "  "
		if isSelected {
			indicator = "> "
		}

		row := indicator + ui.TableRow(layout, map[string]string{
			"num":         numStr,
			"req":         reqStr,
			ui.ColKeyName: name,
			"value":       valueDisplay,
			"default":     defaultDisplay,
		})

		rowStyle := ui.TableRowStyle

		switch {
		case isSelected:
			rowStyle = ui.CursorStyle(m.focused == PaneConfig)
		case isDimmed:
			rowStyle = ui.TableDimmedStyle
		case isSpecialValue:
			rowStyle = ui.TableItalicStyle
		}

		rows.WriteString(rowStyle.Render(row))

		if i < visibleEnd-1 {
			rows.WriteString("\n")
		}
	}

	if scrollOffset > 0 || visibleEnd < len(m.filteredInputs) {
		rows.WriteString("\n")
		rows.WriteString(ui.RenderScrollIndicator(visibleEnd < len(m.filteredInputs), scrollOffset > 0))
	}

	return rows.String()
}
