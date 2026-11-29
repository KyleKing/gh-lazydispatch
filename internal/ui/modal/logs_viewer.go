package modal

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/kyleking/aragonite/tui/keys"

	"github.com/kyleking/gh-lazydispatch/v2/internal/github"
	"github.com/kyleking/gh-lazydispatch/v2/internal/logs"
	"github.com/kyleking/gh-lazydispatch/v2/internal/ui"
)

const (
	// The viewport sits inside the modal's border and padding, then under the
	// title, filter line, and footer this modal draws itself.
	logsViewportWidthMargin  = modalChromeHorizontal
	logsViewportHeightMargin = modalChromeVertical + 6

	// NearBottomThreshold is how many lines from the end still count as "at the bottom"
	// for auto-scroll purposes.
	nearBottomThreshold = 3

	minutesPerHour   = 60
	secondsPerMinute = 60

	// PanesHeightDivisor centers a match by offsetting half the visible viewport height.
	panesHeightDivisor = 2
)

// actionFilterLevel and actionCase are the viewer's own actions that the moved keys point to.
const (
	actionFilterLevel = "filter-level"
	actionCase        = "case"
)

// foldKeymap is the viewer's chords (the family's fold page) and the keys whose job moved onto them,
// which answer with where it went for one release.
//
//nolint:gochecknoglobals // built once from fixed tables.
var foldKeymap = newFoldKeymap()

func newFoldKeymap() *keys.Keymap {
	folds := slices.DeleteFunc(keys.Folds(), func(b keys.Binding) bool {
		return !slices.Contains([]string{keys.ActionFoldToggle, keys.ActionFoldOpenAll, keys.ActionFoldAll}, b.Action)
	})

	own := []keys.Binding{
		{Action: actionFilterLevel, Keys: []string{"f"}, What: "cycle the filter level", Short: "filter"},
		{Action: actionCase, Keys: []string{"c"}, What: "toggle case sensitivity", Short: "case"},
	}

	moves := keys.Moves{
		"C":     keys.ActionFoldAll,
		"E":     keys.ActionFoldOpenAll,
		"a":     actionFilterLevel,
		"i":     actionCase,
		"space": keys.ActionFoldToggle,
	}

	km, err := keys.Merge(folds, slices.Concat(own, moves.Bindings()), nil)
	if err != nil {
		panic(err)
	}

	return km
}

// MatchLocation tracks the position of a search match in the rendered viewport.
type MatchLocation struct {
	StepIndex  int // index in filtered.Steps
	EntryIndex int // index in step.Entries
	LineNumber int // line number in viewport content (0-based)
}

// LogsViewerModal displays workflow logs in a unified view with collapsible sections.
type LogsViewerModal struct {
	startTime      time.Time
	lastUpdateTime time.Time
	filtered       *logs.FilteredResult
	filter         *logs.Filter
	filterCfg      *logs.FilterConfig
	collapsedSteps map[int]bool
	runLogs        *logs.RunLogs
	liveStatus     string
	exportStatus   string
	folds          *keys.Matcher
	keys           logsViewerKeyMap
	matches        []MatchLocation
	searchInput    textinput.Model
	viewport       viewport.Model
	width          int
	height         int
	currentMatch   int
	streamRunID    int64
	isStreaming    bool
	autoScroll     bool
	done           bool
	searchMode     bool
}

type logsViewerKeyMap struct {
	Close               key.Binding
	Search              key.Binding
	ToggleFilter        key.Binding
	NextMatch           key.Binding
	PrevMatch           key.Binding
	ExitSearch          key.Binding
	ToggleStep          key.Binding
	QuickFilterWarnings key.Binding
	QuickFilterErrors   key.Binding
	ToggleCaseSensitive key.Binding
	ToggleAutoScroll    key.Binding
	Export              key.Binding
}

