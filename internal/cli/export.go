package cli

import (
	"cmp"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/kyleking/gh-lazydispatch/v2/internal/config"
	"github.com/kyleking/gh-lazydispatch/v2/internal/git"
	"github.com/kyleking/gh-lazydispatch/v2/internal/github"
	"github.com/kyleking/gh-lazydispatch/v2/internal/logs"
	"github.com/kyleking/gh-lazydispatch/v2/internal/runner"
	"github.com/kyleking/gh-lazydispatch/v2/internal/workflow"
)

// runExport dispatches one export subcommand.
func runExport(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return ErrUsage
	}

	return runExportCommand(args[0], args[1:], stdout, stderr)
}

// newFlagSet builds a flag set that reports usage through ErrUsage rather than
// printing its own and exiting.
func newFlagSet(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}

	return fs
}

// workflowSummary is a dispatchable workflow reduced to what a caller needs to
// dispatch it: the filename to name it by, and every input with its type,
// default, and permitted values.
type workflowSummary struct {
	Inputs   map[string]inputSummary `json:"inputs"`
	Name     string                  `json:"name"`
	Filename string                  `json:"filename"`
}

type inputSummary struct {
	Type        string   `json:"type"`
	Description string   `json:"description,omitempty"`
	Default     string   `json:"default,omitempty"`
	Options     []string `json:"options,omitempty"`
	Required    bool     `json:"required"`
}

func exportWorkflows(args []string, stdout, stderr io.Writer) error {
	fs := newFlagSet("workflows")
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("%w: %w", ErrUsage, err)
	}

	root, err := repoRootFromWD()
	if err != nil {
		return err
	}

	files, failures, err := workflow.Discover(root)
	if err != nil {
		return fmt.Errorf("discovering workflows: %w", err)
	}

	for _, failure := range failures {
		notef(stderr, "skipped %s: %v\n", failure.Filename, failure.Err)
	}

	summaries := make([]workflowSummary, 0, len(files))
	for _, file := range files {
		summaries = append(summaries, summarizeWorkflow(file))
	}

	notef(stderr, "%d dispatchable workflows\n", len(summaries))

	return writeJSON(stdout, summaries)
}

func summarizeWorkflow(file workflow.File) workflowSummary {
	inputs := make(map[string]inputSummary)
	for name, input := range file.GetInputs() {
		inputs[name] = inputSummary{
			Type:        input.InputType(),
			Description: input.Description,
			Default:     input.Default,
			Options:     input.Options,
			Required:    input.Required,
		}
	}

	return workflowSummary{Name: file.Name, Filename: file.Filename, Inputs: inputs}
}

// repoRootFromWD resolves the checkout holding the working directory, so a
// command run from a subdirectory reads the same files as one run from the root.
func repoRootFromWD() (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("resolving the working directory: %w", err)
	}

	root, err := git.RepoRoot(cwd)
	if err != nil {
		return "", fmt.Errorf("resolving the repository root: %w", err)
	}

	return root, nil
}

func exportChains(args []string, stdout, stderr io.Writer) error {
	fs := newFlagSet("chains")
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("%w: %w", ErrUsage, err)
	}

	root, err := repoRootFromWD()
	if err != nil {
		return err
	}

	cfg, err := config.Load(root)
	if err != nil {
		return fmt.Errorf("loading %s: %w", config.ConfigFilename, err)
	}

	notef(stderr, "%d chains\n", len(cfg.Chains))

	return writeJSON(stdout, summarizeChains(cfg))
}

// chainSummary is a chain reduced to what a caller needs to run it: the
// variables it asks for and the steps it dispatches, in order.
type chainSummary struct {
	Name        string            `json:"name"`
	Description string            `json:"description,omitempty"`
	Variables   []variableSummary `json:"variables,omitempty"`
	Steps       []stepSummary     `json:"steps"`
}

type variableSummary struct {
	Name        string   `json:"name"`
	Type        string   `json:"type,omitempty"`
	Description string   `json:"description,omitempty"`
	Default     string   `json:"default,omitempty"`
	Options     []string `json:"options,omitempty"`
	Required    bool     `json:"required"`
}

type stepSummary struct {
	Inputs    map[string]string `json:"inputs,omitempty"`
	Workflow  string            `json:"workflow"`
	WaitFor   string            `json:"wait_for,omitempty"`
	OnFailure string            `json:"on_failure,omitempty"`
}

