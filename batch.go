package main

// batch.go — long-running, parallel, resumable batch generation.
//
// Three things the previous version got wrong, all of them costing credits:
//
//  1. NO RECORD UNTIL THE END. Task ids only reached the user in the final
//     summary, so a run killed at 90% had paid for everything and could prove
//     nothing. Now every id goes to the journal the moment it is issued, and a
//     rerun resumes. See journal.go.
//
//  2. ONE ERROR KILLED THE WHOLE BATCH. `return err` inside the poll loop
//     abandoned every other task that had already been paid for. Now a failure
//     is recorded against its own entry and the rest continue.
//
//  3. POLLED IN LOCK-STEP. Task two was not looked at until task one finished,
//     so one stuck job held up every download behind it. Generation is
//     asynchronous and already overlapping — the polling should be too.
//
// Submission stays deliberately serial and rate-limited. kie.ai allows 20
// requests per 10s; firing a hundred submissions in parallel to save two
// seconds risks a 429 storm, and a 429 on submit is indistinguishable from a
// generation that never started.

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type batchOpts struct {
	model       string
	aspect      string
	format      string
	outDir      string
	journalPath string
	delayMs     int
	concurrency int
	interval    time.Duration
	timeout     time.Duration
	wait        bool
	dryRun      bool
	retry       bool
	extra       map[string]interface{}
}

