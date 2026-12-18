package server

import (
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
		want    exploreChoice
	}{
		{exploreChoice{}, nil, exploreChoice{}},
		{exploreChoice{}, models, exploreChoice{Model: "claude-example"}},
		{exploreChoice{Effort: "low"}, models, exploreChoice{Model: "claude-example", Effort: "low"}},
		{exploreChoice{Model: "opus", Effort: "max"}, models, exploreChoice{Model: "opus", Effort: "max"}},
	} {
		pick, err := tc.pick.resolve(tc.offered)
		if err != nil || pick != tc.want {
			t.Errorf("resolved %+v, %v, want %+v", pick, err, tc.want)
		}
	}
}
