package store

import (
	"crypto/rand"
	"fmt"
	"slices"
	"strings"
	"time"
)

// DiscordChannel is the destination explicitly selected on one ticket.
type DiscordChannel struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	GuildID string `json:"guildId"`
	Error   string `json:"error,omitempty"`
}

// DiscordMilestone is persisted in the same save as the board transition.
type DiscordMilestone struct {
	Nonce    string    `json:"nonce"`
	Text     string    `json:"text"`
	Attempts int       `json:"attempts,omitempty"`
	RetryAt  time.Time `json:"retryAt,omitzero"`
}

func discordMilestones(old, t *Ticket) []string {
	d := t.Discord
	if d == nil {
		return nil
	}
	if old.Discord == nil || old.Discord.ID != d.ID {
		return []string{"Milestone broadcasts enabled · " + t.Stage}
	}
	var lines []string
	if old.Stage != t.Stage {
		lines = append(lines, "Stage · "+old.Stage+" → "+t.Stage)
	}
	if t.Ready && (!old.Ready || old.Stage != t.Stage) {
		lines = append(lines, "Ready for approval · "+t.Stage)
	}
	if t.Split && !old.Split {
		lines = append(lines, "Scope split into tickets")
	}
	if t.Sliced && !old.Sliced {
		lines = append(lines, "Plan split into slices")
	}
	if t.PlanReview != nil && (old.PlanReview == nil || len(old.EarlierPlanReviews) != len(t.EarlierPlanReviews)) {
		lines = append(lines, "Plan review started")
	}
	if t.PlanReview != nil && old.PlanReview != nil && t.PlanReview.Phase == "done" && old.PlanReview.Phase != "done" {
		lines = append(lines, "Plan review completed")
	}
	if len(t.Rounds) > len(old.Rounds) {
		lines = append(lines, fmt.Sprintf("Review round %d started", len(t.Rounds)))
	}
	if n := len(t.Rounds); n > 0 && t.Rounds[n-1].Phase == "done" && (n > len(old.Rounds) || old.Rounds[n-1].Phase != "done") {
		lines = append(lines, fmt.Sprintf("Review round %d completed", n))
	}
	if t.PR != 0 && old.PR != t.PR {
		lines = append(lines, fmt.Sprintf("Pull request #%d opened", t.PR))
	}
	if t.CI != old.CI && (t.CI == "passing" || t.CI == "failing") {
		lines = append(lines, "CI "+t.CI)
	}
	if t.Merging && !old.Merging {
		lines = append(lines, "Approved for merge")
	}
	if t.Problem != "" && old.Problem == "" {
		lines = append(lines, "Needs attention in DV")
	}
	if t.Archived != old.Archived {
		if t.Archived {
			lines = append(lines, "Ticket archived")
		} else {
			lines = append(lines, "Ticket restored")
		}
	}
	return lines
}

// Pending messages belong to the current channel. Changing or removing it
// discards the previous destination's undelivered messages.
func (b *Board) recordDiscord(old, t *Ticket) {
	if old.Discord != nil && (t.Discord == nil || old.Discord.ID != t.Discord.ID) {
		delete(b.doc.Discord, t.ID)
	}
	lines := discordMilestones(old, t)
	if len(lines) == 0 {
		return
	}
	title := strings.Join(strings.Fields(t.Title), " ")
	if r := []rune(title); len(r) > 200 {
		title = string(r[:199]) + "…"
	}
	body := t.ID + " · " + title + "\n" + strings.Join(lines, "\n")
	if b.doc.Discord == nil {
		b.doc.Discord = make(map[string][]DiscordMilestone)
	}
	b.doc.Discord[t.ID] = append(b.doc.Discord[t.ID], DiscordMilestone{Nonce: rand.Text()[:24], Text: body})
}

type DiscordDelivery struct {
	Ticket  string
	Channel DiscordChannel
	Event   DiscordMilestone
}

func (b *Board) NextDiscord(now time.Time) (DiscordDelivery, bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.sync(); err != nil {
		return DiscordDelivery{}, false, err
	}
	for id, queue := range b.doc.Discord {
		if len(queue) == 0 || queue[0].RetryAt.After(now) {
			continue
		}
		if t := b.find(id); t != nil && t.Discord != nil {
			return DiscordDelivery{id, *t.Discord, queue[0]}, true, nil
		}
	}
	return DiscordDelivery{}, false, nil
}

// FinishDiscord acknowledges only the exact event sent, even if the ticket
// changed while the HTTP request was running. Feedback doesn't change its age.
func (b *Board) FinishDiscord(job DiscordDelivery, problem string, retry time.Time) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.sync(); err != nil {
		return err
	}
	t := b.find(job.Ticket)
	q := b.doc.Discord[job.Ticket]
	if t == nil || t.Discord == nil || len(q) == 0 || q[0].Nonce != job.Event.Nonce {
		return nil
	}
	original := t.Discord.Error
	t.Discord.Error = problem
	switch {
	case problem != "":
		next := slices.Clone(q)
		next[0].RetryAt = retry
		next[0].Attempts++
		b.doc.Discord[t.ID] = next
	case len(q) == 1:
		delete(b.doc.Discord, t.ID)
	default:
		b.doc.Discord[t.ID] = q[1:]
	}
	if err := b.file.save(b.doc); err != nil {
		t.Discord.Error = original
		b.doc.Discord[t.ID] = q
		return err
	}
	return nil
}