func defaultLogsViewerKeyMap() logsViewerKeyMap {
	return logsViewerKeyMap{
		Close:               key.NewBinding(key.WithKeys("esc", "q")),
		Search:              key.NewBinding(key.WithKeys("/")),
		ToggleFilter:        key.NewBinding(key.WithKeys("f")),
		NextMatch:           key.NewBinding(key.WithKeys("n")),
		PrevMatch:           key.NewBinding(key.WithKeys("N")),
		ExitSearch:          key.NewBinding(key.WithKeys("esc")),
		ToggleStep:          key.NewBinding(key.WithKeys("enter")),
		QuickFilterWarnings: key.NewBinding(key.WithKeys("w")),
		QuickFilterErrors:   key.NewBinding(key.WithKeys("e")),
		ToggleCaseSensitive: key.NewBinding(key.WithKeys("c")),
		ToggleAutoScroll:    key.NewBinding(key.WithKeys("s")),
		Export:              key.NewBinding(key.WithKeys("x")),
	}
}

// NewLogsViewerModal creates a new unified logs viewer modal.
func NewLogsViewerModal(runLogs *logs.RunLogs, width, height int) *LogsViewerModal {
	filterCfg := logs.NewFilterConfig()
	//nolint:errcheck // NewFilterConfig's defaults (no regex) never produce a compile error
	filter, _ := logs.NewFilter(filterCfg)
	filtered := filter.Apply(runLogs)

	vp := viewport.New(
		viewport.WithWidth(width-logsViewportWidthMargin), viewport.WithHeight(height-logsViewportHeightMargin),
	)
	vp.SetContent("")

	searchInput := textinput.New()
	searchInput.Placeholder = "Search logs..."
	searchInput.CharLimit = 100

	// Find earliest timestamp to use as start time
	startTime := time.Now()

	for _, step := range runLogs.AllSteps() {
		for _, entry := range step.Entries {
			if entry.Timestamp.Before(startTime) {
				startTime = entry.Timestamp
			}
		}
	}

	m := &LogsViewerModal{
		folds:          keys.NewMatcher(foldKeymap),
		runLogs:        runLogs,
		filtered:       filtered,
		filter:         filter,
		filterCfg:      filterCfg,
		viewport:       vp,
		searchInput:    searchInput,
		collapsedSteps: make(map[int]bool),
		searchMode:     false,
		keys:           defaultLogsViewerKeyMap(),
		width:          width,
		height:         height,
		startTime:      startTime,
		matches:        []MatchLocation{},
		currentMatch:   -1,
	}

	m.updateViewportContent()

	return m
}

// NewLogsViewerModalWithError creates a logs viewer pre-filtered for errors.
func NewLogsViewerModalWithError(runLogs *logs.RunLogs, width, height int) *LogsViewerModal {
	m := NewLogsViewerModal(runLogs, width, height)
	m.filterCfg.Level = logs.FilterErrors
	m.applyFilter()

	return m
}

// SetSize resizes the viewport and re-wraps its content. The stack calls this
// on every terminal resize; the modal never sees a tea.WindowSizeMsg, because
// Update routes those before the stack is reached.
func (m *LogsViewerModal) SetSize(width, height int) {
	m.width = width
	m.height = height
	m.viewport.SetWidth(width - logsViewportWidthMargin)
	m.viewport.SetHeight(height - logsViewportHeightMargin)
	m.updateViewportContent()
}

// Update handles input for the logs viewer modal.
func (m *LogsViewerModal) Update(msg tea.Msg) (Context, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.SetSize(msg.Width, msg.Height)

	case tea.KeyPressMsg:
		if m.searchMode {
			return m.handleSearchInput(msg)
		}

		if model, cmd, handled := m.handleViewerKey(msg); handled {
			return model, cmd
		}
	}

	var cmd tea.Cmd
	m.viewport, cmd = m.viewport.Update(msg)

	return m, cmd
}

