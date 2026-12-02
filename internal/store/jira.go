package store

import (
	"errors"
	"regexp"
)

// Imported keys become directory names, URL segments, and CLI identifiers.
var jiraIssueKey = regexp.MustCompile(`^[A-Z][A-Z0-9_]*-[1-9][0-9]*$`)
var ErrTicketIDInUse = errors.New("ticket ID already in use on this board")

// JiraConfig belongs to the board, shared by all of its worktrees.
type JiraConfig struct {
	Site    string `json:"site"`
	Project string `json:"project"`
	JQL     string `json:"jql"`
}

// JiraSource uses the immutable issue ID for imports; a project move can change Key.
type JiraSource struct {
	Site string `json:"site"`
	ID   string `json:"id"`
	Key  string `json:"key"`
}

func (b *Board) JiraConfig() JiraConfig {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.sync()
	return b.doc.Jira
}

func (b *Board) SaveJiraConfig(config JiraConfig) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.sync(); err != nil {
		return err
	}
	if b.doc.Jira == config {
		return nil
	}
	doc := b.doc
	doc.Jira = config
	if err := b.file.save(doc); err != nil {
		return err
	}
	b.doc = doc
	return nil
}

// ImportJira saves the entire selection together, including its source identities.
func (b *Board) ImportJira(tickets []Ticket) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.sync(); err != nil {
		return 0, err
	}
	type identity struct{ site, id string }
	seen := make(map[identity]bool)
	for _, t := range b.doc.Tickets {
		if t.Jira != nil {
			seen[identity{t.Jira.Site, t.Jira.ID}] = true
		}
	}
	before := b.doc
	count := 0
	for _, t := range tickets {
		if t.Jira == nil {
			b.doc = before
			return 0, TicketError("missing Jira source")
		}
		key := identity{t.Jira.Site, t.Jira.ID}
		if seen[key] {
			continue
		}
		if _, err := b.appendTicket(t); err != nil {
			b.doc = before
			return 0, err
		}
		seen[key] = true
		count++
	}
	if count > 0 {
		if err := b.file.save(b.doc); err != nil {
			b.doc = before
			return 0, err
		}
	}
	return count, nil
}
