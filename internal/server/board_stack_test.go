package server

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dv/internal/store"
)

// Exercise a full stack with real worktrees and a bare origin. gh only
// supplies the PR metadata and records which base was requested.
func TestStackRestackAndRetarget(t *testing.T) {
	r := newTrunkRepo(t)
	s := r.s
	p := r.ticketOn("parent", "github", "feature", "v1")
	r.git(p.Worktree, "push", "origin", p.Branch)
	p, err := s.board.Update(p.ID, func(x *store.Ticket) error { x.PR = 7; x.GitHub.Base = "main"; return nil })
	if err != nil {
		t.Fatal(err)
	}
	old := s.headOf(p)
	r.write(filepath.Join(p.Worktree, "private"), "unpublished")
	r.git(p.Worktree, "add", ".")
	r.git(p.Worktree, "commit", "-qm", "private")

	tk, err := s.board.Add(store.Ticket{StackOn: p.ID, Title: "child"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.board.Delete(p.ID); err == nil {
		t.Fatal("deleted stack base")
	}
	if _, err := s.moveTicket(tk.ID, "merged", ""); err == nil {
		t.Fatal("allowed child to merge into parent")
	}
	tk, err = s.ensureWorktree(tk)
	if err != nil {
		t.Fatal(err)
	}
	if tk.Base != old || s.headOf(tk) != old {
		t.Fatal("stack used unpublished work", tk)
	}
	wt := tk.Worktree
	r.write(filepath.Join(wt, "child.txt"), "child")
	r.git(wt, "add", ".")
	r.git(wt, "commit", "-qm", "child")
	head := s.headOf(tk)
	tk, err = s.board.Update(tk.ID, func(x *store.Ticket) error { x.Stage = "review"; x.HandedAt = head; return nil })
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	log := filepath.Join(bin, "calls")
	script := fmt.Sprintf(`#!/bin/sh
echo "$@" >> "%s"
case "$1 $2 $3" in
 "pr create "*) echo https://github.com/o/r/pull/8 ;;
 "pr view 7") echo "{\"number\":7,\"state\":\"$PARENT_STATE\",\"headRefName\":\"parent\",\"baseRefName\":\"main\"}" ;;
 "pr view 8") echo "{\"number\":8,\"state\":\"OPEN\",\"headRefName\":\"%s\",\"headRefOid\":\"$CHILD_OID\",\"baseRefName\":\"parent\"}" ;;
 "pr edit 8") exit "$EDIT_STATUS" ;;
 *) exit 1 ;;
esac
`, log, tk.Branch)
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("PARENT_STATE", "OPEN")
	t.Setenv("CHILD_OID", head)
	tk, err = s.moveTicket(tk.ID, "github", "")
	if err != nil || tk.PR != 8 || tk.GitHub.Base != "parent" {
		t.Fatal(tk, err)
	}

	// Rewrite the parent, so a plain rebase would incorrectly replay v1.
	r.git(r.other, "switch", "-c", "new-parent")
	r.write(filepath.Join(r.other, "feature"), "v2")
	r.git(r.other, "add", ".")
	r.git(r.other, "commit", "-qm", "v2")
	r.git(r.other, "push", "-f", "origin", "HEAD:parent")
	newParent := r.git(r.other, "rev-parse", "HEAD")
	tk, err = s.prAction(tk.ID, prAction{"restack", head, "parent"})
	if err != nil || tk.Base != newParent || tk.StackOn != p.ID || tk.Stage != "review" {
		t.Fatal(tk, err)
	}
	if files := r.git(wt, "diff", "--name-only", s.baseOf(tk)+"...HEAD"); files != "child.txt" {
		t.Fatal(files)
	}

	// Squash the parent onto main, then retire it as the watcher would.
	r.git(r.other, "switch", "main")
	r.git(r.other, "merge", "--squash", "new-parent")
	r.git(r.other, "commit", "-qm", "squashed")
	r.git(r.other, "push", "origin", "main")
	t.Setenv("PARENT_STATE", "MERGED")
	t.Setenv("CHILD_OID", s.headOf(tk))
	s.board.Update(p.ID, func(x *store.Ticket) error { x.Stage = "merged"; return nil })
	t.Setenv("EDIT_STATUS", "1")
	tk, err = s.prAction(tk.ID, prAction{"restack", s.headOf(tk), "main"})
	if err == nil || tk.StackOn != p.ID || !strings.Contains(tk.Problem, "Retry retargeting") {
		t.Fatal("lost partial update", tk, err)
	}
	t.Setenv("EDIT_STATUS", "0")
	t.Setenv("CHILD_OID", s.headOf(tk))
	tk, err = s.prAction(tk.ID, prAction{"restack", s.headOf(tk), "main"})
	if err != nil || tk.StackOn != "" || tk.GitHub.Base != "main" || tk.Merging {
		t.Fatal(tk, err)
	}
	if files := r.git(wt, "diff", "--name-only", "origin/main...HEAD"); files != "child.txt" {
		t.Fatal(files)
	}
	calls, _ := os.ReadFile(log)
	if !strings.Contains(string(calls), "--base parent") || !strings.Contains(string(calls), "pr edit 8 --base main") {
		t.Fatal(string(calls))
	}
}
