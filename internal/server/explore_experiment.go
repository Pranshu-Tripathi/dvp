package server

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"dv/internal/gitx"
)

func (s *Server) experimentPath(id string) string {
	root := s.repo.MainRoot()
	if root == "" {
		root = s.repo.Root
	}
	return filepath.Join(root, ".dv", "experiments", id)
}

func (s *Server) createExperiment(source *conversation, title string) (*conversation, error) {
	id := rand.Text()
	c := &conversation{ID: id, Title: title, Folder: source.Folder, Commit: source.Commit,
		Branch: "codex/explore-" + id[:12], Experiment: s.experimentPath(id)}
	if err := s.repo.AddWorktree(c.Experiment, c.Branch, c.Commit); err != nil {
		return nil, err
	}
	return c, nil
}

func sameExploreDir(a, b string) bool {
	x, err := os.Stat(a)
	if err != nil {
		return false
	}
	y, err := os.Stat(b)
	return err == nil && os.SameFile(x, y)
}

func (s *Server) verifyExperiment(c *conversation) error {
	if !s.repo.IsGit() || c == nil || c.Retired || c.Experiment != s.experimentPath(c.ID) {
		return errors.New("select an active experiment")
	}
	repo, err := gitx.Open(c.Experiment)
	if err != nil || !sameExploreDir(repo.Root, c.Experiment) || !sameExploreDir(repo.CommonDir, s.repo.CommonDir) || gitx.BranchAt(c.Experiment) != c.Branch {
		return errors.New("experiment checkout is missing or on another branch")
	}
	return nil
}

func (s *Server) experimentByID(id string) (*conversation, error) {
	if !s.repo.IsGit() {
		return nil, errors.New("Git project required")
	}
	space, err := s.workspace()
	if err != nil {
		return nil, err
	}
	for _, c := range space.Chats {
		if c.ID == id {
			return c, s.verifyExperiment(c)
		}
	}
	return nil, errors.New("unknown experiment")
}

// Keep the branch and results. Even ignored output must be moved explicitly
// before removing the checkout, as it could contain benchmark data.
func (s *Server) retireExperiment(ctx context.Context, c *conversation) error {
	if err := s.verifyExperiment(c); err != nil {
		return err
	}
	out, err := exec.CommandContext(ctx, "git", "-C", c.Experiment, "status", "--porcelain", "--ignored").Output()
	if err != nil {
		return err
	}
	if len(out) > 0 {
		return errors.New("move or commit changes, including untracked and ignored files, before retiring this checkout")
	}
	out, err = exec.CommandContext(ctx, "git", "-C", s.repo.Root, "worktree", "remove", "--", c.Experiment).CombinedOutput()
	if err != nil {
		return fmt.Errorf("remove checkout: %w %s", err, out)
	}
	c.Retired = true
	return nil
}

func (s *Server) handleExperimentStatus(w http.ResponseWriter, r *http.Request) {
	c, err := s.experimentByID(r.URL.Query().Get("id"))
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	var result strings.Builder
	for _, args := range [][]string{{"status", "--short"}, {"diff", "--no-ext-diff", "--stat", c.Commit, "--"}} {
		cmd := exec.CommandContext(ctx, "git", append([]string{"-C", c.Experiment}, args...)...)
		cmd.Stdout = &result
		if err = cmd.Run(); err != nil {
			writeErr(w, 500, err)
			return
		}
	}
	writeJSON(w, 200, map[string]string{"status": result.String()})
}
