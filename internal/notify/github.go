package notify

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// GitHub opens and closes incident issues through the REST API.
type GitHub struct {
	Token    string // GITHUB_TOKEN from Actions
	Repo     string // "owner/name"
	Assignee string // optional; assigning triggers a GitHub notification email
	API      string // defaults to https://api.github.com
}

var httpClient = &http.Client{Timeout: 20 * time.Second}

// OpenIssue creates an issue and returns its number.
func (g GitHub) OpenIssue(title, body string) (int, error) {
	payload := map[string]any{"title": title, "body": body}
	if g.Assignee != "" {
		payload["assignees"] = []string{g.Assignee}
	}
	var out struct {
		Number int `json:"number"`
	}
	err := g.do(http.MethodPost, "/repos/"+g.Repo+"/issues", payload, &out)
	if err != nil && g.Assignee != "" {
		// The assignee may be invalid (e.g. an organization). Retry without it.
		delete(payload, "assignees")
		err = g.do(http.MethodPost, "/repos/"+g.Repo+"/issues", payload, &out)
	}
	return out.Number, err
}

// CloseIssue adds a comment and closes the issue.
func (g GitHub) CloseIssue(number int, comment string) error {
	path := fmt.Sprintf("/repos/%s/issues/%d", g.Repo, number)
	if err := g.do(http.MethodPost, path+"/comments", map[string]string{"body": comment}, nil); err != nil {
		return err
	}
	return g.do(http.MethodPatch, path, map[string]string{"state": "closed", "state_reason": "completed"}, nil)
}

func (g GitHub) do(method, path string, payload, out any) error {
	api := g.API
	if api == "" {
		api = "https://api.github.com"
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(method, api+path, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+g.Token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("Content-Type", "application/json")
	resp, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("github %s %s: %w", method, path, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 300 {
		return fmt.Errorf("github %s %s: HTTP %d: %s", method, path, resp.StatusCode, body)
	}
	if out != nil {
		return json.Unmarshal(body, out)
	}
	return nil
}
