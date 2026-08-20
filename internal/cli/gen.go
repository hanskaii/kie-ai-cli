package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/hanskaii/kie-ai-cli/internal/catalog"
	"github.com/hanskaii/kie-ai-cli/internal/config"
	"github.com/hanskaii/kie-ai-cli/internal/jobs"
	"github.com/hanskaii/kie-ai-cli/internal/kie"
)

func genCmd(args []string) error {
	sub, rest := subcommand(args, "create")
	switch sub {
	case "create", "new":
		return genCreate(rest)
	case "batch":
		return genBatch(rest)
	default:
		// "kie gen <prompt>" is the common case; treat it as create.
		return genCreate(args)
	}
}

// genFlags are the parts shared by create and batch.
type genFlags struct {
	model  *catalog.Model
	aspect string
	format string
	outDir string
	extra  map[string]string
	wait   bool
}

func parseGenFlags(a *Args) (genFlags, error) {
	var g genFlags
	model, err := catalog.Find(a.String(catalog.Default, "model", "m"))
	if err != nil {
		return g, err
	}
	extra, err := a.InputMap()
	if err != nil {
		return g, err
	}
	g = genFlags{
		model:  model,
		aspect: a.String("", "aspect", "a"),
		format: a.String("", "format", "f"),
		outDir: a.String(".", "out", "o"),
		extra:  extra,
		wait:   a.Bool("wait", "w"),
	}
	return g, nil
}

func genCreate(args []string) error {
	a := Parse(args, map[string]bool{"wait": true, "w": true})
	g, err := parseGenFlags(a)
	if err != nil {
		return err
	}

	prompt := joinPositional(a.Positional)
	// Editing, upscaling and audio models take URLs rather than text, so a
	// prompt is mandatory only when the model actually requires one.
	if prompt == "" && g.model.IsRequired(g.model.PromptParam()) {
		return fmt.Errorf(`prompt is required for %s. Usage: kie gen create "<prompt>" [--model id]`, g.model.Id)
	}

	seed, err := a.IntPtr("seed")
	if err != nil {
		return err
	}
	count, err := a.Int(1, "count", "n")
	if err != nil {
		return err
	}
	if count < 1 {
		return fmt.Errorf("--count must be at least 1")
	}
	interval, err := a.Duration(3*time.Second, "wait-interval", "interval")
	if err != nil {
		return err
	}
	timeout, err := a.Duration(10*time.Minute, "wait-timeout", "timeout")
	if err != nil {
		return err
	}

	input, err := catalog.BuildInput(g.model, catalog.BuildOpts{
		Prompt: prompt, Aspect: g.aspect, Format: g.format, Seed: seed,
		Negative: a.StringPtr("negative"), Extra: g.extra, Warn: os.Stderr,
	})
	if err != nil {
		return err
	}

	key, err := config.APIKey(a.String("", "api-key"))
	if err != nil {
		return err
	}
	client, err := kie.New(key)
	if err != nil {
		return err
	}

	type result struct {
		TaskId string   `json:"taskId"`
		Model  string   `json:"model"`
		State  string   `json:"state,omitempty"`
		Files  []string `json:"files,omitempty"`
		Error  string   `json:"error,omitempty"`
	}
	results := make([]result, 0, count)

	for i := 0; i < count; i++ {
		taskId, err := client.CreateTask(g.model.Id, input, "")
		if err != nil {
			return err
		}
		results = append(results, result{TaskId: taskId, Model: g.model.Id})
		if i < count-1 {
			time.Sleep(700 * time.Millisecond) // stay under 20 requests / 10s
		}
	}

	if g.wait {
		for i, r := range results {
			task, err := client.Poll(r.TaskId, interval, timeout)
			if err != nil {
				return err
			}
			results[i].State = task.State
			switch task.State {
			case kie.StateSuccess:
				files, err := task.Download(g.outDir, g.model.Ext())
				if err != nil {
					return err
				}
				results[i].Files = files
			default:
				results[i].Error = task.Failure()
			}
		}
	}

	failed := 0
	for _, r := range results {
		if r.State == kie.StateFail {
			failed++
		}
	}

	renderOK := failed == 0
	renderResults(map[string]interface{}{
		"submitted": len(results), "input": input, "results": results,
	}, renderOK, func(w io.Writer) {
		for _, r := range results {
			switch {
			case len(r.Files) > 0:
				fmt.Fprintf(w, "%s %s\n", paint(green, "✓"), r.Files[0])
				for _, f := range r.Files[1:] {
					fmt.Fprintf(w, "  %s\n", f)
				}
			case r.State == kie.StateFail:
				fmt.Fprintf(w, "%s %s %s\n", paint(red, "✗"), r.TaskId, r.Error)
			case r.State != "":
				fmt.Fprintf(w, "%s %s (%s)\n", paint(yellow, "•"), r.TaskId, r.State)
			default:
				fmt.Fprintf(w, "%s %s submitted\n", paint(green, "→"), r.TaskId)
			}
		}
		if !g.wait {
			fmt.Fprintf(w, "\nCollect with: kie job wait %s --download --out %s\n",
				results[0].TaskId, g.outDir)
		}
	})
	if failed > 0 {
		return &ExitError{Reason: fmt.Sprintf("%d of %d tasks failed", failed, len(results))}
	}
	return nil
}

