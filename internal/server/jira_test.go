package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"dv/internal/store"
)

func TestJiraBoardImport(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake acli uses sh")
	}
	// Git reports a physical path for the common directory on macOS.
	tmp, err := filepath.EvalSymlinks(os.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", tmp)
	s := boardServer(t)
	bin := t.TempDir()
	script := `#!/bin/sh
case "$1 $2 $3" in
"jira auth status") echo '  Site: example.atlassian.net' ;;
"jira workitem search")
  case "$5" in
  'assignee = currentUser() AND statusCategory != Done AND project = "TEAM" ORDER BY updated DESC'|'id in (17)'|'id in (17,18)') ;;
  *) echo 'unexpected query' >&2; exit 1 ;;
  esac
  echo '[{"id":"17","key":"TEAM-3","fields":{"summary":"Review login","description":{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Acceptance criteria"}]},{"type":"paragraph","content":[{"type":"text","text":"Keep sessions"}]}]}}}]' ;;
*) exit 1 ;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "acli"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	post := func(handler http.HandlerFunc, body string, status int) string {
		t.Helper()
		w := httptest.NewRecorder()
		handler(w, httptest.NewRequest("POST", "/", strings.NewReader(body)))
		if w.Code != status {
			t.Fatalf("unexpected HTTP %d: %s", w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	post(s.handleJiraPreview, `{"project":"TEAM"}`, 200)
	if config := s.board.JiraConfig(); config.Site != "example.atlassian.net" || config.Project != "TEAM" {
		t.Fatal(config)
	}
	post(s.handleJiraPreview, `{"site":"other.example"}`, 400)
	post(s.handleJiraImport, `{"site":"example.atlassian.net","ids":["17","18"]}`, 409)
	if len(s.board.List()) != 0 {
		t.Fatal("partial import")
	}
	body := `{"site":"https://EXAMPLE.atlassian.net/","ids":["17"]}`
	post(s.handleJiraImport, body, 200)
	result := post(s.handleJiraImport, body, 200)
	var counts map[string]int
	if err := json.Unmarshal([]byte(result), &counts); err != nil || counts["added"] != 0 {
		t.Fatal(result)
	}
	got := s.board.List()
	if len(got) != 1 || got[0].ID != "TEAM-3" || got[0].Stage != "inbox" || got[0].Jira.Key != "TEAM-3" || got[0].Request != "Acceptance criteria\nKeep sessions" {
		t.Fatalf("tickets: %+v", got)
	}
	req := httptest.NewRequest("GET", "/api/board/TEAM-3", nil)
	req.SetPathValue("id", "TEAM-3")
	w := httptest.NewRecorder()
	s.handleTicket(w, req)
	var detail struct{ Ticket store.Ticket }
	if err := json.Unmarshal(w.Body.Bytes(), &detail); err != nil || w.Code != 200 || detail.Ticket.ID != "TEAM-3" {
		t.Fatalf("ticket by Jira key: HTTP %d, %v", w.Code, err)
	}
	// A different Jira site may use that same key for an unrelated issue.
	// The API must reject it even when the client missed the preview conflict.
	if _, err := s.board.Update("TEAM-3", func(t *store.Ticket) error { t.Jira.Site = "other.example"; return nil }); err != nil {
		t.Fatal(err)
	}
	post(s.handleJiraImport, body, http.StatusConflict)

}

func TestJiraCustomFilter(t *testing.T) {
	query, err := jiraQuery(store.JiraConfig{Project: "ABC", JQL: "project in (X,Y) ORDER BY created"})
	if err != nil || query != "project in (X,Y) ORDER BY created" {
		t.Fatalf("%q %v", query, err)
	}
}
