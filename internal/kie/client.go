// Package kie is the HTTP client for the kie.ai unified task API.
//
// Image, video and music are not separate APIs: they differ only in the model
// id and the shape of `input`. Two endpoints cover all of them.
package kie

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	DefaultBaseURL = "https://api.kie.ai"
	createPath     = "/api/v1/jobs/createTask"
	statusPath     = "/api/v1/jobs/recordInfo"
	creditPath     = "/api/v1/chat/credit"
)

// BaseURL is the API root, overridable with KIE_BASE_URL for staging or a proxy.
func BaseURL() string {
	if v := os.Getenv("KIE_BASE_URL"); v != "" {
		return strings.TrimRight(v, "/")
	}
	return DefaultBaseURL
}

type Client struct {
	apiKey  string
	baseURL string
	http    *http.Client
}

func New(apiKey string) (*Client, error) {
	if apiKey == "" {
		return nil, fmt.Errorf("missing API key")
	}
	return &Client{
		apiKey:  apiKey,
		baseURL: BaseURL(),
		http:    &http.Client{Timeout: 60 * time.Second},
	}, nil
}

type envelope struct {
	Code int             `json:"code"`
	Msg  string          `json:"msg"`
	Data json.RawMessage `json:"data"`
}

type Error struct {
	Message string
	Status  int
	Body    string
}

func (e *Error) Error() string { return e.Message }

func (c *Client) call(method, path string, query map[string]string, body interface{}) (json.RawMessage, error) {
	u, err := url.Parse(c.baseURL + path)
	if err != nil {
		return nil, err
	}
	if len(query) > 0 {
		q := u.Query()
		for k, v := range query {
			if v != "" {
				q.Set(k, v)
			}
		}
		u.RawQuery = q.Encode()
	}

	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(b)
	}

	req, err := http.NewRequest(method, u.String(), reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	res, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer res.Body.Close()

	raw, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}

	var env envelope
	_ = json.Unmarshal(raw, &env) // best effort: errors can be plain text

	// `code` alone is unreliable - the docs show a stray 505 next to
	// msg:"success" - so HTTP status and msg both get a vote.
	ok := res.StatusCode >= 200 && res.StatusCode < 300 &&
		(env.Code == 200 || strings.EqualFold(env.Msg, "success"))
	if !ok {
		msg := env.Msg
		if msg == "" {
			msg = fmt.Sprintf("HTTP %d", res.StatusCode)
		}
		return nil, &Error{Message: msg, Status: res.StatusCode, Body: string(raw)}
	}
	return env.Data, nil
}

// CreateTask submits one generation task and returns its id.
func (c *Client) CreateTask(model string, input map[string]interface{}, callbackURL string) (string, error) {
	body := map[string]interface{}{"model": model, "input": input}
	if callbackURL != "" {
		body["callBackUrl"] = callbackURL
	}
	raw, err := c.call(http.MethodPost, createPath, nil, body)
	if err != nil {
		return "", err
	}
	var data struct {
		TaskId string `json:"taskId"`
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		return "", err
	}
	if data.TaskId == "" {
		return "", fmt.Errorf("no taskId in response: %s", string(raw))
	}
	return data.TaskId, nil
}

// GetTask fetches one task record.
func (c *Client) GetTask(taskId string) (*Task, error) {
	raw, err := c.call(http.MethodGet, statusPath, map[string]string{"taskId": taskId}, nil)
	if err != nil {
		return nil, err
	}
	task, err := parseTask(raw)
	if err != nil {
		return nil, err
	}
	if task.TaskId == "" {
		task.TaskId = taskId
	}
	return task, nil
}

// Credits returns the raw balance payload; its shape is the API's business.
func (c *Client) Credits() (json.RawMessage, error) {
	return c.call(http.MethodGet, creditPath, nil, nil)
}
