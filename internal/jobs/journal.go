// Package jobs runs long, resumable batches against the kie.ai task API.
package jobs

// journal.go — a batch that survives being killed.
//
// A run that is killed after submitting has already been charged. If the only
// record of the task ids is the summary printed at the end, that summary never
// prints and the credits bought nothing - so the id is written to disk the
// MOMENT it exists, before any polling starts, and a rerun reuses it.
//
// Keyed by model + prompt, not by position in the file: re-ordering the prompt
// file, or adding a line at the top, must not orphan work already paid for.

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

// Entry states. A timeout deliberately leaves the entry as StateSubmitted.
const (
	StateSubmitted    = "submitted"
	StateSubmitFailed = "submit_failed"
)

type Entry struct {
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
	Entries map[string]*Entry `json:"entries"`
}

func Key(model, prompt string) string {
	sum := sha1.Sum([]byte(model + "\x00" + prompt))
	return hex.EncodeToString(sum[:])[:16]
}

func OpenJournal(path string) (*Journal, error) {
	j := &Journal{path: path, Entries: map[string]*Entry{}}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return j, nil
		}
		return nil, err
	}
	// A corrupt journal must not stop a run - worst case it re-submits, which
	// is the behaviour before the journal existed. Refusing to work because
	// the bookkeeping file failed to parse is strictly worse.
	var loaded Journal
	if err := json.Unmarshal(data, &loaded); err == nil && loaded.Entries != nil {
		j.Entries = loaded.Entries
	}
	return j, nil
}

func (j *Journal) Get(model, prompt string) *Entry {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.Entries[Key(model, prompt)]
}

// Put records an entry and flushes immediately. Buffering writes would
// reintroduce exactly the failure this file exists to prevent.
func (j *Journal) Put(e *Entry) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.Entries[e.Key] = e
	return j.flushLocked()
}

func (j *Journal) flushLocked() error {
	if j.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(j.path), 0o755); err != nil {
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

func (j *Journal) Sorted() []*Entry {
	j.mu.Lock()
	defer j.mu.Unlock()
	out := make([]*Entry, 0, len(j.Entries))
	for _, e := range j.Entries {
		out = append(out, e)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Prompt < out[b].Prompt })
	return out
}
