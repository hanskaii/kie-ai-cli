package cli

import (
	"fmt"
	"io"
	"time"

	"github.com/hanskaii/kie-ai-cli/internal/catalog"
	"github.com/hanskaii/kie-ai-cli/internal/kie"
)

func jobCmd(args []string) error {
	sub, rest := subcommand(args, "status")
	switch sub {
	case "status", "get":
		return jobStatus(rest)
	case "wait", "watch":
		return jobWait(rest)
	case "download", "fetch":
		return jobDownload(rest)
	default:
		return fmt.Errorf("unknown subcommand %q. Usage: kie job status|wait|download <taskId>", sub)
	}
}

func jobStatus(args []string) error {
	a := Parse(args, nil)
	if len(a.Positional) == 0 {
		return fmt.Errorf("usage: kie job status <taskId>")
	}
	client, err := newClient(args)
	if err != nil {
		return err
	}
	task, err := client.GetTask(a.Positional[0])
	if err != nil {
		return err
	}

	Render(task, func(w io.Writer) {
		rows := [][]string{
			{"task", task.TaskId},
			{"model", task.Model},
			{"state", stateColor(task.State)},
		}
		if task.CreditsConsumed > 0 {
			rows = append(rows, []string{"credits", fmt.Sprintf("%.0f", task.CreditsConsumed)})
		}
		if task.FailMsg != "" {
			rows = append(rows, []string{"error", task.FailMsg})
		}
		table(w, rows)
		for _, u := range task.ResultUrls {
			fmt.Fprintln(w, u)
		}
	})
	return nil
}

func jobWait(args []string) error {
	a := Parse(args, map[string]bool{"download": true, "d": true})
	if len(a.Positional) == 0 {
		return fmt.Errorf("usage: kie job wait <taskId...> [--download] [--out dir]")
	}
	interval, err := a.Duration(3*time.Second, "interval", "wait-interval")
	if err != nil {
		return err
	}
	timeout, err := a.Duration(10*time.Minute, "timeout", "wait-timeout")
	if err != nil {
		return err
	}
	outDir := a.String(".", "out", "o")
	download := a.Bool("download", "d")

	client, err := newClient(args)
	if err != nil {
		return err
	}

	type result struct {
		TaskId string   `json:"taskId"`
		State  string   `json:"state"`
		Files  []string `json:"files,omitempty"`
		Urls   []string `json:"urls,omitempty"`
	}
	results := make([]result, 0, len(a.Positional))

	for _, taskId := range a.Positional {
		task, err := client.Poll(taskId, interval, timeout)
		if err != nil {
			return err
		}
		r := result{TaskId: taskId, State: task.State, Urls: task.ResultUrls}
		if download && task.State == kie.StateSuccess {
			files, err := task.Download(outDir, extFor(task.Model))
			if err != nil {
				return err
			}
			r.Files = files
		}
		results = append(results, r)
	}

	Render(map[string]interface{}{"watched": len(results), "results": results}, func(w io.Writer) {
		for _, r := range results {
			fmt.Fprintf(w, "%s %s\n", r.TaskId, stateColor(r.State))
			for _, f := range r.Files {
				fmt.Fprintf(w, "  %s\n", f)
			}
			if len(r.Files) == 0 {
				for _, u := range r.Urls {
					fmt.Fprintf(w, "  %s\n", u)
				}
			}
		}
	})
	return nil
}

func jobDownload(args []string) error {
	a := Parse(args, nil)
	if len(a.Positional) == 0 {
		return fmt.Errorf("usage: kie job download <taskId> [--out dir]")
	}
	taskId := a.Positional[0]
	outDir := a.String(".", "out", "o")

	client, err := newClient(args)
	if err != nil {
		return err
	}
	task, err := client.GetTask(taskId)
	if err != nil {
		return err
	}
	if task.State != kie.StateSuccess {
		return fmt.Errorf("task %s is not finished yet (state: %s)", taskId, task.State)
	}
	files, err := task.Download(outDir, extFor(task.Model))
	if err != nil {
		return err
	}

	Render(map[string]interface{}{"taskId": taskId, "files": files}, func(w io.Writer) {
		for _, f := range files {
			fmt.Fprintf(w, "%s %s\n", paint(green, "✓"), f)
		}
	})
	return nil
}

// extFor asks the catalog what a model's output usually is; unknown models
// fall back to an image extension, which the URL itself usually overrides.
func extFor(model string) string {
	if m, err := catalog.Find(model); err == nil {
		return m.Ext()
	}
	return "png"
}

func stateColor(state string) string {
	switch state {
	case kie.StateSuccess:
		return paint(green, state)
	case kie.StateFail:
		return paint(red, state)
	default:
		return paint(yellow, state)
	}
}
