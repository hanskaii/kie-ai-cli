package jobs

// batch.go — submit serially, poll in parallel, never lose a paid task id.
//
// Submission stays deliberately serial and rate-limited: kie.ai allows 20
// requests per 10s, and a 429 on submit is indistinguishable from a generation
// that never started. Polling is parallel because generation already overlaps
// on the server - one stuck job must not hold up the downloads behind it.

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/hanskaii/kie-ai-cli/internal/catalog"
	"github.com/hanskaii/kie-ai-cli/internal/kie"
)

type Options struct {
	Model       *catalog.Model
	Prompts     []string
	OutDir      string
	JournalPath string
	Aspect      string
	Format      string
	Extra       map[string]string
	DelayMs     int
	Concurrency int
	Interval    time.Duration
	Timeout     time.Duration
	Wait        bool
	DryRun      bool
	RetryFailed bool
	Log         io.Writer // progress and warnings; nil silences them
}

type Plan struct {
	Model      string `json:"model"`
	Prompts    int    `json:"prompts"`
	Submit     int    `json:"submit"`
	Resume     int    `json:"resume"`
	Done       int    `json:"already_done"`
	EstCredits int    `json:"est_credits"`
	Journal    string `json:"journal"`
}

type Result struct {
	Plan       Plan     `json:"plan"`
	Success    int      `json:"success"`
	Incomplete int      `json:"incomplete"`
	Results    []*Entry `json:"results"`
}

// ReadPrompts reads one prompt per line, skipping blanks and # comments.
// Duplicates are dropped loudly: a duplicate line is a paid duplicate image,
// and silence about it is how a batch quietly costs double.
func ReadPrompts(file string, log io.Writer) ([]string, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var prompts []string
	seen := map[string]bool{}
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 1024*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if seen[line] {
			logf(log, "skip duplicate prompt: %.60s...\n", line)
			continue
		}
		seen[line] = true
		prompts = append(prompts, line)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if len(prompts) == 0 {
		return nil, fmt.Errorf("no prompts found in %s", file)
	}
	return prompts, nil
}

// Run plans the batch, submits what is missing, and (when Wait is set) polls
// and downloads. A DryRun stops after planning.
func Run(client *kie.Client, o Options) (*Result, error) {
	jr, err := OpenJournal(o.JournalPath)
	if err != nil {
		return nil, err
	}

	todo, plan := makePlan(jr, o)
	result := &Result{Plan: plan}
	if o.DryRun {
		result.Results = jr.Sorted()
		return result, nil
	}
	logf(o.Log, "batch: %d prompts, %d to submit, %d resuming, %d already done (~%d credits)\n",
		plan.Prompts, plan.Submit, plan.Resume, plan.Done, plan.EstCredits)

	if err := submit(client, jr, todo, o); err != nil {
		return nil, err
	}
	if o.Wait {
		collect(client, jr, o)
	}

	result.Results = jr.Sorted()
	for _, e := range result.Results {
		if e.State == kie.StateSuccess && len(e.Files) > 0 {
			result.Success++
		} else {
			result.Incomplete++
		}
	}
	return result, nil
}

// makePlan classifies every prompt against the journal. A task that has an id
// is polled, never resubmitted: it is already paid for.
func makePlan(jr *Journal, o Options) ([]string, Plan) {
	var todo []string
	plan := Plan{Model: o.Model.Id, Prompts: len(o.Prompts), Journal: o.JournalPath}

	for _, p := range o.Prompts {
		e := jr.Get(o.Model.Id, p)
		switch {
		case e == nil:
			todo = append(todo, p)
		case e.State == kie.StateSuccess && len(e.Files) > 0:
			plan.Done++
		case e.State == kie.StateFail && o.RetryFailed:
			todo = append(todo, p)
		case e.TaskId != "":
			plan.Resume++
		default:
			todo = append(todo, p)
		}
	}
	plan.Submit = len(todo)
	plan.EstCredits = len(todo) * CreditsPerTask(o.Model.Id)
	return todo, plan
}

func submit(client *kie.Client, jr *Journal, todo []string, o Options) error {
	for i, p := range todo {
		input, err := catalog.BuildInput(o.Model, catalog.BuildOpts{
			Prompt: p, Aspect: o.Aspect, Format: o.Format, Extra: o.Extra, Warn: o.Log,
		})
		if err != nil {
			return err // a malformed input is a bug in the call, not a bad prompt
		}

		e := &Entry{Key: Key(o.Model.Id, p), Model: o.Model.Id, Prompt: p}
		taskId, err := client.CreateTask(o.Model.Id, input, "")
		if err != nil {
			// Recorded against its own entry; the batch continues, because
			// aborting abandons every task already paid for in this run.
			e.State, e.Error = StateSubmitFailed, err.Error()
			_ = jr.Put(e)
			logf(o.Log, "submit failed: %v\n", err)
		} else {
			e.TaskId, e.State = taskId, StateSubmitted
			if err := jr.Put(e); err != nil {
				return fmt.Errorf("journal write failed after paying for %s: %w", taskId, err)
			}
		}
		if i < len(todo)-1 {
			time.Sleep(time.Duration(o.DelayMs) * time.Millisecond)
		}
	}
	return nil
}

func collect(client *kie.Client, jr *Journal, o Options) {
	var pending []*Entry
	for _, e := range jr.Sorted() {
		if e.TaskId != "" && !(e.State == kie.StateSuccess && len(e.Files) > 0) {
			pending = append(pending, e)
		}
	}

	sem := make(chan struct{}, o.Concurrency)
	var wg sync.WaitGroup
	for _, e := range pending {
		wg.Add(1)
		go func(e *Entry) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			task, err := client.Poll(e.TaskId, o.Interval, o.Timeout)
			if err != nil {
				// Left as "submitted" on purpose: a poll error means we stopped
				// watching, not that the job died. The next run picks the same
				// id back up instead of paying again.
				e.Error = err.Error()
				_ = jr.Put(e)
				logf(o.Log, "poll %s: %v\n", e.TaskId, err)
				return
			}
			e.State = task.State
			if task.State == kie.StateSuccess {
				if files, derr := task.Download(o.OutDir, o.Model.Ext()); derr != nil {
					e.Error = derr.Error()
				} else {
					e.Files = files
				}
			}
			_ = jr.Put(e)
		}(e)
	}
	wg.Wait()
}

// CreditsPerTask estimates one task. Measured charges come first - they are
// what this account was actually billed - and the published rate card fills in
// the rest. A per-second model returns 0: its cost depends on a duration the
// batch does not know, and a wrong number here is worse than no number.
//
// Where the rate card is used the dearest tier is quoted, because overshooting
// a budget check is recoverable and undershooting it is a surprise bill.
func CreditsPerTask(model string) int {
	switch {
	case strings.Contains(model, "gpt-image-2"):
		return 16 // measured at 4K, 20 Aug 2026
	case strings.Contains(model, "nano-banana"):
		return 4
	case strings.Contains(model, "seedream"):
		return 5
	}
	if p := catalog.PricingFor(model); p != nil && p.Unit != "second" {
		return int(math.Ceil(p.Max()))
	}
	return 0 // unknown: report 0 rather than invent a number
}

func logf(w io.Writer, format string, args ...interface{}) {
	if w == nil {
		return
	}
	fmt.Fprintf(w, format, args...)
}
