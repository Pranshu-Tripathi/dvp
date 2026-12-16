package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"dv/internal/store"
)

const jiraLimit = 100

var jiraProject = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)
var jiraID = regexp.MustCompile(`^[0-9]+$`)

func jiraQuery(config store.JiraConfig) (string, error) {
	if jql := strings.TrimSpace(config.JQL); jql != "" {
		return jql, nil
	}
	query := "assignee = currentUser() AND statusCategory != Done"
	if project := strings.TrimSpace(config.Project); project != "" {
		if !jiraProject.MatchString(project) {
			return "", errors.New("enter a Jira project key or use custom JQL")
		}
		query += ` AND project = "` + project + `"`
	}
	return query + " ORDER BY updated DESC", nil
}

func jiraCLI(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "acli", append([]string{"jira"}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err == nil {
		return out, nil
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if errors.Is(err, exec.ErrNotFound) {
		return nil, errors.New("install the Atlassian CLI (acli) and run acli jira auth login")
	}
	msg := strings.TrimSpace(stderr.String())
	if msg == "" {
		msg = strings.TrimSpace(string(out))
	}
	if msg == "" {
		msg = err.Error()
	}
	return nil, fmt.Errorf("acli: %s", msg)
}

func jiraSite(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Hostname() == "" || u.Port() != "" || strings.Trim(u.Path, "/") != "" || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("enter the HTTPS hostname of your Jira site")
	}
	return strings.ToLower(u.Hostname()), nil
}

// acli search uses its active account. Never switch that global account for a board.
func activeJiraSite(ctx context.Context, expected string) (string, error) {
	out, err := jiraCLI(ctx, "auth", "status")
	if err != nil {
		return "", fmt.Errorf("check acli jira auth login: %w", err)
	}
	for line := range strings.SplitSeq(string(out), "\n") {
		value, ok := strings.CutPrefix(strings.TrimSpace(line), "Site:")
		if !ok {
			continue
		}
		active, err := jiraSite(value)
		if err != nil {
			return "", err
		}
		if strings.TrimSpace(expected) != "" {
			site, err := jiraSite(expected)
			if err != nil {
				return "", err
			}
			if site != active {
				return "", fmt.Errorf("acli is signed in to %s. Run acli jira auth switch to select %s", active, site)
			}
		}
		return active, nil
	}
	return "", errors.New("could not find the active site in acli jira auth status")
}

type jiraIssue struct {
	ID     string `json:"id"`
	Key    string `json:"key"`
	Fields struct {
		Summary     string          `json:"summary"`
		Description json.RawMessage `json:"description,omitempty"`
	} `json:"fields"`
}

func searchJira(ctx context.Context, jql, fields string) ([]jiraIssue, error) {
	out, err := jiraCLI(ctx, "workitem", "search", "--jql", jql, "--fields", fields, "--limit", "101", "--json")
	if err != nil {
		return nil, err
	}
	var issues []jiraIssue
	if err := json.Unmarshal(out, &issues); err != nil {
		return nil, fmt.Errorf("reading acli search results: %w", err)
	}
	for _, issue := range issues {
		if !jiraID.MatchString(issue.ID) || issue.Key == "" || strings.TrimSpace(issue.Fields.Summary) == "" {
			return nil, errors.New("acli returned an issue without its ID, key or summary")
		}
	}
	return issues, nil
}

// Jira Cloud descriptions can be plain text or Atlassian Document Format.
type jiraNode struct {
	Type    string
	Text    string
	Attrs   struct{ Text, URL, Alt, ShortName string }
	Content []jiraNode
	Marks   []struct {
		Type  string
		Attrs struct{ Href string }
	}
}

func (n jiraNode) write(b *strings.Builder) {
	switch n.Type {
	case "listItem":
		b.WriteString("- ")
	case "mention":
		b.WriteString(n.Attrs.Text)
	case "inlineCard", "blockCard":
		b.WriteString(n.Attrs.URL)
	case "emoji":
		b.WriteString(n.Attrs.ShortName)
	case "media":
		b.WriteString(n.Attrs.Alt)
	}
	b.WriteString(n.Text)
	for _, mark := range n.Marks {
		if mark.Type == "link" && mark.Attrs.Href != "" && mark.Attrs.Href != n.Text {
			fmt.Fprintf(b, " (%s)", mark.Attrs.Href)
		}
	}
	for _, child := range n.Content {
		child.write(b)
	}
	switch n.Type {
	case "paragraph", "heading", "hardBreak", "codeBlock", "tableRow":
		b.WriteByte('\n')
	}
}

func jiraDescription(raw json.RawMessage) (string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return "", nil
	}
	var plain string
	if json.Unmarshal(raw, &plain) == nil {
		return plain, nil
	}
	var doc jiraNode
	if err := json.Unmarshal(raw, &doc); err != nil {
		return "", err
	}
	var b strings.Builder
	doc.write(&b)
	return strings.TrimSpace(b.String()), nil
}

