package main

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

const defaultBaseURL = "https://api.kie.ai"

type KieClient struct {
	apiKey  string
	baseURL string
	http    *http.Client
}

// baseURL is the API root, overridable with KIE_BASE_URL for staging or a proxy.
func baseURL() string {
	if v := os.Getenv("KIE_BASE_URL"); v != "" {
		return strings.TrimRight(v, "/")
	}
	return defaultBaseURL
}

func NewKieClient(apiKey string) (*KieClient, error) {
	if apiKey == "" {
		return nil, fmt.Errorf("missing API key")
	}
	return &KieClient{
		apiKey:  apiKey,
		baseURL: baseURL(),
		http:    &http.Client{Timeout: 60 * time.Second},
	}, nil
}

type apiEnvelope struct {
	Code int             `json:"code"`
	Msg  string          `json:"msg"`
	Data json.RawMessage `json:"data"`
}

type KieError struct {
	Message string
	Status  int
	Body    string
}

func (e *KieError) Error() string { return e.Message }

func (c *KieClient) call(method, pathname string, query map[string]string, body interface{}) (json.RawMessage, error) {
	u, err := url.Parse(c.baseURL + pathname)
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

	var reqBody io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reqBody = bytes.NewReader(b)
	}

	req, err := http.NewRequest(method, u.String(), reqBody)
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

	var env apiEnvelope
	_ = json.Unmarshal(raw, &env)

	ok := res.StatusCode >= 200 && res.StatusCode < 300 &&
		(env.Code == 200 || strings.EqualFold(env.Msg, "success"))
	if !ok {
		msg := env.Msg
		if msg == "" {
			msg = fmt.Sprintf("HTTP %d", res.StatusCode)
		}
		return nil, &KieError{Message: msg, Status: res.StatusCode, Body: string(raw)}
	}
	return env.Data, nil
}

func (c *KieClient) CreateTask(model string, input map[string]interface{}, callbackURL string) (string, error) {
	body := map[string]interface{}{"model": model, "input": input}
	if callbackURL != "" {
		body["callBackUrl"] = callbackURL
	}
	raw, err := c.call(http.MethodPost, "/api/v1/jobs/createTask", nil, body)
	if err != nil {
		return "", err
	}
	var data struct {
		TaskId string `json:"taskId"`
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		return "", err
	}
	return data.TaskId, nil
}

type TaskInfo struct {
	TaskId          string   `json:"taskId"`
	Model           string   `json:"model"`
	State           string   `json:"state"`
	Param           string   `json:"param,omitempty"`
	ResultJson      string   `json:"resultJson,omitempty"`
	FailCode        string   `json:"failCode,omitempty"`
	FailMsg         string   `json:"failMsg,omitempty"`
	CostTime        int64    `json:"costTime,omitempty"`
	CompleteTime    int64    `json:"completeTime,omitempty"`
	CreateTime      int64    `json:"createTime,omitempty"`
	UpdateTime      int64    `json:"updateTime,omitempty"`
	Progress        int      `json:"progress,omitempty"`
	CreditsConsumed float64  `json:"creditsConsumed,omitempty"`
	ResultUrls      []string `json:"resultUrls"`
}

func (c *KieClient) GetTask(taskId string) (*TaskInfo, error) {
	raw, err := c.call(http.MethodGet, "/api/v1/jobs/recordInfo", map[string]string{"taskId": taskId}, nil)
	if err != nil {
		return nil, err
	}
	var info TaskInfo
	if err := json.Unmarshal(raw, &info); err != nil {
		return nil, err
	}
	if info.ResultJson != "" {
		var parsed struct {
			ResultUrls []string `json:"resultUrls"`
		}
		if json.Unmarshal([]byte(info.ResultJson), &parsed) == nil {
			info.ResultUrls = parsed.ResultUrls
		}
	}
	return &info, nil
}

func (c *KieClient) GetCredits() (json.RawMessage, error) {
	return c.call(http.MethodGet, "/api/v1/chat/credit", nil, nil)
}