// handleViewerKey handles the logs viewer's non-search key bindings.
func (m *LogsViewerModal) handleViewerKey(msg tea.KeyPressMsg) (Context, tea.Cmd, bool) {
	if handled := m.handleChord(msg); handled {
		return m, nil, true
	}

	switch {
	case key.Matches(msg, m.keys.Close):
		m.done = true
		return m, nil, true

	case key.Matches(msg, m.keys.Search):
		m.searchMode = true
		m.searchInput.Focus()

		return m, textinput.Blink, true

	case key.Matches(msg, m.keys.ToggleFilter):
		m.cycleFilterLevel()
		return m, nil, true

	case key.Matches(msg, m.keys.QuickFilterWarnings):
		m.filterCfg.Level = logs.FilterWarnings
		m.applyFilter()

		return m, nil, true

	case key.Matches(msg, m.keys.QuickFilterErrors):
		m.filterCfg.Level = logs.FilterErrors
		m.applyFilter()

		return m, nil, true

	case key.Matches(msg, m.keys.ToggleCaseSensitive):
		m.filterCfg.CaseSensitive = !m.filterCfg.CaseSensitive
		if m.filterCfg.SearchTerm != "" {
			m.applyFilter()
		}

		return m, nil, true

	case key.Matches(msg, m.keys.NextMatch):
		m.jumpToNextMatch()
		return m, nil, true

	case key.Matches(msg, m.keys.PrevMatch):
		m.jumpToPrevMatch()
		return m, nil, true
	}

	return m.handleSectionKey(msg)
}

// handleChord runs a fold chord, answers a key whose job moved with where it went, and waits on a
// prefix. It reports whether the press was one of those.
func (m *LogsViewerModal) handleChord(msg tea.KeyPressMsg) bool {
	match := m.folds.Feed(keys.View, msg.String())

	if match.Pending || match.Canceled {
		return true
	}

	if moved, ok := foldKeymap.Move(match.Action); ok {
		m.exportStatus = moved.Notice

		return true
	}

	switch match.Action {
	case keys.ActionFoldToggle:
		m.toggleStepAtCursor()
	case keys.ActionFoldOpenAll:
		m.expandAll()
	case keys.ActionFoldAll:
		m.collapseAll()
	default:
		return false
	}

	return true
}

// handleSectionKey handles the keys that reshape the view rather than the
// filter: section folding, auto-scroll, and export.
func (m *LogsViewerModal) handleSectionKey(msg tea.KeyPressMsg) (Context, tea.Cmd, bool) {
	switch {
	case key.Matches(msg, m.keys.ToggleStep):
		m.toggleStepAtCursor()
		return m, nil, true

	case key.Matches(msg, m.keys.ToggleAutoScroll):
		m.toggleAutoScroll()
		return m, nil, true

	case key.Matches(msg, m.keys.Export):
		m.exportMarkdown()
		return m, nil, true
	}

	return m, nil, false
}

// handleSearchInput processes input when in search mode.
func (m *LogsViewerModal) handleSearchInput(msg tea.KeyPressMsg) (Context, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.ExitSearch):
		m.searchMode = false
		m.searchInput.Blur()

		return m, nil

	case msg.Code == tea.KeyEnter:
		m.filterCfg.SearchTerm = m.searchInput.Value()
		m.applyFilter()
		m.searchMode = false
		m.searchInput.Blur()

		return m, nil
	}

	var cmd tea.Cmd
	m.searchInput, cmd = m.searchInput.Update(msg)

	return m, cmd
}

// toggleStepAtCursor toggles the collapsed state of the step under the cursor.
func (m *LogsViewerModal) toggleStepAtCursor() {
	// This is a simplified implementation
	// In a real implementation, track cursor position and toggle the appropriate step
	if len(m.filtered.Steps) > 0 {
		stepIdx := 0 // Would determine from cursor position
		m.collapsedSteps[stepIdx] = !m.collapsedSteps[stepIdx]
		m.updateViewportContent()
	}
}