func readPrompts(file string) ([]string, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var prompts []string
	seen := map[string]bool{}
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 1024*1024), 1024*1024) // a resolved sheet prompt is ~4 KB
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		// A duplicate line is a paid duplicate image. Dropping it silently is
		// wrong too, so it is dropped loudly on stderr.
		if seen[line] {
			fmt.Fprintf(os.Stderr, "skip duplicate prompt: %.60s...\n", line)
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

func cmdBatch(args []string) error {
	inputPairs, argv := extractRepeated(args, "input")
	a := parseArgs(argv, map[string]bool{"wait": true, "dry-run": true, "retry-failed": true})
	if len(a.Positional) == 0 {
		return fmt.Errorf("usage: kie batch <prompts.txt> [--model id] [--out dir] [--wait] " +
			"[--concurrency 4] [--wait-interval 3s] [--wait-timeout 15m] [--journal path] " +
			"[--dry-run] [--retry-failed] [--delay-ms 700]")
	}

	o := batchOpts{
		model:       a.GetDefault(DefaultModel, "model", "m"),
		outDir:      a.GetDefault(".", "out", "o"),
		delayMs:     700,
		concurrency: 4,
		interval:    3 * time.Second,
		timeout:     15 * time.Minute,
		wait:        a.GetBool("wait"),
		dryRun:      a.GetBool("dry-run"),
		retry:       a.GetBool("retry-failed"),
		extra:       map[string]interface{}{},
	}
	o.aspect, _ = a.Get("aspect", "a")
	o.format, _ = a.Get("format", "f")

	if v, ok := a.Get("delay-ms"); ok {
		n, err := strconv.Atoi(v)
		if err != nil {
			return fmt.Errorf("invalid --delay-ms value %q", v)
		}
		o.delayMs = n
	}
	if v, ok := a.Get("concurrency", "c"); ok {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return fmt.Errorf("invalid --concurrency value %q", v)
		}
		o.concurrency = n
	}
	if v, ok := a.Get("wait-interval"); ok {
		d, err := time.ParseDuration(v)
		if err != nil {
			return fmt.Errorf("invalid --wait-interval value %q", v)
		}
		o.interval = d
	}
	if v, ok := a.Get("wait-timeout"); ok {
		d, err := time.ParseDuration(v)
		if err != nil {
			return fmt.Errorf("invalid --wait-timeout value %q", v)
		}
		o.timeout = d
	}
	for _, p := range inputPairs {
		k, v, err := parseKV(p)
		if err != nil {
			return err
		}
		o.extra[k] = v
	}
	o.journalPath = a.GetDefault(filepath.Join(o.outDir, ".kie-journal.json"), "journal")

	prompts, err := readPrompts(a.Positional[0])
	if err != nil {
		return err
	}

	jr, err := OpenJournal(o.journalPath)
	if err != nil {
		return err
	}

	// Plan first, and say what it costs, BEFORE spending anything. The credit
	// figure is what we have measured on this account, not a published rate —
	// see creditsPerImage.
	var todo []string
	var resumed, done int
	for _, p := range prompts {
		e := jr.Get(o.model, p)
		switch {
		case e == nil:
			todo = append(todo, p)
		case e.State == "success" && len(e.Files) > 0:
			done++
		case e.State == "fail" && o.retry:
			todo = append(todo, p)
		case e.TaskId != "":
			resumed++ // submitted and paid for; poll it, do not resubmit
		default:
			todo = append(todo, p)
		}
	}

	plan := map[string]interface{}{
		"model": o.model, "prompts": len(prompts),
		"submit": len(todo), "resume": resumed, "already_done": done,
		"est_credits": len(todo) * creditsPerImage(o.model),
		"journal":     o.journalPath,
	}
	if o.dryRun {
		outputJSON(map[string]interface{}{"plan": plan}, true)
		return nil
	}
	fmt.Fprintf(os.Stderr, "batch: %d prompts, %d to submit, %d resuming, %d already done (~%d credits)\n",
		len(prompts), len(todo), resumed, done, plan["est_credits"])

	apiKey, err := loadApiKey(a.GetDefault("", "api-key"))
	if err != nil {
		return err
	}
	client, err := NewKieClient(apiKey)
	if err != nil {
		return err
	}
	if err := ensureDir(o.outDir); err != nil {
		return err
	}

	// PHASE 1 — submit, serially and rate-limited, journalling each id as it
	// is issued. A submit failure is recorded and the batch continues: one bad
	// prompt must not strand the ones that worked.
	for i, p := range todo {
		input, err := BuildInput(o.model, BuildOpts{
			Prompt: p, Aspect: o.aspect, Format: o.format, Extra: o.extra})
		if err != nil {
			return err // a malformed input is a bug in the call, not a bad prompt
		}
		e := &JournalEntry{Key: jobKey(o.model, p), Model: o.model, Prompt: p}
		taskId, err := client.CreateTask(o.model, input, "")
		if err != nil {
			e.State, e.Error = "submit_failed", err.Error()
			_ = jr.Put(e)
			fmt.Fprintf(os.Stderr, "submit gagal: %v\n", err)
		} else {
			e.TaskId, e.State = taskId, "submitted"
			if err := jr.Put(e); err != nil {
				return fmt.Errorf("journal write failed after paying for %s: %w", taskId, err)
			}
		}
		if i < len(todo)-1 {
			sleepMs(o.delayMs)
		}
	}

	if !o.wait {
		outputJSON(map[string]interface{}{"plan": plan, "results": jr.Sorted()}, true)
		return nil
	}

	// PHASE 2 — poll in parallel. Every entry that has a task id and is not
	// already downloaded gets a worker.
	var pending []*JournalEntry
	for _, e := range jr.Sorted() {
		if e.TaskId != "" && !(e.State == "success" && len(e.Files) > 0) {
			pending = append(pending, e)
		}
	}

	sem := make(chan struct{}, o.concurrency)
	var wg sync.WaitGroup
	for _, e := range pending {
		wg.Add(1)
		go func(e *JournalEntry) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			info, err := pollTask(client, e.TaskId, o.interval, o.timeout)
			if err != nil {
				// Left as "submitted" on purpose, NOT "fail": a timeout means
				// we stopped watching, not that the job died. The next run
				// picks the same id back up instead of paying again.
				e.Error = err.Error()
				_ = jr.Put(e)
				fmt.Fprintf(os.Stderr, "poll %s: %v\n", e.TaskId, err)
				return
			}
			e.State = info.State
			if info.State == "success" {
				files, derr := downloadResult(info, o.outDir)
				if derr != nil {
					e.Error = derr.Error()
				} else {
					e.Files = files
				}
			}
			_ = jr.Put(e)
		}(e)
	}
	wg.Wait()

	results := jr.Sorted()
	ok, failed := 0, 0
	for _, e := range results {
		if e.State == "success" && len(e.Files) > 0 {
			ok++
		} else {
			failed++
		}
	}
	outputJSON(map[string]interface{}{
		"plan": plan, "success": ok, "incomplete": failed, "results": results,
	}, failed == 0)
	return nil
}

// creditsPerImage is what this account has been CHARGED, not a published rate
// card. kie.ai does not document per-model pricing in a form we can read at
// runtime, so this is here to catch an order-of-magnitude mistake before it
// happens — never to be quoted as fact.
func creditsPerImage(model string) int {
	switch {
	case strings.Contains(model, "gpt-image-2"):
		return 16 // measured at 4K, 20 Aug 2026
	case strings.Contains(model, "nano-banana"):
		return 4
	case strings.Contains(model, "seedream"):
		return 5
	default:
		return 0 // unknown: report 0 rather than invent a number
	}
}