func summarizeChains(cfg *config.WfdConfig) []chainSummary {
	names := cfg.ChainNames()
	summaries := make([]chainSummary, 0, len(names))

	for _, name := range names {
		chain := cfg.Chains[name]
		summary := chainSummary{Name: name, Description: chain.Description}

		for _, variable := range chain.Variables {
			summary.Variables = append(summary.Variables, variableSummary{
				Name:        variable.Name,
				Type:        variable.Type,
				Description: variable.Description,
				Default:     variable.Default,
				Options:     variable.Options,
				Required:    variable.Required,
			})
		}

		for _, step := range chain.Steps {
			summary.Steps = append(summary.Steps, stepSummary{
				Workflow:  step.Workflow,
				WaitFor:   string(step.WaitFor),
				OnFailure: string(step.OnFailure),
				Inputs:    step.Inputs,
			})
		}

		summaries = append(summaries, summary)
	}

	return summaries
}

// runSummary is a workflow run reduced to the fields that decide what to do
// next, so listing a hundred runs stays a few kilobytes.
type runSummary struct {
	CreatedAt  string `json:"created_at"`
	Name       string `json:"name"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion,omitempty"`
	Branch     string `json:"branch"`
	Event      string `json:"event"`
	URL        string `json:"url"`
	// Seconds runs from creation to the last update, so it includes queue time.
	Seconds float64 `json:"seconds"`
	ID      int64   `json:"id"`
}

const defaultRunLimit = 20

func runsFlags(fs *flag.FlagSet) (*github.RunQuery, *bool) {
	query := &github.RunQuery{}

	fs.StringVar(&query.Workflow, "workflow", "", "workflow filename")
	fs.StringVar(&query.Branch, "branch", "", "branch name")
	fs.StringVar(&query.Status, "status", "", "run status or conclusion")
	fs.StringVar(&query.Event, "event", "", "triggering event (push, pull_request, merge_group)")
	fs.IntVar(&query.Limit, "limit", defaultRunLimit, "maximum runs")

	return query, fs.Bool("current", false, "one row per workflow on the branch")
}

func exportRuns(args []string, stdout, stderr io.Writer) error {
	fs := newFlagSet("runs")
	query, current := runsFlags(fs)

	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("%w: %w", ErrUsage, err)
	}

	if *current && query.Branch == "" {
		return fmt.Errorf("%w: --current needs --branch", ErrUsage)
	}

	client, err := newClient("")
	if err != nil {
		return err
	}

	runs, err := listRuns(client, *query, *current)
	if err != nil {
		return err
	}

	summaries := make([]runSummary, 0, len(runs))
	for i := range runs {
		run := &runs[i]
		summaries = append(summaries, runSummary{
			ID:         run.ID,
			Name:       run.Name,
			Status:     run.Status,
			Conclusion: run.Conclusion,
			Branch:     run.HeadBranch,
			Event:      run.Event,
			URL:        run.URL,
			CreatedAt:  run.CreatedAt.Format(timeFormat),
			Seconds:    run.UpdatedAt.Sub(run.CreatedAt).Seconds(),
		})
	}

	notef(stderr, "%d runs\n", len(summaries))

	return writeJSON(stdout, summaries)
}

// listRuns reads either the branch's run history or its current state, which is
// the newest run of each workflow. The two answer different questions: whether
// something is flaky, and whether the branch is green.
func listRuns(client *github.Client, query github.RunQuery, current bool) ([]github.WorkflowRun, error) {
	if current {
		runs, err := client.LatestRunsOnBranch(query.Branch, 0)
		if err != nil {
			return nil, fmt.Errorf("reading the branch's current state: %w", err)
		}

		return runs, nil
	}

	runs, err := client.ListRuns(query)
	if err != nil {
		return nil, fmt.Errorf("listing runs: %w", err)
	}

	return runs, nil
}

// newClient builds a GitHub client for repo ("owner/name"), or for the
// repository the working directory belongs to when repo is empty. A named repo
// is also exported as GH_REPO, because the fetchers shell out to gh commands
// that otherwise resolve the repository from the working directory.
func newClient(repo string) (*github.Client, error) {
	if repo == "" {
		detected, err := runner.DetectRepo()
		if err != nil {
			return nil, fmt.Errorf("detecting the repository (name one with -R owner/name): %w", err)
		}

		repo = detected
	} else if err := os.Setenv("GH_REPO", repo); err != nil {
		return nil, fmt.Errorf("pointing gh at %s: %w", repo, err)
	}

	client, err := github.NewClient(repo)
	if err != nil {
		return nil, fmt.Errorf("building a GitHub client for %s: %w", repo, err)
	}

	return client, nil
}

