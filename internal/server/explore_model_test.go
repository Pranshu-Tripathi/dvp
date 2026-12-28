package server

import (
	"os/exec"
	"slices"
	"testing"

	"dv/internal/agent"
)

func TestExploreModelAndEffort(t *testing.T) {
	models := []agent.Model{
		{ID: "", Model: "claude-example", Efforts: []string{"low", "high"}},
		{ID: "opus", Efforts: []string{"high", "max"}},
		{ID: "agy/sample"},
		{ID: "--dangerously-skip-permissions"},
	}
	for _, bad := range []exploreChoice{{Model: "missing"}, {Model: "opus", Effort: "low"}, {Effort: "max"}, {Model: "agy/sample"}, {Model: "--dangerously-skip-permissions"}} {
		if _, err := bad.resolve(models); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
	for _, tc := range []struct {
		pick    exploreChoice
		offered []agent.Model
		want    []string
	}{
		{exploreChoice{}, nil, nil},
		{exploreChoice{}, models, []string{"--model", "claude-example"}},
		{exploreChoice{Effort: "low"}, models, []string{"--model", "claude-example", "--effort", "low"}},
		{exploreChoice{Model: "opus", Effort: "max"}, models, []string{"--model", "opus", "--effort", "max"}},
	} {
		pick, err := tc.pick.resolve(tc.offered)
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("claude", "-p", "--restricted")
		pick.configure(cmd)
		if !slices.Equal(cmd.Args[3:], tc.want) {
			t.Errorf("arguments %v, want %v", cmd.Args, tc.want)
		}
	}
}