func genBatch(args []string) error {
	a := Parse(args, map[string]bool{
		"wait": true, "w": true, "dry-run": true, "retry-failed": true,
	})
	if len(a.Positional) == 0 {
		return fmt.Errorf("usage: kie gen batch <prompts.txt> [--model id] [--out dir] [--wait]")
	}
	g, err := parseGenFlags(a)
	if err != nil {
		return err
	}

	prompts, err := jobs.ReadPrompts(a.Positional[0], os.Stderr)
	if err != nil {
		return err
	}
	delayMs, err := a.Int(700, "delay-ms")
	if err != nil {
		return err
	}
	concurrency, err := a.Int(4, "concurrency", "c")
	if err != nil {
		return err
	}
	if concurrency < 1 {
		return fmt.Errorf("--concurrency must be at least 1")
	}
	interval, err := a.Duration(3*time.Second, "wait-interval")
	if err != nil {
		return err
	}
	timeout, err := a.Duration(15*time.Minute, "wait-timeout")
	if err != nil {
		return err
	}

	opts := jobs.Options{
		Model:       g.model,
		Prompts:     prompts,
		OutDir:      g.outDir,
		JournalPath: a.String(filepath.Join(g.outDir, ".kie-journal.json"), "journal"),
		Aspect:      g.aspect,
		Format:      g.format,
		Extra:       g.extra,
		DelayMs:     delayMs,
		Concurrency: concurrency,
		Interval:    interval,
		Timeout:     timeout,
		Wait:        g.wait,
		DryRun:      a.Bool("dry-run"),
		RetryFailed: a.Bool("retry-failed"),
		Log:         os.Stderr,
	}

	client, err := newClient(args)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(opts.OutDir, 0o755); err != nil {
		return err
	}

	res, err := jobs.Run(client, opts)
	if err != nil {
		return err
	}

	renderResults(res, res.Incomplete == 0, func(w io.Writer) {
		p := res.Plan
		if opts.DryRun {
			fmt.Fprintf(w, "plan for %s\n", paint(bold, p.Model))
			table(w, [][]string{
				{"prompts", fmt.Sprint(p.Prompts)},
				{"to submit", fmt.Sprint(p.Submit)},
				{"resuming", fmt.Sprint(p.Resume)},
				{"already done", fmt.Sprint(p.Done)},
				{"est. credits", fmt.Sprint(p.EstCredits)},
				{"journal", p.Journal},
			})
			return
		}
		fmt.Fprintf(w, "%d succeeded, %d incomplete (journal: %s)\n",
			res.Success, res.Incomplete, p.Journal)
		for _, e := range res.Results {
			switch {
			case len(e.Files) > 0:
				fmt.Fprintf(w, "%s %s\n", paint(green, "✓"), e.Files[0])
			case e.Error != "":
				fmt.Fprintf(w, "%s %s %s\n", paint(red, "✗"), e.TaskId, e.Error)
			default:
				fmt.Fprintf(w, "%s %s (%s)\n", paint(yellow, "•"), e.TaskId, e.State)
			}
		}
	})
	if !opts.DryRun && res.Incomplete > 0 {
		// Reported above, and the journal makes the rerun cheap - but the exit
		// code has to say something went wrong.
		return &ExitError{Reason: fmt.Sprintf("%d tasks incomplete", res.Incomplete)}
	}
	return nil
}

func joinPositional(parts []string) string {
	out := ""
	for _, p := range parts {
		if out != "" {
			out += " "
		}
		out += p
	}
	return out
}
