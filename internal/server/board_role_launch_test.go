package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dv/internal/agent"
	"dv/internal/store"
)

func TestBoardRoleLaunchUsesOnlyItsPinnedInstructions(t *testing.T) {
	s := boardServer(t)
	files := map[string]store.PromptFile{}
	for _, name := range []string{"system.md", "scope.md", "plan.md", "plan-review.md", "build.md", "review.md"} {
		files[name] = store.PromptFile{Data: []byte("instruction [" + name + "]")}
	}
	lib := store.PromptLibrary{Version: "one", Groups: map[string]store.PromptGroup{
		"prompts": {Files: files},
		"skills":  {Files: map[string]store.PromptFile{"skills/check/SKILL.md": {Data: []byte("skill instructions")}}},
	}}
	if err := s.board.SavePromptLibrary(lib); err != nil {
		t.Fatal(err)
	}
	ticket, err := s.board.Add(store.Ticket{Title: "Check launches"})
	if err != nil {
		t.Fatal(err)
	}
	defaults := func() string { return "dv global instructions" }
	for role, name := range map[string]string{"scope": "scope.md", "planner": "plan.md", "plan-reviewer": "plan-review.md", "builder": "build.md", "reviewer": "review.md", "reviewer:quality": "review.md"} {
		launch, err := s.boardRoleLaunch("session", store.BoardRole{Ticket: ticket.ID, Role: role}, defaults)
		if err != nil {
			t.Fatalf("%s: %v", role, err)
		}
		b, err := os.ReadFile(launch.SystemFile)
		if err != nil {
			t.Fatal(err)
		}
		got := string(b)
		for file, prompt := range files {
			want := file == "system.md" || file == name
			if strings.Contains(got, string(prompt.Data)) != want {
				t.Errorf("%s includes %s: want %v", role, file, want)
			}
		}
		path := filepath.Join(launch.PluginDir, "skills", "check", "SKILL.md")
		if !strings.Contains(got, defaults()) || !strings.Contains(got, path) {
			t.Errorf("%s missing defaults or shared skill", role)
		}
		if data, err := os.ReadFile(path); err != nil || string(data) != "skill instructions" {
			t.Fatal("missing skill", err)
		}
	}

	// After an import, a restored pre-binding session still finds its pinned role.
	if err := s.board.SavePromptLibrary(store.PromptLibrary{Version: "two", Groups: map[string]store.PromptGroup{"prompts": {Files: map[string]store.PromptFile{"system.md": {Data: []byte("updated shared")}}}}}); err != nil {
		t.Fatal(err)
	}
	_, err = s.board.Update(ticket.ID, func(t *store.Ticket) error { t.Sessions = map[string]string{rolePlanner: "legacy"}; return nil })
	if err != nil {
		t.Fatal(err)
	}
	launch, err := s.boardRoleLaunch("legacy", store.BoardRole{}, defaults)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(launch.SystemFile)
	if err != nil || !strings.Contains(string(data), "instruction [plan.md]") || strings.Contains(string(data), "updated shared") {
		t.Fatalf("legacy instructions %q, %v", data, err)
	}
	got, err := s.boardRoleLaunch("ordinary", store.BoardRole{}, defaults)
	if err != nil || got != (agent.RoleLaunch{}) {
		t.Fatalf("ordinary session %+v, %v", got, err)
	}
	fresh, err := s.board.Add(store.Ticket{Title: "New work"})
	if err != nil {
		t.Fatal(err)
	}
	got, err = s.boardRoleLaunch("fresh", store.BoardRole{Ticket: fresh.ID, Role: roleScope}, defaults)
	if err != nil || got.PluginDir != "" {
		t.Fatalf("optional groups %+v, %v", got, err)
	}
	data, err = os.ReadFile(got.SystemFile)
	if err != nil || !strings.Contains(string(data), "updated shared") {
		t.Fatalf("shared-only launch %q, %v", data, err)
	}
}
