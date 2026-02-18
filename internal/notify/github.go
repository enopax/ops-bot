// Package notify implements notification channels for ops-bot.
package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
)

// GitHub implements the Notifier interface via GitHub Issues API.
type GitHub struct {
	owner  string
	repo   string
	token  string
	logger *slog.Logger
	client *http.Client
}

// NewGitHub creates a GitHub notifier.
// Token is read from the GITHUB_TOKEN environment variable.
func NewGitHub(ownerRepo string, logger *slog.Logger) (*GitHub, error) {
	token := os.Getenv("GITHUB_TOKEN")
	if token == "" {
		return nil, fmt.Errorf("notify: GITHUB_TOKEN not set")
	}

	owner, repo, err := splitOwnerRepo(ownerRepo)
	if err != nil {
		return nil, err
	}

	return &GitHub{
		owner:  owner,
		repo:   repo,
		token:  token,
		logger: logger.With("module", "notify", "channel", "github"),
		client: &http.Client{},
	}, nil
}

func (g *GitHub) CreateIssue(ctx context.Context, title, body string, labels []string) (string, error) {
	payload := map[string]any{
		"title":  title,
		"body":   body,
		"labels": labels,
	}

	resp, err := g.apiCall(ctx, "POST", fmt.Sprintf("/repos/%s/%s/issues", g.owner, g.repo), payload)
	if err != nil {
		return "", fmt.Errorf("create issue: %w", err)
	}

	url, _ := resp["html_url"].(string)
	number, _ := resp["number"].(float64)
	g.logger.Info("created issue", "number", int(number), "url", url)
	return url, nil
}

func (g *GitHub) UpdateIssue(ctx context.Context, issueID int, comment string) error {
	payload := map[string]any{
		"body": comment,
	}

	_, err := g.apiCall(ctx, "POST", fmt.Sprintf("/repos/%s/%s/issues/%d/comments", g.owner, g.repo, issueID), payload)
	if err != nil {
		return fmt.Errorf("update issue %d: %w", issueID, err)
	}

	g.logger.Info("commented on issue", "number", issueID)
	return nil
}

func (g *GitHub) CloseIssue(ctx context.Context, issueID int, comment string) error {
	// Add closing comment
	if comment != "" {
		if err := g.UpdateIssue(ctx, issueID, comment); err != nil {
			return err
		}
	}

	// Close the issue
	payload := map[string]any{
		"state": "closed",
	}

	_, err := g.apiCall(ctx, "PATCH", fmt.Sprintf("/repos/%s/%s/issues/%d", g.owner, g.repo, issueID), payload)
	if err != nil {
		return fmt.Errorf("close issue %d: %w", issueID, err)
	}

	g.logger.Info("closed issue", "number", issueID)
	return nil
}

func (g *GitHub) FindOpenIssue(ctx context.Context, label string) (int, error) {
	url := fmt.Sprintf("/repos/%s/%s/issues?state=open&labels=%s", g.owner, g.repo, label)

	resp, err := g.apiCallRaw(ctx, "GET", url, nil)
	if err != nil {
		return 0, fmt.Errorf("find issue: %w", err)
	}

	var issues []map[string]any
	if err := json.Unmarshal(resp, &issues); err != nil {
		return 0, fmt.Errorf("parse issues: %w", err)
	}

	if len(issues) > 0 {
		number, _ := issues[0]["number"].(float64)
		return int(number), nil
	}

	return 0, nil
}

func (g *GitHub) apiCall(ctx context.Context, method, path string, payload any) (map[string]any, error) {
	body, err := g.apiCallRaw(ctx, method, path, payload)
	if err != nil {
		return nil, err
	}

	var result map[string]any
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("parse response: %w", err)
	}
	return result, nil
}

func (g *GitHub) apiCallRaw(ctx context.Context, method, path string, payload any) ([]byte, error) {
	var bodyReader io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			return nil, fmt.Errorf("marshal payload: %w", err)
		}
		bodyReader = bytes.NewReader(data)
	}

	url := "https://api.github.com" + path
	req, err := http.NewRequestWithContext(ctx, method, url, bodyReader)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+g.token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := g.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("api call: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("api error %d: %s", resp.StatusCode, string(body))
	}

	return body, nil
}

func splitOwnerRepo(ownerRepo string) (string, string, error) {
	for i := range ownerRepo {
		if ownerRepo[i] == '/' {
			if i > 0 && i < len(ownerRepo)-1 {
				return ownerRepo[:i], ownerRepo[i+1:], nil
			}
		}
	}
	return "", "", fmt.Errorf("notify: invalid repo format %q (expected 'owner/repo')", ownerRepo)
}