// parseRunID pulls the run ID out of args wherever it sits and parses the
// rest as flags. Go's flag package stops at the first positional, so leaving
// the ID in place would silently discard every flag written after it.
// The error parseRunID wraps when no run ID is given.
var errNoRunID = errors.New("expected a run ID")

var errNotRunRef = errors.New("not a run ID or a run URL")

func parseRunID(fs *flag.FlagSet, args []string) (runRef, error) {
	rest := make([]string, 0, len(args))
	found := ""

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if found != "" || strings.HasPrefix(arg, "-") {
			rest = append(rest, arg)

			if takesValue(fs, arg) && i+1 < len(args) {
				i++
				rest = append(rest, args[i])
			}

			continue
		}

		found = arg
	}

	if found == "" {
		return runRef{}, fmt.Errorf("%w: %w", ErrUsage, errNoRunID)
	}

	if err := fs.Parse(rest); err != nil {
		return runRef{}, fmt.Errorf("%w: %w", ErrUsage, err)
	}

	if fs.NArg() > 0 {
		return runRef{}, fmt.Errorf("%w: unexpected argument %q", ErrUsage, fs.Arg(0))
	}

	ref, err := parseRunRef(found)
	if err != nil {
		return runRef{}, fmt.Errorf("%w: %w", ErrUsage, err)
	}

	return ref, nil
}

// runRef names a run, and the repository it belongs to when the argument was a
// URL.
type runRef struct {
	Repo string
	ID   int64
}

// runURLPattern matches a run or job URL such as
// https://github.com/owner/name/actions/runs/123/job/456.
var runURLPattern = regexp.MustCompile(`^https?://[^/]+/([^/]+/[^/]+)/actions/runs/(\d+)(?:[/?#].*)?$`)

func parseRunRef(arg string) (runRef, error) {
	if match := runURLPattern.FindStringSubmatch(arg); match != nil {
		id, err := strconv.ParseInt(match[2], 10, 64)
		if err != nil {
			return runRef{}, fmt.Errorf("%q has no usable run ID: %w", arg, err)
		}

		return runRef{Repo: match[1], ID: id}, nil
	}

	id, err := strconv.ParseInt(arg, 10, 64)
	if err != nil {
		return runRef{}, fmt.Errorf("%w: %q", errNotRunRef, arg)
	}

	return runRef{ID: id}, nil
}

// repoFlag declares -R/--repo, matching gh, which names the repository when the
// working directory is not a checkout of it.
func repoFlag(fs *flag.FlagSet) *string {
	repo := fs.String("repo", "", "repository as owner/name (default: the current checkout)")
	fs.StringVar(repo, "R", "", "repository (shorthand)")

	return repo
}

// runClient builds the client for a run named by flag and by URL, and refuses
// two repositories that disagree rather than guessing which one was meant.
func runClient(ref runRef, flagRepo string) (*github.Client, error) {
	if flagRepo != "" && ref.Repo != "" && !strings.EqualFold(flagRepo, ref.Repo) {
		return nil, fmt.Errorf("%w: -R %s disagrees with the run URL's repository %s", ErrUsage, flagRepo, ref.Repo)
	}

	return newClient(cmp.Or(flagRepo, ref.Repo))
}

// takesValue reports whether name is a declared flag written as "--flag value"
// rather than "--flag=value", so its value is not mistaken for the run ID.
func takesValue(fs *flag.FlagSet, name string) bool {
	trimmed := strings.TrimLeft(name, "-")
	if strings.Contains(trimmed, "=") {
		return false
	}

	found := fs.Lookup(trimmed)
	if found == nil {
		return false
	}

	boolFlag, ok := found.Value.(interface{ IsBoolFlag() bool })

	return !ok || !boolFlag.IsBoolFlag()
}

// fetchRunLogs pulls and parses one run's logs through the same fetcher the
// TUI uses.
func fetchRunLogs(client *github.Client, runID int64) (*logs.RunLogs, error) {
	steps, err := logs.NewGHFetcher(client).FetchStepLogsReal(runID, "")
	if err != nil {
		return nil, fmt.Errorf("fetching logs for run %d: %w", runID, err)
	}

	runLogs := logs.NewRunLogs(fmt.Sprintf("run-%d", runID), "")
	for _, step := range steps {
		runLogs.AddStep(step)
	}

	return runLogs, nil
}
