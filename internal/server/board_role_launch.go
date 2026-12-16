package server

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"dv/internal/agent"
	"dv/internal/secret"
	"dv/internal/store"
)

var rolePromptFile = map[string]string{
	roleScope: "scope.md", rolePlanner: "plan.md", rolePlanReviewer: "plan-review.md",
	roleBuilder: "build.md", roleReviewer: "review.md",
}

// A session receives the same pinned source on every process launch, including
// a resume after dv restarts. dv's own instructions still follow its settings.
func (s *Server) boardRoleLaunch(id string, role store.BoardRole, defaults func() string) (agent.RoleLaunch, error) {
	var launch agent.RoleLaunch
	if role.Ticket == "" {
		// Sessions created before board-role bindings were stored.
		existing, ok := s.boardSessions()[id]
		if !ok {
			return launch, nil
		}
		role = store.BoardRole{Ticket: existing.Ticket, Role: existing.Role}
	}
	pin, err := s.board.PinPrompts(role.Ticket)
	if err != nil || pin.Version == "" {
		return launch, err
	}
	dir, err := s.board.PromptDir(pin.Version)
	if err != nil {
		return launch, err
	}
	if _, err = os.Stat(dir); err != nil {
		return launch, fmt.Errorf("pinned prompt library: %w", err)
	}
	roleFile, ok := rolePromptFile[baseRole(role.Role)]
	if !ok {
		return launch, fmt.Errorf("unknown board role %q", role.Role)
	}
	var sections []string
	for _, name := range []string{"system.md", roleFile} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return launch, err
		}
		if text := strings.TrimSpace(string(data)); text != "" {
			sections = append(sections, "## Project instructions — "+name+"\n\n"+text)
		}
	}
	plugin := filepath.Join(dir, "plugin")
	skillsDir := filepath.Join(plugin, "skills")
	if _, err := os.Stat(skillsDir); err == nil {
		launch.PluginDir = plugin
		var entries []string
		err = filepath.WalkDir(skillsDir, func(path string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && d.Name() == "SKILL.md" {
				entries = append(entries, "- "+path)
			}
			return err
		})
		if err != nil {
			return launch, err
		}
		sections = append(sections, "## Shared project skills\n\nRead the relevant SKILL.md when a task matches its skill. Supporting files are relative to the skill directory.\n"+strings.Join(entries, "\n"))
	} else if !errors.Is(err, fs.ErrNotExist) {
		return launch, err
	}
	if len(sections) == 0 {
		return launch, nil
	}
	if defaults != nil {
		if text := defaults(); text != "" {
			sections = append([]string{text}, sections...)
		}
	}
	if !filepath.IsLocal(id) || filepath.Base(id) != id || id == "." {
		return launch, errors.New("invalid board session ID")
	}
	launch.SystemFile = filepath.Join(s.board.Dir(), role.Ticket, "session-instructions", id+".md")
	err = secret.WritePrivate(launch.SystemFile, []byte(strings.Join(sections, "\n\n")+"\n"), true)
	return launch, err
}