// collapsedStepLines is the height of a collapsed step: its header and the
// blank line after it.
const collapsedStepLines = 2

// FocusStep collapses every step but the one named and scrolls to it, which is
// what opening a log from a step in the timeline asks for: the whole run's log,
// open on the step that was on screen. It reports whether the step was found.
func (m *LogsViewerModal) FocusStep(stepName string) bool {
	target := -1

	for i, step := range m.filtered.Steps {
		if step.StepName == stepName {
			target = i

			break
		}
	}

	if target < 0 {
		return false
	}

	m.collapseAll()

	m.collapsedSteps[target] = false
	m.updateViewportContent()

	// Every step before the target is collapsed to a header and a blank line.
	m.viewport.SetYOffset(collapsedStepLines * target)

	return true
}

// expandAll expands all step sections.
func (m *LogsViewerModal) expandAll() {
	m.collapsedSteps = make(map[int]bool)
	m.updateViewportContent()
}

// collapseAll collapses all step sections.
func (m *LogsViewerModal) collapseAll() {
	for i := range m.filtered.Steps {
		m.collapsedSteps[i] = true
	}

	m.updateViewportContent()
}

// cycleFilterLevel cycles through filter levels: all -> errors -> warnings -> all.
func (m *LogsViewerModal) cycleFilterLevel() {
	switch m.filterCfg.Level {
	case logs.FilterAll, logs.FilterCustom:
		m.filterCfg.Level = logs.FilterErrors
	case logs.FilterErrors:
		m.filterCfg.Level = logs.FilterWarnings
	case logs.FilterWarnings:
		m.filterCfg.Level = logs.FilterAll
	}

	m.applyFilter()
}

// applyFilter reapplies the current filter configuration.
func (m *LogsViewerModal) applyFilter() {
	filter, err := logs.NewFilter(m.filterCfg)
	if err != nil {
		return
	}

	m.filter = filter
	m.filtered = filter.Apply(m.runLogs)
	m.buildMatchIndex()
	m.currentMatch = -1
	m.updateViewportContent()
}

// buildMatchIndex builds a list of all match locations in the filtered results.
func (m *LogsViewerModal) buildMatchIndex() {
	m.matches = []MatchLocation{}

	if m.filterCfg.SearchTerm == "" {
		return
	}

	lineNumber := 0
	for stepIdx, step := range m.filtered.Steps {
		// Step header line
		lineNumber++

		// Only count entry lines if step is not collapsed
		if !m.collapsedSteps[stepIdx] {
			for entryIdx, entry := range step.Entries {
				if len(entry.Matches) > 0 {
					m.matches = append(m.matches, MatchLocation{
						StepIndex:  stepIdx,
						EntryIndex: entryIdx,
						LineNumber: lineNumber,
					})
				}

				lineNumber++
			}
		}

		// Empty line after step
		lineNumber++
	}
}

// jumpToNextMatch scrolls to the next search match.
func (m *LogsViewerModal) jumpToNextMatch() {
	if len(m.matches) == 0 {
		return
	}

	m.currentMatch = (m.currentMatch + 1) % len(m.matches)
	m.scrollToMatch(m.currentMatch)
}

// jumpToPrevMatch scrolls to the previous search match.
func (m *LogsViewerModal) jumpToPrevMatch() {
	if len(m.matches) == 0 {
		return
	}

	if m.currentMatch == -1 {
		m.currentMatch = len(m.matches) - 1
	} else {
		m.currentMatch = (m.currentMatch - 1 + len(m.matches)) % len(m.matches)
	}

	m.scrollToMatch(m.currentMatch)
}

