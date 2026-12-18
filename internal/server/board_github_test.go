package server

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"dv/internal/gitx"
	"dv/internal/store"
)

func TestPRBranchActions(t *testing.T) {
	for _, action := range []string{"rebase", "merge-base"} {
		t.Run(action, func(t *testing.T) {
			r := newTrunkRepo(t)
			s := r.s
			tk := r.ticketOn("child", "github", "child.txt", "hello")
			wt := tk.Worktree
			r.git(wt, "push", "origin", "child")
			head := r.git(wt, "rev-parse", "HEAD")
			r.git(r.other, "switch", "-c", "parent")
			r.write(filepath.Join(r.other, "parent.txt"), "base")
			r.git(r.other, "add", ".")
			r.git(r.other, "commit", "-qm", "parent")
			r.git(r.other, "push", "origin", "parent")
			base := r.git(r.other, "rev-parse", "HEAD")
			fakeGH(t, fmt.Sprintf(`{"number":7,"state":"OPEN","headRefName":"child","headRefOid":"%s","baseRefName":"parent","baseRefOid":"%s"}`, head, base))
			tk.PR = 7
			s.board.Update(tk.ID, func(x *store.Ticket) error { x.PR = 7; return nil })
			if _, err := s.prAction(tk.ID, prAction{action, "stale", "parent"}); err == nil {
				t.Fatal("accepted stale action")
			}
			got, err := s.prAction(tk.ID, prAction{action, head, "parent"})
			if err != nil {
				t.Fatal(err)
			}
			tip := r.git(wt, "rev-parse", "HEAD")
			if tip == head || got.HandedAt != tip || got.Stage != "review" || got.Merging || got.Base != base || r.git(wt, "rev-parse", "origin/child") != tip {
				t.Fatal(got)
			}
			if wantMerge := action == "merge-base"; (len(strings.Fields(r.git(wt, "show", "-s", "--format=%P"))) == 2) != wantMerge {
				t.Fatal("wrong update strategy")
			}
			r.git(wt, "merge-base", "--is-ancestor", base, "HEAD")
		})
	}
}

func TestPRUpdateAbortsOnConflictAndDirtyWorktree(t *testing.T) {
	r := newTrunkRepo(t)
	tk := r.ticketOn("clash", "github", "shared.txt", "child")
	r.git(tk.Worktree, "push", "origin", tk.Branch)
	head := r.git(tk.Worktree, "rev-parse", "HEAD")
	r.land("shared.txt", "parent", "conflict")
	wt, err := gitx.Open(tk.Worktree)
	if err != nil {
		t.Fatal(err)
	}
	pr := &gitx.PR{Head: tk.Branch, HeadSHA: head, Base: "main", BaseSHA: r.git(r.other, "rev-parse", "HEAD")}
	for _, rebase := range []bool{false, true} {
		if _, err := wt.UpdatePRBranch(pr, rebase, ""); err == nil || !strings.Contains(err.Error(), "before push") {
			t.Fatal(err)
		}
		if r.git(tk.Worktree, "status", "--porcelain") != "" || r.git(tk.Worktree, "rev-parse", "HEAD") != head {
			t.Fatal("conflict changed worktree")
		}
	}
	r.write(filepath.Join(tk.Worktree, "local.txt"), "keep")
	if _, err := wt.UpdatePRBranch(pr, true, ""); err == nil || !strings.Contains(err.Error(), "stash") {
		t.Fatal(err)
	}
}

func TestPRBuilderNote(t *testing.T) {
	d := gitx.PRDetails{Checks: []gitx.PRCheck{{Name: "lint", Failed: true}, {Name: "unit"}}, Feedback: []gitx.PRFeedback{{Body: "use a transaction"}}}
	ci, err := prBuilderNote(2, "fix-ci", d)
	if err != nil || !strings.Contains(ci, "lint") || strings.Contains(ci, "unit") || strings.Contains(ci, "transaction") {
		t.Fatal(ci, err)
	}
	feedback, err := prBuilderNote(2, "feedback", d)
	if err != nil || !strings.Contains(feedback, "transaction") || strings.Contains(feedback, "lint") {
		t.Fatal(feedback, err)
	}
}
