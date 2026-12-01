package store

import (
	"slices"
	"testing"
)

func TestBroadcastMilestonesDescribeBoardTransitions(t *testing.T) {
	old := Ticket{Discord: &DiscordChannel{ID: "20"}, Stage: "plan", PlanReview: &Round{Phase: "review"}, Rounds: []Round{{Phase: "review"}}}
	next := old.clone()
	next.PlanReview.Phase = "done"
	next.Rounds[0].Phase = "done"
	next.Problem = "private error detail"
	next.Split = true
	next.Sliced = true
	next.Merging = true
	next.Archived = true
	want := []string{"Scope split into tickets", "Plan split into slices", "Plan review completed", "Review round 1 completed", "Approved for merge", "Needs attention in DV", "Ticket archived"}
	if got := discordMilestones(&old, &next); !slices.Equal(got, want) {
		t.Fatalf("milestones %v", got)
	}
	if got := discordMilestones(&next, &next); len(got) != 0 {
		t.Fatalf("unchanged poll emitted %v", got)
	}
	old = next.clone()
	next.Rounds = append(next.Rounds, Round{Phase: "review"})
	next.EarlierPlanReviews = append(next.EarlierPlanReviews, *next.PlanReview)
	next.PlanReview = &Round{Phase: "review"}
	next.Archived = false
	want = []string{"Plan review started", "Review round 2 started", "Ticket restored"}
	if got := discordMilestones(&old, &next); !slices.Equal(got, want) {
		t.Fatalf("next round %v", got)
	}
}