// scrollToMatch scrolls the viewport to show the specified match.
func (m *LogsViewerModal) scrollToMatch(matchIdx int) {
	if matchIdx < 0 || matchIdx >= len(m.matches) {
		return
	}

	match := m.matches[matchIdx]

	// Center the match in the viewport if possible
	targetLine := match.LineNumber
	visibleLines := m.viewport.Height()
	centerOffset := targetLine - visibleLines/panesHeightDivisor

	// Ensure we don't scroll past the beginning
	if centerOffset < 0 {
		centerOffset = 0
	}

	// Ensure we don't scroll past the end
	totalLines := m.viewport.TotalLineCount()
	if centerOffset+visibleLines > totalLines {
		centerOffset = totalLines - visibleLines
		if centerOffset < 0 {
			centerOffset = 0
		}
	}

	m.viewport.SetYOffset(centerOffset)
}

// emptyStateContent explains why no lines are showing. A step whose fetch
// failed carries its error and no entries, which is otherwise indistinguishable
// from a run that logged nothing.
func (m *LogsViewerModal) emptyStateContent() string {
	var failures []string

	for _, step := range m.runLogs.AllSteps() {
		if step != nil && step.Error != nil {
			failures = append(failures, fmt.Sprintf("  %s: %v", step.Workflow, step.Error))
		}
	}

	if len(failures) == 0 {
		return ui.TableDimmedStyle.Render("No logs match the current filter")
	}

	return ui.ErrorStyle.Render("Could not fetch logs:") + "\n" +
		ui.TableDimmedStyle.Render(strings.Join(failures, "\n"))
}

// updateViewportContent refreshes the viewport with current filtered logs.
func (m *LogsViewerModal) updateViewportContent() {
	if len(m.filtered.Steps) == 0 {
		m.viewport.SetContent(m.emptyStateContent())
		return
	}

	content := m.renderUnifiedLogs()
	m.viewport.SetContent(content)
}

// renderUnifiedLogs renders all logs in a unified view with collapsible sections.
func (m *LogsViewerModal) renderUnifiedLogs() string {
	var sb strings.Builder

	for i, step := range m.filtered.Steps {
		// Render step header
		sb.WriteString(m.renderStepHeader(i, step))
		sb.WriteString("\n")

		// Render step logs if not collapsed
		if !m.collapsedSteps[i] {
			for j, entry := range step.Entries {
				line := m.renderLogEntry(&entry, i, j)
				sb.WriteString(line)
				sb.WriteString("\n")
			}
		}

		sb.WriteString("\n")
	}

	return sb.String()
}

// renderStepHeader renders a collapsible step header.
func (m *LogsViewerModal) renderStepHeader(idx int, step *logs.FilteredStepLogs) string {
	var icon string
	if m.collapsedSteps[idx] {
		icon = "▶"
	} else {
		icon = "▼"
	}

	headerStyle := lipgloss.NewStyle().
		Background(lipgloss.Color("62")).
		Foreground(lipgloss.Color("230")).
		Padding(0, 1).
		Bold(true)

	entryCount := len(step.Entries)
	header := fmt.Sprintf("%s Step %d: %s (%d entries)",
		icon, step.StepIndex+1, step.StepName, entryCount)

	return headerStyle.Render(header)
}

// renderLogEntry renders a single log entry with highlighting.
func (m *LogsViewerModal) renderLogEntry(entry *logs.FilteredLogEntry, stepIdx, entryIdx int) string {
	// Calculate time since start
	timeSinceStart := entry.Original.Timestamp.Sub(m.startTime)

	// Format: [+00:05:23] [12:34:56] log content
	timePrefix := fmt.Sprintf("[+%s] [%s] ",
		formatDuration(timeSinceStart),
		entry.Original.Timestamp.Format("15:04:05"))

	// Style the time prefix
	timeStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("243")). // Dimmed
		Italic(true)

	styledTimePrefix := timeStyle.Render(timePrefix)

	// Check if this is the current match
	isCurrentMatch := false

	if m.currentMatch >= 0 && m.currentMatch < len(m.matches) {
		match := m.matches[m.currentMatch]
		if match.StepIndex == stepIdx && match.EntryIndex == entryIdx {
			isCurrentMatch = true
		}
	}

	// Apply level-based styling to content
	contentStyle := m.getLogLevelStyle(entry.Original.Level)
	content := entry.Original.Content

	// Highlight matches if present
	if len(entry.Matches) > 0 {
		content = m.highlightMatches(content, entry.Matches, isCurrentMatch)
	}

	return styledTimePrefix + contentStyle.Render(content)
}

