package gitx

import (
	"strings"
	"time"
)

// OriginBranches lists publishable targets, including branches outside a
// single-branch clone's fetch refspec. Local worktree branches are excluded.
func (r *Repo) OriginBranches() ([]string, error) {
	out, err := gitRemoteIn(r.Root, 30*time.Second, "ls-remote", "--heads", "origin")
	if err != nil {
		return nil, err
	}
	var names []string
	for line := range strings.Lines(out) {
		_, ref, _ := strings.Cut(strings.TrimSpace(line), "\t")
		if name, ok := strings.CutPrefix(ref, "refs/heads/"); ok && name != "HEAD" {
			names = append(names, name)
		}
	}
	return names, nil
}

// PublicationStats uses the same three-dot comparison as the review diff.
func (r *Repo) PublicationStats(branch, head, base string) (commits, files int, err error) {
	if err = r.cleanTicketBranch(branch, head); err != nil {
		return
	}
	paths, err := r.paths("diff", "--name-only", "-z", base+"..."+head, "--")
	if err != nil {
		return 0, 0, err
	}
	return r.Count(base, head), len(paths), nil
}
