package store

import (
	"errors"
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
	if len(got) != 1 || got[0].ID != "ABC-1" {
		t.Fatalf("unexpected board: %+v", got)
	}
	ticket.Jira = &JiraSource{Site: "example.net", ID: "123", Key: "RENAMED-4"}
	if n, err := reopened.ImportJira([]Ticket{ticket}); n != 0 || err != nil {
		t.Fatalf("renamed issue: %d, %v", n, err)
	}
	ticket.Jira = &JiraSource{Site: "another.net", ID: "123", Key: "ABC-1"}
	if n, err := reopened.ImportJira([]Ticket{ticket}); n != 0 || !errors.Is(err, ErrTicketIDInUse) {
		t.Fatalf("same key on a different site: %d, %v", n, err)
	}
	ticket.Jira.Key = "OTHER-1"
	if n, err := reopened.ImportJira([]Ticket{ticket}); n != 1 || err != nil {
		t.Fatalf("different site and key: %d, %v", n, err)
	}
}

func TestLocalTicketIDsReserveJiraNamespace(t *testing.T) {
	b, err := OpenBoard(t.TempDir(), "", "TEAM")
	if err != nil {
		t.Fatal(err)
	}
	issue := func(id, key string) Ticket {
		return Ticket{Title: "Imported", Jira: &JiraSource{Site: "example.net", ID: id, Key: key}}
	}
	local := func(want string) {
		t.Helper()
		tk, err := b.Add(Ticket{Title: "Local"})
		if err != nil || tk.ID != want {
			t.Fatalf("local ticket %q, want %q: %v", tk.ID, want, err)
		}
	}
	local("TEAM-L1")
	if n, err := b.ImportJira([]Ticket{issue("100", "TEAM-2"), issue("101", "LONG_PROJECT-380")}); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	local("TEAM-L2")
	if n, err := b.ImportJira([]Ticket{issue("102", "TEAM-90"), issue("103", "TEAM-2")}); n != 0 || !errors.Is(err, ErrTicketIDInUse) {
		t.Fatal(n, err)
	}
	if _, err := b.Get("TEAM-90"); !errors.Is(err, ErrNoTicket) {
		t.Fatal("partial import", err)
	}
	for _, key := range []string{"", "../TEAM-4", "A/B-1", "TEAM-1/../../file"} {
		if _, err := b.ImportJira([]Ticket{issue("104", key)}); err == nil {
			t.Fatalf("accepted invalid key %q", key)
		}
	}
	local("TEAM-L3")
}

func TestJiraReimportKeepsLegacyTicketReferences(t *testing.T) {
	dir := t.TempDir()
	b, err := OpenBoard(dir, "", "Repo")
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := b.Add(Ticket{Title: "Existing"})
	if err != nil {
		t.Fatal(err)
	}
	source := JiraSource{Site: "example.net", ID: "380", Key: "TEAM-380"}
	_, err = b.Update(legacy.ID, func(t *Ticket) error { t.Jira = &source; t.Archived = true; return nil })
	if err != nil {
		t.Fatal(err)
	}
	if err := b.SaveDoc(legacy.ID, "plan", "Existing plan"); err != nil {
		t.Fatal(err)
	}
	b, err = OpenBoard(dir, "", "Repo")
	if err != nil {
		t.Fatal(err)
	}
	if n, err := b.ImportJira([]Ticket{{Title: "Existing", Jira: &source}}); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	tickets := b.List()
	if len(tickets) != 1 || tickets[0].ID != legacy.ID || !tickets[0].Archived {
		t.Fatal(tickets)
	}
	if plan, err := b.Doc(legacy.ID, "plan"); err != nil || plan != "Existing plan\n" {
		t.Fatal(plan, err)
	}
}

func TestHierarchicalTicketIDs(t *testing.T) {
	dir := t.TempDir()
	b, err := OpenBoard(dir, "", "bunsen")
	if err != nil {
		t.Fatal(err)
	}
	add := func(ticket Ticket, want string) {
		t.Helper()
		ticket.Title = "Work"
		got, err := b.Add(ticket)
		if err != nil || got.ID != want {
			t.Fatalf("got %s, want %s: %v", got.ID, want, err)
		}
	}
	const root = "BUNSEN-1443"
	add(Ticket{Jira: &JiraSource{Key: root, ID: "42"}}, root)
	add(Ticket{Parent: root}, root+".1")
	add(Ticket{Parent: root + ".1", Slice: 1}, root+".1.1")
	add(Ticket{Parent: root}, root+".2")
	if err := b.Delete(root + ".2"); err != nil {
		t.Fatal(err)
	}
	b, err = OpenBoard(dir, "", "bunsen")
	if err != nil {
		t.Fatal(err)
	}
	add(Ticket{Parent: root}, root+".3")
	add(Ticket{From: root}, "BUNSEN-L1")
	add(Ticket{Parent: "BUNSEN-L1"}, "BUNSEN-L1.1")
	add(Ticket{Jira: &JiraSource{Key: "BUNSEN-1", ID: "43"}}, "BUNSEN-1")
}