// formatDuration formats a duration as HH:MM:SS.
func formatDuration(d time.Duration) string {
	hours := int(d.Hours())
	minutes := int(d.Minutes()) % minutesPerHour
	seconds := int(d.Seconds()) % secondsPerMinute

	return fmt.Sprintf("%02d:%02d:%02d", hours, minutes, seconds)
}

// getLogLevelStyle returns the style for a log level.
func (*LogsViewerModal) getLogLevelStyle(level logs.LogLevel) lipgloss.Style {
	switch level {
	case logs.LogLevelError:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("203")) // Red
	case logs.LogLevelWarning:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("214")) // Orange
	case logs.LogLevelDebug:
		return ui.TableDimmedStyle
	default:
		return lipgloss.NewStyle()
	}
}

// highlightMatches applies highlighting to matched portions of text.
func (*LogsViewerModal) highlightMatches(content string, matches []logs.MatchPosition, isCurrentMatch bool) string {
	if len(matches) == 0 {
		return content
	}

	// Regular match: yellow background, black text
	regularStyle := lipgloss.NewStyle().
		Background(lipgloss.Color("220")).
		Foreground(lipgloss.Color("0")).
		Bold(true)

	// Current match: cyan background, black text, more prominent
	currentStyle := lipgloss.NewStyle().
		Background(lipgloss.Color("51")).
		Foreground(lipgloss.Color("0")).
		Bold(true)

	highlightStyle := regularStyle
	if isCurrentMatch {
		highlightStyle = currentStyle
	}

	var result strings.Builder

	lastEnd := 0

	for _, match := range matches {
		// Add text before match
		if match.Start > lastEnd {
			result.WriteString(content[lastEnd:match.Start])
		}

		// Add highlighted match
		result.WriteString(highlightStyle.Render(content[match.Start:match.End]))
		lastEnd = match.End
	}

	// Add remaining text
	if lastEnd < len(content) {
		result.WriteString(content[lastEnd:])
	}

	return result.String()
}

// View renders the logs viewer modal.
func (m *LogsViewerModal) View() string {
	var s strings.Builder

	// Title
	title := "Logs: " + m.runLogs.ChainName
	if m.runLogs.Branch != "" {
		title += fmt.Sprintf(" (%s)", m.runLogs.Branch)
	}

	s.WriteString(ui.TitleStyle.Render(title))
	s.WriteString("\n\n")

	// Filter status
	s.WriteString(m.renderFilterStatus())
	s.WriteString("\n")

	// Search input (if active)
	if m.searchMode {
		s.WriteString(ui.SubtitleStyle.Render("Search: "))
		s.WriteString(m.searchInput.View())
		s.WriteString("\n\n")
	}

	// Viewport with logs
	s.WriteString(m.viewport.View())
	s.WriteString("\n\n")

	if m.exportStatus != "" {
		s.WriteString(ui.SubtitleStyle.Render(m.exportStatus))
		s.WriteString("\n")
	}

	// Help
	s.WriteString(m.renderHelp())

	return s.String()
}

