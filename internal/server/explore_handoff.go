package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"dv/internal/store"
)

type researchIssue struct {
	Key     string `json:"key"`
	Summary string `json:"summary"`
	Site    string `json:"site"`
}

func (s *Server) researchIssue(ctx context.Context, key string) (*researchIssue, error) {
	if key == "" {
		return nil, nil
	}
	project, num, ok := strings.Cut(key, "-")
	if !ok || !jiraProject.MatchString(project) || !jiraID.MatchString(num) {
		return nil, errors.New("enter a Jira key like ABC-123")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	site, err := activeJiraSite(ctx, s.board.JiraConfig().Site)
	if err != nil {
		return nil, err
	}
	raw, err := jiraCLI(ctx, "workitem", "view", key, "--json", "--fields", "summary")
	if err != nil {
		return nil, err
	}
	var issue jiraIssue
	if err = json.Unmarshal(raw, &issue); err != nil || !strings.EqualFold(issue.Key, key) || issue.Fields.Summary == "" {
		return nil, errors.New("could not verify Jira issue")
	}
	return &researchIssue{Key: issue.Key, Summary: issue.Fields.Summary, Site: site}, nil
}

// The Board gets a copy of a specified revision. Later research never
// changes the scope of a deliverable. No checkout or agent starts here.
func (s *Server) handleExploreHandoff(w http.ResponseWriter, r *http.Request) {
	if !s.drivesBoard() {
		writeErr(w, 409, errNotDriver)
		return
	}
	var in struct{ Revision, Ticket, Title, Request string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10)).Decode(&in); err != nil {
		writeErr(w, 400, err)
		return
	}
	space, err := s.workspace()
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	var pin store.DesignPin
	for _, f := range space.Folders {
		for _, d := range f.Documents {
			if n := len(d.History); n > 0 && d.History[n-1].ID == in.Revision {
				pin = store.DesignPin{Folder: f.ID, Title: d.Title, Text: d.Text, Revision: in.Revision}
			}
		}
	}
	for _, c := range space.Chats {
		if c.Folder == pin.Folder && c.Experiment == "" {
			pin.Chat = c.ID
			break
		}
	}
	if pin.Revision == "" || pin.Chat == "" {
		writeErr(w, 409, errors.New("reload and select the current design revision"))
		return
	}
	var ticket store.Ticket
	if in.Ticket != "" {
		ticket, err = s.board.Update(in.Ticket, func(t *store.Ticket) error {
			if t.Stage != "inbox" || t.Archived || t.Design.Revision != "" || t.Worktree != "" {
				return store.TicketError("choose an unstarted Inbox ticket without a design")
			}
			t.Design = pin
			return nil
		})
	} else {
		if strings.TrimSpace(in.Title) == "" {
			writeErr(w, 400, errors.New("name the deliverable"))
			return
		}
		ticket, err = s.board.Add(store.Ticket{Title: in.Title, Request: in.Request, Design: pin})
	}
	if err != nil {
		writeErr(w, ticketStatus(err), err)
		return
	}
	writeJSON(w, 200, ticket)
}
