package main

// journal.go — a batch that survives being killed.
//
// THE PROBLEM THIS SOLVES, measured on 20 Aug 2026: a six-sheet run was cut
// off by a timeout after five sheets had already been submitted and paid for.
// Re-running it submitted all six again, because the only record of the task
// ids was the summary printed at the very end — and that never printed. Credits
// bought nothing.
//
// So the id is written to disk the MOMENT it exists, before any polling starts,
// and a rerun reuses it. This is the same rule forge.py already follows for
// single sheets; the batch path simply never had it.
//
// Keyed by model + prompt, not by position in the file. Re-ordering the prompt
// file, or adding a line at the top, must not orphan work that is already paid
// for.

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

type JournalEntry struct {
	Key    string   `json:"key"`
	Model  string   `json:"model"`
	Prompt string   `json:"prompt"`
	TaskId string   `json:"taskId"`
	State  string   `json:"state"`
	Files  []string `json:"files,omitempty"`
	Error  string   `json:"error,omitempty"`
}

type Journal struct {
	path    string
	mu      sync.Mutex
	Entries map[string]*JournalEntry `json:"entries"`
}

func jobKey(model, prompt string) string {
	sum := sha1.Sum([]byte(model + "\x00" + prompt))
	return hex.EncodeToString(sum[:])[:16]
}

func OpenJournal(path string) (*Journal, error) {
	j := &Journal{path: path, Entries: map[string]*JournalEntry{}}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return j, nil
		}
		return nil, err
	}
	// A corrupt journal must not stop a run — worst case it re-submits, which
	// is the behaviour we had before it existed. Losing the file to a parse
	// error and refusing to work would be strictly worse.
	var loaded Journal
	if err := json.Unmarshal(data, &loaded); err == nil && loaded.Entries != nil {
		j.Entries = loaded.Entries
	}
	return j, nil
}

func (j *Journal) Get(model, prompt string) *JournalEntry {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.Entries[jobKey(model, prompt)]
}

// Put records an entry and flushes immediately. Buffering writes would
// reintroduce exactly the failure this file exists to prevent.
func (j *Journal) Put(e *JournalEntry) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.Entries[e.Key] = e
	return j.flushLocked()
}

func (j *Journal) flushLocked() error {
	if j.path == "" {
		return nil
	}
	if err := ensureDir(filepath.Dir(j.path)); err != nil {
		return err
	}
	data, err := json.MarshalIndent(j, "", "  ")
	if err != nil {
		return err
	}
	tmp := j.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	// Atomic replace: a crash mid-write must not leave a truncated journal,
	// because a truncated journal reads as "nothing was ever submitted".
	return os.Rename(tmp, j.path)
}

func (j *Journal) Sorted() []*JournalEntry {
	j.mu.Lock()
	defer j.mu.Unlock()
	out := make([]*JournalEntry, 0, len(j.Entries))
	for _, e := range j.Entries {
		out = append(out, e)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Prompt < out[b].Prompt })
	return out
}