// renderFilterStatus shows current filter settings.
func (m *LogsViewerModal) renderFilterStatus() string {
	var parts []string

	// Live indicator (if streaming)
	if m.isStreaming {
		indicator := m.renderLiveIndicator()
		parts = append(parts, indicator)
	}

	// Filter level with descriptive label
	var filterLabel string

	switch m.filterCfg.Level {
	case logs.FilterErrors:
		filterLabel = "Filter: errors only"
	case logs.FilterWarnings:
		filterLabel = "Filter: warnings + errors"
	case logs.FilterAll:
		filterLabel = "Filter: all logs"
	default:
		filterLabel = fmt.Sprintf("Filter: %s", m.filterCfg.Level)
	}

	parts = append(parts, ui.SubtitleStyle.Render(filterLabel))

	// Search term with case sensitivity indicator
	if m.filterCfg.SearchTerm != "" {
		caseIndicator := "[aa]"
		if m.filterCfg.CaseSensitive {
			caseIndicator = "[Aa]"
		}

		searchLabel := fmt.Sprintf("Search: %q %s", m.filterCfg.SearchTerm, caseIndicator)
		parts = append(parts, ui.TableDimmedStyle.Render(searchLabel))

		// Match count and position
		if len(m.matches) > 0 && m.currentMatch >= 0 {
			matchLabel := fmt.Sprintf("Match %d of %d", m.currentMatch+1, len(m.matches))
			parts = append(parts, ui.TitleStyle.Render(matchLabel))
		} else if len(m.matches) == 0 {
			parts = append(parts, ui.TableDimmedStyle.Render("No matches"))
		}
	}

	// Result count
	count := m.filtered.TotalEntries()
	countLabel := fmt.Sprintf("%d entries", count)
	parts = append(parts, ui.TableDimmedStyle.Render(countLabel))

	return strings.Join(parts, "  ")
}

// renderLiveIndicator renders the live streaming status badge.
func (m *LogsViewerModal) renderLiveIndicator() string {
	var indicator string

	var style lipgloss.Style

	switch m.liveStatus {
	case github.StatusInProgress:
		indicator = "[LIVE]"
		style = lipgloss.NewStyle().Foreground(lipgloss.Color("203")).Bold(true) // Red
	case github.StatusQueued:
		indicator = "[QUEUED]"
		style = lipgloss.NewStyle().Foreground(lipgloss.Color("214")).Bold(true) // Yellow
	case github.StatusCompleted:
		indicator = "[COMPLETED]"
		style = lipgloss.NewStyle().Foreground(lipgloss.Color("120")).Bold(true) // Green
	default:
		indicator = "[LIVE]"
		style = lipgloss.NewStyle().Foreground(lipgloss.Color("203")).Bold(true)
	}

	return style.Render(indicator)
}

// renderHelp renders help text.
func (m *LogsViewerModal) renderHelp() string {
	if m.searchMode {
		return ui.HelpStyle.Render("[enter] apply  [esc] cancel")
	}

	helpParts := []string{
		"[f] filter level",
		"[w] warnings",
		"[e] errors",
		"[/] search",
		"[c] case",
	}

	if len(m.matches) > 0 {
		helpParts = append(helpParts, "[n/N] next/prev match")
	}

	helpParts = append(helpParts,
		"[enter/za] toggle section",
		"[zR] expand all",
		"[zM] collapse all",
		"[↑↓] scroll",
	)

	if m.isStreaming {
		autoScrollStatus := "off"
		if m.autoScroll {
			autoScrollStatus = "on"
		}

		helpParts = append(helpParts, "[s] auto-scroll: "+autoScrollStatus)
	}

	helpParts = append(helpParts, "[x] export", "[q] close")

	return renderHints(m.width, helpParts...)
}

// exportMarkdown writes the logs the active filter kept to a markdown file in
// the working directory, reporting the path or the failure in the footer.
func (m *LogsViewerModal) exportMarkdown() {
	doc, err := logs.ExportAsMarkdown(m.runLogs, m.filterCfg)
	if err != nil {
		m.exportStatus = "export failed: " + err.Error()
		return
	}

	path := exportFilename(m.runLogs)
	if err := os.WriteFile(path, []byte(doc), exportFileMode); err != nil {
		m.exportStatus = "export failed: " + err.Error()
		return
	}

	m.exportStatus = "exported to " + path
}

