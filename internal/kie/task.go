package kie

import (
	"encoding/json"
	"fmt"
	"time"
)

// Task states as reported by the API.
const (
	StateSuccess    = "success"
	StateFail       = "fail"
	StateGenerating = "generating"
	StateTimeout    = "timeout"
)

type Task struct {
	TaskId          string   `json:"taskId"`
	Model           string   `json:"model"`
	State           string   `json:"state"`
	Param           string   `json:"param,omitempty"`
	ResultJson      string   `json:"resultJson,omitempty"`
	FailCode        string   `json:"failCode,omitempty"`
	FailMsg         string   `json:"failMsg,omitempty"`
	CostTime        int64    `json:"costTime,omitempty"`
	Progress        int      `json:"progress,omitempty"`
	CreditsConsumed float64  `json:"creditsConsumed,omitempty"` // the API sends 4.0, not 4
	ResultUrls      []string `json:"resultUrls"`
}

func (t *Task) Done() bool { return t.State == StateSuccess || t.State == StateFail }

// Failure is the reason a task did not produce output, as reported by the API.
func (t *Task) Failure() string {
	switch {
	case t.FailMsg != "" && t.FailCode != "":
		return fmt.Sprintf("%s (%s)", t.FailMsg, t.FailCode)
	case t.FailMsg != "":
		return t.FailMsg
	case t.State == StateTimeout:
		return "still running when we stopped watching"
	default:
		return ""
	}
}

func parseTask(raw json.RawMessage) (*Task, error) {
	var t Task
	if err := json.Unmarshal(raw, &t); err != nil {
		return nil, err
	}
	// resultJson is a JSON *string* that has to be parsed a second time; the
	// top-level resultUrls field is not populated.
	if t.ResultJson != "" {
		var parsed struct {
			ResultUrls []string `json:"resultUrls"`
		}
		if json.Unmarshal([]byte(t.ResultJson), &parsed) == nil && len(parsed.ResultUrls) > 0 {
			t.ResultUrls = parsed.ResultUrls
		}
	}
	return &t, nil
}

// Poll blocks until the task finishes or the timeout expires. A timeout is
// reported as state "timeout", never as a failure: we stopped watching, the
// job did not die.
func (c *Client) Poll(taskId string, interval, timeout time.Duration) (*Task, error) {
	start := time.Now()
	for {
		task, err := c.GetTask(taskId)
		if err != nil {
			return nil, err
		}
		if task.Done() {
			return task, nil
		}
		if time.Since(start) > timeout {
			task.State = StateTimeout
			return task, nil
		}
		time.Sleep(interval)
	}
}
