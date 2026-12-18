package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/kyleking/gh-lazydispatch/v2/internal/logs"
)

var errNoStepSelector = errors.New("--step names the step to read, by name or index")

// stepRead is the output of one named step in a run of any outcome. A name
// shared by several jobs (a matrix) yields one entry per job.
type stepRead struct {
	Name       string     `json:"name"`
	Status     string     `json:"status"`
	Conclusion string     `json:"conclusion,omitempty"`
	URL        string     `json:"url,omitempty"`
	Steps      []stepTail `json:"steps"`
	RunID      int64      `json:"run_id"`
}

type stepTail struct {
	StepName   string `json:"step_name"`
	Job        string `json:"job,omitempty"`
	Conclusion string `json:"conclusion,omitempty"`
	LogNote    string `json:"log_note,omitempty"`
	// Matches holds the newest lines matching --grep, kept in log order.
	Matches []string `json:"matches,omitempty"`
	// Tail is the step's last lines, so a summary the step printed at its end is in it.
	Tail           []string `json:"tail"`
	StepIndex      int      `json:"step_index"`
	Omitted        int      `json:"omitted,omitempty"`
	MatchesOmitted int      `json:"matches_omitted,omitempty"`
}

type stepFlagValues struct {
	step, grep, repo *string
	tail             *int
}

func stepFlags(fs *flag.FlagSet) stepFlagValues {
	return stepFlagValues{
		step: fs.String("step", "", "step to read, by name (case-insensitive substring) or index"),
		grep: fs.String("grep", "", "also keep lines matching a regular expression"),
		tail: fs.Int("tail", defaultTailLines, "lines to keep from the end of each step"),
		repo: repoFlag(fs),
	}
}

func exportStep(args []string, stdout, stderr io.Writer) error {
	fs := newFlagSet("step")
	f := stepFlags(fs)

	ref, err := parseRunID(fs, args)
	if err != nil {
		return err
	}

	if *f.step == "" {
		return fmt.Errorf("%w: %w", ErrUsage, errNoStepSelector)
	}

	var pattern *regexp.Regexp

	if *f.grep != "" {
		if pattern, err = regexp.Compile(*f.grep); err != nil {
			return fmt.Errorf("%w: --grep: %w", ErrUsage, err)
		}
	}

	client, err := runClient(ref, *f.repo)
	if err != nil {
		return err
	}

	run, err := client.GetWorkflowRun(ref.ID)
	if err != nil {
		return fmt.Errorf("fetching run %d: %w", ref.ID, err)
	}

	runLogs, err := fetchRunLogs(client, ref.ID)
	if err != nil {
		return err
	}

	result := stepRead{
		RunID:      run.ID,
		Name:       run.Name,
		Status:     run.Status,
		Conclusion: run.Conclusion,
		URL:        run.URL,
		Steps:      readSteps(runLogs, *f.step, pattern, *f.tail),
	}
	if len(result.Steps) == 0 {
		return fmt.Errorf("%w: no step of run %d matches %q; steps are %s",
			ErrUsage, ref.ID, *f.step, strings.Join(stepNames(runLogs), ", "))
	}

	kept := 0
	for i := range result.Steps {
		kept += len(result.Steps[i].Tail) + len(result.Steps[i].Matches)
	}

	reportKept(stderr, countLines(runLogs), kept)

	return writeJSON(stdout, result)
}

func readSteps(runLogs *logs.RunLogs, selector string, pattern *regexp.Regexp, tailLines int) []stepTail {
	var found []stepTail

	for _, step := range runLogs.AllSteps() {
		if step != nil && selects(step, selector) {
			found = append(found, tailOfStep(step, pattern, tailLines))
		}
	}

	return found
}

// stepNames lists every step as "index:name", for the error that follows a
// selector matching nothing.
func stepNames(runLogs *logs.RunLogs) []string {
	all := runLogs.AllSteps()
	names := make([]string, 0, len(all))

	for _, step := range all {
		names = append(names, fmt.Sprintf("%d:%s", step.StepIndex, step.StepName))
	}

	return names
}

func selects(step *logs.StepLogs, selector string) bool {
	if index, err := strconv.Atoi(selector); err == nil {
		return step.StepIndex == index
	}

	return strings.Contains(strings.ToLower(step.StepName), strings.ToLower(selector))
}

func tailOfStep(step *logs.StepLogs, pattern *regexp.Regexp, tailLines int) stepTail {
	tailLines = max(tailLines, 0)
	lines := make([]string, 0, len(step.Entries))

	var matches []string

	for _, entry := range step.Entries {
		lines = append(lines, entry.Content)

		if pattern != nil && pattern.MatchString(entry.Content) {
			matches = append(matches, entry.Content)
		}
	}

	matchesOmitted := max(len(matches)-maxErrorLines, 0)
	start := max(len(lines)-tailLines, 0)

	return stepTail{
		StepIndex:      step.StepIndex,
		StepName:       step.StepName,
		Job:            step.JobName,
		Conclusion:     step.Conclusion,
		LogNote:        logNote(step),
		Matches:        matches[matchesOmitted:],
		MatchesOmitted: matchesOmitted,
		Tail:           lines[start:],
		Omitted:        start,
	}
}
