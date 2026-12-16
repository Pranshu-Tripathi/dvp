package store

import (
	"sync"
	"testing"
)

func TestJiraImportsAreAtomicAndKeepBoardIdentity(t *testing.T) {
	dir := t.TempDir()
	board, err := OpenBoard(dir, "", "Example")
	if err != nil {
		t.Fatal(err)
	}
	ticket := Ticket{Title: "One", Jira: &JiraSource{Site: "example.net", ID: "123", Key: "ABC-1"}}
	if _, err := board.ImportJira([]Ticket{ticket, {Title: "", Jira: &JiraSource{Site: "example.net", ID: "124"}}}); err == nil {
		t.Fatal("incomplete issue accepted")
	}
	if got := board.List(); len(got) != 0 {
		t.Fatalf("partial import: %+v", got)
	}
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() {
			if _, err := board.ImportJira([]Ticket{ticket}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	reopened, err := OpenBoard(dir, "", "Example")
	if err != nil {
		t.Fatal(err)
	}
	got := reopened.List()
	if len(got) != 1 || got[0].ID != "EXAMPL-1" {
		t.Fatalf("unexpected board: %+v", got)
	}
	ticket.Jira = &JiraSource{Site: "example.net", ID: "123", Key: "RENAMED-4"}
	if n, err := reopened.ImportJira([]Ticket{ticket}); n != 0 || err != nil {
		t.Fatalf("renamed issue: %d, %v", n, err)
	}
	ticket.Jira = &JiraSource{Site: "another.net", ID: "123", Key: "ABC-1"}
	if n, err := reopened.ImportJira([]Ticket{ticket}); n != 1 || err != nil {
		t.Fatalf("different site: %d, %v", n, err)
	}
}
