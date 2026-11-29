package modal

import (
	"fmt"
	"sort"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/kyleking/aragonite/display"

	"github.com/kyleking/gh-lazydispatch/v2/internal/chain"
	"github.com/kyleking/gh-lazydispatch/v2/internal/config"
	"github.com/kyleking/gh-lazydispatch/v2/internal/github"
	"github.com/kyleking/gh-lazydispatch/v2/internal/ui"
)

// adoptedRun is what a source: existing step resolves to before the chain
// runs, or the reason it found nothing.
type adoptedRun struct {
	run *github.WorkflowRun
	err error
}

// ChainConfirmResultMsg is sent when chain execution is confirmed or canceled.
type ChainConfirmResultMsg struct {
	Variables map[string]string
	// Adopted is the run already shown for each source: existing step, keyed by workflow.
	Adopted   map[string]*github.WorkflowRun
	ChainName string
	Branch    string
	Confirmed bool
	Watch     bool
}

type chainConfirmKeyMap struct {
	Confirm key.Binding
	Cancel  key.Binding
	Watch   key.Binding
}

// ChainConfirmModal shows the chain configuration and confirms execution.
type ChainConfirmModal struct {
	chain         *config.Chain
	variables     map[string]string
	adopted       map[int]adoptedRun
	chainName     string
	branch        string
	keys          chainConfirmKeyMap
	result        ChainConfirmResultMsg
	resolvedSteps []chain.ResolvedStep
	width         int
	watchMode     bool
	done          bool
}

// NewChainConfirmModal creates a chain confirmation modal.
func NewChainConfirmModal(
	chainName string, chainDef *config.Chain, variables map[string]string, branch string, watch bool,
) *ChainConfirmModal {
	m := &ChainConfirmModal{
		chainName: chainName,
		chain:     chainDef,
		variables: variables,
		branch:    branch,
		watchMode: watch,
		keys: chainConfirmKeyMap{
			Confirm: key.NewBinding(key.WithKeys("enter", "y")),
			Cancel:  key.NewBinding(key.WithKeys("esc", "n", "q")),
			Watch:   key.NewBinding(key.WithKeys("w")),
		},
	}
	m.resolveSteps()

	return m
}

func (m *ChainConfirmModal) resolveSteps() {
	m.resolvedSteps = chain.ResolveSteps(m.chain, m.variables, m.branch)
}

// SetAdoptedRun records what a source: existing step resolved to (or the
// error it hit), filled in asynchronously as each step resolves.
func (m *ChainConfirmModal) SetAdoptedRun(stepIndex int, run *github.WorkflowRun, err error) {
	if m.adopted == nil {
		m.adopted = make(map[int]adoptedRun, len(m.chain.Steps))
	}

	m.adopted[stepIndex] = adoptedRun{run: run, err: err}
}

// ChainName identifies which chain this modal is confirming.
func (m *ChainConfirmModal) ChainName() string {
	return m.chainName
}

// adoptedRuns collects the runs already resolved for source: existing steps,
// keyed by workflow, for the executor to adopt without re-resolving.
func (m *ChainConfirmModal) adoptedRuns() map[string]*github.WorkflowRun {
	if len(m.adopted) == 0 {
		return nil
	}

	runs := make(map[string]*github.WorkflowRun, len(m.adopted))

	for i, a := range m.adopted {
		if a.err == nil && a.run != nil && i < len(m.chain.Steps) {
			runs[m.chain.Steps[i].Workflow] = a.run
		}
	}

	return runs
}

// Update handles input for the chain confirm modal.
func (m *ChainConfirmModal) Update(msg tea.Msg) (Context, tea.Cmd) {
	if msg, ok := msg.(tea.KeyPressMsg); ok {
		switch {
		case key.Matches(msg, m.keys.Watch):
			m.watchMode = !m.watchMode
			return m, nil
		case key.Matches(msg, m.keys.Confirm):
			m.done = true
			m.result = ChainConfirmResultMsg{
				Confirmed: true,
				ChainName: m.chainName,
				Variables: m.variables,
				Branch:    m.branch,
				Watch:     m.watchMode,
				Adopted:   m.adoptedRuns(),
			}

			return m, func() tea.Msg {
				return m.result
			}
		case key.Matches(msg, m.keys.Cancel):
			m.done = true
			m.result = ChainConfirmResultMsg{Confirmed: false}

			return m, func() tea.Msg {
				return m.result
			}
		}
	}

	return m, nil
}

