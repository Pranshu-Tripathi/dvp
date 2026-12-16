package server

import (
	"context"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"dv/internal/discord"
	"dv/internal/store"
)

type recordedDiscord struct {
	messages []string
	fail     error
}

func (d *recordedDiscord) Guilds(context.Context) ([]discord.Choice, error) {
	return []discord.Choice{{ID: "10", Name: "Example"}}, nil
}
func (d *recordedDiscord) Channels(_ context.Context, guild string) ([]discord.Choice, error) {
	if guild != "10" {
		return nil, fmt.Errorf("unknown guild")
	}
	return []discord.Choice{{ID: "20", Name: "work"}, {ID: "21", Name: "build"}}, nil
}
func (d *recordedDiscord) Send(_ context.Context, guild, id, nonce, body string) error {
	d.messages = append(d.messages, guild+"/"+id+" "+nonce+" "+body)
	return d.fail
}

func TestTicketBroadcastDeliveryAndChannelChanges(t *testing.T) {
	host := boardServer(t)
	host.stopBoard()
	d := &recordedDiscord{}
	s := &Server{repo: host.repo, board: host.board, discord: d}
	ticket, err := s.board.Add(store.Ticket{Title: "Feature", Request: "private request"})
	if err != nil {
		t.Fatal(err)
	}
	change := func(fn func(*store.Ticket)) {
		t.Helper()
		_, err := s.board.Update(ticket.ID, func(ticket *store.Ticket) error { fn(ticket); return nil })
		if err != nil {
			t.Fatal(err)
		}
	}
	bind := func(id string, status int) {
		t.Helper()
		req := httptest.NewRequest("POST", "/", strings.NewReader(fmt.Sprintf(`{"guildId":"10","channelId":"%s"}`, id)))
		req.SetPathValue("id", ticket.ID)
		w := httptest.NewRecorder()
		s.handleTicketDiscord(w, req)
		if w.Code != status {
			t.Fatalf("binding %s: %d %s", id, w.Code, w.Body.String())
		}
	}
	ctx := context.Background()
	deliver := func() { s.deliverDiscord(ctx) }
	change(func(x *store.Ticket) { x.Stage = "scope" })
	bind("unknown", 400)
	deliver()
	if len(d.messages) != 0 {
		t.Fatal("opted-out ticket broadcast")
	}
	bind("20", 200)
	bind("20", 200)
	change(func(x *store.Ticket) { x.Stage = "plan"; x.Status = "private transcript" })
	change(func(x *store.Ticket) { x.Ready = true })
	change(func(x *store.Ticket) { x.PR = 15; x.CI = "passing" })
	change(func(x *store.Ticket) { x.PR = 15; x.CI = "passing" })
	// Restore a second store from disk before any notification is acknowledged.
	s.board, err = store.OpenBoard(s.repo.Root, s.repo.CommonDir, "repo")
	if err != nil {
		t.Fatal(err)
	}
	for range 6 {
		deliver()
	}
	want := []string{"enabled", "scope → plan", "Ready for approval", "Pull request #15 opened\nCI passing"}
	if len(d.messages) != len(want) {
		t.Fatal(d.messages)
	}
	for i, needle := range want {
		if !strings.Contains(d.messages[i], needle) || strings.Contains(d.messages[i], "private") || !strings.HasPrefix(d.messages[i], "10/20 ") {
			t.Fatal(d.messages[i])
		}
	}

	change(func(x *store.Ticket) { x.CI = "failing" })
	d.fail = &discord.APIError{Status: 429, RetryAfter: time.Minute}
	if delay := s.deliverDiscord(ctx); delay < time.Minute {
		t.Fatal("ignored rate limit", delay)
	}
	deliver()
	if len(d.messages) != 5 {
		t.Fatal("retried before due")
	}
	first := d.messages[4]
	persisted, err := s.board.Get(ticket.ID)
	if err != nil || persisted.Discord.Error == "" {
		t.Fatal("missing delivery error", err)
	}
	job, ok, err := s.board.NextDiscord(time.Now().Add(2 * time.Minute))
	if err != nil || !ok || job.Event.Attempts != 1 || !strings.Contains(first, job.Event.Nonce) {
		t.Fatal("missing retry", job, err)
	}
	if err = s.board.FinishDiscord(job, "retry now", time.Now().Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	d.fail = nil
	deliver()
	if d.messages[5] != first {
		t.Fatal("retry changed message or nonce")
	}
	persisted, _ = s.board.Get(ticket.ID)
	if persisted.Discord.Error != "" {
		t.Fatal("delivery error wasn't cleared")
	}

	change(func(x *store.Ticket) { x.Stage = "build" })
	bind("21", 200)
	deliver()
	deliver()
	if len(d.messages) != 7 || !strings.HasPrefix(d.messages[6], "10/21 ") || !strings.Contains(d.messages[6], "enabled") {
		t.Fatal("old queued event was forwarded", d.messages)
	}
	child, err := s.board.Add(store.Ticket{Title: "Split ticket", Parent: ticket.ID})
	if err != nil || child.Discord != nil {
		t.Fatal("child inherited destination", err)
	}
	change(func(x *store.Ticket) { x.Archived = true })
	bind("", 200)
	change(func(x *store.Ticket) { x.Archived = false })
	deliver()
	if len(d.messages) != 7 {
		t.Fatal("disconnected ticket broadcast")
	}
}
