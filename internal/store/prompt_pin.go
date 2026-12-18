package store

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// A nil pin is a ticket that hasn't started. An empty pin keeps built-in
// instructions for that ticket, even if the project imports a library later.
type PromptPin struct {
	Version string `json:"version,omitempty"`
	Prompts string `json:"prompts,omitempty"`
	Skills  string `json:"skills,omitempty"`
}

var promptVersion = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

func (b *Board) PromptDir(version string) (string, error) {
	if !promptVersion.MatchString(version) {
		return "", errors.New("invalid prompt library version")
	}
	return filepath.Join(b.Dir(), "prompt-versions", version), nil
}

// PinPrompts takes a single snapshot for a ticket family, including parents
// that started before prompt pinning was available.
func (b *Board) PinPrompts(id string) (PromptPin, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.sync(); err != nil {
		return PromptPin{}, err
	}
	t := b.find(id)
	if t == nil {
		return PromptPin{}, fmt.Errorf("%w: %s", ErrNoTicket, id)
	}
	var family []*Ticket
	for t != nil && t.PromptPin == nil {
		if slices.Contains(family, t) {
			return PromptPin{}, errors.New("cycle in ticket parents")
		}
		family = append(family, t)
		if t.Parent == "" {
			break
		}
		t = b.find(t.Parent)
	}
	var pin PromptPin
	if t != nil && t.PromptPin != nil {
		pin = *t.PromptPin
	} else {
		library, err := b.readPromptLibrary()
		if err != nil {
			return pin, err
		}
		if library.Version != "" {
			if err = b.snapshotPrompts(library); err != nil {
				return pin, err
			}
			pin = PromptPin{Version: library.Version, Prompts: library.Groups["prompts"].Commit, Skills: library.Groups["skills"].Commit}
		}
	}
	if len(family) == 0 {
		return pin, nil
	}
	for _, member := range family {
		member.PromptPin = &pin
	}
	if err := b.file.save(b.doc); err != nil {
		for _, member := range family {
			member.PromptPin = nil
		}
		return PromptPin{}, err
	}
	return pin, nil
}

func (b *Board) snapshotPrompts(library PromptLibrary) error {
	dir, err := b.PromptDir(library.Version)
	if err != nil {
		return err
	}
	if info, err := os.Stat(dir); err == nil && info.IsDir() {
		return nil
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0700); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(dir), ".snapshot-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	for _, name := range []string{"system.md", "scope.md", "plan.md", "plan-review.md", "build.md", "review.md"} {
		file, ok := library.Groups["prompts"].Files[name]
		if edits := library.Edits[name]; len(edits) > 0 && !edits[len(edits)-1].Reset {
			file.Data, ok = []byte(edits[len(edits)-1].Text), true
		}
		if ok {
			if err := os.WriteFile(filepath.Join(tmp, name), file.Data, 0600); err != nil {
				return err
			}
		}
	}
	skills := library.Groups["skills"].Files
	if len(skills) > 0 {
		plugin := filepath.Join(tmp, "plugin")
		manifest := filepath.Join(plugin, ".claude-plugin")
		if err := os.MkdirAll(manifest, 0700); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(manifest, "plugin.json"), []byte(`{"name":"dv-project","description":"Shared board skills for this project"}`), 0600); err != nil {
			return err
		}
		for name, file := range skills {
			local, err := filepath.Localize(name)
			if err != nil || !strings.HasPrefix(name, "skills/") || strings.Contains(name, "\\") {
				return fmt.Errorf("invalid skill path %q", name)
			}
			dest := filepath.Join(plugin, local)
			if err := os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
				return err
			}
			mode := fs.FileMode(0600)
			if file.Executable {
				mode = 0700
			}
			f, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
			if err != nil {
				return err
			}
			_, err = f.Write(file.Data)
			closeErr := f.Close()
			if err != nil {
				return err
			}
			if closeErr != nil {
				return closeErr
			}
		}
	}
	if err := os.Rename(tmp, dir); err != nil {
		// Another checkout can publish the same immutable version first.
		if info, statErr := os.Stat(dir); statErr == nil && info.IsDir() {
			return nil
		}
		return err
	}
	return nil
}