func (s *Server) handleJiraPreview(w http.ResponseWriter, r *http.Request) {
	if !s.drivesBoard() {
		writeErr(w, http.StatusConflict, errNotDriver)
		return
	}
	var config store.JiraConfig
	if err := json.NewDecoder(r.Body).Decode(&config); err != nil {
		writeErr(w, 400, err)
		return
	}
	query, err := jiraQuery(config)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Minute)
	defer cancel()
	config.Site, err = activeJiraSite(ctx, config.Site)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	issues, err := searchJira(ctx, query, "key,summary")
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	if err := s.board.SaveJiraConfig(config); err != nil {
		writeErr(w, 500, err)
		return
	}
	truncated := len(issues) > jiraLimit
	if truncated {
		issues = issues[:jiraLimit]
	}
	writeJSON(w, 200, map[string]any{"config": config, "issues": issues, "truncated": truncated})
}

func (s *Server) handleJiraImport(w http.ResponseWriter, r *http.Request) {
	if !s.drivesBoard() {
		writeErr(w, http.StatusConflict, errNotDriver)
		return
	}
	var req struct {
		Site string
		IDs  []string
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, err)
		return
	}
	if req.Site == "" || len(req.IDs) == 0 || len(req.IDs) > jiraLimit {
		writeErr(w, 400, errors.New("select up to 100 issues from a Jira site"))
		return
	}
	selected := make(map[string]bool, len(req.IDs))
	for _, id := range req.IDs {
		if !jiraID.MatchString(id) {
			writeErr(w, 400, errors.New("invalid Jira issue ID"))
			return
		}
		selected[id] = true
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Minute)
	defer cancel()
	site, err := activeJiraSite(ctx, req.Site)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	issues, err := searchJira(ctx, "id in ("+strings.Join(req.IDs, ",")+")", "key,summary,description")
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	tickets := make([]store.Ticket, 0, len(issues))
	for _, issue := range issues {
		if !selected[issue.ID] {
			writeErr(w, 409, errors.New("Jira returned an unexpected issue. Preview the search again"))
			return
		}
		delete(selected, issue.ID)
		text, err := jiraDescription(issue.Fields.Description)
		if err != nil {
			writeErr(w, 400, fmt.Errorf("reading description for %s: %w", issue.Key, err))
			return
		}
		tickets = append(tickets, store.Ticket{Title: issue.Fields.Summary, Request: text, Jira: &store.JiraSource{Site: site, ID: issue.ID, Key: issue.Key}})
	}
	if len(selected) > 0 {
		writeErr(w, 409, errors.New("some selected issues are no longer available. Preview the search again"))
		return
	}
	added, err := s.board.ImportJira(tickets)
	if err != nil {
		writeErr(w, ticketStatus(err), err)
		return
	}
	writeJSON(w, 200, map[string]int{"added": added})
}