// exportFileMode is the permission a written log export carries: readable by
// the user who ran the export and nobody else.
const exportFileMode = 0o600

// exportFilename names the export after the run and the moment it was taken,
// so two exports of one chain never collide.
func exportFilename(runLogs *logs.RunLogs) string {
	name := "run"
	if runLogs != nil && runLogs.ChainName != "" {
		name = runLogs.ChainName
	}

	name = strings.Map(func(r rune) rune {
		if r == filepath.Separator || r == ' ' || r == os.PathListSeparator {
			return '-'
		}

		return r
	}, name)

	return fmt.Sprintf("lazydispatch-%s-%s.md", name, time.Now().Format("20060102-150405"))
}

// EnableStreaming enables streaming mode for this viewer.
func (m *LogsViewerModal) EnableStreaming(runID int64, autoScroll bool) {
	m.isStreaming = true
	m.streamRunID = runID
	m.autoScroll = autoScroll
	m.liveStatus = github.StatusInProgress
	m.lastUpdateTime = time.Now()
}

// DisableStreaming disables streaming mode.
func (m *LogsViewerModal) DisableStreaming() {
	m.isStreaming = false
}

// IsStreaming returns whether streaming is active.
func (m *LogsViewerModal) IsStreaming() bool {
	return m.isStreaming
}

// StreamRunID returns the run ID being streamed.
func (m *LogsViewerModal) StreamRunID() int64 {
	return m.streamRunID
}

// AppendStreamUpdate appends new log entries from streaming.
func (m *LogsViewerModal) AppendStreamUpdate(update logs.StreamUpdate) {
	if update.Error != nil {
		return
	}

	// Update status
	if update.Status != "" {
		m.liveStatus = update.Status
	}

	// If run completed, disable streaming
	if update.Status == github.StatusCompleted {
		m.isStreaming = false
	}

	// Append new steps to runLogs
	for _, newStep := range update.NewSteps {
		// Find existing step by index or append new one
		existingStep := m.runLogs.GetStep(newStep.StepIndex)
		if existingStep != nil {
			// Append new entries to existing step
			existingStep.Entries = append(existingStep.Entries, newStep.Entries...)
			existingStep.Status = newStep.Status
			existingStep.Conclusion = newStep.Conclusion
		} else {
			// Add as new step
			m.runLogs.AddStep(newStep)
		}
	}

	m.lastUpdateTime = time.Now()

	// Re-apply filter and update viewport
	m.applyFilter()

	// Auto-scroll to bottom if enabled and user is at bottom
	if m.shouldAutoScroll() {
		m.scrollToBottom()
	}
}

// toggleAutoScroll toggles the auto-scroll feature.
func (m *LogsViewerModal) toggleAutoScroll() {
	m.autoScroll = !m.autoScroll
}

// shouldAutoScroll returns true if we should auto-scroll on new content.
func (m *LogsViewerModal) shouldAutoScroll() bool {
	if !m.autoScroll {
		return false
	}

	// Only scroll if user is within 3 lines of bottom
	totalLines := m.viewport.TotalLineCount()
	currentOffset := m.viewport.YOffset()
	visibleLines := m.viewport.Height()
	bottomLine := currentOffset + visibleLines

	return totalLines-bottomLine <= nearBottomThreshold
}

// scrollToBottom scrolls the viewport to the bottom.
func (m *LogsViewerModal) scrollToBottom() {
	totalLines := m.viewport.TotalLineCount()
	visibleLines := m.viewport.Height()

	if totalLines > visibleLines {
		m.viewport.SetYOffset(totalLines - visibleLines)
	}
}

// IsDone returns true if the modal is finished.
func (m *LogsViewerModal) IsDone() bool {
	return m.done
}

// Result returns nil.
func (*LogsViewerModal) Result() any {
	return nil
}