// View renders the chain confirm modal.
func (m *ChainConfirmModal) View() string {
	var s strings.Builder

	s.WriteString(ui.TitleStyle.Render("Confirm Chain Execution"))
	s.WriteString("\n\n")

	s.WriteString(ui.SubtitleStyle.Render("Chain: "))
	s.WriteString(ui.NormalStyle.Render(m.chainName))
	s.WriteString("\n")

	if m.chain.Description != "" {
		s.WriteString(ui.SubtitleStyle.Render("Description: "))
		s.WriteString(ui.TableDimmedStyle.Render(m.chain.Description))
		s.WriteString("\n")
	}

	s.WriteString(ui.SubtitleStyle.Render("Branch: "))

	branch := m.branch
	if branch == "" {
		branch = "(default)"
	}

	s.WriteString(ui.TableDimmedStyle.Render(branch))
	s.WriteString("\n\n")

	m.renderVariables(&s)
	m.renderSteps(&s)

	s.WriteString("\n")

	watchIndicator := "[ ]"
	if m.watchMode {
		watchIndicator = "[x]"
	}

	s.WriteString(ui.NormalStyle.Render("Watch runs: " + watchIndicator))
	s.WriteString("\n\n")

	s.WriteString(ui.HelpStyle.Render("[enter/y] confirm  [esc/n] cancel  [w] toggle watch"))

	return s.String()
}

// renderVariables writes the sorted chain variables (if any) to s.
func (m *ChainConfirmModal) renderVariables(s *strings.Builder) {
	if len(m.variables) == 0 {
		return
	}

	s.WriteString(ui.SubtitleStyle.Render("Variables:"))
	s.WriteString("\n")

	keys := make([]string, 0, len(m.variables))
	for k := range m.variables {
		keys = append(keys, k)
	}

	sort.Strings(keys)

	for _, k := range keys {
		v := m.variables[k]
		s.WriteString(ui.NormalStyle.Render(fmt.Sprintf("  %s: ", k)))
		s.WriteString(ui.TableDimmedStyle.Render(v))
		s.WriteString("\n")
	}

	s.WriteString("\n")
}

// renderSteps writes each resolved chain step's command and wait condition to s.
func (m *ChainConfirmModal) renderSteps(s *strings.Builder) {
	s.WriteString(ui.SubtitleStyle.Render("Steps:"))
	s.WriteString("\n")

	for i, step := range m.resolvedSteps {
		stepDef := m.chain.Steps[i]

		waitLabel := ""

		switch stepDef.WaitFor {
		case config.WaitSuccess:
			waitLabel = "(wait: success)"
		case config.WaitCompletion:
			waitLabel = "(wait: completion)"
		case config.WaitNone:
			waitLabel = "(wait: none)"
		}

		s.WriteString(ui.NormalStyle.Render(fmt.Sprintf("  %d. %s ", i+1, step.Workflow)))
		s.WriteString(ui.TableDimmedStyle.Render(waitLabel))
		s.WriteString("\n")

		if step.Source == config.SourceExisting {
			m.renderAdoption(s, i)
			continue
		}

		for _, line := range m.wrapCommand(step.Command) {
			s.WriteString(ui.CLIPreviewStyle.Render(line))
			s.WriteString("\n")
		}
	}
}

// renderAdoption writes what a source: existing step will adopt, once
// resolved, so this reads as adopting a run rather than starting one.
func (m *ChainConfirmModal) renderAdoption(s *strings.Builder, stepIndex int) {
	adopted, ok := m.adopted[stepIndex]
	if !ok {
		s.WriteString(ui.TableDimmedStyle.Render(commandIndent + "resolving the run to adopt..."))
		s.WriteString("\n")

		return
	}

	if adopted.err != nil {
		s.WriteString(ui.TableDimmedStyle.Render(commandIndent + "no run to adopt: " + adopted.err.Error()))
		s.WriteString("\n")

		return
	}

	age := display.RelativeTimeCompact(adopted.run.CreatedAt)
	s.WriteString(ui.TableDimmedStyle.Render(fmt.Sprintf(
		"%sadopts run #%d (%s, %s) %s", commandIndent, adopted.run.ID, adopted.run.Status, age, adopted.run.URL,
	)))
	s.WriteString("\n")
}

// commandIndent is the gutter a wrapped command sits in, under its step's
// numbered heading.
const commandIndent = "     "

// wrapCommand folds a dispatch command onto as many lines as the modal is
// wide, because the whole command is what a reader checks before confirming.
func (m *ChainConfirmModal) wrapCommand(command string) []string {
	room := m.width - len(commandIndent)
	if room < 1 {
		return []string{commandIndent + command}
	}

	folded := strings.Split(ansi.Hardwrap(command, room, false), "\n")
	for i, line := range folded {
		folded[i] = commandIndent + line
	}

	return folded
}

// SetSize records the room the modal has, so a long command wraps rather than
// widening the modal past the terminal.
func (m *ChainConfirmModal) SetSize(width, _ int) {
	m.width = width
}

// IsDone returns true if the modal is finished.
func (m *ChainConfirmModal) IsDone() bool {
	return m.done
}

// Result returns the confirmation result.
func (m *ChainConfirmModal) Result() any {
	return m.result
}
